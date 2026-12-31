# Plan: Repair a queued job from the MCP listener

Created: 2026-12-18
Status: done. Implemented for the `cli` profile and validated 2026-12-18.

## Scope

An agent had to leave MCP to repair a job before retrying. The listener's
[typed tools](../../docs/MCP.md) can add or retry jobs but not edit a queued
one. Test a concrete task: keep the job ID, dependencies and `EXP_ID`,
change one environment key or clear a required output, then retry without
re-adding the job. Record which profile the agent used and the step it
could not complete. If the existing tools can do it safely, stop here.
Follow the [MCP design rule](../../docs/ARCHITECTURE.md) rather than
mirroring the whole CLI.

## Proposed interface

- Add one `change` tool to the `cli` profile alongside `add`. Require
  `cwd`, `project` and one `job_id`; allow `basedir`. Start with
  `set_env` (array of assignments, after [change --set-env](../2026-12-18-change-set-env/plan.md))
  and `clear_require_written` (boolean). Require a real mutation. No
  arbitrary flags, shell command, full environment replacement, bulk
  selector or edit of a running job.
- A queued job is the default target. To repair a finished job when the
  queue is empty, accept an explicit `restore_run_id` mapped to the CLI's
  `change --run-id`. State that this **replaces the next queue**, not
  just the selected job. Show the replacement count in the preview.
  Never infer a restore from a job ID. After applying, use `retry` without
  `run_id` so the [edited queue is used](../2026-12-18-saved-run-queue-warning/plan.md).
- Preview with `dry_run: true`; apply the same arguments with
  `if_revision` from that preview. Require one mode, reject both. Use
  [CLI arguments](../../internal/mcp/cliargs.go) and the existing project
  guard, not a second mutation implementation. `change` has no `--json`;
  use its text output, keeping `revision=` and warnings visible under
  the [tool output limits](../../internal/mcp/cli.go). The current
  [definition diff](../../internal/runlineage/runlineage.go) includes
  environment values but not `require_written`. Provide a key-only
  environment summary and explicitly identify the requested clear at
  the formatter boundary for MCP. Do not parse arbitrary values back out
  of a human-readable diff or report a no-op as a removed requirement.
- A lost write response is `unknown`: inspect the queue before repeating.
  A stale revision is an error, not a request to reapply automatically.
  No change to the separate `agent` profile's redacted preview/apply
  protocol; an observed gap there needs a separate design.

## Acceptance

1. Check typed argv, including `=` in values, missing targets, unsupported
   options and a non-mutating preview in [unit tests](../../internal/mcp/cli_test.go).
2. Through the [real listener](../../conformance/03-interfaces/mcp_listener_test.go)
   and `rotari mcp --call`, preview, race with a queue edit, reject the
   stale write, preview again and apply. Verify job identity, untouched
   keys, no values leaked, restore warning, old run immutability and
   execution of the repaired job. Verify the ordinary CLI is unchanged.
3. Repeat the agent trial without shell access. Update the MCP behavior
   map, tool instructions, [MCP guide](../../docs/MCP.md), architecture,
   MCP-11/13/15 coverage and release note only when shipping the tool.

## Implementation

The typed `change` tool accepts one `job_id`, `set_env`, and
`clear_require_written`, with explicit `restore_run_id` when replacing the
queue. It requires either preview or revision-guarded apply, rejects both or
neither, and renders environment key names without values. The real listener
test covers a queue race, stale rejection, restore count, saved-run
immutability, and retrying the same repaired job. Targeted tests, full
conformance, pre-commit, and `scripts/check.sh` pass.
