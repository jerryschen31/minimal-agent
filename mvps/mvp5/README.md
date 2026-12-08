# mvp5: the plan engine, reference build

A frozen copy of the repo-root code at commit `260f15a` (2026-12-07), taken before the refocus
(`../../docs/plans/PLAN-refocus.md`, `../../DECISIONS.md § 2026-12-07 — Refocus`). It holds the Terraform-style plan
and auto mode: an objective file synced to a `.plan.md` by hash, plan updates (`update_plan`, re-run questions), a
journal per run with resume, Go-side task scheduling, a director that judges each task, and token/time budgets.

The root code drops that engine for a Claude-Code-style plan mode and an orchestrator LLM. Read this copy to see how
the engine worked; don't edit it.

- Separate Go module (`github.com/jerryschen31/minimal-agent/mvp5`); its `CODEMAP.md` was regenerated for the new
  module path.
- User guides for this build: `docs/plan-format.md`, `docs/objective-format.md`, `docs/auto-mode.md`.
- Design history: `../../docs/plans/PLAN-plan-mode.md`, `PLAN-plan-apply.md`, `PLAN-auto-mode.md`, and the
  `DECISIONS.md` entries up to 2026-12-03.

```sh
cd mvps/mvp5
go build -o minagent . && go vet ./... && go test ./...
./minagent -mode plan -obj examples/objective-example.md
./minagent -mode auto -plan examples/objective-example.plan.md
```
