package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jerryschen31/minimal-agent/mvp5/agent/planner"
	"github.com/jerryschen31/minimal-agent/mvp5/config"
	"github.com/jerryschen31/minimal-agent/mvp5/model"
	"github.com/jerryschen31/minimal-agent/mvp5/objective"
	"github.com/jerryschen31/minimal-agent/mvp5/plan"
	"github.com/jerryschen31/minimal-agent/mvp5/tools"
	"github.com/jerryschen31/minimal-agent/mvp5/trace"
	"github.com/jerryschen31/minimal-agent/mvp5/utils/textutils"
)

// Plan mode (-mode plan) runs through SetupAgent and RunAgent like chat. Two ways in:
// with -objective <file|text> it plans that objective; without, it writes a new objective with the user in a chat
// (update_objective, present_objective, /view, /save, /edit) and then plans it. The plan step runs the planner (propose_plan), shows the summary
// and asks Accept? [Y/n]; turning a plan down can reopen the chat to revise the objective, then the plan is made again.

// planFooter is the reminder of how to go on. It is shown only when the objective chat starts and under the final draft
// (present_objective), not after every change: repeating it mid-conversation was distracting.
const planFooter = "Type /view to see the current objective, /save to save it and start planning, /edit to change it yourself, or tell me what to add or change."

// planModeDetails is what plan mode keeps on the session (ChatSession.ModeDetails).
type planModeDetails struct {
	ObjectivePath string               // where /save writes the objective
	PlanPath      string               // where the plan is written: -plan, else plan.PathFor(ObjectivePath)
	Objective     *objective.Objective // the draft: update_objective and /edit change it, /save writes it
	plannerTools  []tools.Tool         // the built-in and MCP tools, without plan mode's own: what the planner run gets
	queued        string               // a line chatLoop takes as the user's next input before asking (the first answer)
	editNote      string               // set by /edit: put at the start of the user's next message, so the model sees the change
	confirmSave   func() bool          // asked before the first /save over a file the user supplied (-objective <file>); nil = don't ask
	saved         bool                 // /save wrote the objective
}

// ModeName returns config.ModePlan.
//
// Notes: none.
func (*planModeDetails) ModeName() string { return config.ModePlan }

// setupPlanMode adds plan mode's details and output to cs and registers the update_objective and present_objective
// tools.
//
// Notes:
//   - Called by SetupAgent in plan mode, after the session is built. baseTools (the built-in and MCP tools) is kept for
//     the planner run, which gets them without plan mode's chat tools.
//   - The draft starts empty. update_objective changes it silently; present_objective shows it with the reminder
//     (presentObjective).
//   - The session's Output becomes planOutput: no "[assistant]"/"[system]" labels, tool calls only with -debug.
func setupPlanMode(cs *ChatSession, baseTools []tools.Tool) error {
	pd := &planModeDetails{Objective: &objective.Objective{}, plannerTools: baseTools}
	cs.ModeDetails = pd
	cs.Output = newPlanOutput(cs.OutBuffer, cs.Config.Debug)
	if err := cs.Tools.Register(planner.NewUpdateObjective(pd.Objective)); err != nil {
		return err
	}
	return cs.Tools.Register(planner.NewPresentObjective(pd.Objective, func() { presentObjective(cs, pd) }))
}

// runPlanMode runs plan mode on the session's input and output.
//
// Notes:
//   - Plan mode asks questions, so it needs a terminal; piped or redirected stdin is an error rather than a session
//     nobody can answer. The one exception is -objective with -yes, which asks nothing.
func runPlanMode(ctx context.Context, interrupts <-chan os.Signal, cs *ChatSession) error {
	if (cs.Config.ObjectiveFile == "" || !cs.Config.AssumeYes) && !isTerminal(cs.InBuffer) {
		return errors.New("plan mode needs a terminal: it asks you questions; to plan without one, use -objective <file|text> with -yes")
	}
	return planMode(ctx, interrupts, cs, newPromptReader(ctx, cs.InBuffer, cs.OutBuffer))
}

// planMode is runPlanMode with the prompt reader passed in, so tests can use a plainReader or a scripted terminal.
//
// Notes:
//   - With -objective: the objective comes from objectiveFromFlag (a file, or text saved to a new file) and is parsed;
//     a file Parse refuses is an error naming the file. Then the plan step, where an up-to-date plan is just shown. If
//     the file was the user's own (it existed before), the first /save of a revision asks "Save over <file>? (y/N): "
//     (pd.confirmSave), since /save writes it in the standard form.
//   - Without: ask for the new objective's file (askObjectivePath) and the objective (askObjectiveText), run the
//     objective chat, and after /save the plan step, which then replaces any plan the file had.
//   - Ctrl+D at a question, or leaving the chat without /save, ends plan mode with nothing written and no error.
func planMode(ctx context.Context, interrupts <-chan os.Signal, cs *ChatSession, reader promptReader) error {
	pd, ok := cs.ModeDetails.(*planModeDetails)
	if !ok {
		return errors.New("plan mode was not set up (no plan mode details on the session)")
	}
	w := cs.OutBuffer
	if f := cs.Config.PlanFile; f != "" { // fail now, not after the chat and the planner run
		if info, err := os.Stat(filepath.Dir(f)); err != nil || !info.IsDir() {
			return fmt.Errorf("-plan %s: its folder %s does not exist", f, filepath.Dir(f))
		}
	}

	if cs.Config.ObjectiveFile != "" {
		_, statErr := os.Stat(strings.TrimSpace(cs.Config.ObjectiveFile))
		userFile := statErr == nil // the user's own file, not text saved just now
		path, err := objectiveFromFlag(cs.Config.ObjectiveFile, time.Now(), w)
		if err != nil {
			return err
		}
		if userFile {
			// /save after a revision rewrites the file in the standard form, so ask once before writing over it
			pd.confirmSave = func() bool {
				answer, err := reader.AskLine(ctx, "Save over "+path+"? (y/N): ")
				return err == nil && isYes(answer, false)
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		o, err := objective.Parse(data)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		pd.ObjectivePath = path
		pd.PlanPath = planPathFor(cs.Config.PlanFile, path)
		*pd.Objective = o
		return planStep(ctx, interrupts, cs, reader, true)
	}

	path, err := askObjectivePath(ctx, reader, w)
	if errors.Is(err, io.EOF) {
		fmt.Fprintln(w, "\nCancelled; nothing written.")
		return nil
	}
	if err != nil {
		return err
	}
	first, err := askObjectiveText(ctx, reader)
	if errors.Is(err, io.EOF) {
		fmt.Fprintln(w, "\nCancelled; nothing written.")
		return nil
	}
	if err != nil {
		return err
	}
	pd.ObjectivePath = path
	pd.PlanPath = planPathFor(cs.Config.PlanFile, path)

	saved, err := runObjectiveChat(ctx, interrupts, cs, reader, first)
	if err != nil {
		return err
	}
	if !saved {
		fmt.Fprintln(w, "No objective saved; nothing written.")
		return nil
	}
	return planStep(ctx, interrupts, cs, reader, false)
}

// objectiveFromFlag turns -objective's value into the path of an objective file, saving text to a new file first.
//
// Notes:
//   - The value is trimmed first. A value naming an existing file is that file (a directory is an error).
//   - One word ending in ".md" (any case) that names no file is an error ("<value>: no such file"): most likely a typo,
//     not an objective.
//   - Anything else is the objective's text. It is saved to objective.md in the current directory, or to
//     objective-<YYYYMMDD-HHMMSS>.md (from now) if that exists; an existing file is never overwritten (O_EXCL). The
//     text is written trimmed, ending in one newline, and "Saved the objective to <file>." is printed on w.
func objectiveFromFlag(value string, now time.Time, w io.Writer) (string, error) {
	text := strings.TrimSpace(value)
	if info, err := os.Stat(text); err == nil {
		if info.IsDir() {
			return "", fmt.Errorf("-objective: %s is a directory, want a file or the objective's text", text)
		}
		return text, nil
	}
	if !strings.ContainsAny(text, " \t\r\n") && strings.EqualFold(filepath.Ext(text), ".md") {
		return "", fmt.Errorf("-objective: %s: no such file", text)
	}

	path := "objective.md"
	if _, err := os.Stat(path); err == nil {
		path = "objective-" + now.Format("20060102-150405") + ".md"
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // never overwrite
	if err != nil {
		return "", fmt.Errorf("saving the objective: %w", err)
	}
	if _, err := f.WriteString(text + "\n"); err != nil {
		f.Close()
		return "", fmt.Errorf("saving the objective: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("saving the objective: %w", err)
	}
	fmt.Fprintf(w, "Saved the objective to %s.\n", path)
	return path, nil
}

// planStep makes the plan for the saved objective in pd and asks the user to accept it.
//
// Notes:
//   - fromFlag (the objective came from -objective): an existing plan that is up to date (plan.IsStale is false) and
//     passes CheckComplete (the checks a new plan passes; a hand edit may have broken it) is shown and nothing else
//     happens; one that fails the checks is an error listing the problems. A plan file that can't be read back is an
//     error naming it. Without fromFlag the user chose to write the objective anew, so an existing plan is replaced.
//   - A stale plan (fromFlag, the objective changed since it was made) is updated, not replaced (DECISIONS.md
//     § 2026-12-03): startPlanUpdate takes the plan's lock (a run in progress is an error) and loads its run history,
//     the planner runs with update_plan (planUpdate.job), and the changed and added tasks are shown in full, then
//     askReruns (for each done task that would run again because an earlier one runs: "Run it again?", default yes, no
//     for an external task; a no writes "keep done:"), then updateSummary (after the answers, so its statuses and
//     "Next run" counts are those of the plan that is written), then "Accept this update? [Y/n]: ". Turning it down works as for a new plan; after /save the
//     update runs again, from the same plan on disk. The lock is released before "Run now?" (and on any other way out).
//   - The plan goes to pd.PlanPath (-plan, else next to the objective). A file there that is not a plan (no front
//     matter, and Cleanup fails or finds no tasks) is the user's own file: only at a -plan path, and it is replaced
//     only after "<file> exists and is not a plan. Replace it? [y/N]: " (-yes never answers it: an error instead).
//   - The old plan file is only replaced when a new plan is accepted (writeFileAtomic). Its "objective:" line is
//     written relative to the plan's folder (objectivePathFromPlan).
//   - A new plan is shown in full (p.Body(): the file without its front matter), then plan.Summary, before the question.
//   - -yes (AssumeYes) accepts without asking. Otherwise "Accept this plan? [Y/n]: "; no asks
//     "Enter chat mode to discuss and revise the plan (Y/n)? : ". Yes there asks "What would you like to change in the
//     plan? " and reopens the objective chat with one message holding the turned-down plan and the change
//     (planner.RevisionNote); after
//     /save the plan is made again and the questions repeat. No, Ctrl+D, or leaving the chat without /save write
//     nothing.
//   - Ctrl+C during the planner run ends plan mode with nothing written (runPlanner reports it).
//   - After the plan is written, or an existing one is up to date: afterPlan ("Run now? [y/N]", -yes answers yes, whose
//     yes is an *ErrRunPlan for the caller; after no, "Edit objective? [Y/n]", which reopens the chat and, after /save,
//     calls planStep again to update the plan).
func planStep(ctx context.Context, interrupts <-chan os.Signal, cs *ChatSession, reader promptReader, fromFlag bool) error {
	pd := cs.ModeDetails.(*planModeDetails)
	w := cs.OutBuffer
	planPath := pd.PlanPath
	noPlan := func() error {
		fmt.Fprintf(w, "No plan written. To plan again: %s\n", replanCommand(cs, pd))
		return nil
	}

	// what is at planPath now: nothing, a plan, a broken plan, or (only at a -plan path) a file of the user's that isn't a plan
	replaceAsk := false // a -plan file that isn't a plan: ask before replacing it
	var upd *planUpdate // set when the objective changed since the plan was made: the plan is updated, not replaced
	data, err := os.ReadFile(planPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	default:
		old, _, cleanupErr := plan.Cleanup(data)
		isPlan := cleanupErr == nil && len(old.Tasks) > 0
		switch {
		case !isPlan && cs.Config.PlanFile != "" && !hasFrontMatter(data):
			replaceAsk = true
		case !fromFlag:
			// the user is writing the objective anew: an existing plan is replaced once a new one is accepted
		case cleanupErr != nil:
			return fmt.Errorf("%s: %w", planPath, cleanupErr)
		default:
			if old.IsStale(pd.Objective.Hash()) {
				// the objective changed: update the plan (its runs' history stays with it), holding its lock meanwhile
				if upd, err = startPlanUpdate(cs, planPath, old); err != nil {
					return err
				}
				defer upd.release()
				break
			}
			// the same checks a new plan passes before it is saved: a hand edit may have broken it
			if err := old.CheckComplete(cs.Config.MaxPlanTasks); err != nil {
				return fmt.Errorf("%s is not ready to run; fix it, or delete it to plan from scratch:\n%w", planPath, err)
			}
			fmt.Fprint(w, plan.Summary(old))
			fmt.Fprintf(w, "%s is up to date with %s.\n", planPath, pd.ObjectivePath)
			return afterPlan(ctx, interrupts, cs, reader, old)
		}
	}

	for {
		job, update := newPlanJob(cs, pd), (*planner.UpdatePlan)(nil)
		if upd != nil {
			job, update = upd.job(cs, pd) // a new tool each time: the objective may have been revised since
		}
		p, err := runPlanner(ctx, interrupts, cs, job)
		if errors.Is(err, errPlannerInterrupted) {
			fmt.Fprintln(w, "Planning interrupted.")
			return noPlan()
		}
		if err != nil {
			return err
		}
		question := "Accept this update? [Y/n]: "
		if upd != nil {
			// only the new text (changed and added tasks); then the re-run questions (-yes: none asked); then the
			// changes and what the next run does, drawn after the answers so they match the plan that is written
			fmt.Fprint(w, "\n"+changedTasks(upd.old, p))
			if p, err = askReruns(ctx, cs, reader, p, upd.state); errors.Is(err, io.EOF) {
				return noPlan()
			} else if err != nil {
				return err
			}
			fmt.Fprint(w, updateSummary(upd.old, p, update.RemovedWhy, upd.state))
		} else {
			question = "Accept this plan? [Y/n]: "
			fmt.Fprint(w, "\n"+p.Body()+"\n"+plan.Summary(p)) // the plan as its file will read (no front matter), then the summary
		}
		accept := cs.Config.AssumeYes
		if !accept {
			answer, err := reader.AskLine(ctx, question)
			if errors.Is(err, io.EOF) {
				return noPlan()
			}
			if err != nil {
				return err
			}
			accept = isYes(answer, true)
		}
		if accept && replaceAsk {
			if cs.Config.AssumeYes {
				return fmt.Errorf("%s exists and is not a plan; -yes doesn't replace it. Choose another -plan file, or move it away", planPath)
			}
			answer, err := reader.AskLine(ctx, planPath+" exists and is not a plan. Replace it? [y/N]: ")
			if errors.Is(err, io.EOF) || (err == nil && !isYes(answer, false)) {
				return noPlan()
			}
			if err != nil {
				return err
			}
		}
		if accept {
			p.ObjectivePath = objectivePathFromPlan(planPath, pd.ObjectivePath)
			if err := writeFileAtomic(planPath, []byte(p.Markdown())); err != nil {
				return fmt.Errorf("could not save %s: %w", planPath, err)
			}
			if upd != nil {
				upd.release() // before "Run now?": auto mode takes the lock itself
				fmt.Fprintf(w, "Wrote %s (version %d, %d tasks).\n", planPath, p.Version, len(p.Tasks))
			} else {
				fmt.Fprintf(w, "Wrote %s (%d tasks).\n", planPath, len(p.Tasks))
			}
			return afterPlan(ctx, interrupts, cs, reader, p)
		}

		answer, err := reader.AskLine(ctx, "Enter chat mode to discuss and revise the plan (Y/n)? : ")
		if errors.Is(err, io.EOF) || (err == nil && !isYes(answer, true)) {
			return noPlan()
		}
		if err != nil {
			return err
		}
		first, err := askLineNotBlank(ctx, reader, "What would you like to change in the plan? ")
		if errors.Is(err, io.EOF) {
			return noPlan()
		}
		if err != nil {
			return err
		}
		// one user message (the plan and the change together), never two in a row: Anthropic refuses that
		pd.saved = false
		saved, err := runObjectiveChat(ctx, interrupts, cs, reader, planner.RevisionNote(p, first))
		if err != nil {
			return err
		}
		if !saved {
			return noPlan()
		}
	}
}

// errPlannerInterrupted is returned by runPlanner when Ctrl+C stopped the planner run.
var errPlannerInterrupted = errors.New("planner run interrupted")

// plannerReminders is how many times runPlanner reminds a planner that replied with text instead of calling
// propose_plan. [agent] Small models often announce a tool call ("I'll now call propose_plan") without making it.
const plannerReminders = 2

// plannerReplyMax is how many characters of the planner's last reply the no-plan error shows.
const plannerReplyMax = 800

// plannerJob is what one planner run does: its tool, its prompts, and how to get the plan the tool accepted.
// [agent] A new plan (propose_plan) and a plan update (update_plan) share everything else in runPlanner: the session
// copy, hidden replies, the trace, Ctrl+C, the turn timeout and the reminders.
type plannerJob struct {
	tool     tools.Tool        // propose_plan or update_plan
	prompt   string            // the system prompt: planner.PlanPrompt or planner.UpdatePrompt
	first    string            // the first user message: planner.PlanMessage or planner.UpdateMessage
	reminder string            // sent when the model replies with text instead of calling the tool
	accepted func() *plan.Plan // the plan the tool accepted; nil until it accepts one
	label    string            // what the user is told while it runs ("Making the plan for …")
}

// newPlanJob returns the planner job that makes a first plan for the saved objective in pd, with propose_plan.
//
// Notes: none.
func newPlanJob(cs *ChatSession, pd *planModeDetails) plannerJob {
	propose := planner.NewProposePlan(pd.ObjectivePath, *pd.Objective, cs.Config.MaxPlanTasks)
	return plannerJob{
		tool:     propose,
		prompt:   planner.PlanPrompt,
		first:    planner.PlanMessage(pd.ObjectivePath, *pd.Objective),
		reminder: planner.ProposeReminder,
		accepted: func() *plan.Plan { return propose.Accepted },
		label:    "Making the plan for " + pd.ObjectivePath + " ...",
	}
}

// runPlanner runs one planner job on the saved objective in pd and returns the plan its tool accepted.
//
// Notes:
//   - It runs one ReAct turn on a copy of cs with job.prompt as the system message, no prior messages (the planner
//     sees only its first message, not the chat), and its own tools: the built-in and MCP tools (pd.plannerTools,
//     without update_objective) plus job.tool.
//   - The planner's reply text is hidden (planOutput.hideReplies; -debug shows it): planStep shows the checked plan.
//   - The turn is traced as a task "plan", is limited by turnTimeoutSeconds like a chat turn, and is cancelled by
//     Ctrl+C (then it returns errPlannerInterrupted).
//   - When the model replies with text and no tool call that is accepted, it is reminded (job.reminder, as the next
//     user message after its reply) up to plannerReminders times, each a new ReAct loop over the messages so far. All
//     of it is one task and shares the turn timeout.
//   - Running out of steps is an error. Still no plan after the reminders is an error that shows the planner's last
//     reply (its text is hidden while it runs) and how to plan the saved objective again (plannerNoPlanError).
func runPlanner(ctx context.Context, interrupts <-chan os.Signal, cs *ChatSession, job plannerJob) (plan.Plan, error) {
	pd := cs.ModeDetails.(*planModeDetails)
	registry, err := tools.NewToolRegistry(slices.Concat(pd.plannerTools, []tools.Tool{job.tool}))
	if err != nil {
		return plan.Plan{}, err
	}
	pcs := *cs // [agent] a shallow copy: same provider, recorder, hooks and output; its own system message and tools
	pcs.Tools = registry
	pcs.SystemMsg = createSystemMessage(job.prompt)
	if po, ok := cs.Output.(planOutput); ok {
		po.hideReplies = true // [agent] the planner's prose isn't for the user; the checked plan is shown by planStep
		pcs.Output = po
	}

	cs.Output.System(job.label)
	taskTrace := trace.StartTask(cs.Recorder, "plan "+pd.ObjectivePath)
	defer taskTrace.End()

	discardStrayInterrupts(interrupts)
	turnCtx, stop := createInterruptWatcher(ctx, interrupts)
	defer stop()
	if secs := cs.Config.TurnTimeoutSeconds; secs > 0 {
		var cancel context.CancelFunc
		turnCtx, cancel = context.WithTimeout(turnCtx, time.Duration(secs)*time.Second)
		defer cancel()
	}

	var msgs []model.ChatMessage // the run so far, the context of the next loop
	next := model.CreateChatMessage("user", "user", job.first, "", nil)
	for reminded := 0; ; reminded++ {
		turnMsgs, err := reActLoop(turnCtx, &pcs, taskTrace, msgs, next)
		if err != nil {
			taskTrace.Fail(err)
			if ctx.Err() == nil && errors.Is(err, context.Canceled) {
				return plan.Plan{}, errPlannerInterrupted
			}
			return plan.Plan{}, fmt.Errorf("the planner failed: %w", err)
		}
		if p := job.accepted(); p != nil {
			return *p, nil
		}
		// [agent] no error and no plan: the loop ended on a reply without tool calls (the last message)
		if reminded == plannerReminders {
			err := plannerNoPlanError(turnMsgs[len(turnMsgs)-1].Content, reminded, replanCommand(cs, pd))
			taskTrace.Fail(err)
			return plan.Plan{}, err
		}
		msgs = append(msgs, turnMsgs...)
		next = model.CreateChatMessage("user", "user", job.reminder, "", nil)
	}
}

// plannerNoPlanError returns the error for a planner that never called propose_plan: the planner's last reply
// (indented, cut to plannerReplyMax characters), and replan, the command that plans the saved objective again.
//
// Notes:
//   - The reply is shown because the planner's text is hidden while it runs; without it the error says nothing about why.
func plannerNoPlanError(lastReply string, reminded int, replan string) error {
	reply := strings.TrimSpace(lastReply)
	if reply == "" {
		reply = "(no text)"
	} else if cut, wasCut := textutils.CutRunes(reply, plannerReplyMax); wasCut {
		reply = cut + " …"
	}
	return fmt.Errorf("the planner stopped without proposing a plan (reminded %d times). Its last reply:\n  %s\n"+
		"The objective is saved; to plan it again: %s",
		reminded, strings.ReplaceAll(reply, "\n", "\n  "), replan)
}

// planPathFor returns where plan mode writes the plan for the objective at objectivePath: planFlag (-plan) if given,
// else plan.PathFor(objectivePath).
//
// Notes: none.
func planPathFor(planFlag, objectivePath string) string {
	if planFlag != "" {
		return planFlag
	}
	return plan.PathFor(objectivePath)
}

// replanCommand returns the command that plans pd's objective again: "minagent -mode plan -objective <file>", plus
// "-plan <file>" when the plan's path came from -plan.
//
// Notes: none.
func replanCommand(cs *ChatSession, pd *planModeDetails) string {
	cmd := "minagent -mode plan -objective " + pd.ObjectivePath
	if cs.Config.PlanFile != "" {
		cmd += " -plan " + pd.PlanPath
	}
	return cmd
}

// objectivePathFromPlan returns objectivePath written relative to the plan file's folder, for the plan's "objective:"
// line.
//
// Notes:
//   - Uses "/" on every OS. If either path can't be made absolute, or no relative path exists (another Windows drive),
//     objectivePath is returned as given.
//   - [agent] Only plan mode's update (step U) reads "objective:"; auto mode never does.
func objectivePathFromPlan(planPath, objectivePath string) string {
	planDir, err1 := filepath.Abs(filepath.Dir(planPath))
	obj, err2 := filepath.Abs(objectivePath)
	if err1 != nil || err2 != nil {
		return objectivePath
	}
	rel, err := filepath.Rel(planDir, obj)
	if err != nil {
		return objectivePath
	}
	return filepath.ToSlash(rel)
}

// hasFrontMatter reports whether data starts with a "---" line (after blank lines), as every plan file plan mode writes
// does.
//
// Notes:
//   - Tells a broken plan (an error to fix) from a file of the user's that isn't a plan at all (asked before it is
//     replaced).
func hasFrontMatter(data []byte) bool {
	return strings.HasPrefix(strings.TrimLeft(string(data), " \t\r\n\ufeff"), "---")
}

// askObjectivePath asks where to save the new objective until it gets a usable answer, and returns the path.
//
// Notes:
//   - An empty answer means objective.md; ".md" is added when missing; a relative path is relative to the current
//     directory (newObjectivePath). A missing parent directory, or a directory given as the file, asks again.
//   - An existing file asks "<path> already exists. Overwrite (y/N)?: "; anything but y or yes asks for the name again.
//   - Ctrl+D at either question returns io.EOF.
func askObjectivePath(ctx context.Context, reader promptReader, w io.Writer) (string, error) {
	for {
		answer, err := reader.AskLine(ctx, "Planning mode for a new objective: Name or path for the new objective file (default: objective.md | Ctrl+D to cancel): ")
		if err != nil {
			return "", err
		}
		path, err := newObjectivePath(answer)
		if err != nil {
			fmt.Fprintln(w, err)
			continue
		}
		info, err := os.Stat(path)
		if err == nil && info.IsDir() {
			fmt.Fprintf(w, "%s is a directory; give a file name.\n", path)
			continue
		}
		if err == nil {
			answer, err := reader.AskLine(ctx, path+" already exists. Overwrite (y/N)?: ")
			if err != nil {
				return "", err
			}
			if !isYes(answer, false) {
				continue
			}
		}
		return path, nil
	}
}

// newObjectivePath turns the answer to the file-name question into the objective's path.
//
// Notes:
//   - Blank means "objective.md"; ".md" (any case) is added when the name doesn't end in it; the path is cleaned.
//   - The parent directory must exist (it is never created): otherwise the error is "No such directory: <dir>".
func newObjectivePath(answer string) (string, error) {
	path := strings.TrimSpace(answer)
	if path == "" {
		path = "objective.md"
	}
	if !strings.EqualFold(filepath.Ext(path), ".md") {
		path += ".md"
	}
	path = filepath.Clean(path)
	if info, err := os.Stat(filepath.Dir(path)); err != nil || !info.IsDir() {
		return "", fmt.Errorf("No such directory: %s", filepath.Dir(path))
	}
	return path, nil
}

// askObjectiveText asks "What is your objective? : " until the answer isn't blank, and returns it trimmed.
//
// Notes:
//   - Ctrl+D returns io.EOF.
func askObjectiveText(ctx context.Context, reader promptReader) (string, error) {
	return askLineNotBlank(ctx, reader, "What is your objective? : ")
}

// askLineNotBlank asks prompt until the answer isn't blank, and returns it trimmed.
//
// Notes:
//   - Ctrl+D returns io.EOF.
func askLineNotBlank(ctx context.Context, reader promptReader, prompt string) (string, error) {
	for {
		answer, err := reader.AskLine(ctx, prompt)
		if err != nil {
			return "", err
		}
		if answer = strings.TrimSpace(answer); answer != "" {
			return answer, nil
		}
	}
}

// runObjectiveChat runs the objective chat, starting with first as the user's first message, and reports whether
// /save wrote the objective.
//
// Notes:
//   - It is chatLoop with plan mode's details on the session: first is queued (chatLoop takes it before asking), /view,
//     /save and /edit work, and update_objective changes the draft.
//   - The reminder (planFooter) is printed once here, at the start; the next time is under the final draft.
//   - /exit, /quit or Ctrl+D leave without saving: saved is false and nothing is written.
func runObjectiveChat(ctx context.Context, interrupts <-chan os.Signal, cs *ChatSession, reader promptReader, first string) (bool, error) {
	pd := cs.ModeDetails.(*planModeDetails)
	pd.queued = first
	cs.Output.System(planFooter + " /exit leaves without saving.")
	err := chatLoop(ctx, interrupts, cs, reader)
	return pd.saved, err
}

// showObjective prints the draft (plan mode's /view), or says there is none yet.
//
// Notes:
//   - The draft is empty until the model's first update_objective (or an /edit).
func showObjective(cs *ChatSession, pd *planModeDetails) {
	if *pd.Objective == (objective.Objective{}) {
		cs.Output.System("Nothing in the draft yet.")
		return
	}
	cs.Output.System(fmt.Sprintf("Here is the objective (%s, not saved yet):\n\n%s", pd.ObjectivePath, pd.Objective.Markdown()))
}

// presentObjective prints the final draft and the reminder of how to go on (present_objective).
//
// Notes: none.
func presentObjective(cs *ChatSession, pd *planModeDetails) {
	showObjective(cs, pd)
	cs.Output.System(planFooter)
}

// saveObjective writes the draft to pd.ObjectivePath (plan mode's /save) and marks it saved.
//
// Notes:
//   - A draft with no objective text is not saved: the error says there is nothing to save yet.
//   - pd.confirmSave, when set (the user's own -objective file), is asked first, once; no is an error and nothing is
//     written.
//   - The file is replaced in one step (writeFileAtomic); the user already agreed to overwrite an existing one.
func saveObjective(cs *ChatSession, pd *planModeDetails) error {
	if strings.TrimSpace(pd.Objective.ObjText) == "" {
		return errors.New("Nothing to save yet: the draft has no objective text.")
	}
	if pd.confirmSave != nil {
		if !pd.confirmSave() {
			return errors.New("Not saved; tell me what to change, or /save again.")
		}
		pd.confirmSave = nil // asked once
	}
	if err := writeFileAtomic(pd.ObjectivePath, []byte(pd.Objective.Markdown())); err != nil {
		return fmt.Errorf("Could not save %s: %w", pd.ObjectivePath, err)
	}
	pd.saved = true
	pd.editNote = "" // the saved draft is what the planner sees; an edit note from before is no longer news
	cs.Output.System("Saved " + pd.ObjectivePath + ".")
	return nil
}

// editObjective runs plan mode's /edit: the prompt is filled with the draft, and what the user submits becomes the new
// draft if it reads as an objective.
//
// Notes:
//   - Ctrl+D (or a cancelled context) leaves the draft unchanged.
//   - The text goes through objective.Parse: an error is shown and the draft is unchanged.
//   - On success it says "Draft updated." (the user just saw the text, so it is not shown again), and a note saying what
//     the draft now is (pd.editNote) is put at the start of the user's next message, so the model sees the change on its
//     next turn. No model call is made now.
func editObjective(ctx context.Context, cs *ChatSession, pd *planModeDetails, reader promptReader) {
	text, err := reader.ReadPromptFilled(ctx, strings.Split(strings.TrimSuffix(pd.Objective.Markdown(), "\n"), "\n"))
	if err != nil {
		cs.Output.System("Edit cancelled; the draft is unchanged.")
		return
	}
	o, err := objective.Parse([]byte(text))
	if err != nil {
		cs.Output.System(fmt.Sprintf("The edit was not applied (%v); the draft is unchanged.", err))
		return
	}
	*pd.Objective = o
	cs.Output.System("Draft updated.")
	// told to the model at the start of the user's next message (handleUserInput), not as a message of its own: two user
	// messages in a row would be refused by some providers (Anthropic)
	pd.editNote = "I edited the objective draft myself. It is now:\n\n" + o.Markdown()
}

// writeFileAtomic writes data to path through a temporary file in the same directory and a rename, so path never
// holds half a file.
//
// Notes:
//   - The file gets mode 0644. An existing file at path is replaced; the temporary file is removed on any error.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once the rename has moved it
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// isYes reports whether answer is yes: "y" or "yes" in any case; blank means def.
//
// Notes:
//   - Anything else, "n" and "no" included, is no.
func isYes(answer string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "":
		return def
	case "y", "yes":
		return true
	}
	return false
}

// ErrRunPlan is what plan mode returns when the user chose to run the plan it just wrote or found up to date ("Run
// now?"). It is not a failure: the caller (main) shuts the plan-mode agent down and runs auto mode on Path, exactly as
// `minagent -mode auto -plan <Path> -yes` with the same other flags would (config.FlagsForAuto).
// [agent] A new agent set up for auto mode, not the plan-mode session reused: its tools, rules, prompt and trace
// folder are plan mode's, and a setting left over would quietly change how the run behaves.
type ErrRunPlan struct {
	Path string // the plan file, as plan mode named it
}

// Error says which plan is to run next.
//
// Notes: none.
func (e *ErrRunPlan) Error() string { return "run the plan " + e.Path }

// afterPlan asks what to do with the plan p at pd.PlanPath once it is written or found up to date: run it, or edit the
// objective (which then updates the plan), or neither.
//
// Notes:
//   - "Run now? [y/N]" (askRunNow; -yes answers yes): yes is an *ErrRunPlan for the caller (main runs auto mode).
//   - No: "Edit objective? [Y/n]: " (blank = yes). No, or Ctrl+D, prints the command that runs the plan later. Ctrl+D at
//     "Run now?" does the same without asking it (the input is closed).
//   - Yes: the objective chat reopens with planner.EditNote as its first message (the saved objective and this plan;
//     the model recaps and asks what to change). The draft is already the saved objective, so /view and /edit work.
//     Leaving without /save changes nothing ("Nothing changed; … is still up to date.").
//   - After /save, planStep runs again as with -objective: the saved objective no longer matches the plan, so the plan
//     is updated (or, saved unchanged, found up to date), and afterPlan is asked again. [agent] Calling planStep again
//     reuses its stale check, lock and accept flow instead of a second copy; it recurses once per edit round.
func afterPlan(ctx context.Context, interrupts <-chan os.Signal, cs *ChatSession, reader promptReader, p plan.Plan) error {
	pd := cs.ModeDetails.(*planModeDetails)
	w := cs.OutBuffer
	runLater := func() error {
		fmt.Fprintf(w, "To run it later: %s\n", runCommand(pd.PlanPath))
		return nil
	}
	run, err := askRunNow(ctx, cs, reader, pd.PlanPath)
	if run {
		return &ErrRunPlan{Path: pd.PlanPath}
	}
	if errors.Is(err, io.EOF) {
		return runLater()
	}
	if err != nil {
		return err
	}
	answer, err := reader.AskLine(ctx, "Edit objective? [Y/n]: ")
	if errors.Is(err, io.EOF) || (err == nil && !isYes(answer, true)) {
		return runLater()
	}
	if err != nil {
		return err
	}
	pd.saved, pd.editNote = false, ""
	saved, err := runObjectiveChat(ctx, interrupts, cs, reader, planner.EditNote(pd.ObjectivePath, *pd.Objective, pd.PlanPath, p))
	if err != nil {
		return err
	}
	if !saved {
		fmt.Fprintf(w, "Nothing changed; %s is still up to date.\n", pd.PlanPath)
		return runLater()
	}
	return planStep(ctx, interrupts, cs, reader, true)
}

// runCommand returns the command that runs the plan at planPath in auto mode, the path quoted if it needs it.
//
// Notes: none.
func runCommand(planPath string) string {
	if strings.ContainsAny(planPath, " \t'\"") {
		return fmt.Sprintf("minagent -mode auto -plan %q", planPath)
	}
	return "minagent -mode auto -plan " + planPath
}

// askRunNow asks "Run now? [y/N]" about the plan at planPath and reports whether the answer was yes.
//
// Notes:
//   - -yes answers yes (`-mode plan -objective x -yes` plans and runs in one go). Gates and resume questions in the
//     run are still never answered by -yes.
//   - Yes prints "Starting auto mode on …". Ctrl+D returns false and io.EOF; the caller says how to run it later.
func askRunNow(ctx context.Context, cs *ChatSession, reader promptReader, planPath string) (bool, error) {
	w := cs.OutBuffer
	if cs.Config.AssumeYes {
		fmt.Fprintf(w, "Running it now (-yes; same as: %s)\n", runCommand(planPath))
		return true, nil
	}
	answer, err := reader.AskLine(ctx, "Run now? [y/N]: ")
	if err != nil {
		return false, err
	}
	if !isYes(answer, false) {
		return false, nil
	}
	fmt.Fprintf(w, "Starting auto mode on %s (same as: %s)\n", planPath, runCommand(planPath))
	return true, nil
}
