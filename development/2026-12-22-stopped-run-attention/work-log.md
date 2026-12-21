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
