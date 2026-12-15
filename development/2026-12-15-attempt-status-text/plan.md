# Plan: `jobstatus` Owns an Attempt's Outcome Text and Finality

Created: 2026-12-15
Status: Proposed; not started.

## Problem

New result sources were added to the shared chain (`SourceOutputCheck`,
`SourceOutputCheckUnknown`, `SourceFinalResult`; RUN-33, `70e9771c`), but
callers switch on `Source` themselves:

- `show -j` (`jobAttemptStatusText`, `why`, the Attempts-table override in
  [show.go](../../cmd/rotari/show.go)) treats an unknown source as "the
  wrapper is authoritative": a job failed by its output check prints a green
  `finished (exit code 0)`, and a submission failure lost its `Status:` line
  (reproduced; see [ISSUES.md](../ISSUES.md)).
- `show` prints "Written files" from `resolved.Summary`, so before a run ends
  the human view lacks what JSON's `required_written_missing` has.
- "Is this job final" is computed three times: `web/loader.go` (`Final`),
  `runview/run.go`, `runview/wait.go` (`checkFinal`); `runview/run.go` also
  re-implements the pre-summary diagnosis rule of `Job.DetailResult`.

AGENTS.md says to change the shared chain, not a caller; these are callers
deciding.

## Decisions to confirm

- **D1.** `jobstatus.Job` gains `Outcome()` returning a small typed value
  (state, exit code, reason, origin) that every view renders; `show` stops
  switching on `Source`. Adding a source then cannot silently fall through.
- **D2.** `jobstatus.Job.Final()` and `DetailResult` are the only finality
  and diagnosis rules; `runview` and the Web loader call them.
- **D3.** Human "Written files" reads `Job.Result`.

## Phases

1. Regression tests first: the output-check failure and the sbatch-missing
   submission failure in `show -j` (CLI-36, RUN-33), lineage diagnosis counts
   before the summary.
2. `Outcome()`/`Final()` in `jobstatus`; switch `show`, Web loader, `runview`.
3. Variants: plain, array task, matrix member, carried result, older attempt,
   resubmitted attempt; CLI, JSON, Web, MCP lineage.
