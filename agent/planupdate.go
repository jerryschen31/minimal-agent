package agent

import (
	"fmt"

	"github.com/jerryschen31/minimal-agent/plan"
	"github.com/jerryschen31/minimal-agent/state"
)

// Plan updates (DECISIONS.md § 2026-12-03): when the objective changed, plan mode has the planner update the plan
// instead of making a new one, and shows the changes (updateSummary) before asking to accept them.

// updateSummary returns the summary of updating plan old to p: plan.UpdateSummary with each task's status in the next
// run, then "Next run: N skipped, M run." when the plan has run before.
//
// Notes:
//   - The statuses come from tasksToRun, the runner's own rule, so "skipped" and "runs again" are what the next run
//     will do (DECISIONS.md § 2026-12-03 — Plan update: the re-run rule).
//   - Status by task: "done, skipped"; "done, runs again after tN" (RerunAfter); "done, runs again (changed)";
//     "failed", "interrupted", "cut off by a crash"; "new" (added, never run); "not run yet". A removed task that ran
//     says "removed (done in run 0001; its files stay)": a removal undoes nothing.
//   - st with no tasks (the plan never ran) leaves the statuses and the "Next run" line out.
//   - why: a changed or added task's Reason; a removed task's reason is removedWhy[ID] (a removed task is not in p, so
//     its reason is passed in).
func updateSummary(old, p plan.Plan, removedWhy map[string]string, st state.PlanState) string {
	ran := len(st.Tasks) > 0
	steps, _ := tasksToRun(p, st)
	byID := map[string]taskStep{}
	skipped := 0
	for _, s := range steps {
		byID[s.Task.ID] = s
		if s.Skip {
			skipped++
		}
	}
	note := func(c plan.Change) plan.TaskNote {
		var n plan.TaskNote
		switch c.Kind {
		case plan.Changed, plan.Added:
			n.Why = c.Task.Reason
		case plan.Removed:
			n.Why = removedWhy[c.Task.ID]
		}
		if !ran {
			return n
		}
		ts, seen := st.Tasks[c.Task.ID]
		if c.Kind == plan.Removed {
			if seen {
				n.Status = fmt.Sprintf("removed (%s in run %04d; its files stay)", taskStatusWord(ts.Status), ts.Run)
			}
			return n
		}
		s := byID[c.Task.ID]
		switch {
		case s.Skip:
			n.Status = "done, skipped"
		case s.RerunAfter != "":
			n.Status = "done, runs again after " + s.RerunAfter
		case !seen && c.Kind == plan.Added:
			n.Status = "new"
		case !seen:
			n.Status = "not run yet"
		case ts.Status == state.TaskDone:
			n.Status = "done, runs again (changed)"
		default:
			n.Status = taskStatusWord(ts.Status)
		}
		return n
	}
	out := plan.UpdateSummary(p, plan.Diff(old, p), note)
	if ran {
		out += fmt.Sprintf("Next run: %d skipped, %d run.\n", skipped, len(steps)-skipped)
	}
	return out
}

// taskStatusWord returns how updateSummary names a task status: "cut off by a crash" for running (a run that never
// ended), otherwise the status itself ("done", "failed", "interrupted").
//
// Notes: none.
func taskStatusWord(s state.TaskStatus) string {
	if s == state.TaskRunning {
		return "cut off by a crash"
	}
	return string(s)
}
