# Plan: Build MCP Tool Arguments From the CLI Specification

Created: 2026-12-15
Status: done. Implemented on 2026-12-15 (all phases); see [work-log.md](work-log.md).
Follows [resident MCP server](../2026-12-15-mcp-listen/plan.md).

## Problem

The CLI-shaped tools in [cli.go](../../internal/mcp/cli.go) assemble flag
lists by hand, and their tests fake `RunCLI`. Reproduced on 2026-12-15 (see
[ISSUES.md](../ISSUES.md)): `unlock`/`usage` with `project` always failed
(flag and positional both given; fixed separately in `d3cea7fb`, which also
marks `usage`'s `by` required); positional values starting with `-` are
read as options (`cancel run_id:"--help"` reports success); text bounding
keeps a log's first lines, cutting the failure reason. Also: every inherited
`ROTARI_*` default is dropped, and a resident listener reads workspace
config from its own directory.

## Decisions to confirm

- **D1. One argument builder** that takes the command's definition from
  `cli_spec.go`, renders each value as `--name=value`, and puts `--` before
  positional values; it refuses an input that names an option the command
  does not have. All tools use it.
- **D2. Tests run each tool against the real binary** (a conformance test
  over a temporary basedir), at least once per tool and per input field.
- **D3. Bounding keeps the end of logs.** One bounding function for text and
  JSON: logs keep their last lines, other text its first; the omitted count
  and how to narrow are stated; a truncated JSON result says it was
  truncated, not "did not return JSON". `run`/`retry` say "truncated" only
  when something was cut.
- **D4. Environment.** Drop only job-context variables (the ones marked
  `Job: true` in `environment.go`), keep user defaults; `docs/MCP.md` lists
  both.
- **D5. Workspace config on a listener.** Tools that need workspace config
  take an optional `cwd`; without it, the listener's directory is used and
  the result says which. Ask whether the agent profile should require it.
  Adopted the recommendation on 2026-12-15 when the user asked to implement
  all plans: optional, not required.

## Phases

1. Real-binary tests reproducing the two remaining reproduced bugs, and
   covering the `d3cea7fb` fix.
2. D1 builder; switch the tools.
3. D3 bounding.
4. D4, D5; `docs/MCP.md`, MCP contract rows.

## Outcome

D1–D5 were adopted as written (D5 with the recommended optional `cwd`).

- **D1.** `internal/mcp/cliargs.go` builds every CLI-shaped tool's argv
  against `Options.CLICommand`, which `cmd/rotari` fills from
  `cliCommandSpecs` (`mcpCLICommand`), so `internal/mcp` still does not
  import `cmd/rotari`. Options are `--name=VALUE` (booleans `--name`);
  positional values follow `--`; an undefined option, a wrong shape, a
  repeated single-value option, or a positional value for a command without
  one is refused before the CLI runs. `TestMCPCLIToolsPassOnlyOptionsTheCLIDefines`
  in `cmd/rotari` calls every tool with every schema input against the real
  definitions and fails when a new input is not exercised.
- **D2.** `conformance/03-interfaces/mcp_cli_arguments_test.go` calls every
  tool, with each of its inputs, through `rotari mcp --call` on a listener
  (`TestMCPCLIToolsAcceptEveryInput`), plus the reproduced bugs
  (`TestMCPCLIPositionalValuesAreNeverOptions`,
  `TestMCPCLIShowKeepsAFailedJobsLastLogLines`). The `d3cea7fb` fix
  (unlock/usage with `project`) was already covered by
  `TestMCPCallMakesOneToolCallFromAShell`; it now also runs through the builder.
- **D3.** One `boundLines` bounds CLI text, JSON-rendered text, and status
  text. `show` with `logs`, `failed_logs`, or `tail` keeps its last lines;
  the capture writer keeps the last 64 KiB as well as the first, so a log
  beyond the capture limit still shows its end. Truncated JSON says it was
  truncated (and `run`/`retry` keep their `run_id` as the JSON result);
  `(details truncated)` appears only when output was cut.
- **D4.** `mcpCLIEnvironment` drops the variables `environmentDefinitions`
  marks Job or Array (the plan named only Job; the array-task variables are
  job context too), and keeps every other variable, so `ROTARI_RUN_SLURM_OPTIONS`,
  `ROTARI_WATCH_DIR`, `ROTARI_ACTOR`, and `ROTARI_PRIVATE_STATE` now apply.
  `ROTARI_BASEDIR` and `ROTARI_EXECUTOR_OPTIONS` are marked Job, so they are
  still dropped; `basedir` and `executor_options` pass them explicitly.
- **D5.** The CLI profile already required an absolute `cwd`, so the change is
  in the agent profile: `rotari_preview_run` and `rotari_start_run` take
  optional `cwd` (config load, smoke settings, uncommitted-code check, and
  the run's working directory) and return `cwd_source`.

Contracts: MCP-11 and MCP-13 changed; MCP-15 (argument builder) and MCP-16
(agent `cwd`) added.
