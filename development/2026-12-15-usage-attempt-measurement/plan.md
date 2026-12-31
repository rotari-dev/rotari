# Plan: One Shared Measurement of an Attempt, Tolerant of One Bad Attempt

Created: 2026-12-15
Status: done. Implemented on 2026-12-15 (all phases); see
[work-log.md](work-log.md). Follows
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

Adopted the recommendation on 2026-12-15 when the user asked to implement all
plans: D1 to D5 as written, with the refinements under "As implemented".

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

## As implemented

- **D1.** [`jobstatus.RunUsage`](../../internal/jobstatus/measure.go)
  measures every attempt of one run (`Measure`, or `MeasureRead` with the
  `Attempt` a caller already read) and reads the run's end once, on first
  need; `MeasureResultAttempt` measures a carried result's origin attempt and
  `SumUsage` totals. `usage.ScanAttempts`, `usage.LoadHistory`,
  `show --json` (`showJSONAttempts`), and the Web run loader (`loadAttempts`,
  `carriedUsage`, run totals) all call it. `usage.MeasureAttempt`,
  `AttemptInput`, and `SumMeasurements` are gone; the outcome constants live
  in `jobstatus` and `usage` re-exports them.
- **D2.** A started attempt that cannot be measured is still an attempt (and
  failed when it failed) but adds no time: `usage` counts it in each group's
  `unmeasured`, lists it in `unmeasured_attempts` with the reason, warns
  (naming the first three), and prints `3 (1 unmeasured)` in `ATTEMPTS`;
  `show --json` gives the attempt's `usage_error` and the job's
  `usage.unmeasured_attempts`; the run page shows the count in its summary
  and the reason in the job row; the Usage page shows the warning, counts,
  and the reason in the attempt list. Reasons are bounded to 300 bytes and
  control characters are replaced. Estimates skip unmeasured attempts. A
  run-level problem (an unreadable or invalid summary) still fails `usage`,
  as before; only per-attempt problems are tolerated.
- **D3.** The run's end is the summary's `finished_at`, or for a run that
  `unlock` released without a summary, `context.json`'s recovery time. A
  finished attempt without a finish time, and a still-running attempt of an
  ended run (outcome `unknown`, not running), end there with
  `end_estimated` (groups count `estimated_ends`). A running attempt, or an
  estimated end, before the start is zero time. A recorded finish before the
  start stays unmeasured. The outcome of a still-running attempt in an ended
  run is taken from the attempt only, not the run summary's result.
- **D4.** Rather than clearing the job's environment, which would change
  what local jobs see (`srun` inside an allocation needs `SLURM_*`), the
  local wrapper (`LocalStatusWrapperScript`) hides the inherited scheduler
  variables that detection reads, and an inherited `CUDA_VISIBLE_DEVICES`
  inside an allocation, during detection only and restores them before the
  command. Variables the job's own environment sets (`--env`) are still read,
  which keeps RES-36/RES-37's local simulations of scheduler detection.
  Scheduler executors' wrapper scripts are byte-identical to before.
- **D5.** `LoadHistory` reads successful attempts that started within 90 days
  (`HistoryWindow`), does not open a run that finished earlier, and keeps a
  finished run's samples in the process, keyed by its summary's finish time,
  modification time, and size, bounded to 20000 runs. The cache helps the
  Web server and MCP; a CLI `run --dry-run` reads at most 90 days of runs
  but does not persist the cache, since readers do not write state.
- **CLI-42.** Every built-in key (`project`, `script`, `stage`, `job-name`,
  `run-id`, `job-id`) warns when a counted job has a same-named tag, and
  `tag_keys` no longer lists it. (`d3cea7fb` had only made the missing-key
  warning name the built-in keys.)
- `TestUsageCountsResourceHoursByTagAndProject` now waits for the retried
  attempt's `status.json` to say `running`, not for its wrapper process.

Contracts: CLI-45 (new), RES-38 (new); CLI-38, CLI-39, CLI-42, CLI-43,
RUN-31, and WEB-80 updated.
