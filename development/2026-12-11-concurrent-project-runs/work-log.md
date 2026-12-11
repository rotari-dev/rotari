# Work log: Concurrent Runs in One Project

## 2026-12-11 - Record the approved direction

Commit: `641a57dc3ab7`, 2026-12-11 17:58:29 +0900.

- **Change:** Added the implementation plan, linked the experiment-feedback
  plan and issue record, and corrected the historical attribution of the
  single-active-run restriction.
- **Reason:** The user approved ordinary concurrent starts and allowing
  unresolved interrupted runs beside independent work, while requiring
  recovery before retrying the interrupted run itself.
- **Plan impact:** Implement concurrent fixed-membership runs first.
  Active-run job admission is deferred and requires later user confirmation;
  the plan records a bounded candidate without approving it.
- **Validation:** The existing resubmit/dependency and end-of-run request
  rejection tests passed. Planning-document links, trailing whitespace, and
  EOF checks passed. The large-file hook could not inspect paths outside the
  default Git work tree, then passed when run directly with an explicit
  read-only Git directory/work-tree mapping. No runtime change was included.
- **Remaining:** State/migration design, lifecycle and control, read-side
  interfaces, contracts/documentation, and end-to-end validation.

## 2026-12-11 - Establish run-scoped state and inspection

Commit: `5ef99adc6939`, 2026-12-11 18:10:27 +0900.

- **Change:** Added the concurrent metadata discriminator, lifecycle map,
  per-run ownership paths, individual run inspection, idle-only migration,
  and sibling-preserving finalization.
- **Reason:** Active and interrupted runs need independent state without
  introducing another authoritative lifecycle store or occupying job paths.
- **Validation:** Five focused tests and the complete `internal/project`,
  `internal/state`, `internal/resolve`, and `internal/projectrun` packages
  passed. Pre-commit checks passed using the isolated work-tree mapping.
- **Remaining:** Public start paths still use the old lifecycle. Concurrent
  launches have not yet been verified; lifecycle/control, interface changes,
  contracts/documentation, and end-to-end validation remain.

## 2026-12-11 - Isolate lifecycle, supervisors, and control

Commit: `c6f01c710106`, 2026-12-11 18:39:26 +0900.

- **Change:** Switched starts, completion, cancellation, resubmission, and
  recovery to per-run state. Added private supervisor leases and registry
  identities, failure rollback, immutable run-ID protection, and shared
  latest-settled source selection. Read-only preflight permits independent
  work while preserving legacy migration and unsettled-source guards.
- **Validation:** Eight complete core packages passed. Focused CLI server
  tests passed. New scenarios verify both finish orders, cancellation
  isolation, failed registration/queue replacement, recovery that preserves
  sibling and queue changes, and independent supervisor shutdown. Focused
  race checks and changed-file pre-commit hooks passed.
- **Remaining:** Reader/interface migration, interrupted-run start notices,
  binary/Web conformance, contracts/documentation, and final full checks.
  The feature is not integrated into local `main` or pushed.

## 2026-12-11 - Migrate shared readers and CLI views

- **Change:** Enumerate active and interrupted candidates, preserving legacy
  lock evidence. Show all open runs and the next queue, retain exact-run JSON,
  and snapshot project waits. Expose independent run sets in readiness checks
  and project listings; notify and diagnose individual runs. Warn about
  unresolved interrupted siblings on acceptance. Permit deletion of settled
  history without weakening active-run or whole-project deletion guards.
- **Validation:** The complete CLI suite and the affected shared packages
  passed. New focused tests cover duplicate job/run names, queue priority,
  independent interruption/heartbeat notifications, long-running history
  outside a time window, concurrent show JSON, wait snapshot/exit aggregation,
  startup warnings, and sibling-safe history deletion. Focused reader and
  deletion race checks and changed-file pre-commit hooks passed.
- **Compatibility:** Existing tests caught stale-lock cleanup regressions
  and a legacy cancellation case with lock-only metadata; both are fixed,
  without weakening concurrent lifecycle guards. CLI JavaScript checks use
  `NODE_PATH` from the default checkout, since isolated workspaces omit
  `node_modules`.
- **Remaining:** Web/API, MCP, Python, user documentation/contracts,
  conformance, old-writer trials, and the final full check. No active-run job
  admission, integration into local `main`, or push has been performed.
