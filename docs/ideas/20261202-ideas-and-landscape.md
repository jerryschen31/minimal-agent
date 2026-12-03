# Ideas & landscape — 2026-12-02

## TL;DR

- No new code since 11-20. On 12-01 `build` was merged into `master` (PR #51), and the README was rewritten. It now says "Next: orchestrator mode" and calls the harness "less minimal and more opinionated" toward control and visibility. That second line is the clearest statement of positioning so far, and this report builds on it.
- Four reports in a row have recommended measuring before building orchestrator mode, and none of them was taken up. This report stops repeating that advice and asks for the smallest piece of it: **one recorded run with a capable model before step O1.**
- New ideas: a per-step "what the model saw" inspector, a token and time estimate shown before "Run?", the worker exposed as an MCP server to *other* harnesses, and approval answers turned into suggested rules.
- Landscape: Pydantic AI now saves each settled step and lets you choose between about eight durable-execution engines. Cline gates every tool call with an external script and undoes changes through a shadow git repo. Go has more agent frameworks (Genkit, tRPC-Agent-Go, Microsoft's Go preview), while LangChainGo looks stalled.
- Recommendation: run one real plan with a hosted model, then build O1 in the "worker as MCP server" shape (idea 3), so that orchestrator mode also produces something other harnesses can call.

## Part 1 — Direction

**What shipped.** The last feature work was auto mode (#44: journal, lock, resume, director) and token and time budgets (#46). Since then there have been renames, folder moves, a DECISIONS.md header change ("a long-term memory of decisions, both for myself and for coding agents") and the README. Against the thesis, *durable* and *auditable* are built. *Measurable* is limited to the usage report. The README's new self-description ("fine-grained control and visibility into what the LLMs are actually doing") is a sharper goal than "minimal". The ideas below aim at that visibility. Ideas from earlier reports are not repeated: replay eval, oneshot, director eval and evidence, `check:` lines, run diff, idempotency, crash tests, run bundle, status/follow, hooks bridge.

### 1. Context inspector: "show me exactly what the model saw at step N"

**Idea.** `-mode inspect -plan x.plan.md -task 3 -step 5` prints the exact request sent at that step: system prompt, the window strategy's chosen messages, tool specs, and the byte and token count of each part. It also marks what was trimmed or compacted away and why. The data mostly exists already: traces record requests, and `-debug` already dumps context per turn.

**Who.** Anyone debugging "why did the agent do that?" Most agent failures turn out to be context failures, such as a dropped instruction, a trimmed tool result or a stale summary. Few tools show the context as it was at that moment.

**Differentiation.** Claude Code and Codex show the conversation, not the trimmed view the model actually received. Microsoft Agent Framework advertises "time-travel" over workflow checkpoints, which is state, not the prompt. This is the README's "visibility" claim made concrete.

**Learn.** Context engineering from the reader's side: how much of the window is tool specs, how fast compaction loses facts, and which window strategy keeps what.

**First slice.** For chat mode with `-debug`, write each step's final message list as one JSONL line. Then add a tiny printer that shows per-part sizes for step N.

**Downside.** Storing full contexts costs a lot of disk (every step repeats the prefix). Store hashes plus differences, or keep this behind `-debug`. Redaction must cover it too.

### 2. A pre-run estimate before "Run? [Y/n]"

**Idea.** Auto mode already asks before running and already records tokens and time per task in the journals. Before the prompt, print a rough range per task and in total, taken from earlier runs of tasks with the same hash, or from the median of all past tasks when there is no history. Then show whether `runTokenBudget` is likely to stop the run partway.

**Who.** People about to leave a run alone for an hour. Learning that the budget would stop at task 4 of 7 is useful *before* walking away.

**Differentiation.** Frontier CLIs report cost afterwards. Forecasting from your own audited history is uncommon. I did not find it in the projects I read today, but did not check every tool.

**Learn.** How much token use varies between runs of the same task. That variance is also the number every eval needs before it can call a difference real.

**First slice.** One function over `PlanState` that returns min, median and max tokens per task hash, printed in the plan summary.

**Downside.** With little history the estimate is noise. It must say "no history" rather than make up a number.

### 3. The worker as an MCP server for other harnesses

**Idea.** Orchestrator step O1 already plans `-mode worker` as a child process that speaks MCP over stdio. Design it so that the same server works as a plain MCP server: `run_task(task, done_when, allowance)` returns a verdict, usage and a journal path. Claude Code, Codex or Cline could then hand a task to an audited, budgeted and approval-gated worker.

**Who.** Teams that already use a big harness but want one class of work (anything touching prod config, say) to run under strict deny/ask rules with a journal they can read.

**Differentiation.** Most harnesses *consume* MCP. Few expose a whole budgeted agent run as a tool with its audit trail attached. Your file-tool hardening becomes something other agents can use.

**Learn.** The server side of MCP. That means long-running tool calls, progress notifications, cancellation from the client, and what an allowance means across a process boundary. Step O1 needs all of this anyway.

**First slice.** O1 as already planned, plus one manual test: register the worker in another MCP client and run one task.

**Downside.** A second consumer limits how freely the `run_task` contract can change during O2–O8. Approval prompts cannot reach a person through another harness, so ask-rules must fail closed there.

### 4. Approval answers become suggested rules

**Idea.** Every ask is already traced (`allowed_by_user` / `denied_by_user`). Add `-mode rules-report`, which reads the traces and says something like: "You allowed `run_command:go test*` 14 of 14 times. You denied `write_file` under `migrations/` 3 times." It then prints suggested `askRules`/`denyRules` changes. It suggests only and never edits the config.

**Who.** Anyone who has felt approval fatigue. Cline now gates every tool call with a script (`--hook-command`). Rules that are too broad or too narrow are a real problem in practice.

**Differentiation.** Approval systems are usually static configs. Learning rules from your own recorded answers, and showing the evidence for each, fits the "control and visibility" positioning.

**Learn.** Human-in-the-loop design, and the difference between "this was always allowed" and "this is safe". The report must not blur the two.

**First slice.** Count `tool_vetoed` events by tool and command line across `traces/`, and print a table.

**Downside.** Suggesting "allow" weakens safety by habit. Show the evidence and never suggest removing a deny rule.

**Recommendation.** Do one real auto-mode run on `examples/objective-example.plan.md` with a hosted model, through an OpenAI-compatible endpoint if the Anthropic adapter is not ready, and save its journal as a baseline. Then build O1 as idea 3. Here is why, plainly: the worker and director prompts have only been tried on a 0.5B model that gave no verdict. Orchestrator mode will run those prompts many times in parallel, so a bad prompt will fail many times over. One run costs an evening and some cents. The project is not drifting in scope, but no code has landed for twelve days, and docs and reports have become the main output. Getting a capable model's journal into the repo is the quickest way back to building.

## Part 2 — Landscape

Stars and releases were read from GitHub on 2026-12-02 through a fetch-and-summarize tool. Where a release page showed only a day and month, the year is assumed to be 2026. "Not shown" means the README did not say, not that the feature is missing. Every project below differs from the last three reports.

**1. Pydantic AI** — 21.5k stars, v2.78.0 on 2026-12-02, MIT ([repo](https://github.com/pydantic/pydantic-ai)). It is a typed agent loop where "capabilities" bundle tools, instructions, hooks and settings. A harness layer adds memory, guardrails, subagents, compaction and `StepPersistence`, which snapshots each settled step. For durable execution you choose an engine. One docs page says eight engines plus a builder; another lists four official ones: Temporal, DBOS, Prefect and Restate ([docs](https://pydantic.dev/docs/ai/capabilities/durable_execution/overview/)). Code the model writes runs in a sandboxed interpreter (Monty), and tracing uses OpenTelemetry. *Borrow:* the idea of a "settled step" as the unit you persist. Write down what counts as settled in your journal (`tool_after` written? the director's verdict?), because resume depends on it.

**2. OpenAI Agents SDK (Python)** — 31.0k stars, v0.26.2 on Dec 1, a v1.0.0-alpha.3 pre-release on Dec 2, MIT ([repo](https://github.com/openai/openai-agents-python)). It covers agents, handoffs, guardrails, sessions and built-in tracing. The April 2026 update added `SandboxAgent` for long tasks inside containers ([OpenAI](https://openai.com/index/the-next-evolution-of-the-agents-sdk/)). Checkpointing was not shown. *Borrow:* a 1.0 is coming, so watch which concepts survive into it. That shows what the field considers the stable core.

**3. OpenHands Software Agent SDK** — 1.4k stars, v1.66.0 on Dec 2, MIT ([repo](https://github.com/OpenHands/software-agent-sdk)). This is the engine of OpenHands V1, separate from the main app. Agents run locally or in throwaway Docker or Kubernetes workspaces through an agent server. Its paper was accepted at MLSys 2026 ([arXiv](https://arxiv.org/abs/2511.03690v1)). One blog claims a "1.0 with stable APIs" on Nov 7 ([agentmarketcap](https://agentmarketcap.ai/blog/2026/11/09/openhands-1-0-stable-apis-production-harness)); that is unverified. The enterprise notes from Nov 6 make `ThinkTool` opt-in ([release notes](https://docs.openhands.dev/enterprise/release-notes)). *Borrow:* split the "SDK" (loop and tools) from the "app". Your `agent/` against `main.go` already does this; a worker MCP server (idea 3) would make it visible from outside.

**4. Cline** — 72.0k stars, v4.1.28 on Nov 26, Apache-2.0 ([repo](https://github.com/cline/cline)). One engine runs the CLI, desktop app, VS Code and JetBrains, plus an SDK. Plan and Act modes put an approval step in front of edits. `--hook-command` gates every tool call with a script ([CLI page](https://cline.bot/cline-cli)), and a hook can return `cancel: true` ([hooks docs](https://docs.cline.bot/customization/hooks.md)). Checkpoints live in a shadow git repo kept apart from the project's own history ([checkpoints](https://docs.cline.bot/core-workflows/checkpoints)). *Borrow:* the shadow-git checkpoint. Auto mode records file hashes but cannot undo a task. A shadow repo snapshot taken at `task_started` would give you "undo task 3" cheaply.

**5. Aider** — 50.3k stars, latest release v0.86.0 on Aug 9, Apache-2.0 ([repo](https://github.com/Aider-AI/aider)). It is a pair programmer, not an autonomous loop. It builds a repo map of the codebase for context, auto-commits every change, and runs lint and tests after edits. No release in about four months is slow next to the weekly cadence of the projects above. *Borrow:* the repo map, a compact symbol outline sent as context. Your `CODEMAP.md` generator already does this for Go and could become a read tool for the worker.

**6. Genkit (Google; Go in production)** — 6.7k stars, genkit-cli@1.46.0 on Nov 30, Apache-2.0 ([repo](https://github.com/firebase/genkit)). It is a full-stack framework with one model interface, flows, RAG and a local Dev UI that shows traces. The Agents API is in preview, and middleware is generally available for Go ([InfoQ](https://infoq.com/news/2026/07/genkit-agents-api-preview/)). *Borrow:* a local UI for traces. Your JSONL traces would gain a lot from even a static HTML viewer, which pairs well with idea 1.

**7. tRPC-Agent-Go (Tencent)** — about 1.9k stars (the About box; the star button shows 2k), v1.12.0 on Nov 4 and v1.13.0-beta.2 on Nov 25, Apache-2.0 ([repo](https://github.com/trpc-group/trpc-agent-go)). It is a Go framework with LLM agents, graph workflows, chain, parallel and cycle multi-agent patterns, MCP tools, Redis memory, RAG, skills run in an isolated workspace, and OpenTelemetry tracing with Langfuse examples. *Borrow:* export your trace events as OpenTelemetry spans. Then Langfuse or Jaeger can display them without you building a UI.

**8. Microsoft Agent Framework** — Python and .NET, python-1.26.0 on Nov 13, MIT ([repo](https://github.com/microsoft/agent-framework)). The page read showed 120 stars against 870 forks, which looks wrong, so the star count is unverified. It has graph workflows with checkpointing, human-in-the-loop and time-travel. A Go version entered public preview on 2026-07-10 in a separate repo ([Go blog](https://devblogs.microsoft.com/go/?p=464)). *Borrow:* "time-travel" as a word users understand. Idea 1 is the prompt-level version.

**9. LangChainGo (status note)** — one comparison reports a last release of v0.1.14 in October 2025 and a last commit to main in January 2026 ([DZone](https://dzone.com/articles/langchaingo-to-genkit-go)); unverified on GitHub. Go's agent ecosystem is shifting toward vendor-backed frameworks: Genkit, ADK-Go, Eino, tRPC and Microsoft's. *Lesson:* a small, readable Go harness with strong audit has room to stand out. A broad Go framework does not.

### Takeaways

- **Step persistence is now standard in frameworks** (Pydantic AI, Microsoft). What still sets you apart is a per-tool-call journal with settle-on-resume, plus approvals recorded in the same log.
- **Undo is the missing half of audit.** Cline (shadow git) and Aider (auto-commit) both let users roll back. Auto mode can say what changed but cannot undo it.
- **Go has more agent frameworks but no small, auditable harness** among those read. That gap matches the README's new positioning.

## Sources

- https://github.com/pydantic/pydantic-ai
- https://pydantic.dev/docs/ai/capabilities/durable_execution/overview/
- https://github.com/openai/openai-agents-python
- https://openai.com/index/the-next-evolution-of-the-agents-sdk/
- https://github.com/OpenHands/software-agent-sdk
- https://arxiv.org/abs/2511.03690v1
- https://agentmarketcap.ai/blog/2026/11/09/openhands-1-0-stable-apis-production-harness (claim unverified)
- https://docs.openhands.dev/enterprise/release-notes
- https://github.com/cline/cline
- https://cline.bot/cline-cli
- https://docs.cline.bot/customization/hooks.md
- https://docs.cline.bot/core-workflows/checkpoints
- https://github.com/Aider-AI/aider
- https://github.com/firebase/genkit
- https://infoq.com/news/2026/07/genkit-agents-api-preview/
- https://github.com/trpc-group/trpc-agent-go
- https://github.com/microsoft/agent-framework
- https://devblogs.microsoft.com/go/?p=464
- https://dzone.com/articles/langchaingo-to-genkit-go
- Repo: `git log origin/build`, `README.md`, `THOUGHTS.md`, `SESSION.md`, `DECISIONS.md`, earlier reports on `origin/ideas`
