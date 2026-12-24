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
