# Plan: Notice a Dead Coordinator

Created: 2026-12-14 (before implementation)
Status: Implemented and verified. The user accepted the
D1–D6 recommendations on 2026-12-14.

Seventh plan from the 2026-12-13 feedback. The first six are listed in
[scheduler job names](../2026-12-13-scheduler-job-names/plan.md). The user
added this one on 2026-12-14 after a failure the night before, and chose to
take it after [GPU time by tag](../2026-12-14-gpu-time-by-tag/plan.md).

## Problem

The user started `rotari run --async` inside a short Slurm job. When that
job ended, Slurm stopped the run's coordinator with it, and 7 jobs were
never submitted. `rotari` said only that the run was `interrupted`. Nothing
told the user when it happened, why, or that work was still waiting, so the
GPUs stayed idle until their next scheduled check.

They ask for either of these:

1. a warning when `--async` is used inside a Slurm job;
2. a notice when the heartbeat stops.

## Findings (read 2026-12-14 at `d89e59d1`; confirm before implementing)

- **Where the coordinator runs.** `run` starts the coordinator in a
  background project server (`internal/server/client.go`). That server is
  started with `Setsid` and its stdio sent to `/dev/null`, so it outlives
  the client's terminal. It does not outlive the batch job it was started
  in: Slurm ends every process in the job's cgroup. It sends SIGTERM, then
  SIGKILL after `KillWait`, which is 30 s by default.
- **SIGTERM records nothing.** The server process (`cmd/rotari/server.go`)
  handles SIGTERM by calling `server.Stop()`. That closes `stopped`, and the
  process exits. It does not cancel the run, write why the coordinator
  stopped, or say that some jobs were never submitted. The run lock is left
  behind, and later readers report the run as `interrupted` (SAFE-1,
  SAFE-11).
- **The heartbeat is watched only by `rotari web`.**
  - The coordinator rewrites `heartbeat.json` every 30 s
    (`internal/state/heartbeat.go`, NOT-6).
  - `internal/runwatch` turns a stopped heartbeat into `run.unresponsive`
    (NOT-6), and an interrupted run into `run.interrupted` (NOT-4). It does
    this only while `rotari web` is serving, and only for the Web inbox and
    `rotari notifications`.
  - `show`/`runs` mark a stale heartbeat with `heartbeat_warning` (NOT-7),
    but only for a lock that names another host.
- **The `[command]` notification needs a live coordinator.** The run-end
  command from plan #3 (NOT-8) runs in the coordinator, so a killed
  coordinator never runs it. That is exactly the case the user wanted to
  hear about.
- **Recovery already exists.** `unlock` recovers the run (SAFE-3, SAFE-4,
  WEB-25). A filtered rerun of an interrupted run keeps the finished
  results (RUN-12). So the gap is noticing and explaining the failure, not
  recovering from it.
- **The scheduler is visible in the environment.** Slurm sets `SLURM_JOB_ID`
  (and `SLURM_JOB_END_TIME` in recent versions; check which version added
  it). PBS sets `PBS_JOBID`, LSF sets `LSB_JOBID`, and SGE sets `JOB_ID`
  together with `SGE_ROOT`. The executors already read these names inside
  wrappers.

## Proposal

Three parts, which can be implemented separately.

### A. Warn before starting (prevention)

When `run`/`retry` would start a coordinator while inside a scheduler job,
print one warning on stderr. This covers `--async` and a synchronous run
that detaches on disconnect, since the coordinator outlives the client
either way. The warning names the scheduler and job, and the job's end time
when it is known:

```text
warning: this run's coordinator starts inside Slurm job 812345 (ends 03:10);
it stops when that job ends, and unsubmitted jobs stay queued. Start the run
from a login node, or give the job time for the whole run.
```

The same text goes in the `--json` output as `warnings`, and in the MCP
start result. The Web UI starts runs from `rotari web`'s own process, so
`rotari web` gets the same check when it is started inside a scheduler job.

### B. Record why the coordinator stopped (explanation)

On SIGTERM, before exiting, the coordinator writes a short record into the
run: `stopped_by: signal SIGTERM`, the time, and the scheduler job ID and
host from part A. Every view of the interrupted run then shows the reason
and what is left, in `show`, `runs`, `info`, JSON, the Web run page, and
MCP:

```text
Status: interrupted — coordinator stopped by SIGTERM at 03:10 inside Slurm
job 812345 (likely the job's end); 7 jobs never submitted, 3 running.
Recover: rotari unlock …, then rotari run --unfinished --run-id …
```

The "never submitted" and "running" counts come from the same execution
evidence that `unlock` already uses (SAFE-7). This part does not change
when a run counts as interrupted.

### C. Notify when the coordinator stops (notice)

- On SIGTERM the coordinator still has up to 30 s before SIGKILL. In that
  window it emits `run.interrupted` through the run's notification
  sections, the `[command]` one included, with a short deadline. If it is
  killed first, nothing is sent, so part B's record and the watcher below
  still matter.
- So that SIGKILL, OOM, or a node loss is noticed without `rotari web`,
  extend NOT-4/NOT-6 detection to any `rotari` command that already
  inspects the project, such as `show`, `runs`, `info`, `wait`, and the
  next `run`. When such a command first finds an interrupted run, it
  records `run.interrupted` once, under the existing once-only rule, and
  runs the notification `[command]`.

## Decisions

- **D1. Which interfaces warn (part A).** Recommended: `run`/`retry`
  (including `--async`, and sync runs that would detach), MCP start, and
  `rotari web` started inside a scheduler job. Alternative: `--async` only,
  as the user named it.
- **D2. Warn or refuse.** Recommended: warn and start anyway. Short
  interactive jobs that finish within the allocation are a valid use.
  Alternative: refuse unless `--allow-in-scheduler-job` is given, which is
  safer but breaks existing scripts.
- **D3. Which schedulers.** Recommended: all four executors' variables
  (Slurm, PBS, LSF, SGE), with the end time only where the scheduler
  exposes it (Slurm). Alternative: Slurm only, as reported.
- **D4. Part B.** Recommended: yes. It turns "interrupted" into a cause and
  a next step at small cost.
- **D5. Part C, in-process notice on SIGTERM.** Recommended: yes, with a
  10 s deadline so it fits within `KillWait`.
- **D6. Part C, detection by other commands.** Recommended: yes, but only
  `run.interrupted`, recorded once and shared with `rotari web` through the
  existing notification log. Running a user command from `show` is new
  behavior, so it is limited to the `[command]` section the user
  configured. Alternatives: Web only, as now, or no `[command]` from
  readers.

## Validation

- Conformance:
  - Part A: start a run with `SLURM_JOB_ID` (and `SLURM_JOB_END_TIME`),
    `PBS_JOBID`, `LSB_JOBID`, and `JOB_ID` with `SGE_ROOT` set, and with
    none. Check for the warning on stderr, in JSON, and in the MCP result.
  - Part B: send SIGTERM to a run's coordinator while some jobs are
    unsubmitted. Check that every view shows the reason, the counts, and
    the recovery hint, and that unlock and a rerun still work (RUN-12).
  - Part C: the `[command]` runs once after SIGTERM. After SIGKILL, the
    first `show` records `run.interrupted` once and runs the command once.
    A later `rotari web` does not repeat it.
- Contract rows: new rows for parts A and B. NOT-4 and NOT-8 are extended
  for part C.
- Docs: the Slurm guide gets a note on where to start runs.

## Work log

### 2026-12-14

- Plan written from the user's 2026-12-14 feedback after reading the
  server spawn, its SIGTERM handling, `internal/runwatch`, and NOT-4,
  NOT-6, NOT-7, and NOT-8. Waiting for D1–D6.
- The user accepted the D1–D6 recommendations: warn without refusing, on
  every interface that starts a coordinator, for all four schedulers; record
  why the coordinator stopped; notify on SIGTERM; and let reading commands
  record `run.interrupted` once and run the configured `[command]`.
- Implemented on base `438ccc79` in the isolated
  `coordinator-death-6290` workspace. Restored this accepted plan from
  `294f7e16`; no neighboring smoke/GPU-tag plan or implementation was included.
- Confirmed the original failures through conformance before implementation:
  allocation starts lacked warnings, SIGTERM left no stop record, and the
  first reader after SIGKILL did not invoke the saved command.
- Added one scheduler detector and a saved allocation/stop record; shared
  interruption projections use recovery's execution inventory without
  weakening coordinator or job termination checks. Arrays/matrix members
  are expanded, and carried/retried executions are counted by producing job.
- SIGTERM abandons dispatch rather than cancelling or finalizing pending
  work. Recording and selected command/Webhook delivery share a ten-second
  deadline. Inspecting CLI commands and Web polling share a cross-process
  claim; only its winner invokes the saved command, outside state locks.
  MCP reads, previews, queue-only show, and recorded-only `status --json`
  remain observational. A newly configured command does not apply to a run
  that started without one.
- Verified CLI/JSON warning parity for all four schedulers, Web startup,
  MCP start/summary/wait, SIGTERM views and recovery, each first CLI detector
  after SIGKILL, saved settings/CWD, channel filters, concurrent claims,
  unknown/undispatched and carried-attempt counts, and escaped Web rendering.
  A notification command that sleeps for 60 seconds was killed and its
  coordinator exited within ten seconds without submitting the pending jobs.
- Documented RUN-26, DUR-13, and extended NOT-4/NOT-8, including the
  at-most-once/crash-gap and ten-day-retention limits. Heartbeat age remains
  a warning, not proof of death; readers never send Webhooks.
- The read-budget regression test caught one extra metadata read in text job
  views. Reusing the phase already read for the follow decision preserves
  the existing bound; no read limits or recovery assertions were relaxed.
- Final checks passed: focused conformance, all affected packages,
  `go test ./conformance`, and the full `scripts/check.sh` (vet, Web type
  checking, all tests, and all race tests). Secondary-workspace Web checks
  used the default checkout's Node dependencies.
- `pre-commit` could not locate a Git root in the secondary jj workspace.
  Ran the applicable checks directly: gofmt, repository Prettier, the pinned
  whitespace/EOF hooks, and the 500 KiB file-size limit. No YAML, Python, or
  shell files changed.
- Validation used synthetic scheduler environments and real local jobs,
  signals, notification commands, Web requests, and MCP sessions. No live
  scheduler allocation or host-loss experiment was performed; notification
  delivery remains best effort under the documented deadline and claim rules.
