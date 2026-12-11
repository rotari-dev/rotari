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

## 2026-12-11 18:37 +09:00 — `13754b49` Plan item 2 and log the machine-output merge

- **Change:** the plan records the item 2 decision (options 1a and 1d, the
  second only in a dry run) and phases 7 and 8; the entry above logs
  `15f5ac67`.
- **Reason:** the user chose 1a and 1d: experiments are often run without
  committing, so a warning at every `run` would be noise, and `--dry-run`
  is used mostly by agents.
- **Validation:** documentation only.
- **Remaining:** phases 7 and 8.

## 2026-12-11 18:44 +09:00 — `4d411c20` Record untracked files in a git run's source (item 2, 1a)

- **Change:** `sourcerev` reads git with one `git status --porcelain=v1 -z
  --untracked-files=normal` and counts the `??` entries in the new
  `untracked` field of `model.SourceRevision`; other entries still set
  `dirty`. `model.FormatSourceRevision`, which show, lineage, Web, MCP, and
  report use, prints `(clean)` only with neither, otherwise `(uncommitted
  changes)`, `(N untracked path[s])`, or both. `lineage` prints both sides
  when only their untracked counts differ, without calling the repository
  `unknown`. RUN-15 and `docs/INSPECT.md` say so.
- **Reason:** the reported run recorded `(clean)` while it ran a script git
  did not track.
- **Plan impact:** as planned. `--untracked-files=normal` overrides a
  user's `status.showUntrackedFiles=no`; `-uall` is avoided so a large
  untracked data tree cannot reach the 30 s timeout and lose the record.
  The rename test now uses git's real `-z` rename format.
- **Validation:** `go vet`; package tests for `sourcerev`, `model`,
  `runlineage`, `mcp`, `web`, `report`, `projectrun`, and `cmd/rotari`;
  `go test ./conformance/02-lifecycle`; pre-commit on the changed files.
  The full `go test ./conformance/...` and `scripts/check.sh` ran with the
  next commit, which contains this one.
- **Remaining:** 1d.

## 2026-12-11 19:20 +09:00 — `499813d3` Warn in a run preview about code the source record would not hold (item 2, 1d)

- **Change:** `run`/`retry --dry-run` print a `WARNING:` line on stderr for
  each shell script or Python file an executed job runs that is untracked,
  ignored, or modified in git, or outside the jj snapshot; `--json` and MCP
  `rotari_preview_run` list them in `uncommitted_files`. The files come
  from `artifact.CodeFiles` (the scripts and Python files artifact
  discovery inspects), resolved on each job's working directory as the run
  resolves it; `sourcerev.CheckFiles` asks the VCS, and
  `projectrun.UncommittedCode` joins them for both interfaces. New contract
  RUN-24; `docs/RECOVERING.md`, `docs/INSPECT.md`, `docs/MCP.md`,
  `docs/ARCHITECTURE.md`, the agent guide, and the `development/ISSUES.md`
  entry are updated.
- **Reason:** item 2; the reported mistake ran an older script while the
  run's record showed a clean commit.
- **Plan impact:** the program path (argv[0]) is not checked, unlike the
  plan's first wording: it flagged `.venv/bin/python`, an ignored
  virtualenv file, in every Python job. git uses `--ignored=traditional`
  with `:(literal)` pathspecs, because `--ignored=matching` lists only an
  ignored directory, and `--no-optional-locks`, so a preview does not
  write the index. Checking a jj repository snapshots its working copy, as
  the run's recording does; the MCP tool description says so and the tool
  stays read-only for rotari. The commit was rebased onto `f275a985`
  (another thread's experiment-reports plan), resolving its
  `development/ISSUES.md` entry next to this one.
- **Validation:** unit tests `TestCodeFiles`, `TestCheckFilesGit`, and
  `TestCheckFilesJJ`; conformance `TestRunPreviewWarnsAboutUncommittedCode`
  and `TestMCPRunPreviewListsUncommittedCode`. A manual trial with a
  temporary state directory warned for an untracked `scripts/new.sh` and
  an ignored `out/gen.py` but not a committed `scripts/old.sh`, gave the
  same files in `--json` with empty stderr, and printed no warning for the
  real run. `go vet ./...`, `go test ./internal/... ./cmd/rotari/`,
  `go test ./conformance/...`, the CLI reference check, pre-commit on the
  changed files, and `scripts/check.sh` passed before the rebase; after
  it, pre-commit on the resolved `development/ISSUES.md` and the contract
  table test passed.
- **Remaining:** re-reading the revision as each job starts (1c), running
  from a checkout of the recorded revision (2a/2b), and the warning's
  limits (Python imports, `-m` modules, a stale committed file, a script
  in another repository) stay open in `development/ISSUES.md`.
