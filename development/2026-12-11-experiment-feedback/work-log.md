# Work log: Feedback from an Agent-Driven Experiment Loop

The plan is [plan.md](plan.md). Entries are added after each commit exists.

## 2026-12-11 16:48 +09:00 — `560f6b00` Guide and docs for items 5 and 6; issues for items 2 and 3

- **Change:** `rotari guide` (`cmd/rotari/assets/agent_guide.md`) says to put
  options every `add` repeats, such as `executor` and `executor-option`, in
  the `[add]` section `init` wrote rather than a second `[add]` or the top
  level, and gives an example that makes a shared preparation step its own
  `prep-data` job named in the training jobs' `--depends-on`.
  `docs/CONFIGURATION.md` gained "Defaults for job options" (`[add]` values
  are recorded as if given on the command line, a command-line
  `--executor-option` adds to them, `ROTARI_EXECUTOR_OPTIONS` replaces them,
  `change --executor-option` replaces one job's, and a top-level key would
  make `change` rewrite jobs); `docs/EXECUTORS.md` links to it.
  `development/ISSUES.md` gained four entries: items 2 and 3, and two
  configuration behaviors found while documenting item 6. This plan and the
  work log header were added.
- **Reason:** plan scope 2 and 3. Items 5 and 6 were guide and docs changes,
  made without a plan of their own at the user's request.
- **Plan impact:** item 6 needed no code; the defaults already applied. The
  two configuration behaviors (a command-line value of a repeated option is
  added to the configured values; a top-level value for a `change` option
  rewrites each job `change` touches) are left for a decision and documented
  as they are.
- **Validation:** the record of the checks run before this commit was not
  kept. Its files are covered by the checks recorded for `62134fba` below,
  which ran on that descendant: the guide and doc-link tests in `go test`,
  and `scripts/check.sh`.
- **Remaining:** decisions on the four `development/ISSUES.md` entries.

## 2026-12-11 17:32 +09:00 — `62134fba` Refuse a selection that executes no job (item 1)

- **Change:** new `run.NoMatchingJobsError` (`internal/run/no_match.go`)
  builds `SUBJECT has no jobs matching selection`, counts the jobs by result
  (succeeded, failed, cancelled, unknown outcome, unfinished), and lists the
  failure causes of the finished ones as `--filter-failure-cause` values,
  largest first and shell-quoted. `projectrun.PlanRun` refuses a plan that
  executes no job (`checkExecutesAJob`, right after the queue is planned), so
  `run` and `retry` with or without `--dry-run`, the supervisor's run start,
  and MCP `rotari_preview_run` / `rotari_start_run` fail before a run is
  recorded. `queueedit.Copy` (`copy`, `retry --to-project`) uses the same
  message. The Python client raises `RotariError` with it. Contract RUN-23
  (note in `contracts/02`, status row, SEL-11 sentence in `contracts/06`)
  and conformance test `TestSelectionThatMatchesNoJobIsRefused`. Docs:
  RECOVERING ("Choosing which jobs rerun"), INSPECT, FAQ, PYTHON_CLIENT,
  ARCHITECTURE, and the guide's preview bullet.
- **Reason:** plan scope 1; item 1 of the feedback.
- **Plan impact:** a plain `retry` after every job succeeded now exits 1
  instead of recording an empty run and exiting 0, as planned. The message
  does not say that no run was started, unlike the plan's first wording;
  `copy` shares it and the exit status shows it. `run.PlanRerun` still
  returns plans that execute nothing (its unit tests pin that); the check is
  in its caller `PlanRun`. Existing tests that relied on an empty retry now
  give it a job: conformance `TestRunWaitsForAFinishingSupervisor` (COORD-7)
  adds a failing job before the retry iteration, and
  `TestAcceptedJobLabelAgreesAcrossViews` (DUR-5) adds a job for the retry
  to run beside the accepted one; supervisor
  `TestPrepareRunResolvesReferenceRunBeforeBegin` selects `unfinished`.
- **Validation:** the regression test
  `TestPlanRunRefusesASelectionThatExecutesNoJob` failed before the fix (no
  error) and passed after it. The conformance test, run in a temporary
  workspace on `560f6b00`, failed for the reported reasons. With the built
  binary, `retry --filter-failure-cause` with an absent cause, its
  `--to-project`, and `copy` exited 1 with the message on stderr, and no run
  directory or destination project was created. Package tests for `run`,
  `projectrun`, `queueedit`, `queueops`, `supervisor`, `mcp`, `archtest`,
  `cmd/rotari`, and `webui` passed; `go test ./conformance/...` passed;
  pre-commit passed on the changed files; `scripts/check.sh` passed
  (`go vet`, typecheck, `go test`, `go test -race`).
- **Remaining:** none for item 1.

## 2026-12-11 18:36 +09:00 — `15f5ac67` Merge the machine-output stack (item 4)

- **Change:** merge commit of `main` (`c613164c`) and the machine-output
  stack (`vmzlwluq` to `kntorzup`), which gives `add`, `run`, `retry`,
  `wait`, and `status` versioned `--json` receipts with run IDs. The
  reconciliation is recorded in the
  [machine-output work log](../2026-12-11-machine-output/work-log.md).
- **Reason:** item 4; the user asked to integrate the stack instead of
  reimplementing it.
- **Plan impact:** item 4 is done. The RUN-23 message no longer lists an
  unknown outcome under `--filter-failure-cause error`, because the merged
  filter cannot select an unknown outcome by cause; it is still counted as
  `with an unknown outcome`. Item 2 was decided after this commit (1a, and
  1d only in a dry run); the plan was revised to say so.
- **Validation:** see the machine-output work log entry for this commit.
- **Remaining:** item 2 (plan phases 7 and 8).
