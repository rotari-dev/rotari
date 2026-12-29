# Executors and schedulers

<iframe src="https://www.youtube-nocookie.com/embed/yR6Yfw9IaSg" title="One pipeline, here and on Slurm" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

Running jobs locally, over SSH, or on Slurm, PBS, LSF, Sun Grid Engine, or HTCondor.

## Choosing an executor

Select the executor with `--executor EXECUTOR` (short form `-e EXECUTOR`).
It accepts these values:

| Value | Runs the job | Submission command |
| --- | --- | --- |
| `local` | on the machine running rotari | `/bin/sh` |
| `ssh` | on a remote host over SSH | `ssh` |
| `slurm` | as a Slurm job | `sbatch` |
| `pbs` | as a PBS job | `qsub` |
| `lsf` | as an LSF job | `bsub` |
| `sge` | as a Sun Grid Engine job | `qsub` |
| `condor` | as an [HTCondor job](#htcondor) in a pool with a shared file system | `condor_submit` |

Any other value is rejected. The option is accepted by:

* `rotari add`, to set the job's executor;
* `rotari change`, to replace a job's executor;
* `rotari run` and `rotari retry`, to set the executor for jobs that do not
  have their own.

A job's own executor takes precedence over the `run` / `retry` value. When
neither is set, the job runs with `local`. `ROTARI_EXECUTOR` and the
`executor` [configuration](CONFIGURATION.md) key supply the default for
`--executor`.

## Where to start a scheduler-backed run

Start `rotari run` on a login node or another host allowed to coordinate the
whole run. `--async` survives disconnecting your terminal, **not** the
scheduler allocation that encloses the coordinator. Starting it inside a
short Slurm job can leave work unsubmitted when that allocation ends, even
though the submitted jobs continue elsewhere.

`--async` needs no `tmux`, `screen`, or `nohup`: the coordinator runs in its
own session without a terminal, so closing the terminal or the SSH
connection does not stop it. Site policies still can:

- Some systems end every process of a login session at logout, including
  `tmux`. On such a host, `loginctl show-session -p KillUserProcesses`
  prints `KillUserProcesses=yes`; ask your administrators how to keep a
  long-lived process.
- Login nodes may limit each user's CPU time, run time, or memory.
- Login nodes reboot for maintenance.

The coordinator does not need to remain on the same login node forever: after
it stops, continue the interrupted run from a replacement coordinator with
`rotari continue`.

Continuation keeps the run ID and attempt history. It reattaches supported
active local and scheduler jobs instead of submitting them again, and
dispatches jobs that had not started. The local executor can only be
reattached from the same host and PID namespace; active SSH jobs and
unverifiable execution state are refused rather than resubmitted. Preview
first with `rotari continue --run-id RUN_ID --dry-run`; use
`--assume-stopped` only after independently confirming an unverifiable
coordinator has stopped. New jobs use the replacement coordinator's
environment, so a changed environment must be explicitly accepted with
`--accept-environment-change`, unless the run was started with
[`--save-env`](RECOVERING.md), which restores it.

When one login hostname leads to several login nodes, find the coordinator's
host in `rotari info` (`host=`) and log in to that node to continue. There
rotari can confirm the coordinator stopped and reattach active local jobs.
From another node the coordinator's state is unknown, so `continue` needs
`--assume-stopped`, and it refuses a run with active local jobs.

Rotari warns, but starts anyway, when `run`/`retry` (sync or async), an MCP
start, or `rotari web` starts inside an allocation. It recognizes
`SLURM_JOB_ID`, `PBS_JOBID`, `LSB_JOBID`, SGE's `JOB_ID` together with
`SGE_ROOT`, and HTCondor's `_CONDOR_JOB_AD`. The warning names the allocation and, when Slurm supplies a
valid `SLURM_JOB_END_TIME`, its announced end. Run JSON and MCP results carry
the same text in `warnings`. If coordinating inside an allocation is
intentional, give it time for the whole run.

On SIGTERM the coordinator attempts to record the signal and notify within
ten seconds. See [interrupted runs](INSPECT.md#interrupted-coordinators) and
[interruption notifications](NOTIFICATIONS.md#interrupted-coordinators) for
recovery and the limits of best-effort delivery.

## Scheduler

Each job can choose its execution backend and backend-specific options:

```sh
rotari add -p sweep ./prepare-data.sh
rotari add -p sweep \
  -e slurm \
  --executor-option="-p gpu --gres=gpu:1 --cpus-per-task=8" \
  ./train.sh
rotari run -p sweep --local-concurrency 4 --batch-concurrency 8
```

Local jobs and scheduler-backed jobs may be mixed in the same queue. Use
`--local-concurrency` for local jobs and `--batch-concurrency` as the default
submission limit for non-local execution backends. Use `--ssh-concurrency`,
`--slurm-concurrency`, `--pbs-concurrency`, `--lsf-concurrency`,
`--sge-concurrency`, or `--condor-concurrency` for backend-specific limits.
A run has no limit unless one of these is set on the command line, in an
environment variable, or in a config file (0 also means no limit): every
ready local job starts at once, and every ready scheduler job is submitted
at once. Set `local-concurrency` in the `[run]` section of your user config
to keep many local jobs from overloading the machine.
`--batch-concurrency` only limits how many jobs rotari submits and tracks
concurrently. It does not change the scheduler's own queue priority or
execution limits; after submission, the scheduler decides whether each job is
`pending`, `running`, or in another state.
`--executor-option` is the common dispatch option list. Use `--ssh-options`,
`--slurm-options`, `--pbs-options`, `--lsf-options`, `--sge-options`, or
`--condor-options` for backend-specific options. Backend-specific settings take precedence over common dispatch
settings, while job-specific executor options take precedence over both.
The list that takes precedence replaces the others rather than adding to
them: a job with its own `--executor-option` gets none of the run's
`--slurm-options`. To avoid repeating the same `--executor` and
`--executor-option` on every `add`, set them in the `[add]` section of the
workspace `.rotari.toml`; see
[Defaults for job options](CONFIGURATION.md#defaults-for-job-options).
For several such sets, for example one per GPU memory size, define each as
a named `[profiles.NAME]` table in a config file and add jobs with
`rotari add --profile NAME`; the job records the profile's executor and
options as its own. See
[Executor profiles](CONFIGURATION.md#executor-profiles).

Each option value is split into words by shell quoting rules, so these two
jobs pass the same three options to `sbatch`:

```sh
rotari add -e slurm --executor-option="-p gpu --gres=gpu:1 --cpus-per-task=8" ./train.sh
rotari add -e slurm --executor-option=-p --executor-option=gpu \
  --executor-option=--gres=gpu:1 --executor-option=--cpus-per-task=8 ./train.sh
```

Quote a word that contains spaces inside the value, as in
`--executor-option="--comment='lr sweep'"`. The same splitting applies to
the backend-specific options, `ROTARI_EXECUTOR_OPTIONS`, and configuration
values.

Array and matrix jobs are run semantics rather than executor features. The
Slurm, PBS, and LSF executors may optimize a selected contiguous array range
by submitting it as one native scheduler array (PBS submits an array of one
task as a plain job, since `qsub` takes no such range). SGE, HTCondor, local, and SSH use
independent jobs. See [Array and matrix jobs](RUNNING.md#array-and-matrix-jobs).
For individual scheduler jobs, the default job name starts with the job's
`--job-name`, so a scheduler listing shows which job it is:
`JOB_NAME (rotari show ATTEMPT_ID)`. A job without a name is
`rotari show ATTEMPT_ID (COMMAND)`. Names are limited to 96 bytes; a long job
name is shortened before the attempt ID, which is always kept, and control
characters in it become `_`.
Scheduler listings cut names to their column width (`squeue` shows 8
characters by default), so widen it to see the whole name, for example
`squeue -o "%.18i %.40j %.2t %.10M %R"`.
SGE keeps only ASCII letters, digits, `_`, `-`, and `.` in the name and replaces
every other character with `_`, because Grid Engine rejects names with `/`,
spaces, or parentheses; a name that would start with a digit, which Grid
Engine also rejects, gets `r_` first. LSF replaces `[` and `]` with `(` and
`)`, because bsub reads a name containing them as a job array. PBS takes 15
bytes of letters, digits, and `-`, so a single PBS job is `rotari-` and the
first 8 characters of its job name, or of its job ID when it has no name.
To choose a job's scheduler name yourself, pass it as an executor option,
`--executor-option='-J NAME'` on Slurm and LSF or `--executor-option='-N NAME'`
on PBS and SGE; it follows rotari's name on the submission command line and
takes its place. HTCondor shows the name as the job's batch name, which
`--executor-option=batch_name=NAME` replaces.
Earlier versions named every individual job `rotari show ATTEMPT_ID (COMMAND)`
(and PBS jobs `rotari-` and the job ID); update scripts that filter on it.
Native arrays are named after their array job: `rotari:PROJECT/JOB_NAME` on
Slurm and LSF (LSF with brackets replaced, followed by the range), and
`rotari-` and the first 8 characters of the job name on PBS, which takes 15
bytes, with characters other than letters and digits turned into `-`. JOB_NAME is the array's `--job-name`, or its job ID
when it has none. Earlier versions named every Slurm array `rotari-array`;
update scripts that look for it, such as `squeue --name=rotari-array`.

Use `--env KEY=VALUE` with `add` to save environment variables on a job. They
are exported for every executor, including local, SSH, Slurm, PBS, LSF, SGE, and
HTCondor, and are preserved when the job is copied or retried. `rotari change --env KEY=VALUE`
replaces the job's saved environment; repeat it for multiple variables, use
`--set-env KEY=VALUE` to change one and keep the others, or use
`--clear-env` to remove them. See
[Environment variables](RUNNING.md#environment-variables) for examples. Rotari's own `ROTARI_*` context variables take
precedence over a same-named user value.

`add` warns when a job does not set a variable that the earlier job of the
same script set with `--env`, for example a job of `python train.py` without
`STEPS` after one with `--env STEPS=150000`. It names the variables and the
earlier job, and still adds the job. The earlier job is the last job of the
same script in the project, or, when the project has none, in the basedir's
other projects changed in the last 30 days. Only variable names are
compared, not values, and not matrix dimensions or `ROTARI_*` variables. The
script is the program, or what an interpreter such as `python`, `bash`, or
`uv run` is given, so jobs started through another launcher (`torchrun
train.py`) are compared by the launcher's name. The check follows the
previous job, so once a variable has been left out, later jobs without it
are not warned about. `rotari change --env` warns when it leaves a job
without a variable it had. To make a missing variable an error, have the
script refuse to start without it, as in `: "${STEPS:?}"` in a shell script
or `os.environ["STEPS"]` in Python, rather than give it a default.
`rotari add --help` summarizes this automatic check and points to
`rotari run --help` for output checks and finish hooks.

Without a [job environment](CONFIGURATION.md#job-environment), CLI and Python
starts default to `ALL` and MCP to `NONE`. `ALL` propagates the caller's
environment using each executor's native mechanism. `NONE` suppresses
ordinary caller variables except declared `pass` names. `set` assignments,
job `--env` values and rotari metadata are explicit in both modes, including
on SSH and scheduler hosts. Slurm uses `--export=ALL|NONE`, PBS uses `qsub -V` for ALL, and LSF
uses `bsub -env all|none`; SGE uses `qsub -V` for ALL and omits it for NONE; HTCondor uses `getenv = true` or `false`.
Rotari compensates for documented LSF exclusions.
`PWD` is set to the job's effective working directory. ALL can propagate
secrets and is not a secret-management facility.

When `add --output` or `add --error` is used with SSH, Slurm, PBS, LSF, SGE, or HTCondor,
`rotari` must be available on the execution host's `PATH` so the job wrapper
can stream logs live to those destinations. Jobs without external destinations
do not invoke this helper.

### Scheduler versions tested

Every change is tested against Slurm 19.05.5 and 26.11.1, each built from
SchedMD's source into a one-node cluster with accounting (`slurmdbd`), so
`sbatch`, `squeue`, `sacct`, `scancel`, and `scontrol` answer as on a real
cluster. Other versions are not refused, but they are untested: rotari reads
the text of `squeue` and `sacct`, whose form a Slurm release can change.

PBS is tested against OpenPBS 23.06.06, built from source into a one-node
cluster. PBS Professional is not tested, since no copy of it is available
to the tests; rotari uses only `qsub`, `qstat`, `qdel`, and `qsig`, which
both share, but their output can differ.

HTCondor is tested against 26.0.3 in its one-machine `htcondor/mini` image; see
[HTCondor](#htcondor) for what that leaves untested.

### Concurrency and scheduler load

`--batch-concurrency` (or `--<executor>-concurrency`) limits how many jobs
rotari keeps submitted to a scheduler at once; without one, rotari submits
every ready job. When one finishes, the next ready job is submitted
immediately. rotari checks each job's own status file
and spaces its `squeue`, `qstat`, `bjobs`, `condor_q`, and accounting queries at least
200ms apart, so waiting on many jobs does not flood the scheduler.

When those queries fail, as when the controller does not respond or its
configuration file cannot be read, rotari backs off (up to 30 seconds
between queries) and keeps waiting; it never fails a job because the
scheduler could not be asked. A job becomes `unknown` as "accounting result
and wrapper status are unavailable" only when the queue has said for 60
seconds that it no longer holds the job and neither scheduler accounting nor
the job's own status file gives a result. This is not a known failure or
success, but the run exits non-zero; use `jobs --unknown` to find it, and note
that automatic retry does not treat it as a known failure. A terminal state
actually observed by `squeue` can establish the outcome without establishing
a process exit code. The attempt's `scheduler_events.jsonl` records each
query error and where the result came from.

Submission is retried the same way when it fails for a reason that should
pass: the controller does not answer, the submit command cannot read the
scheduler's configuration file (`sbatch: fatal: Unable to process
configuration file`), or a `PATH` entry names the submit command but it
cannot be reached, as when it is a symlink into a mount that has stopped
responding. rotari retries six times by default, waiting 1, 2, 4, 8, 16, and
30 seconds, so a job outlasts about a minute of outage. Raise the count with
`run --slurm-submit-retry-limit N` (or `--pbs-…`, `--lsf-…`, `--sge-…`, `--condor-…`,
or `ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT` and its siblings). A submit command
that is not installed, a rejected option, or a permission error fails at
once, and a submit that times out is never retried, because the scheduler
may have accepted the job. A job whose retries run out fails with the
scheduler's message and says how many retries it had; `show` lists it under
"Scheduler submission failed". `--<executor>-submit-interval` only spaces
submissions; it does not retry them.

Every failed submit command is saved in the run's attempt logs:
`<run-dir>/<job-id>/attempts/<attempt-id>/scheduler_events.jsonl`.
Each `submit` event includes a timestamp, the submission number and retry
limit, the error and command output, and whether it will retry (with its
delay) or has failed. Native array failures are saved for every affected
task. This history remains even when a later submission succeeds, including
`run --async` and `run --quiet`; it does not rely on supervisor stdout.
Read it with `rotari bug-report --job-id ATTEMPT_ID`, which includes successful
jobs when explicitly selected. Without `--job-id`, bug reports select jobs
that did not succeed. Error text is capped at 1000 bytes and the log at
about 256 KiB. If a submission failure cannot be saved, rotari stops
submitting that job and reports both the submit and logging errors.

A native scheduler array (Slurm, PBS, LSF) does not count against
`--batch-concurrency`: the scheduler starts its tasks as resources allow. To
run only some tasks of an array at a time, give the array its own limit with
`add --array-concurrency N`; Slurm and LSF receive it as the array's `%N`. See
[Array and matrix jobs](RUNNING.md#array-and-matrix-jobs). Do not put
`--array` (or PBS/LSF `-J`) in executor options; rotari sets the array range
itself and rejects them.

The [shared concurrency limits](CONFIGURATION.md#shared-concurrency-limits)
of the `global`, `basedir`, and `project` levels, and a run's `total` and
`tag.KEY` limits, count a job from its submission until its result is
recorded, also while the scheduler keeps it pending. Under any of them, the
tasks of an array are submitted one by one, each with its own `sbatch` (or
`qsub`, `bsub`), so that each task counts; this adds a submission per task,
paced by `--<executor>-submit-interval`. The run's executor-kind limits
alone keep native arrays.

Each run that a shared level counts registers its submitted jobs in the
level's `limits/` directory and checks the limit under a lock on
`limits/lock`, taken global, then basedir, then project, so two runs cannot
take the same last slot. Once per run and level, rotari checks that the
lock excludes a second holder; if it does not, or locking fails, the run
fails instead of running unlimited. Runs on several hosts need a shared
file system whose `flock` locks are coherent across hosts (for example NFS
mounted with `local_lock=none`), which the project state lock already
relies on.

A job stays counted while its coordinator is gone, since a scheduler job
goes on after a coordinator is killed or its host reboots. When a limit is
full, rotari first stops counting jobs whose attempt has recorded a
finished `status.json`, so the jobs of a crashed coordinator free their
slots as they end. For jobs registered on the same host, a run that has a
summary or whose run directory was deleted also ends them; a job from
another host, which may see that run directory at another path or not at
all, stops counting only on its recorded finished status. A job whose
attempt never records a finished status, such as one killed with its
coordinator, stays counted until its run releases it or `rotari unlock`
recovers its run, which removes the run's entries at every level.
`rotari status` shows the counts of each level.

### Job timeouts

`add --timeout` is enforced by rotari's job wrapper on the node that runs the
job, for local, SSH, Slurm, PBS, LSF, SGE, and HTCondor jobs alike, and counts only running
time. On schedulers it does not set or replace walltime options such as Slurm
`--time`, PBS `-l walltime`, or LSF `-W`; keep those when the scheduler needs
them. See [Job timeouts](RUNNING.md#job-timeouts).

`add --pending-limit` is enforced by rotari's runner, which cancels a Slurm,
PBS, LSF, SGE, or HTCondor job still queued that long after submission; it does not
use Slurm `--deadline` or LSF `-ptl`. See
[Pending limits](RUNNING.md#pending-limits).

### GPU training on Slurm

This job asks Slurm for one GPU on the `gpu` partition and runs a Python
script in a conda environment named `train`:

```sh
cd ~/exp
rotari add -p train \
  -e slurm \
  --executor-option="--partition=gpu --gres=gpu:1 --cpus-per-task=8 --mem=32G --time=12:00:00" \
  --job-name train \
  conda run -n train --no-capture-output python train.py --config configs/base.yaml
rotari run -p train
```

The job starts in `~/exp`, the directory `rotari run` was started from (see
[Workflow and execution environment](CONCEPTS.md#workflow-and-execution-environment)),
so that directory must be on a file system the compute node shares.

Alternatively, activate the environment in the shell that runs `rotari run`:
`--env=ALL` exports its `PATH` unless overridden. With `--env=NONE`, the
job's `PATH` is `/usr/local/bin:/usr/bin:/bin`. Without
`--no-capture-output`, `conda run` holds the output until the job exits, so
`rotari show --follow` sees none while it runs.

### Smoke runs on Slurm

Before a sweep queues for hours on the GPU partition, try each job for a few
steps, and start the real run only if every job passed. If the cluster has a
partition for short or debug jobs, the trials can be sent there; `test`
below stands for that partition, whose name depends on the site. Without
`slurm_options` in `[smoke]`, trials keep each job's own options:

```toml
# .rotari.toml
[smoke]
env = { STEPS = "20" }
slurm_options = ["--partition=test", "--gres=gpu:1", "--time=00:10:00"]
timeout = "10m"
```

```sh
rotari run -p train --smoke --then-run
```

Each trial job is submitted with the `[smoke]` `slurm_options` instead of its
own, so a job added with `--executor-option="--partition=gpu ..."` runs on
`test`, and with `STEPS=20` and `ROTARI_SMOKE=1` in its environment. The
trials run in project `train.smoke`; the jobs and results of `train` are
unchanged. Each failed trial is reported with its log and cause, such as a
timeout, an out-of-memory kill, or a Python error. See
[Smoke runs](RUNNING.md#smoke-runs) for the other settings and
`expect_written`.

### HTCondor

The `condor` executor submits each job with `condor_submit` to a pool whose
execute hosts see the state directory, and the job's working directory, at
the same path as the host running rotari. It does not use HTCondor's file
transfer, so a pool without a shared file system cannot run its jobs.

```sh
rotari add -p train -e condor \
  --executor-option="request_cpus=8 request_gpus=1 request_memory=32GB" \
  python train.py
rotari run -p train
```

**Options are submit commands**, written `KEY=VALUE` without spaces around
`=`, and rotari writes them into the job's submit description. Quote a value
that contains spaces, or quotes of its own:

```sh
rotari add -e condor \
  --executor-option="'request_memory=32 GB'" \
  --executor-option="'requirements=Machine != \"node07.example.org\"'" \
  --executor-option="+ProjectName='\"speech\"'" ./train.sh
```

`condor_submit`'s own flags, such as `-name`, are not taken; the job goes to
the default schedd. Some commands are refused before the run starts, because
rotari sets them or relies on them:

| Refused | Instead |
| --- | --- |
| `executable`, `arguments`, `universe`, `output`, `error`, `initialdir`, `queue`, `periodic_remove` | rotari sets them |
| `environment`, `getenv` | `--env` and the [job environment](CONFIGURATION.md#job-environment) |
| `should_transfer_files`, `transfer_*` | a shared file system |
| `max_retries`, `retry_until`, `on_exit_remove`, `on_exit_hold`, `periodic_release`, `success_exit_code` | rotari's `--retry` |
| `docker_image`, `container_image` | a container command in the job |

`requirements` is combined with rotari's own condition, described next.

**The pool must know that the file system is shared.** Without file
transfer, HTCondor starts a job only on hosts with the submit host's
`FILESYSTEM_DOMAIN`. When hosts that share the file system each have their
own domain, which is HTCondor's default, the job stays idle;
`condor_q -better-analyze JOB_ID` shows `FileSystemDomain` as the unmet
condition. The pool's administrator sets one `FILESYSTEM_DOMAIN` on them.

**An attempt runs at most once.** HTCondor itself starts a job again from the
beginning after it was evicted, for example when a higher-priority user or
the machine's owner takes the slot. That second start could overwrite the
first one's results unseen, so rotari does not allow it: the attempt fails
with `HTCondor evicted the job after it started`, the job is removed from
HTCondor, and `--retry N` runs the command again as a new attempt with its
own log. In a pool that evicts often, give jobs a retry count and have them
resume from their own checkpoints. Rotari never restarts a job
by itself without `--retry`.

A held job is treated by when it was held:

| Held | Result |
| --- | --- |
| by a user before it started (`condor_hold`, or `hold=true`) | waits; `status` shows the reason; `condor_release` lets it start |
| by HTCondor before it started, as when it cannot open the log file | fails with `HTCondor could not start the job and held it:` and the reason |
| after it started, by anyone or by a policy such as a memory limit | fails with `HTCondor held the job after it started:` and the reason |

**GPUs and CPUs:** the attempt records the slot's `Cpus` as its CPU count,
and its GPU count from the `CUDA_VISIBLE_DEVICES` HTCondor sets.

**Where to run rotari:** on a host where `condor_submit`, `condor_q`,
`condor_history`, and `condor_rm` work. The attempt's `job.json` records the
job ID and the schedd, so `continue`, `cancel`, `suspend`, and `resume` find
the job also from another host of the pool. That needs a schedd whose name has
a domain: HTCondor does not accept a bare hostname from another host, so jobs
of such a schedd can be followed only from its own host.

**What is tested:** a pool of one machine, running HTCondor 26.0.3, with
eviction and holds made by `condor_vacate_job` and `condor_hold`. Pools of
several machines, eviction by priority, GPU slots, and other versions are not tested;
please report what differs.

### SSH executor

For `ssh`, the first `--executor-option` value is the destination (for example,
`user@gpu-01`); subsequent values are passed to `ssh`. `--working-directory`
specifies a directory on the remote host and can be changed later with
`rotari change`.

The remote host must run Linux: the script rotari runs there uses `setsid`,
GNU `stat`, and `/proc` to start, track, and cancel the job's process group.
The machine running `rotari` can be Linux or macOS.

SSH does not record per-attempt written-file listings. Jobs with
`expect_written` or `require_written` output declarations are therefore
refused before a run starts; see
[Declaring outputs on a job](RUNNING.md#declaring-outputs-on-a-job).
A job with [`--require-gpus` or `--require-free`](RUNNING.md#checking-requirements-before-a-job-starts)
needs the coordinator's rotari binary at the same path on the remote host;
otherwise it fails with `cannot run PATH to check the requirements`.
Nor does it save [probe reports](RUNNING.md#saved-probe-reports): the job
directory is on the coordinator's host, so `rotari probe` in an SSH job
warns that its report is not saved, and the report is only in the job's log.

The remote script checks the job's working directory and its
`--require-readable` paths before the command starts, as other executors'
wrappers do. Since SSH keeps no status file on the remote host, rotari takes
the error from the attempt's stderr: when the remote exit status is 1 and the
last stderr line is the check's, the attempt records it as
`unreadable_path`, naming the SSH target as the host; see
[Checking paths on the node before a job starts](RUNNING.md#checking-paths-on-the-node-before-a-job-starts).

```sh
rotari add -p sweep \
  -e ssh \
  --executor-option="user@gpu-01" \
  --executor-option="-p 2222" \
  --working-directory=/work/sweep \
  --env DATASET=dev \
  --env CUDA_VISIBLE_DEVICES=0 \
  ./train.sh
rotari run -p sweep
```

The job's output and result are written to the local run directory, so the
remote host does not need to share it. While `ssh` runs, `rotari show` and the
Web UI list the job as `running (recorded)` on its destination; this includes
the time `ssh` spends connecting.

The script that runs an SSH job cannot detect the remote job's
[GPU count](RUNNING.md#gpu-counts) or [CPU allocation](RUNNING.md#cpu-allocation-and-core-hours),
even when it sets `CUDA_VISIBLE_DEVICES`; give the job `add --assume-gpus N`
or `add --assume-cpus N` for its attempts to record fallback counts.
