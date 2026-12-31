# Plan: Name Single Scheduler Jobs After the Rotari Job

Created: 2026-12-13 (before implementation)
Revised: 2026-12-13 — D1–D4 decided as recommended.
Status: done. Implemented; see [work-log.md](work-log.md).

First of six plans from the 2026-12-13 feedback of the user of the
[experiment feedback](../2026-12-11-experiment-feedback/plan.md), who drives
rotari through a coding agent on a Slurm cluster. One plan is written per
request, in this order; the rest are not written yet:

1. Name scheduler jobs after the rotari job (this plan).
2. Warn when a job's `--env` keys differ from the previous job with the same
   name or script, or let a project declare required variables. (`STEPS` was
   left off once, so E-125 ran 30k steps instead of 150k; `ZOO6_MODE` was
   left off for E-154/155.)
3. Run one local command when a run ends, without external services, so
   GPUs freed early are not idle until the next three-hourly check.
4. Warn when two runs write the same output path (E-115/116 overwrote
   E-72/73), using the recorded artifacts.
5. `--tag idea=I-14` and `rotari usage --by idea` for measured GPU time, and
   an estimate of a run's duration from earlier runs of the same script.
6. A smoke stage that runs each job for a few dozen steps on a test
   partition before the real run (the E-115 patch and the coordinator's 27a
   failures would each have shown within a minute).

The same feedback reported that `rotari list --help` (and any option after
an unknown command) panicked; that was fixed separately under CLI-33.

## Problem

In `squeue`, every single job shows as `rotari show att_2026…`, so the user
cannot tell which experiment a Slurm job is. They ask for the rotari job
name (for example `cap_c8_k2_s0_e174`) as the Slurm `--job-name`.

## Findings (verified 2026-12-13 on `main` at `d93ee4de`)

- `schedulerJobName`
  ([internal/executor/scheduler_shared.go](../../internal/executor/scheduler_shared.go))
  names every single scheduler job `rotari show ATTEMPT_ID (COMMAND)`,
  truncated to 96 bytes. It ignores `job.Name`. Slurm passes it as
  `--job-name`, LSF as `-J` with `[ ]` replaced (`lsfJobName`), and SGE as
  `-N` with everything but `[A-Za-z0-9_.-]` replaced by `_` (`sgeJobName`).
  [docs/EXECUTORS.md](../../docs/EXECUTORS.md) documents this as the
  default name.
- PBS single jobs are `rotari-` plus the job **ID** (`pbsJobName` in
  [internal/executor/pbs.go](../../internal/executor/pbs.go)), within PBS's
  15 bytes; they do not use the name either.
- Native arrays are already named after the job: `rotari:PROJECT/JOB_NAME`
  on Slurm and LSF, `rotari-` plus the name on PBS (decided 2026-12-09 in
  [task labels](../2026-12-09-task-labels/plan.md)). That plan kept single
  jobs unchanged without giving a reason; it was outside its scope.
- No rotari code finds jobs by scheduler name: status probes and
  cancellation use the native job ID (`squeue --jobs`, `sacct --jobs`,
  `bjobs JOBID`). Renaming affects only what people see, and their scripts
  that filter on the name.
- A workaround exists today: user options follow the default name on the
  `sbatch` command line, so `--executor-option='-J cap_c8_k2_s0_e174'` on a
  single job wins. It must be repeated per job and cannot go in `[add]`
  defaults. For arrays, `-J` is rejected on PBS and LSF only.
- `squeue`'s default format shows 8 characters of the name (`%.8j`). The
  user's display is wider (they see `rotari show att_2026…`), but whatever
  comes first is what survives any width limit.
- Jobs without `--job-name` have `Name` empty or equal to the job ID.

## Purpose and scope

Name single scheduler jobs so a listing identifies the experiment, while
keeping a way back from a scheduler line to rotari.

- Slurm, LSF, and SGE single jobs: put the job name first.
- Keep the attempt ID in the name so `rotari show ATTEMPT_ID` still works
  from a listing.
- Jobs without a name keep today's form.
- Document the change and a wider `squeue` format in
  [docs/EXECUTORS.md](../../docs/EXECUTORS.md), and note it in the release
  notes, since scripts may filter on the old name.

### Non-goals

- A configurable name template. The `-J` executor option already overrides
  the name for one job.
- Matching scheduler jobs back to rotari by name; rotari keeps using IDs.

## Decisions (decided 2026-12-13, as recommended)

- **D1. Format of a named single job.** Recommended:
  `JOB_NAME (rotari show ATTEMPT_ID)`, truncated to 96 bytes from the end,
  so the name is never cut before the attempt ID. The command preview is
  dropped when the job has a name; the name describes it. Alternatives:
  - `rotari:PROJECT/JOB_NAME`, as native arrays use. Consistent, but the
    prefix uses the visible width, and the project name (often long, such as
    `se-iterative-refine-e76`) comes before the job name.
  - `JOB_NAME` alone. Shortest, but a listing no longer leads to an
    attempt; the native ID can still be matched through `rotari show`.
- **D2. Native arrays.** Recommended: leave `rotari:PROJECT/JOB_NAME`
  unchanged; it was decided four days ago and already names the job.
  Alternative: put `JOB_NAME` first there too, for one rule.
- **D3. PBS.** Recommended: use the job name instead of the job ID in
  `pbsJobName` (`rotari-` and the name, 15 bytes, as PBS arrays already do),
  falling back to the ID when the job has no name. Alternative: leave PBS
  unchanged in this plan.
- **D4. SGE names starting with a digit.** Grid Engine rejects a name that
  starts with a digit, which today's `rotari` prefix avoids. Recommended: if
  the sanitized name starts with a digit, prefix `r_`. (Grid Engine also
  rejects names with spaces or parentheses, which `sgeJobName` already
  replaces with `_`.)

## Phases

One commit:

1. `schedulerJobName` takes the job name when the job has one, per D1;
   `pbsJobName` per D3; `sgeJobName` per D4.
2. Unit tests in `internal/executor`: named job, unnamed job (today's
   form), matrix member and individually submitted array task (name with
   `[N]`, LSF replacement), a name long enough to truncate (attempt ID kept,
   valid UTF-8, at most 96 bytes), SGE digit start, PBS 15-byte limit.
   Update `TestSlurmJobNameTruncatesCommandToSchedulerLimit`, which covers
   the unnamed form.
3. [docs/EXECUTORS.md](../../docs/EXECUTORS.md): the new form, the
   unchanged form for unnamed jobs, the `-J` override, and an example such as
   `squeue -o "%.18i %.40j %.2t %.10M %R"`.
4. Check the scheduler integration workflow
   ([scripts/scheduler-integration.sh](../../scripts/scheduler-integration.sh))
   for name assumptions, and run it if the user can.

## Validation

- `go test ./internal/executor`, `go test ./conformance`, and
  `scripts/check.sh`.
- No contract names the scheduler job name, and none was added: the name is
  seen only through a scheduler, not through rotari's binary or Web API, and
  [docs/EXECUTORS.md](../../docs/EXECUTORS.md) documents it. Unit tests in
  `internal/executor` cover each scheduler's form.
- Real schedulers: the scheduler integration workflow in CI covers SGE and
  LSF names, which have refused names before (see
  [ISSUES.md](../ISSUES.md), Resolved).
