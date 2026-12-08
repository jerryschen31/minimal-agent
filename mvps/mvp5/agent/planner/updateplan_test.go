package planner

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jerryschen31/minimal-agent/mvp5/objective"
	"github.com/jerryschen31/minimal-agent/mvp5/plan"
	"github.com/jerryschen31/minimal-agent/mvp5/tools"
)

// currentPlan is the plan the update_plan tests update: version 1, a plan_id, task notes, a hand-added section, and
// t2 with a reason from the version that added it.
const currentPlan = `---
format: minagent-plan/v1
plan_id: 7f3a9c1e5b2d8046
objective: objective.md
objective_hash: sha256:old
plan_version: 1
---

# Plan: Word counter
Write it, then test it.

## Objective
### Objective
Build a word counter.

## Assumptions
- Go is installed

## Tasks
Work through these in order.

### t1: Write wc.go
needs: write files in the working directory
done when: wc.go exists

Count words on stdin.

### t2: Test it
depends: t1
reason: the objective asks for tests
needs: run go test
done when: go test passes

Run go test ./... and fix what fails.

### t3: Write a README
depends: t1
done when: README.md exists

Describe the CLI.

## Notes
Kept by hand.
`

// newObjective is the changed objective the update_plan tests update for.
var newObjective = objective.Objective{ObjText: "Build a word counter that also counts lines.", Instructions: "Use Go."}

// readCurrent reads currentPlan as plan mode would (through Cleanup).
func readCurrent(t *testing.T) plan.Plan {
	t.Helper()
	p, _, err := plan.Cleanup([]byte(currentPlan))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// newTask is a proposed task for change and add operations.
func newTask(title string, depends ...string) *proposedTask {
	return &proposedTask{Title: title, Depends: depends, Needs: "write files in the working directory",
		DoneWhen: title + " is done", Body: "Do " + title + "."}
}

// validUpdate keeps t1, changes t2, removes t3 and adds t5: it passes every check.
func validUpdate() updateArgs {
	return updateArgs{
		Assumptions: "- Go is installed\n- Lines end in \\n",
		Operations: []updateOp{
			{Op: "keep", ID: "t1"},
			{Op: "change", ID: "t2", Reason: "test line counts too", Task: newTask("Test words and lines", "t1")},
			{Op: "add", ID: "t5", Reason: "the objective asks for line counts", Task: newTask("Count lines", "t1")},
			{Op: "remove", ID: "t3", Reason: "no README asked for any more"},
		},
	}
}

// callUpdate marshals args and calls the tool with them.
func callUpdate(t *testing.T, tool *UpdatePlan, args any) (string, error) {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return tool.CallTool(context.Background(), raw)
}

//   - Verify a valid update: keep copies the task exactly and clears its reason (so its definition hash is unchanged),
//     change and add carry their reasons, the order follows the operations, remove records its reason
//   - Verify the front matter: the same plan_id, plan_version + 1, the new objective's hash and copy; title, summary,
//     task notes and the hand-added section are kept; assumptions are replaced
//   - Verify success ends the turn (tools.ErrEndTurn)
func Test_Unit_UpdatePlan_Valid(t *testing.T) {
	old := readCurrent(t)
	tool := NewUpdatePlan(old, newObjective, testMaxTasks, []string{"t4"}) // t4: an earlier version's task that ran
	_, err := callUpdate(t, tool, validUpdate())
	if !errors.Is(err, tools.ErrEndTurn) || tool.Accepted == nil {
		t.Fatalf("CallTool err = %v, accepted %v; want ErrEndTurn and a plan", err, tool.Accepted != nil)
	}
	p := *tool.Accepted
	var ids []string
	for _, task := range p.Tasks {
		ids = append(ids, task.ID)
	}
	if strings.Join(ids, " ") != "t1 t2 t5" {
		t.Errorf("tasks = %v, want t1 t2 t5", ids)
	}
	if p.Tasks[0].Reason != "" || p.Tasks[0].DefinitionHash() != old.Tasks[0].DefinitionHash() || p.Tasks[0].Body != old.Tasks[0].Body {
		t.Errorf("kept t1 = %+v, want the old task with no reason", p.Tasks[0])
	}
	if p.Tasks[1].Reason != "test line counts too" || p.Tasks[1].Title != "Test words and lines" {
		t.Errorf("changed t2 = %+v", p.Tasks[1])
	}
	if p.Tasks[2].Reason != "the objective asks for line counts" {
		t.Errorf("added t5 = %+v", p.Tasks[2])
	}
	if tool.RemovedWhy["t3"] != "no README asked for any more" || len(tool.RemovedWhy) != 1 {
		t.Errorf("RemovedWhy = %v", tool.RemovedWhy)
	}
	if p.PlanID != old.PlanID || p.Version != 2 || p.ObjectiveHash != newObjective.Hash() ||
		!strings.Contains(p.Objective, "also counts lines") || p.ObjectivePath != "objective.md" {
		t.Errorf("front matter / objective = %q %d %q %q %q", p.PlanID, p.Version, p.ObjectiveHash, p.ObjectivePath, p.Objective)
	}
	if p.Title != "Word counter" || p.Summary != old.Summary || p.TaskNotes != old.TaskNotes {
		t.Errorf("title %q, summary %q, task notes %q: want the current ones", p.Title, p.Summary, p.TaskNotes)
	}
	if len(p.Other) != 1 || p.Other[0].Heading != "Notes" {
		t.Errorf("other sections = %+v, want the hand-added Notes", p.Other)
	}
	if !strings.Contains(p.Assumptions, "Lines end") {
		t.Errorf("assumptions = %q, want the new ones", p.Assumptions)
	}
}

// - Verify a new title and summary replace the current ones, and a plan with no plan_version becomes version 2
func Test_Unit_UpdatePlan_TitleAndVersion(t *testing.T) {
	old := readCurrent(t)
	old.Version = 0
	tool := NewUpdatePlan(old, newObjective, testMaxTasks, nil)
	args := validUpdate()
	args.Title, args.Summary = "Word and line counter", "Count, then test."
	if _, err := callUpdate(t, tool, args); !errors.Is(err, tools.ErrEndTurn) {
		t.Fatal(err)
	}
	if p := tool.Accepted; p.Title != "Word and line counter" || p.Summary != "Count, then test." || p.Version != 2 {
		t.Errorf("title %q, summary %q, version %d", p.Title, p.Summary, p.Version)
	}
}

// - Verify NextID is one past the highest ID in the plan and the history
func Test_Unit_UpdatePlan_NextID(t *testing.T) {
	old := readCurrent(t)
	if got := NewUpdatePlan(old, newObjective, testMaxTasks, nil).NextID(); got != "t4" {
		t.Errorf("NextID = %s, want t4", got)
	}
	if got := NewUpdatePlan(old, newObjective, testMaxTasks, []string{"t9", "t2"}).NextID(); got != "t10" {
		t.Errorf("NextID with history t9 = %s, want t10", got)
	}
}

//   - Verify every operation problem is reported in one error, and nothing is accepted: a task left out, one named
//     twice, an unknown ID, an add reusing a current ID and one reusing a history ID, a missing reason, a multi-line
//     reason, a change without its task, an unknown op
func Test_Unit_UpdatePlan_OperationProblems(t *testing.T) {
	tool := NewUpdatePlan(readCurrent(t), newObjective, testMaxTasks, []string{"t4"})
	args := updateArgs{Operations: []updateOp{
		{Op: "keep", ID: "t1"},
		{Op: "keep", ID: "t1"},
		{Op: "keep", ID: "t8"},
		{Op: "add", ID: "t2", Reason: "x", Task: newTask("A")},
		{Op: "add", ID: "t4", Reason: "x", Task: newTask("B")},
		{Op: "remove", ID: "t2"},
		{Op: "add", ID: "t6", Reason: "two\nlines", Task: newTask("C")},
		{Op: "change", ID: "t3", Reason: "x"},
		{Op: "rename", ID: "t7"},
	}}
	_, err := callUpdate(t, tool, args)
	if err == nil || errors.Is(err, tools.ErrEndTurn) || tool.Accepted != nil {
		t.Fatalf("err = %v, accepted %v; want problems and no plan", err, tool.Accepted != nil)
	}
	for _, want := range []string{
		"operation 2 (keep t1): t1 is named more than once",
		"operation 3 (keep t8): the current plan has no task t8",
		"operation 4 (add t2): t2 is already used",
		"operation 5 (add t4): t4 is already used",
		"new tasks start at t5",
		"operation 6 (remove t2): a reason is required",
		"operation 7 (add t6): reason must be one line",
		"operation 8 (change t3): the whole task is required",
		"operation 9 (rename t7): op must be keep, change, add or remove",
		"call update_plan again",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	// t2 and t3 were named (by remove and change), so only a task named by nobody is "not named": none here
	tool = NewUpdatePlan(readCurrent(t), newObjective, testMaxTasks, nil)
	_, err = callUpdate(t, tool, updateArgs{Operations: []updateOp{{Op: "keep", ID: "t1"}, {Op: "keep", ID: "t3"}}})
	if err == nil || !strings.Contains(err.Error(), `task t2 ("Test it") is not named: keep, change or remove it`) {
		t.Errorf("err = %v, want t2 not named", err)
	}
}

//   - Verify the plan-level checks still run on an update: a changed task with an empty body or a multi-line field,
//     a depends on a removed task (CheckComplete), more tasks than maxTasks
func Test_Unit_UpdatePlan_PlanChecks(t *testing.T) {
	tests := []struct {
		name string
		edit func(*updateArgs)
		max  int
		want string
	}{
		{"empty body", func(a *updateArgs) { a.Operations[1].Task.Body = " " }, testMaxTasks, "t2: body is empty"},
		{"multi-line title", func(a *updateArgs) { a.Operations[2].Task.Title = "Count\nlines" }, testMaxTasks, "t5: title must be one line"},
		{"depends on a removed task", func(a *updateArgs) { a.Operations[2].Task.Depends = []string{"t3"} }, testMaxTasks, `task t5 depends on "t3", which is not a task`},
		{"too many tasks", func(*updateArgs) {}, 2, "the limit is 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := NewUpdatePlan(readCurrent(t), newObjective, tt.max, nil)
			args := validUpdate()
			tt.edit(&args)
			_, err := callUpdate(t, tool, args)
			if err == nil || errors.Is(err, tools.ErrEndTurn) || !strings.Contains(err.Error(), tt.want) || tool.Accepted != nil {
				t.Errorf("err = %v, want one mentioning %q and no plan", err, tt.want)
			}
		})
	}
}

// - Verify bad JSON is an error naming the arguments, and the tool's name is update_plan with NextID in its description
func Test_Unit_UpdatePlan_BadJSONAndDefinition(t *testing.T) {
	tool := NewUpdatePlan(readCurrent(t), newObjective, testMaxTasks, nil)
	if _, err := tool.CallTool(context.Background(), json.RawMessage(`{"operations": "nope"}`)); err == nil ||
		!strings.Contains(err.Error(), "invalid arguments") {
		t.Errorf("bad JSON: err = %v", err)
	}
	def := tool.GetToolDefinition()
	if def.Function.Name != "update_plan" || !strings.Contains(def.Function.Desc, "from t4 on") {
		t.Errorf("definition = %q: %q", def.Function.Name, def.Function.Desc)
	}
}

//   - Verify keep clears an old reason (t2 had "the objective asks for tests") and the task's definition hash stays the
//     same, so a done task is still unchanged for the runner
func Test_Unit_UpdatePlan_KeepClearsReason(t *testing.T) {
	old := readCurrent(t)
	tool := NewUpdatePlan(old, newObjective, testMaxTasks, nil)
	args := updateArgs{Operations: []updateOp{{Op: "keep", ID: "t1"}, {Op: "keep", ID: "t2"}, {Op: "keep", ID: "t3"}}}
	if _, err := callUpdate(t, tool, args); !errors.Is(err, tools.ErrEndTurn) {
		t.Fatal(err)
	}
	kept := tool.Accepted.Tasks[1]
	if old.Tasks[1].Reason == "" || kept.Reason != "" || kept.DefinitionHash() != old.Tasks[1].DefinitionHash() {
		t.Errorf("kept t2: reason %q (was %q), hash changed %v", kept.Reason, old.Tasks[1].Reason,
			kept.DefinitionHash() != old.Tasks[1].DefinitionHash())
	}
	if strings.Contains(tool.Accepted.Markdown(), "reason:") {
		t.Errorf("the updated plan still has a reason line:\n%s", tool.Accepted.Markdown())
	}
}

// - Verify keep copies a task's "keep done:" line (the user's no holds) and change drops it (a changed task runs)
func Test_Unit_UpdatePlan_KeepDoneStaysUntilChanged(t *testing.T) {
	old := readCurrent(t)
	old.Tasks[0].KeepDone, old.Tasks[1].KeepDone = "not re-run after t0 changed (plan version 1)", "the same"
	tool := NewUpdatePlan(old, newObjective, testMaxTasks, nil)
	args := updateArgs{Operations: []updateOp{{Op: "keep", ID: "t1"}, {Op: "change", ID: "t2", Reason: "r", Task: newTask("Test it", "t1")},
		{Op: "keep", ID: "t3"}}}
	if _, err := callUpdate(t, tool, args); !errors.Is(err, tools.ErrEndTurn) {
		t.Fatal(err)
	}
	if got := tool.Accepted.Tasks; got[0].KeepDone != old.Tasks[0].KeepDone || got[1].KeepDone != "" {
		t.Errorf("keep done: t1 %q (want kept), t2 %q (want dropped)", got[0].KeepDone, got[1].KeepDone)
	}
}
