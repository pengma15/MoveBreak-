package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"
)

func TestFirstLaunchAndLanguageMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, test := range []struct {
		lang uint16
		want string
	}{
		{0x0804, "zh-CN"}, {0x1004, "zh-CN"}, {0x0404, "zh-CN"}, {0x0409, "en"}, {0x0407, "en"}, {0, "en"},
	} {
		if p := loadUserPreferences(path, test.lang); p.Language != test.want {
			t.Fatalf("%x got %q", test.lang, p.Language)
		}
	}
	old := []byte(`{"minutes":[37,12,4],"sound":false,"idle_minutes":10,"continuous":true}`)
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	a := newApp(loadUserPreferences(path, 0x0409))
	if a.en || a.Minutes != [3]int{37, 12, 4} || a.sound || a.idleLimit != 10 || a.idleMinutes != 0 {
		t.Fatalf("v1.1 migration: %+v", a.prefs())
	}
	for i, langID := range []uint16{0x0804, 0x0409} {
		a.act(languageToggle, time.Unix(5000, 0))
		if !a.dirtyPrefs || a.en != (i == 0) {
			t.Fatal("switch must persist immediately")
		}
		before := a.prefs()
		if err := before.save(path); err != nil {
			t.Fatal(err)
		}
		a = newApp(loadUserPreferences(path, langID))
		if a.prefs() != before {
			t.Fatal("system language overrode an explicit choice")
		}
	}
}

func TestSwitchPreservesDraftAndClock(t *testing.T) {
	now := time.Unix(7000, 0)
	a := smartApp()
	a.launch(now, false, 0)
	now = now.Add(2 * time.Minute)
	a.tick(now)
	a.act(settings, now)
	a.act(idle15, now)
	a.act(field1, now)
	a.editKey('2')
	current := *a.Cycle
	a.act(languageToggle, now)
	if !a.settings || a.field != 1 || a.entry != "2" || a.draftIdle != 15 || !a.en || *a.Cycle != current {
		t.Fatal("lost timer or editor state")
	}
	a.editKey('7')
	if a.draft[1] != 27 || a.prefs().Minutes[1] != 15 || a.prefs().IdleLimit == 15 {
		t.Fatal("unsaved edits were committed or lost")
	}
	a.act(cancel, now)
	if !a.en || a.Minutes != standard {
		t.Fatal("cancel should discard draft only")
	}
	a.tick(now.Add(time.Minute))
	checkCycle(t, a.Cycle, 0, true, 37*time.Minute, 40*time.Minute)
	now = now.Add(time.Minute)
	a.act(toggle, now)
	a.act(languageToggle, now)
	checkCycle(t, a.Cycle, 0, false, 37*time.Minute, 40*time.Minute)
}

func hasHan(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
}
func TestLanguageControlsAndRenderedViews(t *testing.T) {
	now := time.Unix(9999, 0)
	for _, scale := range []float64{1, 1.25, 1.5, 1.75, 2} {
		c := canvasFor(mainW, mainH, scale)
		a := smartApp()
		a.login = true
		a.tray = true
		a.launch(now, false, 0)
		for _, view := range []action{sit, stand, step, settings} {
			a.act(view, now)
			for i := 0; i < 2; i++ {
				c.mainView(a, now)
				if a.en {
					for _, l := range c.labels {
						if hasHan(l.value) && l.value != "中文" {
							t.Fatalf("missing English translation %q", l.value)
						}
					}
				}
				pressed := false
				for _, l := range c.labels {
					if l.value != a.tr("EN", "中文") {
						continue
					}
					id := c.at(c.xy(c.px(l.x+l.w/2), c.px(l.y+l.h/2)))
					if id != languageToggle {
						t.Fatal("unreachable language control")
					}
					before := a.en
					a.act(id, now)
					if a.en == before {
						t.Fatal("language switch inactive")
					}
					pressed = true
					break
				}
				if !pressed {
					t.Fatal("missing language switch")
				}
			}
		}
	}
}
func TestLanguageChangeWhileNotifying(t *testing.T) {
	now := time.Unix(12345, 0)
	a := smartApp()
	a.launch(now, false, 0)
	c := canvasFor(noteW, noteH, 1)
	for _, p := range []int{1, 2, 0} {
		now = now.Add(a.Left)
		if !a.tick(now) {
			t.Fatal("missing reminder")
		}
		active := a.notice
		cycle := *a.Cycle
		for i := 0; i < 2; i++ {
			a.act(languageToggle, now)
			c.notification(a.notice, a)
			if a.notice != active || cycle != *a.Cycle {
				t.Fatal("switch changed live notice or timer")
			}
			if len(c.hits) != 2 || a.Phase != p {
				t.Fatal("incomplete notification")
			}
			if a.en && !strings.Contains(c.labels[1].value, englishNames[p][:2]) {
				t.Fatal("wrong phase")
			}
			if l := c.labels[len(c.labels)-1]; l.value != a.tr("知道了", "Got it") {
				t.Fatalf("wrong action %s", l.value)
			}
			if a.en {
				for _, l := range c.labels {
					if hasHan(l.value) {
						t.Fatalf("unexpected Chinese in notification %q", l.value)
					}
				}
			}
		}
	}
}

func TestLanguageSwitchInTray(t *testing.T) {
	a := smartApp()
	now := time.Unix(14000, 0)
	a.launch(now, false, 0)
	for i := 0; i < 2; i++ {
		if hasHan(a.trayTip()) == a.en || hasHan(a.windowTitle()) == a.en {
			t.Fatal("tray tooltip or title in wrong language")
		}
		var buttons int
		for _, item := range a.trayItems() {
			if item.id == languageToggle {
				buttons++
				continue
			}
			if item.id != nothing && hasHan(item.name) == a.en {
				t.Fatalf("wrong menu language %q", item.name)
			}
		}
		if buttons != 1 {
			t.Fatal("missing or duplicate language command")
		}
		a.act(languageToggle, now)
	}
}
