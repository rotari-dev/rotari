# Plan: Record Why an Accepted Run Stopped

Created: 2026-12-15
Status: done. Implemented 2026-12-15 (all phases; see [work log](work-log.md)).
D1–D5 adopted as recommended on 2026-12-15 when the user asked to implement
all plans. Split from
[reliable run acceptance](../2026-12-15-reliable-run-acceptance/plan.md)
(its Phase 3).

## Problem

When `projectrun.Execute` returns an error after the supervisor accepted the
run, `Runner.Run` ([lifecycle.go](../../internal/projectrun/lifecycle.go))
logs it with `errorf` (now to `server.log`), then finishes the run with exit
1 and returns **no error**. No `summary.json` is written, so `show` reads
`Lifecycle: incomplete`, `status` `unknown`, and every job `pending`; the
supervisor's `Run` answers `=== Run finished === Exit code: 1`; `run
--async`, MCP `run`, and the Web start had already reported success. See the
Open item in [ISSUES.md](../ISSUES.md).

## Findings (2026-12-15, at `34d55b0c`)

Every error return of `Execute` falls in one of two groups:

- **Before any job can be submitted**: environment mode, `--expect-written`,
  run ID, run start, `commands.json`, job IDs, dependencies, output watches,
  written-files record, selection, collisions, carried results, sources,
  resubmit service. All of them return before `run.NewDispatcher`.
- **After every job has a final result**: the cancellation-state read error,
  the final `LoadMeta`, and the `summary.json` write. `run.ExecuteJobs`
  returns only once each dispatched job has a final result (each written to
  its `final_result.json`), or on interrupt, which `Run` already returns as
  `ErrCoordinatorStopped`.

So no returned error leaves submission uncertain. Uncertain submission
arises only when the coordinator dies or is stopped mid-run, which is already
the interrupted path (RUN-12, `unlock`). The original plan's three-way
classification (impossible / completed / may have happened) is therefore not
needed for `Execute`'s error returns. A panic inside dispatch is not
recovered and takes the supervisor down, which also ends up interrupted.

## Decisions to confirm

- **D1. A pre-submission failure writes a summary.** `Run` writes a
  `summary.json` with the run-level error (a new `error` field on
  `model.RunSummary`, versioned), exit code 1, carried results kept, and
  every job it would have executed `not started` with that cause, not
  `pending`. RUN-12 rerun behavior then treats them as unfinished, which is
  correct because nothing ran.
- **D2. A post-dispatch failure writes the summary from the per-job final
  results** where it can (the `LoadMeta` and cancellation-read failures), and
  records the error alongside. If the summary write itself fails, the run
  stays without summary and `unlock`'s repair path applies, as now.
- **D3. `Run` returns the error.** The supervisor sends it as the request's
  failure and appends it to `progress.jsonl`, so a synchronous `run`, `wait`
  (which replays the journal), MCP `wait`, and the Web see it. Async starters
  still return at acceptance; their next `status`/`wait` reports the failure.
- **D4. Resolution stays in `internal/jobstatus`.** The run-level error is
  read by the shared chain; `show`, `status`, `wait`, CLI JSON, Web, MCP,
  Python, and `bug-report` render it, and none derives it separately.

- **D5. A smoke trial is judged only when `Execute` succeeded.** `Run`
  calls `ExecutionEnded` whenever the run was not interrupted, whatever
  `Execute` returned, so `judgeSmoke` can pass a trial whose summary was
  never written and `--then-run` starts the real run (found in review,
  code reading).

## Phases

1. `model.RunSummary.Error` and a `not started` job cause; shared reading in
   `jobstatus`/`runview`.
2. `Execute`/`Run` write the summary on both failure groups and return the
   error; supervisor journals it.
3. Interfaces: CLI (`show`, `status`, `wait`, `--json`), Web run page, MCP
   `status`/`show`, Python client, `bug-report` summary line.
4. Contracts: a new RUN ID for the durable run-level failure; RUN-12 note.
   Conformance: an injected pre-submission failure (for example an unreadable
   source run) seen by sync `run`, `run --async` + `wait`, MCP, and Web API;
   a rerun with `--unfinished` runs the jobs that never started.

## Non-goals

Changing retry policy, or inferring that an interrupted run's jobs were not
submitted.

## Implementation notes (2026-12-15)

- **Contract RUN-35** covers the behavior; RUN-12 notes that a failed run's
  never-started jobs are unfinished in the same way.
- **Where "not started" lives.** The summary's `results` keep only the
  results the run had (carried ones before dispatch, every job's after it),
  so every direct reader of `summary.json` (carrying, copy, workflow export,
  notifications) sees a never-started job as having no result, i.e.
  unfinished, exactly as for an interrupted run. The per-job cause is a
  `final_result.json` marked `not_started` in the job's directory, which the
  shared chain already reads for jobs without an attempt; `ResolveJob` keeps
  such a job unfinished and gives it the display status `not started` and
  its cause (`Job.NotStarted`). A reader from before this change reads that
  file as a failed result with the cause as its error.
- **Versioning.** `RunSummary.Error` (`error`) and `JobResult.NotStarted`
  (`not_started`) are optional fields added within state version 3, as the
  `StateVersion` rule allows; an older reader ignores them and still reads
  the run as failed with exit code 1. Bumping the version would have made
  every new summary unreadable to older rotari.
- **Reading.** `runview.RunError` cleans the recorded error (one line,
  control characters removed, bounded) for every view; `runlineage.Run` and
  `RunInfo` carry it to `lineage`, MCP `rotari_run_summary` /
  `rotari_wait_run`; `show`, `status`, `run`/`wait` completion, the machine
  JSON (`error`, and each never-started attempt `state: failed` with
  `message: "not started: ..."`), the Web API and run page, and `bug-report`
  read it there. The error is also cleaned where it is written
  (`jobstatus.SanitizeText`, shared with labels).
- **Run's error.** `Runner.Run` finishes the run and returns
  `*ExecutionError`; `Observer.RunFailed` lets the supervisor journal an
  `error`-level progress event (`model.ProgressEvent.Level`) before the run
  is finished, so a synchronous `run` and `wait` print it. The async
  supervisor goroutine no longer logs the same failure twice.
- **D5.** `ExecutionEnded` now receives Execute's error; the smoke runner
  records the trial as not judged and starts no real run.
- **Conformance injection.** `TestAcceptedRunFailureIsRecorded` first
  triggered the failure through the binary with a working directory named
  `w[x`, the declared-output collision bug that
  [declared output expansion](../2026-12-15-declared-output-expansion/plan.md)
  fixes next. With that fixed, no known input reaches a failure after
  acceptance, so the test now runs a binary built with the
  `rotari_fault_injection` tag (`internal/projectrun/fault_injection.go`,
  `support.BuildFaultInjectionRotari`): `ROTARI_FAULT_EXECUTE` fails each
  accepted run with its value after the selection is known and before any
  job is dispatched. Release builds do not contain the hook.
