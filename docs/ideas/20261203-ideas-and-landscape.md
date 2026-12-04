# Ideas & landscape — 2026-12-03

## TL;DR

- No code has landed since 11-20. The newest commits on `origin/build` (12-01) are README and DECISIONS-format edits. It has been 13 days without code, and five reports in a row have asked for measurement before orchestrator mode. Repeating that advice is not working, so today's recommendation is different: **build the Anthropic adapter next**. It is the actual blocker for using the harness with a capable model, and the author has already said "soon".
- A new code finding: `run_command` writes `[exit status N]` at the **end** of its output, and the director's `cut` keeps only the **first** 500 bytes of each result. If a failing `go test` prints more than 500 bytes, the director never sees that it failed. Mastra found and fixed the same class of bug ("hidden failures from trailing `tail` pipelines") while tuning its harness.
- New ideas: an Agent Client Protocol (ACP) front end so approval prompts reach a person inside an editor; a "signal integrity" test family; dev and held-out eval splits with pre-registration; and a dogfood log.
- Landscape: harness evals are now public and competitive. Mastra published Terminal-Bench numbers for its own harness, Garry Tan runs pre-registered harness comparisons, and Google published a "harness engineering" guide. xAI's Rust harness (grok-build) is open source, and OpenCode is at 230.9k stars.
- The shared lesson is that **completion judges over-accept**. Mastra says its judge "still accepted many attempts that failed the benchmark". The director has the same weakness.

## Part 1 — Direction

**What shipped.** Auto mode (#44) and token and time budgets (#46) are the last features. They made the harness *durable* and partly *measurable* (usage reports). After that came cleanup (`mvps/`, `utils/`, `docs/`), the DECISIONS format change, and the README. Nothing new moves the thesis forward. The project isn't drifting in scope. It has stalled on one dependency: every "measure it" idea needs a capable model, the only provider is OpenAI-compatible, and the only model tried (`qwen2.5:0.5b`) never returns a director verdict. A branch `origin/feat/anthrophic-support` exists, but its last commit is from 2026-10-09 and it does not contain the `model.Response` types that step 2 added.

**Concrete finding (builds on the 11-30 report's idea 2).** The pieces are `tools/builtin/runcommand.go:265`, which appends `[exit status %d]` after the output, and `agent/director/prompt.go:25,95`, which sets `maxCallBytes = 500` and makes `cut` keep the head of the result. Put together, the director sees the start of a test log and none of the result line. A one-line fix would put the status first, or keep the tail of the result as well as the head. The general lesson is below as idea 2.

Ideas from earlier reports are not repeated here (replay eval, oneshot, director eval and evidence, `check:` lines, run diff, idempotency, crash tests, run bundle, context inspector, pre-run estimate, worker as MCP server, approval-derived rules).

### 1. An ACP front end: approvals inside the editor

**Idea.** Add `-mode acp`, which speaks the Agent Client Protocol over stdio so an ACP client such as Zed can drive a chat session. ACP has a "request permission" message, so `cs.PromptAllowDenyCall` can be implemented as an ACP round trip instead of a terminal prompt.

**Who.** People who live in an editor and want a harness with strict deny/ask rules and a journal. ACP is becoming the embedding standard: grok-build ships an ACP mode next to its TUI and headless modes ([repo](https://github.com/xai-org/grok-build)).

**Differentiation.** The 12-02 report's "worker as MCP server" idea had a gap: ask-rules must fail closed because nobody can answer. Over ACP, a person *can* answer, in their editor. The approval gate then reaches users without a TUI being built for it.

**Learn.** Designing a session protocol: streamed updates, cancellation from the client, and permission requests as first-class messages. These are the same problems orchestrator mode has across a process boundary, approached from the human side.

**First slice.** Chat mode only. Handle `initialize`, `session/new` and `session/prompt`, and map approval to `session/request_permission`. No file-system delegation yet.

**Downside.** It is a third public protocol to keep compatible, after the config format and the MCP client. ACP is young and may change. Any listener beyond stdio needs authentication by default: Gemini CLI made bearer tokens mandatory for its A2A server only in a patch release (v0.71.1, [labmemo](https://labmemo.com/?p=64163), unverified on GitHub).

### 2. A "signal integrity" test family

**Idea.** Write table-driven tests asserting that **every failure reaches every reader as a failure**: the worker model, the director, the trace digest and the journal. Cases include a non-zero exit after long output, a killed process, an MCP `isError` result, a hook veto, a timeout, and a cut-off reply. Each case runs the real formatting path (`director.Message`, the digest) and checks that the failure marker survives.

**Who.** Anyone who trusts a "done". Mastra's write-up lists, among its score-moving fixes, a bug where tool error flags were cleared on invalid input so failed calls looked successful, and a bug where `tail` pipelines hid exit codes ([Mastra](https://mastra.ai/research/terminal-bench)). These were harness bugs, not model bugs.

**Differentiation.** Frontier CLIs test their tools, but I found no public test suite that tests whether *the verifier's view* still contains the failure. It is cheap, and it backs the "auditable" claim directly.

**Learn.** Information loss in harness plumbing. Every cut, summary and truncation is a place where a signal can disappear.

**First slice.** One test: a 2 KB output that ends in `[exit status 1]` must produce a director message containing "exit status 1". It fails today.

**Downside.** It catches only the failure kinds you thought to list. It does not tell you whether the director *acts* on the signal. That still needs a real model.

### 3. Dev and held-out splits, with a pre-registration note

**Idea.** When the first eval cases exist, split them from day one into `evals/dev/` (used for tuning prompts) and `evals/holdout/` (run only to report). Before any prompt or harness change, write a short `PREREG.md` entry: the expected effect, the metric, how many runs, and what would count as no change.

**Who.** You, and anyone who reads a claim like "the new director prompt is better". Mastra's own caveat is that it tested patched builds on the same 66 tasks it developed on, with no held-out set. g-harness-evals reports 95% ranges and pre-registered tests ([repo](https://github.com/garrytan/g-harness-evals)).

**Differentiation.** Most harnesses publish one number. A small harness that can show it did not tune on its test set would be unusual.

**Learn.** Experimental design: overfitting a prompt to cases, variance across runs, and why "3 runs" is a minimum, not proof.

**First slice.** A README in `evals/` that defines the split and the PREREG template. That is zero code and keeps the discipline in place before the first case exists.

**Downside.** With 10 to 20 cases, a held-out set of 5 gives very wide error bars. The note can turn into ceremony if nothing ever runs.

### 4. A dogfood log

**Idea.** Use minimal-agent (chat or auto mode) for one real chore in this repo each week, such as fixing a codemap header, a small refactor, or a docs link sweep. Keep `docs/dogfood.md` with one line per surprise, and turn each surprise into a test (idea 2) or an eval case (idea 3).

**Who.** The author first. Google's harness-engineering guide says plainly: don't build a full eval harness on day one; dogfood until the agent is capable enough that regressions matter ([Google](https://developers.googleblog.com/en/the-anatomy-of-harness-engineering-how-to-evaluate-iterate-and-guard-ai-coding-agents/)).

**Differentiation.** None in itself. The value is a steady supply of real failure cases, which is the input every other idea needs.

**Learn.** Which failures happen in practice, as opposed to the ones that are interesting to design for.

**First slice.** One chore, done through `-mode auto` on a two-task plan, with the journal kept.

**Downside.** It needs a capable model, which leads straight to the recommendation.

**Recommendation.** Build the **Anthropic adapter** as the next slice, before orchestrator step O1. The types are ready (`model.Response`, `Usage`). SESSION.md already lists what it needs: summed cache tokens, stop-reason mapping, a required `max_tokens`, and replaying thinking blocks. It is also good learning: prompt caching, thinking signatures, and batching tool results. Then fix the exit-status cut (idea 2's first test) and do one dogfood chore (idea 4). Orchestrator mode would run the worker and director prompts many times in parallel. Those prompts have never had a capable model behind them, and the director currently cannot see failing exit codes.

## Part 2 — Landscape

Figures were read from GitHub on 2026-12-03 through a fetch-and-summarize tool. Where a release page showed only a day and month, the year was not shown and is assumed to be 2026. Six of the eight entries are new to these reports.

**1. Mastra (new)**: 30.0k stars, `@mastra/core@1.87.0` released 2026-12-02. Core is Apache-2.0; `ee/` folders use an enterprise license ([repo](https://github.com/mastra-ai/mastra)). It is a TypeScript framework with agents, graph workflows that persist state so a suspended run can resume, "Observational Memory", RAG, and built-in evals. Its eval **gates** are deterministic checks that must average 1.0 to pass, and each run returns `passed`, `scored` or `failed` ([docs](https://mastra.ai/docs/evals/gates-and-verdicts)). On 2026-11-23 it reported its own harness at 69.2% on Terminal-Bench 4.0 with Claude Opus 5.5, against 64.85% for Claude Code's official result. That is three runs of 66 tasks, which the page itself calls not conclusive for Opus, with no held-out set ([research](https://mastra.ai/research/terminal-bench)). Its "goal mode" adds a separate completion judge, capped at three checks. *Borrow:* the honest caveats section, and the list of harness bugs that moved the score.

**2. grok-build, xAI (new)**: 28.1k stars and 5.3k forks; no release shown; Apache-2.0; open-sourced 2026-07-15 ([repo](https://github.com/xai-org/grok-build), [MarkTechPost](https://www.marktechpost.com/2026/07/15/spacexai-open-sources-grok-build-the-rust-agent-harness-tui-and-tool-layer-behind-its-coding-cli/)). It is a Rust terminal coding agent split into TUI, runtime (leader, stdio and headless entry points), tools, and a workspace crate that owns filesystem, VCS, execution and checkpoints. It supports MCP, skills, plugins, hooks and sandboxing, and runs interactively, headless or over ACP. It does not accept external pull requests. *Borrow:* the workspace layer owns checkpoints. That matches your `Workspace` and would be the natural home for undo (the 12-02 shadow-git takeaway).

**3. Gemini CLI (new)**: 109.6k stars, v0.72.0 on 02 Dec (year not shown), Apache-2.0 ([repo](https://github.com/google-gemini/gemini-cli)). It ships about weekly (v0.67 to v0.72 in November per [Havoptic](https://www.havoptic.com/releases/gemini-cli/2026/11), unverified on GitHub). It has GEMINI.md context, checkpointing, MCP and extensions, and an A2A server. The README says free individual use moved to "Antigravity CLI" on 2026-06-18 and asks people not to use it for model benchmarks. *Borrow:* the companion guide from the same team ([Google](https://developers.googleblog.com/en/the-anatomy-of-harness-engineering-how-to-evaluate-iterate-and-guard-ai-coding-agents/), 2026-09-09) recommends behavioral evals that assert on tool calls and file changes, and tracking batch pass rates instead of blocking on single noisy runs.

**4. g-harness-evals (new)**: 182 stars, MIT, Python; per-trial archives tagged as releases, the latest dated 03 Dec ([repo](https://github.com/garrytan/g-harness-evals)). It keeps the model and tasks fixed and swaps the harness. It reports pass rate, cost per solved task and median time, with 95% ranges, on 52 Terminal-Bench 2.1 tasks. The README says some of the harnesses tested are the owner's own projects. Traction is small, but it frames the question your thesis asks. *Borrow:* "cost per solved task" as the headline metric. Your usage report already has both halves of it.

**5. OpenHarness, HKUDS (new)**: 16.3k stars, MIT, Python; latest release v0.1.9 on 07 May (year not shown, so possibly stale) ([repo](https://github.com/HKUDS/OpenHarness)). It is an open re-implementation of the Claude-Code-style harness: a streaming loop, parallel tools, PreToolUse/PostToolUse hooks, `SKILL.md` skills, CLAUDE.md discovery, auto-compaction, `MEMORY.md` and session resume. A Docker sandbox backend appears in the v0.1.7 notes. *Borrow:* it shows that the Claude Code *shape* is now a commodity. Your edge is not in that list. It is the journal, the director and the approval levels.

**6. Eino, CloudWeGo/ByteDance (new; Go)**: 13.8k stars, v0.9.23 on 09 Nov (year not shown), Apache-2.0 ([repo](https://github.com/cloudwego/eino)). It provides a `ChatModelAgent` ReAct loop, a DeepAgent with planning and subagents, and interrupt/resume from a checkpoint for human input. Callbacks (`OnStart`, `OnEnd`, `OnError`) carry tracing and metrics. *Borrow:* interrupt/resume as one concept covering both "ask a human" and "crash recovery". Your gate waits and resume are separate code paths today, and it would be worth checking whether they could share one.

**7. LangGraph (new to these reports)**: 45.8k stars, 1.2.25 on 01 Dec (year not shown), MIT ([repo](https://github.com/langchain-ai/langgraph)). It is the low-level graph runtime under DeepAgents: durable execution, human-in-the-loop state editing, and short- and long-term memory, with tracing and evals in the hosted LangSmith. *Borrow:* the ability to *edit* state during a pause, not only approve or deny. A director "advice" field that a person can edit at a gate would be the small version.

**8. OpenCode (revisit)**: now at `anomalyco/opencode`, 230.9k stars, v2.4.4 on 03 Dec, MIT ([repo](https://github.com/anomalyco/opencode)). It has `build` and read-only `plan` agents (bash asks first). The latest notes add HTTP request hooks and "workspace sandbox confinement". *Borrow:* nothing new on design. Note that the biggest open harness is still adding confinement in late 2026, so your `Workspace` hardening was not wasted effort.

### Takeaways

- **Harness quality is now measured in public**, with the model held fixed (Mastra, g-harness-evals). The methods (repeat runs, ranges, held-out sets) matter more than the numbers.
- **Completion judges over-accept**, and harness plumbing hides failures. Both point at the director and the cut. Fix the cut now; measure the judge once a capable model is connected.
- **The Claude Code feature set is a commodity** (OpenHarness, grok-build, OpenCode). Differentiate on audit, approvals, and how honest the measurements are.

## Sources

- https://github.com/mastra-ai/mastra
- https://mastra.ai/research/terminal-bench
- https://mastra.ai/docs/evals/gates-and-verdicts
- https://www.developersdigest.tech/blog/mastra-whats-new-2026 (AgentController GA date, unverified)
- https://github.com/xai-org/grok-build
- https://www.marktechpost.com/2026/07/15/spacexai-open-sources-grok-build-the-rust-agent-harness-tui-and-tool-layer-behind-its-coding-cli/
- https://github.com/google-gemini/gemini-cli
- https://www.havoptic.com/releases/gemini-cli/2026/11 (unverified on GitHub)
- https://labmemo.com/?p=64163 (A2A bearer token, unverified on GitHub)
- https://developers.googleblog.com/en/the-anatomy-of-harness-engineering-how-to-evaluate-iterate-and-guard-ai-coding-agents/
- https://github.com/garrytan/g-harness-evals
- https://github.com/HKUDS/OpenHarness
- https://github.com/cloudwego/eino
- https://github.com/langchain-ai/langgraph
- https://github.com/anomalyco/opencode
- Repo: `git log origin/build`, `origin/feat/anthrophic-support`, `README.md`, `THOUGHTS.md`, `SESSION.md`, `DECISIONS.md`, `tools/builtin/runcommand.go`, `agent/director/prompt.go`, earlier reports on `origin/ideas`
