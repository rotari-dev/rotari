# Plan: Feedback from an Agent-Driven Experiment Loop

Created: 2026-12-11 (before implementation)
Status: Items 1, 5, and 6 done; item 2 awaits a decision; item 3 has an
approved direction in a separate plan; item 4 is left to the machine-output
stack. See [work-log.md](work-log.md).

## Problem

On 2026-12-11 the user of the
[Slurm cluster feedback](../2026-12-11-slurm-cluster-feedback/plan.md), who
drives rotari through a coding agent for speech-enhancement experiments,
reported what helped (the "Failures by cause" summary, `rotari note`, one
`wait` across projects) and six problems:

1. **`retry --filter-failure-cause` matched nothing silently.** The user
   passed `error`; the jobs' cause was the diagnosis `Python exception`. A
   new run was still created and ended "Run failed", so a cycle was wasted
   on a retry that retried nothing. They ask for an error listing the cause
   names.
2. **Jobs run the code in the working directory, not the recorded
   revision.** The run records `Source: git … (clean)`, but an old file of
   the same name left in `scripts/` ran when the new code was put elsewhere,
   and overwrote another experiment's results. Edits during a run can reach
   jobs that start later. Suggestions: run from a checkout of the recorded
   revision, or at least warn at `run` when an executed file differs from
   the latest commit.
3. **A running project cannot take another run.** The user creates projects
   such as `se-iterative-refine-e76` to add one job beside a long run, and
   asks for concurrent runs in one project or adding jobs to a running run.
4. **`add` and `run` have no `--json`.** Scripts take the run ID with
   `grep "Run:"`.
5. **Two jobs built the same training data at once** and corrupted it. They
   forgot `--depends-on`; a guide example would make agents use it.
6. **Every `add` repeats all `--executor-option` values** (partition,
   excluded nodes, GPUs); they ask whether `.rotari.toml` can hold defaults.

## Findings (verified 2026-12-11 on `main` at `d37b00f2`)

- Item 1, reproduced with the binary: after a run whose failed job is
  diagnosed `Python type or value error`,
  `retry --filter-failure-cause error` printed `Submitted: 0`,
  `Excluded: 2` and recorded a run of carried results that ended `Run
  failed`. The same happens for any selection that matches nothing:
  `run --filter-exit-code 7`, or a plain `retry` after a successful run,
  creates a run that executes no job and exits 0. `run.PlanRerun` returns
  such a plan by design and `projectrun.PlanRun`, shared by the supervisor's
  run start, `run`/`retry --dry-run`, and MCP `rotari_preview_run` /
  `rotari_start_run`, accepts it. `copy` and `retry --to-project`, which
  select through `queueedit.Copy`, already refuse with `run RUN has no jobs
  matching selection`.
- Item 2: `internal/sourcerev` records git `HEAD` and whether *tracked*
  files differ (`git status --porcelain --untracked-files=no`), once, before
  the run dispatches its first job (RUN-15). An untracked file is not
  reported, and edits after that read are not recorded. Jobs execute in the
  run's working directory by design.
- Item 3: one active run per project already existed in the initial
  repository commit (2026-09-19). The 2026-10-06 review retained that
  restriction and did not pursue additions to a running run
  ([work during runs](../2026-10-05-work-during-runs/plan.md),
  [active-run additions](../2026-10-06-active-run-additions/plan.md)).
  Queue edits beside an active run are allowed and run next; `retry` on a
  running project already suggests `--to-project`.
- Item 4: implemented in an unmerged stack in workspace
  `machine-output-5664` (changes `vmzlwluq` to `vutrpltu`, plan
  `development/2026-12-11-machine-output/plan.md` there): versioned JSON
  receipts for `add`, `run`, and `retry`.
- Item 5: `rotari guide` has no example of a shared preparation step.
- Item 6: already possible. `add --executor` and `--executor-option` are
  not command-line only, so `executor` and `executor-option` in the `[add]`
  section of `.rotari.toml` apply to every `add` (checked with the binary).
  Neither the configuration docs nor the guide say so.

## Scope and decisions

1. **Item 1 (fix).** A `run` or `retry` whose selection executes no job
   fails before it records a run. This covers result filters, `--filter-*`
   conditions, scopes, and `retry`'s default failed-and-unfinished
   selection, so a plain `retry` after a fully successful run now fails
   instead of recording an empty run and exiting 0. Reasons: a run that
   executes nothing is never what was asked for; `copy` and `--to-project`
   already refuse the same selection; and AGENTS.md forbids success-shaped
   fallbacks.
   - The check is in `projectrun.PlanRun`, so the supervisor's run start,
     `--dry-run`, and both MCP run tools report it. The Python client calls
     the CLI.
   - The message keeps copy's wording (`SUBJECT has no jobs matching
     selection`, where SUBJECT is `run RUN` or `queue "PROJECT"`), counts the
     jobs by result, and lists the failure causes of the finished ones as
     `--filter-failure-cause` values with counts, largest first, quoted as
     the "Failures by cause" hints quote them, so the cause names can be
     pasted. `copy` and `retry --to-project` print the same message through
     `run.NoMatchingJobsError`. It does not say that no run was started, as
     first planned: `copy` shares it, and exit status 1 without a "Run
     started" header already shows it.
   - New contract ID RUN-23, with a conformance test through the binary
     covering `retry --filter-failure-cause` and its `--dry-run`,
     `run --run-id` with the same filter, `retry --to-project`, `copy`, and a
     plain `retry` with nothing to retry.
2. **Items 5 and 6 (guide and docs).** Small guide and documentation
   changes made directly, without a plan of their own; see the work log.
3. **Item 2 (not implemented; needs a decision).** Recorded in
   `development/ISSUES.md` with the options below.
   **Item 3 (direction approved; not implemented).** The user approved
   concurrent runs without a permission option and allowing an interrupted
   run to remain unresolved while independent runs start. Retrying that
   interrupted run still requires recovery. See the
   [concurrent-project-runs plan](../2026-12-11-concurrent-project-runs/plan.md)
   for implementation phases, interface decisions, and the separate
   discussion of bounded additions to an active run.
4. **Item 4 (not duplicated).** It is covered by the unmerged
   machine-output stack.

### Options for item 2 (for a later decision)

- Run each run from a checkout of its recorded revision (a git worktree or
  `jj workspace`). This changes where jobs write relative outputs and which
  untracked inputs (data, configs) they see, so it needs its own design.
- Warn at `run` when a file named in a job's command is untracked or
  modified relative to `HEAD`. It would not catch the reported case if the
  old file in `scripts/` was committed.
- Record untracked files in the git source record, or re-read the revision
  when each job starts and record the jobs that ran after it changed. The
  second covers edits during a run; with jj each read is one more operation.

## Phases

1. This plan.
2. Items 5 and 6: guide and documentation, done first as the smaller work.
3. `development/ISSUES.md` entries for items 2 and 3; work log.
4. Item 1: a regression test that fails first, the fix, the conformance
   test, contract, and documentation.
5. Validation: focused tests, `go test ./conformance`, pre-commit on the
   changed files, and `scripts/check.sh`.

## Remaining work

- A decision on item 2 and on the two configuration issues found while
  documenting item 6 (`development/ISSUES.md`).
- Item 3's interface/state design and implementation in the
  [concurrent-project-runs plan](../2026-12-11-concurrent-project-runs/plan.md).
  Active-run job additions remain a separate design discussion.
- Item 4 lands with the machine-output stack; that stack and this change
  both edit `cmd/rotari/assets/agent_guide.md`, so whichever lands second
  merges by hand.
