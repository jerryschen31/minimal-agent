# SESSION.md — mvp2 progress (last updated 2026-11-09; start with the last entry of the Session log)

Scratch handoff notes for `mvp2/` (branch `mvp2-do-myself-phase-2`). Jerry writes the code;
for the current teaching style see the first bullet below. This file is written so a **fresh session with no memory of prior
conversations** can pick up exactly where things left off — read top to bottom before doing
anything. Full transcripts of most prior sessions are in `mvp2/learn/prompts/` (latest saved:
`20261001-session-1.md`, the config loading, MCP adapter and shutdown session; before it
`20260930-session-1.md`, the MCP-SDK decision and scratch-driver session; no transcript was saved
for the 2026-09-24 session that produced the current test suite, so this file is the record of it).

## How to work in this session (interaction style — read this first)

Jerry asked explicitly that this be captured, not just the code state. This is how the last
several sessions have worked well; keep doing it this way.

- **Current style (2026-09-28): concepts, then small examples, then a skeleton.** For each slice:
  1. the high-level concepts;
  2. a few *small* examples;
  3. a skeleton with signatures and ordered `// TODO` hints.

  Jerry fills in the bodies and then shares them for review. Do **not** hand over full
  implementations: that was tried the same day and he rejected it as "huge chunks". Pure
  figure-it-out exercises were too slow. The rest of this bullet is the older style, kept for
  context.
- **Refinement (2026-10-20): build top-down.** Start each slice at the call site in the loop with the lower layers
  as stubs, and open each slice with a short diagram of where it sits in the whole flow. A tree that doesn't
  compile for a while is fine. Jerry has also been saying "write X for me" more often; when he does, write it.
- **(Previous) Teach-then-let-him-type was the default.** Explain the concept, give the smallest next
  slice (a struct shape, a method signature, an old→new translation table), then stop and
  wait for Jerry to write it and share it back for review. Don't write whole functions/files
  unless he explicitly says "fix this for me" / "do this for me" / "write these" — that's the
  exception, not the norm. It happens more often once a pattern is established (e.g. once the
  test fixture and `forEachWindow` helper existed, Jerry asked for whole test sections to be
  written directly, since the pattern to follow was already agreed) — reading whether a request
  is "teach me this" vs. "apply the established pattern" matters more than a fixed rule.
- **Verify against the actual file before reviewing anything — don't trust memory of what a
  struct/function looked like a few turns ago.** The code changes fast, often in ways not
  narrated. Use Read/Grep/Bash to check current signatures. Before claiming something compiles
  or is broken, actually run it and quote the real output:
  ```sh
  cd mvp2/learn
  go vet chat_w_history_context_session_structs.go chat_w_history_context_session_structs_test.go
  gofmt -l chat_w_history_context_session_structs.go chat_w_history_context_session_structs_test.go
  go test -race chat_w_history_context_session_structs.go chat_w_history_context_session_structs_test.go -v
  ```
  **Never `go build ./...`, `go test ./...`, or trust the IDE's whole-directory diagnostics** —
  every file in `mvp2/learn/` is a standalone `package main` snapshot that intentionally
  redeclares the same top-level names (see "Two tracks" below), so a directory-wide build/lint
  always fails with a wall of `redeclared`/phantom `unknown field`/wrong-signature errors. That's
  expected noise, not a signal — it happens on *every* edit to the test file now, including pure
  comment changes, because the IDE resolves symbols against whichever generation file it feels
  like. Only the explicit two-file (`.go` + `_test.go`) invocation above is meaningful.
- **This exact noise pattern caught a real bug once (2026-09-24) — don't let familiarity with
  it cause you to wave off every red squiggle.** A block of hand-written unit tests called
  methods that don't exist anywhere in the codebase (`ClampToMax`, `cw.Add`, `cw.Messages`,
  single-argument `NewContextWindow`) — invented names that happened to *look* like plausible
  refactors of the real API. The IDE diagnostics for that block looked identical to the routine
  cross-file noise. The only way to tell the difference was running the actual scoped `go vet` —
  which is exactly why "verify, don't assume" above is the top-billed rule, not a footnote.
- **Coverage-gap triage: sort by real-logic-vs-thin-wrapper before recommending tests for
  everything mechanically.** When asked to close out `<50%`-coverage functions, group them:
  functions with real branching logic (a `switch`, an `if/else` with distinct outcomes) are
  worth a dedicated test; thin pass-through wrappers are worth folding one assertion into an
  existing test or skipping outright if nothing else exercises them anyway. Saying "skip this
  one, it's just a wrapper" out loud, with the reason, was better received than testing
  everything uniformly.
- **A shared test fixture/helper needs periodic audits, not just a one-time introduction.**
  Code written across many turns can quietly drift from established helpers (a raw
  `&ChatContext{window: cw}` struct literal instead of `NewChatContext`, an ad-hoc per-strategy
  loop instead of `forEachWindow`) without it being obvious turn-to-turn. When Jerry asked for a
  fixture/helper-consistency pass, it turned out to double as the compile-error catch above —
  worth treating "make sure everything still uses X" as its own periodic review, not just
  something checked at the moment X is introduced.
- **For multi-call-site renames/refactors, give an old→new mapping table, not prose.** Scaled
  well for translating whole functions and for batches of test renames alike.
- **Every design recommendation comes with the honest trade-off, and where relevant, the
  concrete trigger that would flip the recommendation.** Never a bare "do X."
- **When something sounds appealing but has a subtle correctness problem, trace it through
  concretely** — don't hand-wave "that could be risky." This caught: the `RingBufferWindow`
  wraparound indexing bug (gen 5), the decomposed-`Compact` race (gen 6 design), and — this
  session — why an unconditional `WaitForCompaction()` call on `/exit` would make the user wait
  up to `ResponseTimeout` (5 min) instead of exiting promptly; the fix is cancel-then-wait, not
  wait alone (see `DECISIONS.md`).
- **`AskUserQuestion` was tried once for a real architecture fork; Jerry declined it in favor of
  free-form discussion.** Default to laying out options with trade-offs in prose and asking an
  open question at the end.
- **Update this file (and `DECISIONS.md`) continuously, right after each resolved decision or
  completed step** — not saved up for the end of a session.
- **When reviewing code Jerry wrote:** read the whole relevant function, not just a pasted
  excerpt. Check the build — actually run it, not "should compile." List correctness/
  compile-breaking bugs before style/consistency notes. Compliment genuine improvements Jerry
  makes beyond what was suggested and say so specifically.
- **Tone/format:** concise, headers and small tables over long prose, avoid unnecessary jargon
  (per `CLAUDE.md`). The `[agent]` comment prefix convention is for comments *inside code Claude
  writes*, not for chat responses or this file.

> **Ordering rule (Jerry, 2026-10-19): this file is chronological.** Everything dated lives in the
> **Session log** at the bottom, oldest first, newest last. When you add session info, **append a new
> dated `###` entry at the end of the log** (or extend the last entry if it is the same day/session).
> Never insert at the top or in the middle, and never put a dated block in the reference sections above
> the log. To catch up, read the reference sections, then the last few log entries. The same rule applies
> to `DECISIONS.md` (see its header).

## Reference

Undated, slow-changing material. Dated progress notes are in the Session log below.

### Architecture reference (gen 7 / `mvp2/learn/`, verified shape — read before touching that code)

Four types, each answering a different question:

| Type | Kind | Answers | Key methods |
|---|---|---|---|
| `ContextWindow` | interface | how are messages stored/evicted? (pure data structure) | `AddMessages`, `GetMessages`, `RemoveLast`, `Clear`, `GetSize`, `GetMaxSize` — 6 methods, nothing compaction-related |
| `OffsetWindow`/`InPlaceWindow`/`RingBufferWindow`/`LLWindow` | structs | four different storage strategies implementing `ContextWindow` | each has its own `mu sync.Mutex`, own `maxSize` |
| `ChatHistory` | interface | what was ever said? (durable, append-only, single source of truth) | `GetMessages() []ChatMessage`, `Append(msgs []ChatMessage)` — no `Clear()`, deliberately |
| `InMemoryChatHistory` | struct | in-memory `ChatHistory` impl | `mu sync.Mutex`, pointer receivers throughout |
| `ChatContext` | struct | what does the model see *right now*? (compactable cache over history) | see below |
| `ChatSession` | struct | everything needed to run one turn | `Provider`, `MsgHistory ChatHistory`, `MsgContext *ChatContext`, `SystemMsg ChatMessage`, `UserID string`, `InBuffer io.Reader`, `OutBuffer io.Writer` |

**`ChatContext`** (all load-bearing; `WaitForCompaction`/`compactWG` added 2026-09-24, everything
else unchanged since the gen-6 refactor):
```go
type ChatContext struct {
	mu                   sync.Mutex     // guards window + gen together
	window               ContextWindow  // unexported — nothing outside ChatContext may touch it directly
	gen                  int            // generation counter
	autoCompactThreshold int
	compactInProgress    atomic.Bool
	compactWG            sync.WaitGroup // tracks in-flight background (auto-triggered) compactions
}
```
Methods: pass-throughs to `window` under `c.mu` (`AddMessages`, `GetMessages`, `RemoveLast`,
`GetSize`; `GetMaxSize`/`GetWindow` deliberately skip the lock — immutable after construction);
`IsAutoCompactionNeeded() bool`; `ShouldStartCompaction() bool` / `EndCompaction()` (the
single-flight guard); `WaitForCompaction()` (blocks until `compactWG` hits zero — safe to call
even when nothing is running); `Snapshot() ContextState`; `Compact(state, summaryMsg) bool`.

**Why `Snapshot`/`Compact`/`gen` live on `ChatContext` and not `ContextWindow`, and why `window`
is unexported**: full reasoning in `DECISIONS.md` § "Data structures & type organization" — in
short, `Compact` needs "read state, check `gen`, write new state" to be one atomic operation
relative to a concurrent `AddMessages`, which only stays safe if nothing can reach the window
except through `ChatContext`'s own lock.

**`compactChatContext(ctx, cs *ChatSession, compactionType string) (ChatMessage, error)`**
(function, not a method): `defer cs.MsgContext.EndCompaction()` up top, prints "triggered...",
snapshots, summarizes via `summarizeChatContext`, builds the summary message (`Role: "user"`,
`Type: "summary"`), calls `cs.MsgContext.Compact`. Callers must call
`cs.MsgContext.ShouldStartCompaction()` themselves first — it does not guard itself. The
auto-compaction call site in `handleUserInput` wraps its `go func(){...}()` launch with
`compactWG.Add(1)` (*before* the `go` statement — see `DECISIONS.md` for why that ordering is
load-bearing, not stylistic) and `defer compactWG.Done()` inside it.

**History vs. Context — the resolved design question:** `ChatHistory` is the single source of
truth; `ChatContext` is a rebuildable cache over it (event-sourcing/CQRS pattern; parallels
`mvp1`'s `Memory`/`ContextBuilder` split). Every turn writes `cs.MsgHistory.Append(...)` first
(durable), then `cs.MsgContext.AddMessages(...)` (cache). Compaction only ever touches
`ChatContext` — the history never contains a generated summary, only what was actually said.

### Key design decisions

In `DECISIONS.md` (repo root) — see § "Data structures & type organization", § "Naming
decisions", § "Concurrency & locking", § "Compaction design", and (new 2026-09-24) the
`gracefulShutdown`/`WaitForCompaction` cancel-then-wait entry under § "Deferred / open
decisions". That file holds the full why, including decisions that changed mid-session.

Two decisions worth restating here because they're easy to forget mid-edit:
- **`fmt.Errorf` vs `fmt.Fprintln`**: only two legitimate output boundaries print directly —
  `fatal()` in `main`, and `handleUserInput` (returns `bool`, not `error`, by design). Every
  other function propagates errors by return.
- **All user-facing output goes through `cs.OutBuffer`**, never bare `fmt.Println`/`os.Stderr`
  — that's what makes it swappable for a test (and now, per the fixture, `fx.Out`).

### Open decisions / known issues

Resolved decisions live in `DECISIONS.md`. Still-open items live in `DECISIONS.md` §
"Deferred / open decisions" — that's the single list; don't duplicate items here, add them
there and link back.

One correction from the 2026-09-22 version of this file: the "not yet renamed" `History`→
`Context` naming items are now resolved — `Test_ContextCompaction_CompactingEmptyContextReturnsError`
already has the correct name, and `Test_ContextCompaction_EmptyOrWhitespaceSummaryTreatedAsFailure`'s
one stale doc-comment word ("history" → "context") was fixed 2026-09-24. `DECISIONS.md` §
"Test suite decisions" still says "not yet renamed" for these — that entry is now stale and
should be corrected next time that section is touched.

Currently open, most relevant to what's being worked on next: see the latest Session log entries — they now
supersedes what used to be listed here.

### Two tracks live under `mvp2/` — don't conflate them

1. **`mvp2/` root** (`main.go`, `agent/`, `tool/`, `config.json`) — the real agent build,
   following `mvp1`'s architecture. Last touched 2026-09-12; see the 2026-09-12 log entry. Dormant,
   not part of the current session's work.
2. **`mvp2/learn/`** — a separate, standalone sandbox of incremental one-file programs
   building up an OpenAI-compatible chat loop from scratch (no `agent/` package, no shared
   module structure — deliberately). This is where all current work happens. See "Track 2"
   below.

### Track 2 — `mvp2/learn/`

```
mvp2/learn/
  chat_simple.go                                     gen 1: chat loop, no memory
  chat_with_simple_memory.go                         gen 2: full history in a slice
  chat_with_sliding_context_window_memory.go         gen 3: fixed-size sliding window
  chat_w_diff_context_window_mgmt_strategies.go      gen 4: pluggable ContextWindow interface
  chat_w_memory_compaction.go                        gen 5: summarize + compact (superseded reference)
  chat_w_memory_compaction_refactor.go               gen 6: history/context split (superseded reference)
  chat_w_history_context_session_structs.go          gen 7, CURRENT: gen 6 continued, now with a full test suite (see the 2026-09-24 log entry)
  chat_w_history_context_session_structs_test.go     the test suite itself
```

Each file is a standalone `package main` snapshot of one learning stage — see "How to work in
this session" above for why `go build ./...`/`go test ./...` in this directory is expected to
fail, and why that's not a real signal.

#### History: gens 5 and 6 (superseded references)

Both untouched, both still build/vet clean standalone. `chat_w_memory_compaction.go` (gen 5) is
the pre-refactor design where `ContextWindow` bundled `Snapshot`/`Compact`/`Clear`/`gen` directly
into each of the four window types. `chat_w_memory_compaction_refactor.go` (gen 6) is the
history/context split with those moved onto `ChatContext` — gen 7 is a direct continuation of
gen 6, not a further architectural change. If gen 7 ever needs cross-checking against
known-correct prior behavior, either is the reference.

**Durable concepts covered while building gens 1–6** (Go fundamentals, still true, don't
re-teach unless Jerry asks): `sync/atomic` and CAS; the `map[K]struct{}` hash-set idiom; "missing
field = zero value" in Go; `strings.Cut`/`Fields`/`TrimSpace`; `continue` inside a `switch`
targets the enclosing `for`; interface-typed struct fields declared as the interface directly,
never `*Interface`; `sync.Mutex`/`atomic.*` fields make a struct unsafe to copy — always
constructors returning `*T`; `append(nil, x...)` vs `make`+`copy` (`nil` vs non-nil empty slice);
the `Config`-pre-filled-then-`json.Unmarshal` defaults pattern.

**New this session (gen 7, Go testing-specific — Jerry is newer to this than to core Go)**:
`t.Fatalf` (stop immediately) vs. `t.Errorf` (record and continue); `t.Helper()` so a failure
inside a fixture/assertion helper blames the caller's line, not the helper's; `t.Run` for
subtests (`TestX/ring-buffer` naming); table-driven tests for per-type-different expected
behavior (see `Test_Unit_RemoveLast_MoreThanAvailable_PerType` in the test file — a real example
of "don't force a shared assertion when the documented behavior actually differs by type");
`httptest.NewServer` for testing an HTTP client without a real network (and the specific trick of
`srv.Close()` *before* use to deterministically force a connection-refused error, rather than
guessing at an unused port); `b.N`/`b.ResetTimer()` for benchmarks, and why several of this
session's benchmarks pre-fill the window to capacity before resetting the timer (measuring
realistic steady-state cost, not empty-window growth); `sync.WaitGroup.Add`/`Done`/`Wait`, and
specifically why `Add(1)` must happen in the launching goroutine *before* the `go` statement,
never inside the spawned goroutine (a real race otherwise — see `DECISIONS.md`).

Full narrative history of the gen 1–6 work is preserved in `mvp2/learn/prompts/` transcripts.

## Session log (chronological — oldest first; APPEND new entries at the end)

### 2026-09-12 — Track 1: `mvp2/` root agent build (last touched this day, now superseded by the root build)

```
mvp2/
  main.go          flag parsing, Config struct, defaults, fatal(), signal handling, stub run()
  config.json      anthropic + fs MCP server + requires_approval
  tool/builtin.go  Grep tool — DOES NOT COMPILE YET (see below)
  go.mod           module github.com/jerryschen31/minagent
```

`go build ./...` currently fails. Nothing else is written: no `agent/` package, no
`tool/tool.go`, no `llm/`, `memory/`, `harness/`, `hooks/`. Not touched since 2026-09-12 — all
work since then (including this whole session) has been in Track 2 (`mvp2/learn/`).

#### Concepts covered (don't re-teach unless asked)
- **`fatal()` vs `defer`**: `os.Exit` skips defers. Hence the `main` → `run() error` split —
  `fatal()` only ever called from `main`, all cleanup on `defer` inside `run`.
- **`signal.NotifyContext`**: turns Ctrl-C/SIGTERM into context cancellation. `stop()` cancels
  the ctx *and* restores the signals' prior disposition. Second signal is swallowed unless
  `stop()` is called early. `os.Kill`/SIGKILL can't be caught.
- **Cancellation is cooperative**: `time.Sleep` ignores ctx; anything blocking must take a ctx
  or be raced against `ctx.Done()` in a `select`.

#### Decisions made
- **`requires_approval`** (renamed from `mvp1`'s `approve`) = tools that need a human `[y/N]`.
  A *restriction* list, not an allowlist.
- **MCP tool names are prefixed** `<server>_<tool>` — approval entries must be
  `fs_write_file`, `fs_edit_file`, `fs_move_file`, `fs_create_directory`.
- **Grep is a Go-native `tool.Func`, not an MCP server** — no official MCP server does content
  search; pure Go = zero deps, cross-platform.
- **Simplified Grep over the hardened version** — the NUL-byte binary check is the guard that
  actually matters (measured 24KB vs 2.99MB output on this repo, 124×); skip-list/streaming
  reads deferred until they bite.

#### Open items
1. **`tool/builtin.go` won't compile**: L29 struct-tag comma syntax, L82 missing trailing
   comma, missing import of the `agent` package.
2. **Grep schema bug**: `"required"` is nested *inside* `"properties"` — move it out.
3. Missing prerequisites for Grep: `agent` package (`agent.Tool`), `tool/tool.go` (`Func`,
   `Args`, `Truncate`), `confine` + `resolveExisting`, `const maxOutput = 16 << 10`. Port from
   `mvp1 tool/tool.go` and `tool/builtin.go:152`.
4. **`api_key_name` vs `api_key_env`** — struct tag and `config.json` disagree; pick one.
   (This is the dormant Track 1 `mvp2/config.json`. In `mvp2/learn/`, config keys are now
   camelCase, e.g. `apiKeyName`; see DECISIONS.md § "Config file loading".)
5. **`config.json` is currently mandatory** — confirm that's intended (mvp1 treats it as
   optional).
6. **Stub `run()` ignores `ctx`** — wrap the sleep in a `select` against `ctx.Done()`.
7. `gofmt -w` needed — mixed tabs/spaces in `tool/builtin.go`.

#### Next phase (Jerry's stated plan, when this track resumes)
Tests and simple evals before building out the loop. `run(ctx, cfg) error` is the seam:
testable with `context.WithCancel`, no model needed. `mvp1` drives its loop with a scripted
fake LLM (`go test ./agent -run TestReActLoop`) — same approach here.

### 2026-09-24 — gen 7: test suite built out and passing

Working file: **`mvp2/learn/chat_w_history_context_session_structs.go`** (gen 7 — a fresh copy
of gen 6, `chat_w_memory_compaction_refactor.go`, made 2026-09-24 to continue work; gen 6 is
kept untouched as a last-known-good reference, same pattern as gen 5 before it). Test file:
**`mvp2/learn/chat_w_history_context_session_structs_test.go`**.

**Milestone reached 2026-09-24: the test suite is built out and passing.** Every section of the
original test-case outline now has real assertions (not `t.Skip` stubs) — chat request
mechanics, chat history mechanics, context window mechanics (across all four window types via
`forEachWindow`), context compaction (including concurrency edge cases), request/response wire
shape (`httptest`-based, real HTTP round trips), window-type unit tests, and 6 benchmarks. All
verified passing under `go test -race`. Statement coverage moved from 66.4% to **83.5%** over the
course of the session (verified via `go test -cover`, snapshots in `mvp2/learn/target/`).

**Production code changes made alongside the tests** (not just test-only work):
- Fixed 5 `fmt.Fprintln` calls with a redundant trailing `\n` (vet-caught, was blocking
  `go test` entirely without `-vet=off`).
- Added `gracefulShutdown(cancel context.CancelFunc, chatSession *ChatSession)` and a
  `compactWG sync.WaitGroup` + `WaitForCompaction()` on `ChatContext`, so `/exit` (or stdin EOF)
  now cancels any in-flight background compaction and waits for it to actually unwind, instead
  of either abandoning it silently or blocking for up to `ResponseTimeout`. See `DECISIONS.md`
  § "Background-goroutine output..." — related but distinct from this — and the new entry on
  `gracefulShutdown` for the cancel-then-wait reasoning.
- `ChatMessage` gained a `Type string` field (e.g. `"summary"`, `"user"`) — not yet fully
  designed (see `DECISIONS.md` § "Wire format / JSON tags"), but already in active use by
  compaction to mark summary messages, and by several tests to identify them.

**Coverage gaps remaining, deliberately not closed this session** (Jerry's call, explicit):
`runLoop`, `runAgent`, `gracefulShutdown`, `fatal`, `main` are all still 0% — Jerry flagged
these as "high-level/systems functions I may modify or refactor a bit in the next iteration,"
so testing them now would likely be wasted work. Also still 0%, lower priority (Tier 3 from the
coverage review, optional): `getDefaultConfig` (pure data, no branching), `setupChatSession`
(near-duplicate pass-through of the already-100%-covered `NewChatSession`), and `GetWindow` on
`ChatContext` (trivial getter, never called by anything).

The test-suite build-out (previously tracked as sections C/D) is **done**.

### 2026-09-25 — gen 8: tool calling + MCP begins; start-here items

> **Active work moved to gen 8 on 2026-09-25:**
> `mvp2/learn/chat_w_history_context_session_mcp_tools.go` + `..._mcp_tools_test.go` (tool
> calling + MCP). Its status is under "Next up" → "In progress". The gen 7 description in the 2026-09-24 entry above is
> still accurate for everything gen 8 inherited (windows, compaction, tests).

**Start here next session (added 2026-09-25) — remind Jerry at the top of the session:**

- **Make the chat writer lockable.** `cs.OutBuffer` is written from both the main loop and the
  auto-compaction goroutine, which is a data race on a `bytes.Buffer`. Jerry to write it: a small
  type wrapping an `io.Writer` + `sync.Mutex`, wrapped once in `NewChatSession`. Downsides: only
  single `Write`s are atomic (multi-line output can still interleave), `debugChatContext` uses
  `fmt.Println` and bypasses it, and `printConfig` writes to `cfg.OutBuffer` rather than the
  session writer. Add a `-race` test where a slow fake provider makes auto-compaction overlap a
  second `handleUserInput`. Ties into the goroutine-output item under § "Deferred / open decisions".
- ~~Package doesn't compile~~ and ~~stale-context bug after slash commands~~: both resolved
  2026-09-25. Full suite passes under `-race`. Slash commands no longer send trailing text as a
  prompt; see DECISIONS.md § "Slash commands — text after the command".

1. **Refactor `runLoop`/`runAgent`/`gracefulShutdown`/`main`** — Jerry's own next-iteration plan,
   not yet started. These are the last 0%-coverage functions, left untested on purpose because
   they're expected to change shape. No design decided yet for what the refactor looks like;
   revisit this file's "Current state" note above once that starts.
2. **Decide the still-open `DECISIONS.md` items relevant to the code as it stands** — most
   pressing is probably the background-goroutine-output-racing-the-prompt fix (§ "Deferred /
   open decisions": buffered channel, drained by `runLoop`), since it's the kind of thing that'd
   naturally get touched by the runLoop refactor above anyway — worth deciding together rather
   than sequentially.
3. **Optional coverage cleanup** (Tier 3, low priority): `getDefaultConfig`, `setupChatSession`,
   `GetWindow` — only worth it if Jerry wants a "no untested branch, period" bar rather than a
   pragmatic one. Not blocking anything.
4. Anything from `DECISIONS.md` § "Deferred / open decisions" not already covered above
   (`RemoveLast`-on-`ChatHistory` undo semantics, summary-of-summaries handling, extracting the
   window types into a package) — none have a concrete trigger that's fired yet.

### 2026-09-29 — tool calling: `Tool`, registry, ReAct loop drafted

**(2026-09-29). In progress: tool calling + MCP, in
`mvp2/learn/chat_w_history_context_session_mcp_tools.go` (gen 8, a copy of gen 7) and
`chat_w_history_context_session_mcp_tools_test.go`.**

**Where things stand:** step 1 is built end to end. `Tool`, `read_file`, the `ToolRegistry`,
`runToolCall` (with panic recovery) and a first-draft ReAct loop (`reActLoop`) all exist, and
Jerry tried the loop by hand against a real model ("works decently well"). **Next session:**
Jerry does a small cleanup pass, then focuses on the ReAct-loop tests (list under 1d-iii below).
Slice 1d-iv (window integrity) follows the tests. Design reasoning for everything below is in
DECISIONS.md § "Tool registry, tool calls and the ReAct loop".

- **Design and build order:** DECISIONS.md § "Tools & MCP" and § "MCP protocol version:
  modern-only → dual-era".
  1. `Tool` + ReAct loop + `read_file`
  2. registry + `cfg.Tools`
  3. MCP over stdio via the **official Go SDK** (it does the modern probe and the legacy
     fallback itself; we write the `Tool` adapter, config wiring, lifecycle and restart. The old
     3a/3b split no longer applies.)
  4. `/mcp-add`, `/mcp-remove`, `/mcp-list`
  5. HTTP transport + OAuth
- **Verified state (2026-09-29):** `go vet` clean, `gofmt -l` clean, full suite passes under
  `go test -race` (the two-file invocation). The existing `handleUserInput` tests now run through
  `reActLoop` on the no-tool-call path (unscripted `fakeProvider`); **no test yet drives a
  scripted tool-call sequence.**
- **Uncommitted:** gen 8 files and this SESSION.md are modified but not committed. Ask Jerry
  before committing.

**Step 1 is split into slices 1a–1d:**

- **1a: wire types. DONE.**
  - `ToolCall{ID, Type, Function ToolCallFunc{Name, Arguments string}}`: `Arguments` is a JSON
    string holding JSON, as on the wire.
  - `ToolDef{Type, Function ToolDefFunc{Name, Desc, Params json.RawMessage}}`: Jerry's name,
    instead of "ToolSpec".
  - `ChatMessage` gained `ToolCalls` (`tool_calls,omitempty`) and `ToolCallID`
    (`tool_call_id,omitempty`); `ChatRequest.Tools` (`tools,omitempty`).
  - Side effect: `ChatMessage` can no longer be compared with `==`, because it now has a slice
    field. Six test comparisons were switched to `.ID`.
- **1b: `Tool` interface + `read_file`. DONE.**
  - `Tool{ GetToolDefinition() ToolDef; CallTool(ctx, args json.RawMessage) (string, error) }`
    (Jerry's names).
  - `NewToolDef` fills `Type: "function"` and turns empty params into
    `{"type":"object","properties":{}}`.
  - `ReadFileTool` is an empty struct with value receivers and `var _ Tool = ReadFileTool{}`.
    - `CallTool`: `os.Open` + `io.LimitReader(max+1)`, a NUL-byte binary check, and a
      truncation note over `ReadFileMaxBytes` (64 KB). Empty path and bad JSON are errors.
    - Claude rewrote `CallTool` at Jerry's request ("file-stream details aren't core").
  - Tests: section "Built-in tools: read_file", 4 tests: small, exactly 64 KB, over 64 KB, and
    a table of 5 failure cases.
  - **Known gap:** it can read any path. Restricting paths is for hooks/approval later.
- **1c: `Provider.Chat(ctx, msgs, tools []ToolDef) (ChatMessage, error)`. DONE.**
  - The request carries `Tools`.
  - `summarizeChatContext` and `handleUserInput` pass `nil`: no behavior change, which the
    unchanged suite proves.
  - `handleUserInput` builds `responseMsg` from the returned message, so `ToolCalls` are kept.
  - `fakeProvider.Chat` wraps `Reply` into an assistant `ChatMessage`, so the 33
    `fx.Provider.Reply = ...` lines are untouched.
- **1d: the ReAct loop. IN PROGRESS: code drafted and tried by hand; tests not yet written.**
  Split into sub-slices:
  - **1d-i: tool registry + `runToolCall`. DONE** (tested except `runToolCall`'s non-panic paths).
    - `ToolRegistry{mu RWMutex, tools map[string]toolEntry, tooldefs []ToolDef}` with
      `toolEntry{tool, def}`. `NewToolRegistry([]Tool)`, `Register` (errors on nil, empty name,
      duplicate), `Remove`, `Lookup` (returns `Tool`), `GetToolDefs` (cached, name-sorted,
      copy-on-write). 13 tests in section "Tool registry", incl. a `-race` test and a
      copy-on-write test.
    - `ChatSession` gained `Tools *ToolRegistry`; `NewChatSession(provider, history, context,
      tools, cfg)` and `setupChatSession` take it; `setupToolRegistry(cfg)` builds it in
      `runAgent` step 4. **It hardcodes `ReadFileTool{}`; `cfg.Tools` is not consulted yet**
      (the remainder of build-order step 2). The test fixture has a `Tools` field, starting empty.
    - `runToolCall(ctx, cs, call) ChatMessage` never returns an error: unknown tool, non-object
      args (`""` becomes `{}`), tool error and tool panic are all `role:"tool"` messages with an
      `error: ...` `Content` and `ToolCallID = call.ID`. `callToolSafely` wraps `CallTool` with
      `recover()`. 1 test (`Test_RunToolCall_ToolPanics_RecoveredAsErrorMessage`, two subtests).
    - `createChatMessage(role, msgType, content, toolCallID, toolCalls)` builds every message the
      loop makes. Pitfall: four positional `string` params can be swapped silently; a narrower
      `newToolMessage(toolCallID, content)` was suggested and not taken.
  - **1d-ii: scripted `fakeProvider`. DONE.** `Script []ChatMessage` plays back one reply per
    `Chat` call; running past the end is an error (a loop that over-calls fails loudly); unscripted
    still returns `Reply`. `ToolDefs [][]ToolDef` records each call's tools. Builders
    `assistantText(...)` and `assistantToolCall(id, name, args)`. 2 self-tests.
  - **1d-iii: `reActLoop`. DRAFT, WORKS BY HAND, UNTESTED.**
    - `reActLoop(ctx, cs, priorMsgs, initialMsg) ([]ChatMessage, error)` keeps one local `turn`
      slice (user msg, assistant, tool results, ..., final assistant). Each step sends
      `system + prior context + turn` with `cs.Tools.GetToolDefs()`. It does not touch history or
      context.
    - `handleUserInput` builds `userMsg`, calls the loop, and on success appends the whole turn
      to `MsgHistory` and `MsgContext` in one batch, then runs the auto-compaction check. On
      error it prints and persists nothing. Limit is `MaxReActSteps = 10`; exceeding it returns
      `ErrMaxSteps` (sentinel, wrapped with `%w`; check with `errors.Is`).
    - **Tests to write (Jerry's focus next):** one tool round (request 2 must contain the
      assistant `tool_calls` message then the matching `tool` message); unknown tool continues
      with an error observation; two tool calls in one reply, results in order; a `Chat`
      failure persists nothing; the step limit (script longer than `MaxReActSteps`, expect
      `errors.Is(err, ErrMaxSteps)`, nothing persisted); a cancelled `ctx`; `Tools` def list
      reaches the provider (`Provider.ToolDefs`).
    - **Cleanup Jerry planned:** the empty `[PLAN]` comment block at the top of `reActLoop`; the
      `Chat` error is printed in both `reActLoop` (`error:`) and `handleUserInput`
      (`[error] ReAct loop error:`), so pick one (the caller is the output boundary); print the
      final answer from `turnMsgs[len(turnMsgs)-1].Content` (currently the loop prints the whole
      `response` struct with `%s`, which is a debug view; `json.MarshalIndent` was suggested).
  - **1d-iv: window / compaction integrity. NOT STARTED.** The context window trims by message
    count, so it can cut between an assistant tool call and its results; providers reject that.
    Worse, `MaxContextWindow = 10` gives a window of 8, and a turn with two tool rounds is
    already 6 messages, so a longer turn overflows the window and trimming can drop the user
    message and leave orphaned tool results. Compaction has the same exposure. See the CLAUDE.md
    invariant and mvp1's `harness.Window` (widens backwards to a user turn). Until then, keep
    loop tests short or use a larger window in the fixture.
  - **Optional extra, offered and not yet done:** an `httptest` test where the server returns
    the SF-weather `tool_calls` JSON; assert that the request body had `"tools"` and that the
    reply decoded one `ToolCall`.
- **Open questions for later steps:**
  - Does `/mcp-add` persist to config, or last only this session?
  - ~~Hand-rolled stdio JSON-RPC, or the Go SDK?~~ Resolved 2026-09-30: official SDK. See
    DECISIONS.md § "MCP client: official Go SDK, not hand-rolled; restart with idempotency
    rules". Step 3 is now: add the dependency, `connectMCP` + `ListTools`, `mcpTool` adapter,
    restart logic (the old slices A, B and E are gone).
  - **Still need a real modern-protocol server** to test against (fake stdio server in tests
    until then).
- **PENDING REQUEST — separate session, Jerry will ask for it:** teach the hand-rolled MCP
  client from `mvp1/tool/mcp.go` in about 20 to 30 minutes. Cover: the pending-map pattern
  (`id → chan`), the reader goroutine, the write mutex, process lifecycle (pipes, `WaitDelay`,
  closing stdin), how the version handshake works (`server/discover` vs `initialize`), and why
  the stateless 2026-07-28 revision is better. Optional: do one handshake by hand by piping raw
  JSON into a real server. Don't start this unprompted. This is a teaching-only session, and
  no code gets added to `mvp2/`.
  - Still need a real modern-protocol server to test against. Until then, use a fake stdio
    server in Go tests.
- **Things Jerry asked about this session (already taught; don't re-teach unless asked):**
  - why tool calls use dedicated fields, not `Content`;
  - why `ToolCalls` is a slice and `ToolCallID` is a single ID;
  - what `ToolDef` is for (you → model menu) vs `ToolCall` (model → you);
  - `var _ Iface = T{}` compile-time checks (when they're worth it);
  - value vs pointer receivers (empty `ReadFileTool` → value; the MCP wrapper will need a
    pointer);
  - passing `nil` tools (idiomatic; `omitempty` drops the key);
  - `server/discover` vs legacy `initialize`, and the dual-era matrix.
  - (2026-09-28/29) why the tool list is sorted (providers cache an exact prompt prefix; Go map
    order is random) and why the sort happens on register, not per request;
  - `sync.RWMutex` vs `sync.Mutex`, and not taking a write lock while holding a read lock;
  - copy-on-write: why returning the cached slice uncopied is safe;
  - variadic vs slice parameter; struct vs pointer for types with a mutex (`copylocks`); why
    `ChatHistory` is an interface holding a pointer;
  - typed nil in an interface (taught, then deliberately not handled in `Register`);
  - `recover()`: only in a deferred function, same goroutine; named returns let it set `err`;
  - sentinel errors: `errors.New`, `errors.Is`, wrapping with `%w`;
  - `toolCallID` on a `tool` message vs `ToolCalls[i].ID` on the assistant message;
  - how Ctrl+C reaches the loop (`signal.NotifyContext` in `main`, ctx passed down), and why
    `reActLoop` needs no `WithCancel` of its own.

### 2026-09-30 — MCP: official Go SDK decision, scratch driver

**(2026-09-30):**

- **State:** `mvp2/learn/mcp_scratch.go` is a standalone driver (run alone: `go run
  mcp_scratch.go`; it has its own `main`, so never build it with the other `package main`
  files). It has `mcpServer{name, session}`, `connectMCP(ctx, name, command, args...)`,
  `(*mcpServer).Close()`, and a `main` that connects to the filesystem server, prints `ListTools`
  as JSON, then calls `list_directory` on `/tmp`. **Jerry confirmed it works end to end.** It is
  throwaway; the real code goes into `chat_w_history_context_session_mcp_tools.go` next.
- **Dependency:** `go get github.com/modelcontextprotocol/go-sdk@v1.8.0` was run in `mvp2/`
  (module `github.com/jerryschen31/minagent`; `mvp2/go.mod` and `go.sum` are untracked, so ask
  before committing). Gotcha hit: a plain `go get <module>` before any code imports it leaves
  `go.sum` incomplete; run `go get github.com/modelcontextprotocol/go-sdk/mcp@v1.8.0` (or `go
  mod tidy`) after the first import.
- **Decided today (DECISIONS.md § "MCP client: official Go SDK..."):** official SDK instead of
  hand-rolling, plus restart-with-idempotency rules.
- **Facts verified today (don't re-derive):**
  - `@modelcontextprotocol/server-filesystem` (2026.8.31) is a **legacy-era** server: it answers
    `server/discover` with `-32601 Method not found`, and the SDK falls back to `initialize`
    (negotiated `2025-11-25`) by itself. So the modern path still needs a fake server to test.
  - The SDK advertises the `roots` capability by default. The server then sends a `roots/list`
    request back to the client and the SDK answers with an empty list (the server falls back to
    the directories in its args). This is the server→client request direction, which mvp1's
    hand-rolled client ignored.
  - Annotations on its tools: all read/list/search tools are `readOnlyHint: true`;
    `write_file` and `create_directory` are `idempotentHint: true`; **`edit_file` and `move_file`
    are `idempotentHint: false`** (these are the ones the no-retry rule applies to).
    `ToolAnnotations` is a **pointer and can be nil** (nil means "no hints, not safe to retry").
  - `mcp.LoggingTransport{Transport, Writer}` wraps any transport and prints every JSON-RPC
    message; very useful for seeing the wire format.
  - Use `exec.Command` (not `CommandContext`): the SDK's transport closes stdin, waits 5 s, then
    SIGTERMs. `session.Close()` is what stops the process. `cmd.Stderr = os.Stderr` is needed to
    see why a server fails to start.
  - `Implementation{Name, Version}` is the **client's** identity; the `name` argument of
    `connectMCP` is the **server's label**, which becomes the tool-name prefix (`<label>_<tool>`).
- **Next session (Jerry writes the code; use the concepts → examples → skeleton style):**
  1. Move `mcpServer` and `connectMCP` into `chat_w_history_context_session_mcp_tools.go`. Make
     `mcpServer` hold a `func() mcp.Transport` factory (a closed transport can't be reused, and
     HTTP has no process to respawn) instead of command + args.
  2. `mcpTool` implementing `Tool`: `GetToolDefinition()` via `NewToolDef(<label>_<name>,
     description, schema)` (marshal `InputSchema`, which is an `any`, to `json.RawMessage`), and
     `CallTool` via `session.CallTool`, flattening `Content` text blocks, returning an error when
     `IsError`, and truncating large output. Needs a **pointer receiver**.
  3. `ListTools` via `session.Tools(ctx, nil)` (the paging iterator) in an `mcpServer` method that
     returns `[]Tool`.
  4. (2026-10-01) `MCPServers` is `map[string]MCPServerConfig` (key = label); transport is
     inferred per server; `"type": "sse"` (deprecated HTTP+SSE) is skipped with a warning. See
     DECISIONS.md § "MCP server transport". `subscriptions/listen` is a later slice.
     Add `MCPServers` to `Config` and wire it into `setupToolRegistry`; close sessions in
     `gracefulShutdown`/`runAgent` (a leaked `npx` process is the failure to avoid).
  5. Restart + idempotency rules (DECISIONS.md), with a way to simulate a crash in a test.
  6. Tests with a fake stdio server (a Go helper process) that can also act as a modern server;
     real-server test opt-in via an env var, as in mvp1 (`MCP_E2E=1`).
  Per-call timeouts go on individual calls; connecting gets its own longer timeout (cold `npx`
  downloads are slow). Don't wrap the whole program in one timeout.
- **Taught today (don't re-teach unless asked):** what `npx -y <pkg>` does (npm registry, not
  GitHub; the cache in `~/.npm/_npx`); how JS builds work (no compile/link, optional
  `tsc`/bundlers, package vs standalone binary, publishing); `slice...` unpacking into variadic
  args; `context` cancel functions (`cancel`, `stop` are returned by the package, called with
  `defer`; Ctrl+C cancels the contexts, it doesn't call them); whether surface-level JS is enough
  for platform/infra roles (yes, with caveats).
- **Still pending, separate session, only when Jerry asks:** the hand-rolled-client teaching
  session from `mvp1/tool/mcp.go` (see the PENDING REQUEST entry under "Open questions").

### 2026-10-01 — MCP over stdio end to end, config loading, shutdown

**(2026-10-01): MCP tools now work end to end for local (stdio) servers. The 2026-09-30
entry above is background; where they disagree, this one wins.**

**Verified at the end of the session:** `go vet`, `gofmt -l` and `go test -race` (the scoped
two-file command) all pass. Real-server check: a throwaway test (not saved in the repo) ran
`connectLocalMCP` → `getMCPTools` → `mcpTool.CallTool` against the real filesystem server; 14
tools listed and calls worked. **Uncommitted:** all of this, plus `mvp2/go.mod`/`go.sum`
(untracked). Ask Jerry before committing.

**What we did today** (design reasoning is in DECISIONS.md; the code is Jerry's unless noted):
- **Config loading.** `setDefaultConfig(filename) (Config, error)` (Claude wrote it): starts from
  `getDefaultConfig()`, overlays the JSON file, error on missing file or bad JSON, one stdout
  warning per unrecognized top-level key. Config keys are now **camelCase** (`userId`,
  `baseUrl`, `apiKeyName`, `systemPrompt`, `chatStoreType`, `mcpServers`); `InBuffer`/`OutBuffer`
  are `json:"-"`. `Config.Tools []string` became `BuiltinTools []string` (`builtinTools`) plus
  `McpServers map[string]McpServerConfig` (key = server label). § "Config file loading".
- **`McpServerConfig` + `transportType()`** (Jerry's struct; Claude wrote the function and its
  18-row table test): `command` → stdio, `url` → http, `"type": "sse"` recognized so it can be
  skipped with a warning; errors for both/neither of command/url, unknown or contradicting
  `type`, and inapplicable fields (`headers` on stdio, `env`/`args` on http). Jerry moved the
  kind strings into local variables in the function. § "MCP server transport".
- **Spec check (2026-07-28):** two transports only, stdio and Streamable HTTP; JSON reply,
  request-scoped SSE reply and `subscriptions/listen` are response modes of Streamable HTTP, not
  separate transports. HTTP+SSE is deprecated: **not supported, warn and skip.** Every client
  message is a POST in this revision (GET stream, DELETE and sessions are gone).
- **`mcpTool`** (§ "`mcpTool`: the adapter"): struct, `newMCPTool` (Claude wrote it plus 4
  tests), `GetToolDefinition`, `CallTool`, `flattenMCPResult` (Claude wrote it plus 3 tests).
  Also `getMCPTools`, `setupMCPTools`, `setupMCPServers`, and `connectLocalMCP` (new signature
  takes the config).
- **Shutdown restructure** (§ "Shutdown: one `Agent` object"): `Agent` struct, cancellable context
  and `defer gracefulShutdown(cancel, &agent)` at the top of `runAgent`, `ctx.Err()` check before
  `runLoop`, `main` exits cleanly on `context.Canceled`. Claude found and Jerry fixed a nil
  dereference in `gracefulShutdown` (nil `agent.session` on early return).
- **Tooling.** `/brief` skill at `~/.claude/skills/brief/SKILL.md` (user-level; answers one
  question briefly; the repo's CLAUDE.md rules still apply to everything else).
- **Working notes.** When the file doesn't compile, verify new code on a patched copy through
  `go vet -overlay=...` with a JSON overlay in the scratchpad, never by editing Jerry's file.
  Jerry asked Claude to write the tedious, low-design functions (`transportType`,
  `flattenMCPResult`, `newMCPTool`'s `safeToRetry`) and types the design-heavy ones himself;
  keep that split. `mcp__ide__getDiagnostics` shows the IDE's real diagnostics, and the
  whole-directory "redeclared" errors are still just noise. An "unreachable code" warning was a
  side effect of a syntax error elsewhere in the file.

**To do next, most important first** (small fixes and improvements Claude flagged; when one
resolves into a decision, move it to DECISIONS.md):

1. **`setupMCPServers` throws away connected servers on the first failure** (`return nil, err`):
   they leak, and one bad server disables all MCP. Decided behavior: connection failures **warn
   and skip**; a `type: "sse"` server warns with the deprecation message; `http` is not built yet,
   so warn and skip too (**update 2026-10-02: `http` is now built**, so only the "warn and skip on connection failure" part is still open); config *shape* errors (from `transportType`) stay errors. Today
   `runAgent` only prints the error and continues, so decide whether a shape error should be
   fatal there.
2. **`config.Env` is parsed but never applied** in `connectLocalMCP`. Use `cmd.Env =
   append(os.Environ(), "K=V", ...)`; a plain `cmd.Env = ...` drops `PATH`.
3. **No timeouts** on connecting (longer, cold `npx` is slow), on listing, or on `CallTool`; a hung
   server hangs startup or a whole turn until Ctrl+C. Per-call timeouts, not one global one.
4. **Wire the config file.** (**Done by 2026-10-02**: `runAgent` calls `setDefaultConfig("config.default.json")`; the unrecognized-field warnings remain.) Originally: `main` called `getDefaultConfig()`, so `McpServers` was empty. `config.default.json` doesn't parse:
   trailing commas on lines 15, 16 and 18, and `"subagents": "true"` is a string. Its keys
   `maxSteps`, `workDir`, `memory`, `contextWindow`, `subagents` have no `Config` field and will
   warn. (It currently points the fs server at `/tmp`.)
5. **`runLoop` blocks in `stdin.ReadString` and ignores `ctx`,** so Ctrl+C at the prompt does
   nothing until Enter (then the turn fails with "context canceled"). Read stdin in a goroutine
   and `select` on `ctx.Done()`.
6. **Move the `ctx.Err()` check above the welcome message** in `runAgent` (offered, not done).
7. **`gracefulShutdown` nits:** the loop variable `mcp` shadows the imported package; `Close()`
   errors are ignored (print them); the `len(...) > 0` guard is redundant; `agent.toolRegistry`
   is never assigned and `agent.mcpTools` is commented out. A one-line test, `gracefulShutdown(
   cancel, &Agent{})` must not panic, would have caught the nil bug.
8. **`getMCPTools` / `setupMCPTools` / `CallTool` cleanups:** `getMCPTools` always returns a nil
   error, so the error path in `setupMCPTools` is dead (and a dead server just yields no tools
   plus a stderr line); warnings use both `os.Stderr` and `fmt.Printf`, but the repo rule is
   everything through `OutBuffer` (pass a writer in); the parameter `mcpServer *mcpServer`
   shadows its type; `CallTool`'s error is `"CallTool error: %w"` and should name the server.
9. **Model-facing tool names:** sanitize invalid characters and cap the length (OpenAI-style APIs
   allow roughly letters, digits, `_`, `-`, up to 64 characters; verify against the provider). A
   collision (`a_b` + `c` vs `a` + `b_c`) makes `NewToolRegistry` fail and the agent exit, so
   register one tool at a time and warn on a duplicate.
10. **`mcpServer` growth (slices 4 and 5 of the build order):** a `func() mcp.Transport` factory
    (a closed transport can't be reused), a mutex around `session` plus `reconnect()`, the
    optional `server.call(...)` seam, the restart and idempotency rule from DECISIONS.md, and
    `LoggingTransport` should not be always-on.
11. **Later slices:** ~~Streamable HTTP transport~~ (done 2026-10-02), OAuth (`OAuthHandler` on `StreamableClientTransport` is the hook), `${VAR}` expansion in
    `headers`/`env` values, nested unknown-key warnings in `setDefaultConfig` (a typo like `arg`
    inside a server entry is silently dropped), a per-server `tools` allowlist, and
    `subscriptions/listen` (its own slice; see DECISIONS.md).
12. **Tests still missing:** `setupMCPServers`, `getMCPTools` and `CallTool` (need a fake stdio
    server; real-server test opt-in via `MCP_E2E=1`, as in mvp1). The throwaway end-to-end test
    from this session was in the scratchpad and is gone; recreate it as that gated test. Also the
    `ReAct`-loop tests and slice 1d-iv from the 2026-09-29 block are still open.
13. **Still unanswered by Jerry:** the default for `BuiltinTools` (the code has `["ReadFile"]` in
    `getDefaultConfig`), and whether the `server.call` seam goes in now.

### 2026-10-02 — remote (Streamable HTTP) MCP

**(2026-10-02): remote (Streamable HTTP) MCP servers work. Where it
disagrees with the 2026-10-01 entry above, this one wins.**

**State, verified at the end of the session:** `gofmt`, `go vet` and `go test -race -count=3` on the
scoped two-file command all pass. Smoke test: the agent started with `config.default.json`
(`fs` stdio + `deepwiki` at `https://mcp.deepwiki.com/mcp`) and listed 14 + 3 tools. **Not yet
done: an actual tool call to DeepWiki through the agent.** **Uncommitted:** all of it, plus
`config.default.json` (it gained the `deepwiki` entry). Ask Jerry before committing; a commit
before the refactor below would keep that diff clean.

**What we did** (full reasoning in DECISIONS.md § "Remote MCP: ..."):
- **`connectRemoteMCP` + `headerTransport`** (Claude wrote them at Jerry's request because the
  `net/http` and SDK APIs were unfamiliar; explained line by line). Headers go through an
  `http.Client` whose `Transport` is a `RoundTripper`, because `StreamableClientTransport` has no
  `Headers` field in v1.8.0 or in SDK `main`. `setupMCPServers` got a `TransportHTTP` case.
- **Recorded the `DisableStandaloneSSE: true` decision** Jerry made on 2026-10-01 (it had been lost).
- **Tests added** (8, all pass): remote connect with and without headers (in-process fake server
  that records every request), `headerTransport` (3), local connect by re-running the test binary
  as a stdio server, and two error-path tests. They live at the end of the mcp_tools test file.
- **Found a bug** (details and the table of evidence in DECISIONS.md): `LoggingTransport` hides
  the SDK's `sessionUpdated` hook, so `DisableStandaloneSSE` does nothing and
  `Mcp-Protocol-Version` is never sent after initialize. **Open: Jerry has to pick option (a), (b)
  or (c)** in DECISIONS.md. Until then the no-GET assertions in the two remote tests pass for the
  wrong reason; don't read them as proof the flag works.

**Next session, in this order:**
1. **Decide the `LoggingTransport` question** (about 10 minutes), fix `connectRemoteMCP`, and add
   the assertions listed in DECISIONS.md. Do this *before* the refactor so the refactor is a pure
   move.
2. **Refactor the single file into packages, as in `mvp1/`** (Jerry's plan; Claude agrees, see
   below). The file is now about 1,860 lines plus a 2,680-line test file.
3. A tool call to DeepWiki through the agent as a manual check.

**Refactor plan notes (agreed in principle, nothing decided yet):**
- **Pure move, no behavior changes.** Tests green before the first move and after each package.
  One package per step, committing between steps. Fixes from "To do next" wait until after.
- **Layout to decide first.** `mvp1/` has `agent/` (types, interfaces, loop; imports nothing from
  the module), `llm/`, `tool/`, `memory/`, `harness/`, `hooks/`. Shared types (`ChatMessage`,
  `ToolDef`, the `Tool` interface) must live in the kernel package or the others will import
  each other in a cycle. This is the main design decision of the refactor.
- **Where it goes.** `mvp2/` root already holds an older, dormant Track 1 (`main.go`, `agent/`,
  `tool/`, `config.json`, module `github.com/jerryschen31/minagent`, last touched 2026-09-12).
  Decide whether the refactor replaces it or goes in a new directory. `mvp2/learn/` stays frozen
  as the snapshot history either way.
- **Tests.** Keep tests in the same package as the code (`package tool`, not `tool_test`) so they
  can still reach unexported fields such as `mcpTool.toolName`. `fakeProvider` and the session
  fixture are shared, so they need a home (a small `internal/testutil` or a `_test.go` file in
  the kernel). `runLoop`, `runAgent` and `main` are untested; the move will reshape them, which
  is a reason not to write those tests first.
- **Teaching mode still applies:** give Jerry an old-to-new mapping table (function or type, from
  file, to package) and let him do the moves with the IDE's rename and move tools.

### 2026-10-09 — repo-root build: line editor, per-turn Ctrl+C, `-debug`, thinking dots

> **2026-10-09, repo-root build (`agent/`, branch `build`): line editor + per-turn Ctrl+C done.**
> - **Built:** `agent/input.go` (`promptReader`: `ttyReader` = go-multiline-ny editor at a terminal,
>   `plainReader` for pipes/files/tests); `runChatLoop` with per-turn Ctrl+C (`discardStrayInterrupts`,
>   `createTurnWatcher`, `[interrupted]`), auto-compaction moved to `maybeStartAutoCompaction(rootCtx)`;
>   `/quit` alias; `main` registers Ctrl+C once, root ctx is SIGTERM-only. `FakeProvider.Gate/Waiting`.
>   All tests pass under `go test -race ./...`. See `DECISIONS.md § Chat loop and Ctrl+C` and
>   `§ Line editor: go-multiline-ny`; CLAUDE.md invariants updated.
> - **Still to do (manual, Jerry):** `go run .` pass: editing keys, Ctrl+J / Alt+Enter, Option+arrows,
>   Ctrl+C at the prompt and mid-turn and during `/compact`, `/quit`, Ctrl+D; `kill <pid>` at `>` (known
>   gap: the editor probably doesn't notice SIGTERM until a key; see the line-editor entry).
> - **Done 2026-10-09:** `-debug` flag / `"debug": true` config option. The per-turn context dump and the MCP
>   protocol log (`LoggingTransport`) are shown only in debug mode (DECISIONS.md "Debug output behind
>   `-debug`"; resolves deferred item 5 and most of item 4).
> - **Done 2026-10-09:** "thinking" dots every 2s while a chat turn waits for the model (`agent/progress.go`;
>   DECISIONS.md "Thinking dots"); only in chat mode on a terminal.
> - **Next small fixes:** auto-compaction prints "complete" after an error (item 2); background output vs.
>   the editor in raw mode can garble the prompt line (item 8); prompt-reader errors are swallowed (item 11).

### 2026-10-13 — autonomous mode: design, then the mvp3 reference build

**(2026-10-13, earlier) branch `feat/autonomous-mode`: designing step 1, `-mode autonomous`.** A
director LLM plus `objective.md` replaces the human prompter; still one agent instance. Step 2
(orchestrator/worker over MCP) is parked. See `DECISIONS.md § Autonomous, orchestrator and worker
modes`. **The full plan, with build slices, is `PLAN-autonomous-mode.md` (repo root); read it first.** The step 1 design is decided. **`§ Step 1: task-driven flow` is the current design**; the
subsections before it are partly superseded. Nothing is open. Coding order: renames + `run() error` → `runTurn` refactor → objective parsing →
director session (phases + tools) → autonomous loop + report.

**▶ (2026-10-13, later): Claude built autonomous mode in full in `mvp3/`** (a separate Go module
copied from the root agent), tested (`go test -race ./...` in `mvp3/`) and run for real five times with
gpt-4o-mini and claude-haiku-5-5. Read `mvp3/README.md` and `DECISIONS.md § mvp3 reference build`
(21 tweaks and decisions). Jerry's next step is his own build at the root, slice by slice, using mvp3 as
the template; decide which mvp3 tweaks to adopt as each slice comes up.

### 2026-10-14 — `run_command`, `task_failed` guard, `director.maxTasks` (mvp3)

**▶ (2026-10-14): `run_command` added to `mvp3/`.** It's one built-in tool (`"RunCommand"`) that runs
`go`, `python3`, `python` or `pytest` in `workDir`. It isn't a shell, and it has a timeout, an output cap,
a process-group kill and a filtered environment. It's also code execution with the user's permissions, not a sandbox. Also: the
director is now told that a failed worker turn may still have changed files. See
`DECISIONS.md § mvp3 reference build`, items 22–24 and the 2026-10-14 observations.

**▶ (2026-10-14, later): the director can no longer stop a run by mistake with `task_failed`.**
While the worker has turns left, the first `task_failed` of a task is refused. The instructions now
explain that text written next to a tool call is never sent. See `DECISIONS.md § mvp3 reference build`,
item 25.

**▶ (2026-10-14, later still): `director.maxTasks` is a config key** (default 20). See `DECISIONS.md § mvp3
reference build`, item 26.

### 2026-10-15 — rounds (`maxIterations`), orchestrator mode serial MVP (mvp4)

**▶ (2026-10-15): rounds, `director.maxIterations`** (default 1). A review with gaps becomes a new
plan → work → review round. See `DECISIONS.md § mvp3 reference build`, item 27. Orchestrator-mode direction:
`DECISIONS.md § Step 2 (-mode orchestrator)`. Next for orchestrator mode: the `Worker` interface
(local worker + MCP worker), serial tasks first. Open: the decentralized-mode questions (Jerry will answer).

**▶ (2026-10-15, later): orchestrator mode (serial MVP) built in `mvp4/`** (a fresh copy of mvp3; mvp3 is
now frozen). `-mode orchestrator` runs the director here and the worker as a `-mode worker` child over MCP
stdio. Plan: `PLAN-orchestrator-mode-serial.md`. Decisions: `DECISIONS.md § Step 2 MVP` and `§ mvp4 reference
build`. Not yet done: a real-provider run (only a fake-server run so far), a hand check of Ctrl+C, commit.
Next options: slice D (parallel tasks / worker pool), named worker types, or Jerry's own build at the root.

### 2026-10-16 — mvp4 slices D (parallel) and E (worker types); next is the root port

**▶ (2026-10-16): slice D, parallel tasks, built in `mvp4/`.** `"director": {"maxParallel": N}` (or
`-maxparallel N`, orchestrator mode only) starts N worker processes and runs up to N ready tasks at once, each with
its own director conversation. Plan: `PLAN-orchestrator-mode-parallel.md`; decisions: `DECISIONS.md § Slice D`.
Verified with `go test -race` and a fake-server run with 2 workers. Not yet done: a real-provider parallel run,
commit. Later: write sets + locks or a worktree per task, retries on 429, the shared board.

**▶ (2026-10-16, later): slice E, worker types, built in `mvp4/`.** A `"workers"` list (type, count,
description, partial config file per type) starts e.g. 3 engineers + 1 tester; tasks run on a worker of their
`worker_type`. Example: `mvp4/examples/config.worker-types.json`. Plan: `PLAN-orchestrator-worker-types.md`;
decisions: `DECISIONS.md § Slice E`. Next: lazy start (one per type at setup, more on demand), a real run.

**▶ (2026-10-16, end of day): next is porting autonomous + orchestrator mode into the root code.**
Jerry builds it, with mvp3/ and mvp4/ as reading templates and Claude as pair programmer and teacher: concepts,
then small examples, then a TODO skeleton (see "How to work" above). The suggested order and the open design
points are in `DECISIONS.md § Porting autonomous / orchestrator mode into the root code`. Start the next
session by agreeing on step 1, autonomous mode: which mvp3 packages to read first (`tasks/`, then
`director/`, then `agent/autonomous.go`), and the first skeleton.
- **Real runs worked.** Slice D built `dedupbackup` (`mvp4/scratch-test-12/`). Slice E with engineer ×4 +
  tester ×2 built `minisearch` (`mvp4/scratch-test-13/`, log `mvp4/run-minisearch-20261016-1046.log`): 14
  tasks, typing correct, ~11 min, up to 5 tasks at once. The findings are in `DECISIONS.md § Slice E`,
  item 9.
- **Loose ends:**
  - add a "README with example commands + usage()" requirement to
    `mvp4/examples/objective-build-backup-archiver.md` (offered, not done);
  - lazy worker start;
  - try a vague objective (only the first paragraph of the minisearch objective) to see how the director plans
    on its own;
  - consider a `docs` worker type;
  - commit the slice D + E work (nothing committed since `595623e`).
- The session transcript was exported to `mvp4/prompts/20261016-session-worker-types-1.md`. It is gitignored,
  like `prompts/`.

### 2026-10-18 — build order: tracing core and approval before the autonomous port

> **Next steps as of 2026-10-18** (supersedes the 2026-10-16 "next is porting" note).
>
> - **Build order (decided 2026-10-18; replaces the 2026-10-08 plan; see `DECISIONS.md § Build order: tracing
>   core and approval before the autonomous port`):**
>   1. tracing core in chat mode: event format + testdata, recorder + JSONL file, `standard` redaction before
>      anything hits a file, hash chain; a simple `tracecat` digest only if raw JSONL gets tedious
>      (`PLAN-tracing.md` §13 slices 1–4; the plan is still a draft, refine before building);
>   2. hook interface + approval hook (in `runToolCall`, before `callToolSafely`);
>   3. `run_command` from mvp4, with a configurable program list (replaces the "sandboxed shell" step);
>   4. autonomous → orchestrator port (`DECISIONS.md § Porting autonomous / orchestrator mode`), adding trace
>      events as that code is written.
>
>   Concurrent MCP connection setup and the small fixes in the 2026-10-09 entry can slot in anywhere. Deferred: dependency
>   hardening (`DECISIONS.md` item 10).

### 2026-10-19 — tracing: design settled, slice 2 started

Event envelope, effects/snapshot approach and redaction shape agreed; see `DECISIONS.md § Tracing: event
envelope, state-change capture, redaction shape`. Snapshots (hashing) deferred out of slice 2. Slice 2 order:
`trace/event.go` → `trace/redact.go` → `trace/recorder.go` (+ JSONL subscriber) → config + loop wiring.
Jerry types each file from a skeleton. Prerequisite for reasoning capture: `ChatMessage.Reasoning` + usage.

### 2026-10-21 — tracing: milestone 1 works (run_start / run_end to a JSONL file)

> **Next steps as of 2026-10-21** (continues the 2026-10-19 slice 2 entry).
>
> **State:** `go run .` then `/quit` writes `.agent-trace/<run_id>.jsonl` with `run_start` and `run_end`
> (checked end to end with a built binary; directory `0700`, file `0600`). `go vet ./...` and
> `go test -race ./...` pass. Design details are in `DECISIONS.md § Tracing: recorder pipeline, redaction
> interface, JSONL file, task scope` and `§ Size caps: trace events, read_file, MCP results`.
>
> **Built this stretch:** `trace/` (`event.go`, `redact.go`, `recorder.go`, `subscriber.go` = the JSONL file
> subscriber, `doc.go` = package overview with the flow diagram, and tests); config fields `traceEnabled`,
> `redactionLevel`, `traceDir`, `traceMaxEventBytes`, `readFileMaxBytes`, `mcpResultMaxBytes`; `read_file` now
> pages with `offset` and `limit` (cap 1 MB); `.agent-trace` is in `.gitignore` and `read_file`'s deny list;
> `SetupAgent`, `RunAgent` and `ShutdownAgent` are wired to the recorder.
>
> **Milestone 2 (next), top-down from the loop:**
> 1. Decide how `Record` learns the task: keep the `taskID` argument or add `Recorder.ForTask(id)`.
> 2. Task counter on `ChatSession`; `task_start` / `task_end` around `reActLoop` in `handleUserInput`.
> 3. `model_request`, `model_response`, `model_error` around `chatWithProgress` (with `Canceled` for Ctrl+C).
> 4. `tool_requested` first in `runToolCall`, `tool_finished` on every exit path (single-exit refactor).
> 5. Payload structs for tool, task and compaction events; the `compaction` event for `/compact` and auto.
> 6. Then slice 3 (hash chain); `ChatMessage.Reasoning` and usage in `model/`.
>
> **Small open items:** make `AgentVersion` a constant instead of a config field; optionally a test that no MCP
> `env`/`headers` value can reach `run_start`; `PrintConfig` label alignment; `model/anthropic.tmp` is an untracked
> stray file.
>
> **Deferred, tracked in `DECISIONS.md`:** client-side limit on raw MCP responses (HTTP wrapper and stdio
> wrapper), detector registry / `plugins.go` and the gitleaks detector, effects and snapshots, the L1 digest.

### 2026-10-23 — tracing + digest merged, MCP setup fixes, info mode built; approval gate next

> **State:** tracing L0 + the L1 digest merged (PR #20). One failing MCP server no longer drops the others
> (PR #22); stdio servers run in their own process groups and Ctrl+C during setup aborts gracefully (PR #23).
> **`-mode info` is built** (`DECISIONS.md § Info mode (-mode info) built`): config, built-in and MCP tools by
> model-facing name with hints, server status; exit 0/1/130.
>
> **Next:** approval gate v1 (`PLAN-approval-gates.md`; open questions settled in `DECISIONS.md § Approval gate
> v1: open questions settled`), then info mode's deny-rules section (`PLAN-info-mode.md` step 5).
>
> **Small open items:**
> - `builtinTools` takes `"ReadFile"` but the model sees `read_file`; a config with `"read_file"` fails setup
>   ("unsupported built-in tool"). Accept both, or document it.
> - Chat-mode setup prints a remote MCP connect error with the full URL (a token in the URL would show on
>   screen; not in traces). Info mode already hides it with `hideURL`; reuse it in `SetupAgent`.
> - Older items still open: `AgentVersion` as a constant; `PrintConfig` label alignment; `model/anthropic.tmp`.

### 2026-10-28 — approval gate v1 built (deny rules, ask-on-deny, tool_vetoed); PR next

> **State:** branch `feat/approval-gate-impl-v1`, pushed, no PR yet. Built per `PLAN-approval-gates.md` steps 1–6
> (`DECISIONS.md § Approval gate v1 built` and `§ tool_vetoed`): `hooks/` (`Hook`, `DenyRules`), the
> `checkBeforeToolHooks` call in `executeToolCall`, `denyRules` config, ask-on-deny in chat on a terminal
> (`PromptAllowDenyCall` + `AskYesNo`), the `tool_vetoed` event + digest note/footer, and info mode's "Deny rules"
> section. `go test -race ./...` passes.
>
> **Next:** open the PR to `master`. After that, step 3 of `DECISIONS.md § Build order: tracing core and approval
> before the autonomous port`: the `run_command` tool, ported from `mvp4/tools/builtin/runcommand.go`. It gives the
> `tool:program` deny-rule form its meaning (rejected until then). Then the autonomous / orchestrator port.
>
> **Small open items:**
> - The `runChatLoop` closure (what it prints, that it calls `AskYesNo`) has no automated test: `newPromptReader`
>   only builds a `ttyReader` for a real terminal. Passing the reader into `runChatLoop` would make it testable.
> - Digest: a rule like `"*delete*"` in a veto note (and `*` in tool arguments) can render as italics in a
>   markdown viewer.
> - Info mode: a rule longer than 20 characters pushes its row out of line.
> - If more per-turn values join `taskTrace` on the `reActLoop` → `checkBeforeToolHooks` chain, group them in a
>   per-turn struct (not on `ChatSession`: auto-compaction reads the session from another goroutine).
> - Still open from 2026-10-23: `builtinTools` `"ReadFile"` vs `read_file`; chat-mode setup prints a remote MCP
>   URL in connect errors (reuse `hideURL`); `AgentVersion` constant; `model/anthropic.tmp`.

### 2026-10-29 — design detour: command execution and policy out of the core; cleanup next

> **State:** `master` at `bed4ead` (PR #27 fixes). No code changed this session; design only. Two sub-agent
> fan-outs, saved in `prompts/20261029-session-question-1.md` (guardrails vs containment) and
> `prompts/20261029-session-question-2.md` (policy audit of the code so far).
>
> **Decided:** see `DECISIONS.md § Command execution: contain, don't detect; file tools before run_command` and
> `§ Policy out of the core: deny defaults move to config`.
>
> **Next:** the policy cleanup, items 1–7 of `§ Policy out of the core` (deny defaults into `GetDefaultConfig`,
> configured `traceDir` protected, summarizer system message, configurable context window, config cleanups,
> extendable `DenyList`, printing out of `reActLoop`). Then the deny/ask/run levels, then the pure-Go file tools,
> then `run_command` with an allow list, then `/reload`, then the autonomous port.
>
> **Open questions** (from `§ Command execution`): what "ask" means without a terminal; one auto-approve switch or
> one per level; interpreters as their own category; `run_command` off by default until a sandbox exists.
>
> **Progress (same day):** cleanup item 1 is built and tested, not committed (`DECISIONS.md § Policy cleanup item 1
> built`). `config.default.json`'s `*read*` now *replaces* the default deny rules; item 5 removes it. Item 2 also built
> (`read_file` refuses the configured `traceDir`; `DECISIONS.md § Policy cleanup item 2 built`). Next: item 3
> (summarizer system message, summary framing, empty system prompt).
>
> Item 3 fixes B and C built (`DECISIONS.md § Policy cleanup item 3 built (part)`): one summarizer system message, and
> compaction stores a user/assistant summary pair. Next: windows always start at a user message (Jerry's next step),
> then fix A (an empty `systemPrompt` sends no system message).
>
> Windows now start at a user message after a trim (`DECISIONS.md § Windows start at a user message after a trim`).
> Next: item 3 fix A (an empty `systemPrompt` sends no system message).
>
> Fix A built (`DECISIONS.md § Policy cleanup item 3 fix A built`), so item 3 is done. Next: item 4 (configurable
> context window size, strategy, auto-compact threshold with an off switch, summarizer prompt; validation must require
> a window of at least 2 and a threshold above 2, see `§ Policy cleanup item 3 built (part)`).
>
> Item 4 built (`DECISIONS.md § Policy cleanup item 4 built`): context window size/strategy, `autoCompact` switch,
> threshold and `summarizerPrompt` are config keys; the hidden buffer is gone; `config/doc.go` lists every key. Next:
> item 5 (`config.default.json` cleanup: `*read*`, the unknown `memory`/`contextWindow` keys; stale comments; the
> welcome text's version).
>
> Small fixes built (`DECISIONS.md § Small fixes: MCP URLs hidden…`): chat-mode MCP setup errors hide server URLs;
> `builtinTools` takes `read_file`; `responseTimeoutSeconds` config key. Still small and open: the welcome banner's
> hard-coded version (Jerry is doing it), mark deferred item 2 resolved, `model/anthropic.tmp`, exit status on failure
> (deferred item 3), prompt-reader errors (item 11), `maxTokens` unused, `maxSteps` discarding a whole turn. Next policy
> item: 6 (extendable `DenyList`).
>
> Item 6 built (`DECISIONS.md § Policy cleanup item 6 built`): `builtin.DenyList` (built-ins + config
> `denyFileNames`, extend-only). Note: `contextwindow` `Test_Unit_CheckConfig` fails since ef46747 (the new threshold
> rule rejects 4 messages × 0.75); not from item 6. Next policy item: 7 (printing out of `reActLoop`).
>
> (2026-10-30) `contextwindow` `Test_Unit_CheckConfig` fixed: its cases now respect ef46747's rule (with
> `autoCompact` on, the threshold must start above 4 messages). Item 6 committed (7dc068a).
>
> **File tools started** on branch `feat/built-in-write-edit-file-tools`. Order: slice 0 shared checks → 1
> `list_files` → 2 `search_files` → 3 deny/ask/run levels + policy item 7 → 4 `write_file` + `create_directory` → 5
> `edit_file` → 6 `copy_file`/`move_file`. Slice 0 (`builtin.Workspace`) built, not committed (`DECISIONS.md § File
> tools slice 0 built`). Open for later slices: list/search hide deny-listed names (proposed); search skips symlinks
> (proposed; a link inside workDir to `.env` would otherwise leak it); `O_EXCL` for "new file" writes; `move_file`
> can't refuse to replace a file that appears after the check; write/edit size cap a constant; read-only tools stay
> opt-in. Still open from item 6: `DenyList` accepts whitespace-padded patterns (match nothing) and `.`/`..`.

>
> (2026-11-01) Slices 1–2 merged (`list_files` PR #30, `search_files` PR #31). Slice 3 on branch
> `feat/deny-ask-run-levels`: levels decided (`DECISIONS.md § Approval levels: deny / ask / run`); policy item 7
> built, not committed (`§ Policy item 7 built`). Next: `hooks.ToolRules` + `askRules` (Jerry to choose who writes
> it). Open for slice 4: write-deny list (`.git/`, the agent's own config), a short preview of `write_file` content
> in the ask prompt.
>
> (2026-11-01) Item 7 merged (PR #32, `Output`). Slice 3 built on `feat/tool-deny-ask-run-rules`, not committed
> (`DECISIONS.md § Slice 3 built`): `ToolRules`, `askRules`, `approval: allow-all` with the startup confirmation.
> Next: slice 4 (`write_file` + `create_directory`; write-deny list for `.git/` and the agent's config; a short
> preview of the content in the ask prompt).
>
> (2026-11-01, end of session) **PR #33** (slice 3, branch `feat/tool-deny-ask-run-rules`, merged into **`build`**, not
> `master`; local `origin/master` is stale at PR #29). Copilot found that the test sub-agent's slice 3 rewrite of
> `config/config_test.go` deleted 7 unrelated tests (a script replaced everything between two comments). They are
> restored from `build` (9b1f4e1) and **PR #33 is merged** (a2259f4). Jerry said to ignore Copilot's first two
> comments. After any test
> sub-agent, compare test names with `build`; deleting an obsolete test is fine if the agent reports it with a reason.
> Name rules vs effects discussed: `DECISIONS.md § Tool-name rules are an approval layer`.
>
> **Next:** slice 4 `write_file` + `create_directory`, then 5 `edit_file`, then 6
> `copy_file`/`move_file` (append_file rejected; maybe later an append mode or a notes tool). Slice 4 plan: both go
> through `Workspace` (`resolve`/`check`/`openRoot`, never `os.Open` on a model path); a **write-deny list**
> (`.git/`, the agent's own config file; plus the read deny list and `traceDir`); the ask prompt shows a **short
> preview** (path, size, first few lines, quoted); `O_EXCL` for "create new" writes; a size cap as a constant. The
> ask defaults already name `write_file`, `edit_file`, `create_directory`, `copy_file`, `move_file`, so slice 4
> changes no defaults. Optional small fixes first: trace the allow-all startup answer (confirmed or not); print the
> normalized rules in the allow-all notice; `%q` on the `[tool] Tool called:` name. Still open from earlier: welcome
> banner version, deferred items 2/3/11, `model/anthropic.tmp`, `maxTokens` unused, `maxSteps` discarding a turn,
> the autonomous-port warning for `allow-all` with empty `denyRules`.
>
> (2026-11-02) **Codemap planned before slice 4** (`DECISIONS.md § Codemap: generated map in each package's doc.go`).
> Each package's `doc.go` gets a generated `# Codemap (auto-generated)` section; `CODEMAP.md` copies them; headers
> follow One-liner / Example / Notes; a `doc-keeper` sub-agent maintains them. **Next:** slice 2, the generator
> (`cmd/codemap`), Jerry writes it from a skeleton. Slice 4 `write_file` + `create_directory` waits (plan above;
> branch `feat/built-in-write-file-tool`, clean).
>
> (2026-11-02) **Codemap built** on branch `feat/doc-func-reference-guide`, not committed (`DECISIONS.md § Codemap` and
> `§ Codemap simplified`). `cmd/codemap` generates a signatures-only `# Codemap (auto-generated)` section in every
> package's `doc.go` plus `CODEMAP.md`; every function has a header (one-liner + Notes) written by four doc-keeper
> sub-agents (comments only, verified with `-code-unchanged HEAD`); the test sub-agent wrote the tests and found four
> bugs. `go.mod` gained `golang.org/x/tools v0.42.0` (+ `x/mod` indirect). Jerry to review: the headers (esp. facts the
> agents added from the code, e.g. `GetWindow` bypassing the context lock, `NewChatContext`'s error always nil, the
> `FakeProvider.Chat` precedence order, `newPlainReader`'s "stuck read ends only when input does", `ShutdownAgent` safe
> after a failed setup). **Known gap:** nothing detects a header gone stale after a body change.
> **Next:** slice 4 `write_file` + `create_directory` (plan above), now with the rule "run `go run ./cmd/codemap` after
> changing a signature".
>
> (2026-11-02) Codemap enforcement: `.githooks/pre-commit` (check only) added and `core.hooksPath` set for this clone
> (`DECISIONS.md § Codemap enforcement`). Agents that change a function body must update its header Notes
> (`CLAUDE.md § Code map`); drift is otherwise tolerated.
>
> (2026-11-02, end of session) **Handoff for a fresh session — start slice 4 here.**
> - **State:** branch `feat/doc-func-reference-guide` holds the codemap work, **uncommitted** (Jerry commits; base branch
>   for PRs is `build`). Tree is green: `go test -race ./...`, `go vet ./...`, `gofmt`, `go run ./cmd/codemap -check`
>   and `-lint`, `-code-unchanged HEAD` all pass. Slice 4 should start from a branch cut after the codemap is committed
>   (an earlier branch `feat/built-in-write-file-tool` exists at 79f50d3 without the codemap).
> - **Slice 4 = `write_file` + `create_directory`**, plan in the 2026-11-01 end-of-session entry above (`Workspace`
>   `resolveNew`, write-deny list for `.git/` and the agent's own config, `O_EXCL` for create-new, size cap constant,
>   ask-prompt preview, result text says `created`/`overwrote`). Three questions Jerry has not answered: does
>   `write_file` auto-create parent dirs, does an overwrite need a flag or is the ask prompt enough, how strict is the
>   write-deny list. Default to learning mode ([[feedback-learning-mode]]): `create_directory` + the `resolveNew`
>   skeleton first, Jerry fills it in.
> - **Codemap rules that now apply to every change** (`CLAUDE.md § Code map`): after changing a signature run
>   `go run ./cmd/codemap`; every new function gets a header (one-liner starting with its name, then `Notes:`, no
>   `Example:`); a new package needs a `doc.go`; the pre-commit hook (`.githooks/pre-commit`, needs
>   `git config core.hooksPath .githooks` in a new clone) blocks a stale map; when changing a function body, update its
>   header Notes.
> - **Jerry still owes:** a review of the facts the doc-keeper agents added (listed in the entry above); decision on
>   whether to add a GitHub Actions workflow later (no `.github/` yet).
>
> (2026-11-02) PR #34 Copilot comments addressed on `feat/doc-func-ref-guide-codemap`, not committed
> (`DECISIONS.md § PR #34 Copilot review`): `-code-unchanged` now catches added/untracked files with code; the map now
> includes other-OS files (`procgroup_windows.go` is in `CODEMAP.md`). Tests updated/added in `guard_test.go` and
> `load_test.go`; the fixture gained `util/util_windows.go` and `util/gen.go`.
>
> (2026-11-02) Slice 4 part 1 built on `feat/built-in-write-file-tool`, not committed (`DECISIONS.md § Slice 4 part 1
> built`): `resolveNewPath`, `.git` write-deny, `create_directory`. Renames done earlier today: `resolve`/`resolveInfo` →
> `resolvePath`, `check` → `checkPath`, package `resolvePath` → `resolveSymLinks`. **Next:** `write_file` (`maxWriteBytes`
> 1 MB, no parent dirs, no overwrite flag, `created`/`overwrote`, `O_EXCL` for new, ask-prompt preview) plus write-deny
> for the `-config` file (needs its path in `NewWorkspace`). Then a test sub-agent pass (diff test names vs `build`).
>
> (2026-11-02) **Slice 4 built** on `feat/built-in-write-file-tool`, not committed (`DECISIONS.md § Slice 4 built`):
> `write_file`, config-file write-deny (`Config.ConfigFile` → `NewWorkspace`), approval preview, digest lines, tests.
> `go vet`, `go test -race ./...`, codemap `-check`/`-lint` pass. Enable with `builtinTools: ["create_directory",
> "write_file"]`. **Jerry to do:** review; try it live (`go run . -config … `, ask the agent to write a file, read the
> approval preview); diff test names vs `build` (none deleted here). Not covered by tests: the swap race inside
> `openForWrite`. **Next:** slice 5 `edit_file` (needs its own result-size check), then 6 `copy_file`/`move_file`.
>
> (2026-11-02) **Slice 5 built** on `feat/built-in-write-file-tool`, not committed (`DECISIONS.md § Slice 5 built`):
> `edit_file`, shared `openExisting`/`checkWritable`/`resolvePathForWrite`, trace body cutting (`trace/shorten.go`),
> approval summary for edits, digest line. `go vet`, `go test -race ./...`, codemap `-check`/`-lint` pass; `-mode info`
> lists the three write tools. Enable with `builtinTools: ["create_directory","write_file","edit_file"]`. **Jerry to do:**
> review; try the write tools live and read the approval questions. **Known limits:** non-atomic in-place writes; mtime
> granularity; hardlinks (checks are by name); edit vs write_file of one file not serialized. **Next:** slice 6
> `copy_file`/`move_file`, then `run_command`, `/reload`, then the autonomous port (Jerry builds it himself).
>
> (2026-11-03) PR #35 Copilot's 4 inline comments fixed on `feat/built-in-write-file-and-edit-file-tool`, not committed
> (`DECISIONS.md § PR #35 Copilot review`): preview shapes exclusive, `openDir` for creates, hard-link refusal for
> writes, `stillAtPath`. Trace shortening gaps from the PR summary (malformed JSON
> arguments, case-variant keys) also fixed. **Open:** read-through-hard-link of `.env` by `read_file` is still allowed.
>
> (2026-11-03) **Slice 6 built** on `feat/built-in-write-file-and-edit-file-tool`, not committed (`DECISIONS.md § Slice 6
> built`): `copy_file` (streamed, 100 MB cap constant, files only) and `move_file` (a real `os.Root.Rename`, no size cap,
> files only, EXDEV points at copy_file). Enable with `builtinTools: [..., "copy_file", "move_file"]`. **Jerry to do:**
> review; try the tools live. **Known limits:** the move has a very small window between the `openDir` checks and the
> rename; a copied file over 100 MB is refused; `read_file` through a hard link to `.env` still allowed; directory
> copy/move not supported (by design). **Next:** `run_command`, `/reload`, then the autonomous port (Jerry builds it).
>
> (2026-11-03, end of session) **Handoff for a fresh session — start `run_command`, then `/reload`.**
> - **State:** PRs #35 (create_directory, write_file, edit_file, the Copilot fixes) and #36 (copy_file, move_file,
>   `copyFileMaxBytes`) are **merged into `build`**; local `build` is at c2d7c22, tree clean. Cut a new branch from
>   `build` for each feature. The file-tool series (slices 0–6) is finished. Details: `DECISIONS.md § Slice 4 built`,
>   `§ Slice 5 built`, `§ PR #35 Copilot review`, `§ Slice 6 built`.
> - **Who writes it:** Jerry is rushing to the autonomous port, where he will slow down and write code himself, so for
>   `run_command` and `/reload` Claude implements the whole slice (design first, Jerry decides, then build + tests +
>   docs). Jerry commits and opens PRs (base `build`).
> - **What the file-tool series left that `run_command` / `/reload` can reuse:**
>   `Workspace.resolvePath` / `resolveNewPath` / `openDir` (a `dir` argument for `run_command`: use `resolvePath`,
>   the read-side check); `Config.ConfigFile` (the `-config` path, set by `SetDefaultConfig`; `/reload` needs it to
>   know which file to re-read); `approvalPreview` (`agent/approval_preview.go`; shapes are by key names, exclusive);
>   `trace.shortenArguments` (cuts file bodies in traces); `describe` in `trace/digest_activity.go` (a `run_command`
>   case already prints the command verbatim); `PromptAllowDenyCall` / `AskYesNo` / `ToolRules` (deny / ask / run).
> - **`run_command` — what is already decided** (`DECISIONS.md § Command execution: contain, don't detect`, and the
>   mvp4 port plan item 3, `§ New built-in tools` item 22): port `mvp4/tools/builtin/runcommand.go`: argv only (no
>   shell), filtered environment, 3-minute timeout, 32 KB output cap, empty stdin, own process group killed on
>   timeout and after exit, non-zero exit is a normal result (`[exit status N]`), optional `dir` checked inside
>   `workDir`. An allow list in config with rules `run_command:<program> <argument prefix>` using the deny-rule matcher;
>   a program not on the list **asks every time** (no "always"); deny rules reject without asking. **Not yet
>   decided** (`§ Still open`): what "ask" means with no terminal; one auto-approve switch or one per level; whether
>   interpreters (`python3`, `go run`, `sh`) are their own always-ask category; whether `run_command` is off by default
>   until a sandbox exists. **New problem to design:** today `hooks.ToolRules` match tool *names* only
>   (`§ Tool-name rules are an approval layer`); the `run_command:<program> <args>` form needs rules that see the
>   arguments, so the rule matcher/`BeforeTool` input has to grow. **Honest limits to state again:** an allowed
>   interpreter is code execution, not a sandbox, and it bypasses every file-tool check here (`.git`, the config file,
>   the deny list, hard-link refusal); the file tools' protections do not extend to it. Reuse the
>   Ctrl+C / process-group invariants in `CLAUDE.md` (nothing a tool spawns outlives the call; `mcpconnect/procgroup_*.go`).
> - **`/reload` — decided** (same section): re-read the same config file (or defaults) and apply the same flags; build
>   everything new first and swap only if every step worked; wait for (or refuse during) auto-compaction; an MCP server
>   that fails to reconnect is warned about as at startup; trace a `config_reloaded` event with the changed field
>   *names*, never values; trace settings, the context-window strategy and chat history are not reloaded. Where to look:
>   `main.go` (load: `SetDefaultConfig`, `FlagsOverlay`, `ValidateMode`), `agent.SetupAgent` (builds the tools,
>   workspace, hooks and MCP connections), the slash-command handling in `agent/chat.go` (`handleUserInput`), and the
>   Ctrl+C invariants. Note the file tools build their `Workspace` in `SetupBuiltinTools`, so a reload rebuilds it.
> - **Conventions that held this session:** tests written alongside the code, plus a mutation check (temporarily
>   disable each new defence and confirm a test fails); `go run ./cmd/codemap` after any signature change, headers on
>   every function; append dated entries to `DECISIONS.md` and `SESSION.md`; diff test names vs `build` (none were
>   deleted); new Config fields get a line in `config/doc.go`, `PrintConfig` and a test.
> - **Known gaps still open:** `read_file` / `search_files` through a hard link to `.env` is allowed (writes and `copy_file`
>   refuse it); non-atomic in-place writes; edit vs `write_file` of one file not serialized; a very small window
>   between the `openDir` checks and the `move_file` rename; `copy_file` refuses files over `copyFileMaxBytes`
>   (100 MB). Older items: welcome-banner version, deferred items 2/3/11, `model/anthropic.tmp`, `maxTokens` unused,
>   `maxSteps` discarding a turn, the autonomous-port warning for `allow-all` with empty `denyRules`.

### 2026-11-02 — `/reload` designed in detail, then deferred

Claude proposed a full `/reload` plan (nothing built). Jerry found it larger than expected and deferred it. Notes kept here
so a later session can pick it up; the settled part is still `DECISIONS.md § Command execution: contain, don't detect`
(the `/reload is planned` bullet). The items below are **open** until Jerry answers the four choices.

- **Shape.**
  - *No other file, structurally:* extract `config.Load(flags)` (`SetDefaultConfig` + `FlagsOverlay` + `ValidateMode`,
    now inlined in `main.go`); `main` passes the agent a closure `func() (config.Config, error)` capturing the startup
    flags. `/reload` takes no argument; `/reload foo.json` is a usage error. `ConfigFile` is already `json:"-"`.
  - *Shared build step:* move `SetupAgent` steps 1, 3.5, 4–7 (provider, tool rules, built-in tools, MCP conns, registry)
    into `buildRuntime(ctx, cfg, interrupts)` returning new parts without touching live state. Memory, context window
    and recorder are not rebuilt.
  - *Flow* (`agent/reload.go`): refuse if compaction is running → load → overlay non-reloadable fields (trace, context
    window, chat store, `AgentMode`, `InBuffer`/`OutBuffer`/`McpServerStderr`) from the old config → diff → `buildRuntime`
    → swap `ChatSession` fields in one block (`Config`, `Provider`, `Tools`, `Hooks`, `SystemMsg`, `Output`,
    `Agent.mcpConns`) → close old MCP conns → trace `config_reloaded`.
  - *Wiring:* a `cs.Reload func(ctx) error` closure set by the agent (like `PromptAllowDenyCall`), so `chat.go` doesn't
    learn about `Agent`.
  - *Diff by reflection* over `Config` json tags, names only; a classification table (reloadable / restart-only) plus a
    test that fails when a new field isn't classified.
- **Gotchas.**
  - Reload can spawn processes (`mcpServers` `command`). The model can't type `/reload`, but the file can be changed by
    anything that bypasses the file-tool write-deny (an MCP filesystem server, future `run_command`). Proposed: print
    changed field names and ask y/N when `mcpServers`, `denyRules`, `askRules`, `approval`, `builtinTools`, `workDir` or
    `denyPaths` changed; no terminal = refuse.
  - Reset `AllowAskRules` and re-run `confirmAllowAll` on reload, or a lowered guard inherits an earlier "y".
  - `json:"-"` runtime wiring (`InBuffer`, `OutBuffer`, `McpServerStderr`) must be copied from the old config or a fresh
    Config has the wrong/nil writers.
  - Auto-compaction goroutine reads `cs.Config`/`Provider`/`Recorder` → race with the swap; check
    `ShouldStartCompaction()` and refuse with a retry message. Needs a `-race` test.
  - Failure atomicity: new MCP conns live in locals until the swap; on error or Ctrl+C reload closes them itself (the
    startup "kept on agent for ShutdownAgent" rule doesn't apply). Verify the turn's interrupt watcher covers reload.
  - Build-first means old and new stdio servers briefly run together (a server holding a lock/port may fail to start).
  - A partial MCP failure still "succeeds" with fewer tools: print tools added/removed and failed servers (URLs hidden
    via `safeMCPError`).
  - Fields set by a flag win: say "set by flag, ignored" if the file changed them. Restart-only changes are reported as
    "needs restart", not applied silently. A `workDir` change does take effect (Workspace is rebuilt).
  - Also: new trace event + data builder, `handleUserInput` Notes, `WelcomeMsg`, codemap, tests (extra args, deleted /
    invalid file, bad rules keep old state, buffers kept, `AllowAskRules` reset, compaction refusal, cleanup on failure,
    classification test) plus mutation checks.
- **Choices still open (Claude's recommendation first):** (1) y/N confirm on security-relevant changes vs print-and-apply;
  (2) keep unchanged MCP connections vs always reconnect; (3) refuse during compaction vs wait; (4) reject `/reload`
  arguments (recommended) vs ignore them.
- **Status:** deferred by Jerry; nothing in the code. `run_command` is also not started; the autonomous port is next in
  Jerry's order unless he says otherwise.


### 2026-11-02 — `procutils` and `textutils` created; `run_command` still waiting on Jerry's answers

Done (see `DECISIONS.md § Two helper packages: procutils and textutils`): the process-group files moved from `mcpconnect` to
`procutils` (exported `StartInOwnGroup`, `KillGroup`); `textutils` has `CutRunes`, `CutBytes`, `TrimPartialRune` and five
callers moved to it; an import-rule test; codemap regenerated; all tests pass with `-race`. Not committed.

Next: `run_command`, per the plan in the "Handoff for a fresh session" entry plus the 2026-11-02 planning notes below. Jerry
has not answered the four open choices yet:
1. A new `allowRules` list (recommended) vs one rule list with a level per entry.
2. Interpreters (`python3`, `go run`, `sh`): no special category in code, just a documented example config (recommended).
3. Timeout, output cap and environment as constants (recommended) vs config fields.
4. Full mutation-check pass (recommended).

Plan summary: `tools/builtin/runcommand.go` takes the `*Workspace`; `command` is a bare program name (no `/`) looked up on
the agent's PATH at call time and refused if it resolves inside `workDir`; `cmd.Cancel` kills the whole group; the output cap
uses `textutils.CutBytes`; rules `run_command:<program> <argument prefix>` match token by token, so `hooks.ToolRules` must
read the call's arguments and unparseable arguments fail closed (ask); precedence deny > allow > ask > run; `run_command`
joins the default `askRules`; `approvalPreview` gets a `command` + `args` shape. The test that treats `run_command:rm` as an
invalid rule (`agent/info_test.go`, `hooks/toolrules_test.go`) has to change.


### 2026-11-03 — `run_command` built (branch `feat/run-command`, not committed except the plan entry in DECISIONS.md)

Plan committed as 719b81c ("DECISIONS: run_command plan complete"). Everything else is uncommitted: the tool, `LevelFor` command
rules, `toolTimeoutSeconds` / `turnTimeoutSeconds`, config keys and docs, preview, digest, info, tests, codemap. `go vet`,
`go test -race ./...`, `go run ./cmd/codemap -lint` and `GOOS=windows go build ./...` are clean. Details and the two bugs the
mutation pass found: `DECISIONS.md § run_command built`.

Next: Jerry commits and opens the PR (base `build`); then `/reload` (plan in the "`/reload` designed in detail, then deferred"
entry; it is deferred, ask first), then Jerry's autonomous port. Worth trying by hand: a config with `runCommands: ["go"]`,
`builtinTools` incl. `run_command`, ask rule `run_command:go run*`, then ask the agent to run `go test ./...` and `go run .`.


### 2026-11-03 (end of session) — run_command shipped, PR #37 and #38 reviews done; handoff for a fresh session

**State:** local `build` is at 9f8217f (PR #39 merged: the PR #38 fixes). PR #37 (`run_command`, `procutils`, `textutils`) is
merged into `build`. **PR #38 (`build` → `master`) is open**; its six Copilot comments are addressed by #39 (replies on GitHub
not posted by Claude). One uncommitted change in the tree, by Jerry: `config/config.go` makes the default `builtinTools` all
seven tools (`read_file`, `write_file`, `edit_file`, `create_directory`, `copy_file`, `move_file`, `run_command`). Note that
`run_command` without `runCommands` is skipped with a warning, so that default is safe; if kept, the `builtinTools` default in
`config/doc.go` and the default-config tests need updating (not done yet). Old branches (`feat/run-command`,
`fix/pr38-review`, ...) can be deleted.

**What was built this session** (details: `DECISIONS.md § run_command plan`, `§ run_command built`, `§ run_command: arguments
are checked against the deny list`, `§ PR #37 ... review`, `§ PR #38 ... review`):
- `run_command`: `runCommands` list (default empty = tool not set up, with a warning), no shell, empty stdin, filtered env
  (`DefaultCommandEnv` + extend-only `commandEnv`), own process group, `commandMaxOutputBytes` 128 KB plain cut-off,
  `run_command:<glob>` rules over the joined command line in `denyRules`/`askRules` (`ToolRules.LevelFor`), not in the default
  `askRules`, unreadable args ask. Best-effort guard `Workspace.checkCommandArgs` refuses arguments naming deny-listed files.
- `toolTimeoutSeconds` (300, all tools incl. MCP) and `turnTimeoutSeconds` (600, must be >= tool timeout).
- PR #37 review: mixed command/file approval previews show a warning + raw args; `textutils.CutBytes` stray-continuation fix.
- PR #38 review: `move_file` refuses hard-linked sources; Windows `KillGroup` kills the direct process; nil-workspace guard;
  `guard.go` uses `git ls-files -z`.

**Accepted / deferred, with the fix written down (`DECISIONS.md § PR #38 review`):** no hard-link count on Windows (write tools
unprotected there; fix = `GetFileInformationByHandle`); `create_directory` symlink swap between check and `MkdirAll` (fix =
per-component `Mkdir` + `Lstat` + `OpenRoot` + `SameFile`); Windows Job Object for `run_command`/MCP; output tail lost past the
128 KB cap; a tool that ignores its context is not stopped by `toolTimeoutSeconds`; a glob over a command line is not a detector.

**Process notes for next time:**
- Jerry preferred plain, jargon-free explanations ("what a link count is" landed after two tries); explain the concept first, then the fix.
- Jerry pushes back on fixes for extreme edge cases: state likelihood honestly and offer "accept and document" next to the fix.
- Copilot's comments were all accurate this time; verify each against the code, then explain before changing anything (Jerry asked for that order).
- Mutation checks found two real test weaknesses this session (a cap on a character boundary, `go test`'s stdin being /dev/null); keep doing them.

**Next, in order:** (1) decide the default `builtinTools` change above and finish it or revert it; (2) `/reload` (designed in the
"`/reload` designed in detail, then deferred" entry; deferred, so ask Jerry first; `Config.ConfigFile` exists for it); (3) Jerry's
own autonomous-mode port, which needs a sandbox/worktree before commands run unattended ("unattended means contained");
(4) try `run_command` by hand with a real model (`runCommands: ["go"]`, ask rule `run_command:go run*`).

### 2026-11-07 — autonomous mode planned; plan mode comes first

Shape of autonomous mode (from mvp3/mvp4) and of a new `-mode plan` discussed with Jerry. Decisions:
`DECISIONS.md § 2026-11-07 — Plan mode before autonomous mode`. Plan: `PLAN-plan-mode.md`.

**Open (proposed by Claude, not yet confirmed):** output written next to the draft (`objective-full.md` in the current directory without one); a separate
`objective/` package rather than objective parsing inside `director/`; a `planner/` package.

**Still open for autonomous mode:** `run_command` unattended (proposal: refuse to start with it enabled until a
worktree/sandbox exists); what `approval: allow-all` means with nobody to confirm it; rounds (`maxIterations`) deferred?

**Next:** `PLAN-plan-mode.md` step 1, the `objective/` package (Jerry types it from a skeleton).

**2026-11-07, later:** format v1 decided (`DECISIONS.md § Objective file format v1`): front-matter version, `### tN:` task
sections, `Cleanup()` before `CheckComplete()`. Open questions put to Jerry: Cleanup as the lenient reader (replacing
`Parse`) vs text-to-text; renumbering must rewrite `depends`; task-body newlines kept vs joined; `depends:` line syntax.
The `objective/` skeleton (`parse.go`, tests) is written for the old bullet format and needs redoing once these are answered.

**2026-11-07, review pass on the plan/objective shape — open items (not decided):**
- Format: unknown front-matter keys error or warn (forward compatibility); BOM and `~~~` fences; `### tN:` headings
  outside `## Tasks` / a missing `## Tasks` heading; `depends` leniency (`depends on:`, bare `1`).
- Autonomous scheduling with `depends`: next = first ready task in file order; a failed task blocks its dependents
  (new `blocked` status) — stop the run or continue independent tasks?
- Plan mode: which worker tools the planner sees (MCP servers would have to start); no-LLM shortcut when the draft is
  already complete; show a diff against the draft; cap printed fixes; `x-full.md` as input naming.
- Trust: a file edited after approval runs unreviewed (option: body hash in front matter, warn on mismatch); plan and
  apply should use the same `workDir`.
- Tests/docs: `FuzzCleanup` (no panic; round trip with zero fixes); a user-facing format reference + example file.

**2026-11-07, review pass answered:** items 1–4, 11, 13, 14 decided (`DECISIONS.md § Objective format v1: review pass`); the
rest deferred to their steps (`PLAN-plan-mode.md § Deferred`). Skeleton in `objective/` updated; Jerry fills it in next.

**2026-11-07, end of day:** `objective/` is complete and tested (`DECISIONS.md § objective/ package complete`); `Objective`
stays a struct (`§ Objective stays a plain struct`). Uncommitted: the objective files (partly staged by Jerry),
`objective/testdata/fuzz/` (8 regression inputs from fuzzing; keep them), `CODEMAP.md`, `DECISIONS.md`.
**Next:** `PLAN-plan-mode.md` step 2, `-mode plan` wiring and flags (then the `planner/` package: `proposeArgs` +
`toObjective`). Still deferred: the format reference + example file (end of step 1).

**2026-11-07, later:** format reference `docs/objective-format.md` and example `examples/objective-example.md` written
(linked from README); two tests keep them in step with the code (the example must be exactly what `Markdown` writes;
the doc's before/after example must be what `Cleanup` does). Step 1 of `PLAN-plan-mode.md` is done; next is step 2.

**2026-11-07, step 2 done:** `-mode plan` with `-objective`/`-obj` and `-out` is wired; `agent/planmode.go` is a stub that
prints the cleaned-up draft (or asks for the objective) and writes nothing (`DECISIONS.md § -mode plan wired`).
**Next:** step 3, `ErrEndTurn` in `reActLoop`; then step 4, `propose_objective` + the output-path chooser (uses `cfg.OutFile`).

**2026-11-08, redesign:** the plan-mode shape was too heavy. New shape agreed: `objective.md` (you) → `objective.plan.md`
(planner + Go) → `state.json` (Go), applied by diff like Terraform; see `PLAN-plan-apply.md` and
`DECISIONS.md § 2026-11-08 — Plan/apply redesign`. The built `objective/` code and `-mode plan` stub get refactored
(step 1 of the new plan). **Next:** step 1, split `objective/` into `objective/` (v2) + `plan/`, add `state/`.

**2026-11-08, later:** full governance tabled (`DECISIONS.md § A fully governed harness is tabled`). Open before rewriting
`PLAN-plan-apply.md`: one plan file holding the objective vs two files, and the remaining critique points (see chat).

**2026-11-08, end:** `PLAN-plan-apply.md` rewritten to the simplified shape (`DECISIONS.md § Simplified plan/run shape
agreed`). **Next:** step 1 (formats): `mdscan/`, `objective/` v2, `plan/`, `state/`; Jerry types from Claude's skeleton.

**2026-11-08, mdscan/ + plan/ built** (`DECISIONS.md § mdscan/ and plan/ built`). **Next (rest of step 1):** `objective/`
v2 (delete its task code), `state/`, docs + examples, the stub on `objective.Parse`.

**2026-11-08, objective/ v2 built** (`DECISIONS.md § objective/ v2 built`), with docs and example files. **Next (end of
step 1):** `state/`, from the skeleton (Jerry reviewing it; Claude proposed adding `ObjectiveText` to the snapshot).


**2026-11-09, step 2 built** (`DECISIONS.md § 2026-11-09 — Step 2 built`): plan mode through `SetupAgent`/`RunAgent`,
the objective chat (`update_objective`, `/save`, `/edit`), the planner run (`propose_plan`, `ErrEndTurn`), `Accept?` and
revise, `-objective` file or text, `-yes`/`-y`, per-mode defaults, `agent/planner/`. Not committed (Jerry commits).
`state/` was moved after step 2 (a first plan never reads state); its skeleton still waits for Jerry's review, with
`ObjectiveText` added. **Next:** try plan mode against a real model; then step 3 (one complete serial run) with
`state/`. Open: `/plan` in chat and `Run now?` are left of step 5. Follow-ups done the same day: `Save over <file>?`,
one user message at a time, `maxPlanTasks` (`DECISIONS.md § Plan mode follow-ups`).

### 2026-11-09 (end of session) — plan mode shipped (PR #42 merged); handoff for the next features

**Where things stand.** PR #42 (`feat/autonomous-mode-1`) is merged into `master`: `PLAN-plan-apply.md` steps 1
(formats, except `state/`) and 2 (plan mode, first plan) are done. Decisions: the `DECISIONS.md` entries dated
2026-11-08 and 2026-11-09, in order: plan/apply redesign → simplified shape → `mdscan/` and `plan/` built →
`objective/` v2 built → `Step 2 built` → `Plan mode follow-ups` → `PR #42 review`. Transcript of the step 2 session:
`prompts/20261108-session-2.md` (gitignored; covers the design rounds up to the start of building).

**How the last sessions worked (keep doing this unless Jerry says otherwise).**
- Design first, in several short rounds: Claude proposes the flow, shape, structs and functions; Jerry corrects them;
  nothing is coded until he says "proceed". Then **Claude writes the code** (no longer the skeleton-for-Jerry style),
  and **a separate sub-agent writes the tests**. Before and after each sub-agent, diff the list of test names
  (`grep -rhoE '^func (Test|Fuzz|Benchmark)[A-Za-z0-9_]+'` over `go list -f '{{.Dir}}' ./...`) and report every
  removal. Sub-agent bug reports are checked and fixed by Claude, not by the sub-agent.
- **Never touch `mvp1/`–`mvp4/`** from root work (a bulk sed broke mvp3/mvp4 tests in PR #42 and had to be reverted).
  Scope bulk edits to `go list ./...` directories; `git diff --stat -- mvp1 mvp2 mvp3 mvp4` must stay empty.
- Jerry wants **short, plain answers**: answer the question first, no surveys of options he didn't ask for; "answer
  briefly" means a few lines. PR descriptions are at most ~5 one-sentence bullets of what was built.
- Jerry commits and opens PRs himself. Checks before reporting: `go test -race ./...`, `go vet ./...`, gofmt on root
  packages (three old files under `mvp3/runs/`, `mvp4/runs/` always show; ignore them), `go run ./cmd/codemap -check`
  and `-lint`.

**What plan mode is now (for orientation; details in `PLAN-plan-apply.md § The planning session`).**
- `minagent -mode plan`: name prompt → `What is your objective? :` → objective chat (draft in memory,
  `update_objective`, `/save`, `/edit`, `/exit`) → planner run (`propose_plan`, separate prompt, no chat history) →
  `plan.Summary` → `Accept this plan? [Y/n]` → write `<objective>.plan.md`, or revise (chat again) or exit.
- `-objective <file|text> [-y]`: plans a file or text; an up-to-date plan that passes `CheckComplete` is only shown;
  a stale plan is an error until step 4.
- Code: `agent/planmode.go` (flow, `planModeDetails` on `ChatSession.ModeDetails`), `agent/planner/` (prompts,
  `update_objective`, `propose_plan`), `agent/chat.go` (`/save`, `/edit`, `nextChatLine`, the edit note),
  `config` (`GetDefaultConfig(mode)`, `maxPlanTasks`, `-yes`/`-y`), `plan/` (`PathFor`, `Summary`, `NormalizeTaskID`),
  `tools.ErrEndTurn` + `runToolCall`'s end-turn bool.
- Rules kept on purpose: the config file is trusted in plan mode (write tools and MCP allowed); the request never holds
  two user messages in a row (Anthropic compatibility); `/exit` as the answer to "What is your objective?" leaves.

**Next, in order.**
1. **Try plan mode against a real model** (not done yet): `go run . -mode plan` and
   `go run . -mode plan -objective examples/objective-example.md`. Look at the planner prompt's output quality, the
   `update_objective` behaviour in the chat, and whether `propose_plan`'s error messages get a weak model to a valid
   plan. Expect prompt tweaks (`config.planSystemPrompt`, `planner.PlanPrompt`).
2. **`state/` package** (moved from step 1 to just before step 3: a first plan never reads state). Jerry has not yet
   approved the skeleton; show it again and wait for his OK. The skeleton as last proposed, with the changes found while
   building `plan/` and `objective/`:
   - Files: `.minagent/<objective-name>/` holds `lock` and `runs/NNNN/{state.json, report.md, trace.jsonl}`.
   - `Snapshot{Format, Run, Started, Ended, Outcome, Objective Ref, ObjectiveText string, Plan Ref, NextID int,
     Env Environment, Tasks []TaskState}`. **`ObjectiveText` is new**: the objective in standard form
     (`objective.Markdown()`) the plan was made from, so the next run can parse it and call `ChangedSections` without
     git.
   - `Ref{Path, Hash, Version}`: for the objective, `Hash` = `objective.Hash()` (the plan's `objective_hash`); for the
     plan, a hash of the file's bytes.
   - `TaskState{ID, Parent, Kind, DefHash, Status, Attempts, LastRun, Reads, Writes []FileRecord, Summary, Verdict,
     Effects []Effect}`; `DefHash` = `plan.Task.DefinitionHash()`; external effects come from `Task.External()`
     (`effects: external`), not a bool field. Gates come from `Task.Gate`.
   - `FileRecord{Path, SHA256, Size}`, `Effect{Key, What, Status, Ref, At}` (idempotency keys),
     `Environment{Harness, Commit, Roles map[string]Role, ToolsHash}`, `Role{Provider, Model, PromptHash}` (add JSON
     tags).
   - Functions: `Dir(objectivePath)`, `Latest(dir)`, `Load(path)`, `NewRun(dir, prev)` (os.Mkdir `runs/NNNN`),
     `Snapshot.Save(runDir)` (temp file + rename), `Lock(dir)` (O_EXCL, pid and time), `HashFile(root *os.Root,
     path)`. Status values: pending, running, done, failed, interrupted, removed.
   - `NextID` feeds `plan.AssignTaskIDs(tasks, nextID)` so removed IDs are never reused.
3. **Step 3: one complete serial run** (`-mode autonomous -objective …`): lock, summary, `Run? [Y/n/c]`, a director and
   workers in `depends` order (mvp3 is the reference: `mvp3/agent/autonomous.go`, `mvp3/director/`), the file tools
   recording reads/writes, a state snapshot and report per run, resume from the last snapshot, idempotency keys for
   external effects. Plan mode's `Run now? [y/N]` after saving comes with it.
4. Step 4 (iteration: `propose_plan` operations keep/change/add/remove, drift check, `~ ↻ - ?` in `plan.Summary`,
   the recorded-reads cascade, `-replace`); step 5's rest (`/plan` in chat with a background run); step 6 (gates that
   pause only their dependents, capability preflight from `needs`, budgets).

**Open questions to raise when they come up.**
- Whether plan mode should warn at startup when the config gives it write tools (Copilot asked for an allowlist; Jerry
  chose to trust the config, so at most a notice).
- Updating a plan (step 4) must keep the user's hand edits in mind: today regenerating replaces the plan file.
- The `Save over <file>?` question is asked once per plan-mode run, not per revision.

### 2026-11-10 — Plan mode conversation reworked (see DECISIONS.md § Plan mode's chat reads like a conversation)

**Done (written by Claude at Jerry's request, not typed by Jerry):** `planOutput` (no labels; `[tool]` only with
`-debug`), `/view`, the reminder only at start and under the final draft, silent `update_objective`, new
`present_objective` tool, rewritten `planSystemPrompt` (3 stages, "So far:" summary, one question per reply), planner
prompt with the Approach/Produces/Check body layout and examples, `body` required by `propose_plan`. Tests updated and
added; `go test -race ./...` passes. Removed on purpose: `Test_Unit_UpdateObjective_NilShow` (the `show` callback no
longer exists).

**Next.**
1. Re-run Jerry's tic-tac-toe test (`go run . -mode plan`, same answers as `objective-test.log`) with gpt-4o-mini:
   does the chat follow the stages, summarize, and call `present_objective` at the right time? Are task bodies detailed?
2. Then decide on `planModel` (a stronger model for the planner run only).

### 2026-11-10 (later) — plan display (see DECISIONS.md § Plan mode shows the plan itself)

Done: the planner's reply text is hidden unless `-debug`; the plan is shown in full (`Plan.Body()`) before the summary
and "Accept this plan?". Next unchanged: test with better models, then decide on `planModel`.

### 2026-11-10 (later) — planner reminders (see DECISIONS.md § The planner is reminded to call propose_plan)

Done: up to 2 reminders when the planner replies with text instead of calling `propose_plan`; the no-plan error shows
its last reply and the re-plan command. Tip for test runs: use an empty `-workdir`, so the planner doesn't explore this
repo. Next unchanged: test with better models, then decide on `planModel` (and `tool_choice` only if needed).

### 2026-11-19 — Next: autonomous mode v1 (see `PLAN-auto-mode.md`, DECISIONS.md § 2026-11-19)

Rebased `feat/autonomous-mode-2` onto `build` (now includes `ideas/`). Read the seven `ideas/` reports; agreed next work
is one serial run with an append-only journal and resume (step 1, commits 1a–1i), then budgets (step 2, 2a–2d). Plan
mode is considered done for v1; `planModel` waits for tests with stronger models.

**Open:** how to split the writing (Jerry types the journal `Append`/`Read`, the tool hook and resume; Claude writes the
plumbing), or Claude writes it all and Jerry reviews per commit. Nothing of step 1 is built.

### 2026-11-19 (later) — 1a built (see DECISIONS.md § 1a built)

Working mode until Jerry's break (~2 days): per sub-step Claude gives the shape, Jerry discusses until it's right, Claude
implements and gives a commit message. Done: 1a (`-mode auto -plan`, summary, `Run? [Y/n]`; plan carries the objective;
`-plan` in plan mode). Not committed. **Next: 1b** (`state/`: run folders, lock, journal writer, reader).

### 2026-11-19 (later) — 1b built (see DECISIONS.md § 1b built)

`state/` package (journal, home/runs, per-plan OS lock, rebuild), `stateDir` config key, the workspace refuses the state
folder. Not committed. **Next: 1c** (the full manifest: model, config and prompt hashes, tools).

### 2026-11-20 — 1c built (see DECISIONS.md § 1c built)

Manifest (`agent/manifest.go`, `state.Manifest`), `config.json` per run, `plan_id` in plans, identity by `PlanRef`.
Not committed. **Next: 1d** (open the run: lock, Load, move/copy check, NewRun with the manifest, trace into the run
folder; then the serial scheduler and worker).

### 2026-11-20 (later) — 1d built (see DECISIONS.md § 1d built)

`-mode auto` now runs a plan: lock, history, run folder, tasks one at a time with a fresh worker each, journal, report.
Copies run with a warning; traces in `<stateDir>/traces`. Not committed. **Next: 1e** (director: `task_done` /
`task_failed` against `done when`, retry limit, gates). **Later sprint:** accepted plans kept in `~/.minagent/plans/`.

### 2026-11-20 (later) — 1e built (see DECISIONS.md § 1e built)

Director judges each attempt (`agent/director/`, `judgeTask`), up to `maxTaskAttempts` (3) attempts with its advice;
gates asked on a terminal (`declined` / `waiting`). Not committed. **Next: 1f** (`tool_before` / `tool_after` for every
call, file hashes, idempotency key in MCP `_meta`).

### 2026-11-20 (later) — 1f built (see DECISIONS.md § 1f built)

Every tool call recorded (`tool_before` / `tool_after`), file hashes via `tools.FileTool`, MCP idempotency key in
`_meta`. Not committed. **Next: 1g** (write tools write via a temp file + rename).

### 2026-11-20 (later) — 1g built (see DECISIONS.md § 1g built)

`write_file`, `edit_file`, `copy_file` write a temp file in the same directory and rename it into place (all modes).
Not committed. **Next: 1h** (resume: settle cut-off calls, remove leftover `.minagent-*.tmp` files, re-run the cut-off
task; crash test). **Tabled:** a larger cap for `edit_file` (its 1 MB is a memory cap, not tokens); chunked writes
(`append` on `write_file`, in place, not atomic) — see DECISIONS.md § 1g built.

### 2026-11-20 (later) — 1h built (see DECISIONS.md § 1h built)

Resume after a crash: cut-off calls settled before any task runs (file hashes, MCP idempotent re-send, ask for the
rest), same run continued when plan and config are unchanged, crash note for the cut-off task's worker; crash test with a
child process. Not committed. **Next: 1i** (plan mode's `Run now? [y/N]`; docs).

### 2026-11-20 (later) — 1i built; step 1 done (see DECISIONS.md § 1i built)

Plan mode's "Run now? [y/N]" (`-y` plans and runs), exit codes 0/1/2/3/130, `docs/auto-mode.md`. Not committed.
**Next: Step U** (small plan update that keeps `plan_id`, objective drift check; `PLAN-auto-mode.md`), then **step 2**
(budgets, 2a–2d). Still tabled: accepted plans in `~/.minagent/plans/`; a larger `edit_file` cap; chunked writes.

### 2026-11-20 (later) — Roadmap: from auto mode to orchestrator mode (start here next session)

**Where things stand.** `PLAN-auto-mode.md` step 1 is built (1a–1i; user guide `docs/auto-mode.md`). Auto mode runs a
plan's tasks **serially, in one process**: Go code (`agent/autorun.go`) picks tasks in `depends` order; each attempt is a
fresh worker conversation (`runWorker`, `agent/autoworker.go`); a director conversation judges it (`judgeTask`,
`agent/director/`); every tool call is journaled (`agent/autojournal.go`); a crash is resumed (`agent/autoresume.go`).
Still planned before orchestrator work: **Step U** (small plan update, objective drift) and **step 2** (budgets, 2a–2d).
Do step 2 first at the latest before parallel workers (O6): N workers multiply token use.

**What orchestrator mode adds** (mvp4 = "auto mode with the worker moved out of process"): each worker is a separate
`minagent -mode worker` child process, talked to over MCP stdio (tools `run_task`, `end_task`, `worker_info`); several
tasks can run at once; worker types. Benefits: a worker crash doesn't kill the run; parallel tasks; per-worker config
(model, prompt, later a sandbox). **Don't port mvp4's director-driven design**: there the director plans tasks and drives
the run; here plan mode plans, Go code schedules, the director only judges. Keep that split.

**Read first:** `mvp4/README.md`; `mvp4/worker/worker.go` (the `Worker` interface: `Info`, `RunTurn`, `EndTask`,
`Close`) and `mvp4/worker/mcp.go` (the MCP client side); `mvp4/agent/workerserver.go` + `localworker.go` (the child's MCP
server); `mvp4/agent/autonomous.go` (parallel rounds); `DECISIONS.md § mvp4 reference build`, `§ Slice D (parallel
tasks)`, `§ Slice E (worker types)`. The mvp4 plan files are in `prompts/` (gitignored: local copies only).

**Steps** (each a commit; give the shape first, then build, as in step 1):

| # | Step | Notes |
|---|---|---|
| O1 | **Worker seam**: a `taskWorker` interface in `agent` (run one attempt: task message in → summary + tool log out); today's `runWorker` becomes its in-process implementation. No behaviour change. | The director needs the worker's tool calls (`director.ToolLog`), so the interface returns them, not just the summary. |
| O2 | **`-mode worker`**: an MCP stdio server in the child (from mvp4's `workerserver.go`), running one attempt per `run_task` with the same tools, rules (ask = deny) and atomic writes; stdout carries only MCP; logs on stderr. Started with the parent's `-config`, `-workdir`, `-model`, `-maxsteps`. | Decide: does the child get its own trace file (`traces/<run>-w1.jsonl`), linked from the parent's journal? |
| O3 | **Tool records across processes** (the hard part): every child tool call must be journaled before it runs. Options: (a) the child asks the parent to record (an MCP request/notification; the parent is the journal's only writer; one round trip per call), or (b) each child writes its own journal file in the run folder (`runs/0001/workers/w1.jsonl`) and `Load`/`Rebuild` merge them. | Decision needed. (b) keeps "not recorded = not run" local to the child; (a) keeps one file. Resume (1h) and idempotency keys must work either way. |
| O4 | **Remote worker** (`-mode auto` with config `"workers"` or `-mode orchestrator`; decide): the `taskWorker` that starts a child (`procutils` process group, killed on Ctrl+C and at the end), talks MCP via `mcpconnect`, labels its stderr `[w1]`. A child that dies mid-attempt = a failed attempt, retried with a new child (not the end of the run); its open calls are settled as in 1h before the retry. | Serial still (one worker). Crash test: kill the child, not the parent. |
| O5 | **Resume with children**: on start, no child of an earlier run may still be running (the plan lock covers the parent; children die with their process group); open calls from child journals settled as in 1h. | Mostly tests if O3/O4 are done right. |
| O6 | **Parallel tasks**: one scheduler goroutine owns the state, a ready-list (tasks whose `depends` are done), up to N workers, results on one channel. A failed task: start nothing new, let running ones finish, stop. Output lines `[t3 w2]`. Shared `workDir`: tasks that touch the same files must be ordered by `depends` (tell the planner; maybe a per-path lock later). Budgets (step 2) shared across workers. | mvp4 slice D; there the director ran per task in parallel too: same here (one director conversation per attempt). |
| O7 | **Worker types**: config `"workers"` (count, description, partial config over the top-level one, e.g. a tester prompt or another model); the plan says which type a task needs (a new task field, e.g. `worker: tester`, chosen by the planner; `docs/plan-format.md`, `CheckComplete` at run time). | mvp4 slice E; there the director assigned types, here the planner does. |
| O8 | **Docs**: `docs/auto-mode.md`, CLAUDE.md, DECISIONS, SESSION. | |

**What carries over unchanged** from step 1: the plan format and plan mode, `state/` (journal, manifest, lock, Load/Rebuild),
approvals with nobody to ask, the director and its verdict tools, gates, atomic writes, idempotency keys, exit codes. What
gets revised: `runWorker` becomes one of two `taskWorker`s; the journal gains records from children (O3); resume learns
that a dead worker is not a dead run; `runPlan` becomes the parallel scheduler (O6).

### 2026-11-20 (end of session) — Handoff: next is step 2 (token tracking and budgets), then step 3 (orchestrator mode)

**State of the branch** (`feat/autonomous-mode-2`): step 1 of `PLAN-auto-mode.md` (1a–1i) is committed (last commit
`c446d83`, 1i); only this file's two newest entries are uncommitted. All checks passed at 1i: `go test -race ./...`,
`go vet`, gofmt, `go run ./cmd/codemap -check` and `-lint`, `GOOS=windows go build ./...`. Transcript:
`prompts/20261119-session-autonomous-mode-2.md`.

**Order agreed with Jerry for the next sessions:** step 2 (token tracking and budgets) → step 3 (orchestrator mode = steps
O1–O8 of the roadmap entry above). **Step U** (small plan update, objective drift; `PLAN-auto-mode.md`) is not dropped,
only not next; pick it up when plan updates are needed.

**First thing next session:** one real run against a real model in a scratch folder (step 1 has only run against the fake
provider): `go run . -mode plan -objective "<small task>" -workdir /tmp/scratch`, answer y to "Run now?". Expect prompt
tuning of `workerPrompt` (`agent/autoworker.go`) and `director.Prompt`. Also untested on a real Windows machine: the plan
lock (`state/lock_windows.go`) and rename-over-existing (`tools/builtin/atomicwrite.go`).

**Step 2: token tracking and budgets** (`PLAN-auto-mode.md` § Budgets, commits 2a–2d). Facts found while building step 1:
- **2a usage from the provider.** `model.Provider.Chat` returns a `model.ChatMessage` only; `model.ChatResponse`
  (`model/provider.go`) parses `choices` and not `usage`. `trace.Usage` (`trace/event.go`) and
  `ModelResponseData.Usage` already exist but stay zero (`GetModelResponseData`'s Notes say so). Decision needed: how
  usage leaves the provider. Options: a `Usage` field on the response (changes the `Provider` interface and every fake,
  incl. `model/modeltest.FakeProvider`), or a field on `ChatMessage` tagged `json:"-"` (no interface change, but
  `ChatMessage` is stored in memory/context). A provider that reports nothing counts as 0 and the report says so.
- **2b `maxTokens`.** Parsed and merged (`cfg.MaxTokens`, `-maxtokens`) but never sent; CLAUDE.md says so. Send it as the
  per-response limit (`max_tokens`; newer OpenAI models want `max_completion_tokens`: check what the target servers accept).
- **2c run budgets.** New keys `runTokenBudget` (total tokens for a run) and `runTimeoutMinutes` (**running time only**,
  Jerry: summed over the run's sessions, start→crash, resume→end, from journal timestamps `Event.At`; time crashed or
  waiting doesn't count). Check them where every model call passes: the session provider wrapper
  (`cs.getSessionProvider` → `trace.TracedProvider`), so `reActLoop` doesn't change; worker, director and re-sends all
  count. Stop reasons `budget` / `timeout` already exist in `state.StopReason`; map them in `runTask`/`runPlan` and pick
  their exit code (1, or 3 "needs a person"?). Since 1h continues the same run after a crash, the totals carry over:
  rebuild them in `Rebuild` from the journal.
- **2d usage in the journal and report.** A `usage` event (per model call or per task attempt: decide; the PLAN's event
  table lists it as step 2), folded into per-task and per-run totals; the report shows tokens and time per task and in
  total. Config docs: `config/doc.go` gets the two keys; `docs/auto-mode.md` "Current limits" loses the budget line.
- Budgets matter more once orchestrator mode runs N workers at once (shared counters across processes: plan for it in
  O3/O6, e.g. the child reports usage per attempt in its `run_task` result).

**Step 3: orchestrator mode** — follow the roadmap entry above (O1–O8, "start here"). Same working style as step 1: give
the shape (functions, files, critical tests) first, discuss, then build; one-line commit message per step.

**Tabled items still open** (all in DECISIONS.md): accepted plans kept in `~/.minagent/plans/<plan_id>.md` (protect the
plan from the model; § 1d built); a larger `edit_file` cap and chunked writes for `write_file` (§ 1g built); a crash in
chat/plan mode can leave a 1g temp file (no journal there; § 1h built).

**Working rules that held all session:** shape first, then build; report every test deleted or whose expectation
changed; append dated entries at the end of SESSION.md / DECISIONS.md only; `[agent]` teaching comments; every function
has a header and `go run ./cmd/codemap` after signature changes; never edit mvp1–mvp4; never write to the real
`~/.minagent` from tests or smoke runs (use a temp `stateDir`).

### 2026-11-20 (end) — PR #44 review addressed (see DECISIONS.md § PR #44 review)

Five comments: a failed `tool_after` now stops the run and leaves it open; resume asks before re-sending and starts a
new run when tools or MCP servers changed (limited on purpose); files over 16 MB get a size+mtime fingerprint instead of
a content hash; `Rebuild` decodes `task_started`; plan-format status fixed. Not committed. The handoff above still holds.

### 2026-11-20 — Step 2 started (branch `feat/token-usage-tracking`): 2a built

Step 2 is now five substeps (see DECISIONS.md § Step 2: response type, normalized usage, `max_tokens` field chosen by
host; and § a run stopped by a budget exits 3):

| # | Substep | Status |
|---|---|---|
| 2a | `Provider.Chat` returns `model.Response{Message, Usage, StopReason}`; `model.Usage` (+ `Add`, `Total`); OpenAI wire structs unexported in `openai.go` | built, not committed |
| 2b | Parse `usage` and `finish_reason` in `openai.go`; `trace.Usage` → `model.Usage`; `GetModelResponseData` takes the Response | next |
| 2c | Send `maxTokens` (`max_completion_tokens` for OpenAI/Azure hosts, else `max_tokens`; config `maxTokensField` overrides); a `max_tokens` stop gets a clear message | |
| 2d | Usage meter under the tracer in `getSessionProvider`; `runTokenBudget`, `runTimeoutMinutes`; stop `budget`/`timeout` → exit 3 | |
| 2e | `usage` event per task attempt, folded into totals by `Rebuild`; report shows tokens and time; chat `/usage` | |

Working flow for each substep (Jerry): shape + critical tests + gotchas first; after his "okay" Claude writes the code
and tests; end with a one-sentence commit message.

**2b built** (not committed): `openai.go` reads `usage` and `finish_reason` (`toUsage`, `openAIStopReason`); the trace's
`model_response` carries `model.Usage` and the stop reason; `digest.md` has a tokens line per task and a run total
(see DECISIONS.md § 2b built). Next: 2c (`maxTokens`, host rule, `maxTokensField`; first real run against Ollama to
check its `prompt_tokens` with a cached prompt prefix).

**2c built** (not committed; 2a and 2b committed by Jerry): `maxTokens` sent under the host-chosen key
(`maxTokensField` overrides), 0 = not sent; cut-off replies reported, failing calls hinted, cut-off summaries refused
(DECISIONS.md § 2c built). **Still to do:** a real run against Ollama (it wasn't running): `ollama serve`, then
`go run . -config config.local.json -maxtokens 20 -workdir /tmp/scratch` with tracing to a temp `traceDir`, and check
the trace for `finish_reason` → `max_tokens` and the `prompt_tokens` of a second turn. Next: 2d (meter and budgets).

**2c live check done** against Ollama 0.40.13 (DECISIONS.md § 2c live check): `max_tokens` honoured,
`max_completion_tokens` ignored, usage matches `model.Usage`'s meaning, a cut-off tool call arrives as an empty reply
(the notice now says so). Not committed. Next: 2d.

**2d built** (not committed): per-attempt token allowances (`usageMeter`), `runTokenBudget` / `taskTokenBudget` /
`runTimeoutMinutes`, budget and timeout stops → exit 3, usage in `task_finished` / `attempt_usage`, running time from
the journal (DECISIONS.md § 2d built). Live check against Ollama passed. Next: 2e (report: tokens and time per task and
in total; chat `/usage`).

**2e built** (not committed): end-of-run token/time report read from the journals, `✓ done` lines with tokens and
time, chat/plan `/usage` (DECISIONS.md § 2e built). Live-checked against Ollama. **Step 2 is complete** (2a–2e). Next:
step 3, orchestrator mode (O1–O8 above); the per-worker allowance design (§ 2d) is meant to carry over to child
processes, which report their total when they end.

### 2026-11-20 (end of session) — Handoff: step 2 done and merged; next is step 3, orchestrator mode

**State.** Step 2 (token usage, budgets, report; 2a–2e) is built, reviewed (PR #46: three Copilot fixes) and merged
into `build` (`f65d227`). Local branch: `build`, clean. Transcript: `prompts/20261120-session-token-usage.md`. What step 2
added, in one place each: `model.Response{Message, Usage, StopReason}` and `model.Usage` (`model/provider.go`);
`maxTokens` / `maxTokensField` (`model/openai.go`, `maxTokensFieldFor`); cut-off handling (`agent/react.go`:
`cutOffNotice`, `errInvalidArgs`, `cutOffCallHint`); per-attempt meters and run budgets (`agent/meter.go`,
`autoRun.allowance` / `endAttempt` / `taskContext` in `agent/autorun.go`); journal usage (`task_finished.usage`,
`attempt_usage`, `unreported_calls`, `resumed.started_at`, `gate_answered.waited_ms`) rebuilt by `state.Rebuild`
(renamed from `Fold`); the end-of-run report and `/usage` (`agent/autoreport.go`). Decisions: DECISIONS.md § Step 2,
§ 2c built, § 2c live check, § 2d (allowance) and § 2d built, § 2e built, § PR #46 review, § `state.Fold` renamed.

**Start here next session: step 3, orchestrator mode.** Read the roadmap entry above ("Roadmap: from auto mode to
orchestrator mode", steps O1–O8, its "Read first" list: `mvp4/`, `DECISIONS.md § mvp4 reference build`, `§ Slice D`,
`§ Slice E`; the mvp4 plan files are in `prompts/`). Same working style as step 2, confirmed by Jerry: for each step,
(1) shape, critical tests and gotchas/things to consider; (2) after his "okay", Claude writes the code and tests;
(3) a one-sentence commit message in plain technical English. If the shape was already given as a skeleton, "build it"
means build. Ask once at the start whether he wants to type some of step 3 himself (he said earlier he might, for the
autonomous port).

**What step 2 decided that step 3 must keep** (DECISIONS.md § 2d: each worker gets a token allowance):
- **A worker gets a token allowance when it starts and reports its total once, when it ends** (Jerry: no per-call
  messages from worker to parent). For a child process: pass the allowance (`min(taskTokenBudget, run left)`, divided
  among the workers running at once in O6) when the child starts or in `run_task`; the child runs its own `usageMeter`
  and returns its `model.Usage` (and unreported-call count) in the `run_task` result; the parent's scheduling code is
  the only one that adds it to `autoRun.used`. Unused tokens return to the pool on their own (the next allowance is
  computed from what is left). Overshoot of about one call per worker is accepted.
- **The run's time limit** (`runTimeoutMinutes`) is a context deadline per task today; a child needs the remaining time
  too (passed in, and the parent cancels `run_task` at the deadline), and `stopReasonOf` must still tell timeout from
  Ctrl+C.
- **Journal**: today the parent writes `task_finished.usage` / `attempt_usage`; this fits O3 option (a) (the parent is
  the only journal writer). If O3 picks (b) (a journal per child), `state.Rebuild` must add up usage from the child
  journals too. A child that crashes loses its attempt's usage (accepted, as for a crash today).
- Budget and timeout stops leave the task interrupted and exit 3 (`ErrNeedsPerson`), whichever worker hit them.

**Still open (not blocking step 3):** a real run with a capable model to tune `workerPrompt` and `director.Prompt`
(only `qwen2.5:0.5b` on Ollama was tried; it gives no director verdict); a real Windows machine (plan lock, rename over
an existing file); **Anthropic adapter** (Jerry: "soon"; the `Response`/`Usage` types were built for it: sum
`input_tokens + cache_read_input_tokens + cache_creation_input_tokens` into `InputTokens`, map `end_turn`/`tool_use`/
`max_tokens`, give `max_tokens` its own fallback since Anthropic requires it, replay thinking blocks); a cost budget
(needs a price table); Step U (small plan update). Tabled items from step 1 are listed in the handoff entry above.

**Working rules that held:** append dated entries at the end of SESSION.md / DECISIONS.md only; `[agent]` teaching
comments; every function has a header; `go run ./cmd/codemap` after signature changes; report every test removed or
whose expectation changed; never edit `mvp1`–`mvp4`; never write to the real `~/.minagent` from tests or smoke runs
(scratch `stateDir`/`traceDir`); PR replies unsigned; commits end with the Co-Authored-By line.

### 2026-11-20 — Cleanup: `PlanState` rename; reference builds moved under `mvps/`

- `state.State` → `state.PlanState` (root packages only; codemap regenerated; `state`, `agent` and `cmd/codemap` tests pass).
- `mvp1/`–`mvp4/` → `mvps/mvp1/`–`mvps/mvp4/` (plain `mv`, so ignored files such as `runs/` moved too; nothing is
  staged). Updated: `.gitignore`, `CLAUDE.md`, `README.md`, `PLAN-auto-mode.md`, `PLAN-plan-mode.md`, the doc-keeper
  agent, one comment in `plan/cleanup.go`, and the `cd` lines and `../` links in the `mvps/*/README.md` files. Old log
  entries keep the old paths on purpose. Module names unchanged (DECISIONS.md § 2026-11-20 — `mvps/`).
- `mvps/mvp2/learn/` fails `go build ./...` (duplicate `runLoop` across its standalone snapshots): as before the move.
- Not changed: `ideas/*` (dated notes) and the `prompts/` transcripts.

### 2026-11-20 — Cleanup: helper packages moved under `utils/`

- `mdscan`, `procutils`, `textutils` → `utils/mdscan`, `utils/procutils`, `utils/textutils` (imports in 18 files, `utilpackages_test.go`,
  codemap regenerated, `CLAUDE.md`, `PLAN-plan-apply.md`). `go build`, `go vet`, `go test -race ./...` pass. Old log entries
  keep the old paths (DECISIONS.md § 2026-11-20 — helper packages under `utils/`).

### 2026-11-20 — Cleanup: docs layout

- `PLAN-*.md` → `docs/plans/`; `ideas/` → `docs/ideas/`; references updated (see DECISIONS.md § 2026-11-20 — `PLAN-*.md` moved).
  `go build`, `go vet`, `go test -race ./...` pass.
- The launchd ideas job now writes to `docs/ideas/` (see DECISIONS.md § 2026-11-20 — `PLAN-*.md` moved, "Update, same day").

### 2026-12-03 — The plan as a lockfile: plan update designed, U0 (re-run rule) built

- **Templates:** `config.template.json` (plan + auto: gpt-5-mini, `maxSteps` 20, 2M-token / 60-minute run limits;
  leaves out `systemPrompt`, `builtinTools` and `askRules` so each mode keeps its own defaults) and
  `config.auto.template.json` (auto only: adds `run_command` with `runCommands: ["go"]`, denies `go install` and
  `go env -w`). Plan with the first; answer N to "Run now?" and run with the second. Not committed yet.
- **Design** (DECISIONS.md § 2026-12-03, two entries): the objective is what you edit, the plan is a lockfile that plan
  mode updates. Build order: U0 re-run rule → U1 change summary → U2 `update_plan` → U3 plan-mode wiring → E1
  "Edit objective? [Y/n]" after "Run now? N" (Jerry's original request; it ends in a plan update, not a new plan).
- **U0 built:** `state.TaskState.FinishOrder` (a counter over all `task_finished` events in `Rebuild`; no journal change);
  `tasksToRun` skips done, unchanged tasks only up to the first task that runs and only while each finished after the
  one before it; every later task runs (`taskStep.RerunAfter`, printed as `rerun tN: … runs again after tM`, its own
  line rather than on the `▶` line so `runTask`'s signature is unchanged). Tests: `Test_Unit_Rebuild_FinishOrder`,
  `Test_Unit_TasksToRun_Rerun` (7 cases); changed on purpose: `Test_Unit_TasksToRun` (t1 gets a `FinishOrder`) and
  `Test_Unit_AutoRun_SkipsDoneTasks` (editing t1 now runs all 3 tasks, was 1). Mutation check: dropping the finish-order
  test or the cascade each fails a test.
- **Next:** U1, the change summary in `plan/` (`=`/`~`/`+`/`-` by ID and `DefinitionHash`, with each task's status from
  the state, using `tasksToRun` for "skipped / runs again").
- **U1 built** (same day): `plan/diff.go` — `Diff(old, new) []Change` (`=` `~` `+` `-` by ID and `DefinitionHash`; new
  file order, removed last) and `UpdateSummary(p, changes, note)` (header counts, lined-up status column, `why:` lines,
  assumptions); `plan.Summary` now shares `taskLabel`, `writeAssumptions`, `planHeading` with it (output unchanged).
  `agent/planupdate.go` — `updateSummary(old, p, removedWhy, st)` gives each task's status from `tasksToRun` (the runner's
  own rule) and adds "Next run: N skipped, M run."; nothing calls it until U3. Small change from the shape: the line
  layout lives in `plan/` (one place for both summaries) and the agent passes a `note` callback. Tests:
  `Test_Unit_Diff`, `Test_Unit_UpdateSummary`, `_NoChanges` (plan); `Test_Unit_UpdateSummary_AfterARun`, `_NeverRan`,
  `_OtherStatuses` (agent). Spacing counts as unchanged only for plans read through Cleanup (or built by propose_plan).
  **Next:** U2, `update_plan`; open point for it: `keep` clears the copied task's `reason:` (not in the hash).
- **U2 built** (same day): `agent/planner/updateplan.go` — the `update_plan` tool (`NewUpdatePlan(old, o, maxTasks,
  history)`, `NextID`, `Accepted`, `RemovedWhy`). Operations in new-plan order; `keep` copies the task and clears its
  reason (hash unchanged); `change`/`add` give the whole task + a one-line reason; `remove` a reason. The model names an
  added task's ID itself (so other tasks can depend on it) and Go refuses an ID the plan or the history used. Same
  `plan_id`, version + 1, new objective hash and copy; task notes and hand-added sections kept. `prompt.go`: `PlanPrompt`
  split into `planIntro + taskRules + planOutro` (checked byte-identical in-session, no permanent test), `UpdatePrompt`
  (= update intro + `taskRules` + update rules, incl. the re-run cost), `UpdateMessage` (old/new objective, current plan,
  task status, first new ID; parts in tags), `UpdateReminder`. `propose.go`: `proposedTask.toTask` shared by both tools;
  `readBack` now accepts the `##` sections the plan already has. Tests: `updateplan_test.go` (7), 2 in `prompt_test.go`;
  propose tests unchanged. Nothing calls `update_plan` until U3.
  **Next:** U3, plan-mode wiring (stale plan → lock check → load state → update run → `updateSummary` → accept → write).
- **U3 built** (same day): plan mode updates a stale plan instead of failing. `runPlanner(ctx, interrupts, cs, job)`
  takes a `plannerJob` (tool, prompt, first message, reminder, accepted, label); `newPlanJob` (propose_plan) and
  `planUpdate.job` (update_plan) build one. `agent/planupdate.go`: `startPlanUpdate` (ResolveStateDir → OpenHome →
  NewPlanRef → Lock → Load, like `openRun`; a held lock is an error, nothing written), `release` (idempotent; called
  before "Run now?" and deferred), `changedTasks` (changed/added tasks in full via the new `plan.Task.Markdown`).
  `planStep`: the stale branch starts the update and the accept loop picks the job; "Accept this update? [Y/n]",
  "Wrote … (version N, M tasks)". Tests: `Test_Unit_PlanMode_UpdatesStalePlan`, `_UpdateUsesHistory`,
  `_UpdateRefusedDuringRun`, `_UpdateDeclined`, `_UpdateReminder`, `_UpdateYes`; **removed on purpose:**
  `Test_Unit_PlanMode_ObjectiveFlag_StalePlan` (it expected the old "step 4" error; replaced by `_UpdatesStalePlan`).
  Docs: `plan-format.md` (new section "Changing the objective"), `auto-mode.md`, `CLAUDE.md`, `PLAN-auto-mode.md`.
  **Not tried yet with a real model.** **Next:** E1, "Edit objective? [Y/n]" after "Run now? N", ending in this update.
- **E1 built** (same day; Jerry's original request): after "Run now? N", "Edit objective? [Y/n]" (blank = yes) reopens
  the objective chat with `planner.EditNote` (saved objective + plan; the model recaps and asks what to change). `/save`
  → `planStep(…, fromFlag=true)` again, which finds the plan stale and updates it (U3), then asks "Run now?" again
  (recursion, one level per edit round). `/exit` → "Nothing changed; … is still up to date." `afterPlan` replaces the
  direct `askRunNow` calls; `askRunNow` now returns `(bool, error)` and no longer prints "To run it later"
  (`runCommand` builds that line). Ctrl+D at "Run now?" skips the edit question; `-yes` never reaches it. Tests:
  `Test_Unit_PlanMode_EditObjective_UpdatesPlan`, `_No`, `_ExitWithoutSave`, `_EndOfInput`, `_NotAskedWithYes`,
  `Test_Unit_EditNote`; no existing test changed. The plan-update slice (U0–U3 + E1) is done; **next:** a live run
  with gpt-5-mini on `examples/objective-test-5.md` (edit round + update), then step 3 (orchestrator mode).
- **Re-run questions built** (same day, from the PR's Copilot review; see `DECISIONS.md § 2026-12-03 — Re-runs ask
  first`): plan mode asks "Run it again?" for each done task an update would re-run (default Y, N for external), a no
  writes `keep done:`; auto mode asks before re-running any done external task (`askRerunExternal`). New:
  `plan.Task.KeepDone`, `taskStep.Kept`, `state.GateAnswered.Question` / `QuestionRerun`, `askReruns`. Tests:
  `Test_Unit_Cleanup_KeepDone`, `Test_Unit_UpdatePlan_KeepDoneStaysUntilChanged`, `Test_Unit_TasksToRun_KeepDone`,
  `Test_Unit_AutoRun_ExternalRerunAsks`, `_ExternalRerunWaitsOrKept`, `Test_Unit_PlanMode_UpdateAsksReruns`,
  `_UpdateRerunsEndOfInputAndYes`; no existing test changed or removed. Copilot's `config.template.json` comment: no
  change (Jerry). **Next:** unchanged (live gpt-5-mini run, then step 3).
- **PR #53 review fix** (same day): the update summary was drawn before the re-run questions, so after a no it still
  said "runs again" and showed the old "Next run" counts. `planStep` now shows the changed tasks, asks the re-run
  questions, then draws `updateSummary` from the answered plan. New test `Test_Unit_PlanMode_UpdateSummaryAfterReruns`
  (fails on the old order); no test changed or removed. The other comment (`config.template.json` askRules) again
  needs no change.

### 2026-12-07 — Refocus agreed; mvp5 frozen

- Jerry: the code lost focus; the purpose is a minimal MCP host + skills + A2A, with autonomous mode (orchestrator LLM
  managing workers) kept and the Terraform-style plan engine dropped. See `DECISIONS.md § 2026-12-07 — Refocus` and
  `docs/plans/PLAN-refocus.md` (steps R1–R8).
- **R1 done:** `mvps/mvp5/` = `git archive HEAD` (`260f15a`) of the root packages, configs, examples and the three user
  guides; module renamed to `github.com/jerryschen31/minimal-agent/mvp5`; `go run ./cmd/codemap` regenerated its map;
  `go build`, `go vet`, `go test ./...` pass there. Uncommitted root changes (the three config templates,
  `examples/nibbles/`) were not copied.
- **Next:** R2, delete the plan engine at the root (list in the plan). Open questions: R3 — keep `state/` shrunk or move
  journal+lock into `memory`; R5 — parallel workers from the start or serial first.
- The previous "next: live gpt-5-mini run, then step 3 orchestrator mode" is dropped.
