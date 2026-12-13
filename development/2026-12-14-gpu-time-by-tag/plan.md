# Plan: GPU Time by Tag, and Duration Estimates

Created: 2026-12-14 (before implementation)
Status: Proposed; D1–D7 open.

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

The wrapper records `gpus` in `status.json` at start: `SLURM_GPUS_ON_NODE ×
SLURM_JOB_NUM_NODES` when set, else the number of entries in
`CUDA_VISIBLE_DEVICES` (empty or `NoDevFiles` means 0), else unknown. An
`add --gpus N` overrides the detection for jobs where neither variable
says the truth.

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
- **D2. GPU count.** Recommended: detect it in the wrapper from
  `SLURM_GPUS_ON_NODE`/`CUDA_VISIBLE_DEVICES`, with `add --gpus N` to
  override. Alternatives: parse `--gres`/`--gpus` from executor options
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
  usage page is a later plan if wanted.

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
