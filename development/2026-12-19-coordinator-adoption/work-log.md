# Work log: Continuing interrupted runs

## 2026-12-19 22:27 +09:00 (`40d682fe`) and 22:36 +09:00 (`2baa19bf`) — Recovery design

- **Change:** The [plan](plan.md) replaced the deferred supervisor restart
  proposal with an explicit handover of a single interrupted run.
- **Reason:** Losing a login node should not require waiting for all surviving
  scheduler jobs to stop before dispatching the rest of the run.
- **Plan impact:** Chose `continue` for handover, distinct from `resume`
  for suspended jobs and `retry` for a new run.
- **Validation:** Design only; no separate test result was recorded.
- **Remaining:** Implementation and conformance coverage, below.

## 2026-12-20 03:02 +09:00 — `21aff304` Same-run handover

- **Change:** Persisted run options and execution evidence, fenced writes by
  coordinator generation, and restored dispatch and monitoring for supported
  local and scheduler work. Added preview and continuation in the CLI, MCP,
  Web UI and Python, generation-specific notifications, recovery examples,
  contracts, and login-node guidance.
- **Reason:** Preserve existing attempts without duplicating submissions.
  Show the preview before the action and distinguish both from `unlock`.
- **Plan impact:** Implemented the initial handover path. A takeover does not
  end wall-time measurement. Changing the run lock's host does not by itself
  stop the current coordinator. Registered run IDs resolve across workspaces.
- **Validation:** Pre-commit and `scripts/check.sh` passed, including
  conformance and `-race`. Python: 84 passed, 5 skipped. Generated Python
  metadata, CLI and Python references, README sync, and the strict MkDocs
  build passed. The known [runwatch claim race](../ISSUES.md) reproduced
  on the base revision as well as during an earlier check.
- **Remaining:** Coordinator history in status views, active SSH
  reattachment, and the remaining ADOPT-4 and ADOPT-5 conformance cases.
