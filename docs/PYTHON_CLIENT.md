# Python client

The Python client is a thin wrapper around the `rotari` executable. It submits
argument lists to the CLI and decodes machine-readable results. It can also
save calls of Python functions and queue them as jobs; see
[Python functions as jobs](#python-functions-as-jobs).

## Installation

Tagged releases publish wheels containing the matching `rotari` executable.
Install the package for the current platform from the static package index:

```sh
python3 -m pip install --index-url https://rotari-dev.github.io/rotari/simple/ rotari
```

For an unsupported platform or a source checkout, install the client without
dependencies. It then has no executable of its own and runs the `rotari` on `PATH`,
so build that from the same checkout:

```sh
go build -o ~/.local/bin/rotari ./cmd/rotari   # or another directory on PATH
python3 -m pip install --no-deps ./python
```

The client warns once if the executable is from before the release that the package
belongs to.

## Running commands

Create a client, add commands as argument lists, and run them:

```python
from rotari import Rotari

rotari = Rotari(project="experiment")
rotari.add(["./prepare.sh"], job_name="prepare")
job = rotari.add(
    ["python", "train.py"], job_name="train", depends_on="prepare", executor="slurm"
)
run = rotari.run(async_=True)  # returns at once
job.result()  # waits for this job, and raises an exception if it failed
```

`run()` without `async_=True` waits for all jobs, and raises `RotariError` if one
failed, so that the lines after it do not run. If a script stopped between `add()`
and `run()`, its jobs are still in the queue and would run with the next ones:
`rotari.list_jobs()` shows them, and `rotari.reset()` removes them.

`rotari.retry()` runs the failed and unfinished jobs again. For what
`result()` returns and other ways to wait, see
[Getting the result of a job](#getting-the-result-of-a-job).

`Rotari()` also takes `basedir=...` for a state directory other than the default.

### Writing options

The options are those of `rotari add` and `rotari run`, with underscores, as in
`job_name` for `--job-name`. The [Python API reference](python-api.md) lists them
for each method.

| Kind of option | Write | Example |
| --- | --- | --- |
| one that may be repeated | a list, or a string for a single value | `depends_on=["prepare", "build"]`, `depends_on="prepare"` |
| one of `KEY=VALUE` pairs | a dict, or a list of strings | `env={"LR": 0.1, "SEED": 1}`, `env=["LR=0.1", "SEED=1"]` |
| a flag | `True` | `async_=True` |
| a duration | text with a unit, or a number of seconds | `timeout="2h"`, `timeout=7200` |
| an option of the scheduler | a string in `executor_options` | `executor_options=["--mem=16G", "--gres=gpu:1"]` |

`None` leaves an option out. An unknown name raises `TypeError`. In a dict, a value
is text or a number; `None`, `True`, and `False` are refused, as it is not clear
what the job should see. `matrix` takes strings only.

### Arrays and matrices

An array runs one command as several tasks, which read their number from
`ROTARI_ARRAY_TASK_ID`:

```python
rotari.add(
    ["python", "process.py"], job_name="process", array="1-100", array_concurrency=10
)
```

A matrix makes a job for every combination of values, which the job reads as
environment variables:

```python
rotari.add(
    ["python", "train.py"], job_name="train", matrix=["LR=0.1,0.01", "SEED=1,2,3"]
)
rotari.add(["python", "compare.py"], job_name="compare", depends_on="train")
```

The scripts find them in `os.environ`, as in `os.environ["LR"]`. In the command
itself, `$LR` is not replaced, as no shell reads it; for that, use
`["bash", "-c", 'python train.py --lr "$LR"']`. `compare` waits for all six jobs.

An array is one `Job`. A matrix has no single one: after `run()`, get its jobs, named
as in `train-LR0.1-SEED1`, from `run.list_jobs()`. See
[Array and matrix jobs](RUNNING.md#array-and-matrix-jobs) for ranges, exclusions,
and dependencies between tasks. For calls of a Python function, use
[`map_function()`](#python-functions-as-jobs) instead.

## Python functions as jobs

`add_function()` queues one call of a function, beside ordinary commands:

```python
from train import train

rotari.add(["./prepare.sh"], job_name="prep")
job = rotari.add_function(
    train, kwargs={"lr": 0.1}, depends_on="prep", executor="slurm"
)
rotari.run(async_=True)
print(job.result())  # the value that train() returned
```

The function's arguments go in `args` and `kwargs`; the other keywords are the
options of `add()`, except arrays and matrices. Without `job_name`, the job is
named after the function, as in `train-3f9a1c`. The job's command shows the
function's name and its plain arguments, so do not pass a secret as one.

`map_function()` calls a function for each item. `num_jobs` says how many jobs
share the items, so that many short calls start Python only a few times:

```python
jobs = rotari.map_function(evaluate, files, num_jobs=8, executor="slurm")
rotari.run(async_=True)
scores = jobs.results()  # one for each file, in the same order
```

The function gets one argument, the item. An item can be a tuple or a dict that
the function takes apart; to give every call the same extra argument, use
`functools.partial(evaluate, model="large")`.

The jobs run side by side, as far as the executor and the run's concurrency
limits allow. Each job makes its calls one after another, or `num_workers` at a
time:

```python
jobs = rotari.map_function(
    evaluate, files, num_jobs=2, num_workers=8,
    executor="slurm", executor_options=["--cpus-per-task=8"],
)
```

Here up to 16 calls run at once. The workers are processes of the job, and one
that is free takes the job's next item. Rotari does not request CPUs for them,
and warns in the log if it knows that the job has fewer. All workers of a job
see the same GPUs: to use several, give each job one, as with `num_jobs=4` and
`executor_options=["--gres=gpu:1"]`.

Items are divided among the jobs when you add them, so a job with slow items does
not pass any on to the others. If the times differ much, give each item its own
job and limit how many run at once:

```python
jobs = rotari.map_function(evaluate, files, num_jobs=len(files), executor="slurm")
rotari.run(async_=True, slurm_concurrency=4)
```

Each job then starts Python and waits in the scheduler's queue for one item, so
this does not suit many short calls. For those, use workers that stay, as with
[Dask or Ray](PYTHON_FRAMEWORKS.md).

A job goes on after a call fails, and then fails itself. If a worker process
dies, for example out of memory, the job stops. A retry of the job makes only
the calls that have not succeeded. State, logs, and usage are those of the
job, not of each call.

### Getting the values

A function job answers as [every job does](#getting-the-result-of-a-job), and
its `result()` also gives a value: what the function returned, or, for one job
of a `map_function()`, the list of its own items' values. The job saves it in
its attempt's directory, as it runs in another process, often on another host.

`results()` gives the values of all jobs of one `map_function()`, in the order
of the items. `jobs.results(timeout=...)` and `jobs.done()` wait for and ask
about all of them; `for job in jobs` gives each one. `jobs.name` finds them again:

```python
rotari.get_function_jobs("evaluate-8b20d7").results()
```

If the function raised an exception, `result()` and `results()` raise it too,
with the job's traceback as its cause. A job that ended without a result, such
as after its own time limit, raises `JobError`, as a failed command does.
`results(return_exceptions=True)` puts exceptions in the list instead.

### What the log shows

Besides the function's own output, the job's log says which function ran, from
which file and line, and for each call its arguments, what it returned, and how
long it took:

```text
===== rotari: function train.train, /work/train.py:12 (imported) =====
===== rotari: item 0: train({'lr': 0.1}) =====
training
===== rotari: returned dict: {'loss': 0.21} in 12.3 s =====
```

`item` numbers are positions in the items of `map_function()`. A value is shown
if it is small and built of basic types and paths; others get their type and
length or shape. A dict shows its first entries in this way, with long strings
shortened, so include what identifies an item, such as
`{"session": "S01", "audio": samples}`. For a call that raises, the log says
`failed after 3.2 s` and gives the traceback. These lines stay in the log, so do
not pass or return a secret.

With `num_workers`, an item's lines are added to the log when its call ends, so
that they stay together. Until then they are in `items/` in the attempt's
directory, where they remain if the job is killed.

As for commands, the log holds stdout and stderr together; pass
`log_mode="separate"` to keep them in two files.

### Which code a job runs

| The function is | Saved | After you edit it |
| --- | --- | --- |
| in a module the job can import | its name | the job runs the new code, as a script would |
| in the running script or a notebook, a lambda, or nested | its code | the job runs the code as it was when added |

Put a function you may fix and retry in a module. The second kind needs
[cloudpickle](https://github.com/cloudpipe/cloudpickle), for example from
`python3 -m pip install cloudpickle`; without it, adding such a function is an
error.

The job's log says when the function's file has changed since the job was
added. When a later run, such as a retry, would rerun saved code whose file
has changed, the job fails instead: add the function again. To rerun the saved
code anyway, set `ROTARI_FUNCTION_ALLOW_STALE=1` where you start the retry.
Only the function's own file is compared, not the modules it uses, and code
from a notebook cannot be compared.

### Requirements

- Jobs run the Python that added them, by its path, and need the `rotari`
  package there.
- The state directory must be on a filesystem shared with the job's host. An
  SSH job without it fails and says so.
- Calls are saved in `functions/` in the state directory and stay there, since
  a later retry needs them.
- Results are pickles, and loading a pickle can run code. Read results only
  from a state directory that people you do not trust cannot write to.

## Getting the result of a job

`run.wait()` waits for a whole run and returns its summary. To wait for one job,
use `job.result()`. It works for commands and for
[Python functions](#python-functions-as-jobs), and raises an exception if the
job failed.

| The job | `job.result()` |
| --- | --- |
| succeeded | returns `None` for a command, or the function's value |
| failed | raises `JobError` for a command, or the function's exception |
| was cancelled | raises `concurrent.futures.CancelledError` |
| has not been run | raises `ValueError` |

The text of a `JobError` includes the end of the job's log, and `exit_code` is
its exit code, or `None` if it never started. A command's output is not
returned; it is in [the log](#reading-a-jobs-log).

The methods work as those of Python's `concurrent.futures`:

| Call | If the job has not ended |
| --- | --- |
| `job.result()` | waits until it has |
| `job.result(timeout=60)` | waits up to 60 seconds, then raises `TimeoutError` |
| `job.result(timeout=0)` | raises `TimeoutError` at once |
| `job.exception(timeout=None)` | waits as `result()` does, then returns the exception, or `None` if the job succeeded; raises `CancelledError` if it was cancelled |
| `job.done()`, `job.running()`, `job.cancelled()` | answer at once |

To get the results of all jobs of a run, in the order of `run.list_jobs()`:

```python
results = run.results(return_exceptions=True)
```

Each entry is what `job.result()` returns, or the exception that it would
raise. Without `return_exceptions=True`, the first failure is raised. One job
of a `map_function()` gives one entry, the list of its own items' values.

To handle jobs as they end, of one or several runs:

```python
for job in rotari.as_completed(run.list_jobs(), timeout=3600):
    if job.cancelled():
        print(job.name, "was cancelled")
    else:
        print(job.name, job.exception() or "succeeded")
```

Waiting for a job does not wait for the rest of its run, but does wait for the
job's automatic retries. A job waiting in its scheduler's queue counts as running. An array
ends when all its tasks have, and raises for the first task that failed. A
matrix has no single job: use those of `run.list_jobs()`.

A timeout, or Ctrl-C while waiting, does not stop the jobs. This differs from
`run.wait()`, where Ctrl-C cancels the run, and a timeout returns a summary
instead of raising. To limit how long the job itself may run, give a time limit
when adding it, as in `add(..., timeout="2h")`.

The result is from the last run that has the job, such as a retry. To read an
earlier run instead, pass it: `job.result(run=run)`. The script that added a
job need not stay open; another one gets it
[by its name](#finding-runs-and-jobs-again):

```python
rotari.get_job("train").result()
```

These are not `concurrent.futures.Future` objects: a job starts with `run()`,
not when it is added, and the `as_completed()` and `wait()` functions of that
module do not accept them.

## Reading a job's log

`job.log()` returns what a job wrote, as a string. Use it to read the output of a
command:

```python
job = rotari.add(["python", "count.py"], job_name="count")
rotari.run()
count = int(job.log())
```

| Call | Returns |
| --- | --- |
| `job.log()` | the whole log |
| `job.log(tail=20)` | its last 20 lines |
| `job.log(stream="stderr")` | only stderr, for a job added with `log_mode="separate"` |
| `job.log(run=run)` | the log in that run, not the last one |

It does not wait: for a running job it is the log so far. A job without a log, such as
one that has not started, raises `RotariError`. For an array, read each task's log, from
`run.list_jobs()`. A Python function's log also has [rotari's own
lines](#what-the-log-shows); its value is `job.result()`.

## When a job fails

`run()` and `retry()` without `async_=True` raise `RotariError` if a job failed, and
so does any call that the `rotari` command refuses. `job.result()` raises
`JobError`, or the function's own exception. To see what went wrong:

```python
from rotari import RotariError

try:
    run = rotari.run()
except RotariError as error:
    if error.result.run_id is None:
        raise  # no run started
    run = rotari.get_run(error.result.run_id)

for job in run.list_jobs(failed=True):
    print(job.name, job.exception())  # with the end of the job's log
```

For more of a log, see [Reading a job's log](#reading-a-jobs-log).

If you fixed a script that the jobs run, run the failed and unfinished jobs again.
Those that succeeded are kept:

```python
run = rotari.retry(run_id=run.id)
```

If the job's command or options must change, edit it first. This puts the run's jobs
in the queue in place of what is there, and `retry()` then runs the edited queue:

```python
rotari.change(job_name="train", run_id=run.id, timeout="4h")
run = rotari.retry()
```

To have failures retried without a script, add the job with `retry=2`. See
[Recovering failed runs](RECOVERING.md) for more.

## Finding runs and jobs again

A script that starts a long run can end; the jobs go on. A later one can list
the project's runs and their jobs and use them as if it had started them:

```python
rotari = Rotari(project="experiment")
for run in rotari.list_runs():  # the last started first
    print(run.id, run.name, run.state)

run = rotari.get_run()  # the last one; or give an ID or name
for job in run.list_jobs():
    print(job.name, job.state)
```

`rotari.get_job("train")` finds a job by ID or name, in the last run that has it
or else in the queue; with `run=...` it looks only in that run.
`rotari.list_jobs()` lists the queued jobs. `run.list_jobs(failed=True)` lists
failed jobs only.

`state` is the state at the time of listing. A job from a run's list, or found
in a run, keeps to that run: its `show()` and `result()` are of that run even
after a retry. `runs()` and `jobs()` are different: they return the rows of the
`rotari runs` and `rotari jobs` commands, which cover recent work only.

## Other Python tools

[Using rotari with other Python tools](PYTHON_FRAMEWORKS.md) describes the
client's integrations and when each is worth using. They run code written for
submitit, and start Dask, Ray, or Spark clusters for one script. It also has examples
of running the workers of Optuna and W&B Sweeps as ordinary array jobs.

## Other operations

The rest of this page is about what the `rotari` command offers for managing
queues, runs, and notes, called from Python. A script that only runs jobs and
reads their results does not need it.

## Project operations

`Rotari(project=...)` is a handle for a project. You can also set `basedir`,
`cwd`, `env`, and the executable when creating it. The common methods are:

| Method | Purpose |
| --- | --- |
| `add(command, **options)` | Add a command with an optional name, dependencies, array or matrix, and executor settings; return a `Job`. |
| `add_function(function, args=(), kwargs=None, **options)` | Add one call of a Python function; return a `FunctionJob`, whose `result()` gives its value. |
| `map_function(function, items, *, num_jobs, num_workers=1, **options)` | Add a call for every item, split over at most `num_jobs` jobs; return `FunctionJobs`, whose `results()` gives the values. |
| `change(target=None, *, command=None, **options)` | Edit queued jobs. A replacement argument list or `set_job_name` requires one job. |
| `remove(target=None, **options)` | Remove a job, a list of jobs, or a CLI selection from the queue. |
| `copy(target=None, **options)` | Copy jobs from a saved run into the queue. For a nonempty destination, choose `append=True` or `overwrite=True`; Python does not prompt. |
| `run(**options)` / `retry(**options)` | Start a run (or retry selected work) and return a `Run`. `run_id=...` builds from that saved run without changing the next queue. Pass `async_=True` to return after starting it. |
| `list_runs()` / `get_run(name=None)` | List the project's saved runs as `Run` handles, the last started first, or get one by ID or name (default: the last). |
| `list_jobs(run=None, failed=False)` / `get_job(name, run=None)` | List a run's jobs, or without a run the queued ones, as `Job` handles, or get one by ID or name. |
| `get_function_jobs(name, run=None)` | Get the jobs of one `map_function()` call by their common name. |
| `as_completed(jobs, timeout=None)` | Yield `Job` handles as the jobs end. |
| `continue_run(target=None, **options)` | Continue an interrupted run under a replacement coordinator and return its existing `Run`; pass a run ID or `Run` as `target`. With `dry_run=True`, return the read-only preview as a `CommandResult`. |
| `check(**options)` | Return a JSON readiness dict even when the project is not runnable. |
| `reset(**options)` | Clear queued work for the next run without changing an active or interrupted run. |
| `unlock(run_id=None, assume_stopped=False, dry_run=False, json=False)` | Recover an interrupted run, keeping the queue; `dry_run=True` only shows what it would do. It refuses while the run's coordinator or jobs are known to be active, and needs `assume_stopped=True` if that is unknown. See [recovery and migration](OPERATIONS.md#attested-finalization-repair) for the checks and the JSON result. |
| `export(as_dict=True, **options)` / `import_(manifest, **options)` | Exchange workflow manifests as dictionaries; without `as_dict=True`, `export()` returns `CommandResult`. |
| `command(*args)` | Invoke another CLI subcommand and return `CommandResult`. |

For example, when building a fresh batch:

```python
project = Rotari(basedir=".rotari-state", project="experiment")
project.reset()
train = project.add(["python", "train.py"], job_name="train")
evaluate = project.add(["python", "evaluate.py"], job_name="evaluate")
readiness = project.check()
run = project.run(async_=True, run_name="trial-1")
summary = run.wait()
```

After a run with retryable failures, `next_run = project.retry(async_=True)`
returns another `Run`. Whether `run()` or `retry()` can start depends on the
CLI's queue and project state rules; one whose selection executes no job,
such as `retry()` after every job succeeded, raises `RotariError`, and its
`result.stderr` lists the jobs' results and failure causes. An added job has `id`/`job_id`,
`name`/`job_name`, and `command`; a run has `id`/`run_id` and `name`/`run_name`.
Both retain `args` (the full CLI argv), `returncode`, `stdout`, and `stderr`.
CLI errors raise `RotariError` with a `result` containing the invocation's
output. For a failed synchronous run, `result.run_id` is available if the CLI
reported its ID. Pass `json=True` to `add()`, `run()`, or `retry()` to get
IDs from a versioned receipt instead of the human-readable output.
For a matrix with several members, `add()` returns one `Job` with no single
ID or name; if added with `json=True`, `job.json()["job_ids"]` lists its
allocated command IDs, and `job.json()["jobs"]` the executable tasks. `add()`, `run()`, and
`retry()` disable CLI quiet output (even when configured) to capture IDs
in text mode as well.

For an interrupted run, preview before applying:

```python
preview = project.continue_run(run_id="RUN_ID", dry_run=True, json=True)
if preview.json()["allowed"]:
    continued = project.continue_run(run_id="RUN_ID", async_=True)
```

`continue_run()` keeps the same run and attempt IDs. It reattaches supported
scheduler attempts and local attempts on the same host and PID namespace.
Unknown execution evidence and active SSH work are refused instead of being
resubmitted. Unknown coordinator ownership requires `assume_stopped=True`
after independent confirmation; changed environment names require
`accept_environment_change=True`.

### Workflow manifests

Workflow manifests can be exchanged as dictionaries without an intermediate
file. `export(as_dict=True)` returns a JSON-compatible dict, and `import_()`
sends one to the CLI as JSON over stdin:

```python
manifest = project.export(as_dict=True)
manifest["jobs"][0]["name"] = "updated-train"
project.import_(manifest, overwrite=True)
```

The trailing underscore in `import_()` avoids Python's reserved `import`
keyword.

## Editing the next queue

`change()` and `remove()` accept a `Job` or its ID. Use a selector such as
`stage="train"` or `all=True` instead of a target to edit a group. The CLI
applies these edits to the next queue, not to a running snapshot. **Passing
`run_id` to either method first replaces the queue with that run's jobs.**
After `change(run_id=...)`, use `retry()` without `run_id` to run the
edited queue. `retry(run_id=...)` uses the saved definitions instead.
When `run()` or `retry()` bypasses a non-empty queue, the returned run's
`stdout` names the source and counts the jobs left queued. With `json=True`,
read `source_run_id` and `bypassed_queue_jobs` from `run.json()`.

```python
train = project.add(["python", "train.py"])
extra = project.add(["python", "debug.py"])
project.change(train, command=["python", "train.py", "--epochs", "20"],
               expect_written=["metrics.csv"])
project.remove(extra)
run = project.run()
project.copy(run, success=True, to_project="follow-up")
```

`copy()` accepts a `Run` or run ID and defaults to the latest run. These
three methods and `reset()` return `CommandResult`. Use `dry_run=True` to
preview the edit and read `revision=...` from `stdout`; pass that value as
`if_revision` to apply only if the project has not changed.

## Waiting and inspecting

```python
summary = project.wait(run)           # or run.wait(), or project.wait(run.id)
summaries = project.wait([run1, run2])  # run IDs or Run objects; input order
ended = project.wait([run1, run2], any=True)  # as soon as one has ended
run_info = project.show(run)          # or run.show()
run_infos = project.show([run1, run2])
job_info = project.show(train)        # or train.show(): latest saved run
job_infos = project.show([train, evaluate])
specific = project.show(train, run=run)  # or train.show(run=run)
```

`run1` and `run2` above stand for runs already started in the same project.
`wait()` without a target retains the CLI's default selection; it accepts a
project name, run name, run ID, or `Run`, not a job. Project selection snapshots
the active runs when waiting starts; later starts are not included. One
selected run returns a JSON dict; multiple runs selected through a project
return a list of summaries. An explicit list always returns a list in input
order, including summaries of failed runs. With
`any=True`, as with `rotari wait --any`, the list holds only the runs that had
ended when the first did, still in input order; the others keep running and
can be waited on again. When `timeout` ends the wait first, the run's summary
keeps its current `state` (such as `running`) and has `timed_out: True`.
Explicit `show()` targets have the same single/list
convention. Without a target, `show()` returns a project snapshot dict; when
there are open runs, it contains `runs` and one `next_queue`. These are snapshots,
not live-updating objects; lists may make one CLI call per target.
A run that failed after it was accepted, before it ran its jobs, has its
reason in the summary's `error` key, for example
`summary.get("error")`; its jobs that never started are unfinished.
The warnings a run journaled about itself, such as a result it failed to
record, are under the `run_warnings` key of `wait()` and `run()` results
(`count`, and the most recent as `recent`).
Objects can be passed between `Rotari` instances when their executable,
`basedir`, project, `cwd`, and `env` settings match. `check()`, `wait()`, and
`show()` always return decoded JSON; their output format is managed by the
Python API rather than a caller-supplied `json` option.

### Listings and reports

```python
context = project.info()
finished = project.runs(since="7d", finished=True)
failed_jobs = project.jobs(since="7d", failed=True)
states = project.status(run_id=run.id)
history = project.lineage()
summary = project.lineage(run)
comparison = project.lineage([run1, run2])
usage = project.usage(by=["project", "script"], attempts=True)
hosts = project.host_report(since="30d")
inbox = project.notifications(unread=True)
```

`runs()`, `jobs()` and `notifications()` return lists of dicts. The first
two include active work by default; use `status()` for the full recorded
history in one basedir. `lineage()` returns a list without a target, a
summary dict for one run, or a comparison dict for multiple runs in the
given order. `info()`, `status()`, `usage()` and `host_report()` return
dicts; `host_report()` lists every host, as `rotari host-report --json`
does. Supply at least one grouping key for `usage()`. These methods manage `--json`;
use `command("jobs", "--wide")` for formatted text instead.

`basedirs()` lists registered directories, and `projects()` lists projects
in the selected basedir or across known directories. Both return
`CommandResult`; read `stdout` for the CLI's text.

### Inspecting interrupted and concurrent runs

For an interrupted run, `show()` preserves the CLI's `interruption` object:
stop evidence when recorded, remaining execution counts, and recovery
guidance. The Python client uses the same CLI detection paths, so inspecting
an interrupted run can invoke its saved notification command once; see
[Notifications](NOTIFICATIONS.md#interrupted-coordinators).

Runs in the same project may execute concurrently without an opt-in option:
add the next jobs, then call `project.run(async_=True)` again. Each accepted run
keeps its own fixed job snapshot; adding jobs changes the next queue, not a
running snapshot. Limits apply separately to each run, and working directories
and output files are not isolated. Keep each returned `Run` for unambiguous
`show()`, `wait()`, and `cancel()` calls. `check()` reports `active_runs` and
`interrupted_runs` independently of the next queue's readiness; unresolved
interrupted runs do not block unrelated work, but must be recovered before
their results can be reused.

Without `run=`, `show(job)` looks in the project's latest **saved run**,
not the queue. A job absent from that run is an error, even if it is in the
current queue. Specify `run=run` to inspect a particular run, including an
active one. The CLI's structured job view includes each job's definition,
whether it has finished, and its resolved result when available; unfinished
jobs have no result yet. No attribute access starts a subprocess: `Run` and
`Job` methods delegate to the creating client only when called.

## Controlling active work

These are alternative operations on an **active** run, not a sequence to
execute after the completed-run example above:

```python
project.cancel()                       # entire active run in this project
project.cancel(run, wait=True)         # or run.cancel(wait=True)
project.cancel(train)                  # or train.cancel(): one job
project.cancel(train, run_id=run.id)   # only in this active run
project.cancel([train, evaluate])      # jobs in the same active run
project.suspend(train)                 # or train.suspend(): running job
project.suspend([train, evaluate])
project.resume(train)                  # or train.resume(): suspended job
project.resume([train, evaluate])
project.resubmit(train)                # or train.resubmit(): failed or cancelled job
print(train.resubmit(dry_run=True, cancel=True, executor_options=["--exclude=gpu12"]).stdout)
project.resubmit(train, cancel=True, executor_options=["--exclude=gpu12"])
```

Control methods return `CommandResult`. A job ID string can be passed instead
of `Job`; a job without an ID cannot be selected. A job list must refer to
the same active run and project. Mixed runs and jobs, multiple run targets,
and cross-project objects are not accepted. `wait=True` applies only when
cancelling a whole run, not a job. `suspend()`, `resume()`, and `resubmit()`
select jobs, not whole runs. `resubmit()` runs the jobs again in the same
active run, as
[`rotari resubmit`](RECOVERING.md#resubmit-jobs-of-the-active-run) does, and
raises `RotariError` when nothing was resubmitted or updated. With
`executor_options`, jobs not submitted yet take them in place. `dry_run=True`
only previews the actions and effective options. After the run, use
`project.retry(run_id=run.id, use_resubmit_options=True)` to keep the
additions on the jobs that execute, without changing the next queue.
`cancel()` without a target needs a project-bound `Rotari` client or an explicit `run_id`.

The Python client intentionally leaves interactive viewers, long-running
servers and administrative operations such as deleting history to the CLI.
There is no background polling thread.

## Notes and sticky notes

Notes are Markdown to read on a run or any other page of the Web UI
([Notes on any page](INSPECT.md#notes-on-any-page)); sticky notes are a word
at a glance. Both have the same methods, which return dicts:

```python
run.add_note("warmup makes lr 0.1 trainable", title="LR sweep")
attempt_id = project.show(job, run=run)["jobs"][0]["attempt_id"]
project.add_note("Validation loss was 0.12", page=attempt_id)

saved = project.add_note("| lr | loss |\n| --- | --- |\n| 0.1 | 0.12 |", title="Results")
note_id = saved["note"]["id"]
project.append_note(note_id, "Batch size 64 is no better.")
project.update_note(note_id, title="Results so far")
project.show_note(note_id)["revisions"]
project.remove_note(note_id)
```

`document=` copies a file, or a directory with an `index.html` or `index.md`,
into a note, and `url=` links it to a page elsewhere, in `add_note` and
`update_note`; the text may then be left out. `warnings` in the result says what
of the document will not show
([Documents and links](INSPECT.md#documents-and-links)):

```python
figure.write_html("sweep.html", include_plotlyjs=True)
saved = run.add_note(title="LR sweep", document="sweep.html")
print(saved.get("warnings", []))
```

`app=` and `app_command=` give a note an app, which a person starts in the Web UI
([Apps](INSPECT.md#apps)):

```python
project.add_note(title="Explorer", app="explorer", app_command=["python3", "app.py"])
```

| Notes | Sticky notes | |
| --- | --- | --- |
| `notes()` | `stickies()` | every page's notes, or `page=`'s, with their IDs |
| `show_note(id)` | `show_sticky(id)` | one note |
| `add_note(text)` | `add_sticky(text)` | on `page`, or else the project's page, or else the state directory's |
| `update_note(id, text)` | `update_sticky(id, text)` | replace the text; a note keeps what it said before |
| `append_note(id, text)` | `append_sticky(id, text)` | add a line |
| `remove_note(id)` | `remove_sticky(id)` | take it off its page |

`page` is a page such as `project/NAME`, a `Run`, a run ID, or an attempt ID,
which identifies one attempt, not the job's reusable ID. `run.notes()` lists
one run's. Methods that take a note's ID look on every page of the basedir
unless you pass `page=...`.

```python
saved = project.add_sticky("Check the validation scores", notify=True)
pages = project.stickies(search="validation")["pages"]
```

Use `Rotari().stickies(all_basedirs=True)`, or `notes(all_basedirs=True)`,
without a bound basedir to list
notes across directories. Reading `notifications()` does not mark them read.

## Output checks and other options

`rotari.add(["python", "train.py"], assume_cpus=8)`
sets an accounting fallback; it does not reserve CPUs. See
[CPU allocation and core-hours](RUNNING.md#cpu-allocation-and-core-hours).

Per-job output declarations are available on `add()` and `change()`:

```python
job = rotari.add(
    ["python", "train.py"],
    expect_written=["results/metrics.csv"],
    require_written=["results/summary.json"],
)
```

`expect_written` on a job warns; `require_written` fails the attempt when the
write is missing. In contrast, `run(expect_written=...)` and
`retry(expect_written=...)` remain run-wide warnings applied to every
executed job.

`add(require_readable=[...])` checks on the node, before the command starts,
that each path can be read, as `rotari add --require-readable` does;
`change(require_readable=[...])` replaces the list and
`change(clear_require_readable=True)` clears it. See
[Checking paths on the node before a job starts](RUNNING.md#checking-paths-on-the-node-before-a-job-starts).
`add(require_gpus=1, require_free=["/scratch=50G"])` has `rotari probe`
check those on the node first, and `change()` takes the same keys and
`clear_require_gpus=True` and `clear_require_free=True`; see
[Checking requirements before a job starts](RUNNING.md#checking-requirements-before-a-job-starts).

`run()` and `retry()` accept the same optional output checks as the CLI:

```python
run = rotari.run(
    watch_dir=["results"],
    expect_written=["results/**/*.csv", "results/summary.json"],
)
```

These are [warnings, not failures](RUNNING.md#expected-outputs-in-ordinary-runs):
they do not raise `RotariError` or make a successful job retryable.
`show()` retains `missing_written` and any `written_error` in job results.

Command options are generated from the CLI schema. Boolean flags that support an
explicit false value, such as `partial_array`, accept Python booleans; for
example, `run(partial_array=False)` passes `--partial-array=false`. To inspect
the complete schema and descriptions:

```sh
rotari schema --json
```

`run.wait(timeout=60)` returns the run's summary
as it is then, with `state` `running`, and does not raise if the time passes;
`timeout=0` does not wait.
