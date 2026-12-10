# Work log: Feedback from Running Ten GPUs on Slurm

The plan is [plan.md](plan.md). It was written after these commits.
Validation lists the commands run while each commit was prepared; the
checks run on the whole stack are under the last heading.

## Running jobs failed during a scheduler outage (item 2)

Commit: `1d5fcd60` (2026-12-11 00:37:43 +09:00).

**Change:**

- `internal/executor/scheduler_shared.go`: `waitForSchedulerResult` passes
  whether the queue answered to `resolveMissingSchedulerState`. The
  accounting wait starts and ends only on such polls; a failed query keeps
  waiting with backoff.
- `slurm.go`, `pbs.go`, and `lsf.go` read each scheduler's "job no longer
  known" message as the job having left the queue: Slurm
  `Invalid job id specified`, PBS `Unknown Job Id` or `Job has finished`,
  LSF `Job <N> is not found`. These used to count as query failures.
- New tests:
  - `TestWaitForSchedulerResultKeepsWaitingThroughQueryFailures`
  - `TestWaitForSchedulerResultCompletesAccountingWaitOnlyWhenQueueAnswers`
  - `TestWaitSlurmJobKeepsWaitingWhileSlurmCommandsFail`, which replays the
    user's error
  - `TestSlurmJobStateReadsInvalidJobIDAsLeftQueue`
  - `TestPBSJobStateReadsUnknownJobAsLeftQueue`
  - `TestLSFJobStateReadsJobNotFoundAsLeftQueue`
- Documents:
  - DUR-11 in `contracts/04-coordination-and-safety.md`, with its row in
    `contracts/README.md`;
  - the scheduler wait in `contracts/02-run-lifecycle-and-execution.md`;
  - `docs/EXECUTORS.md`;
  - a Resolved entry in `development/ISSUES.md`.

**Reason:** plan item 2, the user's most painful problem. Slurm jobs
19792185 and 19792186 were recorded failed 66 seconds after `squeue` and
`sacct` began failing with `Unable to process configuration file`. Their
wrappers later wrote exit code 0.

**Plan impact:** decision 1 implemented. No conformance test was added,
because the outage would have to outlast the binary's 60-second accounting
wait. DUR-11's row in the status table is `pending`; the unit tests above
cover it.

**Validation:**

- The six new tests failed before the fix, and the Slurm replay reproduced
  the user's error.
- After the fix, `go test ./internal/executor` passed except two
  local-executor timeout tests, which passed alone. The load average was
  about 146; those tests do not touch this code.
- `go test ./cmd/rotari -run 'Slurm|PBS|LSF|SGE|Scheduler|MixedRun'`
  passed.
- `go test ./conformance -run 'TestContractStatus|TestConformanceLayout|TestAccountingResultKeepsTheWrapperStart|TestMissingSchedulerCommand'`
  passed.

**Remaining:** change `vtopmlwz` in workspace `machine-scheduler-5664`
rewrites the same functions (see [plan.md](plan.md#status-and-remaining-work)).

## Submissions retried through brief outages (item 1)

Commit: `4c7b1bf4` (2026-12-11 01:01:10 +09:00).

**Change:**

- `internal/executor/scheduler_shared.go`:
  - `classifySchedulerSubmissionFailure` treats an unreadable configuration
    as transient. Through `schedulerCommandUnreachable`, it also treats a
    command that a `PATH` entry names but cannot reach as transient.
  - `schedulerSubmissionRetries` defaults to six retries
    (1, 2, 4, 8, 16, 30 s).
  - Each retry line carries its error. An exhausted retry says how many it
    had and names `--slurm-submit-retry-limit` and
    `ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT`.
- `internal/diagnose/default_rules.go`: the diagnosis names the failure
  "Scheduler submission failed" from the `fatal` or `exec` line.
- New tests:
  - `TestClassifySchedulerSubmissionFailureRetriesUnresolvableCommand`
  - `TestSchedulerSubmissionRetryReportsExhaustedRetries`
  - `TestSubmitSlurmJobOutlastsUnreadableConfiguration`
  - `TestSubmitSlurmJobWaitsForUnreachableSbatch`
  - `TestDiagnoseDefaultCitesFatalSchedulerLine`
  - the conformance test `TestTransientSubmitFailuresAreRetried` (COORD-8),
    in `conformance/04-coordination/submit_retry_test.go`
- Documents:
  - COORD-8 in `contracts/04-coordination-and-safety.md`, with its row;
  - the retry bullet in `contracts/02-run-lifecycle-and-execution.md`;
  - `docs/EXECUTORS.md` and `docs/LOCAL_DIAGNOSIS.md`.

**Reason:** plan item 1. The user's `RETRY_LIMIT=30` never applied, because
both failures were classified permanent. The error was recorded, but the
diagnosis called it a missing command.

**Plan impact:** decision 2 implemented.

**Validation:**

- The new unit tests failed for the reported reasons before the fix.
- After the fix, these passed:
  - `TestTransientSubmitFailuresAreRetried` and `TestMissingSchedulerCommand`
  - `go test ./conformance -run TestContractStatus`
  - `go test ./internal/executor ./internal/diagnose ./internal/run ./internal/supervisor ./cmd/rotari`
- `gofmt -l` and `go vet` on the changed packages were clean.
- `pre-commit` is not installed, so it was not run. The `bug-report` check
  was not run.

**Remaining at that commit:** three Open entries in `development/ISSUES.md`:

- a supervised run's `submit` and `retry` lines go to `/dev/null`;
- `show -j` of a never-submitted job shows `(No stdout log)` and status
  `unknown`;
- the live `Job failed:` block omits the failure.

The first entry is addressed by the follow-up below.

## Projects named after their directory (item 3)

Commit: `6182e29b` (2026-12-11 01:16:16 +09:00).

**Change:**

- `cmd/rotari/init_workspace.go`:
  - `directoryProjectName` makes the project default to the current
    directory's name.
  - `init` fails when that name cannot be a project, for example `latest`.
  - `init` prints `Created .rotari.toml: basedir ".rotari-state", project "<dir>"`.
- `cmd/rotari/add.go`: `warnOfUnconfiguredProject`, used by both `add` and
  `cmd/rotari/import.go`, warns when `--project-name`,
  `ROTARI_PROJECT_NAME`, or import's PROJECT argument creates a project other
  than the configured one. `copy --to-project` does not warn.
- `cmd/rotari/assets/agent_guide.md`: omit `-p` in a workspace; `show`
  prints the resolved project.
- Tests in `conformance/01-resolution/workspace_config_test.go`:
  - `TestWorkspaceInitDefaultTemplate` (RES-24) was updated.
  - `TestCreatingAnUnconfiguredProjectWarns` (RES-33) was added, with 10
    subtests including `import`.
- Documents:
  - RES-24 and RES-33 in `contracts/01-resolution-and-config.md`, with
    their rows;
  - `docs/CONFIGURATION.md`;
  - `docs/GETTING_STARTED.md`, with `README.md` regenerated by
    `scripts/sync_readme.py`.

**Reason:** plan item 3, and the user's view that an AI's mistake is the
tool's fault. The guide had told agents to pass `-p` everywhere, and
`add -p` and `import` could start a second project silently.

**Plan impact:** decision 3 implemented. The agent's suggestions were
handled as follows:

- *Show where a command resolves:* already covered by `init`, `show`, and
  `add`'s output.
- *Say in the guide that `-p` is unnecessary:* adopted.
- *Stop on a mismatch:* reduced to a warning.

**Validation:**

- By hand in a workspace without `-p`:
  - `add`, `show`, and `check` used the workspace project.
  - `show`, `run`, `retry`, `change`, `copy`, `delete`, `remove`, `lineage`,
    and `export` given a missing project failed and listed the projects.
  - `reset -p` created the project silently.
- These passed:
  - `go test ./conformance/01-resolution -run 'TestWorkspaceInit|TestAddWarnsOfAnUnconfiguredNewProject'`,
    under the test's former name
  - `go test ./cmd/rotari`
  - `go test ./conformance -run TestContractStatus`
- `go test ./conformance/01-resolution ./conformance/03-interfaces` passed,
  including `TestWorkspaceInitDefaultTemplate` and the renamed
  `TestCreatingAnUnconfiguredProjectWarns`, except one failure:
  `TestAggregateCommandsIgnoreImplicitLocationDefaults`, with "server did
  not become ready" at a load average of about 114. It passed when rerun
  alone.
- It was not checked whether the new conformance tests fail on the parent
  revision.

**Remaining:** an Open `development/ISSUES.md` entry for `reset -p`
creating a project. No real-agent trial of the guide change has been run.

## Waiting for the first of several runs (item 4)

Commit: `5bed37f6` (2026-12-11 01:31:34 +09:00).

**Change:**

- `cmd/rotari/wait.go`:
  - `wait --any` (`cmd/rotari/cli_spec.go`; command-line only) makes
    `waitTargetsControlled` stop following the other runs once one ends.
  - It prints every run that ended and exits with their highest exit code.
  - `printStillRunning` lists the runs that continue and the
    `rotari wait --any RUN_ID...` command that waits for the next.
  - `waitResult` gained `stopped`, so a follower that was stopped is not
    mistaken for a run that exited 0.
- `python/rotari/client.py`: `wait(any=True)` accepts fewer summaries than
  selectors, in selector order. `generated_cli.py`, `docs/CLI_REFERENCE.md`,
  and `docs/python-api.md` were regenerated.
- Tests:
  - `TestWaitAnyReturnsWhenTheFirstRunEnds` (CLI-32) in
    `conformance/03-interfaces/wait_test.go`, with runs in two state
    directories named by run ID alone;
  - `test_wait_any_returns_only_the_runs_that_ended` in
    `python/tests/test_object_api.py`;
  - the `wait` flag-pair count and the golden `schema.json`, updated.
- Documents:
  - CLI-32 in `contracts/03-server-and-command-interfaces.md`, with its row;
  - `docs/RUNNING.md`: one `wait` across repositories, `--any`, and its
    caveats;
  - `docs/PYTHON_CLIENT.md`;
  - the agent guide;
  - a Resolved entry in `development/ISSUES.md`.

**Reason:** plan item 4. The user had written a background watcher per
repository, though `wait A B C` already crossed repositories; nothing
returned when the first run ended.

**Plan impact:** decision 4 implemented.

- `--all` stays one state directory.
- MCP's `rotari_wait_run` was not extended.

**Validation:**

- By hand from an unrelated directory, `wait --any repoA repoB` returned
  after 3 s with repoA's exit code 1. It listed repoB as still running, and
  repoB continued. With `--json`, it printed only repoA's summary.
- These passed:
  - `go test ./conformance/03-interfaces/... ./cmd/rotari`
  - `go test ./conformance -run TestContractStatus`
  - the Python tests (66 passed, 2 skipped), run with
    `uv run --system-certs --no-project --with pytest`
  - `ruff format` and `ruff check`
  - a regenerated `generated_cli.py` was identical
  - `generate_cli_reference.py --check`,
    `generate_python_api_docs.py --check`, and `sync_readme.py --check`

**Remaining:** no real-agent trial of the guide's new `wait` rule has been
run.

## Whole stack

`scripts/check.sh` on `5bed37f6`, with all four commits, ran from
2026-12-11 01:31:42 to 01:50:12 +09:00 at a load average of about 110 to
135. `go vet`, `npm run typecheck`, `go test`, and `go test -race` all
passed: the script ended with `==> all checks passed` and exit status 0.

## Follow-up: persist submission failures after recovery (item 1)

The earlier implementation did not complete item 1: `server.Start` directs
supervisor stdout/stderr to `/dev/null`, so retry messages sent through
`jobLogf` were lost. A successful retry also removes the reason from the
final result.

**Reproduction before the repair:** extended
`TestTransientSubmitFailuresAreRetried` to run a fake `sbatch` that fails
with an unreadable configuration, fails again with a controller outage,
then succeeds. The test uses the real CLI and supervisor, not a direct
executor call. After correcting an initial test assumption (a successful
accounting result legitimately has `error: "completed"`), this command
failed for the reported missing history:

```sh
go test ./conformance/04-coordination -run 'TestTransientSubmitFailuresAreRetried/unreadable_configuration/async=false/array=false$' -v -count=1
```

The failure was `submission failure history was lost after a successful
retry`; the saved events contained only `queue`, `accounting`, and `result`.

**Change:**

- `schedulerSubmissionRetryPolicy.submitJobs` records each failed submit
  command in the existing attempt-level `scheduler_events.jsonl`, before
  retrying. It covers Slurm, PBS, LSF, and SGE; a native array's rejection is
  recorded for every affected task.
- `submit` events include timestamp, submission number, retry limit, error
  and command output, and `retrying` with the next delay or `failed`.
  Repeated errors and exhausted retries remain inspectable after the
  supervisor exits, including when a later submission succeeded.
- Log-write/size-limit errors are returned together with the original
  submission error, without another submission. Query/result diagnostics
  keep their existing bounded, best-effort behavior. General supervisor
  stdout, job stdout/stderr, and the final job status are unchanged.
- The existing `bug-report` collection includes these events; its heading
  now says submission and query outcomes. Explicitly selecting a successful
  attempt also includes its recovered failures.
- COORD-8, scheduler event/retry notes, the executor guide, architecture,
  this plan/log, and the resolved issue were updated.

**Validation:**

- `go test ./internal/executor -run 'Submission|Submit|SchedulerEvents' -v -count=1`
  passed, including repeated/exhausted failures, permanent/ambiguous
  failures, and unwritable/full log handling.
- `go test ./conformance/04-coordination -run 'TestTransientSubmitFailuresAreRetried|TestMissingSchedulerCommand' -v -count=1`
  passed: normal sync and quiet async runs, each with a single job and a
  native array, retain both distinct errors in every affected attempt and
  expose them through `bug-report` after success.
- `go test ./internal/executor ./internal/bugreport ./conformance` passed.
- `pre-commit run --files ...` could not run: `/bin/bash: line 1:
  pre-commit: command not found`. `gofmt -l` on the changed Go files was
  empty. The editor diagnostics tool is unavailable; Go tests/builds are
  used for validation.
- Built the current CLI and collected `bug-report --output` from the saved
  pre-fix regression state (run `20261210-165442-6ae5f660`, 23 files).
  Scheduler executables were deliberately unavailable during collection,
  avoiding real cluster queries. An independent agent, given only that
  bundle and the symptom, could prove final success but could not verify
  historical submission failures or retries: the event log held only
  queue/accounting/result records. It correctly distinguished collection-time
  query errors from the incident and asked for submission timestamps,
  errors/output, and retry/backoff history, now recorded by this repair.
  This used the state produced before the fix in this workspace rather
  than repeating the same reproduction in a temporary workspace.
- `scripts/check.sh` passed on the repaired full stack: `go vet`,
  `npm run typecheck`, `go test -timeout 15m ./...`, and
  `go test -race -timeout 15m ./...`. It ended with
  `==> all checks passed`, exit 0. No repository code changed after this
  full check; only this validation record was completed.
- Removed this repair's temporary binary, diagnostic bundle, and the two
  saved failed-test fixtures. Other sessions' files and workspaces were
  left untouched.
