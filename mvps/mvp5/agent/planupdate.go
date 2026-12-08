package agent

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jerryschen31/minimal-agent/mvp5/agent/planner"
	"github.com/jerryschen31/minimal-agent/mvp5/plan"
	"github.com/jerryschen31/minimal-agent/mvp5/state"
)

// Plan updates (DECISIONS.md § 2026-12-03): when the objective changed, plan mode has the planner update the plan
// instead of making a new one, and shows the changes (updateSummary) before asking to accept them.

// updateSummary returns the summary of updating plan old to p: plan.UpdateSummary with each task's status in the next
// run, then "Next run: N skipped, M run." when the plan has run before.
//
// Notes:
//   - The statuses come from tasksToRun, the runner's own rule, so "skipped" and "runs again" are what the next run
//     will do (DECISIONS.md § 2026-12-03 — Plan update: the re-run rule).
//   - Status by task: "done, skipped"; "done, kept (keep done)" (Kept); "done, runs again after tN" (RerunAfter); "done, runs again (changed)";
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
		case s.Kept:
			n.Status = "done, kept (keep done)"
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

// planUpdate is a plan update in progress: the plan on disk, its run history, and the plan's lock, held from loading
// the history until the plan is written or plan mode gives up.
type planUpdate struct {
	path   string          // the plan file
	old    plan.Plan       // the plan as it is on disk (hand edits included)
	state  state.PlanState // its runs' history; no tasks when it never ran
	unlock func() error    // releases the plan's lock; nil once released
}

// startPlanUpdate opens the state folder, takes the lock of the plan old at path and loads its run history.
//
// Notes:
//   - Uses the same state calls as auto mode's openRun (ResolveStateDir, OpenHome, NewPlanRef, Lock, Load), so it finds
//     the same history: by plan_id, or by path for a plan without one. OpenHome creates the state folder if needed.
//   - [agent] The lock is held while updating so a run can't start on the plan halfway through an update, and an update
//     can't happen while a run is going (DECISIONS.md § 2026-12-03 — Plan update). A held lock is an error that says so;
//     nothing is written.
//   - An empty stateDir is an error: without the history the planner can't tell what is done.
func startPlanUpdate(cs *ChatSession, path string, old plan.Plan) (*planUpdate, error) {
	dir, err := cs.Config.ResolveStateDir()
	if err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, errors.New("stateDir is empty: updating a plan reads its run history from the state folder")
	}
	home, err := state.OpenHome(dir)
	if err != nil {
		return nil, err
	}
	ref, err := state.NewPlanRef(old.PlanID, path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	unlock, err := home.Lock(ref)
	if locked, ok := errors.AsType[*state.LockedError](err); ok {
		return nil, fmt.Errorf("%w; %s can't be updated while it runs: wait for the run to end, or stop it", locked, path)
	}
	if err != nil {
		return nil, err
	}
	st, err := home.Load(ref)
	if err != nil {
		unlock()
		return nil, err
	}
	return &planUpdate{path: path, old: old, state: st, unlock: unlock}, nil
}

// release releases the plan's lock; calling it again does nothing.
//
// Notes: none.
func (u *planUpdate) release() {
	if u.unlock != nil {
		u.unlock()
		u.unlock = nil
	}
}

// job returns the planner job that updates the plan for the saved objective in pd, and its update_plan tool (for the
// removed tasks' reasons once it accepts).
//
// Notes:
//   - A new tool each call: after the user turns an update down and revises the objective, the next update is for the
//     revised objective, from the same plan on disk.
//   - The history gives the tool the IDs earlier runs used (never given to a new task) and the first message each
//     task's status (taskStatusWord).
func (u *planUpdate) job(cs *ChatSession, pd *planModeDetails) (plannerJob, *planner.UpdatePlan) {
	tool := planner.NewUpdatePlan(u.old, *pd.Objective, cs.Config.MaxPlanTasks, slices.Sorted(maps.Keys(u.state.Tasks)))
	status := map[string]string{}
	for id, ts := range u.state.Tasks {
		status[id] = taskStatusWord(ts.Status)
	}
	return plannerJob{
		tool:     tool,
		prompt:   planner.UpdatePrompt,
		first:    planner.UpdateMessage(pd.ObjectivePath, *pd.Objective, u.old, status, tool.NextID()),
		reminder: planner.UpdateReminder,
		accepted: func() *plan.Plan { return tool.Accepted },
		label:    "Updating the plan " + u.path + " for the changed objective ...",
	}, tool
}

// changedTasks returns the changed and added tasks of p (compared with old) in full, as the plan file writes them,
// each followed by a blank line; "" when there are none.
//
// Notes:
//   - Kept tasks are left out: the user already reviewed them. Removed ones are only in the summary.
func changedTasks(old, p plan.Plan) string {
	var b strings.Builder
	for _, c := range plan.Diff(old, p) {
		if c.Kind == plan.Changed || c.Kind == plan.Added {
			b.WriteString(c.Task.Markdown() + "\n")
		}
	}
	return b.String()
}

// askReruns asks, for each done task that the update p would run again only because an earlier task runs
// (tasksToRun's RerunAfter), whether to run it again, and returns p with "keep done:" set on each task answered no.
//
// Notes:
//   - [agent] Asked here, in Go, not by the planner: tasksToRun knows exactly which tasks run again, and a model could
//     miss one (DECISIONS.md § 2026-12-03 — Re-runs ask first). Default yes for a task in the workdir (an earlier task
//     changed, so its output is likely stale), no for an external one (running it again repeats an email or a trade).
//   - One question at a time, the order worked out again after each no: a kept task may have been what made a later
//     one run (tasksToRun's finish-order check), so that one is then skipped and not asked.
//   - A no is written as "keep done: not re-run after tN changed (plan version V)"; it stays until the task changes.
//   - -yes asks nothing: tasks in the workdir run again; external ones are left to auto mode's run-time question
//     (askRerunExternal).
//   - Ctrl+D returns io.EOF (the caller writes nothing).
func askReruns(ctx context.Context, cs *ChatSession, reader promptReader, p plan.Plan, st state.PlanState) (plan.Plan, error) {
	if cs.Config.AssumeYes {
		return p, nil
	}
	p.Tasks = slices.Clone(p.Tasks)
	asked := map[string]bool{}
	for {
		steps, _ := tasksToRun(p, st)
		i := slices.IndexFunc(steps, func(s taskStep) bool { return s.RerunAfter != "" && !asked[s.Task.ID] })
		if i < 0 {
			return p, nil
		}
		s := steps[i]
		asked[s.Task.ID] = true
		t, def, hint, effects := s.Task, true, "[Y/n]", ""
		if t.External() {
			def, hint, effects = false, "[y/N]", "effects: external, "
		}
		answer, err := reader.AskLine(ctx, fmt.Sprintf("%s: %s (%sdone in run %04d) runs again after %s. Run it again? %s: ",
			t.ID, t.Title, effects, s.DoneRun, s.RerunAfter, hint))
		if err != nil {
			return p, err
		}
		if isYes(answer, def) {
			continue
		}
		at := slices.IndexFunc(p.Tasks, func(x plan.Task) bool { return x.ID == t.ID })
		p.Tasks[at].KeepDone = fmt.Sprintf("not re-run after %s changed (plan version %d)", s.RerunAfter, p.Version)
		fmt.Fprintf(cs.OutBuffer, "%s stays done; it runs again only once it changes.\n", t.ID)
	}
}
