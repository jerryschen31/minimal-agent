# Ideas & landscape — 2026-12-01

## TL;DR

- Since the 11-30 report, `origin/build` has only gained README, DECISIONS format and ideas-file commits (all dated 12-01). The last feature work is still token budgets (#46) and auto mode (#44).
- The 11-30 recommendation (fix the director's evidence, then measure it) is still untouched. I don't repeat it; this report adds new angles.
- New ideas: tool-call idempotency records, a "crash-at-every-line" resume test, a self-contained run bundle, a budget on the size of the core, and a `-mode oneshot` that unlocks everything else.
- Landscape: durable execution is now its own product class (Google AX, Dapr for goose, AgentLedger). Two of them state the same caveat your journal already handles: a crash mid-turn can repeat a side effect.
- Recommendation: stop adding docs and modes; do `oneshot` plus the director fix, then one real run with a capable model.

## Part 1 — Direction

**What shipped.** Nothing new in code since 11-21. The last stretch is README work, DECISIONS reformatting and ideas files. That is fine as a pause, but docs are now the main output. The thesis (durable, auditable, measurable) has two parts built (durable, auditable) and one unbuilt (measurable). SESSION.md still lists "a real run with a capable model" as open, and `oneshot` is advertised in THOUGHTS.md but not implemented. I would call this mild drift: polishing what exists while the missing third leg waits.

Earlier reports covered: journal replay, task/solver/scorer, status/follow, hook bridge, failure taxonomy, crash matrix, judge eval, director evidence, `check:` lines, run diff, lessons memory. The ideas below are different.

### 1. Idempotency records for side-effecting tools

**Idea.** Today the journal records a call before it runs and after it returns ("not recorded = not run"). On resume, a call with a start but no end is "cut off" and may ask a person. Make this explicit per tool: each write tool declares `Replay: safe | check | never`. `safe` tools (read) just re-run. `check` tools (write_file with the same content hash, copy to an existing identical file) compare the disk against the journaled intent and skip if already done. `never` tools (run_command) always ask.
**Who.** Anyone leaving agents running overnight. Both Dapr's goose integration and AgentLedger say crashes inside a turn need idempotency ([AAIF](https://aaif.io/blog/introducing-dapr-durable-execution-for-goose), [AgentLedger](https://github.com/yaogdu/AgentLedger)).
**Differentiation.** Coding CLIs mostly resume a conversation, not a tool call. Here the check is per tool and recorded.
**Learn.** Exactly-once vs at-least-once, and why "check the world, then decide" beats blind retry.
**First slice.** One `check` tool: `write_file`. Compare hash after a simulated crash between rename and journal end.
**Downside.** Only some tools can be checked, and `run_command` never can. The tag could give false comfort.

### 2. A kill-at-every-point resume test

**Idea.** A test helper that runs a scripted plan, and kills the process (or makes the journal writer fail) at the Nth journal append for every N, then resumes and asserts the final state equals an uninterrupted run. Print one line per N.
**Who.** You first; later, anyone who wants evidence for "durable".
**Differentiation.** I did not find this test style in the projects I read. Unverified for others.
**Learn.** Crash consistency; which writes are not atomic; the torn-line edge cases.
**First slice.** In-process fault injection at the `Journal.Append` seam, a 3-task fake-provider plan.
**Downside.** Fault injection in-process does not reproduce power loss. Say that in the test's doc.

### 3. Run bundle: one file you can hand to someone

**Idea.** `-mode export <run>` writes a single folder or tar: plan, manifest, journal, traces (redacted), and a static HTML timeline. AgentLedger lists "evidence bundles" and an HTML inspector as features, so the shape is proven.
**Who.** A person asked "why did the agent do that?" days later, or a reviewer without your machine.
**Differentiation.** Moves "auditable" from "files in ~/.minagent" to "something shareable".
**Learn.** Redaction at export time, schema stability, what a reader needs first.
**First slice.** Tar of the run folder plus a Markdown summary generated from `state.Rebuild`.
**Downside.** A second format to keep stable; redaction mistakes leak secrets.

### 4. A public core-size budget

**Idea.** A test that fails if the non-test lines in `agent/` exceed a number, like smolagents' stated small core (see the 11-30 report). It forces new features into packages.
**Who.** Readers evaluating whether the harness is understandable.
**Differentiation.** "Minimal" becomes a checked claim. mini-SWE-agent is about 100 lines by its own listing ([DataCamp](https://www.datacamp.com/blog/top-open-source-ai-agent-harnesses)); you will not match that, so pick an honest number.
**Learn.** Design discipline; what truly belongs in the loop.
**First slice.** Count lines of `agent/react.go` plus `agent/chat.go`; set the limit at today's value.
**Downside.** Line counts are a crude proxy and can be gamed by moving code.

### 5. `-mode oneshot` as the unlock

**Idea.** Implement `-mode oneshot -q "..." --json` (already promised). Output: final answer, steps, tokens, stop reason, trace path, exit code.
**Who.** Scripts, CI, and your own future eval runner.
**Differentiation.** Parity with Claude Code `-p` and Codex `exec`, not differentiation. The value is internal.
**Learn.** Exit-code contracts and machine-readable output.
**First slice.** Reuse the auto-mode worker setup for one prompt, no director.
**Downside.** One more public contract.

**Recommendation.** Do **5, then the 11-30 items 2 and 1**, then one real run with a capable model (the Anthropic adapter is the blocker for that; a hosted OpenAI-compatible model also works). Hold orchestrator mode and new docs until a number exists for "how often is done wrong". Idea 2 is a cheap weekend add-on that makes the durability claim testable.

## Part 2 — Landscape

Read 2026-12-01 through a fetch-and-summarize tool and web searches. Stars from third-party lists are as of November 2026 and not independently checked. "Not shown" means the page did not say.

**1. Google AX (Agent Executor)** — 15.0k stars, 824 forks, Apache-2.0 ([repo](https://github.com/google/ax)). New. A declarative, Kubernetes-style runtime for agent workloads. `Workspace` resources pre-wire git repos, MCP servers and skill packages; a `Gateway` controls egress and injects credentials the agent never sees; `ax suspend`/`ax resume` checkpoint tasks; traces export over OTLP. README warns of breaking changes; memory and sessions are listed as future goals. Language is likely Go from the file list (my inference). *Borrow:* credential injection outside the agent. Your `run_command` env is extend-only; a "secrets the model never sees" layer is a clean next step.

**2. AgentLedger** — 13 stars, Apache-2.0, v1.6.1 ([repo](https://github.com/yaogdu/AgentLedger)). Tiny traction, but a clear design: write-ahead log of events (SQLite default), step leases with fencing tokens, a tool ledger with idempotency keys, replay without repeating model or tool calls, evidence bundles. Python reference with Go/TS/Rust cores. *Borrow:* idea 1 and 3 above. Treat as a design sketch, not a proven system.

**3. goose + Dapr (`diagrid-goose`)** — announced 2026-10-23 ([AAIF](https://aaif.io/blog/introducing-dapr-durable-execution-for-goose)). Each conversation turn becomes a checkpointed Dapr workflow activity, so completed turns are not re-run after a crash. The post itself says that durability is per turn, so side effects inside an interrupted turn need safeguards. Star counts not fetched. *Borrow:* the honest caveat, and the turn as the unit of replay. Your journal is finer (per call).

**4. DeepSeek Harness** — about 279k stars per DataCamp's November list; launched 2026-08-13; plugin architecture on Cordis; developer preview ([DataCamp](https://www.datacamp.com/blog/top-open-source-ai-agent-harnesses)). The New Stack page returned 403, and sources I saw disagree on early growth, so treat the figure as unverified. *Borrow:* nothing concrete yet; I did not read its code. Note the plugin-first approach as a contrast to your five-interface design.

**5. Hermes Agent (Nous Research)** — about 260k stars per the same list; SQLite conversation search and persistent memory ([DataCamp](https://www.datacamp.com/blog/top-open-source-ai-agent-harnesses)). Details not verified. *Borrow:* full-text search over past runs. Your journals are already files; an index over them would answer "when did I last see this error?" cheaply.

**6. OpenCode** — about 226k stars per DataCamp (November); not read in depth. *Borrow:* revisit only if you want a client/server split; the 11-21 report already covered it.

**7. mini-SWE-agent** — about 9.5k stars; Python, roughly 100 lines, bash-only ([DataCamp](https://www.datacamp.com/blog/top-open-source-ai-agent-harnesses)). *Borrow:* the argument that one tool (a shell) plus a good model is enough. A useful baseline for your eval: if a 100-line agent matches your harness on your cases, your extras need to justify themselves on safety or audit, not score.

**8. Deep Agents (LangChain)** — about 31k stars; Python/TypeScript on LangGraph; checkpoints and subagents ([DataCamp](https://www.datacamp.com/blog/top-open-source-ai-agent-harnesses)). *Borrow:* checkpoint-per-step is the default there; compare their resume semantics with yours when you write idea 2.

**9. Codex CLI** — about 134k stars; Rust ([DataCamp](https://www.datacamp.com/blog/top-open-source-ai-agent-harnesses)). Not re-read. *Borrow:* a `exec`-style non-interactive mode as the model for idea 5.

**10. OpenClaw / Pi** — OpenClaw about 394k stars, said to be built on Pi components; Pi about 120k there (earlier report read Pi at 124.9k on 11-30, from GitHub). Different dates and sources, so numbers are not comparable. *Borrow:* the pattern of a minimal core reused by a larger product, which supports the core-size budget in idea 4.

### Takeaways

- Durable execution is splitting into two camps: workflow engines wrapped around agents (Dapr, Temporal-style) and agent-aware logs (AgentLedger). Your append-only journal is in the second camp and is already finer-grained than turn-level replay.
- The common admission is that side effects inside a crash are the hard part. Idea 1 and 2 test exactly that, and you can say so in the README.
- Star counts in the hundreds of thousands come from list articles; I could not verify them on GitHub. Do not use them in decisions.

## Sources

- https://github.com/google/ax
- https://github.com/yaogdu/AgentLedger
- https://aaif.io/blog/introducing-dapr-durable-execution-for-goose
- https://www.datacamp.com/blog/top-open-source-ai-agent-harnesses
- https://thenewstack.io/deepseek-harness-open-source-plugins/ (403, not read)
- https://pkg.go.dev/github.com/agenticenv/durable-go (search snippet only)
- Repo: `git log origin/build`, `SESSION.md`, `DECISIONS.md`, `THOUGHTS.md`, earlier reports on `origin/ideas`
