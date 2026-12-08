# The plan file

A plan file holds the formal tasks that meet an [objective](objective-format.md), and a word-for-word copy of that
objective. The planner LLM proposes the tasks, Go checks them and writes the file, and auto mode runs it. **The plan is
auto mode's whole input** (like Terraform's saved plan): a run never reads the objective file. You may read a plan,
commit it, tweak it by hand (small mistakes are fixed for you and reported), or write one from scratch, under any name.

> **Status:** the reader and writer (package `plan/`), plan mode (which makes a first plan, and updates it when the
> objective changes) and auto mode (which runs it: `-mode auto -plan <file>`, one task at a time, a worker and a
> director per task; see [auto mode](auto-mode.md)) are built. Design: [`plans/PLAN-auto-mode.md`](plans/PLAN-auto-mode.md).

## How a plan is made

```sh
minagent -mode plan                          # write a new objective in a chat, /save it, then plan it
minagent -mode plan -objective objective.md  # plan an objective you have (or pass its text instead of a file)
minagent -mode plan -objective goal.md -plan runs/setup.md   # write the plan to a file you name
minagent -mode auto -plan runs/setup.md      # run a plan (any file name)
```

The planner reads the saved objective (and may look at the working directory), then proposes the whole plan. Go checks
it (the checks under "Ready to run" below, and that it reads back the same once written), sends any problems back to
the planner, and shows you a summary:

```
Plan 1 (wordfreq, a word-frequency CLI in Go): 4 to add
  + t1  Create the module and a sample input
  + t2  Count words  (after t1)
  ...
Accept this plan? [Y/n]:
```

**y** writes the plan: to `-plan <file>` if given, else `<objective>.plan.md` next to the objective. A `-plan` file
that exists and isn't a plan (your notes, say) is replaced only if you answer yes to `Replace it? [y/N]`. **n** offers to revise: you say what should change, the
change goes into the objective (in the same chat), and after `/save` the plan is made again. `-yes` accepts without
asking. Running plan mode again on an objective whose plan is up to date just shows the summary.

## Changing the objective: the plan is updated

**Edit the objective, not the plan.** The plan works like a lockfile (`package-lock.json`): plan mode keeps it in step
with the objective, and you review what changed. Either edit the objective file and run plan mode again on it, or
answer **n** to `Run now?` and **Y** to `Edit objective? [Y/n]`: the chat reopens, the model recaps the objective and
asks what to change (you can ask for plan changes too, like "split t3"; they go into the objective), and after `/save`
the plan is updated:

```
Updating the plan objective.plan.md for the changed objective ...

### t3: Write game.js: movement, food, scoring, pause key
reason: the objective now asks for a pause key (P)
...

Plan 2 (Nibbles): 1 changed, 1 added, 4 kept
  = t1  Create index.html             done, skipped
  ~ t3  Write game.js  (after t1)     done, runs again (changed)
        why: the objective now asks for a pause key (P)
  = t4  Test gameplay  (after t3)     done, runs again after t3
  + t6  Add a high-score table        new
        why: the objective asks for a top-5 list
Next run: 2 skipped, 4 run.
Accept this update? [Y/n]:
```

- The planner keeps (`=`), changes (`~`), adds (`+`) or removes (`-`) tasks. A kept task is copied exactly, so if it was
  done it stays done. Changed and added tasks are shown in full above the summary.
- **What the next run does** is shown on the right. A run skips done tasks only up to the first task that is changed,
  added or not done; every task after it runs again. Changes near the end of the plan cost less.
- **Before you accept, each done task that would run again only because an earlier task runs is asked about:**
  `t4: Test gameplay (done in run 0001) runs again after t3. Run it again? [Y/n]`. The default is yes for a task in the
  working directory (an earlier task changed, so its result is likely out of date) and **no for an `effects: external`
  task** (running it again repeats the email or the trade). A no writes `keep done: not re-run after t3 changed (plan
  version 2)` into the task: the task is skipped from then on, until it changes itself. `-y` asks nothing: workdir
  tasks run again, and external ones are asked at run time. The questions come before the summary, so the summary
  (and its `Next run` line) shows the plan as you answered.
- **Removing a task undoes nothing:** files it made stay. If they should go, say so in the objective and the planner
  adds a task that removes them.
- The plan keeps its `plan_id` and gets the next `plan_version`, so its run history stays with it. While a run of the
  plan is going, it can't be updated (plan mode says so).
- **n** works as for a new plan: say what to change, `/save`, and the update is made again.
- Plan mode reads the run history from `stateDir` (default `~/.minagent`): use the same `stateDir` in plan mode as in
  auto mode, or the update won't know what is done.
- To start from scratch instead, delete the plan file (its run history is then left behind).

Example: [`examples/objective-example.plan.md`](../examples/objective-example.plan.md), made from
[`examples/objective-example.md`](../examples/objective-example.md). By default a plan sits next to its objective, named
`<objective>.plan.md`.

## The shape

```markdown
---
format: minagent-plan/v1
plan_id: 7f3a9c1e5b2d8046
objective: objective.md
objective_hash: sha256:3f2a…
plan_version: 4
---

# Plan: Write a review paper on X, Y and Z
An optional summary.

## Objective
### Objective
Write a review paper on X, Y and Z.
### Instructions
- Peer-reviewed sources from 2015 on.
### Context
The audience is grad students.

## Assumptions
- What the planner had to guess because the objective didn't say.

## Tasks

### t1: Survey the literature on X
needs: academic search (a paper-search or web-search tool), PDF reading
done when: notes/x.md lists ≥15 sources, each with a one-line finding

What to do, in as many lines as it takes.

### t9: Submit to the preprint server
depends: t8
effects: external
gate: ask before running (publishes under your name; can't be undone)
needs: a browser or the server's API, logged in as you
done when: the submission ID is in submission.md

What to do.
```

### Header

| Key | Meaning |
|---|---|
| `format` | `minagent-plan/v1`; a file without it is read as v1; an unknown value is an error |
| `plan_id` | the plan's identity: written once by plan mode, kept by updates. Auto mode finds the plan's earlier runs by it, so moving or renaming the file keeps its history. One word (no spaces). A plan without one is known by its path |
| `objective` | the objective file this plan was made from, relative to the plan |
| `objective_hash` | the objective's fingerprint when the plan was made; if the objective's fingerprint changes, plan mode treats the plan as stale |
| `plan_version` | 1 for the first plan, +1 for each update |

All optional. `objective`, `objective_hash` and `plan_version` record where the plan came from, for plan mode; auto
mode ignores them and uses only `plan_id`, and a hand-written plan may
leave the whole header out. An unknown key is reported and ignored.

### Objective

`## Objective` holds the objective the plan was made from, copied word for word by Go (not retold by the model), with
its headings two levels down (`# Instructions` → `### Instructions`). Every worker in a run sees it, so your
instructions and context reach the run without the objective file. Editing this copy by hand is fine: what runs is the
plan. Optional in a hand-written plan. Inside it, headings of level 3 or deeper belong to the copy; `## Objective` itself
is recognized only at level 1 or 2.

### Tasks

Each task is a `### tN: title` heading under `## Tasks`, then optional field lines straight under it, in this order,
then a blank line and the body:

| Field | Meaning |
|---|---|
| `depends: t1, t2` | tasks that must be done first |
| `reason:` | why this plan version added or changed the task (only on those) |
| `keep done:` | you chose not to run this done task again when an earlier one changed: it is skipped until it changes itself (plan mode writes it) |
| `effects: external` | the task acts outside the working directory (a trade, an email, a submission): it can't be checked for drift, once done it never runs again without your yes (default no), and each action gets a key so a resumed run can't repeat it |
| `gate:` | why the task must ask you before it runs |
| `needs:` | the capabilities it needs, in plain words: tasks don't name tools |
| `done when:` | how to tell the task is done |

- **IDs are never renumbered or reused.** A task without an ID gets the next free number.
- A task's **definition** is everything except `reason` and `keep done`: changing it marks the task changed for the next run.

## Writing or tweaking one by hand

**Fixed for you** (each fix reported with its line number): a known heading at the wrong level or spelled loosely
(`### Tasks`, `## tasks:`, `#Plan: x`); an unknown level-1 heading (`# Notes` → `## Notes`); `-    item` → `- item`; a
line straight after a bullet, not indented; task headings in other spellings (`## t2: x`, `### T2 - x`, `### Task 2: x`);
bullet tasks under `## Tasks` (become `### tN:` tasks); a task without an ID; field lines in another case, with `-` or
`_` for spaces, or in another order (`Done-When:`, `Depends On: task1`); a code block left open.

**Errors:** an empty file, larger than 1 MB, or not UTF-8; bad or unclosed front matter, an unknown format; the same
section twice; two tasks with the same ID; a task heading outside `## Tasks`; text before the first heading.

**Ready to run** (checked before a plan is saved or run; every problem reported at once): at least one task and no more than the limit; every task has an ID `tN`
(unique) and a title; `effects` is `external` if present; every `depends` entry names another task in the file, and
there are no loops.
