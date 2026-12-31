# Plan: Usage budgets

Created: 2026-12-24 (before implementation)
Status: active. Phases 1 and 2 are implemented (see "As built"); the user approved
them on 2026-12-24. Phases 3 and 4 are not started and await the user.
Remaining: phases 3 and 4, which await the user.

## Purpose

An unattended loop, such as an agent that reads a run's results and starts the
next one, can use a cluster without end. `[concurrency.LEVEL]` (RUN-38) bounds
how much runs at once and `rotari usage` reports what was used; nothing stops
work once a set amount is used. A budget does: "this project may use 500
GPU-hours, each idea 200, and no more than 50 in 7 days".

A budget guards against accidents. It is not a security boundary: whoever can
edit the config, as an agent running as the same user can, can raise it. It
counts only what rotari ran.

## Decided with the user (2026-12-24)

1. **What happens at the limit is an option**, not one fixed behavior.
2. **Both totals and rolling windows** ("200 in all", "50 in the last 7 days").
3. **Four quantities:** GPU-hours, CPU core-hours, summed wall time, and the
   number of started attempts.
4. **An unknown count stops new starts.** When a budget needs a count that a
   counted attempt did not record, rotari cannot tell what was used, so it
   starts nothing more and says to give `--assume-gpus` / `--assume-cpus`.

## Proposed decisions

### A. Configuration: `[budget.LEVEL]`

```toml
[budget.project]
gpu_hours = 500            # in all
attempts = 2000
on_limit = "stop"          # stop (default), cancel, or wait
since = "2026-12-24"       # count attempts started from this day (optional)

[budget.project.per."7d"]  # rolling window
gpu_hours = 50

[budget.project.tag.idea]  # each value of the tag idea
gpu_hours = 200
```

- Levels are `global`, `basedir`, `project`, and `run`, each allowed in the
  same files as its concurrency level (RES-39), so `--config` cannot skip a
  level above the run. All levels apply together.
- Quantities are `gpu_hours`, `cpu_hours`, `wall_hours`, `attempts`: positive
  numbers, `attempts` whole. An unknown key is an error.
- `since` lets a budget begin in a project with history, whose older attempts
  may have unknown counts, and starts a new budget period without deleting
  runs.
- Jobs without the tag are not limited by a tag budget; pair it with a
  project total, since a loop chooses its own tags.

### B. `on_limit`

| Value | Jobs not submitted | Submitted, not started | Running | The run |
| --- | --- | --- | --- | --- |
| `stop` | end unstarted | cancelled | go on | ends failed when they finish |
| `cancel` | end unstarted | cancelled | cancelled | ends failed |
| `wait` | held | cancelled and held again | go on | stays active until there is room |

- Cancelling submitted jobs that have not started is needed for any of these
  to work: without a concurrency limit, a run submits every ready job at once,
  while used hours are still 0. A check at submission alone would let the
  whole queue through.
- What `stop` can exceed the budget by is therefore what running jobs still
  use. There is no estimate or reservation in the first version.
- A job that ends unstarted fails with an error naming the budget, a failure
  kind of its own (`budget`), no node, and no automatic retry. `retry` runs it
  after the budget is raised. It must not count as a failure of a host.
- With several exceeded budgets, the strictest applies: `cancel`, `stop`,
  `wait`.
- Unknown counts (decision 4) act as `stop` even under `cancel` and `wait`:
  running work is not thrown away over a missing count, and waiting would
  never end.

### C. Counting

- Attempts are measured by `jobstatus.RunUsage`, as `rotari usage` does, up to
  now for running ones. Carried results add nothing. `usage` and budgets must
  give the same number.
- Submitted attempts not yet started count as attempts, so `attempts` is
  exact, not overshot.
- A window counts the part of an attempt's time inside it, not whole attempts
  by start time; otherwise a long job started 8 days ago would count nothing
  in a 7-day window. `usage --since` selects by start time, so the documents
  must say that the two differ.
- An attempt that cannot be measured, or a run that cannot be read, is an
  unknown count.
- Finished runs are cached; only active runs are read again at each check.

### D. Deleting runs must not refund a budget

`rotari delete` removes the attempts that usage is measured from. While a
budget could count them, deleting a run would free its hours, so a loop that
cleans up after itself would never reach the limit. `delete` therefore first
writes the run's measured usage (per attempt: start, end, counts, tags) to a
record at the levels above the run, and fails if it cannot. Which record,
and whether it is written when no budget is set, is settled in phase 1. Moving
or removing a run directory by hand is outside this.

### E. When budgets are read and checked

- Unlike concurrency limits, budgets are read again at each check, so raising
  one reaches a waiting run and lowering one reaches an active run. An
  invalid edit stops new starts with the error; it never means "no budget".
- The coordinator checks before each submission and about once a minute.
- `run`, `retry`, and `run --dry-run` check before starting: when a budget is
  used up, they refuse, naming the budget, used and allowed amounts, and the
  file (`wait` starts and holds).
- Checks happen under the level's lock, as concurrency limits do, so two runs
  cannot both take the last attempt.

### F. Interfaces

- `rotari status` and `status --json`: each budget, used, allowed, and what
  remains, beside `Limits:`.
- `show` and the Web run page: why a job did not start.
- Web usage page: budgets with their use. Editing stays in the config editor.
- MCP: `status` and `run` errors carry the same facts, so an agent can stop
  or report instead of retrying.
- Notifications: the run's end already reports a failure; its payload names
  the budget.
- Python client: the new `status` fields and failure kind.

## Consequences to document

- A CPU-only local job without `CUDA_VISIBLE_DEVICES` has an unknown GPU
  count, so under a `gpu_hours` budget it stops later jobs unless it was added
  with `--assume-gpus 0`. `run --dry-run` should warn beforehand about jobs
  whose count may be unknown; whether it can do so reliably is open.
- Usage is allocation times wall time, not utilization or the site's billing.

## Non-goals

Per-user quotas, money, estimating a job's use beforehand, stopping work that
rotari did not start, and scheduling new runs when a window frees.

## Phases

1. Config, counting, the record kept by `delete`, and `status`: budgets are
   shown but not enforced, and `usage` and budget totals are compared. A
   config with a budget must not reach users in this state, so phases 1 and 2
   are released together.
2. `stop`: refusal at start, the check before submission, cancelling
   not-started jobs, the failure kind; contract and conformance tests.
3. `cancel` and `wait`.
4. Web page, MCP, Python client, and guides.

## Tests and validation for completion

Conformance through the binary with fake schedulers, over: plain jobs, array
tasks (native and one by one), matrix members, automatic retries, resubmits,
carried results, dependents of an unstarted job, two concurrent runs, an
interrupted and continued run, each level, tag budgets, windows, an unknown
count, a deleted run, and raising a budget during a run. Before release, a
real Slurm check that pending jobs are cancelled and running ones are not.

## As built: phases 1 and 2

- `on_limit` accepts only `"stop"` until phase 3; any other value is an error,
  not a fallback.
- `[budget.run]` is read when the run starts, from its merged config, and
  takes no `since`. The levels above it are read again during the run.
- The coordinator looks every 5 seconds whether submitted jobs must be
  stopped (the plan said about a minute). It reuses what it read for the
  longer of 2 seconds and 20 times the reading time, so a large history
  slows the checks rather than loading the file system. Finished runs are
  cached per process: each coordinator, `run`, and `status` reads all counted
  history once.
- Only `attempts` takes the level's lock, with a journal
  (`<level>/budget/attempts.jsonl`). Hours are read without one: two runs may
  both start a job just before the hours run out, as one run may.
- Refused tasks are left out of a native array, which is still submitted as
  one.
- `delete` writes `<basedir>/budget/deleted.jsonl`, only while a budget above
  the run level counts the project. Runs deleted before a budget is set are
  not counted. `delete --all` and deleting the project write it too.
- A stop request (`unstarted_stop.json` in the attempt) is carried out by the
  scheduler wait that the pending limit uses. That wait now also rewrites the
  attempt's `status.json`; before, accounting's `CANCELLED` hid the reason on
  Slurm, for `--pending-limit` too.
- `run --dry-run` does not warn beforehand of jobs whose count may be
  unknown; the documents explain `--assume-gpus 0`.
- Not covered by a budget test: matrix members, resubmits, and two hosts
  coordinating at once.
- Checked on a real Slurm (19.05.5) on 2026-12-25: a pending job and a pending
  native array were cancelled, and the running job finished.
