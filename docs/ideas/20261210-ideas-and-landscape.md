# Ideas & landscape — 2026-12-10

## TL;DR

- **No new code since 12-07.** R2 (delete the plan engine) has not started.
- **A failed turn is forgotten, but its side effects are not.** On Ctrl+C, a timeout, a model error or the step limit, nothing from the turn is saved, even if a file was already written. R3's repair rule cannot work until this changes.
- **One bad HTTP reply ends the turn.** The provider does not retry and drops the error body.
- **Landscape:** "interrupted, never silently re-run" and "resume must not widen permissions" appear in Mistral Vibe, zot and Codex releases and docs.
- **Recommendation:** do R2, then make messages survive a failed turn as the first slice of R3.

## Part 1 — Direction

**What shipped.** Nothing since the 12-07 freeze of `mvps/mvp5/` and the refocus docs. The last feature work (plan updates, 12-03) is retired by that refocus. The direction still fits the thesis for durable and traceable runs. Evals are in none of R1–R8.

**Candid view.** A three-day pause is not drift. But these daily reports now produce ideas much faster than the code absorbs them. Treat the older ones (compaction test, read-only marker, MCP name checks) as a backlog, and do not add today's ideas to your plan beyond the first one.

### 1. Save what happened, even when the turn fails

**The finding** (from reading the code; I did not run it). `reActLoop` returns `nil` messages on any error, including `ErrMaxSteps` (`agent/react.go:227`, `:235`, `:267`). `handleUserInput` appends to history only on success (`agent/chat.go:148-161`). So if step 3 runs `write_file` and step 7 fails, the file has changed and the model has no memory of changing it. The default limit is 10 steps.

This was a deliberate choice ("a cancelled turn adds nothing to memory"), so changing it reverses a decision. It also matters for R3: the plan says one line per message and a repair rule for a call with no result. If messages arrive only after a successful turn, that case can never be written.

**Idea.** The loop hands each message to the history as it is created. On failure, give every unanswered tool call an `interrupted: may or may not have run` result, add a short closing note, and put the turn into the context window too.

**Who.** Everyone who presses Ctrl+C, and every later long run.

**Difference.** This is catching up, not standing out: Mistral Vibe and zot both report cut-off calls as interrupted. Your version can be small enough to read in one sitting.

**Learn.** The gap between "the conversation" and "what happened in the world", which is the core of agent durability.

**First slice.** A fake-provider test: one tool call, then an error. Assert that history holds the call and its result.

**Downside.** Half-finished turns stay in context and cost tokens. You must keep your window rules (no orphaned tool results). A user who pressed Ctrl+C to discard a bad turn now needs `/clear`.

### 2. Tell provider errors apart

**The finding.** A non-2xx reply becomes `unexpected status code: 429` and the body is thrown away (`model/openai.go:183`). I found no retry in `model/`.

**Idea.** A typed error with three outcomes: *retry* (rate limit, overload), *shrink* (context too long: compact, then retry once), *stop* (bad key, no quota). Put retry in a `Provider` wrapper, like the usage meter, so the loop does not grow.

**Who.** Anyone on a hosted model, and unattended runs most of all.

**Difference.** Claude Code and Codex already retry. What you can add is a trace event for each retry with its reason and wait.

**Learn.** Backoff, which failures are safe to repeat, and how loosely "OpenAI-compatible" servers agree on errors.

**First slice.** Read the first few KB of the body into the error. That alone makes failures debuggable. Add retry second.

**Downside.** Detecting "context too long" varies by server and may need string matching. Retries can hide a real problem and spend budget.

### 3. Give the R3 log its safety rules up front

**Idea.** The conversation log holds raw tool results, while your trace redacts secrets. Decide four rules before writing it: owner-only permissions; the file tools refuse the sessions folder; approvals and `allow-all` are never restored from a log; and an explicit choice on redaction. R2 touches the nearby code, so keep the `stateDir` refusal (`SetStateDir`) when auto mode goes.

**Who.** Anyone who resumes a session that once read something sensitive.

**Difference.** Codex has been fixing exactly this (see below). A short written rule set with tests is unusual for a small harness.

**Learn.** Persistence creates a new thing to attack: a log the model can read or edit is a way to change what it "remembers".

**First slice.** Three tests: file mode, `read_file` refusal, and a resumed session still asks.

**Downside.** Redacting the log changes what the model sees after resume. Not redacting leaves secrets on disk. `run_command` can read the folder either way.

### 4. Delete with a list of what to keep

**Idea.** In R2, some things lose their only caller but are needed soon. `tools.ErrEndTurn` is used only by planner and director tools today, and R4's `exit_plan` and R5's `finish` will want it. `tools.FileTool` is read only by the auto-mode journal, so it can go unless you want file hashes in traces. Run `golang.org/x/tools/cmd/deadcode` after deleting.

**Who and difference.** Just you; this is hygiene.

**Learn.** Reachability analysis.

**First slice.** Write the keep-list in the R2 `SESSION.md` entry first.

**Downside.** Keeping unused code goes against your "no bloat" rule, so name the step that will use it.

**Recommendation.** R2, then idea 1 with the in-memory history, then the file-backed history. It is the smallest change that makes R3 true, and it fixes a problem chat has today.

## Part 2 — Landscape

Figures were read from GitHub on 2026-12-10 through a fetch-and-summarize tool. Release pages often omit the year. Adopters were not checked. Seven entries are new to these reports; Codex is a revisit.

**1. zot** (Go) — 377 stars, 56 forks, MIT; no releases listed ([repo](https://github.com/patriceckhart/zot)). A small terminal coding agent with JSONL transcripts per directory, `--continue` and `--resume`. Its separate "continuous" mode commits every model request and tool call before and after it runs, and gives each tool a replay policy: `never` (default, including bash, write, edit), `safe` (read, glob), `idempotent` (re-run with a stable key) or `reconcile` (ask the tool whether it happened) ([doc](https://github.com/patriceckhart/zot/blob/main/docs/continuous.md), partly read). *Borrow:* default to `never`, and let a tool opt up. This fits the read-only marker from 12-08.

**2. Mistral Vibe** — 5.6k stars, 847 forks, Apache-2.0; v3.2.2, 09 Dec ([repo](https://github.com/mistralai/mistral-vibe), [releases](https://github.com/mistralai/mistral-vibe/releases)). "Minimal CLI coding agent by Mistral" with approval policies, a sandboxed one-shot run and skills folders. v3.2.0: a tool call cut off by a restart "reaches the model as `interrupted` and is never run again". v3.2.2 lets you resume from the interrupted turn's marker. *Borrow:* that visible marker, so the user sees what the model will be told.

**3. Codex CLI** (revisit) — 137.9k stars, Apache-2.0; v0.177.0, 11 Dec UTC ([repo](https://github.com/openai/codex), [releases](https://github.com/openai/codex/releases), [changelog](https://learn.chatgpt.com/docs/changelog)). Recent notes: read-only chats keep their restrictions across repeated resumes (0.174.0); `--approve-for-me` no longer carries into chats opened with `/new` or `/resume` (0.175.0); resumed workers keep sandbox protections (0.177.0); interrupting during startup keeps the accepted prompt in history (0.174.0). *Borrow:* the permission rules in idea 3. A well-resourced team is still finding these.

**4. Prime Agent** — 23.1k stars, 2.5k forks, MIT; v0.10.8, 09 Dec ([repo](https://github.com/PrimeIntellect-ai/prime-agent)). Its built-in tool is a persistent Python REPL; background sessions survive a closed terminal. A "Continual Harness" keeps prompts, memories, skill descriptions and subagent specs as state, and `/refine` makes small updates with snapshots for rollback, never touching the base prompt. It says plainly it is not a security sandbox. *Borrow:* if you add long-term memory, make every self-edit a reversible snapshot.

**5. any-llm-go, Mozilla** (Go) — 162 stars, 22 forks, Apache-2.0; v0.10.0, 30 Nov ([repo](https://github.com/mozilla-ai/any-llm-go), [releases](https://github.com/mozilla-ai/any-llm-go/releases)). One interface over many providers, using their official SDKs, with normalized errors such as `ErrRateLimit`, `ErrAuthentication` and `ErrContextLength`. No built-in retry is stated. Release v0.2.0 replaced string matching with SDK error types. *Borrow:* those error names as the shape for idea 2. Depending on the library would pull in several SDKs, against your small dependency list.

**6. DBOS Transact Go** — 887 stars, 89 forks, MIT; v1.10.0, 24 Nov ([repo](https://github.com/dbos-inc/dbos-transact-golang)). A library, not a server: workflows checkpoint each step in Postgres or SQLite and resume from the last completed step. The README names AI agents as a use case but describes no agent API, and does not say what happens to a step cut off midway. *Borrow:* nothing to depend on. Use it as the comparison when you explain why a JSONL log is enough for one process.

**7. Cloudflare Agents** — 6.3k stars, 900 forks, MIT; agents@0.36.0, 10 Dec ([repo](https://github.com/cloudflare/agents), [releases](https://github.com/cloudflare/agents/releases)). Each agent is a Durable Object with recoverable execution. Recent releases fix chat recovery: cut-off work resumes within 5 seconds instead of 30, and the "stale" window now counts from the turn's last activity. *Borrow:* judge staleness by last activity, not start time. That will matter for R5's `wait_workers`.

**8. Kimi CLI → Kimi Code** — the old repo (11.4k stars) is archived and says existing installs "will stop working" ([old](https://github.com/MoonshotAI/kimi-cli)). The successor, 8.4k stars, MIT, offers to migrate config, MCP servers and sessions and leaves the old data untouched ([new](https://github.com/MoonshotAI/kimi-code)). *Borrow:* put a version number on line 1 of your session log, so a later format change can be detected.

### Takeaways

- **Cut-off work is reported, not repeated.** Your R3 rule matches this; the missing part is recording the call at all.
- **Resume is a permissions event,** not only a memory event.
- **Retry and error types are usually left to the caller** in small libraries (any-llm-go), so a harness has to own them.

## Sources

- https://github.com/patriceckhart/zot
- https://github.com/patriceckhart/zot/blob/main/docs/continuous.md
- https://github.com/mistralai/mistral-vibe
- https://github.com/mistralai/mistral-vibe/releases
- https://github.com/openai/codex
- https://github.com/openai/codex/releases
- https://learn.chatgpt.com/docs/changelog
- https://github.com/PrimeIntellect-ai/prime-agent
- https://github.com/mozilla-ai/any-llm-go
- https://github.com/mozilla-ai/any-llm-go/releases
- https://github.com/dbos-inc/dbos-transact-golang
- https://github.com/cloudflare/agents
- https://github.com/cloudflare/agents/releases
- https://github.com/MoonshotAI/kimi-cli
- https://github.com/MoonshotAI/kimi-code
- Repo: `git log origin/build`, `THOUGHTS.md`, `SESSION.md`, `DECISIONS.md`, `docs/plans/PLAN-refocus.md`, `agent/react.go`, `agent/chat.go`, `model/openai.go`, `memory/msghistory.go`, `tools/tool.go`, earlier reports on `origin/ideas`
