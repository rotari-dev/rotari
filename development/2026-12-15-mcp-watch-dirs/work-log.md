# Work log

## 2026-12-15 18:42:44 — 1f52420c

### Change

- `internal/mcp/cli.go`: `run` and `retry` take `watch_dirs`, passed as
  `--watch-dir=VALUE` through the argument builder of `2b7cdfaa`.
- `internal/mcp/write.go`: `RunInput.WatchDirs`, shared by
  `rotari_preview_run` and `rotari_start_run`, fills `PlanRequest.WatchDirs`
  and the start request's `WatchDirs`. `internal/mcp/smoke.go` lets
  `[smoke].expect_written` through when `watch_dirs` is given.
- Tests: `TestRunToolsPassWatchDirs` and an added case in
  `TestRunToolsPreviewAndStartASmokeRun` (internal/mcp); `watch_dirs` in
  `TestMCPCLIToolsPassOnlyOptionsTheCLIDefines` and
  `TestMCPCLIToolsAcceptEveryInput`; new conformance
  `TestMCPRunWatchDirsCoverRootLevelOutputs` over both profiles.
  `TestServerExposesJobInfoToolOverMCP`'s "no path inputs" rule now exempts
  `watch_dirs`, which names job directories, not a state directory.
- Docs: `docs/MCP.md` (Watched directories), `docs/RUNNING.md`. Contracts:
  MCP-17 added; RUN-25, RUN-29, and RUN-33 mention MCP `watch_dirs`.

### Reason

The plan's decisions: MCP `add` accepted root-level output patterns that no
MCP run could execute without a watched directory.

### Plan impact

Implemented as decided. One correction recorded in the plan: a relative
watched directory is relative to each job's working directory, as the CLI
documents, not to the run's. The refusal wording stays the shared
`PlanRun` message, left to the declared-output-expansion plan.

### Validation

- `go test ./conformance/ ./internal/mcp ./internal/mcptransport
  ./internal/smoke ./internal/projectrun ./cmd/rotari` passed.
- `go test ./conformance/03-interfaces` passed at `1f52420c` (184 s).
- Fail-before: `TestMCPRunWatchDirsCoverRootLevelOutputs` failed at
  `2b7cdfaa` (the tools refused `watch_dirs` as an unexpected property) and
  passes at `1f52420c`.
- Not run: pre-commit (not installed), `scripts/check.sh`, and the
  `rotari bug-report` check.

### Remaining

None.
