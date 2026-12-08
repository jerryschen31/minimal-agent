# PLAN: refocus — a minimal MCP host with skills, A2A and an orchestrator

Status: **direction agreed 2026-12-07** (`DECISIONS.md § 2026-12-07 — Refocus`). R1 (freeze as `mvps/mvp5/`) done the
same day; R2 onwards not started. Supersedes the remaining steps of `PLAN-auto-mode.md`, `PLAN-plan-mode.md` and
`PLAN-plan-apply.md` (orchestrator mode as planned there is replaced by R5/R8).

## What this agent is

The schematic in `scratch/mcp.png`: the agent is an **MCP host**.

- **Capabilities come from MCP servers.** The built-in core stays small: the ReAct loop, providers, context window,
  tracing, approval hooks and the workspace-confined file tools.
- **Taste, policy and conventions come from skills**: markdown files (`SKILL.md`), like Claude skills. Skills are advice
  the model reads; hard limits stay in hooks (`denyRules`/`askRules`), which the code enforces.
- **Other agents are reached over A2A**: share capabilities, hand off tasks, coordinate state.
- **Autonomous mode stays essential**: a long-term goal, an orchestrator LLM that starts workers, keeps talking to them
  and creates new tasks until the goal is met.
- **Plan mode is a necessity, not the centerpiece**: like Claude Code's plan mode. The plan is the way in, not a
  contract.

What goes: the plan as a lockfile. The objective↔plan hash sync, `update_plan`, re-run questions, Go-side task
scheduling (`tasksToRun`), the plan parser/diff/cleanup, and the director's pass/fail verdicts. The full engine is kept
for reading in `mvps/mvp5/`.

## Rule for this work: no bloat

After R1, removing code is the default. A feature earns its place by serving the purpose above. When a simpler
design does 90% of the job, take it and write down the 10% given up. Deleted tests are listed in the slice's
`SESSION.md` entry, as usual.

## Steps

### R1. Freeze the current root as `mvps/mvp5/` — done 2026-12-07

`git archive HEAD` of the root packages, module renamed to `github.com/jerryschen31/minimal-agent/mvp5`, codemap
regenerated; builds, vets and passes its tests. Read-only from now on, like mvp1–mvp4.

### R2. Delete the plan engine

Remove `plan/`, `objective/`, `agent/planner/` (`update_plan`, `propose_plan`), `agent/director/` (verdict tools),
`agent/planmode.go`, `agent/planupdate.go`, `agent/auto*.go`, `agent/manifest.go` if nothing else needs it, the
plan/auto parts of `main.go` and `config/` (flags, keys, `GetDefaultConfig("plan")`/`("auto")` if they become empty),
`docs/plan-format.md`, `docs/objective-format.md`, `docs/auto-mode.md`, and their tests.

Keep, maybe moved: `usageMeter` (`agent/meter.go`), `state/`'s `Journal` (synced append, torn last line) and `Lock`
until R3 decides what it needs; the hooks, approval, tracing and workspace code are untouched.

*Downside:* between R2 and R5 there is no autonomous mode at the root; `mvps/mvp5/` still runs it.
*Why delete before rebuilding:* the new pieces are designed fresh, not adapted; editing around 7,000 lines that are
going away costs more than it teaches.

### R3. Conversation log and `-resume`

The only state needed for recovery is **the conversation**. (Claude Code works this way: an append-only transcript,
reloaded by `--resume`; plan and to-do list live inside it.)

- A file-backed `memory.ChatHistory` (`chatStoreType: "file"`, the slot already exists): one JSON line per message,
  synced before `Append` returns, in `~/.minagent/sessions/<id>.jsonl`. `Append` gains an `error` return.
- `-resume [id]` (latest if no id) reloads it. A torn last line is dropped.
- **Repair on load:** an assistant tool call with no result gets an error result, "interrupted: the call may or may
  not have run". Same rule as everywhere else: a failure becomes an observation, and the model decides.
- One process per session: an OS file lock (from `state/`).
- Trace files stay as they are; they are for people, the log is for the model.

Open: does `state/` shrink to this, or does `memory` take the two pieces it needs and `state/` goes?

### R4. Plan mode, Claude Code style

- `/plan` in chat, or `-mode plan [-obj file|text]` (the objective only supplies the first user message).
- While on, a `BeforeTool` hook refuses every tool that isn't read-only (policy as a hook).
- The planning prompt is a built-in skill once R6 exists; until then a constant.
- `exit_plan(plan)` shows the plan and asks "Approve? [Y/n]". Yes: write `<name>.plan.md` (free markdown), turn the hook
  off, and the same session carries on and does the work — or, with `-mode auto`, the plan goes to the orchestrator
  (R5). No: the user says what to change and planning continues.

### R5. Orchestrator (autonomous mode), in-process workers

The orchestrator is an ordinary agent session with its own tools:

| Tool | Does |
|---|---|
| `start_worker(task, instructions)` | starts a worker session on a task, returns an id at once |
| `message_worker(id, text)` | answer a worker's question, correct it, extend its task |
| `wait_workers(ids)` | block until those workers reply; returns their final messages |
| `update_tasks(list)` | its own to-do list (lives in its conversation, so it survives a resume) |
| `ask_person(question)` | stuck or needs a decision; no terminal → the run stops "needs a person" (exit 3) |
| `finish(summary)` | goal met; ends the run |

- A worker is the same harness: its own memory, the shared policy hooks (delegation can't route around approval), the
  tools and skills its config gives it.
- Long runs: the goal and the current task list are re-sent every turn, so compaction can't lose them. Budgets
  (`runTokenBudget`, `taskTokenBudget`, `runTimeoutMinutes`) carry over with the meter.
- Resume: the orchestrator reloads its log (R3). Each worker has its own log; one that was mid-task is resumed or
  reported back as interrupted.
- Input: `-mode auto -goal <file|text>` or a plan from R4.

Open: parallel workers from the start (goroutines, `wait_workers` on several ids) or serial first?

### R6. Skills

`skills/<name>/SKILL.md` with `name` and `description` frontmatter (from config `skillDirs`). Name + description go in
the system prompt; `load_skill(name)` returns the body (progressive disclosure, like Claude skills). Used by chat,
workers and the orchestrator alike.

### R7. A2A client

Each configured remote agent is read from its Agent Card and wrapped as a tool (`ask_<agent>`), the way `mcpconnect`
wraps an MCP tool as a `tools.Tool`. R5's workers can then be A2A agents: a local child process or a remote one. A2A
task states (`working`, `input-required`, `completed`) map onto `message_worker`/`wait_workers`.

### R8. A2A server

Publish an Agent Card and accept `message/send`, so this agent can be a worker for another orchestrator, including its
own (`-mode worker`, replacing mvp4's MCP-stdio worker).
