# Work log

## 2026-12-15 18:55:48 +09:00 — ecc1bf51

### Change

The local executor's wrapper (`executor.LocalStatusWrapperScript` and its
log-forwarder variant, used by `internal/executor/local.go`) hides the
scheduler variables a local job inherits from an enclosing Slurm, PBS, LSF,
or SGE allocation from GPU/CPU detection, and an inherited
`CUDA_VISIBLE_DEVICES` inside an allocation, then restores them before the
command starts. Variables the job's own environment sets are still read.
Scheduler wrappers (`StatusWrapperScript*`, array wrappers) keep the same
script. New contract RES-38; `docs/RUNNING.md` updated; unit test
`TestLocalWrapperDoesNotRecordAnEnclosingAllocation` and conformance test
`TestLocalJobsInsideAnAllocationRecordTheirOwnCounts`.

### Reason

Plan decision D4: a local job inside an allocation recorded the whole
allocation's GPUs and CPUs as its own, under source `slurm`, overriding
`--assume-gpus`.

### Plan impact

D4 adopted with a refinement: the variables are hidden from detection only,
not cleared from the job's environment, since jobs inside an allocation may
need them (for example `srun`); job-set variables stay readable, which keeps
RES-36/RES-37's local simulations of scheduler detection.

### Validation

- `TestLocalJobsInsideAnAllocationRecordTheirOwnCounts` failed on the
  pre-change code (every job recorded `8 slurm, 64 slurm`) and passes after.
- A dump of `StatusWrapperScriptWithDestinations`, `StatusWrapperScript`,
  `StatusWrapperScriptWithLogForwarder`, and `schedulerArrayWrapperScript`
  output is byte-identical to `main` at `b112dd76`.
- `go test ./internal/executor` and `go test ./conformance/01-resolution/...`
  passed (with the next commit's tree).

### Remaining

None.

## 2026-12-15 18:55:48 +09:00 — 6ac06072

### Change

Added `jobstatus.RunUsage` (`internal/jobstatus/measure.go`): it measures an
attempt through the shared status chain and its run's end (summary
`finished_at`, or `unlock`'s recovery time), and returns a measurement or
the reason it cannot. `usage.ScanAttempts`, `usage.LoadHistory`,
`show --json`, the Web run loader, and carried usage now all use it;
`usage.MeasureAttempt`, `AttemptInput`, and `SumMeasurements` were removed
in favor of `jobstatus.SumUsage`. Unmeasured attempts appear in `usage`
(warning, `unmeasured`, `unmeasured_attempts`, `ATTEMPTS` cell), in
`show --json` (`usage_error`, `usage.unmeasured_attempts`), on the run page
and the Usage page. `LoadHistory` reads 90 days and caches finished runs'
samples. `usage` warns for every shadowed built-in key and leaves it out of
`tag_keys`. `TestUsageCountsResourceHoursByTagAndProject` waits for the
retried attempt's `status.json` to say `running`. Contracts CLI-45 (new),
CLI-38, CLI-39, CLI-42, CLI-43, RUN-31, WEB-80; docs INSPECT, WEB,
ARCHITECTURE; regenerated `docs/CLI_REFERENCE.md` and
`python/rotari/generated_cli.py` for the `--estimate` help text.

### Reason

Plan decisions D1, D2, D3, D5, and the CLI-42 fix; the ISSUES entries on an
attempt without a finish time, shadowed tag keys, and the flaky usage
conformance test.

### Plan impact

All phases complete. Refinements recorded in plan.md under "As
implemented": a still-running attempt in an ended run has outcome
`unknown`; a run-level problem (unreadable summary) still fails `usage`; the
history cache lives in the process only.

### Validation

- Before the change, `TestScanMeasuresAttemptsWithoutARecordedFinish`
  failed (`finished attempt has no finished_at timestamp`),
  `TestReportWarnsForEveryShadowedTagKey` failed (warnings only for `run-id`
  and `job-id`; `tag_keys` listed shadowed keys), and
  `TestOneUnmeasurableAttemptDoesNotFailUsage` failed at `usage --json`
  (exit 1). A manual probe with the `main` binary on an out-of-memory
  attempt failed `usage`, `show --json`, and `run --dry-run`; the new binary
  succeeded on all three. All pass after the change.
- `go test ./internal/executor ./internal/usage ./internal/jobstatus
  ./internal/web ./internal/mcp ./cmd/rotari ./internal/webui
  ./internal/doclinks` passed.
- `go test ./conformance ./conformance/01-resolution/...
  ./conformance/03-interfaces/... ./conformance/05-web/...` passed.
- `tsc -p internal/webui/tsconfig.json` and prettier `--check` on the two
  changed JS files passed; `scripts/generate_cli_reference.py --check` and
  `scripts/sync_readme.py --check` passed. Browser tests were not run (no
  headless browser here); pre-commit and `scripts/check.sh` were not run.

### Remaining

A run that ended without a summary or an unlock (`RunPhaseEnded`) has no
recorded end, so its still-running attempts keep counting as running. The
`rotari bug-report` check was not run.
