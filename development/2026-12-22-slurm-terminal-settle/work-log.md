# Work log: settle from an ended squeue state only after the accounting wait

## 2026-12-22 09:33:28 +09:00 — `0a48c988` Wait for the wrapper before settling a job from an ended squeue state

First committed in the `decided-1222` workspace, then rebased onto `main` (`e5d4d17b`) with the other decided items before it was integrated.

- **Change:** in `resolveMissingSchedulerState`
  (`internal/executor/scheduler_shared.go`), the condition to settle from the
  queue's answer is now `queueAnswered && lastQuery.Terminal &&
  timing.Now().After(*accountingDeadline)`. Until the 60 s accounting wait
  ends, each poll still reads the wrapper's status file and accounting. Test:
  `TestWaitForSchedulerResultWaitsForTheWrapperAfterATerminalQueueState` in
  `scheduler_shared_test.go`. The accounting-wait bullet in
  `contracts/02-run-lifecycle-and-execution.md` says so. Release note:
  `changes/unreleased/slurm-terminal-settle.md`. The ISSUES.md item moved to
  Resolved.
- **Reason:** the [plan](plan.md). The moment `squeue` showed an ended state
  such as `FAILED`, rotari recorded exit code 1 and lost the real exit code
  and hosts. The wrapper's status file, delayed by an NFS cache, or slurmdbd
  accounting would have supplied them.
- **Plan impact:** done as planned. Only Slurm sets `Terminal`, so PBS and
  LSF are unchanged.
- **Validation:** before the fix, the test settled at once with exit 1.
  After it, the test and all `internal/executor` tests passed (21.7 s). The
  conformance fake-squeue tests run in the full `scripts/check.sh` on the
  integrated line.
- **Remaining:** none.
