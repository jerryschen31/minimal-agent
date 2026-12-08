# Ideas & landscape — 2026-12-07

## TL;DR

- **No new feature code.** `origin/build` is still at `260f15a` (2026-12-03). The only change since is that `master` caught up (PR #54, 12-04).
- **New finding, from reading the code:** the 12-03 re-run rule assumes tasks finish in order. Under parallel workers (roadmap step O6), a fully successful run could re-run finished tasks next time, with nothing changed. I have not run a test for it.
- **Landscape theme:** orchestrators around coding agents are crowded (Symphony, dsh-superagent, Scion, Gas City, Docker Agent). They differ most on what survives a restart and who checks finished work.
- **Your edge going into orchestrator mode** is a per-call journal plus a director. Don't give up either for parallel speed.
- **Recommendation:** write the failing parallel re-run test before O1, then do the pending live model run.

## Part 1 — Direction

**What shipped and whether it helped.** The last feature is still the plan update (plan as lockfile, re-run questions, `keep done:`). It helped the "durable and auditable" half of the thesis. The "measurable" half has not moved since the token report (11-20): no eval, no `-mode oneshot`, and no recorded live run of the update path. The `run_command` exit status is still appended at the end of the output (`tools/builtin/runcommand.go:265`), where the 12-04 report said the director's cut drops it.

**Candid view.** The next roadmap epic is orchestrator mode. Its main promise is speed through parallel tasks, and nobody has yet measured how slow or parallel your real plans are. That is a drift risk: a large piece of infrastructure ahead of evidence it is needed. As a learning goal it is still worthwhile. Just call it that.

### 1. Make the re-run rule safe for parallel finishes

**The problem.** `tasksToRun` (`agent/autorun.go`) skips a done task only if it finished after every task before it in run order. Take two independent tasks, t1 and t2, run in parallel. t2 finishes first. Both succeed. On the next run t1 is skipped, then t2 is marked "runs again after t1" because it finished earlier. Everything after t2 re-runs too. Plan mode's "Run it again?" questions use the same function.

**One possible fix.** Compare *run numbers*, not finish order: a done task is stale only if an earlier task finished in a **later run**. A cascade cut short still works, because the tasks left behind carry an older run number. Comparing start times instead is not enough: a later task can finish before an earlier one has even started.

**Who and why it differs.** Anyone re-running a parallel plan. Of the orchestrators below, none that I read describes skipping finished tasks by definition and order, so there is no design to copy.

**Learn.** Many rules that are correct in serial code quietly depend on a total order. Parallel work only gives you a partial one.

**First slice.** A table test that builds that journal by hand and expects both tasks skipped. No model needed.

**Downside.** The run-number rule changes behaviour: reordering tasks in a hand-edited plan would no longer re-run them. Check resumed runs too, since they keep the same run number.

### 2. Detect write collisions instead of preventing them

**Idea.** The roadmap says tasks touching the same files must be ordered with `depends`, with maybe a lock later. That trusts the planner. You already record file hashes around write calls. When a task finishes, check whether any path it changed was also changed by a task that overlapped it in time. If so, fail loudly and name both.

**Who.** Anyone running parallel workers in one `workDir`. Scion and Docker Agent answer this with worktrees; detection is much cheaper to build.

**Learn.** Optimistic concurrency: let work proceed, then validate, as databases do.

**First slice.** A function over journal events that returns overlapping pairs, tested on hand-written journals.

**Downside.** `run_command` writes are invisible to it (`gofmt -w`, code generators). It also reports damage after it happened. Say both in the output.

### 3. A badly behaved fake worker, and a one-page worker contract

**Idea.** Before the real child process (O4), write the contract for `run_task` on one page: what is sent, what comes back, and what the parent does when it doesn't. Then write a fake worker that exits mid-call, hangs, returns junk, reports no usage, overshoots its allowance, or writes a log line to stdout.

**Who.** You now; later anyone plugging in another worker.

**Differentiation.** Symphony publishes its orchestrator as a spec. Yours would be a spec with a test that enforces it.

**Learn.** Failure handling at a process boundary, the part of distributed systems this project hasn't touched.

**First slice.** At step O1, put the fake behind the `taskWorker` interface with two behaviours: error and hang.

**Downside.** A fake behind a Go interface misses pipe and process bugs. You still need the kill-the-child test at O4.

### 4. Ask your journals whether parallel would help

**Idea.** For a finished run, print serial time against the longest `depends` chain, using the task running times you already store.

**Who and difference.** Anyone deciding whether to turn on `maxParallel`. Concurrency settings are usually a number you guess.

**Learn.** Critical-path thinking.

**First slice.** About one function plus a line in the end-of-run report.

**Downside.** Planners tend to chain tasks, and `depends` may be incomplete, so the estimate can be wrong in both directions.

**Recommendation.** Do idea 1's test first. It takes an hour, and it decides a rule that O6 depends on. Then spend one session on the live gpt-5-mini run (exit-status fix first) and use its journal for idea 4. Start O1 after that.

## Part 2 — Landscape

Figures were read from GitHub on 2026-12-07 through a fetch-and-summarize tool. Release pages often omit the year. Six entries are new; Docker Agent and Pi were mentioned before.

**1. Symphony, OpenAI** — 28.3k stars, Apache-2.0; v0.0.3, 15 Sep ([repo](https://github.com/openai/symphony), [spec](https://github.com/openai/symphony/blob/main/SPEC.md)). It polls an issue tracker and runs a coding agent per issue in its own directory. One orchestrator keeps state in memory; there is no database, and after a restart it re-reads the tracker and dispatches again. Failures back off exponentially, capped at 5 minutes; the default limit is 10 agents. Runs can stop at a "Human Review" state. It calls itself an engineering preview for trusted environments. (Only part of the long spec was read.) *Borrow:* write the orchestrator's behaviour as a spec (idea 3). *Contrast:* your journal restores far more than re-polling does.

**2. dsh-superagent-prototype, DeepSeek** — 25.3k stars, MIT, no releases ([repo](https://github.com/deepseek-ai/dsh-superagent-prototype)). A long-running router gives each accepted ticket its own worker session and directory. After a host restart, running assignments end as "host restarted" and resume with a recovery note. There is no separate verifier, and workers run commands without approval as your OS user. Its default accept mode only *observes*: it logs what it would have taken on ([coverage](https://www.developersdigest.tech/blog/deepseek-dsh-superagent-router-worker-always-on-agent-2026)). *Borrow:* observe mode. Print what a parallel scheduler would start before letting it start anything. Also its extra slot reserved for human messages.

**3. Scion, Google** — 2.2k stars, Apache-2.0; latest release v0.4.0 (unverified: truncated page) ([repo](https://github.com/GoogleCloudPlatform/scion), [concepts](https://googlecloudplatform.github.io/scion/concepts/)). It runs existing harnesses (Claude Code, Codex and others), one container per agent. You choose the workspace mode: shared, a worktree each, a clone each, or empty. A central hub holds state and a stall detector flags hung agents. It exports OpenTelemetry. Not an officially supported Google product. *Borrow:* make the workspace mode an explicit setting, even if "shared" is your only value today. And a hung worker needs its own detection, separate from a dead one.

**4. Gas City** — 1.6k stars, MIT; v1.5.1, 24 Oct ([repo](https://github.com/gastownhall/gascity), [releases](https://github.com/gastownhall/gascity/releases)). The SDK pulled out of Gas Town. Work is a graph of small "beads" in a versioned Dolt database; ready steps fan out to agents, each gated on dependencies and review. Workers can run in tmux, subprocesses, ACP or Kubernetes. The latest release fixes Claude permission prompts so that typed text cannot approve them. *Borrow:* that bug class. When a parent drives a child, no task text or model output should ever be readable as an approval.

**5. Docker Agent (Go)** — 4.7k stars, Apache-2.0; v1.170.1, 04 Dec ([repo](https://github.com/docker/docker-agent), [releases](https://github.com/docker/docker-agent/releases)). Agent teams defined in YAML, with allow/ask permission rules and secret redaction. v1.168.0 added a durable runtime that resumes a run cut off by a crash; v1.167.0 made `git worktree add` run one at a time per repository. *Borrow:* that second fix. Anything shared by parallel workers (git, the plan lock, a package cache) needs to be listed and serialized.

**6. agentproto** — 11 stars, Apache-2.0; release 2026-12-07 ([repo](https://github.com/agentproto/ts)). Tiny, so weak evidence, but close to your design. A local daemon runs other coding CLIs in the background. When a turn ends, a gate (a shell command or a judge agent) checks it; a failed gate re-prompts up to twice, then blocks. Committing waits for a human acknowledgement by default. *Borrow:* the command gate. A deterministic `go test` check that runs before your director would cost no tokens and cannot be talked round (the 12-04 report mentions `check:` lines).

**7. mini-swe-agent** — 10.4k stars, MIT; v2.4.6, 23 Jul ([repo](https://github.com/SWE-agent/mini-swe-agent), [releases](https://github.com/SWE-agent/mini-swe-agent/releases)). About 100 lines of agent, bash as the only tool, a linear history, and swappable environments (local, Docker, Singularity, bubblewrap). It has cost and wall-clock limits and kills the process group on timeout. Its notes also warn that two `litellm` versions it could pull in were compromised. *Borrow:* the environment as a swappable part. That is the clean place for your future sandbox. The warning is a good argument for your small dependency list.

**8. Pi** — v1.8.0, 03 Dec ([releases](https://github.com/earendil-works/pi/releases)). New since the 11-30 report: support for the MCP 2026-07-28 *stateless* revision. *Borrow:* check which MCP revision your Go SDK speaks before O2 builds the parent-to-worker link on MCP, and whether a long `run_task` call still fits it.

### Takeaways

- **Restart behaviour splits the field:** re-poll and redo (Symphony), resume with a note (dsh), or a durable store (Gas City, Docker Agent). Yours is stronger on detail; keep the parent as the clear owner of state.
- **Isolation is the common answer to parallel writes.** If you stay with a shared directory, say so and detect collisions.
- **Verification is uneven:** none in dsh, review gates in Gas City, command gates in agentproto. A director plus a deterministic check would be a clear position.

## Sources

- https://github.com/openai/symphony
- https://github.com/openai/symphony/blob/main/SPEC.md
- https://github.com/deepseek-ai/dsh-superagent-prototype
- https://www.developersdigest.tech/blog/deepseek-dsh-superagent-router-worker-always-on-agent-2026
- https://github.com/GoogleCloudPlatform/scion
- https://googlecloudplatform.github.io/scion/concepts/
- https://github.com/gastownhall/gascity
- https://github.com/gastownhall/gascity/releases
- https://github.com/docker/docker-agent
- https://github.com/docker/docker-agent/releases
- https://github.com/agentproto/ts
- https://github.com/SWE-agent/mini-swe-agent
- https://github.com/SWE-agent/mini-swe-agent/releases
- https://github.com/earendil-works/pi/releases
- Repo: `git log origin/build` and `origin/master`, `agent/autorun.go`, `state/rebuild.go`, `tools/builtin/runcommand.go`, `SESSION.md` (11-20 roadmap, 12-03), `DECISIONS.md` (12-03), `THOUGHTS.md`, earlier reports on `origin/ideas`
