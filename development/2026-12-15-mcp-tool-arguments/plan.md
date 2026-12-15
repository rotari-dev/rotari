# Plan: Build MCP Tool Arguments From the CLI Specification

Created: 2026-12-15
Status: Proposed; not started. Follows
[resident MCP server](../2026-12-15-mcp-listen/plan.md).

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

## Phases

1. Real-binary tests reproducing the two remaining reproduced bugs, and
   covering the `d3cea7fb` fix.
2. D1 builder; switch the tools.
3. D3 bounding.
4. D4, D5; `docs/MCP.md`, MCP contract rows.
