# Plan: Put lineage results before notes

Created: 2026-12-18
Status: done. Implemented and validated 2026-12-18. Text presentation only.

## Problem and decision

Large train-watch notes in E-543, E-548 and E-549 pushed the useful part
of `rotari lineage RUN` outside the output retained by the caller.
The [renderer](../../cmd/rotari/lineage.go) prints full notes before the
counts. Move notes, rather than truncating stored text, adding flags or
requiring another command to read them.

## Output order

- One run (`writeRunSummary`): keep the run header and sources, then run
  error if present, `Summary:`, diagnoses, `Failures by cause:`, failures
  by node and origins in their existing order. Call `writeRunNotes` last.
- Two runs (`writeRunDiff`): header and sources, `Summary:`, job table
  including causes, hidden count and definition changes, then the complete
  `Note (from):` and `Note (to):` blocks. Preserve job labels and order
  within each side. Do not skip notes when no changes are shown.
- No changes to the history's already shortened NOTE column, multi-run
  grids, `show`, saved notes, grouping, hints, JSON, Web, MCP or Python
  structured results. No new output limit.

## Acceptance

Extend [lineage tests](../../cmd/rotari/lineage_test.go) and
[failure group conformance](../../conformance/03-interfaces/failure_groups_test.go).
Use one failed job with a known cause and a 100-line note with distinct
first and last lines. In this fixture the first 40 lines must contain
both the counts and the cause, before the first note. Check the full output
still contains the whole note exactly once. Test comparison notes on both
sides, including an attempt note, unchanged jobs, no notes and JSON.
Record the ordering in [INSPECT](../../docs/INSPECT.md), CLI-4/RUN-16
coverage and a release note. Counts and the causes themselves must not change.

## Implementation

Single-run notes now follow the run summary, diagnostics, failure groups,
node counts, and origins. Comparison notes follow the summary and job/detail
sections. The complete text is retained; JSON and other interfaces are
unchanged. Targeted renderer tests, full conformance, pre-commit, and
`scripts/check.sh` pass.
