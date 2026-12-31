# Plan: Per-Array Concurrency Limit

Created: 2026-12-09
Status: done. Implemented 2026-12-09 (`0361acd8`); see [work-log.md](work-log.md). Remaining: PBS native limit unverified
Remaining: PBS's native limit is unverified.

First of six plans written on 2026-12-09 from feedback after a large Slurm
GPU run (150-task GSS array, 20-task ASR array). The others, in the order
they are meant to be decided:
[attempt hosts](../2026-12-09-attempt-hosts/plan.md),
[conditional retry](../2026-12-09-conditional-retry/plan.md),
[cancel and resubmit](../2026-12-09-cancel-and-resubmit/plan.md),
[task labels](../2026-12-09-task-labels/plan.md),
[task dependencies](../2026-12-09-task-dependencies/plan.md).

## Problem

Registering N array tasks and running N of them at once are different
requests, and rotari cannot express the second. A user who splits work into
150 tasks but wants at most 25 running has no way to say so:

- A native scheduler array takes no concurrency slots: `runArray` says "an
  array does not take concurrency slots; the scheduler limits its tasks"
  ([internal/run/dispatch.go](../../internal/run/dispatch.go), `runArray`).
  So `--batch-concurrency` / `--slurm-concurrency` bound plain jobs only.
- The scheduler's own throttle cannot be supplied by hand: the Slurm executor
  refuses `--array` in executor options when rotari `--array` is used
  ([internal/executor/slurm.go](../../internal/executor/slurm.go)), and PBS
  and LSF refuse `-J` / `-t` through `RejectArraySchedulerOptions`.
- Local, SSH, and SGE submit array tasks one by one; there they do take lane
  slots, so only the run-wide limit applies, not a per-array one.

The rejection of a hand-written `--array` is right (rotari owns the index
range), so the throttle must become a rotari setting.

## Purpose and scope

Add a per-job limit on how many tasks of one array run at once, honoured by
every executor, and preserved by every path that copies or edits the job.

### Non-goals

- Changing whether native arrays take `--batch-concurrency` slots. That would
  change existing behavior for every array user; this plan adds a separate,
  opt-in limit.
- A limit across several arrays or jobs (see the
  [cross-basedir pools](../2026-11-19-cross-basedir-concurrency-pools/plan.md)
  plan for shared limits).
- Limits on matrix members; a matrix is independent jobs and can use stages
  and the existing run-level limits.

## Interface (decided)

- `rotari add --array 0-149 --array-concurrency 25 ...`
  (`ROTARI_ADD_ARRAY_CONCURRENCY`). Requires `--array`; must be a positive
  integer. Rejected with any other value, not clamped.
- `rotari change --array-concurrency N` and `--clear-array-concurrency`.
- Workflow manifests: `array_concurrency: 25` beside `array`; `export`
  writes it back.
- Queue model: `QueuedCommand.ArrayConcurrency int` (0 = unlimited, the
  current behavior), copied to each task's `JobSpec` as
  `ArrayConcurrency` together with `ArrayGroup`.
- Shown in `show` for the array (queue and run views), `show --json`,
  `/api/run` and the Web job details, and the Python client through the
  generated CLI.

Rejected alternative (decided 2026-12-09): a `0-149%25` suffix on `--array`. It mirrors Slurm,
but it hides a second setting inside the range syntax that `change --array`,
`copy --partial-array` narrowing, and manifests would each have to re-parse;
a separate field keeps narrowing a range from touching the limit.

## Decisions

Decided 2026-12-09: the user accepted the proposed option for each item.

1. **Native throttle vs. rotari gating.** Decided: when the executor
   supports a native throttle, submit the native array with it (Slurm
   `--array=0-149%25`, LSF `rotari[0-149]%25`; PBS Pro `-J 0-149%25` to be
   verified against the PBS versions we support). Otherwise (SGE, local, SSH,
   PBS without support, sparse selections that fall back to single jobs)
   rotari enforces the limit itself with a per-array gate in the dispatcher.
2. **Retries and partial resubmission.** A retried task is submitted on its
   own, outside the native array, so the native throttle does not see it.
   Options:
   - (a) the dispatcher's per-array gate counts native tasks that are running
     (wrapper `phase: running`) plus individually submitted tasks of the same
     array, and holds an individual retry while the count is at the limit;
     this can briefly exceed the limit if Slurm starts a pending native task
     just after a retry was submitted;
   - (b) on Slurm, lower the native array's throttle with
     `scontrol update JobId=... ArrayTaskThrottle=` while retries run;
   - (c) hold all individual retries until the native array has no pending
     tasks.
   Decided: (a), documenting that the limit is exact for the native array
   and may be exceeded by at most the number of in-flight retries during a
   race; revisit (b) if users need exactness.
3. **Interaction with lane limits.** Individually submitted tasks need both a
   lane slot and an array slot. Take the array slot first (it is the narrower
   wait), then the lane slot, so a task never holds a lane slot while waiting
   for its array; release in reverse.
4. **`--partial-array` / filtered reruns.** The limit applies to the tasks
   that run; a filtered rerun of 10 failed tasks with limit 25 runs all 10.
   No special case.
5. **Cancellation while gated.** A cancel reaching a task that waits for its
   array slot records a cancelled result and never submits it (CAN-6 applies
   to this new waiting point).

## Implementation approach

### Phase 1: model, CLI, manifests

- `internal/model`: `ArrayConcurrency` on `QueuedCommand` and `JobSpec`,
  propagated where `ArrayGroup` is set; validation in the shared queue-edit
  path so `add`, `change`, manifests, and Web launches reject the same
  values.
- `cmd/rotari/add.go`, `change.go`, `cli_spec.go`; manifest normalization in
  [internal/workflow/manifest.go](../../internal/workflow/manifest.go) and
  export; `copy` keeps the field (and narrowing an array keeps it).
- `show`, `show --json`, Web job details, docs.

### Phase 2: native throttles

- Slurm, LSF (and PBS if verified) `SubmitArray` append the throttle from the
  tasks' shared `ArrayConcurrency`. A test per executor checks the generated
  submission arguments with a fake scheduler command, as the existing array
  submission tests do.

### Phase 3: rotari-side gate

- `internal/run/dispatch.go`: a per-`ArrayGroup` counter in the dispatcher,
  used by every individual submission path (`runLocal`, `runBatchJob`, the
  fallback in `runArray`) and fed by native tasks' running phase for
  decision 2(a). Keep it unexported; callers only set the field on the job.

## Contracts and documentation

- New contract under RUN (array semantics), next to RUN-7: "At most
  `array_concurrency` tasks of one array run at once on every executor;
  retries may exceed it only as documented." Add a conformance test using
  the local executor (tasks record start/finish times in files and the test
  checks the maximum overlap) and a fake-`sbatch` test for the native
  argument.
- Docs: [RUNNING.md](../../docs/RUNNING.md#array-and-matrix-jobs),
  [EXECUTORS.md](../../docs/EXECUTORS.md) "Concurrency and scheduler load"
  (state plainly that `--batch-concurrency` does not limit native arrays and
  point to the new option), [WORKFLOW_MANIFESTS.md](../../docs/WORKFLOW_MANIFESTS.md),
  CLI reference (generated), FAQ entry "How do I run only 25 of 150 tasks at
  a time?".

## Tests and validation

- Unit: validation (0, negative, without `--array`), manifest round trip,
  copy/narrow keeps the field, `change --clear-array-concurrency`.
- Dispatcher: gate never exceeds N with the local executor and 4N tasks;
  cancel while gated; retries counted (decision 2).
- Executors: Slurm/LSF/PBS argument tests; SGE uses the gate.
- Conformance: the overlap test above, through the built binary.

## Open questions

- Whether a run-level default (`run --array-concurrency`) is worth adding
  later; not in this plan.
- PBS `%` support across PBS Pro / OpenPBS versions; until verified, PBS uses
  the rotari gate by submitting tasks individually when a limit is set.
