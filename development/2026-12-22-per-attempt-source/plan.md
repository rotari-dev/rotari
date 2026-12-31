# Plan: Record the source revision each attempt started from

Created: 2026-12-22
Status: done. Implemented on 2026-12-22 (see the [work log](work-log.md));
decided with the user on 2026-12-22 (option 1c of the
[experiment feedback plan](../2026-12-11-experiment-feedback/plan.md)).
Reads are shared through `sourcerev.Recent` (one second, never across an
attempt's end), and the run warns once per revision, at most ten per
repository.

## Purpose

Part of "Jobs run the working directory's code, not the revision their run
records". The run reads its source revision once, before the first job
([internal/sourcerev/sourcerev.go](../../internal/sourcerev/sourcerev.go)),
so code edited during a run reaches later jobs with no record.

## Decision

Re-read the revision as each attempt starts and record it with the attempt.
When it differs from the run's recorded revision, add a run warning (the run
journal, RUN-36) naming the job and the change, and show it with the
attempt. Running jobs from a checkout of the recorded revision (2a/2b) stays
open and needs its own design.

## Approach

- Find where the run records its source (RUN-15) and where an attempt's
  directory is prepared before submission; read the revision there with the
  same reader, bounded in cost (the reader already caches per repository
  within one call; measure a large array and read once per dispatch batch
  if per-attempt reads are too slow).
- Store it in the attempt's state (a field of an existing attempt file or a
  small `source.json`), and compare it with the run's.
- Surface: `show -j` / `show ATTEMPT_ID` and `--json`, the Web attempt view,
  and the run warning; `bug-report` already collects attempt files.

## Validation

- Unit test of the comparison and the warning text.
- Conformance: a run whose second job starts after a commit (or a working
  copy edit) made by the first job records a different revision for it and
  a run warning; a run without edits records none.
- RUN-15/RUN-24 contract text, INSPECT/RUNNING docs, fragment; update the
  ISSUES item to leave only 2a/2b and the import-following gaps open.

## Remaining

Running from a checkout of the recorded revision; following Python imports.
