package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Model the order used by the Windows timer. Synthetic times avoid touching
// the real desktop, querying the keyboard, or changing system settings.
func pollActivity(a *app, now time.Time, idle time.Duration) bool {
	a.observe(now, idle)
	return a.tick(now)
}

func smartApp() *app {
	return newApp(preferences{Minutes: standard, Sound: true, IdleLimit: 5})
}

func TestLoginArmsUntilActivity(t *testing.T) {
	start := time.Unix(5000, 0)
	for _, tc := range []struct {
		login  bool
		idle   time.Duration
		starts bool
	}{
		{false, time.Minute, true}, // user launched the app directly
		{true, 0, true},
		{true, 2 * time.Second, true},
		{true, time.Minute, false},
		{true, 25 * time.Minute, false},
	} {
		a := smartApp()
		a.launch(start, tc.login, tc.idle)
		if a.waiting == tc.starts || a.started != tc.starts || a.Running != tc.starts {
			t.Fatalf("wrong launch state for %+v: %q", tc, a.state())
		}
		if !tc.starts {
			for m := 1; m <= 60; m++ {
				d := time.Duration(m) * time.Minute
				if pollActivity(a, start.Add(d), tc.idle+d) || a.notice != nil || a.Running || !a.waiting {
					t.Fatalf("unattended login started a timer at %v", d)
				}
			}
			now := start.Add(time.Hour + time.Second)
			if pollActivity(a, now, 100*time.Millisecond) || a.waiting || !a.started {
				t.Fatal("fresh input must begin quietly")
			}
			checkCycle(t, a.Cycle, 0, true, 40*time.Minute, 40*time.Minute)
			pollActivity(a, now.Add(time.Minute), 0)
			checkCycle(t, a.Cycle, 0, true, 39*time.Minute, 40*time.Minute)
		}
	}
}

func TestIdleThresholdAndShortReturn(t *testing.T) {
	start := time.Unix(10000, 0)
	a := smartApp()
	a.launch(start, false, 0)
	now := start.Add(3 * time.Minute)
	pollActivity(a, now, 0)
	almost := 5*time.Minute - time.Millisecond
	pollActivity(a, now.Add(almost), almost)
	if !a.Running {
		t.Fatal("paused before threshold")
	}
	// First sample is 150 ms late. Freeze at the threshold, independent of polling jitter.
	late := 5*time.Minute + 150*time.Millisecond
	pollActivity(a, now.Add(late), late)
	checkCycle(t, a.Cycle, 0, false, 32*time.Minute, 40*time.Minute)
	pollActivity(a, now.Add(12*time.Minute), 12*time.Minute)
	checkCycle(t, a.Cycle, 0, false, 32*time.Minute, 40*time.Minute)
	back := now.Add(13 * time.Minute)
	if pollActivity(a, back, 0) || a.notice != nil {
		t.Fatal("unexpected reminder on a short return")
	}
	checkCycle(t, a.Cycle, 0, true, 32*time.Minute, 40*time.Minute)
	pollActivity(a, back.Add(10*time.Second), 0)
	checkCycle(t, a.Cycle, 0, true, 32*time.Minute-10*time.Second, 40*time.Minute)
}

func TestFreshCycleThreshold(t *testing.T) {
	start := time.Unix(10000, 0)
	for _, away := range []time.Duration{20*time.Minute - time.Second, 20 * time.Minute, 2 * time.Hour} {
		a := smartApp()
		a.launch(start, false, 0)
		a.act(stand, start)
		for m := time.Minute; m < away; m += time.Minute {
			if pollActivity(a, start.Add(m), m) || a.notice != nil {
				t.Fatal("unexpected reminder while idle")
			}
		}
		if pollActivity(a, start.Add(away), 0) || a.notice != nil {
			t.Fatal("return produced an overdue reminder")
		}
		if away < 20*time.Minute {
			checkCycle(t, a.Cycle, 1, true, 10*time.Minute, 15*time.Minute)
		} else {
			checkCycle(t, a.Cycle, 0, true, 40*time.Minute, 40*time.Minute)
		}
	}
}

func TestSmartOverlappingSleepLock(t *testing.T) {
	for _, lockFirst := range []bool{true, false} {
		for _, unlockFirst := range []bool{true, false} {
			for _, breakTime := range []time.Duration{3 * time.Minute, time.Hour} {
				now := time.Unix(10000, 0)
				a := smartApp()
				a.launch(now, false, 0)
				a.act(stand, now)
				now = now.Add(2 * time.Minute)
				pollActivity(a, now, 0)
				a.systemPause(lockFirst, true, now)
				a.systemPause(!lockFirst, true, now)
				now = now.Add(breakTime)
				a.systemPause(unlockFirst, false, now)
				pollActivity(a, now, 0)
				checkCycle(t, a.Cycle, 1, false, 13*time.Minute, 15*time.Minute)
				a.systemPause(!unlockFirst, false, now)
				if pollActivity(a, now, breakTime) || a.Running || a.notice != nil {
					t.Fatal("timer resumed unattended")
				}
				now = now.Add(time.Second)
				if pollActivity(a, now, 0) || a.notice != nil {
					t.Fatal("stale cue after sleep")
				}
				if breakTime == time.Hour {
					checkCycle(t, a.Cycle, 0, true, 40*time.Minute, 40*time.Minute)
				} else {
					checkCycle(t, a.Cycle, 1, true, 13*time.Minute, 15*time.Minute)
				}
			}
		}
	}
}

func TestSmartManualPauseHasPriority(t *testing.T) {
	now := time.Unix(10000, 0)
	a := smartApp()
	a.launch(now, false, 0)
	now = now.Add(8 * time.Minute)
	a.act(toggle, now)
	for _, idle := range []time.Duration{0, 10 * time.Minute, 30 * time.Minute, 0} {
		now = now.Add(time.Minute + idle)
		pollActivity(a, now, idle)
		checkCycle(t, a.Cycle, 0, false, 32*time.Minute, 40*time.Minute)
	}
	a.systemPause(true, true, now)
	now = now.Add(time.Hour)
	a.systemPause(true, false, now)
	a.act(smartToggle, now)
	a.act(smartToggle, now)
	pollActivity(a, now, 0)
	checkCycle(t, a.Cycle, 0, false, 32*time.Minute, 40*time.Minute)
	a.act(toggle, now)
	checkCycle(t, a.Cycle, 0, true, 32*time.Minute, 40*time.Minute)
}

func TestStepWithoutKeyboard(t *testing.T) {
	for _, limit := range []int{3, 5} {
		start := time.Unix(10000, 0)
		a := newApp(preferences{Minutes: standard, IdleLimit: limit})
		a.launch(start, false, 0)
		a.act(step, start)
		for m := time.Second; m < 5*time.Minute; m += time.Second {
			if pollActivity(a, start.Add(m), m) || !a.Running || a.Phase != 2 {
				t.Fatalf("interrupted step at %v", m)
			}
		}
		end := start.Add(5 * time.Minute)
		if !pollActivity(a, end, 5*time.Minute) || a.notice == nil || a.notice.phase != 0 {
			t.Fatal("missed sit cue")
		}
		if pollActivity(a, end.Add(time.Second), 5*time.Minute+time.Second) || a.notice == nil || a.notice.phase != 0 {
			t.Fatal("sit cue duplicated or hidden")
		}
		if pollActivity(a, end.Add(time.Minute), 6*time.Minute) || a.notice != nil {
			t.Fatal("stale cue after one minute")
		}
		if pollActivity(a, end.Add(2*time.Minute), 0) || a.notice != nil {
			t.Fatal("unexpected cue on return")
		}
		checkCycle(t, a.Cycle, 0, true, 40*time.Minute, 40*time.Minute)
	}
}

func TestMissedSystemEventSuppressesStaleCues(t *testing.T) {
	for _, idle := range []time.Duration{0, 10 * time.Hour} {
		start := time.Unix(10000, 0)
		a := smartApp()
		a.launch(start, false, 0)
		a.act(stand, start)
		now := start.Add(10 * time.Hour)
		if pollActivity(a, now, idle) || a.notice != nil || a.Running != (idle == 0) {
			t.Fatal("unattended gap produced a stale cue or wrong running state")
		}
		if idle != 0 {
			pollActivity(a, now.Add(time.Second), 0)
		}
		checkCycle(t, a.Cycle, 0, true, 40*time.Minute, 40*time.Minute)
	}
}

func TestSmartPreferencesMigrationAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"minutes":[25,7,3],"sound":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	a := newApp(loadPreferences(path))
	if a.idleMinutes != 5 || a.sound || a.Minutes != [3]int{25, 7, 3} {
		t.Fatalf("lost v1 preferences: %+v", a.prefs())
	}
	now := time.Unix(10000, 0)
	a.launch(now, false, 0)
	a.act(settings, now)
	a.act(idle15, now)
	a.act(cancel, now)
	if a.idleMinutes != 5 {
		t.Fatal("cancel committed a draft")
	}
	for i, m := range []int{3, 5, 10, 15} {
		a.act(settings, now)
		a.act(idle3+action(i), now)
		a.act(save, now)
		if a.idleMinutes != m {
			t.Fatalf("expected idle limit %d", m)
		}
	}
	a.act(smartToggle, now)
	if a.idleMinutes != 0 || !a.prefs().Continuous || !a.dirtyPrefs {
		t.Fatal("continuous mode did not activate")
	}
	if err := a.prefs().save(path); err != nil {
		t.Fatal(err)
	}
	a = newApp(loadPreferences(path))
	a.launch(now, true, 10*time.Minute)
	if !a.Running || a.idleMinutes != 0 {
		t.Fatal("continuous mode should start on login")
	}
	pollActivity(a, now.Add(18*time.Minute), 18*time.Minute)
	checkCycle(t, a.Cycle, 0, true, 7*time.Minute, 25*time.Minute)
	now = now.Add(18 * time.Minute)
	a.act(smartToggle, now)
	if a.idleMinutes != 15 || a.prefs().Continuous {
		t.Fatal("last threshold did not survive mode change and relaunch")
	}
	a.act(settings, now)
	a.act(defaults, now)
	a.act(save, now)
	if a.idleMinutes != 5 {
		t.Fatal("default idle time should be five minutes")
	}
}

// A click can arrive after the idle timer froze but before Windows' next
// input poll. The visible reminder must still honor that click.
func TestSnoozeAfterHandsFreeStep(t *testing.T) {
	start := time.Unix(10000, 0)
	a := smartApp()
	a.launch(start, false, 0)
	a.act(step, start)
	end := start.Add(5 * time.Minute)
	if !pollActivity(a, end, 5*time.Minute) {
		t.Fatal("missing end of step cue")
	}
	click := end.Add(2 * time.Second)
	pollActivity(a, click, 5*time.Minute+2*time.Second)
	if a.notice == nil || a.notice.phase != 0 {
		t.Fatal("sitting reminder must still be visible")
	}
	a.act(delay, click)
	if a.notice != nil || !a.delayed || !a.awaySince.IsZero() {
		t.Fatal("click failed to extend the active stepping break")
	}
	checkCycle(t, a.Cycle, 2, true, 5*time.Minute, 5*time.Minute)
	pollActivity(a, click.Add(time.Second), time.Second)
	checkCycle(t, a.Cycle, 2, true, 5*time.Minute-time.Second, 5*time.Minute)
	at := click.Add(5 * time.Minute)
	if !pollActivity(a, at, 5*time.Minute) || a.notice == nil || a.notice.phase != 0 || a.delayed {
		t.Fatal("hands-free extension must end with exactly one sitting cue")
	}
	if pollActivity(a, at, 5*time.Minute) {
		t.Fatal("duplicate sitting cue")
	}
}

func TestInputTickRollover(t *testing.T) {
	for _, c := range []struct {
		now, last uint32
		want      time.Duration
	}{
		{123456, 123456, 0},
		{600000, 300000, 5 * time.Minute},
		{123, ^uint32(0) - 876, time.Second},
		{200, 201, 0},
	} {
		if got := elapsedInput(c.now, c.last); got != c.want {
			t.Errorf("age of (%d,%d) = %v, want %v", c.now, c.last, got, c.want)
		}
	}
}

func TestSmartDayWithLunch(t *testing.T) {
	now := time.Unix(200000, 0)
	a := smartApp()
	a.launch(now, true, 15*time.Minute)
	if a.Running {
		t.Fatal("unattended startup")
	}
	var alerts []int
	for _, block := range []struct {
		minutes int
		working bool
	}{{200, true}, {60, false}, {240, true}} {
		for sec := 0; sec < block.minutes*60; sec++ {
			now = now.Add(time.Second)
			idle := time.Duration(sec+1) * time.Second
			if block.working {
				idle = time.Duration(sec%60) * time.Second
			}
			if pollActivity(a, now, idle) {
				if !block.working {
					t.Fatal("reminder during lunch")
				}
				alerts = append(alerts, a.Phase)
			}
			if block.working && sec == 0 && (a.Phase != 0 || a.Left != 40*time.Minute || !a.Running) {
				t.Fatal("first input should restart a full sitting interval")
			}
		}
	}
	if len(alerts) != 20 {
		t.Fatalf("unexpected active reminders %v", alerts)
	}
	for i, p := range alerts {
		if p != (i+1)%3 {
			t.Fatalf("phase order %v", alerts)
		}
	}
}
