# Work log: Guard a run's start by what it would run, not by sibling runs

## 2026-12-22 10:11 +09:00 — `qvorplwt` Guard a run's start by its queue and plan, not by sibling runs

### Change

- `project.QueueRevision` ([internal/project/edit.go](../../internal/project/edit.go)):
  a hash of `queue.json` alone, prefixed `q`; `project.Revision` (queue and
  metadata) stays the edits' revision. `project.ErrRevisionKind` refuses a
  run's revision given to an edit (`CheckRevision`, unlock's guard).
- `projectrun.RunRevision`, `LoadRunRevision`, `CheckRunQueueRevision`
  (replacing `CheckRunProjectRevision`) and `RunRevision.Plan`
  ([internal/projectrun/plan_revision.go](../../internal/projectrun/plan_revision.go)).
  `CheckRunQueueRevision` refuses a project revision as the other kind, a
  stale queue as `ErrRevisionChanged`, and a revision a guarded start was
  already accepted with (outside the supervisor's async replay, which runs
  first). `PlanRevision` hashes the source run only when the plan copies
  it, carries results, or selects by a scope, results or `--filter-*`
  conditions (`planDependsOnSource`).
- `RunRevision.Plan` reports the first generation of the plan's revision no
  accepted start holds, so a fresh preview after an accepted start that
  left the queue unchanged (a retry of a saved run) still names a distinct
  request (RUN-49).
- `check` (text `queue_revision=`, JSON `queue_revision`) and MCP
  `rotari_check_project` report the queue revision beside the project
  revision; the Python client's `check()` passes it through.
- Callers: `Runner.PreviewRun`, supervisor `planProjectRun`; MCP start and
  smoke paths are unchanged and go through them.
- Tests: conformance `TestSiblingRunsLeaveARunPreviewValid` (CORE-5,
  CLI-7) and `TestFreshPreviewOfAnAcceptedPlanIsANewRequest` (RUN-49);
  `TestRunPreviewMatchesTheRun` checks both kinds are refused across;
  unit `TestPlanRevisionLeavesOutAnUnusedSource`, `TestCheckRunQueueRevision`,
  and `TestCheckRunPlanRevision` extended. Existing tests that passed
  `check`'s revision to a run now pass `queue_revision`
  (pair fixtures, MCP tests).
- Contracts CORE-5, CLI-7, RUN-49 (text and status rows); docs
  RECOVERING, INSPECT, MCP, ARCHITECTURE, agent guide; fragment
  `run-revision-ignores-sibling-runs.md`; ISSUES item moved to Resolved.

### Reason

A sibling run's start or end rewrote `meta.json` and changed the latest
run, so a preview taken beside it was refused (reproduced: `Real run: not
started: project "siblings" changed while the smoke run ran`). The plan's
decision: a queue revision for run starts, the project revision for edits,
and the source run only when the plan depends on it.

### Plan impact

Implemented as planned. Two additions the plan did not name, both to keep
existing promises: the revision kinds carry a `q` prefix so a mismatch is
a clear `ErrRevisionKind` instead of a misleading "changed", and the
accepted-start generation keeps RUN-49's "a fresh preview is a distinct
request" for starts that leave the queue unchanged. A consequence: a
synchronous start with a revision an async start was accepted with is now
refused with `revision … already started run …`.

### Validation

- Pre-fix: `go test ./conformance/02-lifecycle -run TestSiblingRunsLeaveARunPreviewValid`
  failed with `project changed since the planned revision: planned on
  377e411ae4d3d6f7, now df198d40ad5723c9; preview the change again`; with
  its first part skipped, the smoke part failed with `Real run: not
  started: project "siblings" changed while the smoke run ran`.
- `TestFreshPreviewOfAnAcceptedPlanIsANewRequest` with the generation
  disabled failed with `a fresh preview after the accepted start repeats
  its revision q6134226af150dcb3.5c7ec348`.
- After the fix (all under `taskset -c 0-7`):
  `go test ./internal/... ./cmd/... -count=1` ok;
  `go test ./conformance/03-interfaces ./conformance/02-lifecycle ./conformance -count=1` ok;
  `go test ./conformance/03-interfaces/pairedits ./conformance/03-interfaces/pairruns -count=1`
  and `go test ./conformance/04-coordination -count=1` ok, run before the
  accepted-revision check moved from `CheckRunPlanRevision` into
  `CheckRunQueueRevision` (which fixed `TestMCPStartRunReplaysAcceptedRevision`)
  and not rerun after it;
  `python3 scripts/release_notes.py check` ok.
- `scripts/check.sh` not run (left to the coordinator).

### Remaining

- A `check` queue revision has no generation: after an async start from it
  that left the queue unchanged, a fresh `check` reports the same revision,
  which then replays the accepted run.
- The shared `--dry-run` help text still says "the project revision" for
  `run` and `retry`; not regenerated.

## 2026-12-22 — Record a guarded synchronous start, so one preview starts one run

- **Change:** the supervisor (`internal/supervisor/run.go`) now fingerprints
  and records every start given `--if-revision` in the project's accepted
  starts, not only async ones. It still looks up an accepted start to replay
  it only for an async request. A synchronous repeat is refused by
  `CheckRunQueueRevision` (`revision … already started run …`). Test:
  `TestSynchronousStartAppliesItsPreviewOnce` (conformance, CLI-7 and
  RUN-49). RUN-49 text and both README rows name it.
- **Reason:** found in review when integrating. Before the queue revision,
  starting a run changed the project revision, so a repeated
  `retry -r X --if-revision R` was refused. With the queue revision, a start
  that leaves the queue unchanged kept `R` valid, so each repeat started
  another run.
- **Plan impact:** restores the existing one-preview-one-start behavior; no
  new release note, since the queue revision itself is unreleased.
- **Validation:** the test failed before the fix (the repeat exited 1 after
  running the job again) and passes after it. These also pass:
  `TestFreshPreviewOfAnAcceptedPlanIsANewRequest`, `TestSiblingRuns…`,
  `internal/supervisor`, `internal/projectrun`, the `conformance/03-interfaces`
  revision, replay, preview and smoke tests, `pairruns`, all of
  `conformance/02-lifecycle`, and `TestContract`.
- **Remaining:** none.
