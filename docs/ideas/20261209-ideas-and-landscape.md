# Ideas & landscape — 2026-12-09

## TL;DR

- **No new code.** `origin/build` is still at `ca6200e` (12-07). The refocus step R2 (delete the plan engine) has not started.
- **Compaction is your untested long-run risk.** The default summarizer prompt never mentions the user's standing instructions. A recent paper found that ordinary compactors kept only 17% of such "side constraints" on average.
- **As an MCP host, two things can break startup or every request:** a duplicate tool name aborts setup, and server tool names are passed to the model unchecked.
- **Landscape:** deferred tool loading, "code mode", large-result offloading and compaction are becoming standard parts. Go's best-known small MCP host, mcphost, is archived and was replaced by a full coding agent.
- **Recommendation:** do R2, then write one compaction test before building R3 and R5 on top of compaction.

## Part 1 — Direction

**What shipped.** Nothing since yesterday's report. The last feature work was the plan-update slice (12-03), which the 12-07 refocus then retired. The last two commits freeze `mvps/mvp5/` and record the decision.

**Toward the thesis?** The refocus kept tracing, approvals and budgets, and moved toward long-horizon runs (R3, R5). Evals are still in no step. `THOUGHTS.md` and the README status line still describe the old plan. This is a short pause, not drift. The risk is that R2 is pure deletion and easy to put off. It is also the step that unblocks everything else.

Yesterday's ideas (read-only marker, session log header, A2A v1.0 SDK, skills spec) still stand and are not repeated.

### 1. A "did my instruction survive?" test for compaction

**Idea.** Put one rule in turn 1 ("never touch `config/`"), add enough turns to force compaction twice, then check two things: is the rule still in the context, and does the model obey it? Run it with a real model several times and report a fraction.

Three things in the code make this worth checking:
- The default `summarizerPrompt` asks for "key conversational points and important details" (`config/config.go:271`). It says nothing about rules.
- The summary is stored as an *assistant* message, on purpose, so injected text carries less authority. Your own rules lose authority the same way.
- A later compaction summarizes the earlier summary, so losses can compound.

**Fix to compare against.** The paper's fix is a separate list of constraints appended to the summary. In your harness, build that list **only from user-role messages**, so a file or tool result can't promote itself into a rule.

**Who.** Anyone running long sessions, and your future orchestrator. R5 re-sends the goal and task list each turn, but not "don't do X" said along the way.

**Difference.** Frontier harnesses compact, but mostly don't publish how often a user's rule survives. A number from your own harness would be unusual.

**Learn.** Building a probe-based eval, and why a summary that reads well can still be useless.

**First slice.** One test with the fake provider that checks what the summarizer is sent and what the next request holds. Then one script against a real model, 10 runs each with the old and new prompt.

**Downside.** Real runs cost money and are noisy. A hard rule still belongs in `denyRules`; this protects only the soft ones that can't be written as a rule.

### 2. Make one bad MCP server unable to break the host

**Idea.** `newMCPTool` builds the model-facing name as `<server>_<tool>` with no checks (`mcpconnect/tools.go:188`). `NewToolRegistry` stops at the first duplicate, and `agent/agent.go:126` returns that error, so setup fails. MCP tool names may contain dots and can be long; at least OpenAI rejects names over 64 characters. I recall that it also rejects dots, but I did not confirm that today, and I did not run either case.

**Who.** Anyone adding third-party servers, which is the point of an MCP host.

**Difference.** Small and unglamorous. The payoff is a host that skips one tool with a warning, matching how you already treat a server that fails to connect.

**Learn.** Where a host must distrust its servers: names, sizes, descriptions, changing lists.

**First slice.** A fake server over the SDK's in-memory transport that offers a dotted name, a 100-character name and a duplicate. Expect warnings and a working agent.

**Downside.** Renaming tools affects `denyRules` matching. Skipping is safer than rewriting.

### 3. Show what each server costs in context

**Idea.** In `-mode info`, print the size of tool definitions per server (bytes, with a rough token estimate). Add a per-server include list only if the numbers justify it.

**Who and difference.** Anyone with more than two or three servers. Claude Code solves this by hiding definitions behind tool search, on by default; its docs say 50 tools can use 10–20K tokens. Measuring first is cheaper and shows whether you need that machinery.

**Learn.** Context budgeting, and the trade-off against prompt caching.

**First slice.** Sum the marshalled `ToolDef`s in info mode.

**Downside.** A byte-based token estimate is only approximate.

### 4. One "needs a person" path, designed before R5

**Idea.** Four things will want to ask the user: approval rules, R5's `ask_person`, A2A's input-required state, and MCP elicitation. In the 2026-07-28 MCP spec a server no longer calls back; it returns `input_required` and the client retries with the answers. Your MCP client is created with no options (`mcpconnect/conn.go:124`), so as far as I can tell it offers no way to answer. Define one small interface (question in, answer or "nobody here" out) and route approvals through it first.

**Who.** Unattended runs, where exit code 3 already means "needs a person".

**Learn.** Pause and resume across protocols.

**First slice.** Write the interface and move `PromptAllowDenyCall` behind it. No new protocol yet.

**Downside.** Designing for four callers when one exists risks the wrong shape. Keep it to one method. A server's question must never be readable as an approval question.

**Recommendation.** R2 first. Then idea 1's fake-provider test and the one-paragraph prompt change, before R3 and R5 depend on compaction. Idea 2 is a good short slice to type yourself.

## Part 2 — Landscape

Figures were read from GitHub on 2026-12-09 through a fetch-and-summarize tool. Several release pages omit the year. Six projects are new to these reports; two are revisits with changes.

**1. TrueForge (TrueFoundry)** — 6.7k stars, 593 forks, MIT; no releases listed on the repo page ([repo](https://github.com/truefoundry/trueforge)). A hosted-style harness: chat UI, HTTP API and TypeScript SDK, with SQLite locally and Postgres/Redis hosted. It lists subagents, deferred tool loading, Code Mode, large-result offloading, compaction, tool approval, git-backed `SKILL.md` packs and scheduled runs. The sandbox (Daytona) is a tool, created only when needed, and secrets stay in the harness. Its "same accuracy, lower cost" claim is its own. *Borrow:* large-result offloading. `flattenMCPResult` cuts a big result and the rest is gone; saving it to a file the model can read keeps both.

**2. eve (Vercel)** — 6.2k stars, 710 forks, Apache-2.0 ([repo](https://github.com/vercel/eve)). "Filesystem-first framework for durable AI agents": an agent is a directory with `instructions.md`, `tools/`, `skills/`, `connections/` (MCP and OpenAPI), `subagents/`, `channels/` and `schedules/`. The README says little about how durability works. *Borrow:* the layout. A directory you can diff and review is a practical form of your "package-lock for agents".

**3. goa-ai** (Go) — 15 stars, MIT; v0.91.0, 05 Dec ([repo](https://github.com/goadesign/goa-ai)). Tiny, so weak evidence. You declare agents, tools and policies in a Go design, and it generates typed code and a durable runtime on Temporal. It supports MCP 2026-07-28 and the older 2025-11-25, repairs invalid tool calls and traces with OpenTelemetry. *Borrow:* supporting two MCP revisions deliberately. Add a test that connects to an older server after your SDK upgrade.

**4. mcphost → Kit** (Go) — mcphost: 1.6k stars, archived 13 April 2026 ([repo](https://github.com/mark3labs/mcphost)). Kit: 161 stars, MIT; v0.148.0, 09 Dec ([repo](https://github.com/mark3labs/kit)). mcphost was a small Go MCP host, close to your target. Its successor is a coding agent with built-in shell and file tools, subagents, a JavaScript "codemode" tool, branching JSONL sessions, auto-compaction (also on overflow errors) and Go extensions. It states it provides no OS sandbox. *Borrow:* compact on a context-overflow error. You trigger on message count, which says little about tokens. *Lesson:* "just an MCP host" did not hold that author's interest. Your difference should be policy and audit.

**5. Fantasy (Charm)** (Go) — 1.1k stars, 158 forks, Apache-2.0; v0.48.4, 01 Dec ([repo](https://github.com/charmbracelet/fantasy)). The multi-provider agent library behind Crush: model, system prompt and typed tools, with streaming and retries. *Borrow:* read its provider layer when you finish your Anthropic adapter. Depending on it would save work but remove the lesson.

**6. DeepSeek Harness** (earlier unverified, now read) — 292.7k stars, 36.8k forks, MIT; v0.2.3-alpha.4, 05 Dec ([repo](https://github.com/deepseek-ai/deepseek-harness)). "Everything is a Plugin", built on Cordis. Release notes mention MCP connectors, experimental session auto-resume, a `ptc` tool-calling mode, tools run over SSH under a sandbox policy, and OpenTelemetry. It is a developer preview that warns of breaking changes. *Borrow:* nothing structural. Note that auto-resume is experimental even here, so your R3 repair rule is worth testing hard.

**7. OpenCode** (revisit) — v2.5.1, 09 Dec ([releases](https://github.com/anomalyco/opencode/releases)). v2.5.0 shares one connection per remote MCP server across directories and checks what npm actually installs for a plugin. v2.5.1 reports plan quota limits with a reset time instead of retrying. *Borrow:* that last one. Tell "retry later" apart from "retrying cannot help" in provider errors, and make the second exit 3.

**8. MCP Go SDK** (revisit) — v1.9.1 is still latest ([releases](https://github.com/modelcontextprotocol/go-sdk/releases)); you pin v1.8.0. The spec changelog adds a point yesterday's report did not cover: tool lists now carry a freshness time (`ttlMs`), and list-change notices are opt-in ([changelog](https://modelcontextprotocol.io/specification/2026-07-28/changelog)). You list tools once at startup. *Borrow:* nothing yet. Write that down as a known limit.

### Research worth an hour

- **Lost in Context Compaction** ([paper page](https://www.alphaxiv.org/abs/2608.11242)): in one scenario an agent deleted email without approval in 30 of 100 sessions after compaction, and none before. Ordinary compactors kept 17% of constraints; with a separate constraint list, compliance rose from about 54% to 93–96%. This is the basis for idea 1. I read a summary of the page, not the full paper.
- **CompactionBench** ([Microsoft Research](https://microsoft.com/en-us/research/publication/benchmarking-long-horizon-agent-context-compaction-with-compactionbench)): across 13.5M Copilot sessions, only 7.8% trigger compaction, but they use 44.2% of all tokens.

### Takeaways

- **The feature list is converging** (TrueForge, Kit, DeepSeek). Matching it is not a goal for a learning project.
- **Compaction is rare but expensive and risky**, which makes it a good first thing to measure.
- **A small Go MCP host with strict policy is not a crowded spot**, based on the few I looked at.

## Sources

- https://github.com/truefoundry/trueforge
- https://github.com/vercel/eve
- https://github.com/goadesign/goa-ai
- https://github.com/mark3labs/mcphost
- https://github.com/mark3labs/kit
- https://github.com/charmbracelet/fantasy
- https://github.com/deepseek-ai/deepseek-harness
- https://github.com/anomalyco/opencode/releases
- https://github.com/modelcontextprotocol/go-sdk/releases
- https://modelcontextprotocol.io/specification/2026-07-28/changelog
- https://modelcontextprotocol.io/seps/986-specify-format-for-tool-names
- https://community.openai.com/t/clarifying-tool-name-rules-for-mcp-and-openai-apis/1365988
- https://code.claude.com/docs/en/agent-sdk/tool-search
- https://www.alphaxiv.org/abs/2608.11242
- https://microsoft.com/en-us/research/publication/benchmarking-long-horizon-agent-context-compaction-with-compactionbench
- Repo: `git log origin/build`, `THOUGHTS.md`, `SESSION.md`, `DECISIONS.md` (12-03, 12-07), `docs/plans/PLAN-refocus.md`, `config/config.go`, `contextwindow/msgcontext.go`, `mcpconnect/tools.go`, `mcpconnect/conn.go`, `tools/tool.go`, `agent/agent.go`, earlier reports on `origin/ideas`
