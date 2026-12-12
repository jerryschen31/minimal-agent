# Ideas & landscape — 2026-12-11

## TL;DR

- **Still no new code.** `origin/build` is at `ca6200e` (7 Dec, four days ago). R2 (delete the plan engine) has not started.
- **The thesis says "measurable", but nothing measures yet.** The root has no one-shot mode and no eval runner (I searched the Go files; I did not run anything). Every idea from 12-09 and 12-10 is a way to *break* things that you cannot yet *detect* breaking.
- **Fresh ideas:** replay a saved trace as a free regression test; measure prompt-cache hits in the trace; a one-shot mode with deterministic checks; a written stop-rule for "pause the idea backlog".
- **Landscape:** the big harnesses now ship ACP (Goose, Deep Agents), prompt-cache preservation as a release-note item, and crash resume as a routine fix. Evals are splitting off into small, trace-based tools.
- **Recommendation:** do R2 in one sitting, then build `-mode oneshot` before R3.

## Part 1 — Direction

**What shipped.** Nothing since the 12-07 refocus. The last feature work (plan updates) was retired by that refocus, and `mvps/mvp5/` holds its frozen copy. The direction fits the thesis (durable, auditable runs), but the *measurable* part is in none of R1–R8.

**Candid view.** This is now a four-day pause on a step that is pure deletion. That kind of step is easy to postpone and it blocks everything else. Meanwhile these reports have given you roughly 15 ideas in five days. More ideas do not help right now. I suggest a rule: no new idea goes into the plan until R2 is merged.

### 1. Replay a saved trace as a regression test

**Idea.** Your trace already records each model reply. Add a `Provider` that reads a trace and returns the recorded replies in order (a replay provider, like the fake one in `model/modeltest`, but fed from a file). Run the *current* loop, hooks and tools against it. The test then asks: with the same model replies, do we make the same tool calls, hit the same vetoes, and end in the same place?

**Who.** You, every time you change the loop, the approval gate or compaction. Later, anyone who wants to check a policy change against a real past session.

**Difference.** Frontier harnesses test with mocks written by hand. A replay from a real session needs no model and costs nothing. It catches "my refactor changed behaviour" but not "the model got worse", so it complements evals and does not replace them.

**Learn.** What your trace must contain to be a record and not a log. If a recorded run cannot be replayed, the trace is missing something. That is a direct test of the "auditable" claim.

**First slice.** Take one trace from a real chat, with the redaction in `trace/redact.go` applied. Write a test that feeds its replies to a session and compares the list of tool calls.

**Downside.** Replies are tied to the exact prompt. If you change the system prompt, the recorded replies no longer fit, and replays must fail loudly, not quietly pass. Traces also hold file contents, so keep test traces small and synthetic.

### 2. Put prompt-cache hits in the trace

**Idea.** Goose v1.63.0 moves "subdirectory hints" into tool results to keep the prompt cache. Deep Agents 0.2.21 keeps the cache when extensions add tools mid-session. Two big projects treat cache breaks as bugs. You sort tool specs by name for this reason, but you do not measure it. Record cached input tokens per request (your usage type counts "input including cached"), and show a cache rate in `/usage` and the end-of-run report.

**Who.** Anyone paying for a long session. Cost is the most direct way to see the benefit of a stable prefix.

**Difference.** Few small harnesses show it. It also gives a regression signal: if a change drops the rate, you broke the prefix.

**Learn.** What actually breaks a cache: a timestamp in the prompt, tool order, a changed summary. You will find some by looking.

**First slice.** Read the cached-token field from the provider reply if present, and add it to the trace event. I did not check whether `model.Usage` already holds it; check first.

**Downside.** Servers differ on whether they report cached tokens at all, so the number is often "unknown". Local models usually have no such field.

### 3. `-mode oneshot` with deterministic checks

**Idea.** `THOUGHTS.md` ranks this first (direction A) and nothing has been built. A minimal version: `-q "prompt"` runs one turn, prints the answer, exits 0/1/3, and writes the trace. Then a `cases/` folder, each case a prompt, a fixture folder and a shell check (`test -f out.txt`, `go test`). Run each case N times and print a pass rate, steps and tokens from the trace.

**Who.** You first. Evals are also the part of agent work employers ask about.

**Difference.** The new entrants (harness-evals, trace-eval, Harbor) are separate tools you point at an agent. A harness that ships its own small eval runner and scores *its own* vetoes and budgets is unusual. Your tracing is the strong part.

**Learn.** Variance: how many runs it takes before a difference means anything. This is the skill that is hard to fake.

**First slice.** Just the flag, exit codes and trace. No cases yet. Auto mode's old `-y` path is a guide.

**Downside.** Real-model runs cost money and are noisy. Start with one local model and 3 cases.

### 4. A stop-rule for the backlog

**Idea.** Write a short list in `SESSION.md`: the five things that must exist before anything else (R2, oneshot, R3 first slice, a compaction test, a provider error body). Everything else from these reports goes into one `docs/ideas/BACKLOG.md` line, with no design.

**Who and difference.** Only you. It is process, not a feature.

**Learn.** Scope control. The 12-07 refocus was the same lesson.

**First slice.** Ten minutes.

**Downside.** Cheap ideas that would have been easy get delayed.

**Recommendation.** Do R2 in a single sitting using the keep-list from 12-10 (`ErrEndTurn`, `FileTool`). Then idea 3, the oneshot flag with exit codes and trace. Then the in-memory part of the 12-10 "save what happened" idea. Reason: each later step (R3, R5) changes behaviour, and idea 3 is how you find out whether it got better.

## Part 2 — Landscape

Figures were read from GitHub on 2026-12-11 through a fetch-and-summarize tool. Some pages showed dates one day later than today (LangGraph "12 Dec", Deep Agents "11 Dec 23:32"), probably a time zone effect; I report them as shown. Stars are rounded as displayed. Six projects are new to these reports; two are revisits.

**1. OpenClaw** — 396.0k stars, 83.2k forks, MIT; release 2026.12.9 on 11 Dec ([repo](https://github.com/openclaw/openclaw), [releases](https://github.com/openclaw/openclaw/releases)). A self-hosted assistant you reach through Discord, Slack, Telegram and WhatsApp. One "Gateway" is the control plane for sessions, tools and channels, and state stays on your machine. Models and harnesses are plugins. The README shows no sandbox by default for the main session. Release notes mention "restart recovery settles refused resumes once", MCP tools that can show input forms, and compaction sized from same-provider token counts. *Borrow:* "settle once" is a good test name for R3: resuming twice must not repeat the repair. The star count is far above everything else here; I did not check how it is counted.

**2. Goose** — 57.6k stars, 6.8k forks, Apache-2.0; v1.63.0 on 10 Dec. The page for `block/goose` served `aaif-goose/goose`, so the project has moved owner ([repo](https://github.com/block/goose), [releases](https://github.com/block/goose/releases)). Rust. It now splits into oi-kit (state machine, operations, tools, providers, context management) and the goose agent on top, with MCP, 85+ providers and `goose acp` to expose the agent over ACP. v1.62.0 shows who asked when an MCP server elicits input, and keeps tool errors across session reloads. *Borrow:* the "verified requester" label. A user who answers a question should see which server asked it.

**3. LangChain Deep Agents** — 32k stars, 4.5k forks, MIT; deepagents 0.7.49 on 10 Dec ([repo](https://github.com/langchain-ai/deepagents), [releases](https://github.com/langchain-ai/deepagents/releases)). A batteries-included harness on LangGraph: planning, a pluggable filesystem (local, sandbox or remote), subagents with their own context, summarizing plus offloading big tool outputs to disk, human approval, skills and MCP. Its stated security stance is "trust the LLM", with limits placed at the tool or sandbox. Tracing is through LangSmith. *Borrow:* the name of that stance. Your docs say the same thing in more words ("not a boundary"); one sentence like theirs would be clearer.

**4. Pydantic AI** — 21.7k stars, 3.5k forks, MIT; v2.81.0 on 11 Dec ([repo](https://github.com/pydantic/pydantic-ai), [releases](https://github.com/pydantic/pydantic-ai/releases)). A typed Python agent library. Behaviour is bundled as "capabilities" (tools, instructions, hooks, settings). Durability is delegated to Temporal, DBOS or Prefect, tracing to OpenTelemetry. v2.81.0 adds `ctx.in_flight` to track background tools and shell commands, and v2.80.0 lists four security advisories, one for a browser tool reaching private addresses. *Borrow:* in-flight tracking is the live view of what R3's repair rule must settle later. The advisory is a reminder that a fetch or browser tool needs the same origin rules your MCP client has.

**5. Mastra** — 30.2k stars, 3.2k forks, Apache-2.0 (code under `ee/` has a separate license); `@mastra/core` 1.89.0, 10 Dec ([repo](https://github.com/mastra-ai/mastra), [releases](https://github.com/mastra-ai/mastra/releases)). TypeScript. An agent loop plus a graph workflow engine, with suspend/resume stored in a database, "Observational Memory" and evals. Recent items: pinning a model per run (a switch applies from the *next* run) and a prompt-cache processor. *Borrow:* run-level pinning. Changing the model mid-session should be an explicit event in the trace.

**6. OpenHands** — 95.4k stars, 12.8k forks, MIT; v1.53.0 on 11 Dec ([repo](https://github.com/OpenHands/OpenHands), [releases](https://github.com/OpenHands/OpenHands/releases)). The README now sells "Agent Canvas": a self-hosted control center that runs OpenHands or other agents (Claude Code, Codex, Gemini, ACP agents) on local, Docker, VM or cloud backends, with scheduled or webhook runs. The loop itself lives in a separate SDK repo that I did not read. *Lesson:* a leading open agent now presents itself as the place that *runs and supervises* other agents. That supports the orchestrator direction (R5) and the A2A goal.

**7. harness-evals (Harness)** — 50 stars, 16 forks, Apache-2.0; v0.32.0 on 10 Dec ([repo](https://github.com/harness/harness-evals)). Small, so weak evidence. Python. Scores from 0.0 to 1.0 in five groups (correctness, groundedness, safety, trajectory, performance), `assert_test()` for pytest, multi-turn simulation, and trace import from OTel or Langfuse with JSON baselines for regressions. It says plainly that its code metrics are not a sandbox. *Borrow:* the **trajectory** group: score *how* the agent got there (tool order, vetoes, steps), not just the end state. Your trace can feed that.

**8. LangGraph** (revisit; earlier reports touched LangChain only in passing) — 46.2k stars, 8.0k forks, MIT; 1.3.3 ([repo](https://github.com/langchain-ai/langgraph), [releases](https://github.com/langchain-ai/langgraph/releases)). Low-level durable orchestration. 1.3.3 stops an async run once a save has failed. *Borrow:* that rule. If the log cannot be written, the run must stop; never go on unrecorded. Make it a named test in R3.

**Earlier entries with news:** Goose's ACP and Deep Agents' ACP package (`deepagents-acp` 0.1.1) mean ACP is now shipping in two large harnesses. Your 12-08 note on A2A stands, but ACP (editor to agent) is a separate protocol; I did not research it deeply.

### Search notes

A general search for a December 2026 launch found none; the freshest named launch was DeepSeek Harness (August; already covered 12-09). A search on trace-based evals found, besides harness-evals, an Arize tool that traces coding agents ([post](https://arize.com/blog/open-source-coding-agent-tracing.md)) and a `trace-eval` package on PyPI, described as a deterministic CLI with no judge model ([PyPI](https://pypi.org/project/trace-eval/)). I did not open either, so treat both as unverified.

### Takeaways

- **Evals are becoming trace-based and deterministic.** That fits what you already record.
- **Cache stability and resume-once rules show up as release-note items** in big projects, so they are real, recurring bugs.
- **The largest projects are turning into supervisors of other agents** (OpenHands, Goose over ACP), which supports R5 plus A2A.

## Sources

- https://github.com/openclaw/openclaw
- https://github.com/openclaw/openclaw/releases
- https://github.com/block/goose
- https://github.com/block/goose/releases
- https://github.com/langchain-ai/deepagents
- https://github.com/langchain-ai/deepagents/releases
- https://github.com/pydantic/pydantic-ai
- https://github.com/pydantic/pydantic-ai/releases
- https://github.com/mastra-ai/mastra
- https://github.com/mastra-ai/mastra/releases
- https://github.com/OpenHands/OpenHands
- https://github.com/OpenHands/OpenHands/releases
- https://github.com/harness/harness-evals
- https://github.com/langchain-ai/langgraph
- https://github.com/langchain-ai/langgraph/releases
- https://arize.com/blog/open-source-coding-agent-tracing.md
- https://pypi.org/project/trace-eval/
- Repo: `git log origin/build`, `THOUGHTS.md`, `SESSION.md`, `DECISIONS.md` (12-07 refocus), `trace/`, `model/`, earlier reports on `origin/ideas`
