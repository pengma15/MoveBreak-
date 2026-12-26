package main

import "time"

// Cycle runs on the UI thread. Phases 0, 1, 2 are sitting, standing and
// stepping. Deadlines use Go's monotonic clock when passed time.Now(), so
// delayed UI callbacks and changes to the wall clock don't skew the count.
type Cycle struct {
	Minutes [3]int
	Phase   int
	Running bool
	Left    time.Duration
	Total   time.Duration

	deadline time.Time
	delayed  bool
}

func NewCycle(minutes [3]int) *Cycle {
	c := &Cycle{Minutes: minutes}
	c.Reset()
	return c
}

func (c *Cycle) scheduledLength() time.Duration {
	return time.Duration(c.Minutes[c.Phase]) * time.Minute
}

func (c *Cycle) Reset() {
	*c = Cycle{Minutes: c.Minutes}
	c.Total = c.scheduledLength()
	c.Left = c.Total
}

func (c *Cycle) start(now time.Time) {
	c.Running = true
	c.deadline = now.Add(c.Left)
}

// Tick reports a transition exactly once. A late callback starts one fresh
// phase so a long interruption never triggers a burst of reminders.
func (c *Cycle) Tick(now time.Time) bool {
	if !c.Running {
		return false
	}
	if !now.Before(c.deadline) {
		c.Next(now)
		return true
	}
	c.Left = c.deadline.Sub(now)
	return false
}

func (c *Cycle) Toggle(now time.Time) {
	if c.Running {
		c.Tick(now)
		c.Running = false
		return
	}
	c.start(now)
}

// Next can also start the next phase directly from the paused state.
func (c *Cycle) Next(now time.Time) {
	c.Phase = (c.Phase + 1) % len(c.Minutes)
	c.delayed = false
	c.Total = c.scheduledLength()
	c.Left = c.Total
	c.start(now)
}

// Delay is the snooze action on the transition notice. Stay with the
// previous activity for five minutes, then retry the new phase in full.
func (c *Cycle) Delay(now time.Time) {
	if !c.delayed {
		c.Phase = (c.Phase + len(c.Minutes) - 1) % len(c.Minutes)
	}
	c.delayed = true
	c.Total = 5 * time.Minute
	c.Left = c.Total
	c.start(now)
}

// Apply preserves elapsed active time. If a shorter setting would have
// expired, leave one second for the UI to finish handling the edit before
// Tick emits the reminder. A pending snooze always keeps its own deadline.
func (c *Cycle) Apply(minutes [3]int, now time.Time) {
	c.Minutes = minutes
	if c.Running {
		c.Left = c.deadline.Sub(now)
	}
	if c.delayed {
		if c.Left < 0 {
			c.Left = 0
		}
		return
	}
	elapsed := c.Total - c.Left
	c.Total = c.scheduledLength()
	c.Left = c.Total - elapsed
	if c.Left < time.Second {
		c.Left = time.Second
	}
	if c.Running {
		c.start(now)
	}
}
