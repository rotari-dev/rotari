# Plan: Keep the Run Supervisor's Warnings Where Users Look

Created: 2026-12-15
Status: Proposed; not started. Split from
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
