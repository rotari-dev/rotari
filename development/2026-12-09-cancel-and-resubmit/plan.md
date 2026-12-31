# Plan: Resubmit Jobs Within the Active Run

Created: 2026-12-09
Status: done. Implemented 2026-12-09 (`60428115`); see [work-log.md](work-log.md)

Fourth of the six plans from the 2026-12-09 Slurm GPU feedback; see
[array concurrency](../2026-12-09-array-concurrency/plan.md) for the list.
Builds on [attempt hosts](../2026-12-09-attempt-hosts/plan.md) (finding the
bad node). The directory keeps its first name, `cancel-and-resubmit`; the
design moved from a `cancel --resubmit` option to the `rotari resubmit`
command described here.

## Problem

An ASR task stopped making progress on a faulty node. The user cancelled
that task meaning "drop this attempt and run it again elsewhere", but a
cancel means "stop for good":

- Cancelling one job stops only that job and the run does not retry it
  (CAN-4); its result is `cancelled` (CAN-5) and final at once, so its
  `--depends-on` dependents are blocked at once, and the run ends failed as
  soon as nothing else is left.
- A project has one active run (CORE-5), and `run` / `retry` are rejected
  while it runs (SAFE-2). `run --to-project` / `retry --to-project` and
  `copy --to-project` take only a settled run (RUN-18, RUN-19), so the
  cancelled task cannot be moved out of the active run either; and a result
  produced in another project would not carry back to this one.
- Editing the queue during the run would not help: queue edits target the
  next run (SAFE-2), so the active run's later attempts keep their original
  executor options.
- The recovery that worked: wait for the run to end failed, exclude the
  node in the executor options, run the recipe again.

People often decide in two steps: stop the job first, look into it, then
decide to run it again. A combined "stop and resubmit" request does not fit
that order, so the design has to reopen jobs that are already final. Agents
and people who have already decided want the one-step form too.

Not retrying a cancel stays the default; `cancel` keeps its meaning.

## Purpose and scope

Add `rotari resubmit`, and a Resubmit action in the Web UI: run selected
jobs of the active run again, as new attempts in that same run, optionally
with extra executor options. It accepts:

- a **cancelled** job: reopen it and resubmit;
- a **failed** job whose failure is final (retries used up, or not allowed
  by a [conditional retry](../2026-12-09-conditional-retry/plan.md) rule):
  reopen it and resubmit. This also covers "retry this failure now" while
  the run is still active, which `retry` refuses;
- with `--cancel`, a **running or pending** job: stop its current attempt,
  then resubmit (cancel + resubmit in one request).

### Non-goals

- Automatic hang detection or node exclusion.
- A portable "avoid host" option over every scheduler; extra options are
  executor options, as elsewhere.
- Resubmitting into a finished run. A finished run is settled; `retry` is
  the tool for it (decision 6).
- Changing what `cancel` does.

## Interface (decided)

### CLI

```sh
# Two steps: stop first, decide later.
rotari cancel -j JOB_ID
rotari resubmit -j JOB_ID --executor-option="--exclude=gpu12"

# One step: stop the running attempt and resubmit it.
rotari resubmit --cancel -j JOB_ID --executor-option="--exclude=gpu12"
rotari resubmit --cancel --filter-host gpu12 --yes

# Final failures of the active run, now.
rotari resubmit --job-name asr --filter-failure-kind cancelled
```

- One command for every case (decided 2026-12-09, replacing the
  `cancel --resubmit` option first proposed): extra executor options only
  make sense on a resubmit, and hanging them off `cancel` made it unclear
  when they apply.
- **`--cancel`** (decided 2026-12-09) is required to stop a running or
  pending attempt. Without it, `resubmit` never stops anything: selected
  running or pending jobs are skipped and listed with the hint "running; add
  --cancel to stop and resubmit it". This keeps a broad filter selection
  from killing work that is still making progress, and makes the destructive
  part of the request visible in the command. `--cancel` changes nothing for
  jobs that are already cancelled or failed.
- Selectors: `-j/--job-id`, `--job-name`, `--stage`, `--matrix`, and the
  `--filter-*` options, resolved like the job control commands (RES-18,
  SEL-9, SEL-12) with confirmation before acting on a filter selection
  (`--yes` to skip) and `--wait` to return once each resubmitted job's new
  attempt has started. A selection is required; there is no whole-run form.
  Selector resolution and confirmation are shared with `cancel` inside
  `internal/jobcontrol`, not copied.
- Selected jobs that are succeeded, carried, or blocked are not resubmitted
  themselves (a blocked job is reopened only through its prerequisite,
  decision 3); the command lists them as skipped with the reason. If nothing
  remains, it fails with those reasons.
- `--executor-option` (repeatable) is appended to the job's effective
  executor options for its remaining attempts in this run. Appending, not
  replacing, so `--exclude=...` does not require repeating `--partition`,
  `--gres`, and the rest; when an option repeats, the scheduler's rule
  applies (for `sbatch`, the later one wins). The queue is not changed; the
  command prints a hint to `rotari change --executor-option` for the next
  run. On the local executor, which has no executor options, it is an error.
- No other `add` option is accepted. The command, name, working directory,
  executor, stage, dependencies, array, matrix, and log and output settings
  define the job or the run's graph; changing them mid-run would make the
  attempts different jobs, so they stay queue edits for the next run.
  `--timeout` and `--env` are deferred; they can be added later without
  changing this design.
- Every resubmit request is recorded in the run, like cancels in
  `cancels.jsonl` (CAN-9): source (CLI, Web, API), targets, `--cancel`, extra
  options, and what it did to each job. A `--cancel` request also records
  its stops the way a cancel does.

### Web UI (decided 2026-12-09)

The Web UI gets a Resubmit button; it is part of this plan, not a later
addition.

- **Run page toolbar:** a "Resubmit selected" button next to "Cancel
  selected" and "Suspend selected" (`runActionsHTML` in
  [internal/webui/assets/web_app_core.js](../../internal/webui/assets/web_app_core.js),
  handled with the other selected-job actions in
  [web_app_actions.js](../../internal/webui/assets/web_app_actions.js)). It
  is shown while the run is running and enabled when the selection contains
  at least one job it can act on.
- **Job details:** a "Resubmit" button on a job of the active run that is
  cancelled, final-failed, running, or pending.
- **Dialog:** the button opens a dialog listing the jobs it will resubmit
  and those it will skip, with the reason for each, and an optional
  executor options field (appended, as in the CLI). When the selection
  contains running or pending jobs, the dialog shows a "Stop running jobs
  first" checkbox, off by default; it is the `--cancel` of the CLI, and while
  it is off those jobs are listed as skipped. The confirm button reads
  "Resubmit" or, with the checkbox on, "Stop and resubmit".
- **Modes:** shown only in Control mode, like Cancel; hidden in read-only
  mode and in the static export. The request goes through the same server
  endpoint the CLI uses (for example `POST /api/resubmit` with job IDs,
  `cancel`, and `executor_options`), so the CLI and Web cannot apply
  different rules; the guards on job control requests (WEB-14) apply.
- **After the request:** the page shows the per-job outcome from the request
  record (resubmitted, skipped with reason, finished before the stop), and
  the job rows switch to their new attempt as the run page already does for
  retries.
- A finished run shows no Resubmit button; its failed jobs keep the existing
  copy and retry paths.

### Python client

Through the generated CLI, and a helper beside any existing cancel helper,
with `cancel` and `executor_options` parameters.

## Decisions

Decided 2026-12-09 with the user.

1. **Retry budget.** A resubmit does not consume `--retry` attempts; it is
   a user request, like a cancel. The job's used retries stay as they were:
   a job that used up `--retry 1` and is resubmitted runs once more without
   further automatic retries, and a job resubmitted with one retry left
   still has that one. The attempt number always increases.
2. **Recorded result of a stopped or reopened attempt.** Each attempt keeps
   what happened to it: a running attempt stopped by `resubmit --cancel`
   records the new non-final outcome `resubmitted`; a cancelled or failed
   attempt keeps its `cancelled` / failure result as attempt history. The
   job's current result is that of its latest attempt, so after a resubmit
   the job is pending or running again, not cancelled or failed. Every
   reader must handle this: the status chain in `internal/jobstatus`,
   filters (a reopened job is not `--failed`; its old attempt still is, when
   shown by attempt ID), failure groups, notifications (no "job failed" for
   a `resubmitted` attempt), wait (RUN-6), and reports.
3. **Blocked dependents are reopened.** When a reopened job's `--depends-on`
   dependents were recorded as blocked by it, they become pending again and
   wait for its new result. Transitively: a job blocked only through them is
   reopened too. A dependent blocked by another, still-failed prerequisite
   stays blocked.
4. **`--depends-on-finished` dependents rerun.** They may have run, or be
   running, after the cancel or failure counted as finished. When the
   reopened job reaches its new final result, they execute again, as `retry`
   already re-executes such dependents after re-executing a prerequisite. A
   dependent still running when the prerequisite is reopened is left to
   finish, then executes again after the new result.
5. **Where extra options live.** A per-run, per-job override file in the
   run directory, written by the resubmit request and read by the dispatcher
   for the job's next attempt. File-backed, so it survives a supervisor
   restart (CORE-1) and is visible to `show` ("executor options: ... +
   --exclude=gpu12 (resubmit)").
6. **Finished run.** If the run has finished (or finishes before the request
   is applied), `resubmit` fails and prints the equivalent
   `rotari change --executor-option ...` and `rotari retry -j ...` commands.
   It never starts a new run by itself.
7. **Races.** If a running attempt finishes before the `--cancel` stop
   reaches it, its real result stays: a success is not resubmitted; a
   failure is reopened as a failed job would be. The request record says
   which happened per job.
8. **Pending and unsubmitted jobs (with `--cancel`).** A job submitted but
   not started (Slurm `PENDING`) is cancelled at the scheduler and
   resubmitted with the new options; a job rotari has not submitted yet only
   gets the override.
9. **Native array tasks.** One task is cancelled (`scancel ID_TASK`) and
   resubmitted on its own, like a retry, taking a slot under
   [array concurrency](../2026-12-09-array-concurrency/plan.md).

## Engine changes

`run.ExecuteJobs` ([internal/run/engine.go](../../internal/run/engine.go))
treats a final result as final: `FinalResult` is called exactly once per
job, dependents are blocked by `finalize`, and the loop ends when nothing is
pending. Resubmit needs:

- a reopen event fed into the engine's event loop (from a request file the
  coordinator watches, as cancels are delivered today), which removes the
  job from `final`, assigns the next attempt, and re-evaluates dependents
  (decisions 3 and 4);
- `FinalResult` may be called again for a reopened job; its side effects
  (final-result file, notifications, JobFinished hooks, the run summary
  counts in `Progress`) must be safe to repeat, with the latest call
  winning;
- the run's end: the engine must not finish while a resubmit request is
  being applied; a request that arrives after the loop has ended is refused
  (decision 6), never silently dropped.

These are the riskiest parts; they come first, behind tests, before any
interface.

## Variants to cover

Plain jobs, array tasks (native and individual), matrix members; running
and pending with and without `--cancel`, unsubmitted, cancelled,
final-failed, succeeded (skipped), blocked (skipped, reopened through its
prerequisite), carried (skipped); chains of blocked dependents;
`--depends-on-finished` dependents that have finished, are running, or have
not started; local, SSH, and scheduler executors; a job with `--timeout`; a
run being cancelled as a whole (resubmit refused); a supervisor restart
between request and resubmission; a request racing the run's end; CLI and
Web requests for the same job at once (one applies, the other reports the
job as already resubmitted).

## Contracts and documentation

- New contracts (CAN family or a new RSB family):
  - `resubmit` runs the selected cancelled or final-failed jobs, and with
    `--cancel` running or pending ones, again in the same active run without
    using their retry limit; without `--cancel` it stops nothing; extra
    executor options apply to those jobs' later attempts in that run only.
  - Dependents blocked by a resubmitted job wait again; `--depends-on-finished`
    dependents execute again after its new result.
  - `resubmit` on a finished run fails and names `retry`.
  - The Web Resubmit action and `/api/resubmit` apply the same selection,
    skips, and `--cancel` rule as the CLI.
- CAN-4 / CAN-5 wording: a cancel stays final unless the job is resubmitted.
- Conformance with the local executor: (a) `resubmit --cancel` on a sleeping
  job: a second attempt runs and the run succeeds; (b) `resubmit` without
  `--cancel` on a running job: skipped, nothing stopped, non-zero exit when
  nothing else was selected; (c) `cancel` a job that has a dependent, then
  `resubmit` it before the run ends (another sleeping job keeps the run
  alive): the dependent runs; (d) a final-failed job resubmitted while the
  run is alive; (e) `resubmit` after the run ended fails; (f) the same cases
  through `/api/resubmit`. A fake-`sbatch` test covers the appended options.
- Browser test for the Resubmit dialog: skipped-job listing, the "Stop
  running jobs first" checkbox, and the request it sends.
- Docs: [RECOVERING.md](../../docs/RECOVERING.md) section "A job is stuck on
  a bad node" (both orders: `resubmit --cancel` directly, or `cancel` then
  `resubmit`), the "Rerun failed jobs while the project is running" section
  (resubmit as the in-run option), CLI reference, [WEB.md](../../docs/WEB.md)
  (the Resubmit button and dialog), FAQ.

## Implementation phases

1. Engine reopen event, repeatable `FinalResult` side effects, dependents
   reopened and re-executed, run-end handling; unit tests for each.
2. Attempt outcome `resubmitted` and the reopened-job state through
   `internal/jobstatus` and all readers.
3. Run-directory override file and dispatcher support.
4. `rotari resubmit` (with `--cancel`) in `internal/jobcontrol` and the CLI,
   with the request record.
5. Server endpoint `/api/resubmit`; Web Resubmit button, dialog, and job
   details action; Python client.
6. Docs, conformance, and the browser test.

## Tests and validation

- Unit: reopen of cancelled / failed jobs; `--cancel` stop-then-reopen;
  running jobs skipped without `--cancel`; transitive unblocking;
  `--depends-on-finished` re-execution; retry count unchanged; override
  file round trip and appending; race with a finishing attempt; request
  after the run ended.
- View agreement (`show --json`, `jobs`, `/api/run`) for a reopened job and
  its attempt history.
- Web: handler tests for `/api/resubmit` (modes, guards, skipped reasons)
  and the browser test above.
- Conformance tests above.
