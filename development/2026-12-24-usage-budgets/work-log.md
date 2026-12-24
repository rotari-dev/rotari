# Work log: usage budgets

## 2026-12-25 00:22:10 +09:00 — `128b6d5c` Add usage budgets that stop new starts

- **Change:** phases 1 and 2. The new `internal/budget` package parses the
  `[budget.LEVEL]` tables, measures the attempts each level counts, decides
  whether a job may start (`Gate`), and keeps the attempts journal and the
  use of deleted runs. `internal/run` asks it before every submission,
  `internal/projectrun` refuses or warns at planning and requests the stop of
  attempts still queued, and `internal/executor`'s scheduler wait carries
  that out. Failure kind and cause `budget`; `status` and `status --json`
  show budgets; a Web UI config save checks them. Contracts RES-43, RUN-56,
  RUN-57, and CLI-67, guides, generated references, and a release note.
- **Reason:** the [plan](plan.md); the user approved phases 1 and 2 on
  2026-12-24.
- **Plan impact:** recorded under "As built: phases 1 and 2" in the plan.
  Reviewing the change before the commit found three counting errors, fixed
  in it: a deletion that failed after its record was written counted twice;
  an attempt let start by a coordinator that then died was refused by its own
  journal entry; an attempt that never ran was counted once its run was
  deleted. The scheduler wait's rewrite of `status.json` also makes
  `--pending-limit` show its reason on Slurm.
- **Validation:** `go vet`, the Web UI type check, release-note fragments,
  Python client tests (86 passed, 5 skipped), and generated-doc checks
  passed. The whole Go suite ran with and without `-race`. Two tests failed:
  `TestContractStatus`, because the status table lacked the new
  continued-run test, which passed once it was added; and, without `-race`
  only, `TestTerminalRecentDirectories`, the load-dependent failure already
  in `development/ISSUES.md`, which passed 5 times alone. Schedulers were
  fakes.
- **Remaining:** a check on a real Slurm cluster before release; tests with
  matrix members, resubmits, and two coordinating hosts; phases 3 and 4,
  which the user has not approved.

## 2026-12-25 00:26:50 +09:00 — Check budgets on a real Slurm cluster

- **Change:** no code; this entry, the plan, and an item in
  `development/ISSUES.md`.
- **Reason:** the check left over from `128b6d5c`; the user approved it on
  2026-12-25.
- **Plan impact:** the plan's real Slurm check is done.
- **Validation:** with `128b6d5c`'s code on Slurm 19.05.5 and a project
  budget of 0.008 wall hours (29 s), a run submitted a 70-second job, a job,
  and a native array of two, the last two held pending by `--begin`. About
  30 seconds in, both were cancelled (`CANCELLED`, no node, 0 s in `sacct`)
  and their three jobs failed with the budget's error and kind `budget`; the
  running job finished `COMPLETED`. `status` showed the budget used up and
  `retry --dry-run` was refused. The array tasks ended 60 seconds later than
  the plain job, recorded in `development/ISSUES.md`.
- **Remaining:** as before, without the Slurm check. PBS, LSF, and SGE were
  tried only through the shared wait's tests, not on real clusters.

## 2026-12-25 01:06:50 +09:00 — `4333ce39` Start both runs before the attempts budget test spends it

- **Change:** `TestAttemptsBudgetIsSharedExactly` holds one job of each run
  until both runs have started, so both ask for the last attempt. Its item in
  `development/ISSUES.md` is removed.
- **Reason:** another thread saw it fail 4 of 36 times: the first run could
  spend all three attempts before the second started, which was then rightly
  refused. rotari itself was not at fault.
- **Plan impact:** none.
- **Validation:** 42 runs of the test, six at a time, passed.
- **Remaining:** as above.

## 2026-12-25 06:20:00 +09:00 — Make budgets work with `probe-hosts` and PBS or LSF arrays

- **Change:** `probe-hosts` adds its jobs with `--assume-gpus` (what the
  checks need) and `--assume-cpus 1`, and removes them from the queue when an
  `add` or the `run` fails. Tasks a budget refuses are left out of a native
  array before it is decided whether the rest can go as one. An assumed GPU
  count is no longer taken for an allocation in `host-report` and `lineage`
  (`executor.AllocatedGPUs`).
- **Reason:** a review of the unreleased changes found that one local probe
  under a basedir `gpu_hours` budget stopped every later run, that a round a
  budget refused left its jobs queued and so blocked every later round, and
  that a partly refused PBS or LSF array was still submitted with its whole
  range, whose refused tasks exited at once.
- **Plan impact:** none.
- **Validation:** `TestProbeHostsUnderAUsageBudget` and
  `TestDispatcherLeavesRefusedTasksOutOfAnArray`, both seen to fail before the
  fix. PBS and LSF were tried only through the unit test, not on real
  clusters.
- **Remaining:** as above.
