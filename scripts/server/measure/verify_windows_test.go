package main

import "testing"

func TestTraceCoverage(t *testing.T) {
	valid := func() *report {
		r := &report{ServerPID: 1, ManagerPID: 2, Controllers: []uint32{3, 4, 5, 6, 7}, IntervalUS: 10000, MaxGapUS: 10000, ElapsedUS: 40000, WSBytes: 70, PrivateBytes: 140, WSWithinBudget: true, PrivateWithinBudget: true}
		var s sample
		for pid := uint32(1); pid <= 7; pid++ {
			s.Processes = append(s.Processes, usage{PID: pid, WS: 10, Private: 20})
		}
		r.Trace = []sample{
			{AtUS: 10000, Stage: "idle", Processes: s.Processes[:1], WS: 10, Private: 20},
			{AtUS: 20000, Stage: "sync-ctl-backup", Processes: append([]usage{s.Processes[0]}, s.Processes[2:]...), WS: 60, Private: 120},
			{AtUS: 30000, Stage: "manager", Processes: s.Processes, WS: 70, Private: 140},
			{AtUS: 40000, Stage: "after-close", Processes: s.Processes[:1], WS: 10, Private: 20},
		}
		r.Peaks = map[string]*peak{}
		for _, sample := range r.Trace {
			r.Peaks[sample.Stage] = &peak{Samples: 1, MaxProcesses: len(sample.Processes), WS: sample.WS, Private: sample.Private}
		}
		return r
	}
	if err := checkTrace(valid()); err != nil {
		t.Fatal(err)
	}
	// Opposite peaks on different ticks are independent. Both limits
	// include equality, but a single extra byte on either axis must fail.
	for _, delta := range [][2]uintptr{{0, 0}, {1, 0}, {0, 1}} {
		r := valid()
		ws, private := 100_000_000+delta[0], 100_000_000+delta[1]
		r.Trace[1].Processes[1].WS = ws - 50
		r.Trace[2].Processes[1].Private = private - 120
		r.Trace[1].WS, r.Peaks["sync-ctl-backup"].WS, r.WSBytes = ws, ws, ws
		r.Trace[2].Private, r.Peaks["manager"].Private, r.PrivateBytes = private, private, private
		if err := checkTrace(r); (err == nil) != (delta == [2]uintptr{}) {
			t.Errorf("unexpected budget result for %v: %v", delta, err)
		}
	}
	for i, change := range []func(*report){
		func(r *report) { r.Trace[1].Missing = 1 },
		func(r *report) { r.Trace[2].Processes[2].PID = 1 },
		func(r *report) { r.Trace[2].Processes[2].Private = 100000000 },
		func(r *report) { r.Trace[2].Processes[2].WS = 100000000 },
		func(r *report) { r.Trace[0].Private-- },
		func(r *report) { r.MaxGapUS-- },
		func(r *report) { r.Trace[1].AtUS = r.Trace[0].AtUS },
		func(r *report) { r.Controllers[2] = 42 },
		func(r *report) { r.Trace[3].Stage = "idle" },
		func(r *report) { r.Trace[1].Stage = "idle" },
		func(r *report) { r.Trace[0].Processes = []usage{{PID: 88, WS: 10, Private: 20}} },
		func(r *report) { r.Controllers[2] = r.Controllers[1] },
		func(r *report) { r.Peaks["idle"].Incomplete++ },
		func(r *report) { r.Peaks["manager"].WS-- },
		func(r *report) { r.Peaks["idle"].Samples++ },
		func(r *report) { r.Peaks["idle"] = nil },
		func(r *report) { r.Trace[1].Processes[2].PID = 99 },
	} {
		r := valid()
		change(r)
		if checkTrace(r) == nil {
			t.Errorf("accepted invalid trace %d", i)
		}
	}
}
