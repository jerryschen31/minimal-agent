package planner

import (
	"strings"

	"github.com/jerryschen31/minimal-agent/mvp5/objective"
	"github.com/jerryschen31/minimal-agent/mvp5/plan"
)

// PlanPrompt is the planner run's system prompt: turn a saved objective into tasks with propose_plan.
// [agent] The body layout (Approach / Produces / Check) and the weak-vs-strong examples are there because, without
// them, models (gpt-4o-mini especially) wrote generic one-line tasks ("Create the HTML structure"). Two examples, one
// coding and one not, so the layout isn't read as code-only.
const PlanPrompt = planIntro + taskRules + planOutro

// planIntro opens PlanPrompt: what the planner is for.
const planIntro = `You are the planner for an autonomous agent run. You get an objective and turn it into a plan: a
list of tasks that a director will hand out to worker agents, one task per worker. A worker sees only its own task,
the objective and the results of the tasks it depends on, so each task must say concretely what to do and how.

`

// taskRules is how to write a task, shared by PlanPrompt and UpdatePrompt: the rules, then a weak and two strong
// examples.
const taskRules = `Write tasks that:
- each produce something a worker can finish and check on its own, in the order the work naturally goes;
- have a specific title that names what gets made or decided ("Build index.html: start button, 3x3 board, status
  line"), not a generic step ("Create the HTML structure");
- say what they need in "needs" as capabilities ("read and write files in the working directory", "search the web"),
  never as tool names, since the tools available may change;
- say in "done_when" how anyone can tell the task is done (a command that passes, a file that exists with some content);
- list in "depends" the IDs of the tasks whose results they use;
- set "effects" to "external" only when the task acts outside the working directory (sends, submits, buys, posts);
- set "gate" to a short reason when a person should approve the task before it runs (anything with external effects,
  or hard to undo); leave it empty otherwise;
- have a "body" in this layout, with concrete names (files, functions, sources, people, numbers) taken from the
  objective or decided by you:
  **Approach:** numbered steps saying how the work is done, including the decisions a worker would otherwise have to guess.
  **Produces:** the files or results the task leaves behind, and where.
  **Check:** how the worker verifies its own result before finishing.
Don't make a task that only glues other tasks together (e.g. "link the script to the page"): fold it into the task
that needs it. Number the tasks t1, t2, t3, ... in order. Prefer a few solid tasks over many small ones, but every
task must be detailed.

Example of a weak task:
  title "Write JavaScript for game logic", body "Handle turns and check for a winner."
The same task done well:
  title "Write game.js: turns, win/draw detection, restart"
  body
  **Approach:**
  1. Keep the board as an array of 9 cells ("", "X" or "O") and the current player, starting with X.
  2. On a click on an empty cell, mark it, then check the 8 winning lines; else a draw when all cells are full.
  3. Update the status line: "Player X: your turn", "Player O wins! Play again?", or "Draw! Play again?".
  4. Play again clears the board and starts with X.
  **Produces:** game.js, loaded by index.html.
  **Check:** open index.html, play a win for each player and a draw, and confirm each status message.

A non-code task done well:
  title "Compare three hosting options on price and limits"
  body
  **Approach:**
  1. Find the current free and lowest paid plan of GitHub Pages, Netlify and Cloudflare Pages on their own pricing pages.
  2. For each, note the price, bandwidth and build limits, custom domain support, and the date checked.
  3. Recommend one for a static single-page site, in two sentences, with the main trade-off.
  **Produces:** hosting-comparison.md with a table (one row per option) and the recommendation.
  **Check:** every cell has a value and a source link.

`

// planOutro ends PlanPrompt: look first, don't ask, call propose_plan.
const planOutro = `You can look at the working directory with your tools before planning. Don't ask the user questions: when you have
to guess, write the guess in "assumptions". When the plan is ready, call propose_plan once with all of it; don't
write the plan in your reply (the user is shown it from the call). If it reports problems, fix them and call
propose_plan again.`

// ProposeReminder is the user message that reminds a planner that replied with text instead of calling propose_plan.
// [agent] Plan mode sends it at most a few times (runPlanner); small models often announce a tool call without making it.
const ProposeReminder = "You replied with text but did not call propose_plan, so there is no plan yet. Call propose_plan " +
	"now with the whole plan. Don't reply with text."

// UpdatePrompt is the system prompt of a planner run that updates an existing plan after its objective changed, with
// update_plan.
// [agent] It shares taskRules with PlanPrompt, so a changed or added task is written to the same standard. The update
// rules say how the runner treats changes (DECISIONS.md § 2026-12-03 — Plan update), because the cost of a change
// depends on where it is: every task after the first changed one runs again.
const UpdatePrompt = updateIntro + taskRules + updateRules

// updateIntro opens UpdatePrompt: what an update is.
const updateIntro = `You are the planner for an autonomous agent run, updating an existing plan. Its objective changed:
you get the old and the new objective, the current plan and which of its tasks are done, and you update the plan so it
meets the new objective. A director hands the tasks out to worker agents, one task per worker. A worker sees only its
own task, the objective and the results of the tasks it depends on, so each task must say concretely what to do and how.

`

// updateRules ends UpdatePrompt: the four operations, what a change costs, and when to call update_plan.
const updateRules = `
How to update the plan, with update_plan:
- Name every task of the current plan exactly once, each with one operation, in the order the new plan should have.
- "keep" a task the objective change doesn't affect. Don't reword a task you keep: a reworded task counts as changed
  and runs again.
- "change" a task only when the objective change requires it. Give the whole task (every field) and a one-line reason.
- "remove" a task that is no longer needed, with a one-line reason. Removing undoes nothing: files a done task made stay.
  If they should go, add a task that removes them.
- "add" a new task with a one-line reason. Number new tasks from the ID the message gives (this replaces "number the
  tasks t1, t2, t3" above); never use an ID the plan has or had.
- A run skips done tasks only up to the first task that is changed, added or not done; every task after that runs
  again, even an unchanged one. So put new tasks after the existing ones unless they must come earlier, and don't change
  a done task without a reason. (The user is asked about each done task that would run again; a "keep done:" line means
  they said no, and "keep" keeps that answer.)
- Leave "title" and "summary" empty to keep them. Give "assumptions" in full (empty if there are none).

You can look at the working directory with your tools before updating. Don't ask the user questions: when you have to
guess, write the guess in "assumptions". When the update is ready, call update_plan once with all of it; don't write
the plan in your reply. If it reports problems, fix them and call update_plan again.`

// UpdateReminder is the user message that reminds a planner that replied with text instead of calling update_plan.
const UpdateReminder = "You replied with text but did not call update_plan, so the plan is not updated yet. Call " +
	"update_plan now with the whole update. Don't reply with text."

// UpdateMessage returns the first message of a planner run that updates current for the changed objective o saved at
// objectivePath: the old and new objective, the current plan, each task's status, and the first ID for new tasks.
//
// Notes:
//   - The old objective is the plan's own copy (current.Objective): that is what the plan was made from, even if the
//     objective file was edited since.
//   - The current plan is shown as its file reads without front matter (Body), hand edits included.
//   - status maps a task ID to its status in earlier runs ("done", "failed", ...); a task not in it is "not run".
//   - The parts are wrapped in tags rather than Markdown headings: the objective and the plan have headings of their own.
func UpdateMessage(objectivePath string, o objective.Objective, current plan.Plan, status map[string]string, nextID string) string {
	oldObjective := strings.TrimSpace(current.Objective)
	if oldObjective == "" {
		oldObjective = "(the plan has no copy of the objective it was made from)"
	}
	var st strings.Builder
	for _, t := range current.Tasks {
		s := status[t.ID]
		if s == "" {
			s = "not run"
		}
		st.WriteString("- " + t.ID + ": " + s + "\n")
	}
	return "The objective saved in " + objectivePath + " changed. Update the plan so it meets the new objective.\n\n" +
		"<old_objective>\n" + oldObjective + "\n</old_objective>\n\n" +
		"<new_objective>\n" + strings.TrimSpace(o.Markdown()) + "\n</new_objective>\n\n" +
		"<current_plan>\n" + strings.TrimSpace(current.Body()) + "\n</current_plan>\n\n" +
		"<task_status>\n" + st.String() + "</task_status>\n\n" +
		"New tasks start at " + nextID + ". Call update_plan with the update."
}

// PlanMessage returns the planner run's first message: where the objective is saved, and the objective itself.
//
// Notes:
//   - The objective is given in the standard form (o.Markdown()), the text its hash is taken from.
func PlanMessage(objectivePath string, o objective.Objective) string {
	return "Make a plan for the objective saved in " + objectivePath + ":\n\n" + o.Markdown() + "\nCall propose_plan with the plan."
}

// RevisionNote returns the user message that reopens the objective chat after the user turned plan p down: the plan,
// what the user wants changed, and where changes go.
//
// Notes:
//   - One message, not two: the plan and the change request in separate user messages would be two user turns in a row,
//     which some providers (Anthropic) refuse.
//   - It shows the plan as its file would read and tells the model that changes go into the objective (with
//     update_objective), not into the plan: the plan is made again from the saved objective.
func RevisionNote(p plan.Plan, change string) string {
	return "I did not accept this plan, made from the objective:\n\n" + strings.TrimSuffix(p.Markdown(), "\n") +
		"\n\nWhat I want to change: " + change +
		"\n\nChanges go into the objective with update_objective, not into the plan: after /save the plan is made again " +
		"from the objective."
}

// EditNote returns the user message that reopens the objective chat after "Run now? N" and "Edit objective? Y": the
// saved objective, the plan made from it, and what the model should do first.
//
// Notes:
//   - The model is asked to recap the objective and ask what to change, and not to change anything yet: the objective
//     chat's system prompt already makes every reply an acknowledgement, "So far:" bullets and one question.
//   - The plan is included so the user can ask for plan-level changes ("split t3"); they go into the objective with
//     update_objective, and after /save the plan is updated from it (DECISIONS.md § 2026-12-03: the plan is a lockfile).
//   - The parts are wrapped in tags: the objective and the plan have headings of their own.
func EditNote(objectivePath string, o objective.Objective, planPath string, p plan.Plan) string {
	return "I want to change the objective saved in " + objectivePath + ". Here it is, and the plan made from it (" +
		planPath + "):\n\n" +
		"<objective>\n" + strings.TrimSpace(o.Markdown()) + "\n</objective>\n\n" +
		"<plan>\n" + strings.TrimSpace(p.Body()) + "\n</plan>\n\n" +
		"Recap the objective in a few short bullets and ask me what I want to change. Don't change anything until I " +
		"answer. Changes go into the objective with update_objective; after I /save, the plan is updated from it (tasks " +
		"the change doesn't touch are kept, so finished work isn't redone)."
}
