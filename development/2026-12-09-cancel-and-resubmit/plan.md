# Plan: Stop an Attempt and Resubmit It

Created: 2026-12-09
Status: Design decided 2026-12-09 (the user accepted the proposed interface and decisions); implementation not started

Fourth of the six plans from the 2026-12-09 Slurm GPU feedback; see
[array concurrency](../2026-12-09-array-concurrency/plan.md) for the list.
Builds on [attempt hosts](../2026-12-09-attempt-hosts/plan.md) (finding the
bad node).

## Problem

An ASR task stopped making progress on a faulty node. The user cancelled
that task meaning "drop this attempt and run it again elsewhere", but a
cancel means "stop for good":

- Cancelling one job stops only that job and the run does not retry it
  (CAN-4); its result is `cancelled` (CAN-5).
- The run therefore ended failed, and the recovery was: exclude the node in
  the executor options, then run the recipe again so it resubmitted the
  missing tasks.
- Editing the queue during the run would not have helped: queue edits
  target the next run (SAFE-2), so the active run's later attempts keep
  their original executor options.

Not retrying a cancel is right and stays the default. What is missing is a
second, explicit request: stop this attempt and start a new one in the same
run, optionally with changed executor options.

## Purpose and scope

Add a way to stop selected running (or pending) jobs of the active run and
resubmit each as a new attempt in the same run, with optional extra executor
options for the new attempts.

### Non-goals

- Automatic hang detection or automatic node exclusion. (A later plan could
  combine `quiet_seconds` with this request.)
- A portable "avoid host" abstraction over every scheduler; extra options
  are passed as executor options, as elsewhere.
- Changing what a plain `cancel` does.

## Interface (decided)

```sh
rotari cancel --resubmit -j JOB_ID [--executor-option="--exclude=gpu12"]
rotari cancel --resubmit --filter-host gpu12 --yes
```

- `--resubmit` on `cancel` reuses its selectors and filters (RES-18, SEL-9,
  SEL-12), its confirmation, `--wait`, and the cancel record (CAN-9). It
  requires a job selection; a whole-run `cancel --resubmit` is rejected.
- `--executor-option` (repeatable) is allowed only with `--resubmit`. The
  values are appended to the job's effective executor options for the
  remaining attempts of this job in this run. The queue is not changed; the
  CLI prints a hint to `rotari change --executor-option` if the user wants
  the next run to keep them.
- No other `add` option is accepted with `--resubmit` (decided 2026-12-09).
  The command, name, working directory, executor, stage, dependencies,
  array, matrix, log and output settings define the job or the run's graph;
  changing them mid-run would make the attempts different jobs, so they
  stay queue edits for the next run (`rotari change`). Retry settings do not
  apply, since a resubmit uses no retries. `--timeout` (stop the new attempt
  automatically if it hangs again) and `--env` (such as `NCCL_DEBUG=INFO`
  for diagnosis) are deferred: they can be added later without changing
  this design.
- Appending rather than replacing is deliberate: replacing would make the
  user repeat `--partition`, `--gres`, and the rest just to add
  `--exclude=...`. When an appended option repeats one already present, the
  scheduler's own rule applies (for `sbatch`, the later one wins).
- Web: a "Stop and resubmit" action beside Cancel on running jobs, with an
  optional executor options field; the same server endpoint as the CLI.
- Python client: through the generated CLI; check whether the client has a
  cancel helper and add the parameter there too.

Alternative considered: a separate `rotari resubmit` command. It would
duplicate cancel's selectors, confirmation, cross-host checks (COORD-1/2),
and record; an option keeps one path.

## Decisions

Decided 2026-12-09: the user accepted each item as proposed.

1. **Retry budget.** Decided: a resubmit does not consume `--retry`
   attempts; it is a user request, like a cancel. The attempt number still
   increases, and the attempt table shows the attempt as `resubmitted`.
2. **Recorded result of the stopped attempt.** A new, non-final outcome
   (`resubmitted`) on that attempt, so it is not read as `cancelled` (which
   is final and selected by `--filter-failure-kind cancelled`) and not as a
   failure. Every reader of attempt results must handle it: status chain in
   `internal/jobstatus`, filters, failure groups, notifications (no
   "job failed" notification), reports.
3. **Where the extra options live.** A per-run, per-job override file in the
   run directory, written by the cancel request and read by the dispatcher
   when it submits the job's next attempt. File-backed, so it survives a
   supervisor restart (CORE-1) and is visible to `show` ("executor options:
   ... + --exclude=gpu12 (resubmit)").
4. **Pending jobs.** A job that is submitted but not started (Slurm
   `PENDING`) is cancelled at the scheduler and resubmitted with the new
   options; a job rotari has not submitted yet just gets the override.
5. **Native array tasks.** Cancel the one task (`scancel ID_TASK`) and
   resubmit it individually, like a retry. Interacts with the
   [array concurrency](../2026-12-09-array-concurrency/plan.md) gate: the
   resubmitted task takes an array slot.
6. **Dependents.** Jobs depending on the stopped job keep waiting, since the
   job is not finished; nothing is blocked.
7. **Races.** If the attempt finishes before the stop reaches it, keep its
   real result and do not resubmit; report that per job in the cancel
   output and record (CAN-9 already records what happened to each job).

## Variants to cover

Plain jobs, array tasks (native and individual), matrix members; running vs
pending vs not yet submitted; local, SSH, and scheduler executors (extra
options on local are rejected, since local has no executor options, with an
error rather than ignored); a job with `--timeout`; a run that is being
cancelled as a whole (resubmit refused); a supervisor restart between the
stop and the resubmission.

## Contracts and documentation

- New CAN contract: "`cancel --resubmit` stops the selected attempts and
  starts each job again in the same run, without using its retry limit; the
  stopped attempt records `resubmitted`, and extra executor options apply to
  that job's later attempts in the run only." Conformance with the local
  executor (stop a sleeping job, check a second attempt runs and the run
  succeeds) and a fake-`sbatch` test for the options.
- Docs: [RECOVERING.md](../../docs/RECOVERING.md) section "A job is stuck on
  a bad node", CLI reference, [WEB.md](../../docs/WEB.md), FAQ.

## Implementation phases

1. Attempt outcome `resubmitted` through `internal/jobstatus` and all
   readers (the largest risk; do it first, with tests for every view).
2. Run-directory override file and dispatcher support.
3. `cancel --resubmit` in `internal/jobcontrol`, the CLI, and the cancel
   record.
4. Web action and server endpoint; Python client.
5. Docs and conformance.

## Tests and validation

- Unit: override file round trip; options appended, not replacing;
  `resubmitted` not matched by `--failed` / `--filter-failure-kind`.
- Engine: retry budget unchanged after resubmit; race with a finishing
  attempt.
- Conformance tests above; status-views agreement includes the new outcome.
