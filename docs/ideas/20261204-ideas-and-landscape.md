# Ideas & landscape — 2026-12-04

## TL;DR

- **A correction first.** Yesterday's report said no code had landed since 11-20. That was out of date by the end of the same day. PR #52 (plan updates, about 2,800 lines across 33 files, roughly half of them tests) merged on 12-03. When the objective changes, plan mode now *updates* the plan instead of failing. The update keeps, changes, adds or removes tasks, re-runs everything after the first changed task, and asks before re-running finished tasks. This builds the "plan as lockfile" idea from THOUGHTS.md.
- It moves the "durable and auditable" part of the thesis forward. It also adds a new LLM call (`update_plan`) whose main risk ("changed more than asked") only a person's review catches. That call is a good first eval target: one call, no tools run, and the right answer can be scored (idea 1).
- Still open: the plan-update path has **not been tried with a real model** (SESSION.md says so). The director still misses failing exit codes, because `runcommand.go:265` writes `[exit status N]` at the end of the output and `director/prompt.go`'s 500-byte cut keeps only the start.
- Landscape: spec-driven tools are now mainstream. GitHub's Spec Kit has about 154k stars, and Taskmaster has 28.6k. Taskmaster's `update --from` *skips* finished tasks, while minimal-agent *re-runs* everything downstream. Neither project measures how much of the plan an update rewrote.
- **Recommendation:** do the live gpt-5-mini run SESSION.md already plans, but fix the exit-status cut first and save the update round as eval case #1. Then start orchestrator mode.

## Part 1 — Direction

**What shipped and whether it helps.** The plan-update work (U0–U3, E1, the re-run questions, and the PR #53 summary fix) is the most thesis-aligned feature since auto mode. Four parts of it are worth naming:

- Kept tasks are copied byte for byte by Go, not by the model, so their definition hash survives.
- The re-run rule ("a done task is skipped only if it finished after every task before it") lives in the runner, so a hand-edited plan obeys it too.
- A no to "Run it again?" is written into the plan itself as `keep done:`, which leaves an audit trail.
- External-effect tasks now ask before re-running at run time as well. A Copilot review found that this promise had never been enforced.

The project is not drifting. One thing is worth watching, though. This was a large slice (U0 to E1 in one day) designed with no evidence from a real model, which is the same pattern earlier reports flagged. The config templates now target `gpt-5-mini` through the OpenAI-compatible adapter. So the "capable model" blocker from the 12-03 report is weaker than it said: the Anthropic adapter is no longer required for a real run.

Ideas already covered in earlier reports are not repeated here: replay eval, oneshot, director evidence, `check:` lines, run diff, idempotency, crash tests, run bundle, context inspector, pre-run estimate, worker as MCP server, approval-derived rules, ACP front end, signal-integrity tests, dev/held-out splits, dogfood log.

### 1. An eval for "minimal change" in `update_plan`

**Idea.** Build a fixture set of tuples (old objective, new objective, current plan, task states), each with the expected operations: which tasks should be `keep`, which `change`, and which are `add`/`remove`. Score each model reply on three things: (a) over-reach, meaning tasks changed that should have been kept; (b) under-reach, meaning a needed change was missed; (c) **re-run cost**, meaning how many done tasks the result would re-run under `tasksToRun`. Run each case N times.

**Who.** Anyone who uses a plan or spec file with an agent. DECISIONS.md admits the gap: "only the user's review catches a change that went further than asked." Spec-driven writers make the same point: agents act on stale specs "without flagging mismatches" ([Augment](https://www.augmentcode.com/blog/what-spec-driven-development-gets-wrong)).

**Differentiation.** Spec Kit and Taskmaster regenerate or update tasks with an LLM, and neither publishes a measure of how much an update rewrote. Your `update_plan` already turns a free-text update into a small, typed set of operations, which makes it *scorable*. Most harnesses cannot score updates this way.

**Learn.** The first eval worth building is usually narrow: one LLM call, a structured output and a deterministic scorer. Running the same case several times also shows how much the result varies between runs.

**First slice.** Three fixtures built from `examples/objective-test-5.md`: a typo fix (expect all `keep`), one changed requirement (expect one `change`), and a new requirement (expect one `add`). Write a Go test behind an env flag that calls the real provider 5 times and prints the over-reach and re-run counts.

**Downside.** The expected operations are your judgment, and a borderline case has more than one right answer. Allow a set of acceptable answers per case, not one.

### 2. Read-sets: re-run only what a change actually affects

**Idea.** The cascade re-runs *every* later task, which is safe but costly. The journal already records the paths each write tool changes (`FileHashes`). Also record the paths each task *reads* (`read_file`, `list_directory`, `search`). Then a downstream task needs to run again only if a re-run task changed something it read. This is the rule `make` and Bazel use for builds.

**Who.** Anyone with long plans who changes an early task. The decision log names the cost as the downside ("a small change to an early task re-runs everything after it").

**Differentiation.** Taskmaster's `update --from` filters on `id >= from AND status != done` ([migration plan](https://glama.ai/mcp/servers/@eyaltoledano/claude-task-master/blob/a4bde62ba91a150aa0d5a262c2e8fdb1cf97220f/update-task-migration-plan.md)). That is the opposite trade-off: it never re-runs done work. I found no harness that decides re-runs from recorded inputs.

**Learn.** How incremental builds track dependencies, and why this approach is unsound when there are hidden inputs.

**First slice.** Shadow mode only. Record read paths in `tool_after`, and have the update summary print "under a read-set rule, 3 of these 6 re-runs would be skipped". Do not change behaviour yet.

**Downside.** `run_command` reads files you cannot see (`go test` reads the whole module), and so does the model's own knowledge from earlier tasks. Any task that ran a command must count as "read everything", which may leave little to save. Shadow mode tells you whether it does.

### 3. Requirement traceability: objective line → task → verdict

**Idea.** `-mode plan -trace` prints a table with one row per objective bullet. Each row shows which task(s) cover the bullet and each task's last verdict and evidence from the journal. Bullets that no task covers are flagged.

**Who.** A person asking "did it do *everything* I asked?" after an unattended run. This is the audit question a reviewer actually asks.

**Differentiation.** Coding CLIs report what the agent did; this reports what the user asked for against what was done. It uses data you already have: the objective copy inside the plan, the task list and the journal.

**Learn.** Where the planner silently drops a requirement. This is a planning failure that no tool-level test can catch.

**First slice.** Ask the planner to add a `covers:` line (bullet numbers) to each task. Then print the uncovered bullets after `propose_plan` and `update_plan`.

**Downside.** Another field the model can get wrong. Matching bullets to tasks is the model's claim, not a proof.

### 4. Mutation testing for the scheduler

**Idea.** SESSION.md already records manual mutation checks, for example "dropping the finish-order test or the cascade each fails a test". Automate this for `tasksToRun`, `state.Rebuild` and `plan.Diff`. A tool flips conditions and removes statements, then reports the changes that no test caught.

**Who.** You. THOUGHTS.md notes a test-to-code ratio of about 1.7:1 and asks for "fewer, more meaningful tests". Mutation testing measures how meaningful the tests are, which line coverage cannot.

**Learn.** Testing as evidence: which invariants the tests really enforce, and which tests could go.

**First slice.** Run an open-source Go mutation tool on `state/` once and read the surviving mutants.

**Downside.** It is slow, its output is noisy, and it is easy to over-react to equivalent mutants.

**Recommendation.** Before the planned live run, make the one-line fix so the exit status appears **first** in `run_command` output (or keep the tail in `cut`). Then do the live gpt-5-mini run on `objective-test-5.md`, with one edit round, and save the old and new objective plus the model's operations as fixture #1 for idea 1. That turns a run you were going to do anyway into the first lasting measurement. Then start orchestrator step O1. Orchestrator mode multiplies whatever the director misses, so the exit-code fix should come before it.

## Part 2 — Landscape

Figures were read from GitHub on 2026-12-04 through a fetch-and-summarize tool. Release pages often show only a day and month; "year not shown" is noted where it matters. Seven of the nine entries are new to these reports.

**1. Spec Kit, GitHub (new)**: about 154k stars, 13.8k forks, MIT; v1.4.8 released 04 Dec ([repo](https://github.com/github/spec-kit)). It is not a harness. It gives existing coding agents a process run through slash commands: constitution → specify → plan → tasks → implement, with `/speckit-converge` repeated until it reports "Converged". Artifacts are Markdown under `.specify/`, and extension hooks run before or after commands. *Borrow:* "converge" as an explicit loop over the spec. Your director judges each task, but nothing checks the *whole objective* at the end (idea 3).

**2. Taskmaster (new)**: 28.6k stars, MIT with Commons Clause; the latest release, task-master-ai@0.43.1, is dated 31 Mar with no year shown, so it may be stale ([repo](https://github.com/eyaltoledano/claude-task-master)). It parses a PRD into tasks with dependencies and serves them over an MCP server with 36 tools. A `TASK_MASTER_TOOLS` setting trims the tool list to save context. *Borrow:* the tool-subset setting. Your planner and director each get every built-in read tool. Measure whether a smaller set changes behaviour.

**3. Crush, Charm (new; Go)**: 29.3k stars, FSL-1.1-MIT; v0.105.0 released 03 Dec 2026 ([repo](https://github.com/charmbracelet/crush)). It is a Go terminal agent with model switching in the middle of a session, multiple sessions per project, LSP context, and MCP over stdio, http and sse. The v0.105.0 notes add a configurable default `plan` mode and Bash-script plugins, and state plainly that the plugins are "Nothing is signed or sandboxed". *Borrow:* LSP as a context source. Also notice the honesty: a large Go harness also leaves its extension surface unsandboxed and says so.

**4. ADK-Go, Google (new; Go)**: 9.0k stars, Apache-2.0; v2.9.0 released 2026-11-30 according to its changelog ([repo](https://github.com/google/adk-go)). It is a code-first Go toolkit for building, *evaluating* and deploying agents, built by composing agents and aimed at Cloud Run. It requires Go 1.26.11 or later, the same toolchain generation as yours. *Borrow:* read its eval package's case format before designing `evals/`, so your fixtures look familiar to Go readers.

**5. Plandex (new)**: 15.9k stars, MIT; cli/v2.2.1 released 16 Jul (year not shown). The hosted service has been "winding down as of 10/3/2025" ([repo](https://github.com/plandex-ai/plandex)). It plans and runs multi-file tasks with a "cumulative diff review sandbox": changes stay outside the project until applied. Plans are version-controlled with branches. *Borrow:* branching plan versions. Your plans have `plan_version`, but an update overwrites the previous version. Keeping old versions in `runs/NNNN/plan.md` already gives you history; a `-mode plan -log` view would expose it. *Note:* activity has slowed, a reminder that a plan-centred harness needs users to survive.

**6. Qwen Code (new)**: 31.1k stars, Apache-2.0; Release v0.29.4 on 04 Dec ([repo](https://github.com/QwenLM/qwen-code)). It has subagents, "Agent Teams", and `/goal`, which keeps a session working "until a verifier accepts the outcome". It also has auto-memory across sessions, `AGENTS.md` loading, lifecycle hooks before and after tool calls, `/resume`, and Git worktrees to isolate wide edits. *Borrow:* worktrees as the unit of isolation for parallel workers. That is directly relevant to orchestrator mode with `maxParallel`.

**7. goose (revisit: moved)**: now `aaif-goose/goose`, 57.3k stars, Apache-2.0, v1.62.0 on 04 Dec ([repo](https://github.com/aaif-goose/goose)). This is new since the 12-01 report: the README now centres on **oi-kit**, a set of Rust components that composes an agent from a state machine, operations (tool execution, approvals, compaction), providers and context management. An app can resume from saved conversation state "using its own storage". `goose acp` runs it as an ACP backend. *Borrow:* approvals and compaction as named *operations* of one state machine. Your loop treats them as separate code paths.

**8. Codex CLI (revisit, read on GitHub)**: 137k stars, 21.8k forks, Apache-2.0; latest stable rust-v0.174.0 on 04 Dec, and 0.176.0-alpha.14 is already out ([repo](https://github.com/openai/codex)). The 12-01 report used a third-party count. The README says almost nothing about design. *Lesson:* very frequent releases are the norm for the leaders. Your advantage is not speed but the written-down reasons in DECISIONS.md.

**9. StateFrame (new; tiny)**: 6 stars, AGPL-3.0 or commercial; preview release ([repo](https://github.com/FarsideResearch/StateFrame)). Traction is negligible, but the design is a clear contrast: it "never sends chat history". Each request is rebuilt from a typed state frame plus the newest exchange, so the prompt stays within a fixed budget however long the task runs. *Borrow:* your auto mode already gives each task a fresh worker. A typed "what earlier tasks produced" frame, instead of free-text notes, would be the next step toward that.

**Context.** A weekly ranking of 185 harnesses ([digest, 2026-11-29](https://github.com/OpenSourceAssist/Agent-Harnesses-ranklist/releases/tag/digest-2026-11-29)) shows the biggest star gains going to **configs and skills**, not engines: superpowers (+5,751 stars in the week), Anthropic Skills (+3,354) and addyosmani/agent-skills (+1,576). claude-mem, a memory plugin, also gained 1,597. I have not checked that list's methodology.

### Takeaways

- **Spec and plan files are now how people steer agents** (Spec Kit, Taskmaster, Plandex, Qwen's `/goal`). Your lockfile model, with hashed tasks, a re-run rule in Go and `keep done:`, is more rigorous than any of these. Its weak point is the same as theirs: an LLM writes the update. Measure that (idea 1).
- **Verifiers are spreading** (Spec Kit's converge, Qwen's goal verifier, your director). Nobody publishes how often they wrongly accept, so a small public number would stand out.
- **Go has strong frameworks (ADK-Go, Crush) but no auditable plan runner.** That is still your niche.

## Sources

- https://github.com/github/spec-kit
- https://github.com/eyaltoledano/claude-task-master
- https://glama.ai/mcp/servers/@eyaltoledano/claude-task-master/blob/a4bde62ba91a150aa0d5a262c2e8fdb1cf97220f/update-task-migration-plan.md
- https://github.com/charmbracelet/crush
- https://github.com/google/adk-go
- https://github.com/plandex-ai/plandex
- https://github.com/QwenLM/qwen-code
- https://github.com/aaif-goose/goose
- https://github.com/openai/codex
- https://github.com/FarsideResearch/StateFrame
- https://github.com/OpenSourceAssist/Agent-Harnesses-ranklist/releases/tag/digest-2026-11-29
- https://www.augmentcode.com/blog/what-spec-driven-development-gets-wrong
- https://github.com/letta-ai/letta (checked; README says development moved to letta-code; not covered above)
- https://github.com/huggingface/smolagents (checked; 30.7k stars, v1.26.0 on 29 May, year not shown; not covered above)
- Repo: `git log origin/build` (PR #52, commits of 2026-12-03), `SESSION.md`, `DECISIONS.md` (three 2026-12-03 entries), `THOUGHTS.md`, `README.md`, `tools/builtin/runcommand.go`, `agent/director/prompt.go`, `agent/planner/updateplan.go`, `agent/planupdate.go`, earlier reports on `origin/ideas`
