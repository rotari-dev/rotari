# Plan: One Shared Measurement of an Attempt, Tolerant of One Bad Attempt

Created: 2026-12-15
Status: Proposed; not started. Follows
[run page usage](../2026-12-15-run-page-usage/plan.md) and
[GPU time by tag](../2026-12-14-gpu-time-by-tag/plan.md).

## Problem

An attempt is measured by four readers with four error policies:
`usage.readAttempt` (fails the whole report), `jobstatus.ListAttempts` facts
(swallows read errors), `web.loadAttempts` (stores `UsageError`, then the
run total silently omits it), and `web.carriedUsage`. Bugs found on
2026-12-15 (see [ISSUES.md](../ISSUES.md)):

- a finished attempt without a finish time (OOM-killed, NODE_FAIL,
  `OutcomeUnknown`) fails `usage`, every dry-run and queue estimate in the
  basedir (`LoadHistory`), and `show --json`;
- a node clock ahead of the reader fails a running attempt the same way;
- attempts of an interrupted run count as running forever;
- local jobs inside a Slurm allocation claim the allocation's GPUs/CPUs.

## Decisions to confirm

- **D1. `jobstatus.MeasureAttempt`** reads an attempt through the shared
  chain, including the run's outcome, and returns a measurement or a
  per-attempt problem. `usage`, `show --json`, the run page, and carried
  usage all call it.
- **D2. One bad attempt is reported, not fatal.** The report and estimates
  count it as `unmeasured` with its reason (shown in CLI, JSON, Web totals
  as "N attempts unmeasured"); `show --json` carries the reason per attempt.
  This keeps errors explicit without breaking every project.
- **D3. End time when missing**: for an attempt of a run that has ended, the
  run's finish time, marked `estimated`; for a running attempt whose start is
  after the reader's clock, zero elapsed, not an error.
- **D4. Local executor** clears inherited `SLURM_*`/scheduler GPU and CPU
  variables before detection, so a local job reports its own (or the
  assumed) count.
- **D5.** `LoadHistory` reads only a recent window (for example 90 days) and
  caches per run, to bound NFS reads on every dry-run.

## Phases

1. Tests for each bug above (fail first).
2. `MeasureAttempt`; switch the four readers.
3. D2 presentation in CLI, JSON, Web Usage, run page.
4. D4 in the wrapper; D5.
5. CLI-42 shadowed-tag warning for every built-in key; contracts and
   `docs/USAGE.md`.
