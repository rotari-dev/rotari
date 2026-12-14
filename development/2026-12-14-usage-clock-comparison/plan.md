# Plan: Clock-Independent Usage Flag-Pair Checks

Created: 2026-12-14
Status: Implemented; focused regressions and Usage flag-pair checks pass.
Final validation and delivery are in progress.

## Problem and evidence

Scheduler CI for `decc7173` failed in
`TestCLIFlagPairs/usage/json+success`, not in a scheduler adapter.
The two successful commands had identical usage data but `computed_at`
values one second apart. An isolated completed-run reproduction confirmed
that removing only `computed_at` makes the JSON equal.

## Decisions

- Keep the public `computed_at` field and its real clock semantics.
- In the read-only flag-pair harness, validate that successful Usage JSON
  contains a well-formed RFC3339 computation time, then exclude only its
  value from order-equivalence comparison.
- Keep all other JSON, stderr, exit-code, selection, and aggregation checks.
  Do not ignore arbitrary timestamps or change fixtures to hide failures.
- No production behavior or contract changes are needed.

## Implementation and validation

1. Add a deterministic regression with two timestamps across a second
   boundary and otherwise identical reports. Show that the old comparison
   rejects it.
2. Cover changed usage data and missing/malformed computation times so the
   normalization cannot hide real failures.
3. Run the focused comparison and Usage flag-pair cases, then the affected
   conformance package in the combined final checks.
4. Update flag-pair coverage documentation to explain this narrowly scoped
   volatile-field handling.

## Completion

Record the commit and validation in `work-log.md` after the commit exists.
The user subsequently requested commit, push, and CI monitoring after all
four feedback improvements are complete.
