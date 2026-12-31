# Plan: Catch a Forgotten `--env` When Adding a Job

Created: 2026-12-13 (before implementation)
Revised: 2026-12-13 — D1–D4 decided as recommended; see "Implemented".
Status: done. Implemented as contract CLI-35; see [work-log.md](work-log.md).

Second of six plans from the 2026-12-13 feedback; the list is in
[scheduler job names](../2026-12-13-scheduler-job-names/plan.md).

## Problem

The user's agent forgot an environment variable twice:

- E-125 left out `STEPS`, so a job meant for 150k steps ran 30k, the
  script's default. The run succeeded; the mistake showed only in the
  results.
- E-154 and E-155 left out `ZOO6_MODE`.

The user suggests either a warning when `--env` differs from the previous
run of the same job name or script, or a way to declare required variables.

## Findings (verified 2026-12-13 on `main` at `de908b1e`)

- `add --env KEY=VALUE` stores the values on the job
  (`QueuedCommand.Environment`); `[add]` configuration can supply defaults.
  `model.ValidateEnvironment` checks their form only.
- `queueops.Add` (`internal/queueops/add.go`) is the shared add path for the
  CLI, the Web API, MCP, and the Python client. Inside the project's queue
  lock it already builds two warnings that do not reject the job: duplicate
  fingerprints (CLI-18) and unexpanded `$VAR` arguments (CLI-25). Both
  appear on stderr, with `--quiet`, and in `--dry-run`.
- Those warnings look only at the project's own queue. This user often makes
  a new project for one job beside a long run (such as
  `se-iterative-refine-e76`), so the previous job with the same script is
  often in another project of the same basedir.
- Job names here encode the experiment (`cap_c8_k2_s0_e174`), so two jobs
  rarely share a name; matching by name alone would miss both incidents.
- rotari has no notion of a job's "script". The command is an argv such as
  `python train.py --lr 0.1` or `sh -c '…'`.
- Reading every project's queue on each `add` costs one file read per
  project, which matters on NFS (see
  [NFS read performance](../2026-10-15-nfs-read-performance/plan.md)).

## Options

- **A. Warn on drift from the previous similar job.** At `add`, find the
  most recently added job in the basedir with the same script, and warn
  when its environment *keys* differ: "STEPS was set on job
  `cap_c8_k2_s0_e173` (project P) and is not set here". Values are not
  compared, since they are meant to vary. This needs no setup, but it relies
  on a heuristic for "same script", and it can only follow the previous job,
  including its mistakes.
- **B. Declared required variables.** The configuration names variables a
  job must have, and `add` refuses a job without them, for example
  `[add] require-env = ["STEPS"]` in `.rotari.toml`, optionally per script.
  This is exact and stops the job, but someone has to write the
  declaration, and a variable that only some scripts need (`ZOO6_MODE`)
  needs the per-script form.
- **C. Guide advice only.** `rotari guide` tells agents to make scripts
  fail on a missing experiment variable (`${STEPS:?}` in shell,
  `os.environ["STEPS"]` in Python) instead of defaulting it. This changes
  no code and catches the mistake in any launcher, but only in scripts that
  follow it.

## Decisions (decided 2026-12-13, as recommended)

- **D1. Which options.** Recommended: A and C. A catches both incidents with
  no setup, and C removes the cause in the user's own scripts. B can follow
  if A's matching proves too loose.
- **D2. What "same script" means (for A).** Recommended: the first argument
  of the command, or the first argument after a known interpreter (`python`,
  `python3`, `uv run`, `bash`, `sh`; skipping its options), compared as
  written. For `sh -c SCRIPT`, the first word of the script. A command
  matching nothing has no previous job, and no warning.
- **D3. Where to look (for A).** Recommended: every project in the basedir,
  reading only queues changed in the last 30 days, newest first, stopping at
  the first match. Alternative: only the same project, which would have
  missed the incidents.
- **D4. Which keys count (for A).** Recommended: keys set with `--env` or
  `[add]` defaults; rotari's own `ROTARI_*` variables and the inherited
  process environment are ignored. Warn on keys the previous job had and
  this one lacks, and note new keys only as "also sets".

## Scope if D1 is A and C

- `queueops.Add` builds the warning beside CLI-18 and CLI-25, so every
  interface gets it; `change --env`, which replaces a job's environment,
  gets the same check against the job's previous environment.
- Array tasks and matrix members are one job for this check: the job is
  compared once, not per task.
- Warnings travel as the other two do: the CLI prints them on stderr (the
  `add --json` object on stdout has no warnings), and the Web API returns
  them (`internal/webui/webui.go`, `editor.Warn`). Whether MCP and the
  Python client show them is to be checked while implementing; if they do
  not show the existing two either, record that in `development/ISSUES.md`.
- New contract row beside CLI-18/CLI-25, conformance test with two projects,
  docs in RUNNING.md, and the guide advice for C.

## Implemented (differences from the decisions above)

- **D3, order.** Jobs carry no time they were added, so "most recently
  added in the basedir" is approximated: the project's own queue first (its
  last job of the script), then other projects by queue modification time.
  A newer job of the script in another project does not override an older
  one in the same project.
- **D4, matrix dimensions.** Matrix values are stored as environment
  variables, but `--matrix` sets them, not `--env`; they are left out on
  both sides, so a matrix job is not told it "only sets" its dimensions.
- **Unreadable queues** of other projects produce a warning naming the
  project; they do not stop the add.
- **Known limits, documented in docs/EXECUTORS.md:** the check follows the
  previous job, so after one job leaves a variable out, the next job
  without it is not warned about; and jobs started through a launcher not
  in D2's list (`torchrun train.py`) are compared by the launcher's name.

## Validation

- Conformance: a job added without `STEPS` after a job of the same script
  with it warns, including from another project; the job is still added; a
  different script does not warn; `--quiet` and `--dry-run` still warn.
- Unit tests for the script key (D2).
- A rough timing of `add` with many projects in a basedir on NFS, if the
  user can run it.
