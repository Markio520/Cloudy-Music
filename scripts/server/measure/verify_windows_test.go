package main

import "testing"

func TestTraceCoverage(t *testing.T) {
	valid := func() *report {
		r := &report{ServerPID: 1, ManagerPID: 2, Controllers: []uint32{3, 4, 5, 6, 7}, IntervalUS: 10000, MaxGapUS: 10000, ElapsedUS: 20000, WSBytes: 70, PrivateBytes: 140, WSWithinBudget: true, PrivateWithinBudget: true}
		s := sample{AtUS: 10000, Stage: "manager", WS: 70, Private: 140}
		for pid := uint32(1); pid <= 7; pid++ {
			s.Processes = append(s.Processes, usage{PID: pid, WS: 10, Private: 20})
		}
		r.Trace = []sample{s, {AtUS: 20000, Stage: "after-close", Processes: s.Processes[:1], WS: 10, Private: 20}}
		return r
	}
	if err := checkTrace(valid()); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*report){
		func(r *report) { r.Trace[1].Missing = 1 },
		func(r *report) { r.Trace[0].Processes[2].PID = 1 },
		func(r *report) { r.Trace[0].Processes[2].Private = 100000000 },
		func(r *report) { r.Trace[0].Processes[2].WS = 100000000 },
		func(r *report) { r.Trace[0].Private-- },
		func(r *report) { r.MaxGapUS-- },
		func(r *report) { r.Trace[1].AtUS = r.Trace[0].AtUS },
		func(r *report) { r.Controllers[2] = 42 },
		func(r *report) { r.Trace[1].Stage = "idle" },
	} {
		r := valid()
		change(r)
		if checkTrace(r) == nil {
			t.Fatal("accepted invalid trace")
		}
	}
}
