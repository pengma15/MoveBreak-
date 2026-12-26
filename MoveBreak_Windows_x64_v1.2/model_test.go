package main

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPreferencesRoundTrip(t *testing.T) {
	file := filepath.Join(t.TempDir(), "桌面提醒", "settings.json")
	initial := preferences{Minutes: standard, Sound: true, IdleLimit: 5, Language: "zh-CN"}
	if got := loadPreferences(file); got != initial {
		t.Fatalf("first run got %+v", got)
	}
	for _, p := range []preferences{initial, {Minutes: [3]int{1, 99, 8}, Sound: false, IdleLimit: 10, Continuous: true, Language: "en"}} {
		if err := p.save(file); err != nil {
			t.Fatal(err)
		}
		if got := newApp(loadPreferences(file)).prefs(); got != p {
			t.Fatalf("after relaunch got %+v, want %+v", got, p)
		}
	}
	files, err := os.ReadDir(filepath.Dir(file))
	if err != nil || len(files) != 1 || files[0].Name() != filepath.Base(file) {
		t.Fatalf("unexpected files after overwrite: %v, %v", files, err)
	}
	for _, data := range []string{
		"{", `{"minutes":[20,15,0],"sound":false}`, `{"minutes":[100,1,1]}`,
		`{"minutes":[-1,10,5]}`, `{"minutes":[10,5]}`, `{"minutes":[40,"15",5]}`,
	} {
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if got := loadPreferences(file); got != initial {
			t.Fatalf("invalid settings %s produced %+v", data, got)
		}
	}
	if err := initial.save(filepath.Join(file, "invalid.json")); err == nil {
		t.Fatal("save should report a file blocking the settings directory")
	}
}

func TestDisplayCountdown(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Minute: "00:00", 0: "00:00", time.Nanosecond: "00:01",
		time.Minute - time.Millisecond: "01:00", 99 * time.Minute: "99:00",
	} {
		if got := clock(d); got != want {
			t.Errorf("clock(%s) = %q, want %q", d, got, want)
		}
	}
}

func TestPhaseControls(t *testing.T) {
	now := time.Unix(0, 0)
	a := newApp(preferences{Minutes: standard, Sound: true, IdleLimit: 5, Continuous: true})
	if a.started || a.toggleTitle() != "开始计时" {
		t.Fatal("unexpected initial state")
	}
	a.act(stand, now)
	checkCycle(t, a.Cycle, 1, true, 15*time.Minute, 15*time.Minute)
	now = now.Add(2 * time.Minute)
	a.tick(now)
	a.act(stand, now)
	checkCycle(t, a.Cycle, 1, true, 13*time.Minute, 15*time.Minute)
	a.act(toggle, now)
	if a.toggleTitle() != "继续计时" {
		t.Fatal("paused timer should offer to resume")
	}
	a.act(stand, now.Add(time.Minute))
	checkCycle(t, a.Cycle, 1, true, 13*time.Minute, 15*time.Minute)
	now = now.Add(2 * time.Minute)
	a.act(next, now)
	checkCycle(t, a.Cycle, 2, true, 5*time.Minute, 5*time.Minute)
	a.act(next, now)
	checkCycle(t, a.Cycle, 0, true, 40*time.Minute, 40*time.Minute)
	a.act(step, now)
	a.act(sit, now)
	checkCycle(t, a.Cycle, 0, true, 40*time.Minute, 40*time.Minute)
	a.act(sound, now)
	a.act(reset, now)
	checkCycle(t, a.Cycle, 0, false, 40*time.Minute, 40*time.Minute)
	if a.started || a.sound || !a.dirtyPrefs {
		t.Fatal("reset should retain the changed sound preference")
	}
}

func TestAutomaticPause(t *testing.T) {
	for _, lockFirst := range []bool{true, false} {
		for _, unlockFirst := range []bool{true, false} {
			now := time.Unix(0, 0)
			a := newApp(preferences{Minutes: standard, Sound: true, IdleLimit: 5, Continuous: true})
			a.act(toggle, now)
			now = now.Add(5 * time.Minute)
			a.systemPause(lockFirst, true, now)
			a.systemPause(lockFirst, true, now) // Duplicate OS notification.
			a.systemPause(!lockFirst, true, now)
			now = now.Add(10 * time.Hour)
			a.systemPause(unlockFirst, false, now)
			for _, id := range []action{toggle, next, reset, step} {
				a.act(id, now)
			}
			if !a.autoResume || a.tick(now) {
				t.Fatal("must remain suspended until both conditions clear")
			}
			checkCycle(t, a.Cycle, 0, false, 35*time.Minute, 40*time.Minute)
			a.systemPause(!unlockFirst, false, now)
			a.systemPause(!unlockFirst, false, now)
			checkCycle(t, a.Cycle, 0, true, 35*time.Minute, 40*time.Minute)
			if a.autoResume || !a.tick(now.Add(35*time.Minute)) || a.notice == nil {
				t.Fatal("missed transition after automatic resume")
			}
			now = now.Add(35*time.Minute + time.Second)
			a.systemPause(true, true, now)
			if a.notice != nil {
				t.Fatal("a stale prompt should not survive a lock")
			}
		}
	}
}

func TestNoAutomaticStartFromManualPause(t *testing.T) {
	now := time.Unix(0, 0)
	a := newApp(preferences{Minutes: standard, Sound: false, IdleLimit: 5, Continuous: true})
	for _, manuallyPaused := range []bool{false, true} {
		if manuallyPaused {
			a.act(toggle, now)
			now = now.Add(time.Minute)
			a.act(toggle, now)
		}
		before := a.Left
		for _, lock := range []bool{true, false} {
			a.systemPause(lock, true, now)
			now = now.Add(time.Hour)
			a.systemPause(lock, false, now)
			if a.autoResume || a.Running || a.started != manuallyPaused || a.Left != before {
				t.Fatal("unlock or wake must not start an idle or manually paused timer")
			}
		}
	}
}

func TestEditMinutesAndCancel(t *testing.T) {
	now := time.Unix(0, 0)
	a := newApp(preferences{Minutes: standard, Sound: true, IdleLimit: 5, Continuous: true})
	a.act(settings, now)
	a.editKey('9') // No field selected.
	a.act(field0, now)
	for _, key := range []int{'2', 'x', '6', 8, '5'} {
		a.editKey(key)
	}
	a.act(field1, now)
	a.editKey('9')
	a.editKey('9')
	a.act(add1, now)
	a.act(field2, now)
	a.editKey('1')
	a.act(sub2, now)
	want := [3]int{25, 99, 1}
	if a.draft != want || a.Minutes != standard || a.dirtyPrefs {
		t.Fatalf("editor did not isolate or clamp draft: %+v", a.draft)
	}
	a.act(save, now)
	if !a.dirtyPrefs || a.settings || a.Minutes != want {
		t.Fatalf("save failed: %+v", a)
	}
	checkCycle(t, a.Cycle, 0, false, 25*time.Minute, 25*time.Minute)
	a.act(settings, now)
	a.act(defaults, now)
	if a.draft != standard {
		t.Fatal("restore defaults should update the editor")
	}
	a.act(cancel, now)
	a.act(settings, now)
	if a.draft != want || a.Minutes != want {
		t.Fatal("cancel did not discard edits")
	}
}

func TestPreviewAndRealNotice(t *testing.T) {
	now := time.Unix(0, 0)
	a := newApp(preferences{Minutes: standard, Sound: true, IdleLimit: 5, Continuous: true})
	a.act(toggle, now)
	a.act(settings, now)
	a.act(add2, now)
	a.act(preview, now)
	if a.notice == nil || !a.notice.preview || a.notice.phase != 2 || a.notice.minutes != 6 {
		t.Fatal("preview should show the draft stepping duration")
	}
	a.act(delay, now)
	checkCycle(t, a.Cycle, 0, true, 40*time.Minute, 40*time.Minute)
	a.act(preview, now)
	if a.tick(now.Add(12*time.Second)) || a.notice != nil {
		t.Fatal("preview should expire quietly")
	}
	now = now.Add(40 * time.Minute)
	a.act(preview, now.Add(-time.Second))
	if !a.tick(now) || a.notice == nil || a.notice.preview || a.notice.phase != 1 {
		t.Fatal("real transition must supersede the preview")
	}
	a.act(preview, now)
	a.act(add1, now)
	a.act(save, now)
	if a.notice == nil || a.notice.preview || a.notice.minutes != 16 || a.notice.phase != 1 {
		t.Fatal("preview or saving edits lost the active notice")
	}
	a.act(delay, now.Add(2*time.Second))
	if a.notice != nil || !a.delayed {
		t.Fatal("snooze should dismiss the notice and extend previous phase")
	}
	checkCycle(t, a.Cycle, 0, true, 5*time.Minute, 5*time.Minute)
	now = now.Add(5*time.Minute + 2*time.Second)
	if !a.tick(now) || a.notice == nil || a.notice.phase != 1 {
		t.Fatal("expected another stand reminder after snooze")
	}
	a.act(dismiss, now)
	a.act(delay, now) // Ignore a stale click after dismissal.
	if a.notice != nil {
		t.Fatal("dismiss didn't clear notice")
	}
	checkCycle(t, a.Cycle, 1, true, 16*time.Minute, 16*time.Minute)
	now = now.Add(16 * time.Minute)
	if !a.tick(now) || a.notice == nil || a.notice.phase != 2 {
		t.Fatal("expected a stepping reminder")
	}
	a.act(delay, now.Add(30*time.Second))
	if a.notice != nil || a.delayed || a.Phase != 2 {
		t.Fatal("expired notice should not allow snooze")
	}
}

func TestNoticeClosesWithoutChangingPhase(t *testing.T) {
	now := time.Unix(0, 0)
	a := newApp(preferences{Minutes: standard, Sound: true, IdleLimit: 5, Continuous: true})
	a.act(settings, now)
	a.act(preview, now)
	a.act(cancel, now)
	if a.notice != nil || a.started {
		t.Fatal("closing settings should end a preview and leave the timer idle")
	}
	a.act(toggle, now)
	now = now.Add(40 * time.Minute)
	a.tick(now)
	if a.tick(now.Add(29*time.Second)) || a.notice == nil {
		t.Fatal("real notice should last 30 seconds without a repeated alert")
	}
	if a.tick(now.Add(30*time.Second)) || a.notice != nil {
		t.Fatal("real notice failed to expire")
	}
	checkCycle(t, a.Cycle, 1, true, 14*time.Minute+30*time.Second, 15*time.Minute)
	now = now.Add(15 * time.Minute)
	if !a.tick(now) || a.notice == nil {
		t.Fatal("missing stepping reminder")
	}
	a.act(toggle, now)
	if a.notice != nil || a.Running {
		t.Fatal("manual pause should clear the pending reminder")
	}
}

// Check the actual canvas hit maps, including the inverse DPI conversion
// used before dispatching mouse events. Each control must be reachable once.
func checkTargets(t *testing.T, c *canvas, want ...action) {
	t.Helper()
	if len(c.hits) != len(want) {
		t.Fatalf("got hits %+v, wanted %v", c.hits, want)
	}
	seen := make(map[action]bool)
	var previous []image.Rectangle
	for _, h := range c.hits {
		r := image.Rect(c.px(h.x), c.px(h.y), c.px(h.x+h.w), c.px(h.y+h.h))
		if r.Empty() || !r.In(c.Bounds()) || seen[h.id] {
			t.Fatalf("empty, clipped, or duplicate hit at scale %g: %+v", c.scale, h)
		}
		for _, other := range previous {
			if r.Overlaps(other) {
				t.Fatalf("overlapping hit boxes: %v, %v", r, other)
			}
		}
		previous = append(previous, r)
		seen[h.id] = true
		mid := r.Min.Add(r.Max).Div(2)
		if got := c.at(c.xy(mid.X, mid.Y)); got != h.id {
			t.Fatalf("DPI scale %g: click on %v got %v", c.scale, h.id, got)
		}
	}
	for _, id := range want {
		if !seen[id] {
			t.Errorf("action %v unreachable", id)
		}
	}
	for _, l := range c.labels {
		rect := image.Rect(c.px(l.x), c.px(l.y), c.px(l.x+l.w), c.px(l.y+l.h))
		if rect.Empty() || !rect.In(c.Bounds()) {
			t.Errorf("label %q overflows the canvas at scale %g", l.value, c.scale)
		}
	}
}

func TestDashboardAndNoticeHitMaps(t *testing.T) {
	now := time.Unix(0, 0)
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		a := newApp(preferences{Minutes: standard, Sound: true, IdleLimit: 5, Continuous: true})
		c := canvasFor(mainW, mainH, scale)
		for i := range names {
			c.mainView(a, now)
			checkTargets(t, c, sound, languageToggle, settings, sit, stand, step, toggle, next, reset, smartToggle, loginToggle, quit)
			if a.Phase != i {
				t.Fatalf("unexpected phase after next: %d", a.Phase)
			}
			// Click the visible caption so a mislabeled action fails as well.
			for _, l := range c.labels {
				if l.value == "下一项" {
					a.act(c.at(c.xy(c.px(l.x+l.w/2), c.px(l.y+l.h/2))), now)
					break
				}
			}
		}
		if a.Phase != 0 || !a.Running {
			t.Fatal("dashboard next did not return to sitting")
		}
		a.act(settings, now)
		c.mainView(a, now)
		checkTargets(t, c, defaults, languageToggle, field0, field1, field2, sub0, sub1, sub2, add0, add1, add2, idle3, idle5, idle10, idle15, preview, save, cancel)
		c = canvasFor(noteW, noteH, scale)
		c.notification(&notice{phase: 1, minutes: 15}, a)
		checkTargets(t, c, delay, dismiss)
		c.notification(&notice{phase: 2, minutes: 5, preview: true}, a)
		checkTargets(t, c, dismiss)
		c.notification(nil, a)
		checkTargets(t, c)
	}
}

func TestLockAtDeadline(t *testing.T) {
	now := time.Unix(12345, 0)
	a := newApp(preferences{Minutes: standard, Sound: true, IdleLimit: 5, Continuous: true})
	a.act(toggle, now)
	now = now.Add(40*time.Minute + time.Millisecond)
	a.systemPause(true, true, now)
	if a.Phase != 0 || a.Running || a.notice != nil {
		t.Fatal("lock must preserve the due reminder")
	}
	now = now.Add(24 * time.Hour)
	a.systemPause(true, false, now)
	if !a.tick(now.Add(time.Millisecond)) || a.notice == nil || a.notice.phase != 1 || a.tick(now.Add(time.Second)) {
		t.Fatal("missing or repeated notification following unlock")
	}
}

func TestTypicalWorkday(t *testing.T) {
	// Eight complete sit / stand / step cycles while the main window is hidden.
	now := time.Unix(0, 0)
	a := newApp(preferences{Minutes: standard, Sound: true, IdleLimit: 5, Continuous: true})
	a.act(toggle, now)
	var transitions int
	for second := 1; second <= 8*60*60; second++ {
		now = now.Add(time.Second)
		if a.tick(now) {
			transitions++
			if a.notice == nil || a.notice.preview || a.notice.phase != transitions%3 {
				t.Fatalf("unexpected reminder at second %d", second)
			}
			a.act(dismiss, now)
		}
	}
	if transitions != 24 || a.Phase != 0 || a.Left != 40*time.Minute {
		t.Fatalf("expected eight full hours, got %d transitions and %v remaining", transitions, a.Left)
	}
}
