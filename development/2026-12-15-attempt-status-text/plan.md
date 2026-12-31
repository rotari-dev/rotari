# Plan: `jobstatus` Owns an Attempt's Outcome Text and Finality

Created: 2026-12-15
Status: done. Implemented on 2026-12-15 (see [work-log.md](work-log.md)).
Adopted the recommendation on 2026-12-15 when the user asked to implement
all plans: D1–D3 as written, with the refinements under "Implemented".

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

## Implemented

- **D1.** `jobstatus.Job.Outcome(spec)` returns an `Outcome` (origin, finished,
  exit code, phase, reason, accepted, blocked, unknown) derived from
  `Job.Result`, with `Text()` and `Tone()`; `show -j` renders it for
  `Status:`, the missing-log reason (`RecordedOnlyByRun`), and the
  Attempts-table override, and no longer reads `Source`. Every `Source` maps
  to an origin (`TestOutcomeMapsEverySource`; an unmapped source panics).
  The exit code comes from `Result`, so a missing output-check record of a
  job with required outputs also reads as its failure. Recorded text is
  printed on one line with control characters replaced and is cut after 500
  characters (hardening for scheduler output).
- **D2.** `Job.Final()` returns `(bool, error)`: the run's recorded result,
  or `final_result.json` beside the attempt, which `ReadAttempt` now checks
  with one `stat`; an error other than "missing" is returned instead of
  reading as "awaiting retry". The Web loader (`final`), `runview.LoadRun`
  (failure groups, `wait --until-failure`), and `WaitSnapshot` (dependency
  wait reasons) use it. `LoadRun` takes the result, `Diagnoses`, and
  `DiagnosisStatus` from `Job.DetailResult`, so lineage, MCP lineage, and the
  Web lineage summary count the diagnosis they group by.
- Refinement: `DetailResult` also carries the saved record's `error` (the
  run's classification, such as a cancellation), which the old lineage copy
  of the rule read, so failure groups keep the `cancelled` cause before the
  summary; `show --json` and the Web API now show that error before the
  summary too, as they do after it.
- **D3.** Human `Written files:` lines read `Job.Result`, so an attempt's
  output check shows while the run is active and for an older attempt.
  `written_overlaps`, which only the final record has, still appears once the
  run records it.
