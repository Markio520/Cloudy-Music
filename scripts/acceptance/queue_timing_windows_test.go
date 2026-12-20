package acceptance

import (
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const queuePeriod = 200 * time.Millisecond

// All timestamps are monotonic offsets from play_files. A tick is the
// scheduled time, not the time the goroutine actually woke up. Count gaps
// between delivered ticker timestamps, not slow calls as missing samples.
type queueSpan struct {
	start, end, call, gap, responseGap, late time.Duration
	skipped                                  int
}

type queueStats struct {
	count, skipped                                        int
	first, last, maxGap, maxResponseGap, maxCall, maxLate time.Duration
}

func (s *queueStats) add(v queueSpan) {
	if s.count == 0 {
		s.first = v.start
	}
	s.count++
	s.skipped += v.skipped
	s.last = v.end
	s.maxGap = max(s.maxGap, v.gap)
	s.maxResponseGap = max(s.maxResponseGap, v.responseGap)
	s.maxCall = max(s.maxCall, v.call)
	s.maxLate = max(s.maxLate, v.late)
}

func (s queueStats) String() string {
	return fmt.Sprintf("n=%d first=%v last=%v max_start_gap=%v max_response_gap=%v max_call=%v max_late=%v skipped_ticks=%d", s.count, s.first, s.last, s.maxGap, s.maxResponseGap, s.maxCall, s.maxLate, s.skipped)
}

type queueClock struct {
	epoch, prevTick, prevStart, prevEnd time.Time
	total, section                      queueStats
}

func (c *queueClock) record(tick, start, end time.Time) queueSpan {
	v := queueSpan{start: start.Sub(c.epoch), end: end.Sub(c.epoch), call: end.Sub(start), late: max(0, start.Sub(tick))}
	if !c.prevTick.IsZero() {
		v.gap = start.Sub(c.prevStart)
		v.responseGap = end.Sub(c.prevEnd)
		v.skipped = max(0, int((tick.Sub(c.prevTick)+queuePeriod/2)/queuePeriod)-1)
	}
	c.prevTick, c.prevStart, c.prevEnd = tick, start, end
	c.total.add(v)
	c.section.add(v)
	return v
}

type queueMemoryStats struct {
	clock                 queueClock
	missing               int
	ws, lifetime, private uintptr
}

type queueMeter struct {
	mu         sync.Mutex
	stats      queueMemoryStats
	stop, done chan struct{}
}

// Never block sampling on the automation socket, logging, or UI thread.
// The caller joins the worker before quitting or closing the process handle.
func startQueueMeter(epoch time.Time, read func() (counters, bool)) *queueMeter {
	m := &queueMeter{stop: make(chan struct{}), done: make(chan struct{})}
	m.stats.clock.epoch = epoch
	tick := time.NewTicker(queuePeriod)
	go func() {
		defer close(m.done)
		defer tick.Stop()
		for {
			select {
			case <-m.stop:
				return
			case due := <-tick.C:
				start := time.Now()
				c, ok := read()
				end := time.Now()
				m.mu.Lock()
				s := &m.stats
				s.clock.record(due, start, end)
				if !ok || c.ws == 0 || c.private == 0 {
					s.missing++
				} else {
					s.ws = max(s.ws, c.ws)
					s.lifetime = max(s.lifetime, c.peakWS)
					s.private = max(s.private, c.private)
				}
				m.mu.Unlock()
			}
		}
	}()
	return m
}

func (m *queueMeter) section() queueMemoryStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	stats := m.stats
	m.stats.clock.section = queueStats{}
	return stats
}

func (m *queueMeter) finish() queueMemoryStats {
	close(m.stop)
	<-m.done
	return m.stats
}

func TestQueueSamplingDuringBlockedPoll(t *testing.T) {
	// A virtual clock blocks one poll for five seconds. No executable, real
	// device, network connection, or changes to the packaged queue are needed.
	synctest.Test(t, func(t *testing.T) {
		epoch := time.Now()
		meter := startQueueMeter(epoch, func() (counters, bool) {
			return counters{ws: 2, peakWS: 3, private: 4}, true
		})
		tick := time.NewTicker(queuePeriod)
		defer tick.Stop()
		clock := queueClock{epoch: epoch}
		for i := 0; i < 3; i++ {
			due := <-tick.C
			request := time.Now()
			if i == 0 {
				time.Sleep(5 * time.Second)
			}
			clock.record(due, request, time.Now())
		}
		synctest.Wait()
		sample := meter.finish()
		t.Logf("virtual pause=5s poll={%v} memory={%v}", clock.total, sample.clock.total)
		if clock.total.maxCall != 5*time.Second || clock.total.maxGap != 5*time.Second || clock.total.skipped != 24 {
			t.Error("lost delayed poll or skipped ticks")
		}
		if m := sample.clock.total; m.count != 27 || m.skipped != 0 || m.maxGap != queuePeriod || sample.missing != 0 || sample.lifetime != 3 || sample.private != 4 {
			t.Error("poll stalled independent sampler")
		}
	})
}
