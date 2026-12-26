package main

import (
	"testing"
	"time"
)

// Use explicit timestamps throughout so the tests need no sleeps, desktop
// session, or changes to the operating system clock.
func checkCycle(t *testing.T, c *Cycle, phase int, running bool, left, total time.Duration) {
	t.Helper()
	if c.Phase != phase || c.Running != running || c.Left != left || c.Total != total {
		t.Fatalf("got phase %d running %v left %v/%v, want phase %d running %v left %v/%v",
			c.Phase, c.Running, c.Left, c.Total, phase, running, left, total)
	}
}

func TestDefaultLoop(t *testing.T) {
	now := time.Unix(0, 0)
	minutes := [3]int{40, 15, 5}
	c := NewCycle(minutes)
	checkCycle(t, c, 0, false, 40*time.Minute, 40*time.Minute)
	c.Toggle(now)
	for i, duration := range minutes {
		total := time.Duration(duration) * time.Minute
		now = now.Add(total)
		if c.Tick(now.Add(-time.Millisecond)) {
			t.Fatal("early reminder")
		}
		checkCycle(t, c, i, true, time.Millisecond, total)
		if !c.Tick(now) || c.Tick(now) {
			t.Fatal("expected exactly one reminder at boundary")
		}
		next := (i + 1) % 3
		length := time.Duration(minutes[next]) * time.Minute
		checkCycle(t, c, next, true, length, length)
	}
}

func TestPauseBetweenTicksAndResume(t *testing.T) {
	now := time.Unix(0, 0)
	c := NewCycle([3]int{1, 2, 3})
	c.Toggle(now)
	c.Tick(now.Add(time.Second))
	c.Toggle(now.Add(1750 * time.Millisecond))
	remaining := time.Minute - 1750*time.Millisecond
	now = now.Add(24 * time.Hour)
	if c.Tick(now) {
		t.Fatal("advanced while paused")
	}
	checkCycle(t, c, 0, false, remaining, time.Minute)
	c.Toggle(now)
	if !c.Tick(now.Add(remaining)) {
		t.Fatal("lost partial second on pause")
	}
	checkCycle(t, c, 1, true, 2*time.Minute, 2*time.Minute)
}

func TestLateCallbackAndManualNext(t *testing.T) {
	now := time.Unix(0, 0)
	c := NewCycle([3]int{1, 2, 3})
	c.Next(now)
	checkCycle(t, c, 1, true, 2*time.Minute, 2*time.Minute)
	now = now.Add(72 * time.Hour)
	if !c.Tick(now) || c.Tick(now) {
		t.Fatal("late tick should emit exactly one reminder")
	}
	checkCycle(t, c, 2, true, 3*time.Minute, 3*time.Minute)
	c.Next(now)
	checkCycle(t, c, 0, true, time.Minute, time.Minute)
}

func TestApplyAndReset(t *testing.T) {
	now := time.Unix(0, 0)
	c := NewCycle([3]int{10, 5, 3})
	c.Apply([3]int{15, 5, 3}, now)
	checkCycle(t, c, 0, false, 15*time.Minute, 15*time.Minute)
	c.Toggle(now)
	now = now.Add(4 * time.Minute)
	c.Apply([3]int{20, 5, 3}, now)
	checkCycle(t, c, 0, true, 16*time.Minute, 20*time.Minute)
	c.Toggle(now)
	now = now.Add(time.Hour)
	c.Apply([3]int{5, 5, 3}, now)
	checkCycle(t, c, 0, false, time.Minute, 5*time.Minute)
	c.Toggle(now)
	c.Apply([3]int{2, 4, 5}, now)
	checkCycle(t, c, 0, true, time.Second, 2*time.Minute)
	if !c.Tick(now.Add(time.Second)) {
		t.Fatal("shortened phase did not alert")
	}
	checkCycle(t, c, 1, true, 4*time.Minute, 4*time.Minute)
	c.Reset()
	checkCycle(t, c, 0, false, 2*time.Minute, 2*time.Minute)
}

func TestDelayAndRepeatAcrossWraparound(t *testing.T) {
	now := time.Unix(0, 0)
	c := NewCycle([3]int{40, 15, 2})
	c.Next(now)
	c.Next(now)
	now = now.Add(2 * time.Minute)
	if !c.Tick(now) {
		t.Fatal("missing sit reminder")
	}
	for i := 0; i < 2; i++ {
		now = now.Add(10 * time.Second)
		c.Delay(now)
		checkCycle(t, c, 2, true, 5*time.Minute, 5*time.Minute)
		c.Apply([3]int{30, 10, 1}, now.Add(2*time.Minute))
		checkCycle(t, c, 2, true, 3*time.Minute, 5*time.Minute)
		now = now.Add(5 * time.Minute)
		if !c.Tick(now) {
			t.Fatal("missing reminder after snooze")
		}
		checkCycle(t, c, 0, true, 30*time.Minute, 30*time.Minute)
	}
	c.Delay(now)
	c.Reset()
	c.Apply([3]int{10, 10, 5}, now)
	checkCycle(t, c, 0, false, 10*time.Minute, 10*time.Minute)
}

func TestEditAsDelayExpires(t *testing.T) {
	now := time.Unix(0, 0)
	c := NewCycle([3]int{40, 15, 5})
	c.Next(now)
	c.Delay(now)
	// If the settings event races ahead of the timer event, do not show
	// a negative countdown or consume the reminder inside Apply.
	now = now.Add(5*time.Minute + time.Millisecond)
	c.Apply([3]int{30, 20, 5}, now)
	checkCycle(t, c, 0, true, 0, 5*time.Minute)
	if !c.Tick(now) {
		t.Fatal("missing reminder after delayed UI event")
	}
	checkCycle(t, c, 1, true, 20*time.Minute, 20*time.Minute)
}
