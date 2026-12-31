# Plan: Say Why a Submitted Job Is Waiting

Created: 2026-12-16
Status: done. Implemented on 2026-12-16 (see "Implemented"), except LSF reasons. The user accepted
D1–D5 on 2026-12-16.
Remaining: LSF reasons.

## Problem

On 2026-12-16 a user running Slurm jobs from an agent loop saw 21 jobs run
against a limit of 50. To tell whether their own limit or a full partition
held the rest, they read `squeue`. They want rotari's status view to say why
jobs wait, so the loop can decide how many jobs to submit.

What rotari already says (CLI-44, [wait.go](../../internal/runview/wait.go)):

- A job rotari has not dispatched (`pending`) gets `dependency: X`,
  `slurm concurrency limit (50/50)`, `array concurrency limit (n/m)`, or
  `awaiting dispatch`.
- A job Slurm accepted but has not started (`waiting (recorded)`) gets only
  `Slurm queue (recorded)`. It counts toward `--slurm-concurrency`, so with 50
  submitted and 21 running, `status` shows `29 Slurm queue (recorded)` and
  nothing about the cause.
- The supervisor polls each job with `squeue --format=%T`
  ([slurm.go](../../internal/executor/slurm.go)): it never asks for Slurm's
  pending reason (`%r`), so nothing on disk could say more.
- `wait_reason` exists in `show --json`, `status --json`, human `status` as
  an aggregate, and human `show -j` (`Wait reason:`); MCP and the Python
  client pass the CLI's JSON through. The Web UI does not show it.

The cause the user needed lives in Slurm's reason: `Resources` and
`Priority` mean the partition is busy; `QOSMaxJobsPerUserLimit`,
`QOSMaxGRESPerUser`, `AssocGrp*Limit` and similar mean a limit on the user's
account; `ReqNodeNotAvail`, `PartitionTimeLimit`, and `JobHeldUser` mean the
job cannot start until something changes. Each calls for a different response
from the loop.

## Purpose and scope

- Record the scheduler's pending reason with each poll that already runs, at
  no extra scheduler command.
- Classify each waiting job so a loop can read one field: held by rotari's
  limit, by a dependency, by cluster capacity, by an account limit on the
  cluster, or by something that needs action.
- Show the reason in every interface that shows job state.

### Non-goals

- Live probes from `status`/`show`. Wait reasons stay recorded observations
  (CLI-44 "not a scheduler probe"); the view prints when each was observed.
- Partition-wide capacity (`sinfo` free nodes) or queue position/estimated
  start time (`squeue --start`). Possible follow-up.
- Changing how many jobs rotari submits. The loop decides.

## Decisions to confirm

- **D1. Record the reason.** Slurm: query `--format=%T|%r`, store
  `reason` in the existing `SchedulerObservation` (`squeue`), and keep the
  snapshot write only when the state or reason changes. LSF: `bjobs -o
  "stat pend_reason"`. PBS: the `comment` attribute from the `qstat -f` it
  already runs. SGE: not available (scheduler info is often disabled); say
  so rather than show nothing. Reason text is untrusted: one line, control
  characters replaced, at most 200 characters.
- **D2. Classify in one place.** Each executor backend maps its own reason
  vocabulary to a kind; `runview.WaitSnapshot` stays the only place that
  decides a job's wait. Kinds:
  `rotari_limit` (executor or array concurrency), `dependency`,
  `scheduler_capacity` (Resources, Priority), `scheduler_account_limit`
  (QOS*/Assoc*/MaxJobs* limits), `scheduler_blocked` (held, node or
  partition unavailable, time limit over partition), `scheduler_other`
  (any reason not mapped, raw text kept), `awaiting_dispatch`. An unknown
  reason is `scheduler_other`, never guessed into another kind.
- **D3. Output shape.** Keep `wait_reason` as a string (now
  `Slurm queue: Resources (recorded)`), and add a `wait` object beside it:
  `kind`, `scheduler_reason` (raw), `observed_at`. Human `status` groups the
  WAITING column by kind, for example
  `29 Slurm queue (20 Resources, 9 QOSMaxJobsPerUserLimit)`.
- **D4. Run summary for the loop.** `status --json` adds per run
  `waiting_by_kind` counts and per executor `active`/`limit`, so a loop can
  apply: rotari limit binding and no scheduler waits → raise the limit or
  submit more; scheduler capacity or account limit → submitting more only
  lengthens the queue.
- **D5. Interfaces.** Human `show -j` prints a `Waiting:` line; the Web job
  list and job panel show the reason; MCP `status`/`show` carry the same
  fields; the Python client exposes them. All read the same `WaitSnapshot`.

## Phases

1. Parser tests for each backend's reason output (Slurm `%T|%r`, LSF
   `pend_reason`, PBS `comment`), including empty, multi-line and hostile
   text; record the reason in the snapshot.
2. `WaitSnapshot` kinds and the `wait` object; CLI `status`/`show` human and
   JSON; contract CLI-44 and its conformance test (fake `squeue` printing a
   reason).
3. Web, MCP, Python client; docs (`docs/INSPECT.md`, agent guide on how a
   loop reads `waiting_by_kind`).

Variants to cover: plain job, array task (individual and native Slurm
array), matrix member, older attempt (no reason shown once finished),
carried result (never waiting), inactive run (no reasons, as today), attempts
recorded before this change (no reason field: `Slurm queue (recorded)`
unchanged).

## Risks

- A reason changes between polls; the view can lag by one poll interval.
  Printing `observed_at` makes the lag visible.
- Slurm adds reason names across versions; unmapped ones fall to
  `scheduler_other` with the raw text, so nothing is hidden.

## Implemented

Changes from the decisions as written:

- **D1.** The reason is a top-level `reason` in `scheduler_status.json`
  (`executor.SchedulerStatus`), not a field of the Slurm-only
  `SchedulerObservation`, so PBS records it the same way. Only an answered
  queue query replaces it; a failed query keeps the last one with the last
  state. Slurm's `None` is no reason. **LSF is deferred**: `bjobs -o
  "stat pend_reason"` needs a field that older LSF releases lack, and an
  unknown field would make the state query itself fail; no LSF was available
  to check. LSF waits are `scheduler_queue`, as SGE's are.
- **D2.** Classification is `executor.SchedulerWaitKind`, called by
  `runview.WaitSnapshot`; the kind type is `model.WaitKind`. Added
  `scheduler_queue` for a job queued with no recorded reason (SGE, LSF,
  older attempts, the first poll). Slurm `JobArrayTaskLimit`, the `%N`
  throttle rotari sets for `--array-concurrency`, is `rotari_limit`.
  QOS/association limits per job or minimums (`QOSMaxWallDurationPerJobLimit`,
  `QOSMinGRES`) are `scheduler_blocked`: the job itself is outside the limit.
- **D3/D4.** `wait_reason` reads `Slurm queue: REASON (recorded)`; `wait` and
  the run's `waits` (`by_kind`, `executors.NAME.occupied/limit`) are as
  proposed. `WaitSnapshot.Reasons` returns `Wait` values;
  `WaitSnapshot.Summary` adds the counts. `show -j` appends
  `, observed TIME`.
- **D5.** CLI, JSON, MCP (`status`/`show` pass the JSON through) and the
  Python client are done; contract CLI-44, the state note in
  `contracts/02`, `docs/INSPECT.md`, and the agent guide describe it.

- **D5, Web.** `web.LoadJobs` keeps each job's latest state (also when an
  older attempt is shown) and `LoadQueueState` calls `setWaits` for an active
  run with its saved limits, through the same `WaitSnapshot`. `/api/run` and
  the project state carry `wait_reason`/`wait` per job and `waits` per run.
  The run page shows a `Waiting` card (counts by kind, each executor's
  occupied slots) and the reason under each waiting job's status, with the
  kind and observation time in its tooltip; showing an older attempt drops
  the wait. Reports, bug reports and Recent jobs, which do not go through
  `LoadQueueState`, show no waits.

Remaining: LSF reasons if an LSF that supports `pend_reason` can be tested.
