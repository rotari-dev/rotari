# Plan: Python functions as jobs

Created: 2026-12-29
Status: done. First version implemented. Tried on a real Slurm
cluster on 2026-12-29: values, a function saved by value, and an exception came
back from four jobs. Not tried on PBS, LSF, or SGE.
Remaining: a trial on PBS, LSF, and SGE.

## Purpose

Let a Python driver or notebook queue function calls, get their values back,
and follow them in rotari as it does commands. submitit does this for Slurm
without rotari's record. executorlib (Slurm, Flux) and exca (on submitit) are
close too; what rotari adds is its other schedulers, its history and Web UI,
and functions and commands in one run.

## Decisions

- **Own code, not a submitit plugin.** The needed part is small, and rotari
  already submits, watches, and logs.
- **`add_function()` beside `add()`.** It only queues, and `run()` starts, as
  for commands. `args` and `kwargs` are separate from rotari's options, whose
  names could otherwise clash. There is no `submit()` that starts at once.
- **`map_function()` requires `num_jobs`.** One job per call wastes time on
  short functions, and a default could submit thousands of jobs. Rotari does
  not hand out calls to workers across jobs; dask and Ray do.
- **`num_workers` runs a job's calls in parallel processes.** An item's output
  is logged as one block when it ends. GPUs are not divided among workers:
  one job per GPU waits less and lets the scheduler assign them.
- **No Go change.** A function job is an ordinary command,
  `python -m rotari._function_job DIRECTORY LABEL`. The call is in
  `BASEDIR/functions/ID/`, and the result in the attempt's directory, so a
  carried job's result is that of the attempt that produced it.
- **cloudpickle is optional.** Without it, code the job could not import is
  refused when added, not after waiting in a queue.
- **Edited code.** Imported functions run their current code. Code saved by
  value is not rerun by a later run once its file has changed, unless
  `ROTARI_FUNCTION_ALLOW_STALE=1`.
- **The log says what ran.** The function with its file and line, each call,
  and the type of what it returned, with small plain values themselves, a dict's
  entries, and the call's duration. A `label=` for items was left out: a dict
  whose entries are shown usually identifies its item.
- **`result()` finds the run itself**: the last started one with the job, so a
  retry from any interface counts. A job taken from a run's list keeps to that
  run.
- **Jobs answer as in `concurrent.futures`**: `result()`, `exception()`,
  `done()`, `running()`, `cancelled()`, `CancelledError`, and `as_completed()`.
  `cancel()` keeps returning a `CommandResult`, for compatibility. The client polls `show --json`, at most every 0.1 to 5 seconds, since
  `rotari wait` selects whole runs and cancels them on Ctrl-C.
- **`list_*` and `get_*` return handles** for commands and functions alike, so a
  value can be read after the script that added the job has ended. `runs()` and
  `jobs()` already return rows, hence the names. Only `failed` filters: `show`
  accepts no other filter with JSON, and the client must not repeat the rules.

## Not included

`submit()`, passing one job's value to another, checkpoint and requeue, tasks
on several nodes, and asyncio. Code written for submitit is handled apart from
this, in [the frameworks plan](../2026-12-29-python-frameworks/plan.md).

A `concurrent.futures.Executor` whose `submit()` starts a run at once was
considered and declined by the user on 2026-12-29.

## Remaining

- Try it on PBS, LSF, or SGE.
- Nothing removes old directories in `functions/`.
