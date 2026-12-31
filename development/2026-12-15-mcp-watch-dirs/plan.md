# Plan: `watch_dirs` on MCP Run and Preview

Created: 2026-12-15
Status: done. Implemented on 2026-12-15; see [work-log.md](work-log.md). Split from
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

## Outcome

Implemented as decided, on top of the
[MCP tool arguments](../2026-12-15-mcp-tool-arguments/plan.md) builder.

- The CLI profile's `run` and `retry` pass each value as `--watch-dir=VALUE`,
  so the CLI validates it with `model.ValidateWatchDirs`.
- The agent profile's `rotari_preview_run` and `rotari_start_run` share
  `RunInput.WatchDirs`, which fills `PlanRequest.WatchDirs` (validated in
  `PlanRun`) and the start request's `WatchDirs` (validated again by the
  supervisor's `Execute`). No MCP-specific rule was added.
- Correction to the plan: the CLI resolves a relative watched directory
  against each job's working directory, not the run's (`--watch-dir`'s help
  and `model.ValidateWatchDirs`); the tool descriptions say so, noting that
  the working directory defaults to the run's `cwd`.
- With `watch_dirs`, a smoke run through MCP may use `[smoke].expect_written`,
  which MCP refused before because its starts watched nothing; without it,
  the refusal now names `watch_dirs`.
- The refusal text is the shared `PlanRun` message (`add a covering
  --watch-dir`); the declared-output-expansion plan may reword it.
- MCP `add` keeps accepting root-level patterns.

Contracts: MCP-17 added; RUN-25, RUN-29's smoke note, and RUN-33 mention MCP
`watch_dirs`.
