package main

import "fmt"

// Recompute totals from the per-process observations. Incomplete samples
// cannot prove the simultaneous budget even if each PID appeared once.
func checkTrace(r *report) error {
	if r.IntervalUS != 10000 || len(r.Trace) == 0 || len(r.Unobserved) != 0 || len(r.Controllers) != 5 || r.SkippedTicks < 0 {
		return fmt.Errorf("incomplete sampling setup")
	}
	observed := map[uint32]bool{}
	var last, gap int64
	var peakWS, peakPrivate uint64
	var empty int
	var together, after bool
	for i, s := range r.Trace {
		if s.AtUS <= last || s.Missing != 0 {
			return fmt.Errorf("invalid or incomplete sample %d", i)
		}
		gap = max(gap, s.AtUS-last)
		last = s.AtUS
		var ws, private uint64
		seen := map[uint32]bool{}
		for _, p := range s.Processes {
			if seen[p.PID] || p.PID == 0 || p.WS == 0 || p.Private == 0 {
				return fmt.Errorf("invalid PID reading at sample %d", i)
			}
			seen[p.PID], observed[p.PID] = true, true
			ws += uint64(p.WS)
			private += uint64(p.Private)
			if ws > 100000000 || private > 100000000 {
				return fmt.Errorf("budget exceeded at sample %d", i)
			}
		}
		if len(seen) == 0 {
			empty++
			if s.Stage != "startup" && s.Stage != "shutdown" {
				return fmt.Errorf("no process during %s", s.Stage)
			}
		}
		if ws != uint64(s.WS) || private != uint64(s.Private) {
			return fmt.Errorf("sample %d does not match PID totals", i)
		}
		if s.Stage == "manager" && seen[r.ManagerPID] && seen[r.ServerPID] {
			together = true
		}
		if s.Stage == "after-close" {
			if seen[r.ManagerPID] || !seen[r.ServerPID] {
				return fmt.Errorf("unexpected process state after closing manager")
			}
			after = true
		}
		peakWS = max(peakWS, ws)
		peakPrivate = max(peakPrivate, private)
	}
	for _, pid := range r.Controllers {
		if !observed[pid] {
			return fmt.Errorf("unobserved controller %d", pid)
		}
	}
	if !together || !after || empty != r.NoProcessSamples || gap != r.MaxGapUS || r.ElapsedUS < last || uint64(r.WSBytes) != peakWS || uint64(r.PrivateBytes) != peakPrivate || !r.WSWithinBudget || !r.PrivateWithinBudget {
		return fmt.Errorf("trace disagrees with summary or lifecycle")
	}
	return nil
}
