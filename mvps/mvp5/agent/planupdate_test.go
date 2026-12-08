package agent

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jerryschen31/minimal-agent/mvp5/agent/planner"
	"github.com/jerryschen31/minimal-agent/mvp5/model"
	"github.com/jerryschen31/minimal-agent/mvp5/model/modeltest"
	"github.com/jerryschen31/minimal-agent/mvp5/objective"
	"github.com/jerryschen31/minimal-agent/mvp5/plan"
	"github.com/jerryschen31/minimal-agent/mvp5/state"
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

// ---- plan mode: updating a stale plan ----

// oldObjective is what the stale plan in these tests was made from; the fixture's objective is countObjective.
var oldObjective = objective.Objective{ObjText: "Count lines."}

// updateArgsFor returns update_plan arguments that keep t1, change t2 and add a task with ID addID.
func updateArgsFor(addID string) string {
	return `{"operations":[{"op":"keep","id":"t1"},` +
		`{"op":"change","id":"t2","reason":"test word counts","task":{"title":"Test word counts","depends":["t1"],` +
		`"needs":"run go test","done_when":"go test passes","body":"Run go test on three sample files."}},` +
		`{"op":"add","id":"` + addID + `","reason":"the objective asks for a file","task":{"title":"Read a file",` +
		`"depends":["t1"],"needs":"write files in the working directory","done_when":"wc reads a file","body":"Add a file argument."}}]}`
}

// newStaleFixture returns a plan-mode fixture whose objective (countObjective) changed since its plan was made, with a
// temporary state folder; it returns the objective's path, the plan's path, and the plan file's bytes.
func newStaleFixture(t *testing.T) (*chatSessionFixture, string, string, []byte) {
	t.Helper()
	fx, _, path := newFlagPlanFixture(t, countObjective)
	fx.Session.Config.StateDir = filepath.Join(t.TempDir(), "state")
	before := writePlanFor(t, path, oldObjective, validPlanArgs)
	return fx, path, plan.PathFor(path), before
}

// writeRunHistory records one finished run of the plan at planPath in stateDir in which the tasks done finished, in
// that order; an ID not in the plan is recorded with a made-up hash (a task of an older version).
func writeRunHistory(t *testing.T, stateDir, planPath string, done ...string) {
	t.Helper()
	p := readPlanFile(t, planPath)
	home, err := state.OpenHome(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := state.NewPlanRef(p.PlanID, planPath)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(planPath)
	j, _, err := home.NewRun(state.Manifest{PlanID: p.PlanID, PlanPath: ref.Path}, data, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	for _, id := range done {
		hash := "sha256:older-version"
		for _, task := range p.Tasks {
			if task.ID == id {
				hash = task.DefinitionHash()
			}
		}
		if err := j.Append(state.EventTaskStarted, id, state.TaskStarted{Attempt: 1}); err != nil {
			t.Fatal(err)
		}
		if err := j.Append(state.EventTaskFinished, id, state.TaskFinished{Status: state.TaskDone, DefHash: hash}); err != nil {
			t.Fatal(err)
		}
	}
	if err := j.Append(state.EventRunEnded, "", state.RunEnded{Reason: state.StopDone}); err != nil {
		t.Fatal(err)
	}
}

// lockPlan takes the lock of the plan at planPath in stateDir, as a run would; it returns the unlock function, or the
// error when the lock is held.
func lockPlan(t *testing.T, stateDir, planPath string) (func() error, error) {
	t.Helper()
	home, err := state.OpenHome(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := state.NewPlanRef(readPlanFile(t, planPath).PlanID, planPath)
	if err != nil {
		t.Fatal(err)
	}
	return home.Lock(ref)
}

//   - Verify a stale plan with no history is updated: the planner gets UpdatePrompt and UpdateMessage (first new ID t3),
//     the changed and added tasks are shown in full, then the summary and "Accept this update?"; accepting writes the
//     plan with the same plan_id, version 2, t1 byte for byte, then asks "Run now?"; the lock is free afterwards
func Test_Unit_PlanMode_UpdatesStalePlan(t *testing.T) {
	fx, _, planPath, before := newStaleFixture(t)
	old := readPlanFile(t, planPath)
	fx.Provider.Script = []model.ChatMessage{modeltest.AssistantToolCall("u1", "update_plan", updateArgsFor("t3"))}
	if err := runPlanModeWith(t, fx, "y\nn\n"); err != nil {
		t.Fatalf("planMode: %v\n%s", err, fx.Out.String())
	}
	if len(fx.Provider.Calls) != 1 {
		t.Fatalf("model calls = %d, want 1", len(fx.Provider.Calls))
	}
	call := fx.Provider.Calls[0]
	if call[0].Content != planner.UpdatePrompt || len(call) != 2 || !strings.Contains(call[1].Content, "New tasks start at t3.") ||
		!strings.Contains(call[1].Content, "- t1: not run") {
		t.Errorf("planner request = %d messages, first message:\n%s", len(call), call[len(call)-1].Content)
	}
	p := readPlanFile(t, planPath)
	if p.PlanID != old.PlanID || p.Version != 2 || len(p.Tasks) != 3 || p.Tasks[0].Markdown() != old.Tasks[0].Markdown() ||
		p.ObjectiveHash != countObjective.Hash() {
		t.Errorf("updated plan: id %q (was %q), version %d, %d tasks, t1 same %v", p.PlanID, old.PlanID, p.Version,
			len(p.Tasks), p.Tasks[0].Markdown() == old.Tasks[0].Markdown())
	}
	if bytes.Equal(before, []byte(p.Markdown())) {
		t.Error("the plan file did not change")
	}
	out := fx.Out.String()
	for _, want := range []string{
		"Updating the plan " + planPath + " for the changed objective ...",
		"### t2: Test word counts\ndepends: t1\nreason: test word counts",
		"### t3: Read a file",
		"Plan 2 (Word counter): 1 changed, 1 added, 1 kept",
		"Accept this update? [Y/n]: ",
		"Wrote " + planPath + " (version 2, 3 tasks).",
		"Run now? [y/N]: ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "### t1: Write wc.go") {
		t.Errorf("the kept task t1 was shown in full:\n%s", out)
	}
	if unlock, err := lockPlan(t, fx.Session.Config.StateDir, planPath); err != nil {
		t.Errorf("the plan's lock is still held: %v", err)
	} else {
		unlock()
	}
}

//   - Verify the run history is used: the first message says t1 and t2 are done, update_plan refuses an ID an earlier
//     run had (t5, a task of an older version) and the planner's second call (t6) passes; the summary says t1 is
//     skipped, changed t2 runs again, and counts the next run
func Test_Unit_PlanMode_UpdateUsesHistory(t *testing.T) {
	fx, _, planPath, _ := newStaleFixture(t)
	writeRunHistory(t, fx.Session.Config.StateDir, planPath, "t5", "t1", "t2")
	fx.Provider.Script = []model.ChatMessage{
		modeltest.AssistantToolCall("u1", "update_plan", updateArgsFor("t5")),
		modeltest.AssistantToolCall("u2", "update_plan", updateArgsFor("t6")),
	}
	if err := runPlanModeWith(t, fx, "y\nn\n"); err != nil {
		t.Fatalf("planMode: %v\n%s", err, fx.Out.String())
	}
	first := fx.Provider.Calls[0][1].Content
	if !strings.Contains(first, "- t1: done\n- t2: done") || !strings.Contains(first, "New tasks start at t6.") {
		t.Errorf("first message lacks t1's status or the next ID:\n%s", first)
	}
	second := fx.Provider.Calls[1]
	if last := second[len(second)-1]; !strings.Contains(last.Content, "t5 is already used") {
		t.Errorf("the planner was not told t5 is used: %q", last.Content)
	}
	out := fx.Out.String()
	for _, want := range []string{"done, skipped", "done, runs again (changed)", "Next run: 1 skipped, 2 run."} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if ids := readPlanFile(t, planPath).Tasks; len(ids) != 3 || ids[2].ID != "t6" {
		t.Errorf("tasks = %+v, want t1 t2 t6", ids)
	}
}

//   - Verify a plan whose lock a run holds is not updated: an error saying a run is in progress, no model call, the
//     plan file unchanged
func Test_Unit_PlanMode_UpdateRefusedDuringRun(t *testing.T) {
	fx, _, planPath, before := newStaleFixture(t)
	unlock, err := lockPlan(t, fx.Session.Config.StateDir, planPath)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	err = runPlanModeWith(t, fx, "")
	if err == nil || !strings.Contains(err.Error(), "in progress") || !strings.Contains(err.Error(), "can't be updated while it runs") {
		t.Errorf("err = %v, want a run-in-progress error", err)
	}
	if len(fx.Provider.Calls) != 0 {
		t.Errorf("model calls = %d, want none", len(fx.Provider.Calls))
	}
	if after, _ := os.ReadFile(planPath); !bytes.Equal(after, before) {
		t.Error("the plan file changed")
	}
}

//   - Verify declining an update (no to accept, no to chat) leaves the plan unchanged, says how to plan again, and
//     releases the lock
func Test_Unit_PlanMode_UpdateDeclined(t *testing.T) {
	fx, path, planPath, before := newStaleFixture(t)
	fx.Provider.Script = []model.ChatMessage{modeltest.AssistantToolCall("u1", "update_plan", updateArgsFor("t3"))}
	if err := runPlanModeWith(t, fx, "n\nn\n"); err != nil {
		t.Fatalf("planMode: %v", err)
	}
	if after, _ := os.ReadFile(planPath); !bytes.Equal(after, before) {
		t.Error("the plan file changed")
	}
	if !strings.Contains(fx.Out.String(), noPlanLine(path)) {
		t.Errorf("output lacks %q:\n%s", noPlanLine(path), fx.Out.String())
	}
	if unlock, err := lockPlan(t, fx.Session.Config.StateDir, planPath); err != nil {
		t.Errorf("the plan's lock is still held: %v", err)
	} else {
		unlock()
	}
}

//   - Verify a planner that answers with text is reminded with UpdateReminder, and still no update_plan call after the
//     reminders is an error; the plan is unchanged
func Test_Unit_PlanMode_UpdateReminder(t *testing.T) {
	fx, _, planPath, before := newStaleFixture(t)
	fx.Provider.Script = []model.ChatMessage{
		modeltest.AssistantText("I will update it."), modeltest.AssistantText("Updating now."), modeltest.AssistantText("Done."),
	}
	err := runPlanModeWith(t, fx, "")
	if err == nil || !strings.Contains(err.Error(), "Done.") {
		t.Errorf("err = %v, want the no-plan error showing the last reply", err)
	}
	second := fx.Provider.Calls[1]
	if last := second[len(second)-1]; last.Content != planner.UpdateReminder {
		t.Errorf("second request ends with %q, want UpdateReminder", last.Content)
	}
	if after, _ := os.ReadFile(planPath); !bytes.Equal(after, before) {
		t.Error("the plan file changed")
	}
}

// - Verify -yes accepts the update without asking and runs it (ErrRunPlan)
func Test_Unit_PlanMode_UpdateYes(t *testing.T) {
	fx, _, planPath, _ := newStaleFixture(t)
	fx.Session.Config.AssumeYes = true
	fx.Provider.Script = []model.ChatMessage{modeltest.AssistantToolCall("u1", "update_plan", updateArgsFor("t3"))}
	err := runPlanModeWith(t, fx, "")
	if run, ok := errors.AsType[*ErrRunPlan](err); !ok || run.Path != planPath {
		t.Fatalf("err = %v, want ErrRunPlan for %s", err, planPath)
	}
	if strings.Contains(fx.Out.String(), "Accept this update?") {
		t.Errorf("-yes asked to accept:\n%s", fx.Out.String())
	}
	if p := readPlanFile(t, planPath); p.Version != 2 {
		t.Errorf("version = %d, want 2", p.Version)
	}
}

// rerunPlanArgs are propose_plan arguments for a three-task plan whose t3 acts outside the workdir.
const rerunPlanArgs = `{"title":"Word counter","summary":"Write, test, publish.","tasks":[` +
	`{"id":"t1","title":"Write wc.go","needs":"write files in the working directory","done_when":"wc.go exists","body":"Count words on stdin."},` +
	`{"id":"t2","title":"Test it","depends":["t1"],"needs":"run go test","done_when":"go test passes","body":"Run go test."},` +
	`{"id":"t3","title":"Publish it","depends":["t2"],"effects":"external","needs":"post to the web","done_when":"it is posted","body":"Post it."}]}`

// rerunUpdateArgs changes t1 and keeps t2 and t3, so both would run again after t1.
const rerunUpdateArgs = `{"operations":[{"op":"change","id":"t1","reason":"count lines too","task":{"title":"Write wc.go",` +
	`"needs":"write files in the working directory","done_when":"wc.go exists","body":"Count words and lines on stdin."}},` +
	`{"op":"keep","id":"t2"},{"op":"keep","id":"t3"}]}`

// newRerunFixture returns a stale-plan fixture for rerunPlanArgs whose tasks all ran (done in run 0001), with the
// planner scripted to answer rerunUpdateArgs; it returns the plan's path and the plan file's bytes.
func newRerunFixture(t *testing.T) (*chatSessionFixture, string, []byte) {
	t.Helper()
	fx, _, path := newFlagPlanFixture(t, countObjective)
	fx.Session.Config.StateDir = filepath.Join(t.TempDir(), "state")
	before := writePlanFor(t, path, oldObjective, rerunPlanArgs)
	planPath := plan.PathFor(path)
	writeRunHistory(t, fx.Session.Config.StateDir, planPath, "t1", "t2", "t3")
	fx.Provider.Script = []model.ChatMessage{modeltest.AssistantToolCall("u1", "update_plan", rerunUpdateArgs)}
	return fx, planPath, before
}

//   - Verify each done task the update would run again after t1 is asked about, default yes for t2 (workdir) and no
//     for t3 (external); a no writes "keep done:" into the plan, a yes writes nothing
func Test_Unit_PlanMode_UpdateAsksReruns(t *testing.T) {
	const kept = "not re-run after t1 changed (plan version 2)"
	tests := []struct {
		name, input    string
		keepT2, keepT3 string
	}{
		{"defaults: t2 runs, t3 kept", "\n\ny\nn\n", "", kept},
		{"t2 kept, t3 runs", "n\ny\ny\nn\n", kept, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx, planPath, _ := newRerunFixture(t)
			if err := runPlanModeWith(t, fx, tt.input); err != nil {
				t.Fatalf("planMode: %v\n%s", err, fx.Out.String())
			}
			out := fx.Out.String()
			for _, want := range []string{
				"t2: Test it (done in run 0001) runs again after t1. Run it again? [Y/n]: ",
				"t3: Publish it (effects: external, done in run 0001) runs again after t1. Run it again? [y/N]: ",
				"Accept this update? [Y/n]: ",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q:\n%s", want, out)
				}
			}
			p := readPlanFile(t, planPath)
			if p.Tasks[1].KeepDone != tt.keepT2 || p.Tasks[2].KeepDone != tt.keepT3 {
				t.Errorf("keep done: t2 %q, t3 %q; want %q, %q", p.Tasks[1].KeepDone, p.Tasks[2].KeepDone, tt.keepT2, tt.keepT3)
			}
		})
	}
}

// - Verify Ctrl+D at a re-run question writes nothing, and -yes asks nothing and keeps no task
func Test_Unit_PlanMode_UpdateRerunsEndOfInputAndYes(t *testing.T) {
	fx, planPath, before := newRerunFixture(t)
	if err := runPlanModeWith(t, fx, ""); err != nil {
		t.Fatalf("planMode: %v", err)
	}
	if after, _ := os.ReadFile(planPath); !bytes.Equal(after, before) {
		t.Errorf("Ctrl+D changed the plan file:\n%s", after)
	}

	fx, planPath, _ = newRerunFixture(t)
	fx.Session.Config.AssumeYes = true
	if _, ok := errors.AsType[*ErrRunPlan](runPlanModeWith(t, fx, "")); !ok {
		t.Fatalf("planMode with -yes: want *ErrRunPlan\n%s", fx.Out.String())
	}
	if out := fx.Out.String(); strings.Contains(out, "Run it again?") {
		t.Errorf("-yes asked:\n%s", out)
	}
	if p := readPlanFile(t, planPath); strings.Contains(p.Markdown(), "keep done:") {
		t.Errorf("-yes kept a task:\n%s", p.Markdown())
	}
}

//   - Verify the update summary is drawn after the re-run answers, so it matches the plan that is written: t2 answered
//     no shows "done, kept" and the next run counts it as skipped, and the summary comes after the last question
func Test_Unit_PlanMode_UpdateSummaryAfterReruns(t *testing.T) {
	fx, _, _ := newRerunFixture(t)
	if err := runPlanModeWith(t, fx, "n\n\ny\nn\n"); err != nil { // t2 no, t3 default no, accept, don't run
		t.Fatalf("planMode: %v\n%s", err, fx.Out.String())
	}
	out := fx.Out.String()
	lastQuestion := strings.Index(out, "t3: Publish it (effects: external")
	summary := strings.Index(out, "Plan 2 (Word counter)")
	if lastQuestion < 0 || summary < lastQuestion {
		t.Errorf("the summary is not after the re-run questions:\n%s", out)
	}
	for _, want := range []string{"done, kept (keep done)", "Next run: 2 skipped, 1 run."} {
		if !strings.Contains(out[max(summary, 0):], want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "runs again after t1\n") || strings.Contains(out, "Next run: 0 skipped") {
		t.Errorf("the summary still shows a re-run the answers ruled out:\n%s", out)
	}
}
