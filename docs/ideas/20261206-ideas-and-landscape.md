# Ideas & landscape — 2026-12-06

## TL;DR

- **Still no new code.** `origin/build` is at `260f15a` (2026-12-03 22:26), the same as the 12-04 and 12-05 reports. The live gpt-5-mini run that SESSION.md lists as "next" has not happened. This is the fourth report to say so.
- **New idea worth the most:** run minimal-agent through an *external* benchmark harness (Harbor, the runner for Terminal-Bench 2.0). A single static Go binary is easy to drop into a container. It would give you the first number you didn't write yourself.
- **Landscape theme:** the eval tools are now separate, well-funded projects (Harbor 7.8k stars, Inspect AI from the UK AI Security Institute). They run *other people's* agents. Nobody has to build the benchmark side. You only need an agent that runs headless.
- **Cautionary tale:** Roo Code (about 24k stars) was archived on 2026-05-15. Popularity does not protect a harness. A project with a clear reason to exist and written-down decisions, like yours, ages better.
- **Recommendation:** do the one-session live run, then build `-mode oneshot` (the unlock for Harbor). Nothing else before those two.

## Part 1 — Direction

**What shipped and whether it helped.** The last feature work is the plan-update slice (PR #52/#53, 2026-12-03): the plan acts as a lockfile, an edited objective updates the plan, done tasks ask before re-running, and `keep done:` records a "no". That strengthened the "durable and auditable" half of the thesis. The "measurable" half has not moved since the token report (PR #46, 2026-11-20). SESSION.md still says the update path is "Not tried yet with a real model."

**Candid view.** The project is not drifting in topic, but it is drifting in *evidence*. Three features in a row (budgets, plan updates, re-run questions) were designed against a scripted fake model. That is fine for correctness tests. It says nothing about whether the director's verdicts or `update_plan`'s "change as little as possible" rule work with a real model. A pause is not a failure. But three days of silence on a one-session task, after four reports asking for it, suggests the task feels unglamorous. Treat it as the gate for everything below.

Ideas from earlier reports are not repeated (replay eval, oneshot, director evidence, run diff, idempotency, crash tests, run bundle, context inspector, pre-run estimate, worker as MCP server, approval-derived rules, ACP, signal integrity, dev/held-out splits, dogfood log, update_plan eval, read-sets, traceability, mutation testing, durable ask, external workers, lessons file).

### 1. Be a Harbor agent: get a number you didn't write

**Idea.** Harbor runs `harbor run --dataset … --agent <name> --model …` against containerised tasks and checks the result with the task's own tests. Add a small adapter so `minagent` can be one of the agents. The adapter installs or mounts the binary, runs `minagent -mode oneshot -q "<task>"` in the task container, and returns. Start with a handful of Terminal-Bench 2.0 tasks.

**Who.** You first. Later, anyone comparing small harnesses. The audience for Terminal-Bench is large: Harbor already evaluates Claude Code, OpenHands and Codex CLI (its README). A result next to those, even a weak one, is a real data point.

**Differentiation.** Claude Code and Codex CLI are measured by their vendors and by Harbor. Most small Go harnesses are not measured at all. A published, reproducible pass rate with token and step counts from your own trace would be unusual.

**Learn.** How benchmarks fail you: container setup, timeouts, flaky tasks, cost per run, and the gap between "works on my fixtures" and "works on tasks written by others". This is the evaluation skill the thesis names.

**First slice.** One Harbor task, one run, pass or fail, with the journal copied out of the container. Don't chase a score. Stop when you can run five tasks twice and see the variance.

**Downside.** Terminal-Bench tasks reward shell-heavy, free-form work. Your agent is built around plans, approvals and confinement, and the default `askRules` will refuse writes in a container with nobody to ask. You will need a benchmark-only config. The honest result may be a low number. That is still the point.

### 2. Export the journal in a format other tools can read

**Idea.** A `state export` command that turns a run's `journal.jsonl` into a log that an existing viewer can open. Inspect AI has a log viewer and treats logs as a first-class output. First slice: a script that maps `task_started`, `tool_before`, `tool_after`, `task_finished` and `attempt_usage` to the fields such a log needs, written for one run.

**Who.** Anyone who wants to read a long run without reading JSON lines. Also you: a viewer is the fastest way to find out which journal fields are missing.

**Differentiation.** Most harnesses trace to their own cloud (CrewAI's observability is part of its paid control plane, per its README). A local file in an open format that someone else's viewer can read is the opposite stance.

**Learn.** What a good trace schema contains. You will find out which of your events carry too little (for example, the director sees 500 bytes of tool output).

**First slice.** Read the Inspect log format docs (not read in this report), pick the smallest subset, convert one run, and see what the viewer shows.

**Downside.** Their schema is built for model evals, not plan runs. The mapping may be forced, and a format you don't control can change. If the mapping looks wrong after a day, write a 100-line HTML viewer instead.

### 3. A "write one script" worker, to measure steps against risk

**Idea.** smolagents' main design is that the model writes a Python snippet as its action, so several steps happen in one model call. Try the same in your terms: a worker type that may return one shell or Go script per step, run through `run_command`, instead of one tool call at a time. Compare it with the normal worker on the same plan.

**Who.** People paying for tokens on long runs. Fewer model calls means lower cost and latency.

**Differentiation.** Most frameworks that do this run the code in-process in Python. A shell script inside your approval gate and process-group kill is a different trade: you can see exactly what you are allowing.

**Learn.** The real trade-off between steps and blast radius. One approval now covers many actions, so the approval question gets harder to judge. This is the heart of the safety design.

**First slice.** One experiment, not a feature: take one plan, write the tasks so the worker is told to "use one script", and compare tokens and steps in the usage report.

**Downside.** `run_command` is documented as "not contained" and the arg guard is "not a boundary". Giving the model whole scripts makes that gap larger. Do not try this before the sandbox work (earlier reports) or in a throwaway container only.

**Recommendation.** One session, in this order: (1) put `[exit status N]` first in `run_command` output (open since 12-04); (2) run `examples/objective-test-5.md` with gpt-5-mini through plan → run → edit → update → run and write down what broke, with numbers from the usage report; (3) implement `-mode oneshot` with `--json`. Only then try idea 1. The first two steps are the same ones the last three reports asked for. If step 2 shows no problems at all, say so in SESSION.md; that is also a result.

## Part 2 — Landscape

Figures were read from GitHub pages on 2026-12-06 through a fetch-and-summarize tool, plus web search. The pages showed no release lists or commit dates, so activity is "not shown" unless a search result gave one. All eight entries are new to these reports. Several 12-01 to 12-05 entries (Codex, goose, Cline and others) were not revisited because nothing I could verify changed.

**1. Harbor / Terminal-Bench (new)**: 7.8k stars, 2.4k forks, Apache-2.0; 2,125 commits ([repo](https://github.com/harbor-framework/harbor)). From the Terminal-Bench team, it is "the official harness for Terminal-Bench-2.0". It evaluates agents including Claude Code, OpenHands and Codex CLI. It runs tasks in Docker locally or on Daytona and Modal, in parallel, and can produce rollouts for RL. A mirrored README lists v0.16.1 (unverified; mirror only). Terminal-Bench 3 has its own repo ([repo](https://github.com/harbor-framework/terminal-bench-3)). *Borrow:* the "agent as plug-in, task as container" split. It is idea 1.

**2. Inspect AI, UK AI Security Institute (new)**: 3.4k stars, 1.0k forks, MIT; 8,675 commits ([repo](https://github.com/UKGovernmentBEIS/inspect_ai)). An evaluation framework with tool use, multi-turn dialog, model-graded checks and 200+ prebuilt evals in a companion repo. Its docs describe sandboxing, tool-call approval via YAML, and an agent bridge for third-party agents (from search results; the docs were not fetched) ([docs](https://inspect.aisi.org.uk)). AISI says it powers many of its frontier evaluations and that Apollo Research dropped its own framework after a trial ([AISI blog](https://www.aisi.gov.uk/blog/inspect-evals)); that is AISI's own claim. *Borrow:* approval policy as a *config file separate from the code*, which matches your `askRules` and shows the shape is common.

**3. smolagents, Hugging Face (new)**: 30.7k stars, 3.3k forks, Apache-2.0 ([repo](https://github.com/huggingface/smolagents)). A ReAct loop where the model writes each action as a Python snippet; `ToolCallingAgent` offers normal JSON tool calls too. Memory is `agent.memory`, extended with execution logs until `final_answer`. Tools come from MCP, LangChain or the Hub. The README states that the built-in local executor is "not a security sandbox" and recommends E2B, Modal, Blaxel or Docker. The latest release I found is 1.25.0 on 2026-05-14 (search result, [CERN mirror](https://simple-repository.app.cern.ch/project/smolagents)), so activity may have slowed. *Borrow:* code-as-action as an experiment (idea 3), and its plain honesty about the sandbox.

**4. Mem0 (new)**: 70.1k stars, 8.4k forks, Apache-2.0 ([repo](https://github.com/mem0ai/mem0)). A memory layer, not an agent. `add(messages, user_id)` and `search(query, filters, top_k)`. The README describes an April 2026 algorithm: one LLM call to extract, **add-only** (no updates or deletes), entity linking, and retrieval that fuses semantic, keyword (BM25) and entity signals. It reports LoCoMo and LongMemEval results (not checked). TechCrunch reported a $24M raise in October 2025 and over 41k stars then ([article](https://techcrunch.com/2025/10/28/mem0-raises-24m-from-yc-peak-xv-and-basis-set-to-build-the-memory-layer-for-ai-apps)). *Borrow:* "add-only" as a design choice. Memory that is never edited can't be silently corrupted, and it fits an audit trail. It is a better starting point for the lessons-file idea (12-05) than rewriting memory.

**5. Claude Agent SDK for Python, Anthropic (new)**: 8.7k stars, 1.5k forks, MIT, with use under Anthropic's Commercial Terms ([repo](https://github.com/anthropics/claude-agent-sdk-python)). It exposes the Claude Code loop as a library: `query()` streams messages; `ClaudeSDKClient` adds in-process custom tools, hooks, `allowed_tools`/`disallowed_tools`, `permission_mode` and a `can_use_tool` callback. Sessions resume and fork. *Borrow:* `can_use_tool` is a callback that gets the call and decides. Your `PromptAllowDenyCall` is the same shape. Two more of its choices are worth copying: the system prompt is fixed per session and reused on resume, and approval is one callback, not scattered checks.

**6. CrewAI (new)**: 61.6k stars, 9.4k forks, MIT ([repo](https://github.com/crewAIInc/crewAI)). Two primitives: *Crews* (role-based agent teams, sequential or hierarchical) and *Flows* (event-driven workflows with typed state and `@start`/`@listen`/`@router`). Lists memory, checkpointing, MCP and A2A. Tracing and observability sit in the paid AMP control plane; telemetry can be turned off with `OTEL_SDK_DISABLED`. *Borrow:* typed state on a workflow is the lesson. Your `state.PlanState` is the same idea and has stronger durability. Not worth copying its role-play agents.

**7. Roo Code (new; shut down)**: archived on 2026-05-15 after v3.54.0; about 24.3k stars on 2026-10-25 per a third-party guide ([releases](https://github.com/RooCodeInc/Roo-Code/releases), [guide](https://www.morphllm.com/roo-code)). A continuation called Zoo Code has about 2k stars (same guide, unverified). *Lesson:* a large, loved Cline fork still ended. Keep your claims small, keep DECISIONS.md current, and don't plan around adoption.

**8. OpenWorker Agent Harness SDK (new; unverified)**: a DeepLearning.AI newsletter says it was just open-sourced, model-agnostic, and can run Claude or Codex as the coding agent ([The Batch, issue 379](https://www.deeplearning.ai/the-batch/issue-379)). I could not find a repo, a star count or a date, so treat the whole entry as unverified. It is the same "harness around someone else's agent" pattern as earlier reports.

### Takeaways

- **Evaluation has become its own layer** (Harbor, Inspect). You don't need to build a benchmark. You need your agent to run headless and to log what a runner needs.
- **Approval is converging on one callback plus a rules file** (Claude Agent SDK, Inspect). Your design already matches. What is missing is evidence from real runs.
- **Memory is moving to add-only stores with retrieval** (Mem0), the opposite of agents rewriting their own notes (Letta Code, 12-05). Add-only plus a journal fits your audit goal.
- **Python libraries admit their local executors are not sandboxes** (smolagents). So does your `run_command`. That is a shared honest gap, and a Go harness with a real sandbox would stand out.

## Sources

- https://github.com/harbor-framework/harbor
- https://github.com/harbor-framework/terminal-bench-3
- https://github.com/UKGovernmentBEIS/inspect_ai
- https://inspect.aisi.org.uk
- https://www.aisi.gov.uk/blog/inspect-evals
- https://github.com/huggingface/smolagents
- https://simple-repository.app.cern.ch/project/smolagents
- https://github.com/mem0ai/mem0
- https://techcrunch.com/2025/10/28/mem0-raises-24m-from-yc-peak-xv-and-basis-set-to-build-the-memory-layer-for-ai-apps
- https://github.com/anthropics/claude-agent-sdk-python
- https://github.com/crewAIInc/crewAI
- https://github.com/RooCodeInc/Roo-Code/releases
- https://www.morphllm.com/roo-code
- https://www.deeplearning.ai/the-batch/issue-379
- Repo: `git log origin/build` (newest `260f15a`, 2026-12-03), `SESSION.md` and `DECISIONS.md` (2026-12-03 entries), `THOUGHTS.md`, earlier reports on `origin/ideas` (12-01 to 12-05)
