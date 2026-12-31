# Plan: CPU and Resource Metrics in Usage

Created: 2026-12-14
Status: done. Implementation complete; `scripts/check.sh` passes, including the
race-enabled suite. The Usage page and
attempt-history report are implemented in
[Usage in the Web UI](../2026-12-14-usage-web-ui/plan.md); this plan extends
that report beyond GPU-focused comparisons.

## Problem

`rotari usage` and the Web Usage page currently report wall time and recorded
GPU hours. That works for GPU experiments, but makes the view feel specific
to one kind of workload and leaves CPU-heavy preprocessing, evaluation, and
other jobs harder to compare.

Add a selectable resource metric to the Usage chart and report CPU allocation
time alongside the existing wall and GPU measures. Be precise about what the
CPU number means: this plan proposes **CPU core-hours allocated**, not CPU
time actually consumed by processes.

## Findings

- The shared `internal/usage.Group` and `Attempt` report types currently
  contain `wall_seconds`, GPU counts and source, and GPU hours, but no CPU
  allocation count or CPU-hours field.
- `internal/executor.detectGPUsShell` records GPU allocation evidence from
  scheduler/job environment variables and an explicit fallback. It does not
  currently record CPU allocation evidence.
- There is no single portable CPU-allocation value to infer from a machine's
  visible processors or from thread variables such as `OMP_NUM_THREADS`.
  Those values do not necessarily describe the CPU resources allocated to a
  job.
- Official Slurm `sbatch` documentation defines `SLURM_JOB_CPUS_PER_NODE` as
  the CPU count available on each allocated node, including compressed
  forms such as `72(x2),36`; sum those entries without multiplying the node
  count again. IBM LSF documentation defines `LSB_DJOB_NUMPROC` as the
  number of processors (slots) allocated to the job. The sources checked for
  PBS expose vnode/nodefile or per-node values without a verified portable
  total-core interpretation, and SGE slot-to-core semantics were not
  established; those executors remain unknown unless `--assume-cpus` is set.
- An attempt's wrapper-owned `status.json` is the existing per-attempt
  record for times and GPU facts. Attempts predating any CPU-count change
  cannot be assigned a reliable count retroactively.
- Usage aggregation is shared by the CLI and `/api/usage`; the page renders
  the report. Queue duration estimates are elapsed-time predictions, not
  allocated-resource predictions.

## Proposal

Keep the existing Usage table and JSON report, and make the chart's displayed
measure selectable:

```text
Usage      Group by [idea ▾] then [project ▾]    Window [30 days ▾]
           Measure [Wall time ▾]                [ ] successful attempts only

Wall time by idea and project
I-14 / asr    ████████████████████  31h20m
I-14 / tts    ███████████           17h05m

JOBS  ATTEMPTS  FAILED  WALL  CPU CORE-HOURS  CPU UNKNOWN  GPU HOURS  GPU UNKNOWN
...
```

Measure choices are wall time, CPU core-hours, and GPU hours. Wall time is the
default because it is available for every started attempt. For CPU and GPU
measures, plot only hours whose resource count is known; report the count of
jobs/attempts and wall time with unknown counts separately. Do not plot
unknown-resource wall time as though it were CPU-hours or GPU-hours, and do
not add wall, CPU, and GPU measures into a purported total.

For each attempt with a trustworthy CPU allocation count, compute:

```text
CPU core-hours = allocated CPU cores × elapsed wall seconds / 3600
```

This is reserved/allocated capacity over elapsed time. It is not a
measurement of processor utilization. An attempt with no known allocation
count remains included in wall time and is marked CPU-unknown; never infer
one CPU from a local machine, a thread setting, or a scheduler option that
does not prove the actual allocation.

Store the resolved CPU count and its source with the attempt, following the
GPU record's precedence and fallback conventions. A proposed
`add --assume-cpus N` supplies an explicit fallback only when no trustworthy
allocation source is available. It records an accounting assumption; it
does not request or reserve CPUs from a scheduler. On SSH and ordinary local
jobs without reliable allocation evidence, leave the count unknown unless
the user supplied the fallback.

The CLI and JSON report expose CPU core-hours and CPU-unknown values beside
the existing wall/GPU values. The Web chart's selected measure is kept in
the URL; the page continues to render the shared API report and does not
recompute usage. Existing GPU fields and their meaning remain unchanged.

## Decisions

- **D1. What “CPU time” means.** Recommended: call the measure
  **CPU core-hours** and calculate allocated cores × elapsed wall time.
  Alternative: process CPU time from user/system accounting. That answers a
  different utilization question and is not reliably available across
  executors and operating systems.
- **D2. Chart default and options.** Recommended: default to wall time, with
  wall time, CPU core-hours, and GPU hours selectable. Keep the choice in
  the Usage page URL. The CLI and JSON include all measures, so selecting a
  chart metric does not hide report fields.
- **D3. CPU allocation sources.** Support verified Slurm
  `SLURM_JOB_CPUS_PER_NODE` totals (including compressed multi-node values)
  and LSF `LSB_DJOB_NUMPROC`. Keep PBS/Torque and SGE unknown because the
  checked values do not prove a portable total CPU-core count. Do not treat
  `OMP_NUM_THREADS`, host CPU count, affinity alone, or executor-option text
  as proof of the scheduler's allocation.
- **D4. Unknown allocations and fallback.** Recommended: record no count
  unless a source is verified; add `--assume-cpus N` as the explicit
  fallback, taking detected values first. Validate a positive count and
  document that the flag neither reserves CPUs nor changes concurrency.
- **D5. Attempt record.** Recommended: add `cpus` and `cpus_source` to the
  wrapper's attempt status, with `cpu_hours` in usage JSON. Use a source
  value such as `assumed` for the fallback. Preserve old records as unknown;
  do not migrate them using guesses.
- **D6. Unknown values in the report.** Recommended: mirror GPU accounting
  with CPU core-hours, outcome splits, CPU-unknown jobs, and the wall time
  spent by attempts whose CPU count is unknown. A known zero is distinct
  from unknown, though CPU allocation should normally be positive.
- **D7. Chart treatment of unknown counts.** Recommended: keep unknown
  allocation counts and their wall time visible as separate annotations or
  summary values, not as segments on the CPU/GPU-hours scale. This avoids
  visually adding values with different units.
- **D8. Duration estimates.** Keep current duration estimates in elapsed
  time. Estimating CPU core-hours would require a trustworthy CPU count for
  the target jobs and a clear statement about scheduler allocations; leave
  it out of this scope.

## Scope

- Research and implement trustworthy CPU allocation detection for supported
  wrappers, including single- and multi-node cases.
- Add an optional per-job CPU fallback through applicable `add` and
  `change` interfaces, copy/import/export and workflow manifests, and the
  Python client if those paths expose the equivalent GPU fallback.
- Expose the resolved count to the job through a documented variable, with
  the same protections against inherited or user-supplied values as the GPU
  variables.
- Record per-attempt CPU count/source and calculate CPU core-hours in the
  shared usage collector.
- Add CPU totals and per-outcome splits to CLI tables/JSON and the shared Web
  API response; add a chart metric selector and readable unknown-count
  indicators to the Web Usage page.
- Update contracts, contract status rows, conformance tests, CLI/Web docs,
  environment-variable docs, manifests, generated client/schema references,
  and architecture docs as applicable.

## Non-goals

- Measuring process CPU utilization, user CPU seconds, system CPU seconds, or
  energy/power use.
- Inferring or reserving scheduler resources from `--executor-option`.
- Treating CPU core-hours, GPU hours, and wall time as additive or directly
  interchangeable.
- Changing job selection, scheduling concurrency, or elapsed-time estimates.
- Guessing CPU counts for historical attempts, SSH jobs, or local jobs.
- Adding per-day/time-series charts in this change.

## Implementation phases

1. **Verify allocation evidence.** Inspect official scheduler documentation
   and, where possible, scheduler integration fixtures for CPU variables,
   units, node aggregation, unset/zero meaning, and task/step differences.
   Record the supported precedence and explicit unsupported/unknown cases.
2. **Model the fallback.** Add and validate the job-level CPU assumption;
   preserve it through mutation, copy, manifests, arrays/matrices, generated
   CLI metadata, and the Python API. Ensure it is excluded from fingerprints
   and never presented as a resource reservation.
3. **Record per-attempt facts.** Extend the common wrapper to detect CPU
   allocations, apply the fallback only when detection is unavailable, expose
   a resolved CPU-count variable to commands, and persist the count/source.
   Cover clean-environment execution, invalid input, multi-node cases, and
   SSH's separate wrapper behavior.
4. **Aggregate CPU core-hours.** Extend `internal/usage` without changing
   existing GPU and wall semantics. Count all started attempts, including
   retries and failures; omit carried results; report running attempts
   through the computation time; keep unknown counts distinct from zero.
5. **Present the measures.** Extend CLI text/JSON and `/api/usage`; add a URL
   backed wall/CPU/GPU chart selector and unit-correct unknown indicators.
   Preserve existing URLs and behavior when the new metric parameter is
   absent.
6. **Contracts and docs.** Add contract IDs/status rows and conformance
   coverage for the new user-visible behavior. Update CPU count, CLI, Web,
   manifest, environment-variable, and architecture documentation.
7. **Validate end to end.** Run targeted wrapper and usage tests, all
   affected CLI/server/Web/Python checks, the relevant conformance suites,
   and visual checks of the Web chart in light/dark and narrow/wide layouts.

## Acceptance criteria

- The wall-time report and existing GPU totals are unchanged for the same
  attempt history.
- CPU core-hours are calculated only for recorded CPU counts; unknown and
  known-zero data are distinguishable in JSON and UI.
- Every supported scheduler source has a test for its units and scope,
  including multi-node allocations; unsupported/ambiguous cases remain
  unknown rather than being multiplied or guessed.
- A detected count takes precedence over `--assume-cpus`; the fallback is
  preserved across supported job-definition interfaces but does not affect
  fingerprints or scheduler requests.
- Per-outcome CPU totals agree with their sum, attempt-level CPU hours agree
  with the count and wall duration, and retries/failures are counted once
  per started attempt.
- CLI output, `/api/usage`, and the Usage page agree on the same fixtures.
  Switching chart measures changes the unit and values, not the underlying
  report or grouping.
- Old attempts without CPU metadata continue to contribute wall time and
  appear as CPU-unknown.

## Validation matrix

- **Wrapper:** scheduler environment sources, precedence, no allocation,
  multi-node forms, invalid/missing values, explicit fallback, and detected
  value over fallback.
- **Job-definition interfaces:** add/change/clear, copy, import/export,
  manifests (including per-member overrides), arrays/matrices, Python API,
  environment sanitization, and fingerprint stability.
- **Usage collector:** successful, failed, cancelled, running, unknown,
  retries, old attempts, known and unknown counts, distinct grouping,
  success-only filtering, and per-attempt JSON.
- **Conformance:** CLI contract for CPU core-hours and fallback; Web API
  parity and invalid inputs; project-page Usage chart measure selection.
- **Web UI:** wall/CPU/GPU chart switching, URL persistence, unit labels,
  unknown counts kept off resource-hour scales, and light/dark/narrow
  screenshot checks.
