package main

import (
	"fmt"
	"slices"
)

const memoryLimit = 100_000_000

// Recompute totals from the per-process observations. Incomplete samples
// cannot prove the simultaneous budget even if each PID appeared once.
func checkTrace(r *report) error {
	if r.IntervalUS != 10000 || len(r.Trace) == 0 || len(r.Unobserved) != 0 || len(r.Controllers) != 5 || r.SkippedTicks < 0 {
		return fmt.Errorf("incomplete sampling setup")
	}
	controllers := map[uint32]bool{}
	for _, pid := range r.Controllers {
		if _, exists := controllers[pid]; exists || pid == 0 || pid == r.ServerPID || pid == r.ManagerPID {
			return fmt.Errorf("ambiguous controller PID %d", pid)
		}
		controllers[pid] = false
	}
	summaries := map[string]peak{}
	lastStage := 0
	var last, gap int64
	var peakWS, peakPrivate uint64
	var empty int
	var together, after bool
	for i, s := range r.Trace {
		stage := slices.Index(stages, s.Stage)
		if stage < lastStage {
			return fmt.Errorf("unknown or out-of-order stage at sample %d", i)
		}
		lastStage = stage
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
			seen[p.PID] = true
			if _, ok := controllers[p.PID]; ok && s.Stage == "sync-ctl-backup" {
				controllers[p.PID] = true
			}
			if uint64(p.WS) > memoryLimit-ws || uint64(p.Private) > memoryLimit-private {
				return fmt.Errorf("budget exceeded at sample %d", i)
			}
			ws += uint64(p.WS)
			private += uint64(p.Private)
		}
		if len(seen) == 0 {
			empty++
		}
		if s.Stage != "startup" && s.Stage != "shutdown" && !seen[r.ServerPID] {
			return fmt.Errorf("server missing at sample %d", i)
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
		p := summaries[s.Stage]
		p.Samples++
		p.MaxProcesses = max(p.MaxProcesses, len(seen))
		p.WS = max(p.WS, s.WS)
		p.Private = max(p.Private, s.Private)
		summaries[s.Stage] = p
	}
	for pid, observed := range controllers {
		if !observed {
			return fmt.Errorf("unobserved controller %d", pid)
		}
	}
	if summaries["idle"].Samples == 0 || len(r.Peaks) != len(summaries) {
		return fmt.Errorf("incomplete stage coverage")
	}
	for stage, p := range summaries {
		if saved := r.Peaks[stage]; saved == nil || *saved != p {
			return fmt.Errorf("trace disagrees with %s summary", stage)
		}
	}
	if !together || !after || empty != r.NoProcessSamples || gap != r.MaxGapUS || r.ElapsedUS < last || uint64(r.WSBytes) != peakWS || uint64(r.PrivateBytes) != peakPrivate || !r.WSWithinBudget || !r.PrivateWithinBudget {
		return fmt.Errorf("trace disagrees with summary or lifecycle")
	}
	return nil
}
