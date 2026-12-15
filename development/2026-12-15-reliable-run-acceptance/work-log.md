# Work log: Reliable Run Acceptance and Failure Evidence

## 2026-12-15 17:17 — `5b10c874` Check output declarations only of the jobs a run executes

- **Change:** `projectrun.Execute` now fails output-watch preparation only
  for selected jobs. The supervisor writes run errors to `server.log`.
  Added a RUN-33 conformance regression test and a supervisor logging test;
  updated the contract, status table, `docs/RUNNING.md`, and the issue record.
- **Reason:** An unselected queued job with a root-level output pattern
  caused an accepted run to stop before submitting any job, while async and
  MCP callers reported success.
- **Plan impact:** Completes the immediate reported case. Follow-up
  reproductions show that the planning/execution output expansion rules and
  post-acceptance failure reporting still need to be made consistent; see
  Phases 1–5 in `plan.md`.
- **Validation:** The new regression tests were verified to fail on the
  pre-fix revision and pass after the change. `go test ./internal/projectrun
  ./internal/supervisor ./internal/server ./internal/mcp`,
  `go test ./cmd/rotari`, `go test ./conformance/...`, and
  `scripts/check.sh` passed. The added supervisor test was isolated with a
  test-specific `ROTARI_MASTERDIR` after the full command test suite exposed
  registry state leaking into a neighboring test.
- **Remaining:** Follow-up work is listed in `plan.md` and the open entries
  in `development/ISSUES.md`; none of those follow-up items is claimed as
  fixed by this commit.
