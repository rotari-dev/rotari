# Work log: Per-Array Concurrency Limit

## 2026-12-09 04:32 — `0361acd8` Limit how many tasks of an array run at once

- **Change:** `add --array-concurrency N`, `change --array-concurrency` /
  `--clear-array-concurrency`, and the manifest field `array_concurrency`
  (validated in `queueops.ValidateJobs`, `model.ValidateArrayConcurrency`, and
  the manifest's `validateJob`; exported by `workflow.exportJob`).
  `QueuedCommand.ArrayConcurrency` is copied to each task's `JobSpec`. The
  dispatcher (`internal/run/dispatch.go`) gained a per-array gate in each
  lane: `lane.next` starts the first queued task whose array has room, so a
  held task does not hold back later jobs. A new optional executor interface,
  `executor.ArrayThrottler`, is implemented by Slurm (`--array=...%N`) and
  LSF (`rotari[...]%N`); `canSubmitArray` submits a limited array natively only
  through such an executor and only when no other task of the array is
  counted. Native tasks count once their wrapper wrote `status.json`
  (`BatchLaneCallbacks.TaskStarted`, supplied by `projectrun`), and are counted
  before the submission goroutine starts. `show` prints "Array concurrency",
  `/api/run` carries `array_concurrency`, `SpecChanges` reports the field.
  Docs: RUNNING, EXECUTORS, WORKFLOW_MANIFESTS, FAQ, generated CLI reference,
  environment variables, Python API docs and `generated_cli.py`; contract
  RUN-20.
- **Reason:** plan decisions 1-5 (native throttle where available, rotari
  gate elsewhere; retries counted with option (a)).
- **Plan impact:** all phases done. Found while testing: a Slurm retry of a
  task was submitted as a one-task native (sparse) array, which bypassed the
  gate; such tasks now go one by one through the gate while the array has
  counted tasks. PBS stays on the gate (its `%` support unverified, as the
  plan said).
- **Validation:** `go test ./internal/... ./cmd/...` passed;
  `go test -race -count=20` of the dispatcher tests passed;
  `go test ./conformance/...` passed after updating the golden schema, the
  flag inventory fingerprints, and the pair-edit samples (the `change`
  sample now selects the fixture's array; `add` gets `--array` with the new
  flag); `TestArrayConcurrencyLimitsRunningTasks` passed three runs in a row.
  `scripts/check.sh` and pre-commit were not run (pre-commit is not installed
  here; the full check runs at the end of the six features).
- **Remaining:** verify PBS Pro / OpenPBS `-J ...%N` and enable
  `ArrayThrottler` for PBS if supported.
