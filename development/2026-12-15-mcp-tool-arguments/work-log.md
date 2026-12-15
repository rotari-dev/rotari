# Work log

## 2026-12-15 18:38:52 — 2b7cdfaa

### Change

- `internal/mcp/cliargs.go`: one argument builder for the CLI-shaped tools.
  It renders options as `--name=VALUE` (booleans `--name`), puts positional
  values after `--`, and refuses an option the command does not define, a
  wrong shape, a repeated single-value option, or a positional value for a
  command without one, before the CLI runs. `internal/mcp/cli.go` builds
  every tool's argv with it; `cmd/rotari/mcp.go` supplies the CLI's
  definitions from `cliCommandSpecs` as `Options.CLICommand`
  (`mcpCLICommand`), so `internal/mcp` still does not import `cmd/rotari`.
- One bounding function (`boundLines`) for CLI text, JSON-rendered text, and
  status text. `show` with `logs`, `failed_logs`, or `tail` keeps its last
  lines after an omission line; other text keeps its first. The capture
  writer (`limitedCLIWriter`) keeps the last 64 KiB as well as the first.
  Truncated JSON is reported as truncated; a cut `run`/`retry` keeps its
  `run_id` also as the JSON `result`; `(details truncated)` appears only
  when output was cut.
- `mcpCLIEnvironment` drops only the variables `environmentDefinitions`
  marks Job or Array and keeps the user's other defaults.
- Agent profile: `rotari_preview_run` and `rotari_start_run` take optional
  absolute `cwd` (config load in `startRunForMCP`/`smokeSettingsForMCP`,
  uncommitted-code check, the run's working directory) and return
  `cwd_source`.
- Tests: `TestCLIArgumentsRefuseOptionsTheCommandLacks`,
  `TestCLIOutputBoundingKeepsALogsEnd`, `TestRunToolsStartFromTheGivenCWD`
  (internal/mcp); `TestMCPCLIToolsPassOnlyOptionsTheCLIDefines`,
  `TestMCPCLIEnvironmentDropsOnlyJobContextVariables` (replacing
  `TestMCPCLIEnvironmentRemovesClientSideOverrides`), and a tail check in
  `TestLimitedCLIWriterDrainsAndCountsTruncatedOutput` (cmd/rotari); real
  binary conformance in `conformance/03-interfaces/mcp_cli_arguments_test.go`.
- Docs: `docs/MCP.md`, `docs/RUNNING.md`, `docs/ARCHITECTURE.md`. Contracts:
  MCP-11 and MCP-13 changed, MCP-15 and MCP-16 added.

### Reason

The plan's D1–D5, fixing three ISSUES items: positional values parsed as
options (`cancel run_id:"--help"` reported success), a failed job's last
log lines cut from `show failed_logs`, and every inherited `ROTARI_*`
default dropped with the listener's own directory used for workspace config.

### Plan impact

All four phases done. D1–D4 adopted as written, D4 widened from Job to Job
or Array (the array-task variables are job context too). D5's open question
(should the agent profile require `cwd`) was answered with the
recommendation, optional, when the user asked to implement all plans. The
CLI profile already required `cwd`, so D5 changed only the agent profile.

### Validation

- `go test ./internal/mcp ./internal/mcptransport ./cmd/rotari` passed
  (`cmd/rotari`'s Web view tests need `NODE_PATH`; with it they passed).
- `go test ./conformance/03-interfaces` passed (178 s), and
  `go test ./conformance/` (contract table) passed.
- Fail-before: in a scratch workspace at `main` (`b112dd76`) with only the
  new conformance file, `TestMCPCLIPositionalValuesAreNeverOptions`,
  `TestMCPCLIToolsAcceptEveryInput`, `TestMCPCLIShowKeepsAFailedJobsLastLogLines`
  (both its receipt check and, with that check removed, its log check),
  `TestMCPCLIEnvironmentKeepsUserDefaults`, and
  `TestMCPAgentRunStartsFromTheGivenCWD` failed; all pass at `2b7cdfaa`.
- The bugs were first reproduced by hand with the built binary and a
  listener (`cancel run_id:"--help"` exit 0 with the help as message;
  `show failed_logs` ending at `line26` and `77 lines omitted`).
- Not run: pre-commit (not installed), `scripts/check.sh` (the coordinator
  runs the full suite), and the `rotari bug-report` check.

### Remaining

None for this plan. ISSUES entries to move to Resolved are listed in the
coordinator's report rather than edited here.
