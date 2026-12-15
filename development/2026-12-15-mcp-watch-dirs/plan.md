# Plan: `watch_dirs` on MCP Run and Preview

Created: 2026-12-15
Status: Proposed; not started. Split from
[reliable run acceptance](../2026-12-15-reliable-run-acceptance/plan.md)
(its Phase 2).

## Problem

MCP `add` accepts `require_written` / `expect_written`, but MCP run starts
pass no `--watch-dir` ([cli.go](../../internal/mcp/cli.go), `runFlags`), so a
job with a root-level pattern such as `summary.csv` cannot be run through
MCP. See the Open item in [ISSUES.md](../ISSUES.md).

## Decisions

- Optional `watch_dirs` (array of strings) on the MCP run, retry, and
  run-preview tools, passed through the same request field the CLI's
  `--watch-dir` fills; validated by `model.ValidateWatchDirs` at the shared
  boundary, so MCP adds no rule of its own.
- Omitted means today's behavior. MCP `add` keeps accepting such jobs, since
  they may be run from the CLI.
- A relative directory is resolved against the run's working directory, as
  in the CLI; the tool description says so.
- Untrusted text: values beginning with `-` are passed as the flag's value
  (`--watch-dir=VALUE`), never as separate arguments.

Depends on [declared output expansion](../2026-12-15-declared-output-expansion/plan.md)
only for the error message wording; it can land first.

## Validation

MCP conformance: a root-level `require_written` refused without
`watch_dirs`, completed with `watch_dirs: ["."]`; preview shows the same
refusal. `docs/MCP.md` and the RUN-33 / MCP contract rows.
