# Plan: A Smoke Run Before the Real Run

Created: 2026-12-14 (before implementation)
Status: done. Implemented and verified. The user accepted the D1–D7
recommendations on 2026-12-14; the implementation history is in
[work-log.md](work-log.md).

Sixth plan from the 2026-12-13 feedback; the list is in
[scheduler job names](../2026-12-13-scheduler-job-names/plan.md).

## Problem

Before a real run, the user wants to run each job for a few dozen steps on
a test partition (`lustre-test`, a Slurm partition, as the user confirmed
on 2026-12-14), to check two things:

- that it does not crash;
- that it writes its summary.

Their recent losses would each have been found within a minute: a syntax
error from the E-115 patch, and a variable used before it was defined in
the coordinator's 27a. Without such a check, a run takes the real
partition's queue time and GPUs before failing.

## Findings (read 2026-12-14 at `d89e59d1`; confirm before implementing)

- **The pieces exist separately, but nothing joins them.**
  - Jobs read their size from their environment. The user's scripts take,
    for example, `STEPS` and `ZOO6_MODE`; plan #2 warns when one is
    forgotten. The environment is set per job with `add --env KEY=VALUE`.
    `run` cannot override it for one run (`run --env` is the propagation
    mode `ALL|NONE`).
  - `run --executor-option` and `--slurm-options` apply only to jobs
    without their own executor options. A job added with
    `--executor-option -p gpu` would therefore keep the real partition.
  - `run --to-project NAME` runs selected jobs in another project and
    carries no result. This keeps a trial out of the real project's
    history, so a later `--failed`/`--unfinished` rerun and `--match-by`
    are unaffected.
  - `run --watch-dir` (RUN-25, plan #4) lists the files each attempt wrote.
    This can show whether a summary was written.
  - `--stage`/`--filter-*` select jobs; a sync `run` exits non-zero when a
    job fails.
- **A trial in the same project would mislead.** Its successes would become
  the latest results. `run --failed` would then skip jobs that only
  "succeeded" for 20 steps, and the overlap warning (RUN-25) would compare
  real runs against trial files. So a trial must live in its own project
  or run kind, never as ordinary results of the real project.

## Proposal

Add `rotari run --smoke`. It runs the selected jobs once, shortened and on a
test target, in a sibling project. It reports pass or fail per job. With
`--then-run`, it starts the real run only if every job passed.

```text
rotari run --smoke [--then-run] [selection and filters as for run]
```

What a smoke run changes comes from a `[smoke]` section in the config, so
the user writes it once:

```toml
[smoke]
env = { STEPS = "20" }                 # overrides each job's own value
slurm_options = ["--partition=lustre-test", "--time=00:05:00"]
timeout = "5m"
expect_written = ["results/**/summary*.json"]  # needs --watch-dir results
```

- Each job runs with these overrides, replacing its own executor options
  and timeout. Its real definition and fingerprint are unchanged.
- The trial runs in project `<project>.smoke`, created as needed. It keeps
  its own history, so the real project's results, `--failed` reruns,
  `--match-by`, and overlap checks never see it. The smoke project's
  overlap index is kept separate as well, so 20-step files never warn
  against real ones.
- A job passes when it exits 0 within the timeout and, if
  `expect_written` is set, wrote at least one file matching each pattern.
- The summary prints each job's result, its log path, and, on failure, the
  diagnosis the user would see for a real failure. The same appears in
  `--json`, in MCP (`rotari_run` with `smoke: true`), and in the Web run
  page, where the run is labelled "smoke".
- `--then-run`, when every job passed, starts the real run with the same
  selection and options in the real project. When any job failed, it
  exits non-zero and starts nothing.

## Decisions

- **D1. Where trials live.** Recommended: a sibling project
  `<project>.smoke`, reusing `--to-project`'s path, so no new rule is
  needed in result resolution. Alternative: a smoke run kind inside the
  same project, excluded from `latest`, carry, filters, and overlap. That
  touches the shared status chain (`internal/jobstatus`) and every view.
- **D2. How the shortening is expressed.** Recommended: environment
  overrides (`STEPS=20`). This is how the user's scripts already take
  size. Alternatives: an extra argument appended to each command, or
  `ROTARI_SMOKE=1` only, leaving each script to shorten itself. Keep
  `ROTARI_SMOKE=1` in every case, so a script can tell it is a trial.
- **D3. Where the settings come from.** Recommended: a `[smoke]` config
  section, with repeatable flags that override it (`--smoke-env`,
  `--smoke-executor-option`, `--smoke-timeout`). Alternative: flags only.
- **D4. Which jobs.** Recommended: every selected job, since each may break
  differently. For a matrix or array, offer `smoke.per_matrix = "first"`
  to try one member, because members differ only in values.
  Alternative: one job per distinct script.
- **D5. The written check.** Recommended: `expect_written` patterns over
  the RUN-25 listing, which requires `--watch-dir`. Without patterns, only
  the exit code counts. Alternative: a `smoke.check` command run after each
  job.
- **D6. `--then-run`.** Recommended: include it. It is what makes the trial
  save time overnight. Without it, the user would chain
  `rotari run --smoke && rotari run` themselves.
- **D7. A queue holder for the real run.** The real run's jobs stay in the
  queue while the trial runs; the trial copies them, not consumes them.
  Recommended: yes, keep the queue untouched until `--then-run` starts the
  real run.

## Validation

- Conformance:
  - Run `run --smoke` on queued jobs that have their own env and executor
    options. Check that the overrides reached the wrapper, the real
    project's queue and history are unchanged, and `--failed` afterwards
    still sees the real results.
  - Check `expect_written` pass and fail.
  - `--then-run`: starts the real run only when every trial passed.
  - Check the JSON and MCP output, and the smoke label in the Web view.
  - Overlap warnings are not shared between `<project>.smoke` and the real
    project.
- Contract rows: new rows for smoke isolation, the overrides, the pass
  rule, and `--then-run`.
- Docs: a "Smoke runs" section in the Slurm guide, with the `[smoke]`
  example.

## Work log

### 2026-12-14

- Plan written from the 2026-12-13 feedback after reading the run options
  (`--to-project`, `--executor-option`, `--watch-dir`, `--env`) and the
  per-job env and executor options. Waiting for D1–D7.
- The user confirmed that `lustre-test` is a Slurm partition, so the
  `[smoke]` example's `--partition=lustre-test` is right, and accepted the
  D1–D7 recommendations.
