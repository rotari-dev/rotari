# Plan: `rotari add --pending-limit`

Created: 2026-12-24 (before implementation)
Status: Accepted 2026-12-24 (the user chose a public option, D1).

## Purpose

`rotari probe-hosts` must not let a busy node hold a round: a probe job the
scheduler has not started within the pending limit is removed. On Slurm it
uses `--deadline`; PBS, LSF, and Grid Engine have no reliable equivalent
(see the [probe-hosts executors plan](../2026-12-24-probe-hosts-executors/plan.md)).
probe-hosts submits through `rotari add`, so the limit has to be a property
of the job that `add` records and the runner enforces.

## Scope

- `rotari add --pending-limit DURATION` (a Go duration, at least 1m, at
  most 30 days): a job's limit on how long it may wait in the scheduler's
  queue after rotari submits it. Recorded in the queue entry and the job
  spec as `pending_limit`, beside `timeout`; part of the job's definition
  where `timeout` is (equality, export, job files).
- Executors: slurm, pbs, lsf, sge. Refused with `local` and `ssh`, which have
  no queue, at `add` and at `run` (a queue entry may meet another executor).
- The runner's scheduler wait loop (`waitForSchedulerResult`): when the job
  has a limit, its wrapper has not started, and every state the scheduler
  reported for it was pending, it cancels the job through the executor's
  cancel once `submitted_at` plus the limit has passed, and the job fails
  with "not started within its pending limit of D; rotari cancelled it"
  and no host. A reattached runner counts from the recorded `submitted_at`.
  A job that starts before the cancel takes effect runs normally.
- Jobs waiting in rotari (concurrency limits, dependencies) do not count:
  the clock starts at submission to the scheduler.
- `rotari change --pending-limit` edits it, as `--timeout`.
- Interfaces: CLI (`add`, `change`, `show` of a job), job files and
  `export`, MCP `add` / `change` (generated from the CLI schema), the
  Python client (generated), Web (the job page shows it as it shows
  timeout).

## Non-goals

- A pending limit for jobs waiting in rotari.
- Using the scheduler's native features (`--deadline`, LSF `-ptl`): one
  rule, enforced by rotari, for every scheduler.

## Decisions

- **D1. Public option** (the user, 2026-12-24) rather than a reserved tag
  only probe-hosts writes.
- **D2. Failure cause.** The job's failure is an error with no host, not a
  timeout (exit 124 is rotari's run timeout), so `--failed` selects it and
  `host-report` counts it against no host.
- **D3. Arrays.** Each task is cancelled on its own, through the same
  cancel path a task's `rotari cancel` uses.

## Tests and validation for completion

- Unit tests of the wait loop with a fake clock: cancelled after the limit
  while pending; not cancelled once running; reattach counts from
  `submitted_at`.
- Conformance (new RUN contract): a fake PBS whose job stays queued is
  cancelled after `--pending-limit 1m` (fake clock or a short limit
  allowed only in tests), fails with the message, and `--failed` selects
  it; `add --pending-limit` with local or ssh is refused; `change` edits it.
- `scripts/check.sh`.
