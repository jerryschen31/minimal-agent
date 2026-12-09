# Ideas & landscape — 2026-12-08

## TL;DR

- **The project changed direction on 12-07.** The plan engine (objective↔plan sync, `update_plan`, re-run questions, director verdicts) was frozen as `mvps/mvp5/` and is due for deletion (R2). The new target is an MCP host with skills, A2A and an orchestrator (`docs/plans/PLAN-refocus.md`, R1–R8). It matches the 09-27 THOUGHTS sketch, so I read it as a return, not a drift.
- **Cost of the refocus:** the "measurable" half of the thesis is not in R1–R8, and `THOUGHTS.md` and the README still describe the old plan. The earlier reports' recommendations (live run, eval) are now moot or unplanned.
- **The plan's A2A step uses old names.** R7/R8 say `message/send` and `input-required`. A2A v1.0 renamed these to `SendMessage` and `TASK_STATE_INPUT_REQUIRED`, and an official Go SDK (a2a-go v2.9.0, 17 Nov) already speaks v1.0.
- **R4 has no source for "read-only".** `tools.Tool` has no read-only flag. The only list is `noEffectTools` in `agent/autoresume.go`, which R2 deletes.
- **Recommendation:** do R2 and R3 as planned, and add a read-only marker to `tools.Tool` before R4. Do R5 serially first.

## Part 1 — Direction

**What shipped.** Since 12-03 the only changes are the `mvps/mvp5/` freeze (`3674683`, 262 files) and a docs commit (`ca6200e`) with the refocus entries. No root code changed. The plan-update slice (PR #52/#53) is now historical. Did the refocus move toward the thesis? Partly. It removes about 7,000 lines that were never tried against a real model, which is a fair call. It keeps tracing, approval hooks, budgets and the synced-append and lock code. It drops the per-call task journal, which was the "auditable" piece, in favour of a conversation log. The conversation log is simpler and matches how Claude Code recovers. It loses the file-hash records of what a task changed.

**Candid view.** The new direction is coherent and smaller per step. Two risks. (1) Three protocols (MCP, A2A, skills) plus plan mode plus an orchestrator is eight steps with no measurement anywhere. The 11-12 THOUGHTS entry argued "measure first"; nothing in R1–R8 produces a number. (2) The docs lag: README "Current Status" still says "Next: orchestrator mode … child processes", and `THOUGHTS.md` has no entry for the refocus. Fixing those costs ten minutes and avoids future sessions starting from the old thesis.

Earlier ideas are not repeated (replay eval, oneshot, Harbor adapter, journal export, durable ask, external workers, lessons file, re-run order, collision detection and others from 12-01 to 12-07). Many of them assumed the plan engine and no longer apply.

### 1. A `ReadOnly` marker on tools, before plan mode (R4)

**Idea.** R4 says a `BeforeTool` hook refuses every tool that isn't read-only. Today nothing says which tools those are. `tools.Tool` is two methods (`tools/tool.go:36`). The hard-coded `noEffectTools` map (`agent/autoresume.go:30`) goes away with R2. For MCP tools, `mcpconnect.ToolHints.ReadOnly` exists, but it is only a hint the server sends about itself. Add an optional `ReadOnly() bool` (as `FileTool` is optional) for built-ins. For MCP tools, allow in plan mode only the tools of servers the user lists in config, or whose hint says read-only *and* the user listed the server. Default: refuse.

**Who and why.** Anyone using plan mode with third-party MCP servers, which is the point of an MCP host. A plan mode that quietly lets an unmarked MCP tool run is a write path.

**Difference.** Claude Code's plan mode is built into its own tool set. A host whose tools come from strangers has to decide what "read-only" means for them. Few harnesses say.

**Learn.** Trust boundaries for tool metadata: why a self-reported hint is not a policy.

**First slice.** The interface, the three built-in read tools, and one hook test: a fake MCP tool with `readOnlyHint: true` from an unlisted server is refused.

**Downside.** A server can lie in its hint, so the allow-list of servers does the real work, and the hint only narrows it. It also means plan mode may refuse useful tools until configured.

### 2. Session log header as the "package-lock for agents"

**Idea.** R3's log is one JSON line per message. Make line 1 a header: provider and model, system-prompt hash, tool names and definition hashes, skill names and hashes, MCP server list, agent version. On `-resume`, compare the header with the current setup and print what changed ("tool `x` is gone, skill `y` changed") before continuing.

**Who.** Anyone resuming a long run after upgrading or editing config. Resume with a changed tool list is a quiet failure: the old transcript calls tools that no longer exist.

**Difference.** THOUGHTS (09-27) names this idea: a lockfile for agents. The refocus dropped the `Environment`/`Role` hashes that were its first piece. Claude Code's transcript has no equivalent check that I know of (not verified).

**Learn.** What actually defines an agent's behaviour, and which of those parts you can hash.

**First slice.** Write the header on a new log; on resume, diff and print. No blocking.

**Downside.** Hashing tool definitions from MCP servers is noisy (descriptions change). Print the difference; don't refuse.

### 3. Build the A2A layer on v1.0 and test it against yourself

**Idea.** Don't hand-write A2A. Use `github.com/a2aproject/a2a-go/v2` for both sides: `a2aclient` for R7, `a2asrv` for R8. Then the first test is a loopback: your orchestrator starts a worker that is your own `-mode worker` over A2A on localhost. Map `TASK_STATE_INPUT_REQUIRED` to `ask_person`/`message_worker`.

**Who.** Anyone who wants an agent to hand work to another vendor's agent. A2A is the open way to do that, so conformance matters more than features.

**Difference.** Most harnesses reach other agents by spawning their CLI. A real A2A client and server in a single Go binary is rare. It also removes the need for mvp4's MCP-stdio worker.

**Learn.** Long-running task state across a process boundary: streaming, cancellation, and what "input required" means for a model.

**First slice.** Read the v1.0 "what's new" page, then the SDK's client example. Send one `SendMessage` to a hand-written echo server before wiring any model.

**Downside.** The SDK is on v2.9.0 after 6 releases in 7 months, so expect API movement. A wire format that moved once (v0.3 to v1.0) can move again. Pin the version.

### 4. Skills: follow the open spec exactly, and let a skill opt into enforcement

**Idea.** For R6, adopt the Agent Skills spec as written: `name` 1–64 chars, lowercase, hyphens, matching the folder; `description` up to 1,024 chars; optional `allowed-tools`. Run the reference validator in a test. Then add one small thing the spec leaves open: if a skill's `allowed-tools` is set, a `BeforeTool` hook enforces it while that skill is active.

**Who.** People with skills they already wrote for other tools. The spec has 28.0k GitHub stars, so a skill folder is likely to be portable.

**Difference.** Elsewhere `allowed-tools` is advice ("Experimental" in the spec). Enforcing it in a hook fits your rule that hard limits live in code.

**Learn.** Progressive disclosure costs: about 100 tokens per skill for the listing, under 5,000 for a body (spec figures). You can measure these in your own trace.

**First slice.** `skillDirs`, the listing in the prompt, `load_skill`, one validator test. Skip enforcement until that works.

**Downside.** "Active skill" is fuzzy: the model loaded it, but when does it stop being active? Start with "from load until the turn ends".

**Recommendation.** Do R2 and R3 as written. Before R4, do idea 1. Answer R5's open question with **serial first**: parallel workers share one terminal for approval questions, and nothing has shown a need for speed. Add one page to THOUGHTS.md for the refocus and fix the README status line. Idea 3 is a correction to R7/R8 and costs nothing now.

## Part 2 — Landscape

Figures were read from GitHub on 2026-12-08 through a fetch-and-summarize tool. Some pages were truncated, and where a figure came from a summary rather than page text, it is marked. Six entries are new to these reports; I did not revisit entries from 12-01 to 12-07.

**1. a2a-go (A2A project)** — 523 stars, 136 forks, Apache-2.0; v2.9.0, 17 Nov 2026 ([repo](https://github.com/a2aproject/a2a-go), [releases](https://github.com/a2aproject/a2a-go/releases)). Official Go SDK, module `a2a-go/v2`. The README says it follows the A2A v1.0 spec. It has a server (`a2asrv`) and client (`a2aclient`) over gRPC, REST and JSON-RPC, and an `a2acompat/a2av0` folder for v0.3. Client flow: resolve the Agent Card, build a client, `SendMessage`. v1.0 breaking changes ([spec notes](https://a2a-protocol.org/latest/whats-new-v1/)): `message/send` → `SendMessage`, `tasks/get` → `GetTask`, states become `TASK_STATE_*` (including `TASK_STATE_INPUT_REQUIRED`), and the card's `url` is replaced by `supportedInterfaces[]`. *Borrow:* use it (idea 3) rather than copy the old names in the plan.

**2. Agent Skills specification** — 28.0k stars, 2.1k forks; Apache-2.0 code, CC-BY-4.0 docs; no releases listed ([repo](https://github.com/agentskills/agentskills), [spec](https://agentskills.io/specification)). Originated at Anthropic and released as an open standard. Layout: `SKILL.md` plus optional `scripts/`, `references/`, `assets/`. Three loading levels: metadata (~100 tokens), body (<5,000 tokens recommended), resources on demand. A `skills-ref validate` tool exists. The README says "a growing number" of products adopt it but I did not fetch the list. *Borrow:* the limits and the validator, as the R6 acceptance test (idea 4).

**3. MCP Go SDK** — 5.5k stars, 630 forks; v1.9.1, 07 Dec 2026 (a fix for a v1.9.0 regression: integer arguments such as `3.0` failed to decode) ([repo](https://github.com/modelcontextprotocol/go-sdk), [releases](https://github.com/modelcontextprotocol/go-sdk/releases)). The README says v1.7.0+ negotiates the 2026-07-28 spec, which is stateless (per-request `_meta`, `server/discover` instead of `initialize`) and deprecates roots, sampling and logging. v1.9.0 (30 Nov) restricts HTTP client redirects to the same origin. Your `go.mod` pins v1.8.0. *Borrow:* bump to v1.9.1, then check whether your own `newRemoteHTTPClient` redirect rule overlaps with the SDK's new one. Keep yours (it is a stated invariant) but test both.

**4. Google ADK for Go** — 9.1k stars, 1.0k forks, Apache-2.0; v2.9.0, 01 Dec 2026 ([repo](https://github.com/google/adk-go), [releases](https://github.com/google/adk-go/releases)). A code-first Go toolkit for building, evaluating and deploying agents; requires Go 1.26.11 or newer. It has `session/` and `memory/` packages. v2.9.0 added SQLite event storage and memory search, and run IDs with parent run IDs on sessions. It has an `adka2a` package, `tool/mcptoolset`, and (v2.9.0) "require opt-in for stdio MCP configs". The README doesn't describe the resume design. *Borrow:* the opt-in for stdio MCP servers. Spawning a process from a config file is an approval question, and you start every configured stdio server at launch.

**5. Hermes Agent, Nous Research** — 269.4k stars, 61.5k forks, MIT; v1.0.0 "Olympus", 08 Dec 2026 ([repo](https://github.com/NousResearch/hermes-agent), [releases](https://github.com/NousResearch/hermes-agent/releases)). A terminal agent with a messaging gateway (Telegram, Discord, Slack and more), built-in cron, subagents and MCP. Skills follow the agentskills.io standard and are created autonomously after complex tasks ("self-improve during use"). Memory is agent-curated with full-text session search. Six terminal backends (local, Docker, SSH, Modal, Daytona, Vercel Sandbox). v1.0.0 adds crash auto-resume for delegated subagents. Star count is the page's figure; I could not cross-check it. *Borrow:* the terminal backend as a swappable part, the same lesson as mini-swe-agent in the 12-07 report. Skip auto-written skills until a skill can be reviewed as a diff.

**6. Microsoft FreeHand** — 8.5k stars, 587 forks, MIT; v0.1.4 pre-release; about a week old; README says "Alpha" ([repo](https://github.com/microsoft/FreeHand)). One `bash` tool, a ~200-word runtime description, and the model manages its own context file (`transcript.json`) while seeing a meter of tokens, cost and time. No sandbox ("nothing asks first"). It has a Harbor adapter and an ACP server. The README reports 63.2% mean score at $3.41 per task over five benchmarks; the authors ran them and I did not read the paper, so treat the numbers as unverified. The page's release date ("09 Dec") conflicts with today's date; I could not reconcile it. *Borrow:* show the model its own meter (context size, cost, elapsed). It is cheap, and it makes budgets something the model can act on.

**7. OpenAI Agents SDK (Python)** — 31.1k stars, 5.2k forks, MIT; stable v0.26.2, 01 Dec 2026; v1.0.0-alpha.5 pre-release, 07 Dec ([repo](https://github.com/openai/openai-agents-python), [releases](https://github.com/openai/openai-agents-python/releases)). Concepts: agents, handoffs, guardrails, sessions, tracing, human in the loop, sandbox agents (local Unix or Docker). The 1.0 alphas move the default to a Codex-based harness and keep the old loop under `openai_agents.classic`; alpha.5 resumes a pending tool approval after a worker restart (release summary; page was truncated). *Borrow:* "resume a pending approval after restart" is exactly what R3's repair rule leaves out. Today an unanswered ask becomes an "interrupted" error result.

### Takeaways

- **The protocols have settled faster than the plan assumes:** MCP 2026-07-28 (stateless) and A2A 1.0 both have Go SDKs. Check names against the current spec before coding R7.
- **Go has two official-feeling libraries (ADK Go, a2a-go) that overlap with your R5/R7/R8.** Your difference is size and approval policy, not protocol support. Say so in the README.
- **Skills are a shared format now.** Following the spec buys portability for free.
- **Harnesses keep dropping sandboxes and admitting it** (FreeHand, 12-06's smolagents). Your approval hooks and workspace confinement remain an honest, narrower answer.

## Sources

- https://github.com/a2aproject/a2a-go
- https://github.com/a2aproject/a2a-go/releases
- https://a2a-protocol.org/latest/whats-new-v1/
- https://github.com/agentskills/agentskills
- https://agentskills.io/specification
- https://github.com/modelcontextprotocol/go-sdk
- https://github.com/modelcontextprotocol/go-sdk/releases
- https://blog.modelcontextprotocol.io/posts/2026-07-28/
- https://github.com/google/adk-go
- https://github.com/google/adk-go/releases
- https://github.com/NousResearch/hermes-agent
- https://github.com/NousResearch/hermes-agent/releases
- https://github.com/microsoft/FreeHand
- https://github.com/openai/openai-agents-python
- https://github.com/openai/openai-agents-python/releases
- Repo: `git log origin/build` (newest `ca6200e`, 2026-12-07), `docs/plans/PLAN-refocus.md`, `DECISIONS.md` (2026-12-07), `SESSION.md` (2026-12-07), `THOUGHTS.md`, `README.md`, `tools/tool.go`, `agent/autoresume.go`, `mcpconnect/tools.go`, `memory/msghistory.go`, `go.mod`, earlier reports on `origin/ideas` (12-05 to 12-07)
