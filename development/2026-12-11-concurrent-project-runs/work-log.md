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
