package planner

import (
	"strings"
	"testing"

	"github.com/jerryschen31/minimal-agent/mvp5/objective"
	"github.com/jerryschen31/minimal-agent/mvp5/plan"
)

// - Verify PlanMessage holds the objective's path and its standard form, and asks for propose_plan
func Test_Unit_PlanMessage_HoldsPathAndObjective(t *testing.T) {
	o := objective.Objective{ObjText: "Count words.", Instructions: "Use Go.", Context: "A CLI."}
	got := PlanMessage("dir/objective.md", o)
	for _, want := range []string{"dir/objective.md", o.Markdown(), "propose_plan"} {
		if !strings.Contains(got, want) {
			t.Errorf("PlanMessage() lacks %q:\n%s", want, got)
		}
	}
}

// - Verify RevisionNote holds the plan's Markdown without its final newline, then "What I want to change: <change>"
// - Verify it says changes go into the objective through update_objective, after the change
func Test_Unit_RevisionNote_HoldsPlanChangeAndPointsAtUpdateObjective(t *testing.T) {
	p := plan.Plan{Format: plan.FormatV1, ObjectivePath: "objective.md", ObjectiveHash: "sha256:x", Version: 1, Title: "Words",
		Tasks: []plan.Task{{ID: "t1", Title: "Write it"}}}
	got := RevisionNote(p, "Add a README task.")
	md := strings.TrimSuffix(p.Markdown(), "\n")
	if !strings.Contains(got, md) {
		t.Errorf("RevisionNote() lacks the plan:\n%s", got)
	}
	if strings.Contains(got, md+"\n\n\n") {
		t.Errorf("RevisionNote() kept the plan's final newline:\n%q", got)
	}
	change := strings.Index(got, "What I want to change: Add a README task.")
	if change < 0 {
		t.Fatalf("RevisionNote() lacks the change:\n%s", got)
	}
	if strings.Index(got, md) > change {
		t.Errorf("RevisionNote() puts the change before the plan:\n%s", got)
	}
	if note := strings.Index(got, "update_objective"); note < change {
		t.Errorf("RevisionNote() does not point at update_objective after the change:\n%s", got)
	}
}

// - Verify PlanPrompt tells the planner when to set "gate"
func Test_Unit_PlanPrompt_MentionsGate(t *testing.T) {
	if !strings.Contains(PlanPrompt, `"gate"`) {
		t.Errorf("PlanPrompt lacks %q:\n%s", `"gate"`, PlanPrompt)
	}
}

// - Verify PlanPrompt asks for the body layout (Approach, Produces, Check)
func Test_Unit_PlanPrompt_AsksForBodyLayout(t *testing.T) {
	for _, want := range []string{"**Approach:**", "**Produces:**", "**Check:**"} {
		if !strings.Contains(PlanPrompt, want) {
			t.Errorf("PlanPrompt lacks %q", want)
		}
	}
}

//   - Verify UpdateMessage holds the plan's own copy of the old objective, the new objective, the current plan without
//     front matter, each task's status ("not run" when missing) and the first new ID, and asks for update_plan
func Test_Unit_UpdateMessage(t *testing.T) {
	current, _, err := plan.Cleanup([]byte("---\nplan_id: abc\n---\n# Plan: Words\n\n## Objective\n### Objective\nCount words.\n\n" +
		"## Tasks\n\n### t1: Write it\n\nDo it.\n\n### t2: Test it\n\nTest it.\n"))
	if err != nil {
		t.Fatal(err)
	}
	o := objective.Objective{ObjText: "Count words and lines."}
	got := UpdateMessage("dir/objective.md", o, current, map[string]string{"t1": "done"}, "t3")
	for _, want := range []string{
		"dir/objective.md",
		"<old_objective>\n### Objective\nCount words.\n</old_objective>",
		"<new_objective>\n" + strings.TrimSpace(o.Markdown()) + "\n</new_objective>",
		"### t2: Test it",
		"- t1: done\n- t2: not run\n",
		"New tasks start at t3.",
		"update_plan",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("UpdateMessage() lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "plan_id") {
		t.Errorf("UpdateMessage() shows the front matter:\n%s", got)
	}
}

// - Verify UpdatePrompt has the shared task rules and the update rules, and PlanPrompt still asks for propose_plan only
func Test_Unit_UpdatePrompt(t *testing.T) {
	for _, want := range []string{taskRules, `"keep" a task`, "runs again", "call update_plan"} {
		if !strings.Contains(UpdatePrompt, want) {
			t.Errorf("UpdatePrompt lacks %q", want)
		}
	}
	if !strings.Contains(PlanPrompt, taskRules) || strings.Contains(PlanPrompt, "update_plan") {
		t.Errorf("PlanPrompt should hold taskRules and not mention update_plan")
	}
}

//   - Verify EditNote holds the objective's path, the objective, the plan without front matter, and asks for a recap
//     before any change, with changes going through update_objective
func Test_Unit_EditNote(t *testing.T) {
	p := plan.Plan{PlanID: "abc", Title: "Words", Tasks: []plan.Task{{ID: "t1", Title: "Write it", Body: "Do it."}}}
	o := objective.Objective{ObjText: "Count words."}
	got := EditNote("dir/goal.md", o, "dir/goal.plan.md", p)
	for _, want := range []string{"dir/goal.md", "dir/goal.plan.md", "<objective>\n" + strings.TrimSpace(o.Markdown()) + "\n</objective>",
		"### t1: Write it", "Recap the objective", "Don't change anything until I answer", "update_objective"} {
		if !strings.Contains(got, want) {
			t.Errorf("EditNote() lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "plan_id") {
		t.Errorf("EditNote() shows the front matter:\n%s", got)
	}
}
