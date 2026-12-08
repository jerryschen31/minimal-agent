package planner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jerryschen31/minimal-agent/mvp5/model"
	"github.com/jerryschen31/minimal-agent/mvp5/objective"
	"github.com/jerryschen31/minimal-agent/mvp5/plan"
	"github.com/jerryschen31/minimal-agent/mvp5/tools"
)

// UpdatePlan is the update_plan tool: it turns the model's operations on an existing plan (keep, change, add, remove)
// into the next version of that plan, checked like a new one.
// [agent] Operations rather than a whole new plan: for "keep", Go copies the old task itself, so a task the objective
// change doesn't touch can't be reworded by accident, keeps its definition hash, and a done task stays skipped
// (DECISIONS.md § 2026-12-03 — Plan update).
type UpdatePlan struct {
	old        plan.Plan           // the current plan, as read from its file
	objective  objective.Objective // the changed objective the update is for
	maxTasks   int                 // the most tasks a plan may have (config maxPlanTasks)
	usedIDs    map[string]bool     // IDs the plan has or earlier runs had: never given to a new task
	nextID     string              // the first ID a new task may take
	Accepted   *plan.Plan          // set by the first update that passes the checks; nil until then
	RemovedWhy map[string]string   // the accepted update's removed tasks, by ID, with their reasons
}

// updateArgs is update_plan's arguments.
type updateArgs struct {
	Title       string     `json:"title"`
	Summary     string     `json:"summary"`
	Assumptions string     `json:"assumptions"`
	Operations  []updateOp `json:"operations"`
}

// updateOp is one operation in update_plan's arguments.
type updateOp struct {
	Op     string        `json:"op"`     // keep | change | add | remove
	ID     string        `json:"id"`     // the task it is about
	Reason string        `json:"reason"` // why: required for change, add and remove
	Task   *proposedTask `json:"task"`   // the whole task: change and add only (its own id, if any, is ignored)
}

// NewUpdatePlan returns the update_plan tool for updating old to the changed objective o, accepting at most maxTasks
// tasks; history lists the task IDs earlier runs of the plan had.
//
// Notes:
//   - A new task may not take an ID that old has or history has: the run history of that ID belongs to another task.
//   - NextID (one past the highest of those numbers) is what UpdateMessage tells the model.
func NewUpdatePlan(old plan.Plan, o objective.Objective, maxTasks int, history []string) *UpdatePlan {
	used := map[string]bool{}
	highest := 0
	for _, id := range history {
		used[id] = true
		if n, ok := idNumber(id); ok {
			highest = max(highest, n)
		}
	}
	for _, t := range old.Tasks {
		used[t.ID] = true
		if n, ok := idNumber(t.ID); ok {
			highest = max(highest, n)
		}
	}
	return &UpdatePlan{old: old, objective: o, maxTasks: maxTasks, usedIDs: used, nextID: "t" + strconv.Itoa(highest+1)}
}

// NextID returns the first ID a new task may take ("t7" when the highest used is t6).
//
// Notes: none.
func (t *UpdatePlan) NextID() string { return t.nextID }

// idNumber returns n for a task ID "t<n>", and false for anything else.
//
// Notes:
//   - Goes through plan.NormalizeTaskID, so it accepts the same forms the plan does.
func idNumber(id string) (int, bool) {
	std, ok := plan.NormalizeTaskID(id)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(std, "t"))
	return n, err == nil
}

// GetToolDefinition returns update_plan's name, description and parameters.
//
// Notes: none.
func (t *UpdatePlan) GetToolDefinition() model.ToolDef {
	return model.NewToolDef(
		"update_plan",
		fmt.Sprintf("Updates the current plan for the changed objective. List one operation per task of the current plan "+
			"(keep, change or remove), plus add for new tasks, in the order the new plan should have. Go checks it: every "+
			"current task named exactly once, a reason for change, add and remove, new IDs from %s on, depends naming tasks "+
			"of the new plan with no loops, at most %d tasks, one-line fields. If there are problems they are listed and you "+
			"call it again with the whole update fixed; if it passes, the user is shown the changes and decides.", t.nextID, t.maxTasks),
		json.RawMessage(`{
			"type": "object",
			"properties": {
				"title": {"type": "string", "description": "A new short name for the plan; empty keeps the current one"},
				"summary": {"type": "string", "description": "A new summary of the approach; empty keeps the current one"},
				"assumptions": {"type": "string", "description": "All assumptions of the updated plan, as a Markdown list; empty if none"},
				"operations": {
					"type": "array",
					"description": "One per task of the current plan (keep, change or remove), plus add for new tasks, in the new plan's order",
					"items": {
						"type": "object",
						"properties": {
							"op": {"type": "string", "enum": ["keep", "change", "add", "remove"]},
							"id": {"type": "string", "description": "The task's ID; for add, a new ID"},
							"reason": {"type": "string", "description": "Why (one line); required for change, add and remove"},
							"task": {
								"type": "object",
								"description": "The whole task, for change and add only",
								"properties": {
									"title": {"type": "string", "description": "What the task does, in a few words"},
									"depends": {"type": "array", "items": {"type": "string"}, "description": "IDs of the tasks whose results this one uses"},
									"needs": {"type": "string", "description": "Capabilities it needs, not tool names (one line)"},
									"done_when": {"type": "string", "description": "How to tell it is done (one line)"},
									"effects": {"type": "string", "enum": ["", "external"], "description": "\"external\" if it acts outside the working directory"},
									"gate": {"type": "string", "description": "Why a person must approve this task before it runs (one line); empty if no approval is needed"},
									"body": {"type": "string", "description": "How the task is done, in Markdown: **Approach:** numbered steps, **Produces:** what it leaves behind, **Check:** how the worker verifies it. Don't start lines with #"}
								},
								"required": ["title", "body"]
							}
						},
						"required": ["op", "id"]
					}
				}
			},
			"required": ["operations"]
		}`),
	)
}

// CallTool builds the updated plan from the operations and checks it; when it passes, it keeps it in Accepted (and the
// removed tasks' reasons in RemovedWhy) and ends the turn.
//
// Notes:
//   - Bad JSON, a problem with the operations (toUpdatedPlan), a plan that doesn't read back as written (readBack) or
//     one that fails plan.CheckComplete (which also catches a depends on a removed task) returns an error listing the
//     problems: the model sees it and calls again.
//   - On success it returns tools.ErrEndTurn, so the planner's turn ends; plan mode shows the changes and asks the user.
func (t *UpdatePlan) CallTool(ctx context.Context, args json.RawMessage) (string, error) {
	var ua updateArgs
	if err := json.Unmarshal(args, &ua); err != nil {
		return "", fmt.Errorf("invalid arguments: %w", err)
	}
	p, removedWhy, err := t.toUpdatedPlan(ua)
	if err != nil {
		return "", err
	}
	p, err = readBack(p)
	if err != nil {
		return "", err
	}
	if err := p.CheckComplete(t.maxTasks); err != nil {
		return "", fmt.Errorf("the updated plan has problems; fix them all and call update_plan again:\n%w", err)
	}
	t.Accepted, t.RemovedWhy = &p, removedWhy
	return "The update passed the checks. The user is shown the changes and decides whether to accept them.", tools.ErrEndTurn
}

// toUpdatedPlan applies the operations ua to the current plan and returns the next version of it and the removed
// tasks' reasons.
//
// Notes:
//   - Front matter: the same plan_id (the run history is found by it; a plan with none keeps none), plan_version + 1
//     (a plan with none counts as version 1), the new objective's hash, and "## Objective" replaced by the new
//     objective. Task notes and hand-added sections (Other) are kept. An empty title or summary keeps the current one;
//     assumptions are replaced (empty = none).
//   - The operations' order is the new plan's task order. keep copies the current task exactly and clears its reason
//     (a reason says why this version changed a task; it is not in the definition hash, so a done task stays
//     unchanged); its "keep done:" line stays (the user's no to re-running it holds until the task changes). change and
//     add build the task from its fields like propose_plan (toTask) and set the reason; remove
//     records the reason and adds nothing.
//   - Problems, all returned at once: every current task must be named exactly once by keep, change or remove; those
//     must name a current task; add must use an ID the plan doesn't have and earlier runs didn't have, once; change,
//     add and remove need a one-line reason; change and add need a task; an unknown op; a multi-line title.
func (t *UpdatePlan) toUpdatedPlan(ua updateArgs) (plan.Plan, map[string]string, error) {
	old := t.old
	p := plan.Plan{
		Format:        plan.FormatV1,
		PlanID:        old.PlanID,
		ObjectivePath: old.ObjectivePath,
		ObjectiveHash: t.objective.Hash(),
		Version:       max(old.Version, 1) + 1,
		Title:         old.Title,
		Summary:       old.Summary,
		Objective:     plan.ObjectiveSection(t.objective.Markdown()),
		Assumptions:   strings.TrimSpace(ua.Assumptions),
		TaskNotes:     old.TaskNotes,
		Other:         old.Other,
	}
	if title := strings.TrimSpace(ua.Title); title != "" {
		p.Title = title
	}
	if summary := strings.TrimSpace(ua.Summary); summary != "" {
		p.Summary = summary
	}
	var errs []error
	if strings.ContainsAny(p.Title, "\r\n") {
		errs = append(errs, errors.New("title must be one line"))
	}

	current := map[string]plan.Task{}
	for _, task := range old.Tasks {
		current[task.ID] = task
	}
	named := map[string]bool{} // current tasks named so far, and new IDs added so far
	removedWhy := map[string]string{}
	for i, op := range ua.Operations {
		kind := strings.ToLower(strings.TrimSpace(op.Op))
		id := standardID(op.ID)
		reason := strings.TrimSpace(op.Reason)
		where := fmt.Sprintf("operation %d (%s %s)", i+1, kind, id)
		problem := func(format string, a ...any) { // where holds the model's text: an argument, never part of the format
			errs = append(errs, fmt.Errorf("%s: %s", where, fmt.Sprintf(format, a...)))
		}

		if kind != "keep" && kind != "change" && kind != "add" && kind != "remove" {
			problem("op must be keep, change, add or remove")
			continue
		}
		if named[id] {
			problem("%s is named more than once; name each task once", id)
			continue
		}
		_, isCurrent := current[id]
		switch {
		case kind == "add" && (isCurrent || t.usedIDs[id]):
			problem("%s is already used (the plan has it or an earlier run had it); new tasks start at %s", id, t.nextID)
			continue
		case kind != "add" && !isCurrent:
			problem("the current plan has no task %s", id)
			continue
		}
		named[id] = true
		if kind != "keep" {
			if reason == "" {
				problem("a reason is required")
			} else if strings.ContainsAny(reason, "\r\n") {
				problem("reason must be one line")
			}
		}

		switch kind {
		case "keep":
			task := current[id]
			task.Reason = ""
			p.Tasks = append(p.Tasks, task)
		case "remove":
			removedWhy[id] = reason
		default: // change, add
			if op.Task == nil {
				problem("the whole task is required (title, body and the other fields)")
				continue
			}
			pt := *op.Task
			pt.ID = id
			task, taskErrs := pt.toTask(i + 1)
			errs = append(errs, taskErrs...)
			task.Reason = reason
			p.Tasks = append(p.Tasks, task)
		}
	}
	for _, task := range old.Tasks {
		if !named[task.ID] {
			errs = append(errs, fmt.Errorf("task %s (%q) is not named: keep, change or remove it", task.ID, task.Title))
		}
	}
	if len(errs) > 0 {
		return plan.Plan{}, nil, fmt.Errorf("the update has problems; fix them all and call update_plan again:\n%w", errors.Join(errs...))
	}
	return p, removedWhy, nil
}
