# Plan: GPU Time by Tag, and Duration Estimates


Created: 2026-12-14 (before implementation)
Status: done. Complete; historical duration estimates are integrated into local
`main` via `a13dda8f`. The separate Web usage page remains out of scope.
The tag stage (CLI, Web UI/API, manifests, notifications and generated
Python client) is committed locally at `d89e59d1`; the full local check
passed. GPU recording is committed on `gpu-record-wip` through
`6910f83a`, and its full local check, including race tests, passed. The
`rotari usage` implementation is complete in the isolated `gpu-usage`
workspace based on that bookmark, committed as `ee0bf20b`. Historical
duration estimates are implemented and integrated into local `main`; the
collector, CLI, contract, docs, and conformance coverage are in place. The
full Go/Web check, Python tests and lint, and generated-file checks passed.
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
4. Otherwise, `add --assume-gpus N` supplies a fallback (`assumed`); without
   one, the count is unknown. A detected value takes precedence.

`--assume-gpus` does not reserve GPUs. Scheduler resources must be requested
separately with the scheduler's executor options.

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
  `add --assume-gpus N` fill in only when the wrapper cannot detect a count.
  Detected values take precedence. `--assume-gpus` records a fallback; it
  does not request scheduler resources, which remain explicit in
  `--executor-option`. Alternatives: parse `--gres`/`--gpus` from executor
  options (fragile: `--gpus-per-node`, `--gres=gpu:a100:2`, defaults in
  sbatch scripts), or ask `sacct` for `AllocTRES` after each Slurm job (exact,
  but Slurm only and one more accounting query per job).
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
  from `CUDA_VISIBLE_DEVICES`, unknown, detected values over
  `--assume-gpus`, and the assumption fallback on local and fake schedulers.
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
- The tag stage of the CLI, Web, manifests, and notifications departs from or
  refines the proposal as follows:
  - A key is at most 64 ASCII characters; the proposal set no limit.
  - A key given twice to `add --tag`, `change --tag`, or `--filter-tag` is
    refused rather than the last one winning. `change` also refuses a key
    that is both set and cleared; `--clear-tag` of an absent key is a no-op.
  - Repeated `--filter-tag` selects jobs with every given tag. Tags are a
    command-definition filter in `jobfilter.Filter`, beside
    `--filter-command`, so every command with `--filter-command` takes it,
    including `change`, `remove`, `cancel`, `suspend`, `resume`, and
    `resubmit`, not only `run`, `retry`, `show`, and `copy`.
  - `change` reports tag changes as `tag+=KEY=VALUE` and `tag-=KEY=VALUE`.
  - The queue table's `--wide` view also gets the TAGS column, beside the
    run table's.
  - The Web UI has no job detail page; tags are an automatic column of the
    run and queue job tables instead.
  - Workflow manifests gained a `tags` mapping, which the proposal did not
    mention, so exports keep the tags that `copy` keeps.
  - The notification `tags` field is available to every event that names a
    job and is not in the default field list; it is sorted `KEY=VALUE`
    strings, like `hosts`.
  - MCP exports tags unredacted, as it does job names and stages.
  - Tags are CLI options only; `.rotari.toml` and environment variables do
    not set them.
  - The flag-pair fixtures needed tagged jobs so that `--filter-tag` selects
    a distinguishing subset: the shared pair fixture tags `bad` with
    `pair=bad`, and the job-control fixture tags the `hold` array with
    `pair=hold`. The flag-pair inventory and the schema golden were updated
    for the three new flags. The edit-pair test showed that the set-and-clear
    refusal was worded differently from the other conflicting `change`
    options; it now says `setting and clearing tag "KEY" cannot be combined`.
- At 04:24 +0900, the integration commit `5f386980` (04:04:59 +0900) was
  on both `main` and `origin/main`; its CI result was pending. That push
  does not include the tag interface changes described above.
- In the tag workspace, the schema golden and flag-pair inventory passed.
  The affected conformance packages passed, including the rerun of
  `pairedits` after the conflict-message fix. The full `scripts/check.sh`
  rerun had passed vet and type checking and was still running Go tests;
  neither the full race check nor the tag code review had a final result.
- Next: resolve any validation or review findings before committing the tag
  interfaces. Then implement per-attempt `gpus` and `gpus_source`, retaining
  them when a running status is replaced by a terminal one. Only the wrapper
  and status-writing paths have been inspected so far.
- At 04:28 +0900, the tag review finished. A new binary conformance test,
  `TestMatrixMemberTagsSurviveManifestRoundTrip`, reproduced its finding
  for both a queue and a saved run: after changing the second member's tag
  and clearing the third's, export/import gave all three the first member's
  tag. Dissolving the matrix on a tag edit would change fingerprints and
  break selection by matrix name. Preserve the group and represent member
  tag differences in the manifest instead. The full check underway started
  before this regression test was added; it cannot verify the fix.
- At 04:31 +0900, the workspace fix keeps one matrix definition. The
  optional `matrix_tags` mapping replaces the base tags for a named
  combination (including `{}` to clear them). Uniform matrices still use
  only `tags`. Queue and saved-run regression cases passed; an unnamed,
  two-dimensional matrix also round-tripped through YAML, JSON, and TOML.
  The workflow and affected conformance packages passed, as did Python
  tests (69 passed, 3 skipped), CI-pinned Ruff, generated-file checks,
  and the strict docs build. The earlier full check was stopped after it
  read the contract table mid-edit; a fresh `scripts/check.sh` is running
  against the fix.
- At 04:42 +0900, [CI for the pushed `5f386980`](https://github.com/rotari-dev/rotari/commit/5f386980160e7d2e94312268e18b723f0d7b7069/checks)
  finished: 10 of 11 workflows passed. Only the `go (macos-latest)` job in
  [Go CI](https://github.com/rotari-dev/rotari/actions/runs/49150920357)
  failed, at `Run tests with the race detector (macOS)`. Both Ubuntu Go
  jobs passed, including the one that requires browser tests. The watcher
  identifies the step, not the failing test or cause; the macOS failure
  log is needed for diagnosis. This run predates the unpushed tag changes.
- The final local `scripts/check.sh` for the tag changes passed vet, Web
  type checking, the Go tests and race tests. The macOS log for the earlier
  integration commit identified three failures, not a reported data race:
  the dry-run warning printed an absolute path through `/var` instead of a
  path relative to the repository under `/private/var`; the selected table
  row extended 20.5 px below a short viewport; and the terminal test waited
  for floating buttons while the command prompt was still visible.
  The source-path and terminal cases were reproduced on Linux; the table
  case passed unmodified on Linux Chrome and needs separate investigation.
- At 04:46:48 +0900, `d89e59d1` completed the tag stage on local `main`.
  The push is being held to include fixes for the preceding macOS CI run.
- At 04:50 +0900, the integration workspace preserves the path spelling in
  JSON while displaying a repository-relative path for symlinked working
  directories. The terminal wheel test now places the prompt above the
  viewport before hovering; it does not assume a wheel event moves the
  same number of rows on every OS. Animated scrolling reproduced the
  table visibility failure on Linux: measuring a parent or table during
  a scroll animation used the wrong bounds. Keyboard row navigation now
  adjusts the offsets immediately before measuring again. This reproduces
  the symptom; confirmation on macOS still requires CI. All three failing
  tests passed three successive Linux runs with the race detector, using
  real Chrome for the two browser cases.
- At 04:57 +0900, the user chose to publish only the macOS CI corrections
  on `main`. The tag commit and this log stay on the local handoff
  bookmark, outside that push. Further plan work belongs to the next
  session; per-attempt GPU recording is the next unimplemented stage.

### 2026-12-14 (GPU recording, handoff)

- Work is in workspace `gpu-record`
  (`/tmp/claude-22156/s/584043744942/scratchpad/gpu-record`), on top of
  `gpu-tags-handoff-a04d` (`194e444c`), bookmark `gpu-record-wip`. Not on
  main; not pushed.
- Done (committed as WIP, `go test ./internal/executor` passes):
  - `detectGPUsShell` in `internal/executor/wrapper.go`. The wrapper writes
    `gpus`/`gpus_source` in every `write_status` record (running and
    terminal). It detects, in this order:
    - `ROTARI_GPUS` (`executor.GPUsVariable`) → `option`;
    - Slurm `SLURM_GPUS_ON_NODE × SLURM_JOB_NUM_NODES`, or 0 when unset and
      no `CUDA_VISIBLE_DEVICES` → `slurm`;
    - `PBS_GPUFILE` line count (missing file = 0) → `pbs_gpufile`;
    - `CUDA_VISIBLE_DEVICES` entries (empty/`NoDevFiles`/`-1` = 0), unknown
      when more than one host (Slurm node count, `PBS_NODEFILE`,
      `LSB_HOSTS`) → `cuda_visible_devices`;
    - otherwise the fields are left out. A non-numeric count is also
      treated as unknown.
  - `WrapperStatus.GPUs *int` / `GPUsSource`. Scheduler accounting
    (`scheduler_shared.go`) and the SSH finish keep the recorded values when
    they replace a status.
  - Table test `internal/executor/gpus_test.go` (17 cases).
- Next:
  1. A test that accounting keeps `gpus` (extend
     `TestWaitForSchedulerResultKeepsTheWrapperStartOverAccounting` in
     `scheduler_shared_test.go`).
  2. `add --gpus N` / `change --gpus N|--clear-gpus`:
     - add `GPUs *int` to `QueuedCommand` and `JobSpec` (not in the
       fingerprint);
     - add the manifest field `gpus` (matrix members as with `matrix_tags`
       if they differ);
     - add a show line, the Web/JSON field, and the Python client;
     - pass it as `ROTARI_GPUS` from `run.PrepareJobEnvironments`, like
       `WatchedDirs` (`internal/run/environment.go`,
       `cmd/rotari/project_run.go`). List the variable in
       `cmd/rotari/environment.go`.
     - Follow the tag plumbing (`grep -rn '\.Tags\b'`). Add a pair sample
       in `conformance/03-interfaces/pairruns/flag_pair_run_test.go`, and
       regenerate the schema golden, the Python CLI, and the CLI reference.
  3. Show the attempt's GPUs (and source) in `show` for a job/attempt.
  4. The SSH wrapper is separate, so its GPUs stay unknown unless
     `--gpus` is given; document this.
  5. A contract row and note, conformance (local run records `gpus` from
     `CUDA_VISIBLE_DEVICES` and from `--gpus`), and docs.
  Then stages 3 (`rotari usage`) and 4 (estimates) as planned above.

### 2026-12-14 (GPU recording)

- Continued in workspace `gpu-record-bb3a`, on top of the handoff WIP
  (`4d83ae97`); the handoff workspace was left untouched. Not on `main`;
  not pushed.
- At 05:14:23 +0900, `a1fea3b0` kept the wrapper running when a GPU count
  is malformed: counting uses `expr` rather than shell arithmetic,
  `LSB_HOSTS` is split without globbing, and a count that is not a plain
  number of at most six digits is left unknown instead of written into
  `status.json`.
- At 06:02:31 +0900, `d94386aa` completed this stage (contract RES-36):
  - `add --gpus N`, `change --gpus N`, and `change --clear-gpus` (0 to
    100000; setting and clearing together, or an invalid count, are
    refused without changing the queue). The count is on `QueuedCommand`
    and `JobSpec`, outside the fingerprint and outside the matrix base,
    so a partial matrix edit keeps the group. `copy` keeps it, and
    `--filter-changed` ignores it.
  - `run.PrepareJobEnvironments` always sets `ROTARI_GPUS`, empty without a
    count, over `--env` and the inherited environment. A manual trial and
    the conformance test both saw an outer `ROTARI_GPUS=9` reach the job
    before this; reverting the override makes the test fail.
  - Manifests: `gpus`, and `matrix_gpus` when members differ (the base
    `gpus` is then left out, since TOML cannot write null); YAML, TOML,
    and JSON round-trip.
  - Display: `show JOB` prints `GPUs: N` for a queued job and
    `GPUs: N (SOURCE)` for an attempt, or the job's count as `option`
    before the attempt records one; the attempts table has a GPUS column
    once an attempt recorded a count. `show --json` and `/api/run` give the
    job's `gpus` and each attempt's `gpus`/`gpus_source`
    (`jobstatus.AttemptFacts`); the Web run table has an automatic GPUs
    column. The Python client takes `gpus` from the generated CLI metadata.
  - The SSH executor's wrapper does not detect GPUs; its running record
    keeps the `--gpus` count as `option`. Documented in
    [EXECUTORS.md](../../docs/EXECUTORS.md) and
    [RUNNING.md](../../docs/RUNNING.md#gpu-counts).
  - Conformance `TestAttemptsRecordTheirGPUCount` (refusals, queue display,
    change output, a run with jobs given, detected from
    `CUDA_VISIBLE_DEVICES`, and unknown under an inherited `ROTARI_GPUS`;
    `show`, JSON, `/api/run`, `copy`, `--filter-changed`) and
    `TestMatrixMemberGPUsSurviveManifestRoundTrip`; the add/change flag-pair
    inventories include `--gpus` and `--clear-gpus`.
  - Found on the way and recorded in
    [ISSUES.md](../ISSUES.md): an inherited `ROTARI_WATCHED_DIRS` makes a
    run without `--watch-dir` record written files (reproduced: a job that
    wrote into the inherited directory had it listed in `written.txt`).
- Validation: `scripts/check.sh` passed (vet, Web type check, `go test`,
  `go test -race`; `PATH` and `NODE_PATH` pointed at the default checkout's
  `node_modules`, which this workspace lacks), as did the full
  `go test ./conformance/...`, Python tests (69 passed, 3 skipped), CI's
  Ruff 0.17.1 check and format with `python/pyproject.toml`, the generated
  Python CLI, CLI reference, Python API, and README checks, Prettier and
  `tsc` on the Web assets, and `mkdocs build --strict`.
- Next: stage 3, `rotari usage` (GPU hours from `gpus` × run time, unknown
  counts in `GPU UNKNOWN`), then stage 4, duration estimates. A real Slurm
  or PBS job has not recorded a count yet; the scheduler paths are covered
  by the wrapper table test and the accounting test only.

### Naming follow-up

- Renamed the resolved job environment variable to `ROTARI_GPU_COUNT` and
  the wrapper-only fallback to `ROTARI_ASSUMED_GPU_COUNT`. The names describe
  counts rather than suggesting a scheduler GPU request or a list of GPUs.
  Earlier work-log entries above retain the names used at the time.
- Updated the CLI description, generated interface metadata, environment
  variable docs, RES-36, and the GPU conformance/unit tests.
- Implementation committed as `0347f5ad` at 10:49:15 +0900; `gpu-record-wip`
  points to it. `main` was not changed and nothing was pushed.
- Focused executor, run, SSH, interface, and GPU conformance tests passed;
  Python tests passed (69 passed, 3 skipped), Ruff checks passed, and generated
  CLI/API docs and schema golden checks passed. `go vet`, Web typecheck, and
  the full `go test ./...` and `go test -race ./...` passed.

### 2026-12-14 (rotari usage)

- At 11:26:48 +0900, `ee0bf20b` completed the `rotari usage` milestone on
  `gpu-record-wip`.
- Added `internal/usage.Collect` to aggregate every started attempt by tag or
  `project`, `script`, `stage`, and `job-name`, across known basedirs by
  default. Retries and failed attempts count; carried results do not. Wall
  time uses each attempt's start/finish (or now while running), GPU hours use
  only recorded GPU counts, and unknown GPU jobs remain explicit.
- Added `rotari usage` with repeatable `--by`, `--since` (default `30d`),
  `--success`, and `--json`; command config and completion follow the
  cross-basedir listing behavior. Extracted command-script identification to
  `internal/jobscript` for both usage grouping and environment-drift checks,
  and added checked attempt-directory enumeration for usage errors.
- Added CLI-38, user documentation, architecture ownership, generated CLI
  metadata/reference, schema/help goldens, flag-pair coverage, and conformance
  for multiple projects across registered basedirs, failures, retries,
  `--success`, `--since`, JSON, and a live retry with a carried result.
- Validation: `scripts/check.sh` passed, including `go vet`, Web typecheck,
  `go test ./...`, and `go test -race ./...`. Focused usage and CLI flag-pair
  conformance passed after the final changes; Python tests passed (69 passed,
  3 skipped), Ruff check/format and generated-file checks passed, and strict
  MkDocs build passed. `pre-commit` was unavailable; Go formatting was checked
  directly.
- Remaining: duration estimates (stage 4). No other usage work is pending.

### 2026-12-14 (duration estimates)

- Implemented stage 4 in the `gpu-usage` workspace based on local
  `gpu-record-wip`; `main` and the remote bookmark remain untouched.
- Added one shared estimate model: successful finished attempts match by
  fingerprint, then same script with compatible shared environment/matrix
  values, then same script. Each estimate reports median, range, sample count,
  and match level.
- Run/retry dry-run text, JSON, and MCP previews now show per-job estimates
  and a concurrency-based total heuristic. Estimates remain informational
  and do not change run-start or plan-revision behavior. `usage --by script
  --estimate` reports historical per-script estimates independently of the
  `--since` usage window.
- Added RUN-31 and CLI-39 coverage and updated the CLI schema, generated
  references, architecture notes, and user documentation.
- Validation: full conformance passed with the shared `node_modules` path;
  `scripts/check.sh` passed (`go vet`, Web typecheck, `go test ./...`, and
  `go test -race ./...`). Python tests passed (69 passed, 3 skipped); Ruff
  0.17.1, generated CLI/reference checks, README sync, and strict MkDocs build
  passed. `pre-commit` was unavailable; `gofmt -l` reported no files.
- Remaining: none. See [work-log.md](work-log.md) for the commit-level record.
