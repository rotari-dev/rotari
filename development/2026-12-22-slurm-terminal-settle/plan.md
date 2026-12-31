# Plan: Wait for the wrapper before settling a job from a terminal queue state

Created: 2026-12-22
Status: done. Implemented 2026-12-22; decided with the user the same day.

## Purpose

Resolve "Slurm now settles a job from squeue's terminal state before the
wrapper's status or accounting is visible". In
[internal/executor/scheduler_shared.go](../../internal/executor/scheduler_shared.go)
`resolveMissingSchedulerState` settles at once when the queue reports a
terminal state (`queueAnswered && lastQuery.Terminal`), so an NFS attribute
cache or slurmdbd lag loses the real exit code, hosts and wrapper figures.

## Decision

Wait up to the scheduler's existing accounting wait (`AccountingWait`, 60 s
for Slurm, PBS, LSF and SGE) for the wrapper's status or accounting before
settling from the queue's terminal state; if neither appears, settle from
the queue state as now.

## Approach

- Settle from `lastQuery.Terminal` only once `accountingDeadline` has passed;
  before that keep polling (the wrapper and accounting are read on each
  pass). At the deadline the queue's terminal state still wins over the
  generic "unavailable" result.
- Check the fake schedulers in tests and conformance for jobs that now take
  up to 60 s longer to settle (jobs that never wrote a wrapper status);
  shorten the wait in those fixtures through the existing test hooks rather
  than slowing the suite.

## Validation

- Unit test: a terminal queue state with the wrapper status appearing a few
  polls later settles from the wrapper (exit code, hosts); without it, it
  settles from the queue state after the wait.
- Scheduler integration tests in CI exercise the real schedulers.
- Docs where settling is described (scheduler/executor docs), contract row
  if one covers it, fragment.

## Remaining

None.
