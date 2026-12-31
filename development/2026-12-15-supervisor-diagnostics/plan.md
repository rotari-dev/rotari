# Plan: Keep the Run Supervisor's Warnings Where Users Look

Created: 2026-12-15
Status: done. Implemented 2026-12-15, all phases; see the [work log](work-log.md).
Phase 2 (notification warnings) was done in the integration merge `8c64e4aa`:
`notifydelivery.Warn` appends through `state.AppendRunDirWarning`. D1–D4: adopted the recommendation on 2026-12-15
when the user asked to implement all plans. Split from
[reliable run acceptance](../2026-12-15-reliable-run-acceptance/plan.md)
(its Phase 4). Covers two Open items in [ISSUES.md](../ISSUES.md): the
supervisor discarding its runner's warnings, and the coordinator's
notification warnings reaching no one.

## Problem

The supervisor's stdio is `/dev/null` (`server.Start`). Since `5b10c874`
only `Runner.Errorf` goes to `server.log`. `Runner.Logf` is `jobLogf`
(stdout), so `WARNING: failed to cancel job …`, `WARNING: failed to record
final result …`, resubmit, artifact and collision warnings, retry-condition
warnings, and the dispatcher's per-job lines are lost. `printErrorf`
warnings from notification delivery (`webhook_batch.go`) are lost too; the
command channel got its own `notify-command.log` as a workaround.

## Findings

- Each run already has a per-run journal, `progress.jsonl`
  ([progress.go](../../internal/state/progress.go)), written by the supervisor
  for sync and async runs, replayed by attaching clients, and collected by
  `bug-report` (`internal/bugreport/run.go`). Its `model.ProgressEvent` has
  `OK` and `Message` but no level.
- `server.log` is shared by the basedir and bounded to 1 MiB.

## Decisions to confirm

- **D1. Reuse `progress.jsonl` rather than add a run log.** Add a `level`
  (`warning`, `error`) to `ProgressEvent`; route the runner's `Logf`
  warnings and the coordinator's notification warnings into it. Attaching
  clients print them as they do progress; `bug-report` already collects the
  file. Recommended over a new `run.log`, which would be a second per-run
  stream with the same readers. The alternative is a separate file if the
  journal must stay progress-only for compatibility; ask.
- **D2. `server.log` keeps lifecycle lines and errors**, plus one line per
  run warning count at run end, so a basedir-wide look still points at the
  run. Per-job lines do not go there.
- **D3. Uncaught supervisor failures** (panic, fatal signal) are written to
  `server.log` with the run ID via a recover-and-log at the supervisor's run
  goroutine, then re-panic, so the run still becomes interrupted. Do not
  redirect the supervisor's stderr to a file that job output could fill.
- **D4.** `notify-command.log` stays (it holds the command's own output);
  delivery warnings also go to the journal.

## Phases

1. `ProgressEvent.Level` and a journal-backed `Logf` for the runner, with the
   once-only fallback to `server.log` when the journal is disabled.
2. Notification warnings to the run's journal.
3. Recover-and-log in the supervisor.
4. Show warnings in `show`/`wait` replay and the Web run page; `bug-report`
   summary counts them. Contracts and `docs/LOCAL_DIAGNOSIS.md`.
5. Tests: a failing Webhook and a failed final-result write appear in the
   journal and in `wait` output of an async run; `bug-report` includes them.

## Implementation notes (2026-12-15)

- **Level.** `model.ProgressEvent.Level` (`warning`, `error`) and
  `server.Response.Level` were added with the run failure record (RUN-35).
- **Runner warnings (D1).** `projectrun.Runner.Warnf` receives every warning
  the runner used to write with `Logf("WARNING: …")` (final results, output
  verdicts, cancellation, artifact candidates, resubmit requests, retry
  conditions); without it they still go to `Logf` with the prefix. The
  supervisor's `progressStream` sets it per run: each warning becomes a
  `state.WarningEvent` in the run's journal and is forwarded to an attached
  client. Declared-output collision lines from `Execute` stay on `Logf`, as
  `PlanRun` already reported them before acceptance; journaling them would
  print each twice. Executor-level lines (`executor.NewRegistry`'s `logf`,
  such as submit lines and the local executor's identity warning) are not
  per run and are still discarded by the supervisor; left as is.
- **Fallback.** Without a journal (a job named `progress.jsonl`, or after an
  append failed) the run's warnings go to `server.log` as
  `run RUN_ID WARNING: …`; the switch is logged once.
- **Other writers (phase 2).** `state.AppendRunWarning(paths, runID,
  message)` appends a warning to a run's journal, only when the supervisor
  started it (no `O_CREATE`, so it never takes a job directory's path), and
  returns an error otherwise for the caller to log. Messages are cleaned
  (control characters other than newline and tab removed) and cut at 4096
  bytes. The notification track routes delivery warnings through it.
- **server.log (D2).** One line per run with warnings at its end:
  `run RUN_ID ended with N warning(s); rotari show --run-id RUN_ID lists
  them`, counted from the journal so that other writers' warnings count.
- **Panics (D3).** `runWithAttachmentMonitor` recovers, writes
  `run RUN_ID: supervisor panic: …` with the stack to `server.log`, and
  panics again. Panics in other goroutines (dispatcher workers) are not
  covered.
- **Readers (phase 4).** `state.ReadRunWarnings` / `runview.RunWarnings`
  (count and last 20). A sync run prints warnings in yellow, also with
  `--quiet`; `run`/`wait` completions print `Warnings: N (rotari show …
  lists them)`; `show` lists them; `run_warnings` in the machine JSON
  (`run`, `wait`, `status`, `lineage`); `warnings` in MCP
  `rotari_run_summary` (redacted by pattern) and the Web run detail
  (`/api/run`, shown as a "Warnings" fact); `bug-report` prints the count.
  `wait` does not replay older events (CLI contract), so a later `wait`
  gives the count, not the text.
- **Docs.** The user-facing description is in `docs/INSPECT.md` (where the
  run error is described) rather than `docs/LOCAL_DIAGNOSIS.md`, which is
  about rule-based job diagnosis.
- **Contract RUN-36**; conformance `TestRunWarningsReachEveryInterface` runs
  the `rotari_fault_injection` build with `ROTARI_FAULT_WARNING`, since no
  input triggers a supervisor warning deterministically.
