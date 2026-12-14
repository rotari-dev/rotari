# Plan: GPU Time by Tag, and Duration Estimates


Created: 2026-12-14 (before implementation)
Status: In progress; the user accepted the recommendations for D1–D7 on
2026-12-14. The separate Web usage page remains out of scope.
Only the tag model and parser have been started; CLI and Web integration,
GPU recording, usage reporting, estimates, documentation, and conformance
remain to be implemented. The schema golden must be updated once the public
shape is complete.
Revised: 2026-12-14 — D2 after reading how Slurm, Torque, and OpenPBS
expose GPUs to a job (asked by the user for PBS).

Fifth of six plans from the 2026-12-13 feedback; the list is in
[scheduler job names](../2026-12-13-scheduler-job-names/plan.md). The user
chose to take it before the coordinator-death plan (added 2026-12-14).

## Problem

The user picks the next experiment by "expected result ÷ GPU time", but
the GPU time is their own estimate. They ask for:

1. a tag on jobs, `--tag idea=I-14`;
2. `rotari usage --by idea`, the time jobs with each tag actually took;
3. an estimate of the next run's duration from past runs of the same
   script.

## Findings (verified 2026-12-14 on `main` at `8807f3c4`)

- **No tags.** A job has a name, a stage (`--stage`, which orders work), and
  an attempt label (one line the job writes to `$ROTARI_LABEL_FILE`). None
  is a free key=value. `model.Fingerprint` hashes only the command,
  environment, working directory, matrix, and array task, so a tag added
  there would not make a job count as different work, and so would not
  affect `--filter-changed`, `--match-by`, or the #4 overlap check.
- **Times exist per attempt.** Every started attempt's `status.json` has
  `started_at` and `finished_at` from its wrapper, in whole seconds (UTC).
  `jobstatus.RunStart` defines run time from the start, not the submission,
  for every view. Retried and failed attempts keep their own directories,
  so the time they used is recoverable.
- **What each scheduler tells a job (read in their sources, 2026-12-14;
  Docker was not usable here, since this account cannot reach the Docker
  socket).**
  - Slurm (`src/plugins/gres/common/gres_common.c`, `sbatch.1`):
    `SLURM_GPUS_ON_NODE` is "Number of GPUs allocated to the batch step",
    set from the allocated GRES bitmap and unset when no GPU is allocated.
    It counts the batch node only.
  - Torque (`src/resmom/start_exec.c`): `PBS_GPUFILE` is set for every job
    with a node file; the file is written only when GPUs were assigned,
    one line `HOST-gpuN` per GPU on every node. `CUDA_VISIBLE_DEVICES`
    holds the node's indices, on by default since 4.2.8
    (`cuda_visible_devices` in the MOM config).
  - OpenPBS (`src/resmom/start_exec.c`,
    `src/hooks/cgroups/pbs_cgroups.{PY,HK,CF}`): pbs_mom sets `NCPUS` and
    `OMP_NUM_THREADS` but no GPU variable. Only the cgroups hook sets
    `CUDA_VISIBLE_DEVICES`, to GPU UUIDs of the node, and to an empty value
    when its devices subsystem is on and no GPU was asked for. The hook
    ships disabled (`enabled=false`), with the devices subsystem off, so a
    site that has not enabled it gives the job no GPU information.
  - LSF and SGE were not checked: LSF is not open source, and SGE has no
    standard GPU variable.
- **No GPU count anywhere.** rotari passes executor options such as
  `--gres=gpu:1` through to the scheduler without reading them. The Slurm
  `sacct` query asks only for `JobID,State,ExitCode`, and only when the
  wrapper's evidence is missing. Inside a job, Slurm sets
  `SLURM_GPUS_ON_NODE` and `SLURM_JOB_NUM_NODES` when GPUs were allocated,
  and most GPU setups set `CUDA_VISIBLE_DEVICES`; the wrapper can read them
  on the job's host.
- **Scanning history.** `joblist.Collect` (used by `rotari jobs`) already
  walks the runs of a basedir's projects within a `--since` window
  (`ParseSince` accepts `30d`). It reads only each job's latest attempt.
- **Same script.** `queueops.commandScript` (from the `--env` drift
  warning, CLI-35) names the script a command runs (`python x.py`,
  `bash scripts/run.sh x.py`, `sh -c "..."`). It is unexported.
- **SSH differs from scheduler wrappers.** `internal/executor/ssh.go`
  starts a remote wrapper that cannot write the local attempt directory.
  GPU detection there needs an explicit, reliable way to return evidence;
  otherwise its count must remain unknown.

## Proposal

### Tags

- `add --tag KEY=VALUE`, repeatable; `change --tag KEY=VALUE` sets or
  replaces one key, `change --clear-tag KEY` removes it; `copy` keeps them.
  Stored on the queued command and so in each run's `commands.json`.
- Keys follow environment-name rules loosely: letters, digits, `_`, `-`,
  `.`; values are trimmed, non-empty, at most 200 characters, without
  control characters. Not part of the fingerprint.
- Shown in `show` of a job, the run table's `--wide` view, `show --json`,
  the Web UI job row, and the `job.finished` notification as a `tags`
  field. Selectable with `--filter-tag KEY=VALUE` (through
  `jobfilter.Filter.Selects`, per AGENTS.md), so `run`, `retry`, `show`,
  and `copy` take it.

### GPU count per attempt

The wrapper records `gpus` and where the count came from (`gpus_source`)
in `status.json` at start, in this order:

1. Slurm (`SLURM_JOB_ID` set): `SLURM_GPUS_ON_NODE`, times
   `SLURM_JOB_NUM_NODES` for a multi-node job (`slurm`); unset means 0.
2. Torque (`PBS_GPUFILE` set): the number of lines in that file, which
   covers every node; a missing file means 0 (`pbs_gpufile`).
3. `CUDA_VISIBLE_DEVICES` (OpenPBS with the cgroups hook, LSF, local
   jobs): the number of entries, on this node only, so a multi-node job
   (more than one host in `PBS_NODEFILE` or `LSB_HOSTS`) is unknown
   (`cuda_visible_devices`).
4. Otherwise unknown.

`add --gpus N` overrides the detection (`option`).

### `rotari usage`

```text
rotari usage [PROJECT] --by idea [--since 30d] [--json]

IDEA     JOBS  ATTEMPTS  FAILED  WALL      GPU HOURS  GPU UNKNOWN
I-14     12    14        2       31h20m    62.7       0
I-15     4     4         0       9h02m     9.0        1 job
(none)   7     8         1       3h10m     -          7 jobs
total    23    26        3       43h32m    71.7       8 jobs
```

- Counts every started attempt in the window, retries and failures
  included, since they used the GPUs too; carried results are not counted
  again. Run time is `finished_at − started_at` (a running attempt counts
  up to now and is marked). GPU hours are run time × the attempt's GPUs.
- `--by` takes a tag key, or `project`, `script`, `stage`, `job-name`;
  repeated, it groups by both (`--by idea --by script`). The default
  window is 30 days; `--all-projects` is the default scope, a `PROJECT`
  argument narrows it.
- Reads the run directories in the window, as `jobs` does, plus each
  attempt's `status.json`.

### Duration estimates

- `run --dry-run` (and its JSON, and MCP `rotari_preview_run`) shows, for
  each job to execute, an estimate from the past successful attempts of the
  same work (same fingerprint), else of the same script with the same
  `--env`/matrix values except those that differ (a step count changes the
  time), else of the same script; it prints the median, the range, the
  count, and which of the three it used. A run total is printed as the
  longest job when the local concurrency allows all at once, else the sum
  divided by the concurrency, and says so.
- `rotari usage --by script --estimate` lists the same per script.

## Decisions

- **D1. Where tags live.** Recommended: on jobs (`add`/`change`/`copy`), as
  above. Alternative: on runs (`run --tag`), which is simpler but cannot tell
  two ideas apart in one run. A run tag can be added later as a default for
  its jobs.
- **D2. GPU count.** Recommended: detect it in the wrapper as in "GPU
  count per attempt" (Slurm, then Torque's GPU file, then
  `CUDA_VISIBLE_DEVICES` on one node), record the source, and let
  `add --gpus N` override. On OpenPBS without the cgroups hook, and on SGE,
  the count is unknown unless `--gpus` is given. Alternatives: parse `--gres`/`--gpus` from executor options
  (fragile: `--gpus-per-node`, `--gres=gpu:a100:2`, defaults in sbatch
  scripts), or ask `sacct` for `AllocTRES` after each Slurm job (exact, but
  Slurm only and one more accounting query per job).
- **D3. Attempts before this change.** They have no `gpus`. Recommended:
  count their wall time and report their GPU hours as unknown (the
  `GPU UNKNOWN` column), never guessed. Optionally, `usage --assume-gpus N`
  fills the unknown ones explicitly.
- **D4. Which attempts count.** Recommended: every started attempt, failed
  and retried included, with a `FAILED` column; `--success` counts only
  successful attempts.
- **D5. Cost of `usage` on NFS.** Recommended: read the run directories in
  the window, as `jobs` does, and measure it on the user's basedir before
  adding an index. Alternative: an index appended when each attempt ends,
  like #4's `written/index.jsonl`, which is fast but misses history before
  it existed.
- **D6. Estimate matching.** Recommended: same fingerprint, else same
  script and the same values of the variables both set, else same script,
  with the level named in the output. The script is found by
  `commandScript`, moved out of `queueops` to a shared package.
- **D7. Scope of this plan.** Recommended: CLI and JSON for all three
  parts; in the Web UI, tags on job rows and in the job detail only. A Web
  usage page has its own plan,
  [Usage in the Web UI](../2026-12-14-usage-web-ui/plan.md).

## Validation

- Conformance: tags set, changed, cleared, copied, selected with
  `--filter-tag`, absent from the fingerprint; `usage --by idea` over two
  projects with retries, a failure, a carried result, and attempts with and
  without a GPU count; `--since`; JSON.
- Wrapper tests: `gpus` from `SLURM_GPUS_ON_NODE × SLURM_JOB_NUM_NODES`,
  from `CUDA_VISIBLE_DEVICES`, unknown, and the `--gpus` override, on local
  and the fake schedulers.
- Estimates: each matching level, the median and range, and the run total
  under a concurrency limit.
- A timing of `usage --since 30d` on the user's basedir.

## Work log

### 2026-12-14

- The user accepted the D1–D7 recommendations; the separate Web usage page
  remains outside this plan.
- At 02:39:55 +0900, `fb7c016c` added the tag fields to queued commands
  and expanded jobs, and a tag parser. It validates UTF-8, counts the
  200-character limit in Unicode code points, and rejects control characters
  before trimming. Tags do not change the fingerprint. The CLI and other
  planned interfaces do not yet use these fields.
- SSH does not use the local/scheduler status wrapper: its remote wrapper
  cannot directly write the local attempt directory. Detection therefore
  needs an explicit return path, or must leave its count unknown; the plan's
  shared-wrapper assumption does not cover SSH.
- At 03:02:12 +0900, `69738f39` brought the `--watch-dir` schema and
  flag-pair inventory up to date, changed artifact listing to locate an
  attempt once rather than twice, and isolated a launcher test from the
  caller's lowercase proxy setting. The targeted tests and
  `scripts/check.sh` (including race tests) passed after the fixes.
  `pre-commit` was unavailable; Go formatting and trailing whitespace were
  checked directly.
- At the user's request, the other finished work was merged into `main`
  before the tag stage continued; it is not part of this plan, but the tag
  work now builds on it. At 03:36:51 +0900, `101ea35e` merged the `show`
  and `change` issue fixes (`b3fe9fad`, `2db79061`, `82fe1f88`). At
  03:38:09 +0900, `42a4947e` merged the scheduler cancellation and macOS CI
  fixes (`a6177d45`). At 03:48:49 +0900, `bce34149` merged creating an empty
  basedir (`234efac7`), whose Web contract, drafted as WEB-71, became WEB-75
  because WEB-71 was already taken; `3c766cb4` regenerated
  `docs/python-api.md` for `--watch-dir`. The `ci-fixes` workspace was
  superseded by the follow-up; `machine-scheduler-5664` and
  `machine-submit-5664` were already integrated; the
  `backup/pre-retimestamp-*` bookmark was left alone.
  `scripts/check.sh` (including race tests), ruff 0.17.1 `check` and
  `format --check`, `pytest python/tests` (69 passed, 3 skipped), the
  generated CLI and documentation `--check` scripts, and
  `mkdocs build --strict` passed on `3c766cb4`. The browser test of the
  terminal wheel is skipped without Chrome and is left to CI.
