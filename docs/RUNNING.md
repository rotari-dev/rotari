# Running and controlling jobs

Define jobs, start runs, monitor them, and control queued or running work. To
rerun failed jobs after a run, see [Recovering failed runs](RECOVERING.md).

## Async runs

```sh
rotari add ./train.sh
rotari run -p sweep --async
rotari wait sweep
```

`run --async` starts a detached run and returns while its jobs continue.
`wait` monitors runs, printing new progress, then the completion message and
run exit code. If another client, a synchronous `run` or another `wait`, is
attached to a run you name, `wait` warns and monitors it anyway. If the run is managed by another rotari binary
than the one you are running, such as the one before an upgrade, `wait` says so in a note naming both: the run
behaves as its own binary does. If the run
has already finished, `wait` prints only the completion message. Runs use the
caller's working directory unless overridden. Without a declared
[job environment](CONFIGURATION.md#job-environment), CLI and Python runs
inherit the caller's environment and MCP runs do not. `--env=NONE` suppresses
inheritance except declared `pass` names. `set` assignments, job variables
and rotari metadata still apply. See
[Workflow and execution environment](CONCEPTS.md#workflow-and-execution-environment).

Pass several selectors to wait for those runs concurrently. Like a shell's
`wait`, `rotari wait` without a selector waits for the active runs started
from the same shell, script, or program:

```sh
rotari run -p sweep --async
rotari run -p eval --async
rotari wait sweep eval
rotari wait        # waits for the runs this shell started
rotari wait --all  # waits for every active run in the basedir
```

Runs started from another terminal, the Web UI, or MCP are not included; name
them or use `--all`. Also as with a shell's `wait`, a script whose lines run
in separate shells, such as a Makefile recipe, should name the project or run
to wait for.

Selectors may name projects and runs of other repositories, each with its own
state directory; `wait` finds them through the registered state directories
(`rotari basedirs`), so one call waits on work spread over several
repositories. It exits with the highest exit code of the runs.

To act on each run as soon as it ends, such as to start the next experiment
on a freed GPU, add `--any`. Like a shell's `wait -n`, it returns when the
first selected run ends, with that run's result and exit code, and lists the
runs still running, which continue, with the command that waits for the next:

```sh
rotari wait --any repo-a repo-b repo-c
# ... report repo-b's result, start its next run ...
rotari wait --any repo-a repo-c 20261210-162136-40b65296
```

A selected project with no active run selects its latest ended run, which ends
`--any` at once, so name only the projects you are still waiting on, or name
runs by the run IDs `run --async` prints. Runs that ended in the same moment
are all reported. With `--json`, only the ended runs are printed, each with
its `run_id`; `--any` is command-line-only, so neither `ROTARI_*` variables
nor configuration change when a `wait` command returns.

Pass a run ID/name or project name to wait for it:

```sh
rotari wait RUN_ID
rotari wait PROJECT
```

For a project, `wait` selects its active run; if another client is attached
to it, it warns and continues monitoring. If no run is active,
it returns the latest run's result. A positional selector is checked as project
name, run name, then run ID; use `-r RUN_ID` to select an ID explicitly. With
no selector or `-p`, it waits for this shell's active runs, attached or not,
ignoring `ROTARI_PROJECT_NAME`. If none is active it succeeds, and if other
active runs exist it says so and points to `--all`. An interrupted run of the
same scope, whose supervisor stopped before the run finished, is not waited
for; `wait` prints a warning naming it and keeps its exit code. An explicitly named project or run that
does not exist is an error.

Return as soon as a job fails with no retries left:

```sh
rotari wait sweep --until-failure
```

This exits with status 1 and reports failures grouped by cause (see
[Inspecting](INSPECT.md#inspect)). An attempt that will be retried does not
count. Add `--json` for a running-status result with the failures. `--quiet`
hides normal progress but keeps failures, errors, and timeouts; JSON prints
only the result. Quiet defaults come from `ROTARI_QUIET` and configuration; an
explicit CLI value overrides them. Neither `--timeout` nor `--until-failure`
cancels a run.

If a tool timeout may kill a command, start the run asynchronously:

```sh
rotari run -p sweep --async
rotari wait sweep --timeout 3h
# If wait is stopped by a timeout, reconnect:
rotari wait sweep
```

If a timeout ends `wait`, only the waiting client stops; the detached run
continues. Run `rotari wait sweep` again to wait on it later. A synchronous
`rotari run` killed by a timeout also continues in the background by default;
see below.

## Controlling runs from the terminal

Use these controls while `run` or `wait` is attached to a run:

| Action | What happens |
| --- | --- |
| Ctrl-C | Cancels the run and its unfinished jobs. With `wait`, cancels every selected active run. |
| Ctrl-D | Stops waiting in the terminal; the run continues in the background. |
| Ctrl-Z | Suspends the terminal command, not the jobs. Use `fg` to resume. |
| Unexpected exit or disconnect | By default, the run continues. To cancel instead, use `--disconnect-action cancel` or set `ROTARI_DISCONNECT_ACTION=cancel`. |

Even after Ctrl-D or a disconnect leaves the run continuing in the background,
you can reconnect later with `rotari wait PROJECT` or `rotari wait RUN_ID`.
To check its current status without waiting, use `rotari info`, `rotari jobs`,
or `rotari runs`.

`run` and `wait` read their standard input only when it is a terminal, and
treat the end of that input as Ctrl-D. Some background or tool-managed
terminals report the end of input at once, so there a synchronous
`rotari run` prints `Run detached; it continues in the background.` right
after starting and exits 0 while the run goes on. The message names the run
and the `rotari wait` command that follows it. In such a terminal, give the
command another input, as in `rotari run -p sweep </dev/null`, or use
`rotari run --async` and then `rotari wait </dev/null`. Ctrl-C and the
disconnect setting still apply without a terminal input.

Cancelling a run stops its unfinished jobs and prevents new jobs from starting.
A cancelled job receives SIGTERM and may clean up before it exits; rotari
records it cancelled once it has exited, or after 30 seconds, when it kills
what is left. A command that exits sooner is recorded without waiting out the
remaining grace period.
The run is then recorded as `cancelled` with exit code 1, so `wait` and
scripts that read the exit code treat it as a failure, and notifications
report it as a failed run. Cancelling only selected jobs leaves the run
`failed`. Ctrl-C exits with status 130. After cancelling synchronous `run`, cleanup may
continue briefly; starting another run for the same project may be rejected
until it finishes.

Disconnect cancellation can be detected only when the client is on a host
whose process liveness the supervisor can verify. Ctrl-C always cancels and
Ctrl-D always leaves work running, regardless of the disconnect setting. For
multi-client behavior and disconnect detection details, see [Client control
and job cancellation](FAQ.md#client-control-and-job-cancellation).

## Environment variables

Give a job its own environment variables with `--env KEY=VALUE`, once for each
variable:

```sh
rotari add --job-name train --env LR=0.1 --env DATA=/data/v2 -- python train.py
rotari change --job-name train --set-env LR=0.01   # keeps DATA
```

They are saved with the job on every executor, and kept when it is copied or
retried. `change --env` replaces all of the job's variables, and
`change --clear-env` removes them. They take precedence over the environment
the run gives its jobs. Rotari does not expand `$HOME` or `~` in a value: write
`--env "DATA=$HOME/data"` to let your shell do it.

`--env` of `run` and `retry` is a different option: it takes `ALL` or `NONE`,
and says whether jobs inherit the environment of the shell that starts the run.

`ROTARI_ADD_ENV` gives `add` a default for `--env`. It holds only one variable,
because a comma is part of the value; for more, repeat `--env`. Any `--env` on
the command line replaces it:

```sh
export ROTARI_ADD_ENV=DATA=/data/v2
```

Jobs also get the environment of the shell that starts the run; see
[Why does my job not use my conda environment or see my variables?](FAQ.md#why-does-my-job-not-use-my-conda-environment-or-see-my-variables)
To set variables for every job of a run, use the
[job environment](CONFIGURATION.md#job-environment). For the warning about a
variable left out, see [Scheduler](EXECUTORS.md#scheduler).

## Array and matrix jobs

<iframe src="https://www.youtube-nocookie.com/embed/i3qGGA4vKOY" title="A 12-run grid in three lines" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

Add an array with a numeric range or a comma-separated task list:

```sh
rotari add --array 1-10 -e local ./train.sh
rotari add --array 1-10 -e slurm ./train.sh
rotari add --array 1-10 -e sge ./train.sh
rotari add --array 1,3,4 -e slurm ./train.sh
```

Each task is tracked separately. Local and SSH execution starts one process per
task. Slurm, PBS, and LSF may submit a complete contiguous range as a native
scheduler array, while SGE always submits independent jobs to avoid relying on
fork-specific native array syntax, and so does HTCondor. Sparse selections use independent jobs
where native arrays are not applicable. Array tasks receive:

- `ROTARI_ARRAY_TASK_ID`: current task number
- `ROTARI_ARRAY_FIRST`: first task number
- `ROTARI_ARRAY_LAST`: last task number
- `ROTARI_ARRAY_SIZE`: total task count

Only array tasks have them. If a task itself runs `rotari run`, the jobs of that
run do not see the task's number; give it to them with
`--env SHARD=$ROTARI_ARRAY_TASK_ID`.

Native scheduler arrays map their index variables into these values, such as
`SLURM_ARRAY_TASK_ID`, `PBS_ARRAY_INDEX`, or `LSB_JOBINDEX`.

A task number says little about what the task does. A job can say it in a
label: write one short line to the file `$ROTARI_LABEL_FILE` names, at any
time, and rewrite it as the job goes on:

```sh
# train.sh, run as: rotari add --array 0-149 -e slurm ./train.sh
set -- $(sed -n "$((ROTARI_ARRAY_TASK_ID + 1))p" params.txt)
echo "lr=$1 seed=$2" > "$ROTARI_LABEL_FILE"
python train.py --lr "$1" --seed "$2"
```

`show` lists the label in a LABEL column, `show JOB` prints `Label:`, and
`jobs --format %l`, the JSON outputs, the Web run page, and failure groups
show it too; `show --filter-label 'lr=0\.1'` selects jobs by it. Each attempt
has its own label, so a retried task can say something else; a carried job
shows the label of the attempt that produced it. Rotari shows only the first
line, without control characters or escape sequences, and at most 200 bytes.
Use a regular file: a FIFO or other non-regular file is shown as unreadable,
and rotari does not wait for a FIFO writer.
With SSH, a label is seen only when the remote host shares the state
directory: elsewhere the file's directory does not exist there, so write it
as `echo ... > "$ROTARI_LABEL_FILE" 2>/dev/null || true` in a script that may
run on such a host.

Registering many tasks and running them all at once are separate choices.
Add `--array-concurrency N` to run at most N tasks of the array at a time;
the others wait and start as running tasks finish:

```sh
rotari add --job-name gss --array 0-149 --array-concurrency 25 -e slurm ./gss.sh
rotari change --job-name gss --array-concurrency 10      # or --clear-array-concurrency
```

The limit holds on every executor. Slurm and LSF receive it with the native
array (`--array=0-149%25`, `rotari[0-149]%25`) and start the waiting tasks
themselves. Local, SSH, SGE, HTCondor, and PBS jobs, and arrays that are not submitted as
one native array, get their tasks one at a time from rotari, which holds each
task until the array has room; other jobs do not wait behind them. A retried
task is submitted on its own and counts against the same limit; it may start
just before the scheduler starts another task of the native array, so with
retries the count can briefly exceed N. The limit is separate from
`--batch-concurrency` and `--<executor>-concurrency`, which do not count native
arrays (see [Concurrency and scheduler load](EXECUTORS.md#concurrency-and-scheduler-load)).

Register a matrix as independent jobs by repeating `--matrix`:

```sh
rotari add --job-name train \
  --matrix python=3.10,3.11 \
  --matrix cuda=cpu,cuda \
  ./train.sh
```

This registers the Cartesian product as four jobs named like
`train-python3.10-cudacpu`. Each job receives its values as environment
variables. Matrix jobs can be combined with `--array`; the array is applied to
each matrix combination. `--depends-on train` waits for every combination if
`train` is the matrix's `--job-name`. Repeat
`--matrix-exclude KEY=VALUE[,KEY=VALUE...]` to omit matching combinations; all
assignments in one rule must match, and separate rules are alternatives. The
option requires `--matrix`. Workflow export retains exclusions, and manifests
accept the equivalent `matrix_exclude` list. If `copy`, `remove`, or `change`
later touches only part of a matrix, dependencies on it are rewritten to the
remaining combination names.

## Dependencies and stages

Use `--depends-on NAME` to wait for a prerequisite job or stage to succeed.
Repeat it to require multiple prerequisites:

```sh
rotari add --job-name prepare ./prepare.sh
rotari add --job-name train --depends-on prepare ./train.sh
rotari run
```

For a barrier between batches, put jobs in a stage and depend on that stage.
Jobs in a stage run concurrently; the dependent job starts only after every
stage member succeeds:

```sh
rotari add --stage prepare ./prepare-data.sh
rotari add --stage prepare ./prepare-config.sh
rotari add --job-name train --depends-on prepare ./train.sh
rotari run
```

A job name and stage name cannot be the same within one queue. An array job's
name represents all its tasks, like a stage name.

A prerequisite can also be named by its job ID, which `add` prints. This
works for jobs without a name, and survives renaming the prerequisite with
`change --job-name`:

```sh
rotari add ./prepare.sh          # added project=default job_id=a1b2c3d4e …
rotari add --depends-on a1b2c3d4e ./train.sh
```

An array's ID stands for all its tasks, as its name does; a matrix member's ID
stands for that member only. A single task's ID (such as `a1b2c3d4e-3`) is
refused: depend on the whole array, or use `--depends-on-task`. So that each
value has one reading, a job, stage, or matrix name cannot be another job's
ID. `show JOB` prints an ID dependency with the job's name after it, as
`a1b2c3d4e (prepare)`. `remove` refuses a job that another job names by its ID,
as it does one named by its name. `copy` keeps a dependency on a copied job's
ID, following the job to its new ID if the destination already holds that ID.
`export` writes an ID dependency as the job's name, since `import` gives jobs
new IDs, and refuses one on a job without a name.

Use `--depends-on-finished`
for aggregation or cleanup that should run after prerequisites finish,
whatever their result:

```sh
rotari add --stage sweep --matrix LR=0.1,0.01 python train.py
rotari add --job-name collect --depends-on-finished sweep python collect.py
rotari run
```

The dependent waits while a failed prerequisite still has `run --retry`
attempts left, and runs after prerequisites are blocked or cancelled. A later
`run --failed` or `retry` that re-executes a prerequisite also re-executes such
dependents so their output reflects the new results. A name cannot be listed
in both dependency options. `show` lists these prerequisites as
`finished:NAME`; use `change --depends-on-finished` or
`--clear-depends-on-finished` to edit them.

### Task-to-task dependencies

`--depends-on NAME` on an array or matrix waits for all of NAME. When two
arrays split the work the same way, or two matrices share a parameter, use
`--depends-on-task NAME` instead: each task waits only for its counterpart.

```sh
# asr[i] waits for gss[i] only.
rotari add --job-name gss --array 0-149 ./gss.sh
rotari add --job-name asr --array 0-149 --depends-on-task gss ./asr.sh

# eval-lr0.1 waits for train-lr0.1 only.
rotari add --job-name train --matrix lr=0.1,0.01 ./train.sh
rotari add --job-name eval  --matrix lr=0.1,0.01 --depends-on-task train ./eval.sh
```

| This job | NAME | Each task waits for |
| --- | --- | --- |
| array | array with the same task IDs | the task with the same ID |
| matrix | matrix sharing at least one key | every member with the same values of the shared keys |
| matrix of arrays | matrix of arrays, as both rules above | the same values and the same task ID |

So if `train` is `lr × seed` and `eval` is `lr` only, `eval-lr0.1` waits for
both `lr=0.1` members of `train`. Anything else is refused when the job is
added or changed (if NAME is already queued) and again when a run starts: a
single job on either side, arrays with different task IDs, matrices with no
shared key, a member with no counterpart (for example one left out by
`--matrix-exclude`), or an array against a matrix without arrays. The error
suggests `--depends-on NAME`, which waits for all of NAME.

A failed counterpart blocks only the tasks that depend on it; the other tasks
go on. `--depends-on-task-finished NAME` waits for the counterparts to finish,
whatever their result. Both may be repeated and combined with `--depends-on`
and stages, but one name cannot be both a task and a whole-job dependency.
`show` lists the dependency as `task:NAME` (`finished:task:NAME`) on the
queue, and each task's counterparts, such as `gss[7]`, in `show --wide`,
`show JOB`, `show --json`, and `/api/run`. Edit them with
`change --depends-on-task`, `--clear-depends-on-task`, and the `-finished`
pair. A rerun that re-executes a counterpart re-executes its dependent tasks
too; see [Choosing which jobs rerun](RECOVERING.md#choosing-which-jobs-rerun).

Dependent tasks become ready one at a time, so on Slurm, PBS, and LSF they are
submitted as separate jobs rather than one native array;
`--batch-concurrency` and the submission spacing still limit the load on the
scheduler.

Select one stage or matrix with `show --stage NAME` or `show --matrix NAME`.
The same selectors work with `change`, `remove`, `copy`, `run`, and `retry`.

## Tags

A tag is a `KEY=VALUE` note on a job, such as the idea an experiment tests:

```sh
rotari add -p sweep --tag idea=I-14 --tag owner=kamo python train.py
rotari change -p sweep --job-name train --tag idea=I-15   # set or replace one key
rotari change -p sweep --job-name train --clear-tag owner # remove one key
rotari show -p sweep --filter-tag idea=I-15
```

A key is up to 64 ASCII letters, digits, `_`, `-`, or `.`; a value is trimmed
and must then be 1 to 200 characters, without control characters. Giving a key twice,
or setting and clearing the same key in one `change`, is refused. Tags are
not part of a job's definition or fingerprint: changing them does not make a
job count as changed for `--filter-changed`. `copy` and
[workflow manifests](WORKFLOW_MANIFESTS.md#tags) keep them.

`show JOB` prints them as `Tags:`, `show --wide` adds a TAGS column,
`show --json` and the Web UI's job tables give them, and notifications can
include them as the `tags` field. `--filter-tag KEY=VALUE`, which may be
repeated, selects the jobs that have every given tag. Every command that takes
`--filter-command` takes it, such as `show`, `run`, `retry`, `copy`,
`change`, `remove`, and `cancel`.

## GPU counts

Each attempt records its GPU count and source as `gpus` and `gpus_source` in
`status.json`. The wrapper detects the count from the job's environment,
taking the first source it can identify:

| `gpus_source` | Count |
| --- | --- |
| `slurm` | `SLURM_GPUS_ON_NODE` × `SLURM_JOB_NUM_NODES`; 0 in a Slurm job that has neither it nor `CUDA_VISIBLE_DEVICES` |
| `pbs_gpufile` | the lines of Torque's `PBS_GPUFILE`, one per GPU on every node; 0 when the file is missing |
| `cuda_visible_devices` | the entries of `CUDA_VISIBLE_DEVICES`, as OpenPBS's cgroups hook, LSF, HTCondor, or a local setup gives it; 0 when it is empty, `NoDevFiles`, `-1`, or HTCondor's `10000` |

A local job reads none of the scheduler variables, so a local job started
inside a scheduler allocation does not record the allocation's GPUs as its
own; with several local jobs at once, each would otherwise claim all of them.
Its count is `CUDA_VISIBLE_DEVICES` when the job's own environment sets it
(for example with `--env`), or when no Slurm, PBS, LSF, SGE, or HTCondor allocation
encloses it, and otherwise its `--assume-gpus` fallback. The job still sees
the variables it inherits.

Otherwise the count is unknown, and the attempt records none. That is the
case on OpenPBS without its cgroups hook, on SGE, for a local job without
`CUDA_VISIBLE_DEVICES`, and when `CUDA_VISIBLE_DEVICES` would be the source
but the job runs on more than one host, since it lists one node's GPUs only.
The count is never guessed from executor options such as `--gres=gpu:2`.

`add --assume-gpus N`, from 0 to 100000, supplies a fallback only when the
wrapper cannot detect a count; the attempt records it as `assumed`. Detected
counts take precedence. `--assume-gpus` does not reserve GPUs: request them
from the scheduler separately, for example with `--executor-option`:

```sh
rotari add -p sweep -e pbs --executor-option="-l select=1:ngpus=2" --assume-gpus 2 python train.py
rotari change -p sweep --job-name train --assume-gpus 4      # replace the fallback
rotari change -p sweep --job-name train --clear-assume-gpus  # detect it again
```

The job sees the resolved count as `ROTARI_GPU_COUNT`, or an empty value when
it is unknown. The wrapper-only `ROTARI_ASSUMED_GPU_COUNT` is removed before the command
starts. Inherited values of either variable do not pass through to the job.
Like tags, the fallback is not part of a job's definition, so changing it
does not make a job count as changed for `--filter-changed`; `copy` and
[workflow manifests](WORKFLOW_MANIFESTS.md#gpu-counts) keep it. The
[SSH executor](EXECUTORS.md#ssh-executor) does not detect GPUs; give its jobs
`--assume-gpus` to record a fallback count.

`show JOB` prints a queued job's fallback as `Assumed GPUs: 2`, and an
attempt's resolved count as `GPUs: 2 (slurm)`; before the attempt records a
count, the fallback is shown as `GPUs: 2 (assumed)`. The attempts table gains
a GPUS column once an attempt has recorded a count. `show --json` and
`/api/run` give the job's fallback as `gpus` and each attempt's resolved
`gpus` and `gpus_source`, and the Web UI's run page has a GPUs column.

The count is what the job was allocated, read from its environment, not
whether its process can use the GPUs. To stop a job that cannot, put
[`rotari probe`](#checking-what-a-job-can-use-with-rotari-probe) in front
of its command.

## CPU allocation and core-hours

CPU core-hours measure allocated CPU capacity over elapsed time, not CPU
utilization: allocated cores multiplied by wall seconds and divided by 3600.
The wrapper records Slurm's `SLURM_JOB_CPUS_PER_NODE` total (including
compressed multi-node forms such as `72(x2),36`), LSF's
`LSB_DJOB_NUMPROC`, and the `Cpus` of an HTCondor job's slot. PBS/Torque and SGE values are left unknown because the
available per-node or slot values do not prove a portable job-wide CPU-core
total. Local and SSH jobs are also unknown unless given an explicit fallback,
even when a local job runs inside a Slurm, LSF, or HTCondor allocation, whose counts are
the allocation's, not the job's.
Thread settings, visible host CPUs, affinity, and executor options are not
used to guess an allocation.

`add --assume-cpus N`, from 1 to 100000, supplies an accounting fallback only
when the wrapper has no verified count. A detected count takes precedence.
The option does not reserve CPUs, change scheduler requests, or affect
`--filter-changed`; `change --assume-cpus` replaces it and
`change --clear-assume-cpus` removes it. The job sees the resolved count as
`ROTARI_CPU_COUNT`, empty when unknown; the attempt stores `cpus` and
`cpus_source` in its `status.json`. `rotari usage` computes CPU core-hours
only for recorded counts and reports unknown counts and their wall time
separately. See [workflow manifests](WORKFLOW_MANIFESTS.md#cpu-counts) for
`cpus` and `matrix_cpus`.

## Automatic retries

`run --retry N` retries failed jobs in the same run, up to N additional
attempts. This is separate from `rotari retry`, which starts a new run after
one has finished; see [Recovering failed runs](RECOVERING.md).

```sh
rotari run --retry 2   # allow two additional attempts
rotari run --retry -1  # retry until success or cancellation
```

The default is `0`; without `--retry`, each failed job is attempted once.
Explicitly cancelled jobs are not retried. A failed job is retried as soon as
it fails, without waiting for other jobs in the run.

A job's own `--retry` replaces the run's limit; `0` disables retries for that
job. Clear it to use the run's setting again:

```sh
rotari add --retry 3 ./download-data.sh
rotari add --retry 0 python evaluate.py
rotari change -p sweep --job-name download --retry 5
rotari change -p sweep --job-name download --clear-retry
```

Space retries out with `--retry-delay`, multiply each delay with
`--retry-backoff`, and cap it with `--retry-max-delay`:

```sh
rotari add --retry 4 --retry-delay 30s --retry-backoff 2 \
  --retry-max-delay 5m ./download-data.sh
```

The delay settings apply to run-level and job-level retries. Cancelling the
run or the job stops its pending retries at once, without waiting out the
rest of the delay. A job waiting out its delay is
unfinished and `pending` for job control, so `cancel --job-name`, `--stage`,
`--matrix`, `--filter-state pending`, and an array's cancel select it.

### Retrying only some failures

By default every failure is retried while the limit allows. When some
failures will fail the same way again (bad input, a missing file, a bug),
say which to retry and which to stop on:

```sh
# The script exits 3 for bad input: do not retry that.
rotari add --retry 2 --no-retry-on exit:3 ./asr.sh
# Retry only node trouble and timeouts.
rotari run --retry 1 --retry-on kind:signal --retry-on kind:timeout \
  --retry-on cause:cuda-error
```

A condition is `exit:N[,N...]`, `kind:KIND`, or `cause:NAME`, with the
values of `--filter-exit-code`, `--filter-failure-kind`, and
`--filter-failure-cause` (see `rotari show --help`). A failure matching a
`--no-retry-on` condition is never retried; with `--retry-on`, only a failure
matching one of its conditions is. Both are repeatable; `--no-retry-on` is
checked first. Conditions on a job (`add`, `change`, or manifest
`retry_on` / `no_retry_on`) replace the run's for that job;
`change --clear-retry-on` removes them.

Prefer exit codes your job sets on purpose: they are deterministic. Kinds
and causes may come from rotari's log diagnosis, a heuristic whose rules can
change between rotari versions; when the log cannot be read, such a
condition cannot be checked, and rotari says so instead of guessing.

A failure a condition stopped is final at once: `show JOB` says
`Retry skipped: no-retry-on exit:3`, `show --json` and the Web API carry it as
`retry_skipped`, and jobs waiting with `--depends-on-finished` start without
waiting for a retry.

## Job timeouts

Set a timeout when adding or changing a job:

```sh
rotari add --timeout 2h python train.py
rotari change -p sweep --job-name train --timeout 3h
rotari change -p sweep --job-name train --clear-timeout
```

The limit starts when execution begins, not when a scheduler accepts the job.
At timeout, rotari sends SIGTERM, waits 30 seconds, then sends SIGKILL. The job
fails with exit code 124 and an error such as `timed out after 2h0m0s` in its
log. A timeout is an ordinary failure for `run --retry`, `retry`, and
`--depends-on`; it works across executors and is independent of scheduler
walltime options such as Slurm `--time`.

## Pending limits

A job that should not wait long for a busy cluster can be given up on:

```sh
rotari add -e slurm --pending-limit 30m python check.py
rotari change -p sweep --job-name check --pending-limit 1h
rotari change -p sweep --job-name check --clear-pending-limit
```

If the scheduler has not started the job 30 minutes after rotari submitted
it, rotari cancels it (`scancel`, `qdel`, `bkill`, or `condor_rm`) and the job fails with
`the scheduler did not start the job within its pending limit of 30m;
rotari cancelled it`, on no host. Time the job waits in rotari before it is
submitted, such as for a concurrency limit or a dependency, does not count.
A job that starts in time runs normally. The limit is 1m to 720h, and only
a job with its own Slurm, PBS, LSF, Grid Engine, or HTCondor executor takes it, from
`-e`, a profile, or the configured executor: `add` refuses it otherwise,
since a job with no executor of its own could run on `local`, and `change`
refuses to move such a job to `local` or `ssh`.

## Files two jobs both wrote

A script that builds its output name itself, such as
`results/summary_e72.json` from a constant, can overwrite another
experiment's results when it is reused for a new one. `--watch-dir` records
the files each attempt actually changed and warns when another job wrote one
of them:

```sh
rotari run -p sweep --watch-dir results
```

or, for every run and retry of a workspace, in `.rotari.toml`:

```toml
[run]
watch-dir = ["results"]
```

A relative directory is under each job's working directory; the option may
be repeated. Just before the command starts, the job's wrapper makes a marker
file in the attempt directory; when the attempt ends, by exit, failure,
timeout, or cancel, it lists the files in the directories that are newer than
the marker in the attempt's `written.txt`, stopping after 10,000. This runs
on the job's host with `find`, so it needs no extra software there and sees
writes on shared filesystems such as NFS. SSH jobs are not watched, and runs
started from the Web UI or MCP do not take the option.

When a job ends, rotari compares its files with those of every job of the
basedir's projects in the last 30 days. If another job wrote one of them, the
run prints a warning, the job is still a success:

```text
WARNING: files written by job e115 (rotari show -j att_... --artifacts):
  overwrote 2 files written by job e72 (project sweep, run 20261210-...; rotari show -p sweep -j att_...): /work/results/rows_e72.json, /work/results/summary_e72.json
```

When the two jobs ran at the same time, the warning says the files were
written "while both ran", since neither listing can tell who wrote them. The
same work run again (a retry, or a job with the same command, environment,
and working directory) is not reported. `show` of the job and of its run
repeat the warning as `Written files:` lines, `show -j JOB --artifacts` lists
the files under "Written by this attempt", marking with `!` those another job
wrote, and `show --json`, the Web UI, and the `job.finished` notification
carry them as `written_overlaps` in the job's result. A job lists at most the
10 most recent other attempts that wrote its files and counts the rest, as
`and 3 more jobs' attempts wrote files this attempt wrote`
(`written_overlaps_omitted` in JSON), so a run whose jobs all write one
shared file keeps a small summary.

## Expected outputs in ordinary runs

Opt in when a successful exit should normally produce output, so a stale
skip marker cannot make missing work go unnoticed:

```sh
rotari run -p sweep --watch-dir results --expect-written 'results/**/*.csv'
rotari retry -p sweep --watch-dir results --expect-written 'results/**/*.csv'
```

Or set defaults for the workspace:

```toml
[run]
watch-dir = ["results"]
expect-written = ["results/**/*.csv", "results/summary.json"]
```

Repeat `--expect-written` for more patterns. Each executed job, array task,
or matrix member must write at least one match for **every** pattern in its
final successful attempt. Patterns are relative to that job's working
directory, or absolute; `**` and alternatives such as `*.{csv,tsv}` work as
in smoke expectations. Quote shell globs. A stale existing file, or a file
written only by an earlier failed attempt, does not count. Carried results
keep their original warnings and are not checked again.

Relative patterns also recognize existing directory symlink aliases in
watched paths. Matching still uses the saved written list; recorded files
need not remain on disk.

Missing matches produce a warning, **not a failure**. Exit codes, dependency
release, `--failed`/`--success` selection, and retry behavior remain unchanged.
For a required failure, validate output inside the job and exit nonzero.
Missing or incomplete written listings also explain why the check could not
be completed; an existing file alone is never used as substitute evidence.

Progress and `show` display the warning. `show --json` and the Web API keep
the unmatched patterns in each job result's `missing_written` and inspection
problems in `written_error`; the job table and Artifacts view display them.
[Notifications](NOTIFICATIONS.md#events-and-fields) can include
`missing_written` when `job_success = true`.

The option requires `--watch-dir` and refuses selected SSH jobs before a
run starts. Web and MCP run-start forms do not take these options, but their
result views retain the warnings. Directory watching is based on modification
times, not process-level attribution: concurrent jobs should use separate
working directories or job-specific output paths. Cached/no-output jobs are
unchanged unless you opt in.

With `--smoke`, this option warns in both the trial and the real run started
by `--then-run`. It does not replace `[smoke].expect_written`, which remains
the strict trial gate described below.

## Declaring outputs on a job

The run-level `--expect-written` above applies the same warning pattern to
every executed job. When jobs produce different files, put the declaration on
each job instead:

```sh
EXP_ID=I-24
rotari add -p sweep --job-name "train-$EXP_ID" --env "EXP_ID=$EXP_ID" \
  --expect-written 'results/$EXP_ID/metrics.csv' \
  --require-written 'results/$EXP_ID/summary.json' -- python train.py
```

`add --expect-written PATTERN` warns when a successful attempt does not write
a match. `add --require-written PATTERN` makes a missing match a job failure;
each pattern is checked separately on every array task and matrix member.
Patterns expand from exactly these variables: the job's `--env` and matrix
variables, `$ROTARI_ARRAY_TASK_ID` on an array task, and `$ROTARI_JOB_DIR`,
the attempt's own job directory. A run refuses, before it is accepted, a
pattern naming any other variable, such as `$PWD`, `$ROTARI_RUN_DIR`, or one
the job would only inherit from your shell. Patterns are relative to that
job's working directory unless absolute; the working directory is taken
literally, so glob characters in its name match only themselves. The same fields
are available on workflow manifests and Python `add()` calls. `change
--expect-written` and `--require-written` replace the corresponding lists;
`--clear-expect-written` and `--clear-require-written` clear them. A list
and clearing the same list cannot be given together, there or in the Web
change API.

When an attempt ends, the job's wrapper looks for the files each pattern can
match that changed while the command ran. It searches only where the pattern
can match: `summary.json` looks at that one name in the working directory,
`results/*/summary.json` at the directories one level below `results`, and
only a `**` pattern goes deeper. No `--watch-dir` is needed, and a file that
was already there before the attempt started does not count. At most 10,000
matching files are recorded per pattern, so a job that writes many other
files beside its declared outputs is still judged correctly; a pattern that
matches more than 10,000 files may be judged missing, with the reason shown.
A pattern may use `$ROTARI_JOB_DIR` only at its start. Each declaration's
literal directory, such as `results` above, is also watched as
`--watch-dir` would, so [overwrite warnings](#files-two-jobs-both-wrote)
cover it; a pattern in the working directory itself adds nothing. Only the
jobs a run executes are checked; a queued job the run's selection leaves out
is not. Declarations on SSH jobs are refused because SSH does not record the
files written by an attempt. These checks work the same for Web and MCP
starts.

A required-output miss fails the attempt before dependencies and retry rules
are evaluated. Ordinary retry limits apply; use
`--no-retry-on kind:missing_written` to opt out. `--depends-on` jobs wait for
the required output and are blocked on a miss, while `--depends-on-finished`
jobs still run. `retry --failed` selects the failed job. `show` and
`show --artifacts` identify the missing required patterns; JSON and the Web
API expose them as `required_written_missing`. Warning-only job patterns
remain successful and appear as `missing_written`.

Rotari warns, but does not prevent queue changes or runs, when declarations
may name the same output. Add/change/import compare with queued declarations
and recent explicit declarations in other projects of the same basedir;
`check` and run previews also report collisions. Run planning can resolve
relative paths from the run's working directory, and previews compare
absolute declarations with the recent written-files index. Different globs
whose intersection cannot be established are not reported as safe or
colliding.

`rotari run --help` and `rotari retry --help` summarize these checks and point
to `rotari config --notifications` for coordinator-side finish hooks.

## Checking paths on the node before a job starts

A node that cannot see a shared file system, such as a mount that is
missing on one Slurm node, fails every job placed there, often in ways that
take time to trace back to the node. `add --require-readable PATH` makes the
job's wrapper check, on the node and before the command starts, that `PATH`
can be read; a directory must also be searchable:

```sh
rotari add -e slurm --require-readable /shared/data \
  --require-readable config/train.yaml -- python train.py
```

The option is repeatable. `PATH` is used as given: `~` and `$VAR` are not
expanded, and a relative path is relative to the job's working directory.
Empty paths and paths with a NUL or newline are refused. Before the paths,
the wrapper also changes to the job's working directory, on every job,
whether or not it has `--require-readable` paths.

Both checks run after the attempt has recorded its host and start time, so a
failed check is recorded like any other failure of that attempt instead of
leaving it without a status. When a check fails, the command never runs, the
attempt fails with exit code 1, the job's stderr log ends with
`rotari: required path is not readable on HOST: PATH` (or
`rotari: working directory is not accessible on HOST: DIR`), and the result's
error is `required path not readable on HOST: PATH` (or
`working directory not accessible on HOST: DIR`). `show JOB` lists the
attempt as `failed (exit 1, unreadable_path)` with its host, and its
diagnosis quotes the error; `show --json` gives the error as the attempt's
`message`. The failure kind is `unreadable_path`, so
`--filter-failure-kind unreadable_path`, `--no-retry-on kind:unreadable_path`,
and the log diagnosis rule "Required path not readable on the node" select
it. `rotari lineage RUN` groups these failures, lists the hosts they happened
on, and suggests avoiding those nodes; on Slurm, retry with
`--executor-option=--exclude=NODE`, where the suggestion gives NODE as Slurm
names the node (recorded from `SLURMD_NODENAME`), which can differ from a
fully qualified hostname that sbatch rejects. Ordinary retries apply and may
land on the same node again.

`change --require-readable PATH` replaces a queued job's list and
`change --clear-require-readable` clears it. The list is also available as
`require_readable` in workflow manifests, Python `add()` and `change()`
(`clear_require_readable=True`), MCP `add`, and the Web change API
(`require_readable`, `clear_require_readable`). It is not part of the job's
fingerprint, so changing it does not make the job count as changed. Every
executor runs the check, array tasks included; for SSH jobs, rotari reads the
error from the last line of the attempt's stderr, and the host is the SSH
target.

The check has limits:

* The job's own directory under the basedir, where the wrapper records its
  status, must be reachable from the node. If the basedir is itself on the
  missing file system, the attempt cannot record anything there; see
  [Recovering from failures](RECOVERING.md) for jobs that never report.
* A mount that hangs, rather than failing, can block the check; the job's
  timeout and cancellation still apply to the wrapper, but a process stuck in
  the kernel may not end until the mount answers.
* The check uses the permissions of the job's user. A job running as root
  passes `test -r` for any existing path.

## Checking what a job can use with `rotari probe`

A job can start on a node where it cannot use what it needs and still not
fail: a training script that finds no usable CUDA device may fall back to the
CPU and run for hours. `rotari probe` reports what the calling process can
use on its host and, given requirements, exits 1 when one is not met. Put it
in front of the job's command:

```sh
rotari add -e slurm --executor-option=--gres=gpu:1 -- \
  'rotari probe --require-gpus 1 --require-free /scratch=50G && python train.py'
```

or submit it alone to look at a node:

```sh
rotari add -e slurm --executor-option=--gres=gpu:1 -- rotari probe
```

It reports:

- **cpus**: the CPUs the process may run on (its affinity on Linux), and the
  cgroup CPU quota when one is set.
- **memory**: the host's total, the cgroup memory limit when one is set, and
  the smaller of the two as usable.
- **gpus**: the NVIDIA devices `nvidia-smi` lists, narrowed by
  `CUDA_VISIBLE_DEVICES` when it is set, as the CUDA runtime reads it, each
  with its driver version and PCI bus address, which the driver's error
  messages name; the newest CUDA version the driver supports
  (`CUDA Version` in `nvidia-smi -q`); and the `/dev/nvidia*` device files.
- **disks**: for the working directory, `TMPDIR` (or `/tmp`), and each
  directory named by `--path`, `--require-free`, or `--require-writable`:
  the file system type, free space and inodes, and whether it is mounted
  read-only. The named directories are also write-checked: a small file
  whose name starts with `.rotari-probe-` is created, written, synced, and
  removed. The working directory and `TMPDIR` are only read.

The requirements are:

| Option | Met when |
| --- | --- |
| `--require-gpus N` | at least N GPUs are usable |
| `--require-cuda VERSION` | the driver supports CUDA VERSION or newer, such as `12.1` |
| `--require-cuda-init` | CUDA starts and finds a device |
| `--require-cpus N` | at least N CPUs are usable, after the cgroup quota |
| `--require-memory SIZE` | the usable memory is at least SIZE |
| `--require-free DIR=SIZE` | DIR is writable and has at least SIZE free |
| `--require-writable DIR` | DIR is writable |
| `--require-readable PATH` | PATH, a file or directory, can be read; a directory can also be searched |

Sizes are whole numbers with an optional `K`, `M`, `G`, `T`, or `P` suffix
for powers of 1024, such as `50G`. `DIR` is used as given: `~` and `$VAR`
are not expanded, and a relative path is relative to the working directory.
`PATH` is used in the same way. The `--require-free`, `--require-writable`,
and `--require-readable` options and `--path` may be repeated.

A fact that cannot be determined is reported as unknown, never as zero, and
a requirement on it is not met: without `nvidia-smi` on `PATH`,
`--require-gpus` fails, naming the missing source. `nvidia-smi`, the start of
CUDA, and each directory and path get `--timeout` (default 10s) to answer, so a hung network file
system is reported as `timed out` instead of holding the job; a process stuck
in the kernel may still not end until the mount answers.

`--require-cuda-init` shows what the other GPU options do not: `nvidia-smi`
can list a good GPU while CUDA does not start with it, as when another GPU
of the node or its driver is at fault. The probe loads the driver's
`libcuda.so.1` in a process of its own and calls `cuInit`, which usually
takes about a tenth of a second. It needs `python3` on `PATH`; without it
the requirement is unknown and so not met. It does not test your job's own
CUDA libraries, nor run anything on the GPU.

The report goes to stdout, or with `--json` as a JSON document. Each
requirement that is not met adds a line to stderr:

```text
rotari probe: requirement not met: gpus >= 1: 0 usable
```

so the job's log ends with it, and the local diagnosis
"Probe requirement not met on the node" names it; `rotari lineage` groups
such failures under that cause with the hosts they happened on. `rotari probe` reads no configuration, basedir, or
project, so it works inside any job on any node where its binary can run.

Some shortfalls are the same on every node, so moving the job to another
node does not help. The probe notes them at the end of the line, and gives
them a `scope` in the JSON report:

- `--require-gpus` beyond the GPUs allocated to the job, when
  `--allocated-gpus N` gives that count (scope `allocation`):
  `gpus >= 2: 1 usable (the job's allocation has 1 GPU, the same on every node)`.
  The job asked the scheduler for too few GPUs; a job wrapper passes the
  count itself (see below).
- `--require-free` on a network file system (nfs, cifs, smb2, lustre, gpfs,
  beegfs, ceph, or panfs), which every node sees with the same free space
  (scope `shared`):
  `free /data >= 1 TiB: 300 GiB free (a shared nfs file system, the same on every node)`.

Such a line gets the diagnosis "Probe requirement not met on any node",
which suggests requesting more GPUs, freeing space, or lowering the
requirement instead of avoiding the node. A shortfall within the
allocation, a missing or unwritable directory, or a local file system may
be the node's own and has no note.

### Checking requirements before a job starts

Instead of writing `rotari probe` into the command, give the requirements to
`add`, and the job's wrapper runs the probe on the node before the command:

```sh
rotari add -e slurm --executor-option=--gres=gpu:1 \
  --require-gpus 1 --require-free /scratch=50G -- python train.py
```

`--require-gpus N` asks for at least N usable GPUs, and repeatable
`--require-free DIR=SIZE` for a writable `DIR` with at least `SIZE` free,
once per directory, as `rotari probe` checks them. The wrapper runs the
probe after recording the attempt's host and start time and after the
checks of [`--require-readable`](#checking-paths-on-the-node-before-a-job-starts),
in the job's working directory and environment, so a relative `DIR` is
relative to the working directory. The probe's report is saved in the
attempt as [above](#saved-probe-reports) and its stderr goes to the job's.

The wrapper runs the rotari binary that runs the run, by its absolute path,
never a `rotari` found on `PATH`, so the binary that checks is the one that
planned the run. A job with these options therefore needs that binary at
the same path on its node: on a cluster, install rotari on a shared file
system. Jobs without them need no rotari on the node.

When a requirement is not met or cannot be checked, or the binary cannot be
run, the command never runs: the attempt fails with exit code 1, the job's
stderr log ends with `rotari: requirement not met on HOST: DETAIL`, and the
result's error is `requirement not met on HOST: DETAIL`, where `DETAIL` is
the first requirement the probe found not met, such as
`gpus >= 1: 0 usable`, or `cannot run PATH to check the requirements`.
`show JOB` lists the attempt as `failed (exit 1, unmet_requirement)` with
its host. The failure kind and cause are `unmet_requirement`, so
`--filter-failure-kind unmet_requirement` and
`--no-retry-on kind:unmet_requirement` select it, and `rotari lineage RUN`
groups these failures with their hosts and suggests excluding those nodes
on retry, as for `unreadable_path`.

For `--require-gpus`, the wrapper also passes the probe the number of GPUs
it detected as allocated to the job (the count `show` lists under GPUs,
from Slurm, `PBS_GPUFILE`, or `CUDA_VISIBLE_DEVICES`; not one from
`--assume-gpus`) as `--allocated-gpus`, also under `--env-mode NONE`, which
hides those variables from the probe. A job that asked for fewer GPUs than
it requires then fails with the allocation's note, as in
`gpus >= 2: 1 usable (the job's allocation has 1 GPU, the same on every node)`,
and a job given none says `has 0 GPUs`. For those failures, and for
`--require-free` short on a shared file system, `rotari lineage` names no
node to exclude and suggests requesting more GPUs in the executor options,
such as `--gres=gpu:2` on Slurm, freeing space, or lowering the requirement
with `change`; in a group with other failures, only those failures' nodes
are named for `--exclude`.

`change --require-gpus N` and `change --require-free DIR=SIZE` replace a
queued job's count and list, and `--clear-require-gpus` and
`--clear-require-free` clear them. They are also `require_gpus` and
`require_free` in workflow manifests, Python `add()`, MCP `add` and `change`, and the Web
change API (with `clear_require_gpus` and `clear_require_free`), and keys
of [executor profiles](CONFIGURATION.md#executor-profiles). They are not
part of the job's fingerprint. A [smoke trial](#smoke-runs) checks them
unchanged, so a trial sent to a partition without GPUs fails
`--require-gpus` with the allocation's note, which says correctly that the
job cannot run there. For
SSH jobs, rotari reads the error from the last line of the attempt's
stderr, as for `--require-readable`.

### Saved probe reports

Inside a job, `rotari probe` also saves its report, the same document as
`--json`, in the attempt's job directory (`ROTARI_JOB_DIR`), under
`probes/`, one file per probe, so a job that probes more than once keeps
every report in order. `rotari show JOB` gives the shown attempt's verdict
and reports ([Inspecting runs](INSPECT.md#details-show)), `show --json` and
`/api/run` carry them in each attempt, the Web run page shows them in its
Probe column ([Web UI](WEB.md#what-you-can-do)), and `rotari bugreport`
includes them. An attempt keeps at most 20 reports of at most 256 KiB each.

Saving is secondary to the check: when the job directory cannot be written
or is not an attempt's (an [SSH](EXECUTORS.md#ssh-executor) job's job
directory is on the coordinator's host, not the remote one), `rotari probe`
prints a `WARNING: rotari probe: the report is not saved in the attempt:`
line on stderr and its exit code still follows the requirements alone.
Outside a job, where `ROTARI_JOB_DIR` is not set, nothing is saved.

It has limits:

* It does not prove that CUDA initializes: rotari does not load CUDA, so
  a framework's own check, such as `torch.cuda.is_available()`, stays with
  the job. `--require-cuda` compares the driver's supported version with
  the one you give, such as the CUDA version your PyTorch build names; it
  cannot see which CUDA runtime the job's environment holds.
* Only NVIDIA GPUs are counted, and a MIG instance in
  `CUDA_VISIBLE_DEVICES` leaves the count unknown.
* Free space is what the file system reports; a user quota that is
  stricter is not seen.

### Probing hosts: `probe-hosts`

A job probes only the node it lands on, so many nodes have no report.
`rotari probe-hosts` sends `rotari probe` to the nodes you name, one job
pinned to each, as a run of the state directory's `probe-hosts` project.
It submits with `--executor`, else the [configured executor](CONFIGURATION.md),
else `local`:

```sh
rotari probe-hosts -e slurm --partition gpu --require-gpus 1 --path /tmp --dry-run
rotari probe-hosts -e slurm --partition gpu --require-gpus 1 --path /tmp
rotari probe-hosts -e slurm --hosts gpu01,gpu07 --require-free /scratch=50G
rotari probe-hosts -e pbs --queue gpu --require-gpus 1
rotari probe-hosts -e ssh --hosts ws01,ws02 --executor-option=-oConnectTimeout=10
rotari probe-hosts -e local
```

The rest of this section is about Slurm until
[PBS, LSF, Grid Engine, and HTCondor](#probing-on-pbs-lsf-grid-engine-or-htcondor) and
[ssh and local](#probing-over-ssh-or-locally).

```text
Probing 2 hosts: gpu01, gpu02
Skipped 2: gpu03 (drain), gpu04 (down*)
At most 2 at once, each removed by Slurm if not started within 10m0s.
Started run 20261224-093012-1a2b3c4d of project probe-hosts in /home/me/.local/state/rotari; follow it with rotari wait 20261224-093012-1a2b3c4d, and read the facts with rotari host-report.
```

- **Targets:** `--partition` probes every node of the partition, and
  `--hosts` the nodes named, each submitted to the default partition when
  that has it and otherwise to the first partition that does and is up.
  `--partition gpu,cpu` takes several
  partitions in that order: a node in both is probed once, submitted to
  `gpu`, the first that lists it. `--exclude-hosts gpu03,gpu07` leaves
  hosts out (each must be among those listed). `sinfo` gives their states:
  a node that is down, drained or draining, failing, powered down, not
  responding (`*`), excluded, or that `sinfo` does not list (`unknown`) is
  skipped and named, here and in the run's note.
- **Checks:** `--require-gpus`, `--require-cuda`, `--require-cuda-init`, `--require-free`,
  `--require-writable`, `--require-readable`, and `--path`, as `rotari probe` takes them. Without
  any, a probe still reports the node's CPUs, memory, GPUs, and the working
  directory's disk.
- **Job names:** each job is named `probe-HOST`, so squeue shows it as
  `probe-gpu01 (rotari show ATTEMPT_ID)`.
- **What each job asks for:** one task, one CPU, 1G of memory, a 5-minute
  time limit, and the GPUs `--require-gpus` requires (one for
  `--require-cuda` or `--require-cuda-init` alone). `--executor-option` adds Slurm options, such as
  `--account=NAME`, or replaces one of these, such as `--mem=4G`; options
  that set where the job runs, or how long it may wait or run, are refused.
- **Not all at once:** `--probe-concurrency` (default 2) is the
  `probe-hosts` project's [shared limit](CONFIGURATION.md#shared-concurrency-limits)
  on its jobs submitted or running at once, so rounds started together share
  it, and the jobs past it wait in rotari rather than in Slurm's queue.
  probe-hosts keeps it as `[concurrency.project] total` in the project's
  `config.toml`, which each round rewrites; it refuses a config file there
  that it did not write.
- **Never left waiting:** each job is submitted with a Slurm `--deadline`
  of `--pending-limit` (default 10m) plus its time limit, so Slurm removes a
  job it could not start in time. That job fails with no host, so
  `host-report` counts it against no host.
- **Usage budgets:** probes count toward a
  [usage budget](CONFIGURATION.md#usage-budgets) like any job. Where no
  scheduler gives the counts, a probe is counted with the GPUs its checks
  need and one CPU. When a budget refuses the round, its jobs are taken back
  out of the queue.
- **Where the binary is:** each job runs this rotari binary by its absolute
  path, as a job's `--require-gpus` check does, so rotari must be at the
  same path on the nodes, such as on a shared file system. The jobs work in
  the state directory.

`--probe-concurrency` and `--pending-limit` can also come from the
environment or config, as other options do. The reports are saved in the
attempts like any probe's, so the run's page, `rotari show`, and
[`host-report`](INSPECT.md#hosts-across-runs-host-report) read them. For a
node with a possible node issue, `lineage` and `host-report` print this
command ready to run, and the Web UI has a **Probe now** button. The
project's queue must be empty when a round starts, since its run would
execute queued jobs too.

##### Probing on PBS, LSF, Grid Engine, or HTCondor

The first three take `--queue` where Slurm takes `--partition` (several,
comma-separated, a host in more than one probed in the first), or
`--hosts`:

| Executor | A queue's hosts | Usable states | Each job |
| --- | --- | --- | --- |
| `pbs` | `pbsnodes -a` nodes whose `queue` or `resources_available.Qlist` names it | free, job-busy, job-exclusive, job-sharing, resv-exclusive | `-l select=1:host=HOST:ncpus=1:mem=1gb[:ngpus=N] -l walltime=00:05:00 -q QUEUE` |
| `lsf` | `HOSTS:` of `bqueues -l QUEUE` (groups with `bmgroup`), states from `bhosts -w` | ok, closed_Full, closed_Excl | `-m HOST -n 1 -W 5 -q QUEUE [-gpu num=N]` |
| `sge` | instances `QUEUE@HOST` of `qstat -f -q QUEUE` | no state letter but `a` | `-l h_rt=0:5:0 -q QUEUE@HOST`, or `-l hostname=HOST` |
| `condor` | none: HTCondor has no queues that list hosts, so name them with `--hosts`; states from `condor_status` | Unclaimed, Claimed, Matched, Preempting, Backfill | `requirements='Machine == "HOST"' allowed_execute_duration=300 request_cpus=1 request_memory=1GB [request_gpus=N]` |

A PBS queue that no node names is refused: PBS does not otherwise say
which hosts it uses, so name them with `--hosts`. Grid Engine's GPUs are a
site's own resource, so a job asks for none unless `--executor-option`
does, such as `-l gpu=1`, and `--require-gpus` then checks every GPU the
host has. None of these schedulers removes a job still queued by itself,
so each job is added with `add --pending-limit` and rotari cancels one
not started in time ([Pending limits](#pending-limits)).

##### Probing over ssh or locally

With `-e ssh`, each `--hosts` host (less `--exclude-hosts`) gets one job
whose ssh target it is; `--executor-option` adds ssh options, such as
`-oConnectTimeout=10`. Nothing reports these hosts' states
first, so an unreachable host fails its probe, which `host-report` shows
on that host. With `-e local`, one job probes the host rotari runs on, and
`--hosts`, `--exclude-hosts`, and `--executor-option` are refused. ssh and
local jobs start at once, so `--pending-limit` is refused; each is stopped
after 5 minutes (`add --timeout`). They are given no GPUs, so
`--require-gpus` checks every GPU the host has.

#### Scheduled probes

`rotari web` submits probe-hosts rounds on a schedule, from inside the Web
server, so no other process runs for it. The schedules
of each state directory are in its `probe-hosts.toml`. Make it on the Web UI's
**Scheduled** page (**Add node probe**), or write the commented
template with

```sh
rotari config --probe-hosts           # writes probe-hosts.toml in the state directory
rotari config --probe-hosts --output - # prints the template
```

and add a schedule:

```toml
[[schedule]]
name = "gpu-nodes"
partition = "gpu"
require_gpus = 1
require_free = ["/tmp=10G"]
interval = "6h"
```

A schedule takes the same executor, targets, and checks as `rotari
probe-hosts` (`executor`, `slurm` when not given, or `pbs`, `lsf`, `sge`,
`condor`, `ssh`, or `local`; `partition`, such as `"gpu,cpu"`, on Slurm, `queue` on
PBS, LSF, and Grid Engine, or `hosts`; `exclude_hosts`,
`executor_options`, `require_gpus`,
`require_cuda`, `require_cuda_init` (`true` or `false`), `require_free`,
`require_writable`, `require_readable`, `paths`), and
`interval` (default `6h`, such as `30m` or `1d`; at least 10 minutes, and
no less than `pending_limit` plus the probes' 5-minute time limit) or `at`
(once a day, such as `"02:00"`),
`pending_limit` (default `10m`; not for ssh or local), `concurrency`
(default 2), and `enabled`
(default true). A running `rotari web` picks the file up within a minute;
no option is needed, as `--allow-exec`, which covers it, is on by default.

- **When:** when the server starts and every minute, each enabled
  schedule that is due submits a round, as
  a run of the `probe-hosts` project whose jobs are tagged `schedule=NAME`
  and whose note names the schedule. A round that falls due while the
  schedule's previous one is still running, or was interrupted, is skipped;
  continue or unlock that run to let the next one start. A round that could
  not be submitted, such as when `sinfo` fails, is tried again 10 minutes
  later. The Scheduled page shows each schedule's last round, next round,
  and why one was skipped or failed.
- **One submitter:** rounds of a state directory are submitted under the
  `probe-hosts` project's lock, so two servers listing it, or a round you
  start by hand, never submit together. Any of your servers listing the
  state directory may submit. One on a host without the scheduler's
  commands leaves the round to the others, and its Scheduled page says
  so. A `local` schedule probes the host of whichever server submits it.
- **Which state directories:** those the server lists in its sidebar,
  including the one it started with.
- **Who may change it:** rotari reads `probe-hosts.toml` only when it is a
  regular file you own that no one else can write, since it decides what
  runs as you. An unknown key or invalid value leaves the whole file
  unread, and the Scheduled page says why.
- **Editing from the page** saves the file in the template's layout without
  comments of its own; the page asks first when the file holds some. A save
  is refused when the file changed since the page read it.

To stop them, turn a schedule off (`enabled = false`), or start the server
with `--allow-exec=false`, which also turns off launching commands: the
schedules are kept and can be edited, but none is submitted.

## Run a queue on a schedule

`rotari web` can run a queue again and again, such as an evaluation every
night. Fill a project's queue with `rotari add` as usual. Then, in the Web UI,
open the project and press **Schedule…** above its queue, or open **Scheduled**,
press **Schedule a queue**, and choose the project:

- **Name:** any name, such as `nightly-eval`. The runs go into a project of
  this name, apart from the one you work in.
- **Directory:** where the jobs run, as if you typed `rotari run` there.
- **When:** daily at a time of the machine `rotari web` runs on, every so
  long, such as `6h` (at least `10m`), or once at a time.

The jobs are copied at that moment, and stay in the queue unless the schedule
runs once: what you do with the queue later changes
nothing in the schedule. [Schedules](CONCEPTS.md#schedules) shows what is
copied where. An empty queue can be scheduled too, to set the time first:
nothing runs until you add jobs to it and schedule it again under the same
name. The **Scheduled** page lists it with its last and next
round, and turns it on or off, changes its time, or deletes it, which keeps the
runs. The page of the schedule's project shows the same above its queue. To
change the jobs, press **Edit jobs**: they are put back in the
queue they came from, which must be empty, and **Schedule…** with the same name
replaces them.

- **Once** runs the jobs the next time it is that time, such as tonight at
  `22:00`, and then turns the schedule off. To collect jobs over the day and
  run them at night, add them to the queue and schedule it once when you are
  done. The jobs leave the queue, as with `rotari run`, so you can collect the
  next ones there; after the run, schedule them under the same name. Until it
  has run, the page asks before you replace or delete the schedule, since its
  jobs may be in no queue any more.
- **Every round runs every job.** Nothing is carried from the round before.
- **A round is skipped** while the one before it is still running, or was
  interrupted and not yet continued or unlocked. The page says so, and the
  sidebar marks it.
- **Nothing runs while `rotari web` is stopped.** If it was stopped at the time
  of a daily round, one round starts when it is back, however many were
  missed. `rotari web --detach` keeps it running.
- **Settings:** a job runs with the environment it was added with if it has one
  of its own, else with that of `rotari web`. The `config.toml` and
  `notifications.toml` of the project you scheduled do not apply to the
  schedule's own project; the page warns when there are some, so that you can
  copy them. To stop a schedule's notifications, turn off the bell on its row;
  it is [the bell of its project](NOTIFICATIONS.md#turn-notifications-off-for-a-project-or-state-directory).
- **A round that could not start,** such as when the scheduler refuses it, is
  tried again 10 minutes later. A job that fails is an ordinary failed run.
- **What it needs:** scheduling a queue from the page needs
  `--allow-terminal`, since it runs any command as you; running it needs
  `--allow-exec`, on by default.

The jobs and the time are in `projects/NAME/workflow.yaml` of the state
directory, a [workflow definition](WORKFLOW_MANIFESTS.md#workflow-definitions).
You can edit it, or write one by hand in a new project's directory; the server
finds it within a minute. It must be yours and writable by no one else:

```yaml
version: 2
directory: /home/me/exp
triggers:
  - schedule: {at: "02:00"}      # or {interval: 6h}, or {at: "02:00", once: true}
jobs:
  - name: eval
    command: [python, eval.py]
```

The [schedule example](https://github.com/rotari-dev/rotari/blob/main/examples/schedule.sh)
writes one and runs its first round.

Give it a project of its own: a round does not start while the project's queue
holds jobs, and `retry` and `show` take the latest run, which may then be a
round's. Whether the schedule is on, and the project it was made from, are in
`workflow-state.json` beside it. A definition that cannot be read does not
run; the page and the server's log say why, and other schedules go on.
Deleting the project ends its schedule.

## Smoke runs

A long run that fails after hours on a typo, a missing file, or a wrong
partition wastes the queue time. `run --smoke` first tries each job the run
would execute once, shortened as you configure, and reports whether each
passed:

```sh
rotari run -p sweep --smoke
rotari run -p sweep --smoke --then-run   # then the real run, if all passed
```

Selection works as for the run itself, so `rotari retry --smoke` tries the
failed and unfinished jobs a retry would execute, and with `--then-run`
starts that retry.

What a trial changes is written once in the `[smoke]` config section, for
example in the workspace's `.rotari.toml`:

```toml
[smoke]
env = { STEPS = "20" }                 # over each job's own value
slurm_options = ["--partition=test", "--time=00:05:00"]  # if the site has one
timeout = "5m"
expect_written = ["results/**/summary*.json"]  # needs --watch-dir results
per_matrix = "first"                   # one member of each matrix or array
```

- `env` sets each variable over the job's own value, so a script that takes
  its size from `STEPS` runs 20 steps. Every trial job also gets
  `ROTARI_SMOKE=1`, so a script can tell it is a trial.
- `slurm_options` (or `pbs_options`, `lsf_options`, `sge_options`, `condor_options`,
  `ssh_options`) replaces the executor options of that executor's jobs, even
  options a job was added with; `executor_options` covers executors without
  their own key. Without them, a trial keeps each job's own executor
  options and runs where the real run would. Rotari knows no test
  partition: `test` above stands for a partition for short or debug jobs
  that some clusters have, under a name of the site's choosing. A trial
  checks a job's [`--require-gpus` and `--require-free`](#checking-requirements-before-a-job-starts)
  unchanged, so options that send trials where those cannot be met fail
  them.
- `timeout` replaces each job's timeout.
- `expect_written` needs `--watch-dir` (see
  [Files two jobs both wrote](#files-two-jobs-both-wrote)): a job passes
  only when it wrote a file matching each pattern, relative to its working
  directory or absolute. `**` matches any number of directories and `{a,b}`
  alternatives. Each pattern is added to every trial job's own
  `--expect-written` declarations, so it is checked before the trial is
  accepted as they are: SSH jobs are refused, and its literal directory is
  watched. A trial judges a job's own `--expect-written` and
  `--require-written` declarations from the same check the real run makes,
  with their variables expanded.
- `per_matrix = "first"` tries only the first member of each matrix and the
  first task of each array, which differ only in their values; the default,
  `all`, tries every one.

For one run, `--smoke-env NAME=VALUE` (repeated) sets a variable over the
config's `env`, and `--smoke-executor-option` and `--smoke-timeout` replace
the config's executor options and timeout. Trial jobs are not retried; one
passes when it exits 0 within the timeout and wrote each expected file. The
summary gives each job's result, log, and, for a failure, why it failed and
what to change:

```text
=== Smoke run failed ===
  Smoke run of: sweep
  PASS 3f2a91c07 (train) success, exit 0
    log: /work/.rotari/projects/sweep.smoke/runs/.../output
  FAIL 8b51e0d42 (eval) success, exit 0
    log: /work/.rotari/projects/sweep.smoke/runs/.../output
    wrote nothing matching: results/**/summary*.json
  Real run: not started, as not every job passed
```

A smoke run fails, exiting 1, unless every job passed. With `--then-run`, it
then starts the real run in the project, with the same selection, options,
and run name, follows it, and exits with its code. With `--json`, it prints
the smoke run's object, with the verdicts as `smoke`, then the real run's.
`--dry-run` shows which jobs the trial would run. Use `--async` to return
once the smoke run started; `rotari wait` on it reports the verdicts and the
real run it started.

The trial runs in its own project, `sweep.smoke`, created as needed. It
copies the jobs; the project's queue, jobs, and runs are not changed, so a
later `run --failed` or `retry` does not see the trial's failures, and its
written files are compared only with other trials'. The copies keep their
job IDs and names, and a command given a job ID, job name, or run name
without `-p` means the real project's; pass `-p sweep.smoke` or the smoke
run's ID to look at the trial. If the project changes while the trial runs,
such as by `add`, the real run is not started, as it would no longer run
what was tried.

Through MCP, `rotari_preview_run` and `rotari_start_run` take `smoke` and
`then_run`, read `[smoke]` from the workspace config of their `cwd` (by
default the MCP server's working directory) and the project, and need
`watch_dirs` for `[smoke].expect_written`, as the CLI needs `--watch-dir`.
The Web UI labels a smoke run and shows the verdicts on its page.

Two jobs that run at the same time in the same watched directory each list
the other's files, so with `expect_written` one job can pass on a file
another wrote. Give such jobs their own working directories or patterns
that name their own files.

## Supervisor failure

The supervisor is not restarted after a crash. Inspect the run and preview
recovery; rotari checks the coordinator and managed local, scheduler, and SSH
execution evidence. Confirm any unknown work has stopped, then unlock and
retry unfinished work:

```sh
rotari show -r RUN_ID
rotari unlock -p sweep
rotari retry --run-id RUN_ID
```

The run lifecycle, each job's last recorded execution phase, and the initiating
client's connection history are shown separately. A `running (recorded)` job
may have since stopped, and client state becomes `unknown` when the supervisor
cannot be verified; these are best-effort file-backed observations, not live
executor checks.

Verified active executions block `unlock`; unknown evidence needs
`--assume-stopped` after independent confirmation. SSH descendants that leave
their managed process group are outside the probe's scope. The interrupted
run's jobs are not put back in the queue. `reset` only clears
the next queue, and `unlock` refuses while the supervisor is still alive on
this host; cancel that run instead.

## Queue and job control

Cancel all running jobs or select specific jobs, attempts, or runs:

```sh
rotari cancel -p sweep
rotari cancel -j ATTEMPT_ID
rotari cancel ATTEMPT_ID
rotari cancel RUN_ID
rotari cancel --run-id RUN_ID --wait
rotari cancel -r RUN_ID -j JOB_ID
```

`cancel`, `suspend`, `resume`, and `resubmit` accept `-r/--run-id` for an
exact active run. It works with job IDs, names or filters. A conflicting
run or attempt is rejected. These commands do not take the run ID from
`ROTARI_RUN_ID` or config.

`--job-id/-j` is optional; without it, all running jobs in the selected queue
are cancelled. Repeat it to select multiple jobs. It cannot be combined with a
positional `JOB_ID`/`ATTEMPT_ID`/`RUN_ID`. `--wait` waits until the cancel
has taken effect: the whole run has stopped or, with a job selection, each
selected job has stopped while the rest of the run continues. An array job ID
selects all unfinished tasks. A run or attempt ID must belong to the active
run; an earlier run's ID is rejected rather than cancelling the current run.
Without `-p`, a job ID is looked up in every project's active run.

A cancelled job records the error `cancelled`, so
`--filter-failure-kind cancelled` selects it and failure summaries group it
under that cause. Whole-run cancellation and, for local jobs, job-level
cancellation/suspend/resume signal PIDs; run these commands on the host that
executes the jobs. See the
[FAQ](FAQ.md#client-control-and-job-cancellation) when that is not possible.

Suspend and resume running jobs:

```sh
rotari suspend -p sweep
rotari suspend -j ATTEMPT_ID
rotari resume -j ATTEMPT_ID
rotari suspend ATTEMPT_ID
rotari resume RUN_ID
```

Without `--job-id/-j`, all running jobs are affected. Repeat the option to
select jobs; an array ID selects only its running tasks. Local jobs use
`SIGSTOP`/`SIGCONT`, Slurm uses `scontrol suspend`/`scontrol resume`, SGE
uses `qmod` suspend/unsuspend, and HTCondor `condor_suspend`/`condor_continue`.

Remove jobs from the queue without changing saved run history:

```sh
rotari remove -p sweep --job-name train
rotari remove -p sweep -j JOB_ID -j OTHER_JOB_ID
rotari remove -p sweep --stage eval
```

`remove` edits the current queue; it does not restore an empty one. Restore a
run with `copy`, or select `--run-id/-r ID` (or `latest`) to replace the queue
with that run's jobs first. Specify exactly one selector: `--job-name NAME`,
one or more `--job-id/-j ID`, `--stage STAGE`, `--matrix NAME`, or `--all`.
Removing a job that another queued job depends on is rejected.

Delete saved run logs while keeping queued commands:

```sh
rotari delete -p sweep RUN_ID
rotari delete -p sweep --all
```

Delete a run by `RUN_ID` or `--run-id/-r ID`. Deleting every saved run requires
`--all`; without a run ID or `--all`, nothing is deleted.

Delete a whole project, with its queue, saved runs, project configuration, and
workflow definition, which ends its schedule:

```sh
rotari delete -p sweep --project
```

The project must be named with `--project-name/-p` on the command line; a
project from `ROTARI_PROJECT_NAME`, `.rotari.toml`, or a configuration file is
not used. A running or interrupted project cannot be deleted. The Delete
button on each row of the Web UI's All projects page does the same.

The commands affect the current queue and saved run history differently:

```mermaid
flowchart LR
  add([rotari add]) --> queue[(queue.json)]
  change([rotari change]) --> queue
  remove([rotari remove]) -->|remove selected jobs| queue

  queue --> run([rotari run])
  run --> active((running jobs))
  run --> history[(runs/<run-id>/)]
  run -->|empty after start| queue
  history --> copy([rotari copy])
  copy -->|all jobs| queue
  run -.->|--run-id/-r: copy, then select/carry forward| queue
  cancel([rotari cancel]) -->|stop selected/all| active
  suspend([rotari suspend]) -->|pause selected/all| active
  resume([rotari resume]) -->|continue selected/all| active
  delete([rotari delete]) -->|delete saved runs| history

  classDef edit fill:#e0e7ff,stroke:#4f46e5,color:#1e1b4b
  classDef control fill:#ccfbf1,stroke:#0f766e,color:#134e4a
  classDef destructive fill:#fee2e2,stroke:#dc2626,color:#7f1d1d
  class add,change,run,copy edit
  class suspend,resume control
  class remove,cancel,delete destructive

  subgraph legend[Legend]
    legendEdit[edit queue or run jobs]
    legendControl[pause or resume jobs]
    legendDestructive[destructive action]
  end
  class legendEdit edit
  class legendControl control
  class legendDestructive destructive
```
