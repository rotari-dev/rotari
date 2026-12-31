# Plan: Recent jobs across state directories, chosen by state

Created: 2026-12-21 (before implementation)
Status: done. Accepted 2026-12-21 (D1–D6 below, with the user's later change:
one Recent jobs page replaces the per-state-directory ones). Replaces the
separate Failures page drafted the same day, which is not committed (see
"Relation to the Failures draft").

## Problem

The Web UI has no place that lists jobs across every registered state
directory, chosen by how they ended. **Recent jobs** (`/jobs/`) lists the
running and recently finished jobs of one state directory only, with no way
to show only the failed ones or only the running ones. Asked "what failed
overnight, anywhere?", you open each state directory's Recent jobs in turn
and read every row.

A page for failures alone was drafted first. The user found it odd to show
only failures, and asked instead for one list where success, failure, and
running can each be chosen: Recent jobs across state directories.

## Findings (verified 2026-12-21 on `main` at `9bfe2d1f`)

- **The CLI already does this.** `rotari jobs` reads every known state
  directory (`jobsBaseDirs`, or one with `--basedir`) and narrows rows with
  `--failed`, `--success`, `--unfinished` (through `jobfilter.Filter.Selects`)
  and `--running`, `--waiting`, `--pending`, `--suspended`, `--unknown`.
  The collection across state directories (`collectJobsAcrossBaseDirs`) and
  the filtering (`filterJobs`) live in `cmd/rotari/jobs.go`, so the Web UI
  cannot reuse them today.
- **Web Recent jobs reads one state directory.** `/jobs/` and
  `/_basedir/ID/jobs/` call `joblist.CollectFinishedIn` for that mount's
  state directory and render the table on the server (`jobsPage` in
  `internal/webui/assets.go`): State, Project, Job, Attempt, Started,
  Finished, Elapsed, with a time-range bar (1 / 7 / 30 days or a dragged
  range) above it. It has no state filter.
- **One unreadable state directory fails `rotari jobs`** (the error from
  `joblist.Projects` or `joblist.Collect` is returned), the same kind of
  problem CLI-55 fixed for `usage`. Activity marks such a directory instead.
- **A job's failure cause is decided once**, by `model.FailureCause` on its
  result; `runlineage.FailureGroups` groups by it, and run pages, `show`,
  and `lineage` print it. **Whether a later run fixed it** is
  `runlineage.Latest`, as `lineage --latest` shows.

## Proposal

Make Recent jobs list every registered state directory by default, with a
state choice, and say why a failed job failed and whether it has been fixed.

```text
Recent jobs     State directory [all ▾]   Show [✓ running] [✓ failed] [✓ succeeded] [ ] other
                ├──────────── range bar (unchanged) ────────────┤
STATE    PROJECT       JOB        CAUSE                 SINCE              STARTED  FINISHED  ELAPSED
failed   ◆asr/train    lr-1e-3    CUDA/GPU memory (rule) still failing     …
failed   ◆asr/train    lr-3e-4    error                 fixed in 20261221… …
running  ◆tts/vocoder  slow       -                     -                  …
```

- **State directory:** `all` (every registered one, as `rotari jobs`) or
  one. The address keeps the choice; `/_basedir/ID/jobs/` opens with that
  one chosen, so existing links keep their meaning.
- **Show:** running (running, waiting, pending, suspended), failed (failed,
  blocked, cancelled), succeeded, and other (unknown). Each maps to the
  `rotari jobs` options of the same names; the page shows the equivalent
  command.
- **Cause** and **Since** fill in for failed rows only: the cause
  `model.FailureCause` gives (a rule's name marked as a rule), and the job
  followed to its newest run: fixed in RUN, failed again in RUN, still
  failing (no later run), or running again.
- A state directory that is missing or cannot be read is named above the
  table, and the rest are listed.

## Design decisions (for the user)

- **D1 — Default scope:** `all` registered state directories, as `rotari
jobs` does (recommended), or the mount's own one as today, with `all`
  one click away.
- **D2 — State choices:** four groups (running / failed / succeeded /
  other), all checked by default (recommended), or one checkbox per state
  as the CLI options are.
- **D3 — Cause and Since columns:** shown for failed rows (recommended),
  or left out so the page stays a plain list.
- **D4 — CLI parity:** give `rotari jobs --json` the same `failure_cause`
  and `followup` fields, and the text table a CAUSE column with `--failed`
  (recommended, so the page and the CLI agree), or Web only.
- **D5 — Grouping by cause:** a later step: a "group by cause" switch on
  this page with counts per cause and host, from the shelved Failures
  draft's `internal/failures` (recommended to defer), or part of this plan.
- **D6 — One unreadable state directory:** report it and list the rest, in
  both `rotari jobs` and the page (recommended), or keep failing as the CLI
  does today.

## Decisions (2026-12-21)

- D1: all registered state directories by default.
- D2: four groups, all checked by default.
- D3: Cause and Since are shown for failed rows.
- D4: CLI parity. Because `rotari jobs`'s `--failed` and `--running` narrow
  together (both must hold), the groups cannot be written with the existing
  options; `rotari jobs --show running,failed,succeeded,other` takes the
  same groups, and the page shows that command. `--json` gains
  `failure_cause` and `followup`; the text table gains CAUSE and SINCE when
  only failed jobs are asked for (`--failed`, or `--show failed`).
- D5: a "group by cause" switch is part of this work: failed rows grouped by
  cause, with counts by follow-up and hosts.
- D6: a missing or unreadable state directory, and a run whose follow-up
  could not be read, are named; the rest is listed.
- Later the same day the user asked to drop the per-state-directory Recent
  jobs pages and keep only this one, with the range bar dragged as before:
  - Recent jobs moves to the sidebar's Views (`/jobs/`).
  - The **Recent jobs** link under each state directory in the sidebar is
    removed.
  - `/_basedir/ID/jobs/` redirects to `/jobs/?basedir=ID`, with its other
    parameters, so old links keep their meaning.
  - Home's per-directory link opens the page with that directory chosen.
  - The bar shows the chosen state directory's runs, or every one's.

## Implementation

- Move `collectJobsAcrossBaseDirs` and `filterJobs` from `cmd/rotari` into
  `internal/joblist`, so `rotari jobs` and `/jobs/` share collection,
  state choice, and the per-state-directory error report (D6).
- Cause and follow-up (D3, D4): computed in `internal/joblist` from the
  row's result with `model.FailureCause`, and from the project's later runs
  with `runlineage.Latest`, ordered by `runview.RunsByStart`.
- `/jobs/`: `basedir` (`all` or an ID) and `show` query parameters,
  validated, unknown values refused; the range bar unchanged.
- Tests: `internal/joblist` unit tests; Recent jobs page test; conformance
  rows for the CLI and the page, with contract IDs assigned then.
- Docs: `docs/WEB.md`, `docs/CLI_REFERENCE.md` (generated) and
  `docs/INSPECT.md` for D4; release note.

## Relation to the Failures draft

A Failures page (`/failures/`, `/api/failures`, `internal/failures`) was
implemented and tested on 2026-12-21 in workspace `rotari-web-failures`,
but not committed after the user's change of direction. Its parts that
carry over: the follow-up rule (a failure's newest run decides fixed /
still failing / in progress, in `runview.RunsByStart` order, because run
IDs have one-second resolution and a retry can sort before its source), the
choice to count only final, non-carried failures, and the shared loading
mark (`pageLoadingHTML`). The page and its sidebar link do not carry over.

## Out of scope

- Changing the range bar or the default window.
- Retrying or cancelling from the list (run pages have them).
