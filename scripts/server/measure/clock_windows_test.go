package main

import (
	"testing"
	"time"
)

func TestSampleClockAdvances(t *testing.T) {
	c := newSampleClock()
	last := c.elapsedUS()
	for range 25 {
		time.Sleep(time.Millisecond)
		now := c.elapsedUS()
		if now <= last {
			t.Fatalf("non-increasing sample time: %d then %d", last, now)
		}
		last = now
	}
	t.Logf("counter=%dHz elapsed=%dus", c.frequency, last)
}
