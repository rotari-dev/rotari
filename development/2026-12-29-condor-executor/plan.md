# Plan: HTCondor executor for pools with a shared filesystem

Created: 2026-12-29 (before implementation)
Status: done. Implemented 2026-12-29; not run on a pool of several hosts. Accepted the same day: the user took the recommendations C1–C7, and for
C8 chose to implement every phase now, leaving a real pool to whoever has one.
Remaining: a run on a pool of several hosts.

## Purpose

Run rotari jobs on HTCondor with `-e condor`, as on Slurm, PBS, LSF, and SGE,
in pools where the submit and execute hosts see the basedir at the same path.

HTCondor also runs pools without a shared filesystem, by transferring files.
rotari's scheduler executors rely on one: the job's wrapper is read from, and
writes `status.json` and logs to, the attempt directory. Nextflow makes the
same choice: its HTCondor executor
[does not support file transfer](https://docs.seqera.io/nextflow/reference/executor/htcondor).
The [Snakemake plugin](https://github.com/htcondor/snakemake-executor-plugin-htcondor)
supports a shared filesystem and calls running without one experimental.

## Scope

- `add`, `change`, `run`, `retry`, and `continue` with the `condor` executor:
  submit, poll, cancel, suspend, resume, reattach.
- `--condor-concurrency`, `--condor-options`, `--condor-submit-interval`,
  `--condor-submit-retry-limit`, with their environment variables and config
  keys; `--pending-limit`; the `condor` key of usage limits.
- CLI, Web UI, MCP, and the generated Python client.
- Last, and separable: `probe-hosts` on HTCondor.

## Non-goals

- File transfer, `-spool`, and submitting to a remote schedd.
- Native clusters of many procs: array tasks are independent jobs, as on SGE.
- DAGMan, and universes other than vanilla (containers included).
- Checkpointing or resuming an evicted job.

## How HTCondor differs from the other schedulers

1. **It starts a job again by itself.** An evicted job returns to the queue
   and later runs from the beginning, under the same job ID. A rotari attempt
   is one execution, so a second start would overwrite the first one's
   `status.json` and logs. The manual pages read for this plan document no
   setting that forbids it.
2. **Problems hold a job** instead of ending it. A held job stays in the queue
   until someone releases or removes it, so a run could wait forever.
3. **Job IDs belong to a schedd,** and a pool can have several, such as one
   per login node. Asking another schedd about job 123 can answer "no such
   job", or describe someone else's.
4. **Options are submit commands** (`request_gpus = 1`), not only flags.

## Decisions

- **C1. Name: `condor`** (recommended), after its commands, rather than
  `htcondor`. It gives `--condor-options` and `ROTARI_RUN_CONDOR_*`.
- **C2. A started job never runs twice** (recommended). Once an attempt has
  started and stops running without finishing, it has failed, with an error
  naming the eviction or hold; `--retry` makes a new attempt. Two guards:
  - The wrapper claims its start with `mkdir` in the attempt directory. If the
    claim exists, it does not run the command: it records the failure, unless
    the attempt already has a finished status, and exits.
  - The submit description adds `NumJobStarts == 0` (or undefined) to the
    job's `requirements`, so that HTCondor does not match it again (added in
    phase 0: an evicted job restarted within two seconds).
  - The submit description sets `periodic_remove` to remove a job that has
    started (`NumJobStarts > 0`) and is idle or held again. This works with no
    coordinator running, and frees the queue before a second start. HTCondor
    evaluates it every 60 seconds by default, so the wrapper guard is needed.

  The alternative, letting HTCondor rerun the job, suits pools that evict
  often, but needs several executions per attempt in the state format.
- **C3. Holds before the start.** A hold the user placed (`HoldReasonCode` 1)
  waits, shown as `held`. Any other hold, such as an output file that cannot
  be opened, fails the attempt with `HoldReason`, after `condor_rm`
  (recommended). The alternative is to wait on every hold and only show the
  reason.
- **C4. Options are submit commands,** `KEY=VALUE` words only, which rotari
  writes into the description after its own (changed while implementing: no
  `condor_submit` flags and no `-append`, since each flag would need its own
  check and `+Attribute` is not accepted as an argument). As planned:
  `condor_submit` arguments, which accept `KEY=VALUE`:
  `--executor-option="request_gpus=1 request_memory=16GB"`. They are parsed as
  if at the beginning of the description, so rotari's own commands follow.
  Refused before a run starts, whether as `KEY=VALUE` or through `-append`:
  - commands rotari sets: `executable`, `arguments`, `universe`, `output`,
    `error`, `initialdir`, `getenv`, `periodic_remove`,
    `should_transfer_files`, `transfer_executable`, `queue`;
  - commands that restart or transfer: `max_retries`, `retry_until`,
    `on_exit_remove`, `on_exit_hold`, `periodic_release`, `transfer_*`;
  - `-name`, `-remote`, `-pool`, `-spool`, `-queue`, `-dry-run`, and a
    description file.

  `requirements`, `rank`, `request_*`, `log`, and `+Attribute` stay the user's.
- **C5. Environment.** `ALL` uses `getenv = true`, `NONE` uses
  `getenv = false`; the wrapper exports explicit values in both. If a site
  forbids `getenv = true`, the submission fails with HTCondor's message;
  rotari does not fall back to `NONE`.
- **C6. Job identity.** `job.json` records the cluster and proc ID, the schedd
  name (from `GlobalJobId`), and the attempt ID, which is also set on the job
  as a custom attribute. Every later command names that schedd, and an answer
  whose attempt ID differs is an error, not a result.
- **C7. Tested version.** The LTS release, 26.0.3 on 2026-12-29, using the
  `htcondor/mini` image pinned by digest, rather than an image built from
  source as for Slurm and PBS. HTCondor's own Docker Hub organization
  publishes it with versioned tags, so the reason for building PBS's does not
  apply. Docker Hub calls it a "technology preview".
- **C8. When to start: now,** all phases (the user, 2026-12-29). No rotari user
  is known to have asked for HTCondor, and one host cannot show how a real pool
  evicts jobs or shares files, so the docs say what was not tested.

## Submission

rotari writes `condor.sub` in the attempt directory and runs
`condor_submit -terse OPTIONS condor.sub`:

```text
universe = vanilla
executable = ATTEMPT_DIR/condor-wrapper.sh
transfer_executable = false
should_transfer_files = NO
initialdir = COORDINATOR_WORKING_DIRECTORY
output = ATTEMPT_DIR/stdout
error = ATTEMPT_DIR/stderr
getenv = true
batch_name = JOB_NAME (rotari show ATTEMPT_ID)
+RotariAttemptID = "ATTEMPT_ID"
periodic_remove = (NumJobStarts > 0) && (JobStatus == 1 || JobStatus == 5)
queue
```

- Paths and job names are arbitrary text, while a submit description expands
  `$(...)`. One function escapes values, and refuses a newline.
- HTCondor adds a requirement that the machine's `FileSystemDomain` equals the
  submit host's. An administrator sets that value, so it does not prove that
  the basedir is visible. The user guide says so, and points to
  `condor_config_val FILESYSTEM_DOMAIN` for a job that never matches.
- `job.json` is written as soon as the job ID is known. The schedd name is
  added after; if it cannot be read, the submission is reported as an error
  that names the job ID.

## States and results

| `JobStatus` | rotari state |
| --- | --- |
| 1 Idle | `pending`; after a start, C2 |
| 2 Running, 6 Transferring Output | `running` |
| 3 Removing | active until it leaves the queue |
| 4 Completed | ended: read the result |
| 5 Held | `held`, or failed by C2 and C3 |
| 7 Suspended | `suspended` |

- Queue: `condor_q -name SCHEDD ID -json -attributes ...`. Accounting:
  `condor_history` with the same options and `-limit 1`.
- The result comes from `status.json` first, through
  `waitForSchedulerResult`, then from `ExitCode`, `ExitBySignal`, and
  `ExitSignal`. A removed job is a failure with its remove reason.
- A failed or unparsable query says nothing about the job; only a successful
  answer without the job means that it left the queue.
- `HoldReason` is outside text: it goes through `schedulerReasonText`, and
  `SchedulerWaitKind` maps `held` to blocked.
- GPU count: the wrapper's `CUDA_VISIBLE_DEVICES` detection applies as is. CPU
  count: `Cpus` in the file `_CONDOR_MACHINE_AD` names, with source `condor`.
  `OMP_NUM_THREADS` is not used, since a user may set it.

## Places to change

- `internal/executor`: new `condor.go`; `registry.go`, `contracts.go`
  (`RunSettingNames`), `wrapper.go` (start guard, CPU count),
  `scheduler_reason.go`, `scheduler_probe.go`, `execution_probe.go`, and
  `execution_scheduler.go` (`continue` and `unlock`).
- `internal/projectrun/validate.go` (C4), `internal/model/model.go` (pending
  limit), `internal/limits/level.go`, `internal/runview/wait.go`,
  `internal/mcp/cli.go`, `internal/bugreport/run.go`.
- `cmd/rotari`: `cli_spec.go`, `config.go`, `environment.go`,
  `job_executor.go`; the warning about starting inside an allocation.
- Python client regenerated from the CLI spec.
- `docs/EXECUTORS.md`, `CONFIGURATION.md`, `ENVIRONMENT_VARIABLES.md`,
  `FAQ.md`, `TOOL_COMPARISON.md`, `GETTING_STARTED.md` if it lists the
  schedulers; contracts 01–04 where they name executors, with a new contract
  for C2; `docs/internal/testing/scheduler-integration.md`; a fragment in
  `changes/unreleased/`.

## What phase 0 found

On HTCondor 26.0.3 in the `htcondor/mini` image, one machine:

- `condor_submit -terse` prints `1.0 - 1.0`, and warnings on stderr.
- For a job it does not know, `condor_q -json` prints nothing and
  `condor_history -json` an empty list, both with status 0; for a schedd that
  does not answer, both exit 1. `condor_rm` of an unknown job exits 1.
- An evicted job starts again within two seconds, long before
  `periodic_remove` is evaluated, so C2 has the guard in `requirements` too.
- `NumJobStarts` is still 0 in the first seconds of the first execution and 1
  after an eviction or a hold.
- `HoldReasonCode` is 1 for `condor_hold`, 15 for `hold = true`, 6 when the
  job cannot be executed, and 7 when its output cannot be opened.
- The history of a removed job can carry `ExitCode` 0, so its removal decides.
  When `periodic_remove` acts before rotari does, `LastJobStatus` tells an
  eviction (1) from a hold (5).
- `getenv = true` drops variables whose value contains a line break; rotari
  exports those in the wrapper.
- `CUDA_VISIBLE_DEVICES` is `10000` in a job without GPUs.
- The job's ID is only in the file `_CONDOR_JOB_AD` names, so messages name
  its slot, `_CONDOR_SLOT`, instead.
- stdout and stderr reach the attempt directory while the job runs.
- `-name` refuses a hostname without a domain as an unknown host, although the
  schedd of such a host has that name (found by the first CI run).

## Phases

0. **Check HTCondor's behavior** in the container, before other code. Record
   the answers here. A wrong assumption changes C2, C3, or C6.
   - `periodic_remove` with `NumJobStarts` removes a job after
     `condor_vacate_job`, and after a hold while running.
   - What an evicted wrapper leaves in `status.json`.
   - With `should_transfer_files = NO`, stdout and stderr reach the attempt
     directory while the job runs.
   - `-terse` output, and what `condor_q` and `condor_history` print and
     return when no job matches and when the schedd is down.
   - `condor_history -name` works; when a finished job appears in it.
   - `HoldReasonCode` for a missing executable or output directory, and
     whether `NumJobStarts` counts such a start.
   - Escaping of `$(`, quotes, and spaces; the privileges the image needs.
1. **Executor:** submit, wait, cancel, C2–C6, with unit tests.
2. **Run integration:** settings, limits, pending limit, suspend, reattach,
   execution assessment, CLI, MCP, Web, and Python; docs and contracts.
3. **Integration test:** `scripts/scheduler-integration.sh condor` and the CI
   workflow.
4. **`probe-hosts`:** hosts and states from `condor_status`, pinned through
   `requirements`. Until then it refuses `condor`.

Phases 1–3 are released together, so no version has an untested executor.

## Tests and validation for completion

- Unit: description escaping; refused options in each spelling; `-terse` and
  JSON parsing; every state; another schedd's or attempt's answer; query
  failures kept apart from a missing job; wait kinds.
- Wrapper: a second start does not run the command, and does not replace a
  finished status.
- Conformance with fake `condor_*` commands: success, failure, cancel,
  eviction, both kinds of hold, `--retry` after eviction, `continue` from
  another host, and pending limit.
- Container: the existing `TestSchedulerContainer*` tests, plus an eviction by
  `condor_vacate_job`, a hold of a running job, and an unwritable output path.
- `scripts/check.sh`.
- Before the docs drop an "untested on a multi-host pool" note: one array run,
  one eviction, and one `continue` on a real pool.

## Risks

- **Pools that evict often** turn evictions into failed attempts. `--retry`
  covers this at the cost of the lost work; the guide says so.
- **A lost connection** can leave the first execution running on an unreachable
  host while HTCondor considers it over. The wrapper guard prevents a second
  one, but the attempt may be recorded as failed while the first still writes
  its outputs.
- **Attribute caching on NFS** can delay `status.json`. The accounting wait
  handles this for the other schedulers and applies here too.

## Sources

Read on 2026-12-29: the HTCondor manual pages for
[submit commands](https://htcondor.readthedocs.io/en/latest/man-pages/htcondor-jdl.html),
[condor_submit](https://htcondor.readthedocs.io/en/latest/man-pages/condor_submit.html),
[condor_q](https://htcondor.readthedocs.io/en/latest/man-pages/condor_q.html),
[condor_history](https://htcondor.readthedocs.io/en/latest/man-pages/condor_history.html),
[condor_rm](https://htcondor.readthedocs.io/en/latest/man-pages/condor_rm.html),
[job attributes](https://htcondor.readthedocs.io/en/latest/classad-attributes/job-classad-attributes.html), and
[the job's environment](https://htcondor.readthedocs.io/en/latest/users-manual/env-of-job.html);
and [htcondor/mini](https://hub.docker.com/r/htcondor/mini). `GlobalJobId`,
the meaning of `HoldReasonCode` 1, and how these commands behave together come
from general knowledge, not those pages; phase 0 checks them.
