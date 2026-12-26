package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

var names = [3]string{"坐着办公", "站立办公", "原地踏步"}
var standard = [3]int{40, 15, 5}

const maxMinutes = 99
const defaultIdle = 5
const freshAfter = 20 * time.Minute
const recentActivity = 4 * time.Second

// DWORD subtraction handles the 49.7-day rollover. Treat a slightly
// future-dated sample as fresh rather than a spurious multi-week absence.
func elapsedInput(current, last uint32) time.Duration {
	ms := current - last
	if ms > ^uint32(0)-10000 {
		return 0
	}
	return time.Duration(ms) * time.Millisecond
}

func idleChoice(m int) int {
	switch m {
	case 3, 5, 10, 15:
		return m
	}
	return defaultIdle
}

type preferences struct {
	Minutes    [3]int `json:"minutes"`
	Sound      bool   `json:"sound"`
	IdleLimit  int    `json:"idle_minutes"`
	Continuous bool   `json:"continuous"`
}

func loadPreferences(file string) preferences {
	p := preferences{Minutes: standard, Sound: true, IdleLimit: defaultIdle}
	data, err := os.ReadFile(file)
	if err != nil {
		return p
	}
	saved := p
	if json.Unmarshal(data, &saved) != nil {
		return p
	}
	for _, m := range saved.Minutes {
		if m < 1 || m > maxMinutes {
			return p
		}
	}
	saved.IdleLimit = idleChoice(saved.IdleLimit)
	return saved
}
func (p preferences) save(file string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(file), "prefs-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), file)
}

func seconds(d time.Duration) int {
	return max(0, int((d+time.Second-1)/time.Second))
}
func clock(d time.Duration) string {
	sec := seconds(d)
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}
func length(min int) string { return strconv.Itoa(min) + " 分钟" }

type notice struct {
	phase, minutes int
	preview        bool
	until          time.Time
}

type app struct {
	*Cycle
	started, sound, tray, settings, dirtyPrefs bool
	draft                                      [3]int
	field                                      int // -1 outside entry
	entry                                      string
	notice                                     *notice
	locked, asleep, autoResume                 bool
	login, waiting                             bool
	idleMinutes, idleLimit, draftIdle          int
	awaySince, lastPoll                        time.Time
	lastIdle                                   time.Duration
}

func newApp(p preferences) *app {
	a := &app{Cycle: NewCycle(p.Minutes), sound: p.Sound, field: -1, idleLimit: idleChoice(p.IdleLimit)}
	if !p.Continuous {
		a.idleMinutes = a.idleLimit
	}
	return a
}
func (a *app) prefs() preferences {
	return preferences{Minutes: a.Minutes, Sound: a.sound, IdleLimit: a.idleLimit, Continuous: a.idleMinutes == 0}
}
func (a *app) state() string {
	switch {
	case a.waiting:
		return "等待电脑操作"
	case a.autoResume || !a.awaySince.IsZero():
		return "暂时离开"
	case !a.started:
		return "准备开始"
	case !a.Running:
		return "已暂停"
	case a.delayed:
		return "已延后 5 分钟"
	case a.idleMinutes > 0:
		return "智能计时中"
	default:
		return "计时中"
	}
}
func (a *app) toggleTitle() string {
	if a.Running {
		return "暂停"
	}
	if a.started {
		return "继续计时"
	}
	return "开始计时"
}
func (a *app) tick(now time.Time) bool {
	if a.notice != nil && !now.Before(a.notice.until) {
		a.notice = nil
	}
	if a.Tick(now) {
		a.notice = &notice{a.Phase, a.Minutes[a.Phase], false, now.Add(30 * time.Second)}
		return true
	}
	return false
}

// launch arms the timer. Login can be slow, so an unattended sign-in waits for
// fresh activity. A deliberate double-click is itself a signal to begin.
func (a *app) launch(now time.Time, fromLogin bool, idle time.Duration) {
	a.lastPoll = now.Round(0)
	if fromLogin && a.idleMinutes > 0 && idle > recentActivity {
		a.waiting = true
		return
	}
	a.returnToWork(now, false)
}

func (a *app) returnToWork(now time.Time, fresh bool) {
	if fresh {
		a.Reset()
		a.notice = nil
	}
	a.awaySince = time.Time{}
	a.waiting = false
	a.started = true
	a.lastIdle = 0
	a.lastPoll = now.Round(0)
	if !a.Running {
		a.Toggle(now)
	}
}

func (a *app) freeze(at time.Time) {
	// Keep a reminder that fell exactly on this boundary pending.
	a.Left = min(a.Total, max(time.Millisecond, a.deadline.Sub(at)))
	a.Running = false
}

// observe handles one poll. No keyboard events, window names or usage history
// are read. The only input is Windows' elapsed duration since last interaction.
// A negative duration means unavailable, so fall back to ordinary timing.
func (a *app) observe(now time.Time, idle time.Duration) {
	wall := now.Round(0)
	gap := wall.Sub(a.lastPoll)
	a.lastPoll = wall
	if a.locked || a.asleep || a.idleMinutes == 0 {
		return
	}
	if !a.Running && !a.waiting && a.awaySince.IsZero() {
		return
	} // manual pause
	if a.waiting {
		if idle <= recentActivity {
			a.returnToWork(now, false)
		}
		return
	}
	if !a.awaySince.IsZero() {
		if idle <= recentActivity {
			a.returnToWork(now, wall.Sub(a.awaySince) >= freshAfter)
		}
		return
	}
	// A long suspension can happen without a Windows event. Do not emit a
	// backlog of missed notifications on the next timer callback.
	if gap >= freshAfter {
		a.notice = nil
		a.Reset()
		a.started = false
		a.waiting = true
		if idle <= recentActivity {
			a.returnToWork(now, true)
		}
		return
	}
	if idle < 0 {
		a.lastIdle = 0
		return
	}
	a.lastIdle = idle
	limit := time.Duration(a.idleMinutes) * time.Minute
	if idle < limit {
		return
	}
	// During a short stepping break the user needs no hands on the keyboard.
	// Deliver the end-of-break cue, then hold the sitting timer until input.
	if a.Phase == 2 && idle < freshAfter && !now.After(a.deadline.Add(2*time.Second)) {
		return
	}
	a.awaySince = wall.Add(-idle)
	a.freeze(now.Add(-(idle - limit)))
	if a.notice != nil && a.notice.phase != 0 && !a.notice.preview {
		a.notice = nil
	}
}

func (a *app) systemPause(lockEvent, on bool, now time.Time) {
	if lockEvent {
		a.locked = on
	} else {
		a.asleep = on
	}
	if a.locked || a.asleep {
		if a.Running {
			a.freeze(now)
			a.autoResume = true
			if a.idleMinutes > 0 {
				a.awaySince = now.Round(0).Add(-a.lastIdle)
			}
		}
		a.notice = nil
	} else if a.autoResume {
		a.autoResume = false
		// In smart mode resume on the first actual input, even after a
		// scheduled wake with no one at the desk.
		if a.idleMinutes == 0 && !a.Running {
			a.returnToWork(now, false)
		}
	}
}

func (a *app) editKey(key int) {
	if !a.settings || a.field < 0 {
		return
	}
	switch {
	case key == 8:
		if len(a.entry) > 0 {
			a.entry = a.entry[:len(a.entry)-1]
		}
	case key >= '0' && key <= '9':
		if len(a.entry) >= 2 {
			a.entry = ""
		}
		if key == '0' && len(a.entry) == 0 {
			return
		}
		a.entry += string(rune(key))
	default:
		return
	}
	if v, _ := strconv.Atoi(a.entry); v >= 1 && v <= maxMinutes {
		a.draft[a.field] = v
	}
}

type action int

const (
	nothing action = iota
	toggle
	next
	reset
	sound
	settings
	save
	cancel
	defaults
	preview
	dismiss
	delay
	quit
	sit
	stand
	step
	sub0
	sub1
	sub2
	add0
	add1
	add2
	field0
	field1
	field2
	smartToggle
	loginToggle
	idle3
	idle5
	idle10
	idle15
)

func (a *app) act(id action, now time.Time) {
	if id == nothing {
		return
	}
	a.field = -1
	a.entry = ""
	switch id {
	case toggle, next, reset, sit, stand, step:
		if a.locked || a.asleep {
			return
		}
		a.notice = nil
		a.waiting = false
		a.awaySince = time.Time{}
		a.lastIdle = 0
		a.lastPoll = now.Round(0)
		a.started = true
		switch id {
		case toggle:
			a.Toggle(now)
		case next:
			a.Next(now)
		case reset:
			wasRunning := a.Running
			a.Reset()
			a.started = false
			if wasRunning && a.idleMinutes > 0 {
				a.Toggle(now)
				a.started = true
			}
		default:
			phase := int(id - sit)
			if a.Phase != phase {
				a.Phase = (phase + 2) % 3
				a.Next(now)
			} else if !a.Running {
				a.Toggle(now)
			}
		}
	case smartToggle:
		if a.idleMinutes > 0 {
			a.idleMinutes = 0
			if !a.locked && !a.asleep && (a.waiting || !a.awaySince.IsZero()) {
				a.returnToWork(now, false)
			}
		} else {
			a.idleMinutes = a.idleLimit
		}
		a.lastPoll = now.Round(0)
		a.lastIdle = 0
		a.dirtyPrefs = true
	case idle3, idle5, idle10, idle15:
		if a.settings {
			a.draftIdle = [4]int{3, 5, 10, 15}[id-idle3]
		}
	case sound:
		a.sound = !a.sound
		a.dirtyPrefs = true
	case settings:
		a.settings = true
		a.draft = a.Minutes
		a.draftIdle = a.idleLimit
	case cancel, save:
		if id == save {
			a.Apply(a.draft, now)
			a.idleLimit = idleChoice(a.draftIdle)
			if a.idleMinutes > 0 {
				a.idleMinutes = a.idleLimit
			}
			a.dirtyPrefs = true
			if a.notice != nil {
				a.notice.minutes = a.Minutes[a.notice.phase]
			}
		}
		if a.notice != nil && a.notice.preview {
			a.notice = nil
		}
		a.settings = false
	case defaults:
		a.draft = standard
		a.draftIdle = defaultIdle
	case preview:
		if a.notice == nil || a.notice.preview {
			a.notice = &notice{2, a.draft[2], true, now.Add(12 * time.Second)}
		}
	case dismiss:
		a.notice = nil
	case delay:
		if a.notice != nil && !a.notice.preview && !a.locked && !a.asleep && now.Before(a.notice.until) {
			// A click on the end-of-stepping alert can arrive before the next input poll.
			if !a.awaySince.IsZero() {
				a.returnToWork(now, false)
			}
			if a.Running {
				a.lastIdle = 0
				a.Delay(now)
			}
		}
		a.notice = nil
	case sub0, sub1, sub2:
		i := int(id - sub0)
		a.draft[i] = max(1, a.draft[i]-1)
	case add0, add1, add2:
		i := int(id - add0)
		a.draft[i] = min(maxMinutes, a.draft[i]+1)
	case field0, field1, field2:
		a.field = int(id - field0)
	}
}
