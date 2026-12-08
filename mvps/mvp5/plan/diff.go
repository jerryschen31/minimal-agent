package plan

import (
	"fmt"
	"strings"
)

// ChangeKind is how a task changed from one plan version to the next; its value is the summary's marker.
type ChangeKind string

const (
	Kept    ChangeKind = "=" // same ID, same DefinitionHash
	Changed ChangeKind = "~" // same ID, different DefinitionHash
	Added   ChangeKind = "+" // an ID only the new plan has
	Removed ChangeKind = "-" // an ID only the old plan has
)

// Change is one task in a plan update: what happened to it and the task itself.
type Change struct {
	Kind ChangeKind
	Task Task // the task in the new plan; for Removed, the task in the old one
}

// TaskNote is what UpdateSummary shows for one task besides its line: its run status, and why it changed. Either may
// be "".
type TaskNote struct {
	Status string // e.g. "done, skipped"; shown at the end of the task's line
	Why    string // shown on its own line under the task ("why: …")
}

// statusColumnMax is the widest a task's label may be and still have its status lined up with the others; a longer
// label is followed by the status after two spaces.
const statusColumnMax = 56

// Diff compares two versions of a plan task by task and returns the new plan's tasks in file order, then the tasks
// that were removed, in their old order.
//
// Notes:
//   - Tasks are matched by ID; the kind comes from DefinitionHash, never from what the planner said it did: a task the
//     planner "changed" into the same text is Kept. Reason is not part of the hash, so a new reason alone is Kept.
//   - [agent] The hash is of the standard form, so in plans read through Cleanup (or built by propose_plan, which trims
//     its fields) a difference Cleanup tidies away (spacing, "Depends:T1") is not a change either. A Task built by hand
//     with stray blank lines in its body is hashed as it is.
func Diff(old, new Plan) []Change {
	oldByID := map[string]Task{}
	for _, t := range old.Tasks {
		oldByID[t.ID] = t
	}
	inNew := map[string]bool{}
	var changes []Change
	for _, t := range new.Tasks {
		inNew[t.ID] = true
		kind := Added
		if o, ok := oldByID[t.ID]; ok {
			kind = Changed
			if o.DefinitionHash() == t.DefinitionHash() {
				kind = Kept
			}
		}
		changes = append(changes, Change{Kind: kind, Task: t})
	}
	for _, t := range old.Tasks {
		if !inNew[t.ID] {
			changes = append(changes, Change{Kind: Removed, Task: t})
		}
	}
	return changes
}

// UpdateSummary returns what plan mode shows before asking to accept an update of plan p: a header with the counts,
// one line per change with its status, a "why:" line under each change that has a reason, then p's assumptions.
//
// Notes:
//   - changes is Diff's result; note gives each change's status and reason (nil = none). The caller knows the run
//     history, this package doesn't.
//   - Header: "Plan 2 (<title>): 1 changed, 1 added, 1 removed, 3 kept"; counts of 0 are left out, except kept. With
//     nothing changed, added or removed: "no task changes, 4 kept".
//   - Line: "  ~ t3  <title>  (after t1) [gate]", the statuses lined up in one column (labels up to statusColumnMax
//     characters). "why:" lines are indented to the title. A reason's newlines become spaces.
//   - Ends with "\n".
func UpdateSummary(p Plan, changes []Change, note func(Change) TaskNote) string {
	count := map[ChangeKind]int{}
	idWidth, labelWidth := 0, 0
	for _, c := range changes {
		count[c.Kind]++
		idWidth = max(idWidth, len(c.Task.ID))
		labelWidth = max(labelWidth, len([]rune(taskLabel(c.Task))))
	}
	labelWidth = min(labelWidth, statusColumnMax)

	var parts []string
	for _, k := range []struct {
		kind ChangeKind
		word string
	}{{Changed, "changed"}, {Added, "added"}, {Removed, "removed"}} {
		if count[k.kind] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count[k.kind], k.word))
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "no task changes")
	}
	parts = append(parts, fmt.Sprintf("%d kept", count[Kept]))

	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", planHeading(p), strings.Join(parts, ", "))
	indent := strings.Repeat(" ", 2+len("= ")+idWidth+2) // under the title
	for _, c := range changes {
		var n TaskNote
		if note != nil {
			n = note(c)
		}
		line := fmt.Sprintf("  %s %-*s  %s", c.Kind, idWidth, c.Task.ID, taskLabel(c.Task))
		if n.Status != "" {
			line = fmt.Sprintf("  %s %-*s  %-*s  %s", c.Kind, idWidth, c.Task.ID, labelWidth, taskLabel(c.Task), n.Status)
		}
		b.WriteString(line + "\n")
		if why := strings.Join(strings.Fields(n.Why), " "); why != "" {
			b.WriteString(indent + "why: " + why + "\n")
		}
	}
	writeAssumptions(&b, p)
	return b.String()
}
