# Work log: keep runs whose coordinator stopped in view

## 2026-12-22 07:22:27 +09:00 — `65846e17` Phase 1: release a run whose scheduler forgot its ended jobs

First committed at 07:02:39 as `14eccffb`, then rebased onto `main`
(`43a0b817`) before it was integrated.

- **Change:** `internal/executor` gains `schedulerForgottenJobAnswers` and
  `schedulerForgotJob` in `scheduler_shared.go`. They hold each scheduler's
  "no longer holds this job" answer: Slurm's `Invalid job id specified`,
  PBS's `Unknown Job Id` and `Job has finished`, LSF's `is not found`.
  Slurm, PBS and LSF polling (`slurmJobState`, `pbsJobState`,
  `lsfJobState`) and the recovery probe (`ExecutionProber.scheduler` in
  `execution_probe.go`) now all use them. When the probe's queue query fails
  with that answer, it counts as a classified empty queue. A terminal
  accounting record then makes the execution `stopped`, with a reason saying
  the queue no longer holds the job. Tests:
  `TestSchedulerExecutionEvidenceReadsForgottenJobAsLeftQueue` (unit, with
  fake `squeue`/`sacct`/`qstat` through the real query runner) and
  `TestUnlockReadsAJobTheSchedulerForgotAsStopped` (conformance, SAFE-16).
  SAFE-16 in `contracts/04-coordination-and-safety.md` and its row in
  `contracts/README.md` name the case. `docs/OPERATIONS.md` explains it, and
  the release note is `changes/unreleased/unlock-forgotten-scheduler-job.md`.
  The plan's status and the ISSUES.md item were updated.
- **Reason:** phase 1 of the [plan](plan.md), problem B. All 39 releases
  recorded on this host since 12-14 used `--assume-stopped`. Of their 458
  recorded executions, 423 were `unknown` only because squeue answered
  `Invalid job id specified` for a purged job. That made the attestation
  routine.
- **Plan impact:** phase 1 done. The user accepted the recommendations for
  D1–D4 (state-directory scope, CLI on stderr, release as the dismissal,
  `retried_by` if cheap). The other `unknown` reasons in those records
  (missing `job.json`, c1-capacity inventory cases) stay out of scope.
- **Validation:**
  - The unit test failed before the fix with the production message
    (`queue query failed: squeue: exit status 1: slurm_load_jobs error:
    Invalid job id specified`) for Slurm and both PBS answers, and passed
    after it.
  - The conformance test failed on `main` (`dcc1bce0`) in a
    temporary workspace for the forgotten case and passed
    with the fix. Its controller-timeout case passed on both.
  - A real-cluster `unlock --dry-run` preview, on a copy of project cap-e714
    with an isolated master directory: the old build read all 12 Slurm
    executions as `unknown`; the fixed build read all 12 as `stopped` from
    `scheduler_accounting`. The coordinator stayed `unknown` there only
    because the preview ran on ks001 and the coordinator had run on ks000.
  - The full `scripts/check.sh` (8 CPUs) passed with exit 0 on the
    pre-rebase commit.
  - After the rebase, `go test ./internal/executor ./internal/project` and
    the `Execution|Unlock|Slurm|PBS|LSF|Scheduler` subset of
    `./conformance/03-interfaces` passed.
- **Remaining:** phases 2 and 3. The runs still interrupted on this host
  (cap-e714, cap-e685/697/698/699 and older ones) are untouched, waiting for
  the user's decision. Releasing them from ks000 no longer needs an
  attestation for their Slurm jobs.

## 2026-12-22 08:08:05 +09:00 — `f233a29a` Phase 2: keep interrupted runs in view from every project

First committed at 07:22:27 as `dabbb627` on top of phase 1. It was rebased
onto `main` as `7dcaca40` (07:51:35), and again as `f233a29a` after
`2552444c` landed, before it was integrated.

- **Change:**
  - `internal/runview/interrupted_runs.go` adds `InterruptedRuns(baseDir)`.
    It reads every project of the state directory with
    `project.InspectWithoutCleanup` and keeps the open runs whose state is
    interrupted. For each it gives the job counts (`LoadRun` +
    `runlineage.Summarize`) and when the coordinator stopped. Read errors are
    returned joined, not skipped.
  - `InterruptedRunsNotice` writes one line naming up to 5 runs (oldest
    first), with "and N more (rotari runs --interrupted lists them)". The
    caller supplies the recovery hint.
  - CLI (`cmd/rotari/interrupted_notice.go`): `status`, `runs`, `jobs`,
    `show`, `lineage`, `wait`, `run`, `retry`, `add`, `change` and `usage`
    print it on stderr as `WARNING:`, with a `rotari continue … --dry-run`
    hint. `runs` and `jobs` print it only when given `--basedir`, since
    without one they list every registered state directory. The CLI refuses
    nothing (D2). The basedir comes from `cliResolvedBaseDir`, set in
    `cmd/rotari/config.go`.
  - MCP: the `cli` profile turns the CLI's `WARNING:` line into a response
    warning. The `agent` profile adds it in `runPlanRequest`
    (`internal/mcp/write.go`), naming `rotari_preview_continue` with the
    project and run ID and no path.
  - Contract DUR-14 (`contracts/04-coordination-and-safety.md`, README row),
    test `TestInterruptedRunsStayInViewFromOtherProjects`
    (`conformance/03-interfaces/interrupted_attention_test.go`), unit test
    `TestInterruptedRunsNotice`. Docs: `docs/OPERATIONS.md`, `docs/MCP.md`.
    Release note: `changes/unreleased/interrupted-runs-stay-in-view.md`.
- **Reason:** phase 2 of the [plan](plan.md), problem A. The 12-19 runs were
  named only in their own project's warnings and in one `run.interrupted`
  notification, and sat about 28 hours before release.
- **Plan impact:** this differs from the plan's phase 2 text.
  - MCP carries the notice as a warning line, not a structured
    `attention.interrupted_runs` field.
  - The CLI prints it on stderr for the commands above, not under the
    tables.
  - The Web UI and the Python client were not changed. The Web home page
    does not single out interrupted runs; the project overview counts them
    per project (`docs/WEB.md`).
  - The finder lives in `internal/runview`, not a new package.
  - It uses `InspectWithoutCleanup`, not `project.Inspect`: with `Inspect`,
    `status` removed a stale lock that `TestMachineUnknownEvidence` expects
    to stay.
- **Validation:**
  - `conformance/read_count_test.go` bounds were raised by the one extra read
    of each project's `meta.json` and run lock that the notice costs (`show`
    meta 5→6 and 8→9, one-job `show` 3→4; `lineage` now bounded at 3 each),
    with a comment saying why.
  - The full `scripts/check.sh` on `dabbb627` exited 1. Its only failure was
    `internal/runwatch` `TestRemoveRacingClaimsNeverClaimsTwice` (round 22),
    the flake recorded in ISSUES.md. Phase 2 does not touch the claim list,
    and with `-count=20` `main` failed 3 times and phase 2 6 times. The
    script stops at the first failing step, so its `go test -race` pass did
    not run here. It ran with phase 3 on top (see that entry).
  - After the rebase: `go vet`, then `go test` of `internal/runview`,
    `internal/mcp`, `internal/executor`, `internal/project`, `cmd/rotari`,
    `internal/runwatch`, `./conformance`, `conformance/02-lifecycle`,
    `03-interfaces` and `04-coordination` passed.
  - After the second rebase: `internal/mcp`, `cmd/rotari`, `./conformance`
    and the `Interrupted|Unlock|Change|Guard|MCP` subset of
    `03-interfaces` passed. The release-note check passed (42 fragments).
- **Remaining:** phase 3, and the Web and Python parts above if wanted. The
  runs still interrupted on this host are untouched.

## 2026-12-22 09:17:09 +09:00 — `b25afeec` Phase 3: a released run says what it left

Committed on `main` (`4e121f6f`) after one rebase of the uncommitted change.

- **Change:**
  - `internal/runview/released.go` adds `LoadReleased`. It reads the run's
    `release` recovery record (time, `--assume-stopped`), its job counts
    (`LoadRun` + `runlineage.Summarize`), and the later runs whose
    `commands.json` records a job taken from it (`retried_by`).
    `ReleasedRun.Label` gives `released, N of M jobs unfinished`, `released,
    retried by RUN[ and N later run(s)]`, or `no summary, …` when there was
    no release record. A run with no `commands.json` (stopped before it
    recorded its jobs) reads `no jobs recorded`; any other read error fails
    as before.
  - `internal/runlist` sets `Released` for every `incomplete` run. When there
    is no summary or lock, STARTED now comes from the run ID
    (`state.RunIDStart`).
  - `rotari runs` shows `incomplete (LABEL)`, and `runs --json` adds
    `released`. The Web run list and run page show the label
    (`released_label`, `releasedNotice` in `web_app_core.js`).
  - The Python client's `runs()` returns the CLI rows, so it carries
    `released` unchanged.
  - Contract CLI-58 (`contracts/03-server-and-command-interfaces.md`, README
    row), test `TestRunsSaysWhatAReleasedRunLeft`
    (`conformance/03-interfaces/released_run_test.go`), unit test
    `TestReleasedRunLabel`, and a check in `TestCollectEmptyAndMissingScopes`
    for the run with no jobs. Docs: `docs/INSPECT.md`. Release note:
    `changes/unreleased/released-run-left.md`.
- **Reason:** phase 3 of the [plan](plan.md), problem C. After release, the
  12-19 runs read only `incomplete` with STARTED `-` (seen on a copy of
  cap-e715, which left 1 of 13 jobs unfinished). D4: `retried_by` turned out
  cheap, one read of each later run's `commands.json`.
- **Plan impact:** all three phases done. `status --json` and `show -r` were
  not changed.
- **Validation:**
  - Before the fix, `TestCollectEmptyAndMissingScopes` failed on the first
    version of `LoadReleased` (`failed to load run run-incomplete commands:
    … commands.json: no such file or directory`), and passed after the
    `no jobs recorded` case.
  - The full `scripts/check.sh` on the change before its rebase exited 1, at
    the plain `go test` pass. Its only failure was the `runwatch` claim flake
    again, so the script did not reach `go test -race`.
  - After the rebase: `go vet ./...`, and `go test` of `internal/runview`,
    `internal/runlist`, `internal/web`, `cmd/rotari` and `./conformance`,
    passed.
  - `go test -race -timeout 15m ./...` (8 CPUs): every package passed except
    `internal/webui`, whose only failure was `TestStaticDemoRecordsLivePages`.
    The recorded and live `/api/usage?…&project=train` answers differed only
    in `computed_at` (`00:24:17Z` and `00:24:18Z`), which is recorded in
    ISSUES.md. That test then passed 5 times with `-race`.
  - Before the commit: CLI-58 and DUR-14 conformance, `tsc` on the Web UI,
    and the release-note check passed.
- **Remaining:** the runs still interrupted on this host are untouched,
  waiting for the user's decision.
