# Python client

The Python client is a thin wrapper around the `rotari` executable. It submits
argument lists to the CLI and decodes machine-readable results; it does not
serialize Python functions or closures.

## Installation

Tagged releases publish wheels containing the matching `rotari` executable.
Install the package for the current platform from the static package index:

```sh
python3 -m pip install --index-url https://rotari-dev.github.io/rotari/simple/ rotari
```

For an unsupported platform or a source checkout, make sure `rotari` is on
`PATH` and install the client without dependencies:

```sh
python3 -m pip install --no-deps ./python
```

## Usage

Create a client, add executable argument lists, start a run, and wait for its
JSON summary:

```python
from rotari import Rotari

rotari = Rotari(basedir=".rotari-state", project="experiment")
job = rotari.add(["./train.sh"], job_name="train")
print(job.id, job.name, job.command)
run = rotari.run(async_=True, run_name="experiment-1")
print(run.id, run.name)
summary = run.wait()
details = job.show(run=run)
```

`add(**options)` accepts the CLI schema's flags as snake_case keyword
arguments. For example, `rotari.add(["python", "train.py"], assume_cpus=8)`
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

## Project operations

`Rotari(project=...)` is a handle for a project. You can also set `basedir`,
`cwd`, `env`, and the executable when creating it. The common methods are:

| Method | Purpose |
| --- | --- |
| `add(command, **options)` | Add a command with an optional name, dependencies, array or matrix, and executor settings; return a `Job`. |
| `change(target=None, *, command=None, **options)` | Edit queued jobs. A replacement argument list or `set_job_name` requires one job. |
| `remove(target=None, **options)` | Remove a job, a list of jobs, or a CLI selection from the queue. |
| `copy(target=None, **options)` | Copy jobs from a saved run into the queue. For a nonempty destination, choose `append=True` or `overwrite=True`; Python does not prompt. |
| `run(**options)` / `retry(**options)` | Start a run (or retry selected work) and return a `Run`. `run_id=...` builds from that saved run without changing the next queue. Pass `async_=True` to return after starting it. |
| `continue_run(target=None, **options)` | Continue an interrupted run under a replacement coordinator and return its existing `Run`; pass a run ID or `Run` as `target`. With `dry_run=True`, return the read-only preview as a `CommandResult`. |
| `check(**options)` | Return a JSON readiness dict even when the project is not runnable. |
| `reset(**options)` | Clear queued work for the next run without changing an active or interrupted run. |
| `unlock(run_id=None, assume_stopped=False, dry_run=False, json=False)` | Preview or recover an interrupted run, keeping the queue. Unknown ownership needs explicit `assume_stopped`; verified live ownership always blocks. Finalization and ordinary release both assess local groups, scheduler allocations, and SSH remote process groups over all relevant attempts and carried origins: stopped needs no execution attestation, unknown needs attestation, and verified active always blocks (`execution_active`), even with terminal outcomes. Incomplete summaries only release (`action: "release"`); `retry(run_id=...)` can then rerun failed/unfinished jobs. With `json=True`, inspect `allowed`, `action` and `repair` even if preview succeeds. `execution_checked` means a nonempty inventory has scoped active/stopped evidence, not that all work stopped or recovery is allowed. Refused applies retain JSON evidence in the normal command error. SSH evidence requires retained remote token state and `/proc`; missing evidence is unknown. See [recovery and migration](OPERATIONS.md#attested-finalization-repair). |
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
ID or name; `job.json()["job_ids"]` lists its allocated command IDs, and
`job.json()["jobs"]` lists the executable tasks. `add()`, `run()`, and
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

## Adding notes

`run.note(text)` adds a note to that run. The equivalent
`project.note(run, text)` accepts a `Run` or run ID. To add a note to one
job attempt, pass its attempt ID to `project.note()`:

```python
run.note("Compare the validation scores")
attempt_id = project.show(job, run=run)["jobs"][0]["attempt_id"]
project.note(attempt_id, "Validation loss was 0.12")
```

The attempt ID is available in the job details and identifies one attempt,
not the job's reusable ID. These calls return `CommandResult`.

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

### Sticky notes

```python
saved = project.add_sticky("Check the validation scores", notify=True)
project.append_sticky(saved["note"]["id"], "Results are ready.")
pages = project.stickies(search="validation")["pages"]
```

These methods return dicts. `add_sticky()` defaults to the project's page
or the home page if no project is specified. Listing and appending work
across pages of the basedir unless you pass `page=...`. Use
`Rotari().stickies(all_basedirs=True)` without a bound basedir to list
notes across directories. Reading `notifications()` does not mark them read.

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

Command options are generated from the CLI schema. Unknown option names raise
`TypeError` instead of being silently ignored. Boolean flags that support an
explicit false value, such as `partial_array`, accept Python booleans; for
example, `run(partial_array=False)` passes `--partial-array=false`. To inspect
the complete schema and descriptions:

```sh
rotari schema --json
```

See the [Python API reference](python-api.md) for every client command and its
schema-generated options.
