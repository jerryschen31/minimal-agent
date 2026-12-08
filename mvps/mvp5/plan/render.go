package plan

import (
	"fmt"
	"strconv"
	"strings"
)

// Markdown renders p as a plan file in the standard layout; Cleanup reads it back unchanged, with zero fixes.
//
// Notes:
//   - The layout is the one in doc.go: front matter, the title, sections separated by one blank line, the file ending
//     in exactly one "\n".
//   - An empty Format is written as FormatV1 (a Plan built from tool arguments has none).
//   - Empty front-matter values and empty Assumptions are left out; Tasks is written only if there are tasks or task
//     notes.
func (p Plan) Markdown() string {
	return p.frontMatter() + "\n" + p.Body()
}

// frontMatter renders the "---" block: format, then plan_id, objective, objective_hash and plan_version when set.
//
// Notes: none.
func (p Plan) frontMatter() string {
	format := p.Format
	if format == "" {
		format = FormatV1
	}
	s := "---\nformat: " + format + "\n"
	if p.PlanID != "" {
		s += "plan_id: " + p.PlanID + "\n"
	}
	if p.ObjectivePath != "" {
		s += "objective: " + p.ObjectivePath + "\n"
	}
	if p.ObjectiveHash != "" {
		s += "objective_hash: " + p.ObjectiveHash + "\n"
	}
	if p.Version != 0 {
		s += "plan_version: " + strconv.Itoa(p.Version) + "\n"
	}
	return s + "---\n"
}

// Body renders everything after the front matter: the plan as a person reads it.
//
// Notes:
//   - Ends with exactly one "\n".
//   - Plan mode shows it before asking to accept the plan: it is the file that will be written, without the format and
//     hash fields.
//   - The title heading is always written ("# Plan" with no title), so the file always starts the same way.
//   - Order: title and summary, Objective, Assumptions, the other sections, Tasks. Empty Objective and Assumptions are
//     left out.
func (p Plan) Body() string {
	blocks := []string{sectionBlock(titleLine(p.Title), p.Summary)}
	if p.Objective != "" {
		blocks = append(blocks, sectionBlock(headingLine(HeadingObjective), p.Objective))
	}
	if p.Assumptions != "" {
		blocks = append(blocks, sectionBlock(headingLine(HeadingAssumptions), p.Assumptions))
	}
	for _, s := range p.Other {
		blocks = append(blocks, sectionBlock("## "+s.Heading, s.Body))
	}
	if len(p.Tasks) > 0 || p.TaskNotes != "" {
		blocks = append(blocks, sectionBlock(headingLine(HeadingTasks), p.TaskNotes))
		for _, t := range p.Tasks {
			blocks = append(blocks, taskBlock(t))
		}
	}
	return strings.Join(blocks, "\n\n") + "\n"
}

// sectionBlock returns a heading line followed by its body, or just the heading when the body is empty.
//
// Notes:
//   - The caller leaves out an empty Assumptions, but writes an Other section even with an empty body: Cleanup keeps
//     it, so leaving it out would break the round trip.
func sectionBlock(heading, body string) string {
	if body == "" {
		return heading
	}
	return heading + "\n" + body
}

// taskBlock returns one "### tN: title" subsection: the heading, its field lines, then a blank line and the body if
// any.
//
// Notes:
//   - Uses taskHeadingLine and fieldLines from cleanup.go, so the reader and the writer share one definition of each
//     line.
func taskBlock(t Task) string {
	lines := append([]string{taskHeadingLine(t)}, fieldLines(t)...)
	s := strings.Join(lines, "\n")
	if t.Body != "" {
		s += "\n\n" + t.Body
	}
	return s
}

// Markdown returns t as its plan file writes it: the "### tN: title" heading, its field lines (reason included), then
// the body, ending in "\n".
//
// Notes:
//   - Plan mode shows a plan update's changed and added tasks this way.
func (t Task) Markdown() string {
	return taskBlock(t) + "\n"
}

// Summary returns what plan mode shows before asking to accept p: a header line, one line per task, then the
// assumptions.
//
// Notes:
//   - This is the first-plan form, where every task is new ("+"). A plan update is shown by UpdateSummary instead.
//   - Layout: a header ("Plan 1 (<title>): 4 to add"), then one line per task ("  + t2  Count words  (after t1)"),
//     IDs padded to the same width. "(after …)" lists the task's depends, " [external]" marks effects: external and
//     " [gate]" a task with a gate. Then "Assumptions:" with each line indented two spaces, if there are any.
//   - Plan version 0 (not set) leaves the number out; an empty title leaves out the parentheses. Ends with "\n".
func Summary(p Plan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d to add\n", planHeading(p), len(p.Tasks))

	width := 0
	for _, t := range p.Tasks {
		width = max(width, len(t.ID))
	}
	for _, t := range p.Tasks {
		fmt.Fprintf(&b, "  + %-*s  %s\n", width, t.ID, taskLabel(t))
	}
	writeAssumptions(&b, p)
	return b.String()
}

// taskLabel returns how a summary line names t: its title, then "  (after …)" for its depends, " [external]" and
// " [gate]".
//
// Notes: none.
func taskLabel(t Task) string {
	label := t.Title
	if len(t.Depends) > 0 {
		label += "  (after " + strings.Join(t.Depends, ", ") + ")"
	}
	if t.External() {
		label += " [external]"
	}
	if t.Gate != "" {
		label += " [gate]"
	}
	return label
}

// writeAssumptions writes "Assumptions:" and p's assumptions, each line indented two spaces, if p has any.
//
// Notes:
//   - A trailing newline in Assumptions adds no blank line.
func writeAssumptions(b *strings.Builder, p Plan) {
	if p.Assumptions == "" {
		return
	}
	b.WriteString("Assumptions:\n")
	for line := range strings.SplitSeq(strings.TrimRight(p.Assumptions, "\n"), "\n") {
		b.WriteString("  " + line + "\n")
	}
}

// planHeading returns the start of a summary's header: "Plan", the version if set, and the title in parentheses if
// there is one.
//
// Notes: none.
func planHeading(p Plan) string {
	h := "Plan"
	if p.Version != 0 {
		h += " " + strconv.Itoa(p.Version)
	}
	if p.Title != "" {
		h += " (" + p.Title + ")"
	}
	return h
}
