package planner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jerryschen31/minimal-agent/mvp5/model"
	"github.com/jerryschen31/minimal-agent/mvp5/objective"
	"github.com/jerryschen31/minimal-agent/mvp5/plan"
	"github.com/jerryschen31/minimal-agent/mvp5/tools"
)

// ProposePlan is the propose_plan tool: it turns the model's tasks into a checked plan.Plan for one objective.
type ProposePlan struct {
	objectivePath string              // the objective file, as plan mode names it
	objective     objective.Objective // the objective being planned, copied into the plan's "## Objective"
	maxTasks      int                 // the most tasks a plan may have (config maxPlanTasks)
	Accepted      *plan.Plan          // set by the first proposal that passes the checks; nil until then
}

// proposal is propose_plan's arguments.
type proposal struct {
	Title       string         `json:"title"`
	Summary     string         `json:"summary"`
	Assumptions string         `json:"assumptions"`
	Tasks       []proposedTask `json:"tasks"`
}

// proposedTask is one task in propose_plan's arguments.
type proposedTask struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Depends  []string `json:"depends"`
	Needs    string   `json:"needs"`
	DoneWhen string   `json:"done_when"`
	Effects  string   `json:"effects"`
	Gate     string   `json:"gate"`
	Body     string   `json:"body"`
}

// NewProposePlan returns the propose_plan tool for the objective o saved at objectivePath, accepting at most maxTasks
// tasks.
//
// Notes:
//   - o is copied now (a value), so the plan records the objective it was made from even if the draft changes later.
//   - maxTasks comes from the config (maxPlanTasks); plan mode's setup checks it is positive.
func NewProposePlan(objectivePath string, o objective.Objective, maxTasks int) *ProposePlan {
	return &ProposePlan{objectivePath: objectivePath, objective: o, maxTasks: maxTasks}
}

// GetToolDefinition returns propose_plan's name, description and parameters.
//
// Notes: none.
func (t *ProposePlan) GetToolDefinition() model.ToolDef {
	return model.NewToolDef(
		"propose_plan",
		fmt.Sprintf("Proposes the whole plan for the objective. Go checks it: task IDs t1, t2, ... each used once, depends naming "+
			"other tasks with no loops, at most %d tasks, effects empty or \"external\", one-line fields (gate included). If there are problems they "+
			"are listed and you call it again with the whole plan fixed; if it passes, the user is shown the plan and decides.", t.maxTasks),
		json.RawMessage(`{
			"type": "object",
			"properties": {
				"title": {"type": "string", "description": "A short name for the plan"},
				"summary": {"type": "string", "description": "One or two sentences on the approach"},
				"assumptions": {"type": "string", "description": "What you had to guess, as a Markdown list; empty if nothing"},
				"tasks": {
					"type": "array",
					"description": "The tasks, in order",
					"items": {
						"type": "object",
						"properties": {
							"id": {"type": "string", "description": "t1, t2, t3, ... in order"},
							"title": {"type": "string", "description": "What the task does, in a few words"},
							"depends": {"type": "array", "items": {"type": "string"}, "description": "IDs of the tasks whose results this one uses"},
							"needs": {"type": "string", "description": "Capabilities it needs, not tool names (one line)"},
							"done_when": {"type": "string", "description": "How to tell it is done (one line)"},
							"effects": {"type": "string", "enum": ["", "external"], "description": "\"external\" if it acts outside the working directory"},
							"gate": {"type": "string", "description": "Why a person must approve this task before it runs (one line); empty if no approval is needed"},
							"body": {"type": "string", "description": "How the task is done, in Markdown: **Approach:** numbered steps, **Produces:** what it leaves behind, **Check:** how the worker verifies it. Don't start lines with #"}
						},
						"required": ["id", "title", "body"]
					}
				}
			},
			"required": ["title", "tasks"]
		}`),
	)
}

// CallTool checks the proposed plan; when it passes, it keeps it in Accepted and ends the turn.
//
// Notes:
//   - Bad JSON, a field that should be one line but isn't, a plan that doesn't read back as written (readBack) or one
//     that fails plan.CheckComplete returns an error listing the problems: the model sees it and calls again.
//   - On success it returns tools.ErrEndTurn, so the planner's turn ends with no further model call; plan mode shows
//     the plan and asks the user.
func (t *ProposePlan) CallTool(ctx context.Context, args json.RawMessage) (string, error) {
	var prop proposal
	if err := json.Unmarshal(args, &prop); err != nil {
		return "", fmt.Errorf("invalid arguments: %w", err)
	}
	p, err := prop.toPlan(t.objectivePath, t.objective)
	if err != nil {
		return "", err
	}
	p, err = readBack(p)
	if err != nil {
		return "", err
	}
	if err := p.CheckComplete(t.maxTasks); err != nil {
		return "", fmt.Errorf("the plan has problems; fix them all and call propose_plan again:\n%w", err)
	}
	t.Accepted = &p
	return "The plan passed the checks. The user is shown it and decides whether to accept it.", tools.ErrEndTurn
}

// toPlan turns a proposal into a version-1 plan for the objective o saved at objectivePath.
//
// Notes:
//   - The plan's "objective:" is the objective's file name only (the plan's default place is next to the objective,
//     plan.PathFor); plan mode rewrites it relative to the plan when -plan puts the plan elsewhere. objective_hash is
//     o.Hash().
//   - The objective itself is copied into the plan's "## Objective" (plan.ObjectiveSection): a run reads only the plan.
//   - Each proposal gets a new random plan_id (plan.NewPlanID): this is a first plan. (Plan updates, step U, will keep
//     the old plan's ID.)
//   - Every task must have a body (how it is done): an empty one is an error naming the task. Only propose_plan
//     requires it; a hand-written plan file may leave it out.
//   - Every text is trimmed. Title, depends, needs, done_when, effects and gate must be one line each: a line break there
//     would change the plan file's structure, so it is an error naming the task.
//   - IDs and depends are put in standard form with plan.NormalizeTaskID ("T1", "task 1", "t01" -> "t1") and effects
//     is lower-cased, as plan.Cleanup does when the file is read back, so readBack doesn't mistake that for a broken
//     plan. An ID that isn't a task ID ("x1") is an error here: Cleanup would give that task a new ID, and readBack's
//     message would point at the wrong cause. A depends item that isn't one is kept for CheckComplete to report.
func (prop proposal) toPlan(objectivePath string, o objective.Objective) (plan.Plan, error) {
	p := plan.Plan{
		Format:        plan.FormatV1,
		PlanID:        plan.NewPlanID(),
		ObjectivePath: filepath.Base(objectivePath),
		ObjectiveHash: o.Hash(),
		Version:       1,
		Title:         strings.TrimSpace(prop.Title),
		Summary:       strings.TrimSpace(prop.Summary),
		Objective:     plan.ObjectiveSection(o.Markdown()),
		Assumptions:   strings.TrimSpace(prop.Assumptions),
	}
	var errs []error
	if strings.ContainsAny(p.Title, "\r\n") {
		errs = append(errs, errors.New("title must be one line"))
	}
	for i, pt := range prop.Tasks {
		task, taskErrs := pt.toTask(i + 1)
		errs = append(errs, taskErrs...)
		p.Tasks = append(p.Tasks, task)
	}
	if len(errs) > 0 {
		return plan.Plan{}, fmt.Errorf("the plan has problems; fix them all and call propose_plan again:\n%w", errors.Join(errs...))
	}
	return p, nil
}

// toTask turns one proposed task into a plan.Task, the n-th in the proposal, and returns the problems with it.
//
// Notes:
//   - Every text is trimmed; IDs and depends are put in standard form (standardID) and effects lower-cased, as
//     plan.Cleanup does when the file is read back.
//   - Problems: an ID that isn't t<number>, an empty body, or a line break in title, depends, needs, done_when, effects
//     or gate. A task is named by its ID, or "task <n>" when it has none. Shared by propose_plan and update_plan.
func (pt proposedTask) toTask(n int) (plan.Task, []error) {
	task := plan.Task{
		ID:       standardID(pt.ID),
		Title:    strings.TrimSpace(pt.Title),
		Needs:    strings.TrimSpace(pt.Needs),
		DoneWhen: strings.TrimSpace(pt.DoneWhen),
		Effects:  strings.ToLower(strings.TrimSpace(pt.Effects)),
		Gate:     strings.TrimSpace(pt.Gate),
		Body:     strings.TrimSpace(pt.Body),
	}
	for _, d := range pt.Depends {
		task.Depends = append(task.Depends, standardID(d))
	}
	name := task.ID
	if name == "" {
		name = fmt.Sprintf("task %d", n)
	}
	var errs []error
	if _, ok := plan.NormalizeTaskID(task.ID); !ok {
		errs = append(errs, fmt.Errorf("task %d (%q): id %q is not t<number> (t1, t2, ...)", n, task.Title, task.ID))
	}
	if task.Body == "" {
		errs = append(errs, fmt.Errorf("%s: body is empty: say how the task is done (Approach, Produces, Check)", name))
	}
	for _, f := range []struct{ field, value string }{
		{"title", task.Title}, {"depends", strings.Join(task.Depends, ",")}, {"needs", task.Needs},
		{"done_when", task.DoneWhen}, {"effects", task.Effects}, {"gate", task.Gate},
	} {
		if strings.ContainsAny(f.value, "\r\n") {
			errs = append(errs, fmt.Errorf("%s: %s must be one line", name, f.field))
		}
	}
	return task, errs
}

// standardID returns id trimmed and in standard form ("T1" -> "t1"), or just trimmed if it isn't a task ID.
//
// Notes: none.
func standardID(id string) string {
	id = strings.TrimSpace(id)
	if std, ok := plan.NormalizeTaskID(id); ok {
		return std
	}
	return id
}

// readBack writes p as its plan file would be and reads it back with plan.Cleanup, returning what was read.
//
// Notes:
//   - The plan is saved with Markdown and read with Cleanup, so a plan that doesn't survive that would change once
//     saved. Cleanup may tidy the text (bullet spacing, the indent of a line continuing a bullet), and the tidied plan
//     is what is returned and later saved.
//   - Anything more than tidying is an error: a body line that reads as a heading (an extra section, or tasks lost or
//     merged) or a task whose ID, title, depends, needs, done_when, effects or gate came back different.
//   - Sections p already has in Other (a hand-added section an update keeps) are expected; only extra ones are errors.
func readBack(p plan.Plan) (plan.Plan, error) {
	back, _, err := plan.Cleanup([]byte(p.Markdown()))
	if err != nil {
		return plan.Plan{}, fmt.Errorf("the plan can't be saved as written: %w; don't start lines with # in the summary, "+
			"assumptions or task bodies", err)
	}
	var problems []string
	if back.Title != p.Title {
		problems = append(problems, "the title changed")
	}
	expected := map[string]int{} // sections p has on purpose (a hand-added one an update keeps); any other is a body line read as a heading
	for _, s := range p.Other {
		expected[s.Heading]++
	}
	for _, s := range back.Other {
		if expected[s.Heading] > 0 {
			expected[s.Heading]--
			continue
		}
		problems = append(problems, fmt.Sprintf("a line reads as a section heading (%q)", "## "+s.Heading))
	}
	if len(back.Tasks) != len(p.Tasks) {
		problems = append(problems, fmt.Sprintf("%d tasks were given but %d read back (a body line reads as a task heading?)",
			len(p.Tasks), len(back.Tasks)))
	} else {
		for i, a := range p.Tasks {
			b := back.Tasks[i]
			if a.ID != b.ID || a.Title != b.Title || !slices.Equal(a.Depends, b.Depends) || a.Needs != b.Needs ||
				a.DoneWhen != b.DoneWhen || a.Effects != b.Effects || a.Gate != b.Gate {
				problems = append(problems, fmt.Sprintf("task %s reads back differently (a body line that looks like a field "+
					"or heading?)", a.ID))
			}
		}
	}
	if len(problems) > 0 {
		return plan.Plan{}, fmt.Errorf("the plan doesn't read back as written: %s. Keep fields to one line and don't start "+
			"lines with # in the summary, assumptions or task bodies", strings.Join(problems, "; "))
	}
	return back, nil
}
