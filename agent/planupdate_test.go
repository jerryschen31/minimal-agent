package agent

import (
	"strings"
	"testing"

	"github.com/jerryschen31/minimal-agent/plan"
	"github.com/jerryschen31/minimal-agent/state"
)

// updatePlans returns an old plan and its update for the updateSummary tests: t1, t2 kept, t3 changed, t4 kept, t5
// removed, t6 added (after t3).
func updatePlans(t *testing.T) (old, p plan.Plan) {
	t.Helper()
	read := func(s string) plan.Plan {
		pl, _, err := plan.Cleanup([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return pl
	}
	old = read("---\nplan_version: 1\n---\n# Plan: Nibbles\n\n## Tasks\n\n" +
		"### t1: Page\n\nMake index.html.\n\n" +
		"### t2: Style\ndepends: t1\n\nAdd CSS.\n\n" +
		"### t3: Game logic\ndepends: t1\n\nWrite game.js.\n\n" +
		"### t4: Test gameplay\ndepends: t3\n\nPlay it.\n\n" +
		"### t5: Polish\ndepends: t4\n\nTidy up.\n")
	p = read("---\nplan_version: 2\n---\n# Plan: Nibbles\n\n## Tasks\n\n" +
		"### t1: Page\n\nMake index.html.\n\n" +
		"### t2: Style\ndepends: t1\n\nAdd CSS.\n\n" +
		"### t3: Game logic\ndepends: t1\nreason: add a pause key (P)\n\nWrite game.js with a pause key.\n\n" +
		"### t4: Test gameplay\ndepends: t3\n\nPlay it.\n\n" +
		"### t6: High scores\ndepends: t3\nreason: the objective asks for a top-5 list\n\nAdd a high-score table.\n")
	return old, p
}

//   - Verify the update summary of a plan that ran: t1, t2 skipped; t3 changed so it and every task after it run (t4
//     "runs again after t3", t6 new); removed t5 says it ran and its files stay, with the reason passed in; "Next run"
//     counts match tasksToRun
func Test_Unit_UpdateSummary_AfterARun(t *testing.T) {
	old, p := updatePlans(t)
	done := func(task plan.Task, order int) state.TaskState {
		return state.TaskState{Status: state.TaskDone, DefHash: task.DefinitionHash(), Run: 1, FinishOrder: order}
	}
	st := state.PlanState{Tasks: map[string]state.TaskState{
		"t1": done(old.Tasks[0], 1), "t2": done(old.Tasks[1], 2), "t3": done(old.Tasks[2], 3),
		"t4": done(old.Tasks[3], 4), "t5": done(old.Tasks[4], 5),
	}}
	got := updateSummary(old, p, map[string]string{"t5": "folded into t4"}, st)
	want := "Plan 2 (Nibbles): 1 changed, 1 added, 1 removed, 3 kept\n" +
		"  = t1  Page                       done, skipped\n" +
		"  = t2  Style  (after t1)          done, skipped\n" +
		"  ~ t3  Game logic  (after t1)     done, runs again (changed)\n" +
		"        why: add a pause key (P)\n" +
		"  = t4  Test gameplay  (after t3)  done, runs again after t3\n" +
		"  + t6  High scores  (after t3)    new\n" +
		"        why: the objective asks for a top-5 list\n" +
		"  - t5  Polish  (after t4)         removed (done in run 0001; its files stay)\n" +
		"        why: folded into t4\n" +
		"Next run: 2 skipped, 3 run.\n"
	if got != want {
		t.Errorf("updateSummary =\n%s\nwant\n%s", got, want)
	}
}

// - Verify a plan that never ran shows no statuses and no "Next run" line, only the changes and their reasons
func Test_Unit_UpdateSummary_NeverRan(t *testing.T) {
	old, p := updatePlans(t)
	got := updateSummary(old, p, nil, state.PlanState{})
	want := "Plan 2 (Nibbles): 1 changed, 1 added, 1 removed, 3 kept\n" +
		"  = t1  Page\n" +
		"  = t2  Style  (after t1)\n" +
		"  ~ t3  Game logic  (after t1)\n" +
		"        why: add a pause key (P)\n" +
		"  = t4  Test gameplay  (after t3)\n" +
		"  + t6  High scores  (after t3)\n" +
		"        why: the objective asks for a top-5 list\n" +
		"  - t5  Polish  (after t4)\n"
	if got != want {
		t.Errorf("updateSummary =\n%s\nwant\n%s", got, want)
	}
}

//   - Verify the other statuses: failed, interrupted, cut off by a crash (running), and "not run yet" for a kept task
//     with no history while others have one
func Test_Unit_UpdateSummary_OtherStatuses(t *testing.T) {
	_, p := updatePlans(t)
	st := state.PlanState{Tasks: map[string]state.TaskState{
		"t1": {Status: state.TaskFailed, Run: 2, FinishOrder: 1},
		"t2": {Status: state.TaskInterrupted, Run: 2},
		"t3": {Status: state.TaskRunning, Run: 2},
	}}
	got := updateSummary(p, p, nil, st)
	for _, want := range []string{
		"= t1  Page                       failed\n",
		"= t2  Style  (after t1)          interrupted\n",
		"= t3  Game logic  (after t1)     cut off by a crash\n",
		"= t4  Test gameplay  (after t3)  not run yet\n",
		"Plan 2 (Nibbles): no task changes, 5 kept\n",
		"Next run: 0 skipped, 5 run.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("updateSummary lacks %q:\n%s", want, got)
		}
	}
}
