# Ideas & landscape — 2026-12-05

## TL;DR

- **No new code since the last report.** The newest commit on `origin/build` is still `260f15a` (README, 2026-12-03 22:26). Plan updates (PR #52/#53) are the latest feature. The live gpt-5-mini run that SESSION.md lists as "next" has not happened. The `run_command` exit-status cut from the 12-04 report is still open.
- This is the third report in a row to recommend the live run. Each new slice since 11-20 was designed without evidence from a real model. That is the main risk to the thesis ("measurable runs"), more than any missing feature.
- **New idea worth the most:** in auto mode, a tool call that matches `askRules` is *refused*. Every durable runtime surveyed today *parks* it instead: the run stops and resumes "hours or days later" once someone answers. Your journal and resume already do most of the work (idea 1).
- Landscape theme: **durable execution is turning into an "outer harness" around someone else's agent loop** (Temporal's agent kit, Orkes' Agentspan, ZenML's Kitaru). Coding harnesses keep adding memory that edits itself (Letta Code) and budgets in the loop (Strands).
- **Recommendation:** spend one session on the live run, with the exit-status fix first, before building anything else. Then build idea 1 as the first step of orchestrator mode, because parallel workers can't share one terminal to ask a person.

## Part 1 — Direction

**What shipped and whether it helped.** Nothing new since PR #53 (12-03), which the 12-04 report covered: the plan works like a lockfile, the re-run rule lives in Go, `keep done:` records a no, and external tasks ask before running again. That moved the "durable and auditable" half of the thesis forward. The "measurable" half has not moved since the token report (PR #46, 11-20). No eval exists, no `-mode oneshot` exists, and SESSION.md says plan updates are "Not tried yet with a real model." The project isn't drifting in topic, but **its pace has outrun its evidence**. The next step should produce a number, not another feature.

Ideas from earlier reports are not repeated (replay eval, oneshot, director evidence, run diff, idempotency, crash tests, run bundle, context inspector, pre-run estimate, worker as MCP server, approval-derived rules, ACP, signal integrity, dev/held-out splits, dogfood log, update_plan eval, read-sets, traceability, mutation testing).

### 1. Durable ask: park an approval instead of refusing it

**Idea.** Today, an `askRules` match during auto mode is refused (`docs/auto-mode.md` § "Nobody is asked during a run"). The worker sees an error and works around it. Often that is the wrong result: the model takes a worse path, or the director fails the task. Instead, stop the task as `waiting`, write the exact pending call (tool, arguments hash, matching rule) to the journal, and exit 3. On the next run from a terminal, ask once ("t3 wants to `delete_file build/old.bin` (rule `*delete*`). Allow? [y/N]"), record the answer, and restart the task with that one call pre-approved.

**Who.** Anyone who runs auto mode from cron, CI or a remote box, which is the use case auto mode exists for. Today they must choose between `allow-all` (unsafe) and refusals (useless).

**Differentiation.** Claude Code and Codex CLI either ask live or skip approval completely in headless mode. Temporal, Agentspan and Kitaru do park calls (see Part 2), but only around a loop that someone else wrote, and on a server. A single binary that parks with just files and an OS lock would be rare.

**Learn.** How to suspend an agent in the middle of a task. The hard part is that you are not saving the worker's memory. The first slice avoids that by restarting the task, which means you learn where "replay from scratch" breaks: the model may never make the same call again.

**First slice.** A new journal event `approval_pending {task, call fingerprint, rule}`, stop with `waiting`, a question on resume, and an approved-fingerprint set checked in `checkBeforeToolHooks`. Match on tool name plus canonical arguments.

**Downside.** A restarted worker may phrase the call differently (another path, other flags), so the pre-approval never matches and the task parks again. Log how often that happens; a high rate is the signal to persist the worker's conversation (the bigger version).

### 2. External workers: run another harness inside your director

**Idea.** A worker type `external` that runs a task through another agent's headless mode (`claude -p`, `codex exec`, `opencode run`) in `workDir`. Your director still judges with its own read tools and `run_command`, and the journal records the task, the command, the file hashes before and after, and the verdict.

**Who.** People who already trust a frontier CLI for the inner loop but want an auditable, resumable *plan* around it. That is a large audience: the leaders have 100k–230k stars (earlier reports), and none of them has a plan lockfile.

**Differentiation.** This is the Temporal "outer harness" split (Part 2), done locally and for coding CLIs. It also turns your eval question around: same plan, same director, different worker. That is how g-harness-evals (12-03 report) compares harnesses.

**Learn.** What durability you can offer for a black box. You get durability per task, not per call. That is the caveat the goose/Dapr post (12-01 report) admitted for whole turns.

**First slice.** A `"workers"` entry with `"command": ["claude","-p"]`. Pass the task text on stdin and keep the existing `FileHashes`. Mark such tasks as external by default.

**Downside.** Your approval gate and `Workspace` confinement don't apply inside the other tool. You are trusting its own sandbox, and the audit trail has a hole where the per-call journal used to be.

### 3. Lessons file: memory across runs, with an A/B check

**Idea.** After a run, one LLM call reads the journal's failed attempts plus the attempts that later succeeded, and proposes at most three short "lessons" (for example "`go test` needs `-count=1` here"). The user accepts or rejects each one. Accepted lessons go into `LESSONS.md`, which every worker gets in its prompt.

**Who.** Repeat users of the same repo. THOUGHTS.md lists long-term memory as a learning goal, and Letta Code (Part 2) makes self-improvement its headline.

**Differentiation.** Letta and claude-mem write memory automatically. Here, every lesson is reviewed by a person and traced to the journal lines it came from, and its effect is *measured*: run the same plan with and without it.

**Learn.** Memory poisoning, staleness, and why memory is hard to evaluate. You will see that one A/B run proves nothing.

**First slice.** The extraction call plus a `y/N` per lesson, with no prompt injection yet. First read what it proposes on your own past runs in `~/.minagent`.

**Downside.** With few runs, the lessons may be noise. It also adds another LLM call that the user has to review.

**Recommendation.** One session, no new design: (1) put `[exit status N]` first in `run_command` output; (2) run `examples/objective-test-5.md` with gpt-5-mini, plan → run → edit → update → run; (3) write in SESSION.md what broke, with token and time numbers from the usage report. Every idea above, and orchestrator mode, will be better designed after that. If the run shows workers being refused by `askRules`, idea 1 becomes the first slice of orchestrator mode.

## Part 2 — Landscape

Figures were read from GitHub pages on 2026-12-05 through a fetch-and-summarize tool. None of the pages showed a release list, so release dates are "not shown". Six of the eight entries are new to these reports.

**1. Temporal Agent Kit / "Agent Harness" (new)**: 170 stars, MIT, no releases shown. The blog links `temporal-community/temporal-agent-harness`, which served `temporal-agent-kit` ([repo](https://github.com/temporal-community/temporal-agent-kit), [blog, 2026-08-20](https://temporal.io/blog/temporal-agent-harness-durable-agent-infrastructure)). It is an **outer harness**: it wraps an inner agent SDK (OpenAI Agents SDK, PydanticAI, Gemini) so that each turn runs as a step in a Temporal Workflow. Crashed agents resume "without rerunning completed work". Approval policies pause a tool call until a decision arrives, and a typed `AgentEvent` stream can be replayed. The README says "Experimental. APIs change between releases." Temporal's 2026-11-19 post shows it building an ecosystem with Cursor, AWS and others ([Temporal](https://temporal.io/blog/temporal-ai-partner-ecosystem)). *Borrow:* the inner/outer split as a vocabulary. Your director plus journal is an outer harness, and idea 2 makes that explicit.

**2. Agentspan in Conductor, Orkes (new)**: Conductor has 32.5k stars. Agentspan is an `agentspan/` folder there, not its own repo, and those stars belong to the workflow engine ([repo](https://github.com/conductor-oss/conductor), [blog](https://orkes.io/blog/open-sourcing-agentspan-durable-ai-agents)). `run()` compiles an agent into a server-side workflow: "the server owns the execution state, not your process". It has eight multi-agent strategies built from one primitive, MCP/OpenAPI tool discovery, and `@tool(approval_required=True)` with `handle.approve()` "hours or days later". It exports OpenTelemetry and Prometheus. The blog says MIT, while the repo says Apache-2.0. *Borrow:* approval as a handle someone can answer later (idea 1).

**3. Kitaru, ZenML (new)**: 328 stars, Apache-2.0 ([repo](https://github.com/zenml-io/kitaru), [launch post, 2026-04-01](https://www.zenml.io/blog/kitaru-launch)). Plain Python `@flow`/`@checkpoint` decorators persist each step's inputs and outputs, so a crash reuses the cached steps. `kitaru.wait()` frees compute and resumes "30 seconds or 3 days later". The launch post said "NOT … a tracing tool". The README now leads with trace import (Langfuse, LangSmith) and "insights" from traces. *Borrow:* the change in pitch is the lesson. A durability tool moved toward evals because that is where users felt the pain. That matches your thesis order.

**4. Letta Code (new as an entry)**: 4.0k stars, 491 forks, Apache-2.0 ([repo](https://github.com/letta-ai/letta-code)). Its pitch is "Agents that self-improve with experience". Agents rewrite their own memory blocks, learn skills, keep all context in git ("MemFS"), and run periodic "dreaming" (`/sleeptime`). Secrets are passed as environment variables whose values are hidden from the model. The 12-04 report noted that Letta's development moved here. *Borrow:* memory kept in git, so every change to it is a reviewable diff (idea 3).

**5. Strands Agents, AWS (new)**: 9.4k stars, 1.6k forks, Apache-2.0. `sdk-python` now resolves to `strands-agents/harness-sdk`, a monorepo for Python, TypeScript and Rust ([repo](https://github.com/strands-agents/sdk-python)). `create_harness()` gives you a fully assembled agent, or you can own the loop yourself. The loop has turn limits, **token budgets**, cancellation and stop reasons built in. Hooks can intercept any step, and it "traces every decision by default", with a separate evals SDK. *Borrow:* your budgets live in auto mode's scheduler (`usageMeter` per attempt). Strands puts them in the loop. Ask whether chat mode needs a per-turn budget too.

**6. Agno (new)**: 43.4k stars, 6.4k forks, Apache-2.0 ([repo](https://github.com/agno-agi/agno)). It now calls itself "the self-managing agent platform": agents, teams and workflows, background jobs that persist across restarts with resume, replay and approval gates, a built-in API and MCP server, and per-user data isolation. Telemetry is on by default (`AGNO_TELEMETRY=false` turns it off). *Borrow:* nothing in its design. Note the trend: framework → platform. A small harness should resist it.

**7. Kilo Code (new)**: 28.2k stars, 3.4k forks, MIT ([repo](https://github.com/Kilo-Org/kilocode)). It is an editor and CLI agent with Code/Plan/Ask/Debug modes and a marketplace of skills, MCP servers and plugins. Its CLI is a fork of OpenCode. `kilo run --auto` auto-approves everything a rule doesn't deny, with a "trusted environments only" warning. `main` takes no new features, and work goes to `v2`. *Borrow:* its `--auto` is your `allow-all`. Both projects mark the same dangerous default the same way. Idea 1 is the middle ground neither offers.

**8. Deep Agents, LangChain (revisit, now read on GitHub)**: 31.8k stars, 4.5k forks, MIT ([repo](https://github.com/langchain-ai/deepagents)). The 12-01 report used DataCamp's "about 31k". New detail: it offloads large tool outputs to disk and summarizes long threads. The README takes a "trust the LLM" stance: boundaries belong in tools and sandboxes, not in the prompt. *Borrow:* offloading large outputs. Your `run_command` cuts output at `commandMaxOutputBytes` and the director keeps only 500 bytes. Writing the full output to a file the director can `read_file` would fix the exit-status problem too.

### Takeaways

- **Durability is becoming a layer that sits around agent loops** (Temporal, Conductor, Kitaru, Dapr from 12-01). They all offer the same three things: resume without redoing finished steps, park for a human, and a replayable event stream. You have the first and third. The second, parking for a human, is the gap (idea 1).
- **Memory that edits itself is the new headline feature** (Letta Code, claude-mem from 12-04). Nobody publishes whether it helps. A reviewed and measured version fits your thesis.
- **The "auto-approve" flag is the same everywhere, and so is the warning.** That suggests a real design gap, not a solved problem.

## Sources

- https://github.com/temporal-community/temporal-agent-kit
- https://temporal.io/blog/temporal-agent-harness-durable-agent-infrastructure
- https://temporal.io/blog/temporal-ai-partner-ecosystem
- https://github.com/conductor-oss/conductor
- https://orkes.io/blog/open-sourcing-agentspan-durable-ai-agents
- https://github.com/zenml-io/kitaru
- https://www.zenml.io/blog/kitaru-launch
- https://github.com/letta-ai/letta-code
- https://github.com/strands-agents/sdk-python (served `strands-agents/harness-sdk`)
- https://github.com/agno-agi/agno
- https://github.com/Kilo-Org/kilocode
- https://github.com/langchain-ai/deepagents
- https://www.datacamp.com/blog/top-open-source-ai-agent-harnesses (checked; no new November entrant found)
- Repo: `git log origin/build` (newest `260f15a`, 2026-12-03), `SESSION.md` (2026-12-03 entry), `DECISIONS.md` (2026-12-03 entries), `THOUGHTS.md`, `docs/auto-mode.md`, earlier reports on `origin/ideas` (12-01 to 12-04)
