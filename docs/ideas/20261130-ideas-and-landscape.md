# Ideas & landscape — 2026-11-30

## TL;DR

- The newest commit on any remote ref I read (no fresh fetch) is from 2026-11-21, a README update. The last features are auto mode (#44) and token budgets (#46).
- New focus: **nobody has measured the director.** It decides what counts as "done", so every success number depends on it.
- Code finding: the director sees only the first 500 bytes of each tool result, within an 8,000-byte log. Test failures often print at the end.
- Landscape: Docker Agent (Go) ships repeat-run evals with a regression gate. It is the most useful thing to copy this week.
- Recommendation: fix the director's evidence, then build a 20-case director eval. Hold orchestrator mode until it has a baseline.

## Part 1 — Direction

**What shipped.** Auto mode gave the project its journal, lock, resume and per-task director. Token budgets added cost and time accounting. Both serve "durable, auditable". Since then: renames, folder moves and docs. SESSION.md names orchestrator mode as next, and also lists a real run with a capable model as still open (only a 0.5B model was tried, and it gave no director verdict). I see little drift in what was built, but a real gap in order: parallel workers would multiply a loop whose success signal has never been tested.

These ideas skip what earlier reports covered (journal replay, task/solver/scorer, status/follow, hook bridge, failure taxonomy, crash matrix).

### 1. Measure the judge

**Idea.** Build about 20 labelled cases: a task, a fixture folder, a scripted worker transcript, and the true answer. Half are honest successes. Half are plausible lies: "all tests pass" with no test run, a partial edit, the wrong file. Run only `judgeTask` and report the **false-accept** and false-reject rates. Then try variants: no worker summary, summary placed after the tool log, a different director model. `director.Message` currently puts the summary before the tool calls. A June 2026 paper found LLM judges are swayed by confident closing language; no judge setup exceeded 0.65 AUROC (a ranking score where 0.5 is chance) on tau2-bench ([arXiv](https://arxiv.org/abs/2606.09863)). Its judges and benchmarks differ from yours, and your director can check files itself, so treat it as a hypothesis.
**Who.** Anyone running agents unattended. A false "done" is costly because later tasks build on it.
**Differentiation.** The eval features I read today (Docker, Harbor) score the agent. I saw none that scores the harness's own verifier. I did not check every harness.
**Learn.** Labelled data, error rates, run-to-run variance, ablation.
**First slice.** Five cases in a build-tagged Go test, three runs each, printing a confusion table.
**Downside.** It costs model calls, and 20 hand-written cases give wide error bars and may reflect your own idea of how workers lie.

### 2. Give the director better evidence

**Idea.** In `agent/director/prompt.go`, `cut` keeps the start of each argument and result, and `ToolLog` skips any call that no longer fits in 8,000 bytes. With long calls, the later ones, often the verification, are the ones dropped. Keep head **and tail**, reserve room for the newest calls first (still print in order), and add one Go-written line per call: ok or error, and byte count. For `run_command`, include the exit status if the result carries it.
**Who.** Every auto-mode user.
**Differentiation.** None claimed. It is a correctness fix for your audit story.
**Learn.** Context engineering for a *reviewer*, which needs different cuts than a worker does.
**First slice.** A test where the last of 30 calls prints `FAIL` at the end of long output, and `FAIL` must reach the director.
**Downside.** Newest-first can drop an early setup step that mattered. Idea 1 can tell you whether that happens.

### 3. An optional executable `check:` line

**Idea.** `done when:` is free text. Add `check: go test ./...`, run by Go through the existing command allowlist and rules. A failing check fails the attempt without calling the director. A passing one is shown to the director as evidence. Journal both answers.
**Who.** People using agents on code or data pipelines, where much of "done" is testable.
**Differentiation.** Coding CLIs can run tests, but here the plan, which a person approved, defines the gate and Go enforces it.
**Learn.** Oracles, and every check/director disagreement becomes a free labelled case for idea 1.
**First slice.** Parse the field, show it in the plan summary, run it, record it.
**Downside.** A planner can write a weak check, and a worker can edit the tests to pass it. It also changes the plan format and task hash. And `run_command` is not contained.

### 4. `diff` two runs: the "package-lock for agents"

**Idea.** `-mode diff 0003 0004` compares manifests (model, prompt hashes, tool hash, MCP versions, commit), then per-task verdict, attempts, tokens and time. This is your 2026-09-27 versioning idea, and the data already exists.
**Who.** Anyone asking "it worked last week; what changed?"
**Differentiation.** I know of no coding CLI that makes this its main view; unverified.
**Learn.** Reproducibility, and which inputs your manifest misses.
**First slice.** Manifest diff only, as a table.
**Downside.** One run each way cannot show cause. The output must not imply it.

### 5. Lessons with provenance, as a first long-term memory

**Idea.** In `runTask`, the retry note starts empty and lives in a local variable. When a failed plan is started again, give the first worker the last failed verdict and advice for that task, tagged with run number and task hash. Drop it if the hash changed.
**Who.** People who fix the environment and re-run a plan.
**Differentiation.** Letta lets agents rewrite their own memory. This is narrow, read-only and traceable to a journal line.
**Learn.** What to remember, when it goes stale, and how to measure whether memory helps.
**First slice.** One function over `PlanState`, one test.
**Downside.** Wrong advice anchors the next worker. After you fix the cause, it may be stale although the task hash is unchanged.

**Recommendation.** Do **2, then 1**; 2 is small, and 1 measures whether it helped. Record a baseline with the old log first (five cases, including the long-output one). Then do one real capable-model run. After that, start orchestrator step O1 if you like, since it changes no behaviour. The risk is parallelising workers while "done" is unproven.

## Part 2 — Landscape

Figures were read from GitHub pages on 2026-11-30 through a fetch-and-summarize tool. "Not seen" means the page read did not say, not that the feature is missing. Adopters were not verified for any project.

**1. Docker Agent** — 4.7k stars; v1.167.0 on 27 Nov; Apache-2.0 ([repo](https://github.com/docker/docker-agent), [releases](https://github.com/docker/docker-agent/releases)). Written in Go per a web search summary. Agents are YAML files, shareable as OCI packages, with MCP tools, multi-agent delegation, memory and RAG. Its evals replay saved sessions in containers and score tool calls, relevance (model-judged), size and deterministic assertions. `--repeat k` reports pass@k (any run passes) and pass^k (all pass); `--baseline` fails on regression ([docs](https://docs.docker.com/ai/docker-agent/evals/)). *Borrow:* pass^k, a stable/flaky/failing label, and cost reported but never gating. Use these in idea 1.

**2. Harbor** — 7.6k stars; Apache-2.0; release and commit dates not seen ([repo](https://github.com/harbor-framework/harbor)). From the Terminal-Bench creators. It runs agents such as Claude Code, Codex CLI and OpenHands on benchmark datasets, in Docker or cloud sandboxes. *Borrow:* once `oneshot` exists, an adapter could put minimal-agent on a public benchmark. I did not check the adapter requirements. Expect an unflattering first score.

**3. Letta Code** — 3.9k stars; Apache-2.0 ([repo](https://github.com/letta-ai/letta-code)). A stateful harness whose agents can rewrite memory, skills and prompts. Memory is blocks plus a git-tracked memory filesystem; a periodic "dreaming" step consolidates it; it has skills, subagents, hooks and schedules. *Borrow:* version memory so that a bad lesson can be diffed and reverted.

**4. Beads** — 29.3k stars; MIT ([repo](https://github.com/gastownhall/beads)). A dependency-graph issue tracker for agents, stored in Dolt (a versioned database). `bd prime` prints workflow context and memories; `bd remember`/`recall` store and fetch; old closed tasks are summarized to save context. *Borrow:* treat task state and memory as one queryable graph, and compact only finished work. Your plan plus journal is a small version.

**5. Microsoft Agensh** (new; open-sourced 24 Oct per search summary) — 995 stars; MIT ([repo](https://github.com/microsoft/Agensh)). No central orchestrator: agents claim subtasks, verify and merge through Gitea, and talk over Mattermost. The README reports Pandoc test-pass rising from 33.89% with 1 agent to 50.94% with 128 and 55.06% with 1,024. These are the authors' own figures, and the page summary showed no cost comparison. *Borrow:* the "claim, act, verify, merge" cycle, and the caution that here eight times more agents added about four points. For O6, measure gain per extra token.

**6. smolagents** — 30.6k stars; Apache-2.0 ([repo](https://github.com/huggingface/smolagents)). A small Python library: the README puts core agent logic under about 1,000 lines. Its `CodeAgent` writes actions as Python code in a ReAct-style loop; remote sandboxes include E2B, Modal and Docker, and it says the built-in executor is not a security sandbox. *Borrow:* a stated core-size budget is a good public claim for a "minimal" harness. Code-as-action is worth one eval comparison later, only with real isolation.

**7. Pi (revisit; covered 11-12)** — 124.9k stars; v1.7.0 on 27 Nov; MIT ([repo](https://github.com/earendil-works/pi), [releases](https://github.com/earendil-works/pi/releases)). It deliberately omits subagents and plan mode, relying on extensions and skills. It has no built-in permission system and points users to containment. Its release notes mention terminal session resume. *Borrow:* publish a "deliberately not included" list. Your approval rules and journal are a clear point of contrast.

**8. Crush (revisit; covered 11-13)** — 29.2k stars; v0.104.0 on 27 Nov ([repo](https://github.com/charmbracelet/crush), [releases](https://github.com/charmbracelet/crush/releases)). Go terminal agent with MCP, `SKILL.md` skills, LSP context, allow/deny permissions and hooks labelled preliminary. `crush serve` shares a workspace between clients. The license reads FSL-1.1-MIT in the tool's summary only. *Borrow:* read `AGENTS.md`, now a cheap interoperability step that this project still lacked at the 11-12 checkup.

### Takeaways

- Repeated-run statistics and baseline gates are shipping in a Go agent runtime. A single passing run is weak evidence.
- Persistent memory is its own product area (Letta, Beads). Start with provenance and staleness, not retrieval.
- Do not compete on features or agent count. A small harness that can state *how often its "done" is wrong* would stand out among the projects read today.

## Sources

- https://arxiv.org/abs/2606.09863
- https://github.com/docker/docker-agent
- https://github.com/docker/docker-agent/releases
- https://docs.docker.com/ai/docker-agent/evals/
- https://github.com/harbor-framework/harbor
- https://github.com/letta-ai/letta-code
- https://github.com/gastownhall/beads
- https://github.com/microsoft/Agensh
- https://github.com/huggingface/smolagents
- https://github.com/earendil-works/pi
- https://github.com/earendil-works/pi/releases
- https://github.com/charmbracelet/crush
- https://github.com/charmbracelet/crush/releases
- Repo: `git log origin/build`, `SESSION.md`, `DECISIONS.md`, `THOUGHTS.md`, `docs/plan-format.md`, `agent/autorun.go`, `agent/director/prompt.go`, reports on `origin/ideas`
