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

Commit: `56c4eaf43bf9`, 2026-12-11 19:00:19 +0900.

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

## 2026-12-11 - Migrate Web, MCP, and Python readers

Commit: `68324d298b52`, 2026-12-11 19:32:06 +0900.

- **Change:** Project projections expose every active/interrupted run and
  supervisor instance. Singular compatibility owner fields are populated
  only for exactly one active run. The index retains all open runs, details
  remain run-scoped, and history search uses each run's own lifecycle facts.
  UI counts, runtime details, cache refresh, and deletion guards use the sets.
  MCP check/overview responses expose independent run IDs; Python project
  waits preserve multiple summaries while single-run waits retain a dict.
- **Validation:** Focused Web API and DOM checks passed for two
  active runs, an interrupted sibling, independent start/name values, static
  projection, cache refresh, and single-owner fallback after completion.
  Python regression tests reproduced the previously truncated multi-run
  result; all 71 client/object tests passed against the built binary, including
  a real two-run project wait. Complete `internal/web`, `internal/webui`, and
  `internal/mcp` suites passed, as did JavaScript type-check, generated Python
  reference checks, and changed-file hooks. Unreadable-run ownership and
  history-search fallback regression tests failed before their fixes and
  passed afterward.
- **Compatibility trial:** After a real new-binary run migrated an isolated
  project, the preserved pre-change binary rejected `add` with
  `failed to check project state: unknown project phase "concurrent"`.
  Both metadata and queue bytes were unchanged. The preserved binary
  identifies itself as `rotari dev (c613164c961a-dirty)`; this validates that
  exact binary, not every historical release.
- **Remaining:** Complete concurrent-process conformance, contracts and
  remaining user documentation, and final checks.
  Active-run job admission remains deferred.

## 2026-12-11 - Validate concurrent processes and migrate contracts

Commit: `b14ff1db2ddf`, 2026-12-11 20:36:47 +0900.

- **Change:** Added real-process tests for either completion order, wait
  snapshots excluding later starts, selected-set cancellation, competing
  starts consuming the queue once, and repeated plain/array/matrix job IDs
  with run-scoped CLI/Web resubmission. Interrupted work stays unresolved
  beside independent starts and target recovery preserves its live sibling.
- **Found by conformance:** Quiet CLI starts hid interruption warnings.
  Acceptance now transports interrupted IDs separately from informational
  notices; sync/async CLI starts warn on stderr at acceptance, MCP exposes
  the IDs, and progress journals retain the same startup facts.
  An idle concurrent inspection also left the compatibility lock value empty
  instead of `none`; the full cancellation tests exposed this.
  Project export still had a project-wide guard and could select an open
  latest run; it now honors queue priority and newest-started settled history.
  Recovery initially preferred an interrupted sibling implicitly; multiple
  open runs now require a choice before any recovery assessment or mutation.
  Both cases were reproduced through the binary before their fixes.
- **Validation:** `scripts/check.sh` passed in full, including vet, Web
  type-check, all Go packages/conformance, and the complete race suite.
  All 71 Python client/object tests passed against the rebuilt binary.
  Contract/layout/link, generated-reference, and complete-feature pre-commit
  checks passed. Human run/job displays reuse lifecycle facts and meet the
  original metadata-read budgets without raising them. Existing single-run
  fixtures now explicitly select the run they intend to inspect; diagnostic
  assertions name the exact ownership target.
- **Browser limitation:** The explicit `TestTerminalPanelInBrowser` run
  skipped with `no Chrome or Chromium found; set ROTARI_TEST_CHROME`.
  Available Web API, DOM, and static-page checks passed, but no real-browser
  or CI success is claimed.
- **Documentation:** Updated contracts, architecture, user/agent guides and
  canonical CLI help for shared queue readiness, fixed-membership concurrent
  runs, exact ownership/control, latest-started versus settled-source ordering,
  recovery and compatibility. Regenerated the Python CLI metadata, CLI/API
  references, and the changed help golden.
- **Integration:** Local `main` independently advanced to `25f84e7364c0`
  with overlapping changes in CLI start/show/wait, model/source behavior, and
  documentation. The verified feature remains in its isolated workspace;
  leave `main` and the empty default workspace unchanged until integration is
  coordinated and the combined revision is revalidated. No push was requested
  or performed. Active-run admission remains unimplemented.
- **Handoff:** Preserve the completed feature on local bookmark
  `concurrent-runs-fc9c`. Removed the 48 task-owned failed-conformance snapshots
  after successful validation; retained the workspace and verification logs.

## 2026-12-11 - Integrate with the current local main

Commit: `811a6649ae19`, 2026-12-11 22:09:07 +0900.

- **Authorization:** The user requested a merge. Created a two-parent merge
  from `25f84e7364c0` and `d13693e597dc` in this thread's isolated workspace,
  without rewriting either branch. Main subsequently advanced to
  `ec6b2a57ff74` with experiment-report planning only; updated the uncommitted
  merge's first parent to include it. The resulting tree change was limited
  to that plan, with no executable changes during validation.
- **Reconciliation:** Preserved concurrent run ownership and selection along
  with main's versioned JSON, scheduler outcome evidence, source recording,
  and uncommitted-code preview warnings. Resolved the shared CLI, guide,
  contract, and development-record conflicts; regenerated CLI/Python metadata.
- **Regression:** The new machine projection still read the legacy root lock
  for `started_at`, producing null for an accepted concurrent-format run.
  A real-binary test reproduced it before the fix. It now uses the shared
  run-scoped inspection for both async receipts and status inventory.
  Project-show envelopes and rows retain the machine schema version; sync
  and async JSON starts keep interruption warnings on stderr.
- **Validation:** Targeted merged source/preview, machine,
  concurrency, Web/MCP, and run-view tests passed; all 72 Python client/object
  tests passed against the merged binary. `scripts/check.sh` passed in full:
  vet, Web type-check, all Go packages/conformance, and the race suite.
  Changed-file hooks, contract/layout/link tests, and generated-reference
  checks passed. The explicit browser terminal test still skipped because
  Chrome/Chromium is unavailable; no real-browser success is claimed.
- **Documentation:** Reconciled project inspection and JSON documentation:
  all open runs, one shared next queue, versioned envelopes and run rows,
  exact-run views, and project-wait NDJSON snapshots.
- **Workspace safety:** The default workspace contains unrelated
  uncommitted FIFO-label changes, including
  `conformance/01-resolution/task_labels_test.go`.
  Left it and its working-copy revision `8f3696b0` in place rather than moving
  or incorporating another thread's change.
- **Integration:** Advanced local `main` and `concurrent-runs-fc9c` to the
  verified merge, preserving the independently committed report plan and
  both branch histories. This follow-up records the merge and completed
  validation; no push was requested or performed. Active-run job admission
  remains deferred.
