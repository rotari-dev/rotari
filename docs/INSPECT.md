# Inspecting runs and jobs

<iframe src="https://www.youtube-nocookie.com/embed/7_QMY5S7Vp0" title="Inspect your runs from the terminal" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

Checking status and logs, run readiness, and execution history.

## Inspect

Choose a command by what you want to see:

| Purpose | Commands |
| --- | --- |
| Get a quick overview of the current context and active runs | `info` |
| Find objects in a list | `jobs`, `runs`, `projects`, `basedirs` |
| Aggregate recorded wall and GPU time | `usage` |
| Inspect a selected object | `show` |
| Trace execution history or compare runs | `lineage` |
| Read all runs in this state directory, including old and interrupted runs | `status --json` |

Use `-r/--run-id` to name a run (`--page` for `notes`), for example `rotari status -r RUN_ID`,
`rotari notes add --page RUN_ID "first trial"`, or
`rotari lineage -r FIRST_RUN_ID -r SECOND_RUN_ID`. For `lineage`, use
either repeated options or positional IDs, not both.

### Using rotari from a script

Read identifiers from stdout, not from progress or diagnostic messages:

```sh
set -e
added=$(rotari add -p experiment --json --job-name pilot -- ./submit.sh)
job_id=$(printf '%s\n' "$added" | jq -er 'select(.schema_version == 1) | .job_id')
started=$(rotari run -p experiment --async --json)
run_id=$(printf '%s\n' "$started" | jq -er 'select(.schema_version == 1) | .run_id')
code=0
rotari wait "$run_id" --json > outcome.json || code=$?
rotari show -r "$run_id" -j "$job_id" --json
```

`--async` acknowledges the **run**, not submission to Slurm. Read
`attempts[].slurm_job_id` from the receipt when available, or read
`jobs[].slurm_job_id` from `show --json` later. IDs are strings so that an
array task ID such as `"19792249_2"` survives unchanged. `null` means no
ID was recorded; it does not prove that the job failed or stopped.

On a Slurm attempt, `evidence.squeue` and `evidence.sacct` record the last
observation from each command. `null` means not queried; `{"state":"missing"}`
means an empty answer; `{"state":"unavailable","error":"..."}` means the
command failed. `evidence.wrapper_exit` is null until a wrapper exit is known.
When `sacct` supplies the outcome, `evidence.sacct_exit_code` preserves its
`code:signal` pair, and `evidence.node_list` and
`evidence.elapsed_seconds` give the allocation and its duration, excluding
queue time. Missing values are omitted; zero seconds is a measured value.
Use `attempts[].exit_code` for an individual job and `cli_exit_code` for the
completed run's client outcome; the legacy summary's `exit_code` is not a
substitute for either. A failed submission includes `failure_stage: "submit"`,
`submission_failure`, and the scheduler's diagnostic in `message`.

A run can fail after rotari accepted it but before it ran its jobs, for
example when its run directory cannot be written. It still finishes
as `failed` with exit code 1, and its summary's `error` field says why:
`run`, `wait`, `show`, `status`, and `lineage` print it as `Error:` or
`Run error:`, and the JSON results, MCP, and the Web run page give it as
`error`. Its jobs that never started show `not started` (machine `state`
`failed`, with the cause as `message`) and count as unfinished, so
`rotari retry -r RUN_ID --unfinished` runs them.

A run can also warn about itself: for example, when its supervisor could
not record a job's final result or cancel a job, or could not deliver a
notification, or when a scheduler refused a submission for a moment and the
executor retried it (`slurm submission failed; retry 1/6 in 1s: …`). Those warnings are kept in the run's progress
(`progress.jsonl` in its directory). A synchronous `run` prints them as they come (also with `--quiet`),
the `run` and `wait` completion counts them as `Warnings: N`, and `rotari
show -r RUN_ID` lists the most recent 20. The JSON results give them as
`run_warnings` (`count` and `recent`), `rotari_run_summary` and the Web run
detail as `warnings`, and `rotari bug-report` counts them. The basedir's
`server.log` gets one line per run with its warning count; when a run has no
journal, its warnings go there instead.

Use the versioned `state` field for decisions. Its values are `queued`,
`running`, `succeeded`, `failed`, `cancelled`, `interrupted`, and
`unknown`. A run is `interrupted` when its coordinator stopped before it
finished; `status --json` and `show --json` then add `interruption`, which
says why (`status` without assessing what its jobs left running). A smoke
run whose jobs succeeded but whose checks failed is `failed`. Existing
`status` and `lifecycle` fields retain their more detailed meanings.

When `wait --json` stops at `--timeout` before the run ends, its object
keeps the run's current `state` (usually `running`) and adds
`timed_out: true`, with `cli_exit_code` 4, since the outcome is not known
yet; `wait` without `--json` exits 1. The `run --json` and `wait --json`
process exit codes are distinct from the job's own exit code:

| Code | Action |
| --- | --- |
| 0 | Run accepted (async), or completed successfully. |
| 1 | Inspect the confirmed failure or cancellation. |
| 2 | Fix the invocation before trying again. |
| 3 | Resolve the temporary submission problem (for example a missing `sbatch`), then retry the affected jobs. |
| 4 | The outcome could not be established. Check the recorded evidence or scheduler before resubmitting. |

`status --json` lists the runs of all projects in the resolved basedir
without attaching, querying a scheduler, or removing stale locks. Each row
has the run ID, attempts, timestamps, notes, and recorded source revisions.
Reading a failed run with `status`, `lineage`, or `show` is not itself a
failed command. For compatibility, `lineage --json` without run selectors
remains an array (the version is on each row); `wait ID1 ID2 --json`
returns one JSON object per target, in selector order. `wait PROJECT --json`
snapshots the project's active runs and returns one JSON object per selected
run (NDJSON); runs started later do not join that wait. Without a target to
wait for, it emits no rows.

## Overview: info

Start with `rotari info` for a compact snapshot of the current context:

```sh
rotari info
```

The resolved masterdir, basedir and project, visible config files, running
supervisors, run locks, and active or interrupted runs. Each run row also
shows the count of jobs with final results, including carried results, and
how many of them failed; `pending` jobs and jobs waiting for a retry as
`pending`; and best-effort execution checks for unfinished jobs. These may
contact execution hosts or schedulers through the same bounded probes used
by recovery; unavailable or ambiguous evidence remains unverified.

```sh
rotari info --json
```

Add `--json` for structured output. Use the lists below to find other jobs,
runs, projects, or state directories, and `show` to inspect details.

A project whose supervisors or runs cannot be read, for example because of
its permissions, is named in an error, and under `unreadable_projects` in
the JSON; the report still covers the other projects, and `info` exits
non-zero.

### Interrupted coordinators

If the coordinator receives SIGTERM, it records the signal, time, host, and
enclosing scheduler allocation before exiting. `show`, `lineage RUN`, `runs`,
`info`, their JSON, the Web run list/page, and MCP summary/wait results show this evidence
under `interruption`, including a `message` and `recovery` hint.
SIGKILL cannot record a reason; those runs explicitly say the reason was not
recorded. An allocation ending is a possible explanation, not proof.

From the moment it accepts a run, the coordinator writes its own output to
`coordinator.log` in the run's directory, one section per coordinator, so
a continued run appends its own. If the coordinator crashed, the Go
runtime's report is there, and the interruption names its first line, such
as `it crashed: panic: ...`, under `crash` in JSON and in the `message`;
a synchronous `run` or `wait` that sees the run end says so too, and
`rotari bug-report` includes the end of the log.

Run lists, Web project/activity summaries, and interruption notifications
do not contact schedulers to assess remaining work. They say that execution
counts are not assessed; their JSON omits `never_submitted`, `running`, and
`unknown`, rather than treating unassessed work as zero. Old interrupted runs
remain in the list. Use `info`, `show`, or the Web run detail for fresh counts.

Detailed counts use the same execution evidence and bounded probes as recovery.
Array tasks and matrix members count individually, not as one aggregate;
attempts and carried results are not double-counted. Missing or partial
execution evidence stays unknown. The `running` count includes scheduler
executions verified active, including submitted work waiting in the scheduler.
It is separate from the job table's recorded phase.

For a run with supported saved recovery state, preview and continue the
interrupted run under a replacement coordinator:

```sh
rotari continue -p experiment --run-id RUN_ID --dry-run
rotari continue -p experiment --run-id RUN_ID --async
```

`continue` keeps the run ID and attempt numbering, reattaches supported
active local and scheduler jobs, imports completed attempts, and dispatches
work that had not started. It refuses active SSH work, unknown execution
evidence, and runs started by versions without saved recovery options. Local
jobs can only be reattached on their original host and PID namespace.

If you want to release the interrupted run and start a different run instead,
check remaining jobs before recovering:

```sh
rotari info -p experiment
rotari unlock -p experiment --run-id RUN_ID
rotari run -p experiment --unfinished --run-id RUN_ID
```

Neither the stop record nor a missing heartbeat proves that the coordinator
stopped: a live coordinator always refuses takeover. Unknown coordinator
ownership needs explicit attestation after checking the original host and
PID namespace. For `unlock`, verified active execution still refuses
recovery, and unknown execution evidence needs explicit attestation. Its
unsubmitted jobs remain in the old run, not the next project's queue. See
[Recovering](RECOVERING.md).

Jobs that keep running after their coordinator stopped still record their
results. A job that declared outputs with `--expect-written` or
`--require-written` is judged when it is read, as the coordinator would have
judged it, so `show`, `lineage`, the Web, and a later `retry` agree on it.

Because `unlock` refuses while a job of the run still runs, a failed job of an
interrupted run reruns once the others have finished: then `unlock` and
`retry --run-id RUN_ID` execute only the failed and unfinished jobs and carry
the rest. To start a failed job sooner, add it again under the same name and
run it as a separate run; `lineage --latest RUN_ID` follows the job there by
its name.

Inspecting commands can now invoke a run's **saved** notification `[command]`
once when they discover an interruption; no Web server is required. See
[Notifications](NOTIFICATIONS.md#interrupted-coordinators) for the commands,
timeout, and once-only delivery rules. `status --json` remains a recorded-only
view without notification execution or these live interruption counts.

## Lists: jobs, runs, projects, basedirs, notifications

The list commands differ in what each row represents:

| Command | Lists |
| --- | --- |
| `rotari jobs` | Unfinished jobs of active, interrupted, or incomplete runs, and recently finished jobs |
| `rotari runs` | Active, interrupted, and recently finished runs |
| `rotari projects` | Projects, with their latest run status |
| `rotari basedirs` | Known state directories (not job working directories) |
| `rotari notifications` | Notifications runs recorded for the Web inbox, as the inbox shows them |

Use these lists to find a project, run, or job, then use `show` for its details.
The `runs` list shows run `STATUS` separately from `CLIENT`. `CLIENT` describes
current aggregate CLI attachment: synchronous `run`/`retry` and `wait` each
hold an independent session, and the run is attached while any verified live
session remains. Launch mode and the initiating client's last detach reason
remain recorded as history; Web and MCP readers do not count as attachments.

An `incomplete` run has neither a summary nor a lock, usually because
`unlock` released it after its coordinator stopped. `STATUS` says what it
left: `incomplete (released, 1 of 13 jobs unfinished)`, or
`incomplete (released, retried by RUN_ID)` once a later run took its jobs.
`runs --json` gives the same under `released`, and the Web run page shows
the label next to the lifecycle.

### Why are only a few jobs running?

Use `rotari status -r RUN_ID` for counts by wait reason and
`rotari show -r RUN_ID` for individual jobs. `show -r RUN_ID -j JOB_ID --no-logs`
also explains a selected job's wait. On the Web run page of an active run,
a `Waiting` card counts the waits by kind with each executor's occupied
slots, and each waiting job's status gives its reason, with the kind and
observation time in its tooltip.

For example, `slurm=40 (CLI --slurm-concurrency)` means rotari can keep
40 individually submitted jobs outstanding, **not** that Slurm will run 40.
An executor-specific setting takes precedence over `--batch-concurrency`,
even when only the latter was passed on the command line. `slurm=no limit`
means none was set, so every ready job is submitted. Native arrays
bypass that limit. Check the separate `array ID=4` limit, if present.

- `dependency: train` means the prerequisite has not finished.
- `local concurrency limit (4/4)` means all four local slots appear occupied.
- `Slurm queue: Resources (recorded)` means the submitted job was last seen
  waiting in Slurm, which gave `Resources` (Slurm's `%r`) as the reason.
  `status` groups one queue's jobs, such as
  `29 Slurm queue (recorded): 20 Resources, 9 QOSMaxJobsPerUserLimit`.
  PBS gives the scheduler's `comment`, and HTCondor the reason a job is held. SGE and LSF, idle HTCondor jobs, and attempts recorded
  before rotari read reasons, show `Slurm queue (recorded)` or
  `NAME queue (recorded)` without one.
- `awaiting dispatch` means the saved state does not establish a specific reason.

`show -j` adds when the reason was observed: the supervisor records it at
each scheduler poll, so it can be one poll old.

Each wait also has a kind, which tells whose limit holds the job:

| Kind | Meaning | Examples |
| --- | --- | --- |
| `rotari_limit` | rotari's executor or array limit is full | `slurm concurrency limit (50/50)`, Slurm `JobArrayTaskLimit` |
| `dependency` | a prerequisite has no final result yet | `dependency: train` |
| `awaiting_dispatch` | no recorded reason | |
| `scheduler_capacity` | the partition is busy | Slurm `Resources`, `Priority`; PBS `Insufficient amount of resource` |
| `scheduler_account_limit` | a per-user, QOS or association limit on the cluster | `QOSMaxJobsPerUserLimit`, `AssocGrpGRES`; PBS `... running job limit` |
| `scheduler_blocked` | cannot start until something changes | `JobHeldUser`, `ReqNodeNotAvail`, `PartitionTimeLimit`, `QOSMaxWallDurationPerJobLimit`; a held HTCondor job |
| `scheduler_other` | a reason rotari does not classify; its text is kept | `BeginTime` |
| `scheduler_queue` | queued in the scheduler with no recorded reason | SGE, LSF, HTCondor |

For example, with `--slurm-concurrency 50` and 21 jobs running, a queued
job counts toward the limit too. If `status` shows
`29 Slurm queue (recorded): 20 Resources, 9 QOSMaxJobsPerUserLimit`, all 50
slots are occupied by jobs Slurm already has: 20 wait for a busy partition
and 9 for the account's limit on the cluster, and a higher limit would only
queue more. Jobs shown as `slurm concurrency limit (50/50)` are the ones
rotari holds back for that reason. Fewer than 50 occupied slots with jobs
still pending in rotari points to `dependency:` or `awaiting dispatch`.

JSON exposes `concurrency.executors` (`limit`, 0 for no limit, `option`,
`source`) and `concurrency.arrays` per run, plus `wait_reason` and `wait`
(`kind`, `scheduler_reason`, `observed_at`) on `show` jobs and `status`
attempts.
`status` runs add `waits`: `by_kind` counts and, per executor, `occupied`
slots against `limit`. Sources are `cli`, `environment`, `explicit`, `project`, `basedir`,
`workspace` (`.rotari.toml`), `global` (user config), or `default`. Settings
are saved at launch; older runs without them say `not recorded`. Wait reasons
are inferred from recorded states only while the run is active.

### Reading run and job states

A finished run is `finished`, `failed`, or `cancelled`; a cancelled run is one
whose whole-run cancel was requested, and it keeps exit code 1.

Run lifecycle and job execution are independent. A run can be `interrupted`
while a job still reports `running (recorded)`, or while some jobs already have
terminal results. Job phases are the latest persisted observations, not live
executor probes: `running (recorded)` does not prove that the process is still
alive. `waiting (recorded)` and `suspended (recorded)` have the same limitation.
A job rotari has not dispatched yet, such as one waiting for a dependency,
shows `pending`; a job a scheduler has accepted but not started shows
`waiting (recorded)`. A job whose attempt has exited but whose run has not yet
recorded its final result, such as one waiting out its retry delay, still
shows `running`: the run may retry it. When an attempt's state is missing or cannot be
interpreted,
Rotari displays `unknown`. Completed jobs show `success`,
`failed`, `cancelled`, or `blocked`; results carried from another run are marked
`(carried)`.

While a run is active, `CLIENT` is `attached` if any live `run`, `retry`, or
`wait` session is following it. Otherwise it shows the initiating run/retry
client's recorded state, such as `detached (async)` or `detached (Ctrl-D)`;
`wait` sessions and Web or MCP readers never change that record. If the
supervisor cannot be verified, the current connection is `unknown`; where
available, the label retains the last recorded detach reason. A finalized client record shows `async (completed)` or
`sync (completed)` and retains recorded detach/cancel history; this describes
history, not a live connection. A finished run without a finalized client
record still shows `unknown`. These classifications are best-effort and do not
contact an executor or scheduler.

### Fitting a terminal

When their output is a terminal, the tables of `jobs`, `runs`, `projects`,
and `show` (a run's jobs and the queue) fit its width, which rotari takes
from the terminal or else from `COLUMNS`. A table that is too wide shrinks
these columns, in this order, each only when the earlier ones are not
enough:

1. COMMAND is truncated with `…`;
2. FINISHED shows the time of day for today and the date otherwise;
3. HOSTS is printed once above the table, such as
   `Hosts: node01 (all listed jobs with hosts)`, when every job ran on the
   same hosts or has none;
4. the job name is truncated with `…`.

Job, attempt, and run IDs are never shortened, so they can be copied; a
very narrow terminal can still show a wider table. Characters such as CJK
ones count as two columns. On a terminal, `runs` and `projects` show a
state directory under the home directory from `~`; the suggested
`rotari show -b DIR` keeps the whole path. `--wide`, output to a pipe or
file, and `jobs --format` print the full table.

### Scope and time window

The lists cover state directories known to the master registry, not every
directory on disk. `basedirs` also prints the resolved master directory.
Use `--basedir DIR` on `jobs`, `runs`, or `projects` to inspect one state
directory.

For `jobs` and `runs`, finished entries default to the last day. Unfinished
attempts of active, interrupted, or incomplete runs are always included.
Active, interrupted, and incomplete runs are included regardless of age. Their
job states are persisted observations: for example,
`running (recorded)` does not assert that an executor is still alive. Jobs
of those runs that rotari has not dispatched yet are listed as `pending`, with
`-` for the attempt ID, right after the newest row of their run.

Use the named filters to narrow `jobs` by result or execution state. For
example, `--running` shows running jobs, while `--filter-failed` shows failed
jobs; `--filter-running` and `--failed` are equivalent long and short forms.
Filters in the same group are combined with OR, while a result filter and a
state filter together narrow the listing with AND:

```sh
rotari jobs --running
rotari jobs --filter-failed --filter-running
```

To list jobs by the groups the Web UI's Recent jobs page offers, give
`--show` a comma-separated list of `running` (running, waiting, pending,
suspended), `failed` (failed, blocked, cancelled), `succeeded`, and
`other` (unknown and the rest). Unlike `--running --failed`, which narrow
together, `--show running,failed` lists both:

```sh
rotari jobs --show running,failed
```

When only failed jobs are listed (`--failed`, or `--show failed`), the
table adds `CAUSE`, the failure cause the run page gives (a saved rule's
name ends with `(rule)`), and `SINCE`: `still failing`, or `fixed in RUN`,
`failed again in RUN`, or `running again in RUN` for the newest later run
that has the job. A later run that only carried the failure on leaves it
still failing.

Use `runs` lifecycle filters to narrow the `STATUS` column. The available
choices are `running`, `interrupted`, `incomplete`, `finished`, `failed`, and
`cancelled`; `--filter-*` forms also have shorter aliases, such as
`--filter-failed` / `--failed`. Multiple lifecycle choices combine with OR.
They narrow the existing time window rather than replacing it, so use
`--since 7d` to include older finished runs:

```sh
rotari runs --running
rotari runs --filter-failed --filter-cancelled --since 7d
```

```sh
rotari jobs --since 7d
rotari runs --since 7d
rotari projects --basedir DIR
```

When `jobs` finds nothing, it names the state directories it searched and the
time window. Its default fields are the state, project, attempt ID, command,
and finish time in local time without the zone. A project or state directory
that every listed job shares is printed once above the table, and an
unfinished state is shown without `(recorded)`, such as `running`; it is still
a persisted observation. `--wide` adds the job names and elapsed times, keeps
the shared columns, the time zone, and `(recorded)`, and prints whole state
directories and commands. On a terminal, the table fits its width; see
[Fitting a terminal](#fitting-a-terminal). To choose its
displayed fields, use `--format`; see the
[CLI reference](CLI_REFERENCE.md#rotari-jobs). For scripts, `jobs --json` and
`runs --json` print the same rows as JSON arrays. Each job has its `state`,
IDs, command, submit and finish times (`submitted_at`, `finished_at`),
`elapsed_seconds` (`null` when unknown), `hosts` once the job has started, and, for a running job that has written output, `quiet_seconds`; `--json` cannot be combined with `--format`. `--format %h` adds a `HOSTS` column, the hosts of the attempt each row shows, and `--format %t` a `SUBMITTED` column. A job can wait after it is submitted, so subtracting these times does not give its run time; `elapsed_seconds` does. `started_at` is kept for existing scripts and repeats the submit time when one is recorded. Each run has its
`lifecycle`, `client_status`, exit code (`null` until the run finishes),
recorded start and finish times, the working directory (`cwd`) and `host` it
ran from, the recorded source revisions (`sources`), and the number of notes on
the run itself (`note_count`).
A failed job in `jobs --json` also has `failure_cause` (`kind` and `name`)
and `followup` (`state`: `still_failing`, `fixed`, `failed_again`,
`in_progress`, or `unknown`, with `latest_run_id` and `latest_job_id`).
A state directory whose jobs cannot be read is named in a warning and the
others are listed; `jobs` fails only when none can be read. A run whose jobs
cannot be read, or that cannot be read for a follow-up, is named the same way.
A job that a later run failed again stays `failed_again` when newer runs only
carry that failure on.

### Aggregate usage by tag

`usage` aggregates time for every started attempt, including failures and
retries. Carried results are not counted again because they have no attempt in
the new run. The default window is 30 days, measured from each attempt's
`started_at`; running attempts are measured through now and marked with `*`.
Wall time is summed from `started_at` to `finished_at` (or now). CPU
core-hours multiply elapsed seconds by the recorded CPU allocation count and
divide by 3600; this is allocated capacity, not process CPU utilization.
GPU hours multiply that elapsed time by the attempt's recorded GPU count.
Attempts without a recorded resource count still contribute wall time, but
their CPU/GPU hours remain unknown and are counted once per project/run/job.
The report's JSON also gives `cpu_unknown_wall_seconds` and
`gpu_unknown_wall_seconds`; unknown wall time is not treated as resource
hours. A recorded GPU count of zero contributes zero GPU hours; a dash means
no included attempt had a known count.

An attempt that finished without recording when, such as one Slurm killed out
of memory before its wrapper could write the end, is measured up to the end
of its run. That is the run's finish time; for an interrupted run, its
coordinator's last heartbeat, once no heartbeat has come for six minutes
(a live coordinator writes one every 30 seconds); and for a run `unlock`
released, when it was released, or that last heartbeat if earlier. So is an
attempt still marked running in a run that has ended, whose outcome is then
`unknown`: an interrupted run's jobs stop adding hours at its last
heartbeat, even before anyone unlocks it. The table notes how many attempts were measured this way, and
`--attempts` marks each `(to run end)`; JSON gives `end_estimated` per
attempt and `estimated_ends` per group. A running attempt whose start is
after this host's clock, as when its node's clock is ahead, counts no time
yet.

An attempt whose records cannot be measured, for example an unreadable
`status.json`, an invalid start time, or a finished attempt without a finish
time in a run that is still going, does not fail the report. It still counts
as an attempt, and as failed when it failed, but adds no wall time or
resource-hours: `ATTEMPTS` shows it as `3 (1 unmeasured)`, and a warning
names each such attempt and why. JSON counts them in each group's
`unmeasured` and lists them, with the reason in `unmeasured`, in
`unmeasured_attempts`.

A run that cannot be read at all, for example one whose `commands.json` an
unreleased build wrote in another format, does not fail the report either.
None of its attempts is counted, and a warning names the run, its state
directory, and why; JSON lists it in `unreadable_runs`. Duration estimates
leave it out the same way, and `rotari run --dry-run` warns about it.
Asking for that run alone with `--run-id` fails with the reason.

Group by a tag key or by the built-in `project`, `script`, `stage`, `job-name`,
`run-id`, or `job-id` field. Repeat `--by` to form compound groups; `(none)`
identifies a missing tag or field. `job-id` groups matching IDs across runs
and projects; combine it with `run-id` to keep jobs from different runs
separate. Built-in keys take precedence over a same-named tag: a tag named
`project`, `script`, `stage`, `job-name`, `run-id`, or `job-id` produces a
warning when a counted job has it, and is not listed in the JSON `tag_keys`,
which the Web UI offers as groupings. A tag key absent from the counted jobs also
produces a warning that names the built-in keys, so a mistyped `--by run` for
`--by run-id` shows up. By default, `usage` searches projects in the registered
state directories. A project argument or `--project-name` narrows it to that
project; `--basedir` selects one state directory.

`--run-id ID` narrows the report to a single run and requires a project. With
no explicit `--since`, the report covers the whole run; an explicit `--since`
still narrows it. The option does not take a `ROTARI_RUN_ID` environment
default, so running `usage` from inside a job does not silently filter it.

```sh
rotari usage --by idea
rotari usage --by idea --by stage --since 90d
rotari usage --by project --success --json
rotari usage --by script --estimate
rotari usage --by idea --since 7d --attempts
rotari usage --project-name asr --run-id RUN_ID --by run-id --by job-id --attempts
```

`FAILED` counts failed attempts, not cancelled or unknown outcomes. `--success`
includes only successful attempts. `--json` returns the same groups and total
as structured output, and splits CPU core-hours and GPU hours into succeeded,
failed, and other (cancelled, running, or unknown) attempts. It also reports
the wall time of attempts without a known count. `--attempts` lists each
group's attempts after the table: run, job, start, wall time, CPU count and
core-hours, GPU count and hours, and outcome.

`show --json` includes each started attempt's wall seconds and CPU/GPU
resource-hours and each job's totals for attempts in that run, measured the
same way: an attempt measured up to its run's end has `end_estimated`, and one
that cannot be measured has `usage_error` instead and is counted in the job's
`usage.unmeasured_attempts`.

The Web UI's [Usage page](WEB.md#what-you-can-do) shows the same report as
bars and a table, from the same JSON.

`--estimate` is valid only with `--by script`. It adds the median, range,
successful-attempt sample count, and match level for each script. Estimates
use the successful attempts of the last 90 days in the selected projects,
like every duration estimate (`run --dry-run` and the Web UI's queue), and
skip an attempt that cannot be measured; `--since` limits the usage totals
only.

The project list shows each project's last run and its result, such as
`failed 7/15` when 7 of its 15 jobs failed. Its suggested commands name the
basedir (`-b BASEDIR`) when a listed project lies outside the default state
directory. To inspect a project in another state directory, use
`rotari show -b DIR -p PROJECT`.

## Details: show

Use `show` to inspect a project's active and interrupted runs and shared next
queue, or a specific run, job, or attempt.

```sh
rotari show -p sweep # the project's open runs and next queue
rotari show RUN_ID # one run
rotari show JOB_ID # one job from the resolved run or queue
rotari show ATTEMPT_ID # one execution attempt, including its logs
```

Jobs run with [`--expect-written`](RUNNING.md#expected-outputs-in-ordinary-runs)
can show `wrote nothing matching: ...` warnings while still being successful.
`show --json` retains unmatched patterns as `missing_written` in job results,
with any listing-inspection problem in `written_error`. A carried result or
an older attempt keeps its original warnings. `show ATTEMPT_ID --artifacts`
includes these warnings beside the recorded writes, even when the listing is
now missing or unreadable.

Jobs with `require_written` declarations fail when an expected write is
missing. `show` identifies the `required output missing` patterns, and the
JSON result includes them as `required_written_missing`; the shared
`missing_written` notification field also includes required misses. `show -j`
prints such a job's `Status:` as `1 (required output missing: PATTERN)`, not
the command's own successful exit, and lists the miss as `Written files:` as
soon as the attempt is checked, while the run is still active.

A job whose scheduler submission failed has no logs; `show -j` prints the
scheduler's error as its `Status:` and as the reason each log is missing.

### Selecting the target

With no selector, `show` resolves one project from explicit options,
configuration/environment defaults, or sole-project discovery, then displays
all active and interrupted runs followed by the shared next queue. With no
open runs, it displays a nonempty queue, otherwise the latest-started run.
Options that require run results, logs, or a report look past the queue.
If more than one project remains, it exits with a hint to use
`rotari projects`; it does not silently switch to a list view.

You can also select a job by name with `rotari show JOB_NAME`. Passing
`--run-id latest` selects the latest settled run even when the project has a
non-empty queue or active runs; an unknown job ID fails instead of showing
the queue. Run-specific views, such as logs or reports, require an exact run
selector when several runs are open.

When the selected run is active or interrupted, a non-empty next queue is
shown separately after the run; `check` reports its queued count.

A run's job table and the queue table size each column to their contents.
A column that is the same for every listed job, such as the executor or the
stage, is printed once above the table, as `Executor: slurm (all listed
jobs)`, and left out when it is `-`. Dependencies are listed as written, so a
dependency on a stage or matrix names it rather than each of its jobs, and
long commands are shortened. `show -j` prints a job's full command and
expanded dependencies. On a terminal, both tables fit its width; see
[Fitting a terminal](#fitting-a-terminal). `--wide` prints every column in
full: the attempt IDs, the submit times, the expanded dependencies, the
whole commands, and the columns every job shares. Its ELAPSED column, also
printed by `show -j`, gives a finished job's run time, from when the job
started rather than when it was submitted, so a task that waited for a free
slot, such as under its array's concurrency limit, does not look slower. For a running job it
gives how long the job has run and how long ago it last wrote to its logs,
such as `12m 03s, quiet 11m 58s`, or `no output`. The ELAPSED column of
`jobs --wide` gives the same value. A running job that has been quiet much longer
than usual may be stuck. If the clock of the file server holding the state
directory is off, the quiet time is corrected for it. Logs that an executor keeps on another host are not
seen.

### Filtering jobs and inspecting failures

```sh
rotari show -p sweep --failed
rotari show -p sweep --stage train
rotari show -p sweep --matrix train
```

`--matrix` names the matrix by its base job name. `--filter-tag KEY=VALUE`
selects jobs with that [tag](RUNNING.md#tags). `--filter-label RE` selects
jobs whose [label](RUNNING.md#array-and-matrix-jobs) matches RE, such as
`rotari show -p sweep --failed --filter-label 'seed=3'`. For other result selections
and per-job conditions, see the [CLI reference](CLI_REFERENCE.md#rotari-show).

For a run with failed jobs, `show` prints a `Failure summary:` line before
the job table, with the `rotari lineage` command that prints only the run's
summary and failure causes. It also ends its job table with
`Failures by cause:`, one entry per cause with the number of jobs, their exit
codes, the jobs (array tasks as `train[3,7,11]`, at most ten), an example
line, the command that shows the first job, and the diagnosis rule's
suggestion:

```text
Failures by cause:
  42 CUDA/GPU memory exhausted (exit 1): sweep[7,14,21,28,35,42,49,56,63,70] +32 more
    e.g. torch.OutOfMemoryError: CUDA out of memory (task 7)
    show: rotari show -j att_20261002-124301-d7741cfe-32ab8e9d1-7-0
    fix: Reduce batch size or model memory use, select a GPU with more free memory, and check for other processes using the GPU.
  1 timeout (exit 124): slow
    e.g. timed out after 5s
```

If at least two jobs in the same run failed at startup without logs on the
same single Slurm node, the failure groups suggest comparing with another
node. This is a clue, not a diagnosis of faulty hardware. Only the final
failure of each executed job in the view counts, not retries or results
carried from another run. The hint does not change retry selection. When
one of those jobs has its own executor options, which a retry's
`--executor-option` does not reach, it says to add `--exclude=NODE` to the
jobs' executor options instead.

Each job is classified on its own result: a block by a failed dependency, a
cancellation, a node that could not read the job's working directory or a
`--require-readable` path (`unreadable_path`), a missing required output, or
a `--timeout` that rotari enforced comes first, then the job's
latest saved rule diagnosis, and otherwise its failure kind (`oom`, `signal`, or
`error`; see `--filter-failure-kind`). The `unreadable_path` group lists its
hosts and suggests avoiding them on Slurm with
`--executor-option=--exclude=NODE` on retry, or with `--exclude=NODE` in the
executor options of jobs that have their own, which a retry's
`--executor-option` does not reach. NODE is the node's name as Slurm knows
it, which the job recorded from `SLURMD_NODENAME`, since `sbatch --exclude`
rejects a fully qualified hostname such as `gpu12.cluster.example`; the
group still lists the hostnames. `--filter-host` matches either name: the
hostname a job recorded or, for a job on one Slurm node, the node's Slurm
name. Results recorded before rotari kept the node's name use the
hostname. See
[Checking paths on the node before a job starts](RUNNING.md#checking-paths-on-the-node-before-a-job-starts).
A scheduler's time limit or a job's own
exit 124, as from GNU `timeout`, is not rotari's timeout, so it appears under its
diagnosis, such as `Slurm time limit exceeded`, or its other failure kinds, and
`--filter-failure-kind timeout` selects them too. The most frequent cause is
listed first. The example
line is the matched rule's line, else a single-node startup failure summary
when available, else the error rotari recorded, such as
`timed out after 5s`, else the job's last output line, so a script that only
exits nonzero still shows how its output ended:
```text
  3 error (exit 1): train[2,5,9]
    e.g. loss became NaN at step 1200
```

For a failed Slurm attempt, rotari also records a bounded completion-time
`sacct` lookup when the wrapper exits 137 or accounting reports
`OUT_OF_MEMORY`. A confirmed allocation or step state diagnoses the failure
even without logs; exit 137 or a high `MaxRSS` alone does not. The diagnosis
shows the state and available `MaxRSS` and `ReqMem`. It prints `MaxRSS > ReqMem`
only when both values are supported and `ReqMem` is per node; otherwise it
shows them without claiming a comparison. `MaxRSS` is a peak for the largest
task, not total memory across the allocation. Viewing an old run does not
query Slurm.

With result
selections or filters, only the listed jobs are grouped. `show --run-id RUN_ID
--json` carries the same groups, with every job ID, as `failures`; so do
`lineage RUN_ID --json` and the Web UI's run summary.

`--filter-failure-cause CAUSE` selects one group's jobs by the same
classification, in `show`, `copy`, `run`, and `retry`. CAUSE is the cause as
printed, such as `timeout` or `'CUDA/GPU memory exhausted'`, or the rule's
slug ID such as `cuda-gpu-memory-exhausted`. A CAUSE that selects no job
makes `copy`, `run`, and `retry` fail, listing the causes the jobs have
([Choosing which jobs rerun](RECOVERING.md#choosing-which-jobs-rerun)). For
the project's last finished run, each group also prints a `retry:` command
that previews rerunning only its jobs:

```sh
rotari show --filter-failure-cause timeout
rotari retry --filter-failure-cause cuda-gpu-memory-exhausted --dry-run
```

`--filter-failure-kind` and `--filter-diagnosis` match any of a job's
failure kinds or current-rule diagnoses instead, so they can also select
jobs of another group: a job that the kernel killed for memory is grouped
by its `Host memory exhausted` diagnosis but has the failure kinds `oom` and
`signal`. A memory diagnosis, host or GPU, gives its job the failure kind
`oom` even when only the log showed it.

`--filter-host`, the `--filter-started-*` and `--filter-finished-*` options,
`--filter-longer-than`, `--filter-shorter-than`, and `--filter-diagnosis`
read each job's attempt files. A job that has no such record, such as a log
that was never written, simply does not match. If a file exists but cannot
be read or is damaged, the command fails and names the file rather than
leaving the job out, so `run` and `retry` never decide what to run without
it. Repair or remove the file, or add a result filter such as `--failed`
that excludes the job first.

The Web run page lists the same groups in its `Failure causes` section,
above the job timeline: each cause's count, exit codes, example line, and
suggestion, with its jobs, which scroll to their rows in the jobs table. A
cause's `Select` button checks exactly its jobs, so the table's `Create
queue`, `Append to queue`, and `Report` act on them. On the project's latest
run once it has finished, each cause also shows the command that previews a
retry of only its jobs.

`rotari lineage RUN_ID` also prints `Failures by node:`, how the run's jobs
ended on each host where any failed, so a node that fails every job it gets,
such as one that cannot see a file system, stands out even when its jobs
fail for different causes:

```text
Failures by node:
  gpu12: 16 failed (16 within 60s), 0 succeeded
    fix: Possible node issue: 16 jobs failed within 60s on gpu12, where no job succeeded or ran longer, while jobs on other hosts did. Consider excluding it on retry with --executor-option=--exclude=gpu12.
    retry: rotari retry --project-name 'sweep' --filter-host 'gpu12' --executor-option='--exclude=gpu12' --dry-run
    probe: rotari probe-hosts --executor 'slurm' --hosts 'gpu12' --require-gpus '1' --require-writable '/work/sweep' --require-readable '/work/sweep' --require-readable '/shared/data'
  gpu07: 1 failed (0 within 60s), 30 succeeded
```

Each executed job counts once, on the single host of the attempt that
produced its result, timed from its wrapper's start, or by Slurm's elapsed
time when the wrapper never started; carried results and cancelled jobs do
not count. A Slurm node is named by its Slurm name (`SLURMD_NODENAME`),
which `--exclude`, `--nodelist`, and `sinfo` use, rather than its hostname,
which may be a fully qualified name such as `gpu12.cluster.example`; so a
job whose wrapper never started, known only from Slurm's accounting, counts
on the same node as the rest, and so does one whose wrapper predates that
record of the node's name and wrote only its hostname, named by the node
Slurm's accounting gives it. A host gets the suggestion when at least two jobs failed there
within 60 seconds and none succeeded or ran longer, while jobs on other
hosts did; a run whose jobs all ran on one host has nothing to compare. A
failure with the same cause and exit code as one on a host where jobs did
succeed or run longer is taken for the job's own, such as a bug in its
script, and does not count towards the two. Neither does a `--require-gpus`
or `--require-free` requirement that no node could meet: GPUs beyond the job's
allocation, or space on a shared file system. The same cause on several hosts
where nothing worked, as when they lose the same file system, still points
at each of them, and so does a Slurm job that failed at startup without
logs. For
Slurm jobs the suggestion names `--exclude` with the node's Slurm name, as
for the `unreadable_path` group above, and for other executors it asks you
to check the host.

While the run is still going, the suggestion is followed by a `resubmit:`
command that submits the host's failed jobs again away from it (it asks for
confirmation, or takes `--yes`); see
[Resubmit jobs of the active run](RECOVERING.md#resubmit-jobs-of-the-active-run).
Once the run has finished as the project's last run, a `retry:` command
previews rerunning them. A run's `--executor-option` does not reach jobs
with their own executor options, so for those no `retry:` is printed and the
suggestion says to add `--exclude` to the jobs' options instead. `rotari
change --executor-option` replaces a job's options, so give their existing
options along with it.
`lineage RUN_ID --json` carries the same counts as `nodes`, and the Web run
page shows each suggestion under `Failure causes`.

### Hosts across runs: `host-report`

`lineage` looks at one run. `rotari host-report` gathers the same evidence
across every run in a window, in every known state directory (or one with
`--basedir`, or one project given as `PROJECT`), so a node that fails jobs
in several projects stands out even where no monitoring service is open to
users:

```text
$ rotari host-report --since 7d
Hosts where jobs ran within 7d (42 runs in 3 state directories).
This is what the jobs saw on each host when they ran there, not the host's current state.

gpu12: 9 failed (8 within 60s), 0 succeeded; last seen 2026-12-23 09:50, last failed 2026-12-23 09:50
  causes: Required path not readable on the node ×6 (last 2026-12-23 09:50), CUDA/GPU unavailable ×3 (last 2026-12-21 14:05)
  newest failures:
    2026-12-23 09:50 asr run 20261223-093012-1a2b3c4d job train (0007): Required path not readable on the node; at failure: load 182.4 (32 CPUs), memory 3.1 of 251.0 GiB available; possible node issue
    2026-12-23 09:49 asr run 20261223-093012-1a2b3c4d job train (0006): Required path not readable on the node; possible node issue
    2026-12-22 18:12 tts run 20261222-180501-9f8e7d6c job align (0002): Required path not readable on the node
  possible node issue in 2 runs, newest asr run 20261223-093012-1a2b3c4d; no job succeeded here since
  exclude on Slurm: --exclude=gpu12
  probe: rotari probe-hosts --executor 'slurm' --hosts 'gpu12' --require-gpus '1' --require-writable '/work/asr' --require-readable '/work/asr' --require-readable '/shared/asr'
  probe in 2 attempts, newest 2026-12-22 08:00: driver 550.54.15, CUDA 12.4, memory 503 GiB, /tmp 12 GiB free

gpu07: 1 failed (0 within 60s), 30 succeeded; last seen 2026-12-23 10:02, last failed 2026-12-20 11:30
  causes: Python exception ×1 (last 2026-12-20 11:30)
  newest failures:
    2026-12-20 11:30 tts run 20261220-110000-5a6b7c8d job decode (0001): Python exception
```

Every attempt a run executed counts once, on its single host, when it
finished within `--since` (default 7d) or is still running; an older
attempt counts with its own result, so a job that failed on one host and
then succeeded on another counts on both. Carried results, cancelled or
resubmitted attempts, attempts whose outcome is unknown, and attempts on
several hosts or with no recorded host do not count, as in Failures by node.
Hosts are named as in Failures by node: a Slurm node by its Slurm name,
followed by the hostname its jobs recorded when that differs, as in
`gpu12 (gpu12.cluster.example):` (`hostnames` in JSON). An older attempt that
recorded only the hostname counts on the node other attempts in the window
recorded with it.
Causes are named as `lineage` names them, each with when its newest
failure was; the three newest failures follow, each with its project, run,
and job, so you can tell an old problem from today's. A failure in a run
that flagged the host (below) is marked `possible node issue`. `at failure:`
is the host's [load and memory](#logs) as that attempt finished, not
now (`node_at_finish` in JSON); it is left out where the attempt did not
record it, and decides no cause or flag.

A host is flagged as a possible node issue only where a run's Failures by
node suggested it; the report lists those runs, newest first, and the
newest one's Slurm `--exclude` option. When a job succeeded on the host
after its last failure in those runs, the node may have recovered: the line
says `a job succeeded here since` and suggests no `--exclude`
(`succeeded_after_flag` in JSON). A `rotari probe` that passes is not such a
job: it clears the flag only when the flagged jobs were stopped by their own
probe, or because a path could not be read, and probes have since met
everything so found not met. When the jobs
failed for any other reason, or the probe did not check all of it, the flag
stays and the line says so, with the probe's time
(`probe_passed_after_flag`). Flagged hosts with no success since come
first, then every other host by the most quick failures, then the most
failures; on a terminal, a flagged host with no success since is red. The
text lists 20 hosts, `--all` lists every one.

When an attempt on the host saved a [`rotari probe`](RUNNING.md#saved-probe-reports)
report, the newest one gives the host's driver, the CUDA version it
supports, its memory, and free space on its local file systems, with the
report's time. What a probe saw of the job's own allocation (the usable
GPUs, the cgroup memory limit, the CPUs) depends on what the job asked for,
so it is never shown as the host's; the report counts only the attempts
that saw fewer usable GPUs than they were allocated, which points at the
node, whether or not they then failed (one stopped by `--require-gpus` is
also among the host's failures). When a probe had requirements, a
`probe checks` line gives those of the newest such probe, the ones not met
first with what it found, such as `NOT MET writable /data: write timed out`
(`probe.checked` in JSON). They are what that probe asked for: one that
passed with `--require-gpus 1` says nothing of the node's other GPUs. Shared
file systems such as NFS look the same from every node and are
left out. Jobs run a probe only when asked (`--require-gpus`,
`--require-free`, or `rotari probe` in the command), so many hosts have no
probe line; [`rotari probe-hosts`](RUNNING.md#probing-hosts-probe-hosts)
probes the nodes of a partition or list on purpose.

To see a host's state now, run its `probe:` line, which stands beside a
flagged host here and beside a suggested one in `lineage`. It submits one
[`rotari probe-hosts`](RUNNING.md#probing-hosts-probe-hosts) job to that
node, checking what the jobs that failed there needed: one usable GPU when
they had GPUs, and that the directories they ran in (at most three) can be
written. When a job with a GPU failed for a fault of the GPU or its driver,
it also checks that CUDA starts there (`--require-cuda-init`). When a job
was stopped because a path could not be read there (`unreadable_path`), it
checks its working directory and its `--require-readable` paths. It also
checks again what an earlier probe there found not met, such as a Lustre
directory whose write timed out, until a probe meets it. What other nodes
share, such as too little space on a shared file system, is left out. The
`not checked:` line under it names why the jobs failed where the probe does
not look at that, such as `Command or executable not found`: when the probe
passes, that may still be wrong there. Edit it to check more, or to add
options your cluster needs, such as `--executor-option=--account=NAME`;
`--dry-run` shows what it would submit. Afterwards the host's `probe checks`
line gives what it found. A probe that passes says only that its checks
passed: one good GPU does not clear the node's others, and nothing is
excluded or cleared for you. In `--json` every host has it, flagged or not,
as `probe_target`, with the ready `command`, the causes it does not check
(`not_checked`), and the state directory that records the probe
(`base_dir`): that of the newest run that flagged the host, else of the run
that last failed there, else of the run that last ran there. The `command`
is there only for Slurm nodes whose Slurm name your jobs recorded. Any other
host is marked `host_unconfirmed`, since its `executor`, the one its jobs ran
with, may know the host by another name than the hostname they recorded;
**Probe now** in the [Web UI](WEB.md) can still try it.

What ended a job can hide such a fault: a script that finds no GPU may go on
and fail for want of a command. So for a flagged host, rotari also reads the
end of the logs of up to ten of the quick failures that had a GPU, and gives
the first line that shows a fault, as `GPU fault in the log of job`, here
and in `lineage` (`gpu_fault` in `--json`). The cause recorded for the job,
and what flags a host, stay as they are. A probe that then finds CUDA
starting does not clear the flag, since it was given one GPU of the node.

Everything here was observed by your own jobs, on the hosts they ran on, at
the times they ran; a host your jobs never reached does not appear, and a
host's line says nothing of its state now. `--json` gives every host with
the same fields (`hosts`, each with `causes` and their `last` failure,
`recent_failures`, the 20 newest, each with `node_issue` and
`node_at_finish`,
`failure_marks`, the times of the newest 1000, `success_marks`, the times
of the newest 1000 successes, `flags`, `exclude_option`, `probe`, and
`probe_target`)
and the `problems`: a state directory, project, or run that cannot
be read is a warning and is left out, and the rest is still counted.
Agents get the same from the MCP tool `rotari_host_report`, scripts from
the Python client's `host_report()`, and the Web UI's
[Host report page](WEB.md#what-you-can-do) shows it as a table, linked from a
run page's node lines and a job's hosts.

### Logs

Showing one job or attempt includes its logs. To view logs for several jobs,
select a stream, or explicitly follow output:

```sh
rotari show -p sweep --logs # logs for every job in the selected run
rotari show -p sweep --failed-logs --stream stderr # failed jobs' separate stderr
rotari show -p sweep --job-id JOB_ID --stream stdout --follow
rotari show -p sweep --logs --tail 1 # each job's last line, such as a final metric
```

`show --logs --failed` (or `--logs --filter-failed`) selects the same
failed jobs as `--failed-logs`, including output carried from an older run.
Jobs are listed in the order the run defines them, so the members of a matrix
and the tasks of an array stay together. `--tail N` prints only the last N
lines of each log, here or for one job, which collects a sweep's final results
without searching the logs.

When a Slurm job fails before its wrapper records a result, `show` can
summarize the node and execution time even if both logs are empty:

```text
Slurm: Failed at startup (1s), no logs, node ks602; sacct State=FAILED ExitCode=1:0. The wrapper may have failed before writing logs; a node issue is possible.
Possible node issue: 2 jobs failed at startup without logs on ks602. Consider excluding it on retry with --executor-option=--exclude=ks602.
```

The first line uses the allocation's `NodeList` and `ElapsedRaw` saved
from `sacct`, not the time since submission. `FAILED`, `NODE_FAIL` and
`BOOT_FAIL` within five seconds count as startup failures. The second line
appears for two or more such failures on one node in the same run, excluding
carried results. This is a suggestion, not an automatic exclusion. If a job
has its own executor options, add `--exclude` to those options instead:
[job options replace run options](EXECUTORS.md). Older runs without
these records do not acquire them when viewed.

If a failed Slurm job has no output in the selected logs, `show` gives its
Slurm job or array task ID, the last recorded `squeue` and `sacct` observations
when available, and two commands to run on the cluster. If accounting
details were not saved, check `sacct`. If Slurm still holds the job, `scontrol show
job ID` lists the actual `StdOut` and `StdErr` paths, including overrides.
By default rotari directs `sbatch` to the attempt logs, not to a separate
`slurm-ID.out`. For native arrays, `sbatch` output defaults to `/dev/null`
and the wrapper writes each task's logs. The hint itself makes no scheduler
queries.

When a run is active and output is a terminal, `show JOB_ID` and
`show ATTEMPT_ID` follow the selected attempt's log automatically. The default
merged log mode follows the combined `output` file, where stdout and stderr
cannot be distinguished. `--log-mode separate` stores them independently, and
`--stream` chooses which one to follow. Output buffered by the job itself
appears only after that program flushes it.

To read a job or attempt's details without its output, use `--no-logs`:

```sh
rotari show JOB_ID --no-logs
rotari show ATTEMPT_ID --no-logs
```

This keeps the status, timestamps, command, notes, and artifact listing, but
omits all log streams and disables automatic following even on a terminal.
It requires one job or attempt (an array task or matrix member is also one
job), not a project, run, or whole array. It cannot be combined with `--logs`,
`--failed-logs`, `--follow`, `--stream`, `--tail`, `--json`, `--report`,
`--artifacts`, or `--wide`. Queued jobs still show their definition.

To get a job or attempt's log and nothing else, for a pipe or a file, use
`--log-only`:

```sh
rotari show JOB_ID --log-only | grep loss
rotari show --job-name train --log-only --tail 100
rotari show ATTEMPT_ID --log-only > attempt.log
```

The log is printed unchanged, and is that of the latest run even if the job is
queued again. Stdout and stderr stored separately follow one another; choose one
with `--stream`, which is an error for a merged log, as the two cannot be told
apart there. A job without a log is an error that says why, on stderr. It never
follows a running job: it prints the log so far. Like `--no-logs`, it takes one
job, not a whole array.

When output is a terminal, log views (including `--job-id/-j`) longer than 24
lines open in `$PAGER` (or `less -R` by default). Use `--no-pager` to print
directly; piped and redirected output is always printed directly.

An older `ATTEMPT_ID` shows that attempt's own status, timestamps, and logs.
Logs are merged by default; use `add --log-mode separate` when adding a job to
preserve stdout and stderr independently. Repeat `add --output FILE` and
`add --error FILE` to add external destinations independently. If `--error` is
omitted, stderr follows the `--output` destinations too. Destinations append
by default; `--open-mode truncate` truncates them before execution.
An older attempt's `Hosts:` line comes from that attempt's own status file.
The run's saved diagnoses belong to the latest attempt, so they are not
shown for an older one.

`show JOB` lists every attempt of the job in the run, oldest first, with the
hosts and the start and finish times its own status file records, and its
status, with the exit code and failure kinds of a failed attempt:

```text
Attempts:
  #  ATTEMPT                     HOSTS  STARTED              FINISHED             STATUS
  1  att_..._a19ca805c-0         gpu12  2026-12-09 10:00:05  2026-12-09 10:10:00  failed (exit 3, error)
  2  att_..._a19ca805c-1 (latest) gpu07  2026-12-09 10:11:04  2026-12-09 10:20:31  success
```

So a retry that moved a task off a bad node leaves that node in view. An
attempt that never started has `-` for its hosts; so has the start of an
attempt recorded before rotari kept the start in a finished attempt's
status file. Once an attempt has recorded its [GPU count](RUNNING.md#gpu-counts),
the table gains a GPUS column, such as `2 (slurm)`, and `GPUs:` gives the
shown attempt's count. `show --json` gives the same rows as `attempts` (with
`attempt_number`, `hosts`, `gpus`, `gpus_source`, `started_at`,
`finished_at`, and the attempt's [`source`](#which-code-a-run-executed)),
and `/api/run` gives them newest first.

A failed attempt also shows how busy its node was, from the node's own
`/proc` as the job's wrapper started and as it recorded the failure:

```text
Node at start: load 175.0 (32 CPUs), memory 190.2 of 251.6 GiB available
Node at failure: load 182.4 (32 CPUs), memory 3.1 of 251.6 GiB available
```

A load (the one-minute average) far above the CPU count, or little memory
left, can point to other users' work or a stuck file system: on Linux the
load also counts processes waiting on I/O, and it includes the job's own. It
is something to weigh, not a cause: rotari decides no failure cause, node
suggestion, or `--exclude` by it. The second line is measured after the
command has exited, so memory that ran out may look free again; an attempt
killed with its wrapper, or lost with its node, has only the first. In a
container the values may be the container's. macOS has neither. For a host
with a possible node issue, `lineage` prints the values at its busiest quick
failure. `show --json` and `/api/run` give them for every attempt, failed or
not, as `node_at_start` and `node_at_finish`.

When the shown attempt ran [`rotari probe`](RUNNING.md#saved-probe-reports),
`show JOB` adds a `Probe:` line with its verdict and a line for each report:

```text
Probe: FAIL gpus >= 1: 0 usable
  2026-12-22 14:00:03 on gpu12, 0 GPUs usable (driver CUDA 12.5), FAIL gpus >= 1: 0 usable
```

The verdict is `ok` when every report met its requirements, or `FAIL` with
the unmet requirements of the latest report that had any. Each attempt row
of `show --json` and `/api/run` carries `probes` (each with `name` and
either the `report`, as `rotari probe --json` prints it, or an `error`),
`probe_verdict`, and `probes_error` when the reports cannot be listed.
The job report of `show --report`, which the agent MCP's
`rotari_get_job_info` returns, lists them as a `- Probe:` line followed by
one line per report.

### JSON and reports

Use `--json` for structured data, or `--report` for a Markdown report:

```sh
rotari show -p sweep --json
rotari show -p sweep --run-id latest --job-id JOB_ID --json
rotari show ATTEMPT_ID --report
rotari show RUN_ID --report
```

For a concurrent-format project with active or interrupted runs,
`show -p PROJECT --json` returns a versioned envelope with `schema_version`,
`base_dir`, `project_name`, a `runs` array, and one shared `next_queue`.
Each run row also has `schema_version`; the queue is not repeated in each
row. Selecting an exact run keeps the singular run JSON shape. With no open
runs, the project view selects the queue or latest-started run as above.

The run/job JSON view includes the resolved run and project, a `jobs` array
with each job's definition, a `finished` flag, and a `result` when available.
For a running job, `finished` is false and no `result` is present. With an
attempt ID, the job JSON also has `attempt_id` and resolves that attempt as
the human view does, so `show ATTEMPT_ID --json` gives an attempt's project,
run, job, and result without its logs. With
`--failed`, the run JSON keeps only the failed jobs' summary results and
failure groups (the `commands` snapshot stays whole), and the job and array
JSON keeps only the failed jobs, as the job table does. When a next queue is
shown, `commands` remains the run snapshot and `next_queue` contains the
queued work.

A run report is the run's record, for people as well as agents. It starts
with the run's source revisions and its notes, then a table with one row per
job: its name, the environment values that differ between the jobs (matrix
values among them), its status and exit code, and the last line of its log,
which for a failed job is often its error. A log line is not reliably a
result, and rotari does not read configuration files, so the results of a run
and differences the table cannot show, such as an edited YAML file, belong in
a note; a note may hold Markdown, including a table of results. Each job's section follows, with its notes, command, diagnosis, and,
for a job that failed or may not have finished, a log excerpt. In the Web UI,
the `Report` button shows the report rendered; `Show Markdown` shows its
source, and Copy copies the Markdown.

A report's log section shows, for a job whose saved diagnosis cites a line
found in its log, the lines around that evidence and the last 20 lines, with
the skipped lines marked as `[... N lines omitted ...]`. Otherwise it shows
the last 100 lines. Either way it keeps at most 12000 characters.

### Artifacts

What a job writes, and how to list, preview, and open it, including the
run's **Files** view, launching TensorBoard or Jupyter Lab, and the Table
viewer, is described in [Web UI: Artifacts](WEB.md#artifacts).

### Interrupted runs

If the coordinator stops before finalizing its run, `show` reports the
interruption and prints recovery commands with the run ID filled in:

```sh
rotari show -p sweep
```

To keep the same run, start with `rotari continue -r RUN_ID --dry-run`.
If the preview allows it, use `rotari continue -r RUN_ID` to
[continue the run](RECOVERING.md#continue-an-interrupted-run).

To release it instead, first confirm that the coordinator and all job
attempts have stopped, then run `rotari unlock -r RUN_ID`. If rotari
cannot verify termination, use
`rotari unlock --assume-stopped -r RUN_ID` only after that independent check. A run's age or an
empty `squeue` alone is not confirmation. The flag cannot override verified
live work. The run took its jobs from the queue when it
started, so the queue does not bring them back; rerun the ones that failed or
did not finish from the run itself, as `unlock` suggests:

```sh
rotari retry -p sweep --run-id RUN_ID
```

Without an explicit run ID, `unlock` is also safe to call when the project
does not exist or has no lock/interrupted run: it succeeds without changing
state. With `--run-id`, a missing or mismatched run remains an error.

Use `retry` or result filters when the interrupted run contains completed jobs.
`rotari reset` clears only the queue for the next run, even while a run is
active or interrupted; it does not recover the run. If the project does not
exist yet, `reset` initializes an empty project, so it can safely start a
batch-building script; it warns when you named a project other than the
configured one. `unlock --dry-run --json` assesses coordinator and managed-execution evidence
before either finalization or release. Active evidence always blocks; unknown
evidence requires `--assume-stopped` after independent confirmation. Use
`unlock` only after confirming unknown or unchecked interrupted work has
stopped.

## Run lineage

Use `lineage` as the run history and comparison view. With no run IDs, it
shows the whole sequence oldest first:

```sh
rotari lineage -p sweep
rotari lineage -p sweep --json
```

With one run ID it shows that run's summary. With two run IDs it compares
them. With three or more run IDs it shows a job-by-run result grid:

```sh
rotari lineage -p sweep RUN_ID
rotari lineage -p sweep RUN_A RUN_B
rotari lineage -p sweep --json RUN_A RUN_B
rotari lineage -p sweep RUN_A RUN_B RUN_C
```

`lineage` summarizes jobs that were fixed, are still failing, or newly fail,
with each run's failure cause as `show` groups it (the `CAUSE` column, and
`from_cause`, `to_cause`, and `cause_changed` in JSON), so a job that still
fails for a different reason stands out; jobs
added or removed; jobs whose command, executor, executor options, environment,
working directory, stage, or dependencies changed; and jobs whose result was
carried forward instead of re-executed, marked `(carried)` in the `RESULT`
column. The tasks of an array that read the same share one row, such as
`train[1,2,4]`, and so do the tasks listed under a shared definition change.
Jobs whose result and definition did not change are hidden, and the line that
counts them names them.
Jobs are matched by origin when the
origin points to the compared run; otherwise named jobs are matched by name.
The one-run summary also counts failed jobs by diagnosis, groups them by
cause as `show` does, counts them by node with a suggestion for a node where
jobs fail at once (`Failures by node:`, see
[Filtering jobs and inspecting failures](#filtering-jobs-and-inspecting-failures)),
and reports their source-run origins, including `new` for jobs without an
origin.
In text output, each run's summary and causes come before its complete notes.
For a comparison, both note blocks follow the summary, job table, hidden-job
count and definition changes, so long notes do not hide the results.

### Following a run's jobs to their latest results

Each retry starts a new run, so a run ID kept in an outside record goes
stale once its failed jobs are retried. `--latest` follows the jobs of one
run through the project's later runs and shows each job's newest run, its
job ID there, and its status:

```sh
rotari lineage -p sweep --latest RUN_ID
rotari lineage -p sweep --latest RUN_ID --json
```

```text
Project: sweep
Run: 20261219-064151-08ba785b
Latest run: 20261219-064344-3f4d84e9 (finished)
Later runs: 20261219-064151-7769f8a1, 20261219-064344-3f4d84e9
Latest results: jobs 3, succeeded 3, failed 0, blocked 0, unfinished 0
JOB  STATUS             LATEST RUN                LATEST JOB ID  MATCHED BY
lr1  success (carried)  20261219-064151-7769f8a1  2760d6ecb      origin
lr2  success            20261219-064151-7769f8a1  7a6d76ad9      origin
lr3  success            20261219-064344-3f4d84e9  38cffa78b      name
```

A later job continues an earlier one through its recorded origin: retries
and copies record one, and `run` records one for a job whose definition
matches the latest settled run. A later job that no origin ties to the
run's jobs continues the job with the same name, so a job added again
under its name and run separately, or rerun from an older run, is
followed too; `MATCHED BY` shows which applied. A name that two of the jobs share is not followed,
and an unrelated later job that reuses a name is taken as its
continuation, so give experiments distinct names. `(carried)` marks a
result the newest run carried rather than executed. In JSON,
`latest_run_lifecycle` tells whether the newest run is still running or
was interrupted.

### Notes on runs

<iframe src="https://www.youtube-nocookie.com/embed/spA3-LQAJXk" title="What did your AI coding agent run, and why?" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

A note says why a run was made or what its results showed, for whoever reads
the runs later, person or agent. Give the reason when the run starts, and
add conclusions after:

```sh
rotari run -p sweep --note "lr 0.1 with one epoch of warmup"
rotari notes add --page RUN_ID "warmup makes lr 0.1 trainable; best is bs 48"
rotari notes add --page ATTEMPT_ID "NaN at step 12: the learning rate, not a bug"
```

`retry --note` works as `run --note` does, and a `--dry-run` preview shows
the note without recording it. A note on an attempt belongs to that job.
Notes never change a run's results. `show` for a
run lists its notes, `show -j` the job's, and `lineage RUN_ID` and
`lineage RUN_A RUN_B` each run's. On the Web run page, the `Report` button
shows the run's notes, rendered as Markdown, in the run report (see "JSON and
reports" above), the run's own notes appear at the top of the page, and a
job with notes has a `Notes` button in its row showing their number; that
button renders the job's notes as Markdown too. Raw HTML is escaped and links
are limited to HTTP(S). A job without notes has a disabled `Notes` button.
The run history,
`lineage -p PROJECT`, shows
each run's first note in its `NOTE` column, and in its `CODE` column whether
the code changed since the run before (see below).

### Notes on any page

A note can be on every page of the Web UI, not only a run's. `--page` takes a
run ID, an attempt ID, or a page: `/` for the state directory's All projects
page, `project/NAME`, or `project/NAME/run/RUN_ID`. Without it, a note goes on
the page of the project given with `-p`, or on `/`.

```sh
rotari notes add -p sweep --title "LR sweep" "$(cat results.md)"
rotari notes list                      # every page's, with their IDs
rotari notes append ID "bs 64 is no better"
rotari notes update ID "$(cat results.md)"
rotari notes show ID --revision 1      # what it said at first
rotari notes remove ID
```

`update`, `append`, `show`, and `remove` find the note by its ID on whichever
page of the state directory has it. Updating a note keeps what it said before
as an earlier revision; removing one takes it off its page for good, though
the text stays in the file it was kept in. A run's notes are in the run's
directory and go with it; all others are in the state directory's
`notes.jsonl`. A note's text holds up to 4000 characters of Markdown.

#### Documents and links

For more than that, copy a document into the note with `--from`: a file, or a
directory of pages that link to each other. The text may then be left out, or
say in a line what the document shows.

```sh
rotari notes add --page RUN_ID --title "Report" --from report.html
rotari notes add -p sweep --title "LR sweep" --from results/ "0.1 wins"
rotari notes update ID --from results/       # a new revision
rotari notes add -p sweep --url https://wandb.ai/me/sweep
```

A directory opens at its `index.html` or `index.md`. Pages name each other and
their images by relative paths. The output of MkDocs, Sphinx, Quarto, and
`jupyter nbconvert --to html` works as it is. A single file can also be a PDF,
an image, a CSV or TSV table, or text.

The note keeps a copy, so it still shows what you concluded after the files
change or go, and each revision keeps its own. A document has at most 2000
files and 50 MiB. Link to larger data, or leave it as an
[artifact](WEB.md#artifacts). Hidden files are left out, and a symbolic link in
the directory is an error. `rotari notes show ID` prints the directory the copy
is in.

`add` and `update` warn of what will not show: a file that a page names and the
document lacks, and anything a page loads from the network, which
[the Web UI does not let it](WEB.md#documents-in-notes). For Plotly, for
example, write the figure with `include_plotlyjs=True`, not `"cdn"`.

`--url` links the note to a page elsewhere instead.

#### Apps

When a page must compute something while you look at it, such as a filter over
many results, let the note hold an app: a program in any language that serves
pages over HTTP. Give the directory it runs in, and its command after `--`:

```sh
rotari notes add -p sweep --title "Explorer" --app explorer/ -- python3 app.py
rotari notes add -p sweep --title "Dashboard" --app . "Needs the env" -- \
  sh -c '.venv/bin/streamlit run app.py --server.address 127.0.0.1 \
    --server.port "$ROTARI_LAUNCHER_PORT" --server.headless true'
```

The program must listen on `127.0.0.1` at the port in the environment variable
`ROTARI_LAUNCHER_PORT`, answer at `/`, and link to its own pages by relative
addresses (`data?x=1`, not `/data?x=1`), since the Web UI shows it under a path of
its own, which `ROTARI_LAUNCHER_BASE_PATH` holds. A minimal one:

```python
import http.server, os


class Page(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.end_headers()
        self.wfile.write(b"<h1>Results</h1>")


port = int(os.environ["ROTARI_LAUNCHER_PORT"])
http.server.HTTPServer(("127.0.0.1", port), Page).serve_forever()
```

Nothing starts when the note is added. [In the Web UI](WEB.md#apps-in-notes) a
person sees the command and presses **Start app**. The command is run as given,
with the `PATH` of `rotari web`; to use variables or several commands, give
`sh -c '...'`. The files are not copied, so the app shows what is in the
directory when it runs; for a page that must not change, use `--from`. `add`
warns when the Web UI would refuse to start it.

In the Web UI, **Notes** in the top bar counts the notes on the page you are
on and opens them, to read, add, edit, or remove, with their earlier
revisions and a search of the notes on other pages. See
[Notes and stickies](WEB.md#notes-and-stickies) for when to use which.

### Which code a run executed

Before a run starts its jobs, it records the version-control revision of each
repository its executed jobs run from, in the run's `sources.json`. For git it
records `HEAD`, whether tracked files had uncommitted changes, and how many
paths were untracked (neither tracked nor ignored; an untracked directory
counts as one path). For jj,
colocated with git or not, it first snapshots the working copy (one jj
operation), so the recorded commit ID covers edits nobody committed and new
files that are not ignored; it also
records the change ID. A directory outside any repository records nothing.

`show` for a run and `lineage RUN_ID` print one `Source:` line per
repository, such as `Source: git 89281f8c3a1b (uncommitted changes) in
/home/me/project`, `(2 untracked paths)` or
`(uncommitted changes, 2 untracked paths)` when files outside the commit were
present, or `(clean)` when there were neither. A job may have run an
untracked file, such as a new script never added to git, so the commit alone
does not show the code.
Each attempt also records the revision it started from, read again as
the attempt is submitted, in its `source.json`. `show -j` prints the
attempt's `Source:`, and when it differs from the run's record (another
commit, a git tree that became dirty, or a read that failed) adds the
run's, as in `Source: git 2222aaaa2222 (clean) in /home/me/project; the
run recorded git 1111bbbb1111 (clean)`. The run then also warns, naming the
job, its attempt, and both revisions; it warns once per revision of a
repository, and after ten revisions of one repository stops warning
about it. `show -j --json` gives the attempt's record as `source`
(`revision`, `run_revision`, `change`, `differs`, `read_at`) for the job
and for each of its `attempts`; the Web run page gives it on each attempt
and flags the job row when the attempt shown started from other code.
Untracked paths alone, or uncommitted git changes on the same commit both
times, do not count as different, because the record cannot tell them
apart. Attempts submitted together share one read: a repository read less
than a second before, and after the last attempt of the run ended, is
reused, so an attempt that depends on another always reads after it, while
an edit made by hand less than a second before an attempt is submitted
may be recorded with a later one. A scheduler job reads when it is
submitted, not when it leaves the queue. In jj, an attempt's read
snapshots the working copy too, so files jobs write into it that jj does
not ignore change its commit; ignore output and state directories, such
as `.rotari-state`, to keep them out of the record. An attempt from before
rotari recorded this shows the run's revision.
`lineage RUN_A RUN_B` says
whether each repository's code `changed`, is `unchanged`, or is `unknown`:
one run did not record it (its jobs there were carried, or the run predates
source recording), its revision could not be read, or a git working tree had
uncommitted changes, so the same commit may hold different code. Untracked
paths alone do not make it `unknown`, because they are mostly outputs and
data; an `unchanged` repository whose sides differ in them prints both. Commit
before running, or use jj, to make the comparison exact. The commit ID does
not cover installed packages or files outside the repository, and jobs run
the working directory's code, not a checkout of the recorded revision: the
attempts' records above say when that code changed during the run. `run --dry-run` and
`retry --dry-run` warn about scripts the executed jobs run that the record
would not hold (see
[Previewing and guarding changes](RECOVERING.md#previewing-and-guarding-changes)).

## Check run readiness

To check whether a project can start its queued run without changing any
state:

```sh
rotari check sweep
```

`check` reports whether the project is ready to run, together with its project,
queue, and lock state, and two revisions: `revision`, which an edit's
`--if-revision` takes, and `queue_revision`, which a `run` or `retry` takes
(see [Previewing and guarding changes](RECOVERING.md#previewing-and-guarding-changes)).
It exits with status 0 when the queued run can start and
status 1 otherwise. Pass `--json` for machine-readable output, or `--deep` to
also check executables and local working directories on the current host. Both
`check` and `reset` accept the project name as an optional positional argument;
do not combine it with `--project-name`.

A project that does not exist yet is reported as `state=empty` with zero queued
jobs and exit status 1; `check` does not create the project.

The command does not reserve the project. Like every command that reads the
run lock, it removes a stale lock left by a coordinator that died on this
host, but only when the lock, metadata, and run directory agree; the run stays
interrupted until `unlock`. `run` and `reset` repeat the applicable checks
before changing state, so they remain safe if the project changes after
`check` returns. Inconsistent saved state is reported instead of starting or
recovering a run.
