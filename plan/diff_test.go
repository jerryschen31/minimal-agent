package plan

import (
	"slices"
	"testing"
)

// diffTasks builds a plan with the given tasks for the Diff and UpdateSummary tests.
func diffTasks(tasks ...Task) Plan {
	return Plan{Version: 2, Title: "Nibbles", Tasks: tasks}
}

//   - Verify Diff's kinds (same hash kept, different hash changed, new ID added, missing ID removed) and its order (the
//     new plan's file order, then the removed tasks in their old order)
//   - Verify a new reason alone, or spacing and spelling Cleanup tidies away in a plan read from a file, is not a change
func Test_Unit_Diff(t *testing.T) {
	old := diffTasks(
		Task{ID: "t1", Title: "Page", Body: "Make index.html."},
		Task{ID: "t2", Title: "Style", Body: "Add CSS.", Reason: "old reason"},
		Task{ID: "t3", Title: "Logic", Body: "Write game.js."},
		Task{ID: "t4", Title: "Polish", Body: "Tidy up."},
		Task{ID: "t5", Title: "Docs", Body: "Write README."},
	)
	updated := diffTasks(
		Task{ID: "t1", Title: "Page", Body: "Make index.html."},                       // checked through Cleanup below
		Task{ID: "t6", Title: "Scores", Body: "Add a high-score table.", Reason: "x"}, // new, placed in the middle
		Task{ID: "t2", Title: "Style", Body: "Add CSS.", Reason: "a new reason"},      // reason only → kept
		Task{ID: "t3", Title: "Logic", Body: "Write game.js with a pause key."},       // changed
	)
	var got []string
	for _, c := range Diff(old, updated) {
		got = append(got, string(c.Kind)+c.Task.ID)
	}
	if want := []string{"=t1", "+t6", "=t2", "~t3", "-t4", "-t5"}; !slices.Equal(got, want) {
		t.Errorf("Diff = %v, want %v", got, want)
	}

	// a plan read from a file: spacing and spelling Cleanup tidies away ("Depends:T1", extra blank lines) is not a change
	tidy, _ := mustCleanup(t, "# Plan: x\n\n## Tasks\n\n### t1: a\n\nDo a.\n\n### t2: b\ndepends: t1\n\nDo b.\n")
	messy, _ := mustCleanup(t, "# Plan: x\n\n## Tasks\n\n### t1: a\n\n\n\nDo a.\n\n\n### T2: b\nDepends:T1\n\nDo b.\n")
	for _, c := range Diff(tidy, messy) {
		if c.Kind != Kept {
			t.Errorf("%s: %s after Cleanup, want kept", c.Task.ID, c.Kind)
		}
	}
}

//   - Verify UpdateSummary's header counts (zero counts left out, kept always shown), the markers, the lined-up status
//     column, a "why:" line indented under the title (newlines in a reason become spaces), and the assumptions
func Test_Unit_UpdateSummary(t *testing.T) {
	p := diffTasks(
		Task{ID: "t1", Title: "Page"},
		Task{ID: "t3", Title: "Game logic", Depends: []string{"t1"}, Reason: "add a\npause key"},
		Task{ID: "t10", Title: "Post it", Effects: EffectsExternal, Gate: "publishes"},
	)
	p.Assumptions = "- A browser is enough.\n"
	changes := []Change{{Kept, p.Tasks[0]}, {Changed, p.Tasks[1]}, {Added, p.Tasks[2]}, {Removed, Task{ID: "t2", Title: "Style"}}}
	status := map[string]string{"t1": "done, skipped", "t3": "done, runs again (changed)", "t10": "new"}
	got := UpdateSummary(p, changes, func(c Change) TaskNote {
		return TaskNote{Status: status[c.Task.ID], Why: map[string]string{"t3": c.Task.Reason, "t2": "folded into t1"}[c.Task.ID]}
	})
	want := "Plan 2 (Nibbles): 1 changed, 1 added, 1 removed, 1 kept\n" +
		"  = t1   Page                       done, skipped\n" +
		"  ~ t3   Game logic  (after t1)     done, runs again (changed)\n" +
		"         why: add a pause key\n" +
		"  + t10  Post it [external] [gate]  new\n" +
		"  - t2   Style\n" +
		"         why: folded into t1\n" +
		"Assumptions:\n" +
		"  - A browser is enough.\n"
	if got != want {
		t.Errorf("UpdateSummary =\n%s\nwant\n%s", got, want)
	}
}

// - Verify an update with only kept tasks says "no task changes", and a nil note shows no status or why lines
func Test_Unit_UpdateSummary_NoChanges(t *testing.T) {
	p := diffTasks(Task{ID: "t1", Title: "Page", Reason: "kept reason"}, Task{ID: "t2", Title: "Style"})
	got := UpdateSummary(p, Diff(p, p), nil)
	want := "Plan 2 (Nibbles): no task changes, 2 kept\n  = t1  Page\n  = t2  Style\n"
	if got != want {
		t.Errorf("UpdateSummary =\n%q\nwant\n%q", got, want)
	}
}
