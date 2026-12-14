# Plan: Fast Run Listings Without Execution Probes

Created: 2026-12-14
Status: Implemented; focused regressions pass. Final validation and delivery
are in progress.

## Problem and evidence

The installed `decc7173` build took 70.21 seconds to list 49 runs across
registered basedirs, including 36 interrupted runs. Selecting the active
project explicitly took 0.03 seconds. Both commands found the active runs.
This is delayed output, not established loss of run records.

`runlist.readRun` loads interruption details, which assess all executions
through fresh scheduler queries. The interruption-notification observer
also assesses executions before attempting its once-only notification claim.
Queries are spaced by 200 ms. Neither operation belongs on a lightweight
listing path.

## Decisions

- Separate a recorded interruption notice (stop reason and recovery hints)
  from a fresh execution assessment in `internal/runview`.
- CLI run lists, Web project/history/activity summaries, and passive
  interruption notifications use recorded notices and never invoke execution
  probes. Keep interruption-notification claims and delivery semantics.
- Omit execution counts when they have not been assessed; do not represent
  unknown work as zero running jobs or as stopped. Detailed `show`, `info`,
  run details, and recovery retain their live assessment where applicable.
- Preserve lifecycle selection, old interrupted runs, stale-heartbeat
  warnings, ordering, and queue/run independence. Do not recover, delete, or
  hide interrupted runs to make a listing faster.
- Leave `project.Unlock` and its fresh, bounded execution checks unchanged.
  Update the interruption contract to distinguish notices from assessments.

## Implementation and validation

1. Add a regression using fake scheduler commands that record invocations.
   Confirm that aggregate CLI and Web listing/notification paths currently
   invoke them, then require zero calls without relying on elapsed-time bounds.
2. Refactor the shared notice builder and its applicable callers; keep
   detailed-assessment tests and active-execution recovery refusals.
3. Update contracts, conformance assertions, architecture, inspection and
   notification documentation for optional assessment counts.
4. Run affected packages and conformance. Use an isolated interrupted run
   with a recorded start 30 days ago to verify CLI/Web visibility and zero
   scheduler probes, plus a positive probe from detailed `info`. Do not
   repeat real-state CLI timings: passive observers can invoke saved
   notification hooks, so they are not strictly read-only. Do not replace
   the installed binary or alter running experiments.

## Completion

Record the implementation commit and actual validation in `work-log.md`
after the commit exists. The user subsequently requested commit, push, and
CI monitoring after all four feedback improvements are complete.
