# Python API

`add()` returns `Job`; `run()`, `retry()`, and `continue_run()` return `Run`
when they start or continue a run. `continue_run(dry_run=True)` returns a
`CommandResult`. All expose the CLI result
attributes (`args`, `returncode`, `stdout`, `stderr`). `Job` has `id`, `name`,
and `command`; `Run` has `id` and `name`. For a matrix addition, `Job.id` and
`Job.name` are `None`; with `json=True`, `Job.json()["job_ids"]` lists the IDs. Other methods
return `CommandResult` unless otherwise noted. Command options are generated
from the rotari CLI schema.

`Rotari.add_function()` returns a `FunctionJob`, a `Job` whose `result()` is the
function's value. `Rotari.map_function()` and
`Rotari.get_function_jobs(name, run=None)` return `FunctionJobs`, with `name`,
`jobs`, `done()`, and
`results(timeout=None, run=None, return_exceptions=False)`; iterating over it gives
its jobs. See
[Python functions as jobs](PYTHON_CLIENT.md#python-functions-as-jobs).

`Rotari.dask_cluster(n_workers=N, threads_per_worker=1, worker_args=(), host=None,
security=True, **options)` returns a `DaskCluster`, a context manager that
`distributed.Client` takes, with `run`, `dashboard_link`, `get_client()`,
`wait_for_workers(n_workers=1, timeout=None)`, and `close()`. See
[Dask](PYTHON_FRAMEWORKS.md#dask).
`Rotari.ray_cluster(num_workers=N, num_cpus=1, num_gpus=0, worker_args=(),
host=None, **options)` returns a `RayCluster`, with `run`, `dashboard_link`,
`wait_for_workers(count=1, timeout=None)`, and `close()`. See
[Ray](PYTHON_FRAMEWORKS.md#ray).
`Rotari.spark_cluster(num_workers=N, cores=1, memory="1g", worker_args=(), host=None,
event_log_dir=None, **options)` returns a `SparkCluster`, with `run`,
`session(conf=None)`, `event_log_dir`, `dashboard_link`,
`wait_for_workers(count=1, timeout=None)`, and `close()`. See
[Spark](PYTHON_FRAMEWORKS.md#spark).

`rotari.submitit` is submitit with an `AutoExecutor` that submits through rotari. See
[submitit](PYTHON_FRAMEWORKS.md#submitit).

`Rotari.list_runs()` and `Rotari.get_run(name=None)` return `Run` handles;
`Rotari.list_jobs(run=None, failed=False)`, `Run.list_jobs(failed=False)`, and
`Rotari.get_job(name, run=None)` return `Job` handles, with the `state` they had
then. See [Finding runs and jobs again](PYTHON_CLIENT.md#finding-runs-and-jobs-again).

`Rotari.check(**options)` returns a JSON readiness dict even when the project
is not runnable. `Rotari.wait(run)` and `Rotari.show(run_or_job)` return a JSON
dict; a list of runs or jobs returns a list of dicts in input order. A project
wait may select concurrent runs and returns all their summaries (a dict for
one, a list for several); later starts are not included. `Run`
offers `wait()`, `results(timeout=None, return_exceptions=False)`, `show()`, and
`cancel(wait=False)`; `Job` offers `show(run=None)`,
`log(tail=None, stream="both", run=None)`,
`result(timeout=None, run=None)`, `exception(timeout=None, run=None)`,
`done()`, `running()`, `cancelled()`, `cancel()`, `suspend()`, and `resume()`.
`Rotari.as_completed(jobs, timeout=None)` yields jobs as they end. A failed job
raises `JobError` from `result()`; see
[Getting the result of a job](PYTHON_CLIENT.md#getting-the-result-of-a-job). These methods delegate to the creating
client and invoke the CLI only when called. `Rotari.cancel()` cancels its
project's unambiguous active run, while `Rotari.cancel(run)` and `Rotari.cancel(job)`
select a specific run or job; job lists are accepted by `cancel`, `suspend`,
and `resume`. All control methods return `CommandResult`. See the
[Python client guide](PYTHON_CLIENT.md) for target and active-run restrictions.

<!-- BEGIN GENERATED CLI OPTIONS -->

## `Rotari.add`

```python
Rotari.add(command: Sequence[str], **options: object) -> Job
```

Add a command to a queue.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `executor` | `str` | job executor (choices: condor, local, lsf, pbs, sge, slurm, ssh) |
| `executor_options` | `Sequence[str]` | option passed to the executor (sbatch/qsub/bsub/condor_submit/ssh); each value is split into words by shell quoting rules; replaces the run's executor options for this job; may be repeated |
| `profile` | `str` | executor profile, a [profiles.NAME] config table: the jobs get its executor and executor options as if given with --executor and --executor-option, in place of configured ones, and --executor-option values are appended; not with --executor; an empty NAME uses no profile |
| `output` | `Sequence[str]` | stdout destination; stderr also goes here unless --error is specified; may be repeated |
| `error` | `Sequence[str]` | stderr destination; defaults to --output destinations; may be repeated |
| `artifact` | `Sequence[str]` | a file or directory the job writes or reads, recorded as an artifact candidate of each attempt besides the paths found statically in the job definition, which misses paths built at runtime; $ROTARI_ARRAY_TASK_ID, $ROTARI_JOB_DIR, and the job's --env and matrix variables expand; may be repeated |
| `expect_written` | `Sequence[str]` | warn when this job does not write a file matching the pattern, which may use the job's --env and matrix variables, $ROTARI_ARRAY_TASK_ID, and $ROTARI_JOB_DIR; may be repeated |
| `require_written` | `Sequence[str]` | fail this job when it does not write a file matching the pattern, which may use the job's --env and matrix variables, $ROTARI_ARRAY_TASK_ID, and $ROTARI_JOB_DIR; may be repeated |
| `require_readable` | `Sequence[str]` | fail this job before its command starts when PATH is not readable on the node it runs on (a directory must also be searchable); PATH is literal, without ~ or variable expansion, and absolute or relative to the job's working directory; may be repeated |
| `require_gpus` | `str` | fail this job before its command starts unless rotari probe finds at least N GPUs its process can use on the node, 0 to 100000 (see rotari probe; needs this rotari binary at the same path on the node); a profile's value is replaced; not part of the job's definition |
| `require_free` | `dict or Sequence[str]` | fail this job before its command starts unless rotari probe finds DIR writable with at least SIZE free on the node, such as /scratch=50G (K, M, G, T, P are powers of 1024; DIR is literal and absolute or relative to the job's working directory; needs this rotari binary at the same path on the node); may be repeated, once per DIR; replaces a profile's entry for the same DIR; not part of the job's definition |
| `log_mode` | `str` | internal log mode (choices: merge, separate) |
| `open_mode` | `str` | external output file mode (choices: append, truncate) |
| `working_directory` | `str` | working directory for the job; by default, the directory where rotari run or retry is started |
| `env` | `dict or Sequence[str]` | environment variable for the job; may be repeated |
| `job_name` | `str` | job name label |
| `stage` | `str` | stage that contains the job |
| `tag` | `dict or Sequence[str]` | a KEY=VALUE tag on the job, shown by show and selected by --filter-tag; KEY is up to 64 letters, digits, '_', '-', or '.'; not part of the job's definition, so --filter-changed ignores it; may be repeated |
| `assume_gpus` | `str` | fallback GPU count if the wrapper cannot detect one, 0 to 100000; does not reserve GPUs; detected counts take precedence; the job sees the resolved count as ROTARI_GPU_COUNT; not part of the job's definition, so --filter-changed ignores it |
| `assume_cpus` | `str` | fallback CPU core count if the wrapper cannot detect one, 1 to 100000; does not reserve CPUs; detected counts take precedence; the job sees the resolved count as ROTARI_CPU_COUNT; not part of the job's definition, so --filter-changed ignores it |
| `depends_on` | `Sequence[str]` | a prerequisite that must succeed first: the name of a job, stage, array, or matrix, or a job ID (an array's ID stands for all its tasks); may be repeated |
| `depends_on_finished` | `Sequence[str]` | a prerequisite, by name or job ID, that must finish first, whatever its result; may be repeated |
| `depends_on_task` | `Sequence[str]` | name of an array or matrix: each task of this array, or member of this matrix, waits only for its counterparts there to succeed (the same task ID, the same values of shared matrix keys); may be repeated |
| `depends_on_task_finished` | `Sequence[str]` | like --depends-on-task, but the counterparts only need to finish, whatever their result; may be repeated |
| `timeout` | `str` | stop the job this long after it starts, such as 90m or 2h; it then fails with exit code 124 |
| `pending_limit` | `str` | cancel the job if the scheduler has not started it this long after rotari submitted it, such as 30m (1m to 720h); it then fails as not started, on no host; needs the job's own slurm, pbs, lsf, sge, or condor executor (-e, a profile, or the configured one); time waiting in rotari, such as for a concurrency limit, does not count |
| `retry` | `str` | retry the job up to N times when it fails, instead of the run's --retry; 0 disables retries |
| `retry_delay` | `str` | wait this long before the job's first retry, such as 30s; retries are immediate by default |
| `retry_backoff` | `str` | multiply the retry delay by this factor for each further retry, such as 2 |
| `retry_max_delay` | `str` | upper limit of the retry delay, such as 10m |
| `retry_on` | `Sequence[str]` | retry only failures matching one of these conditions: exit:N[,N...], kind:KIND, or cause:NAME; replaces the run's conditions for this job; may be repeated |
| `no_retry_on` | `Sequence[str]` | never retry failures matching one of these conditions, checked before --retry-on: exit:N[,N...], kind:KIND, or cause:NAME; replaces the run's conditions for this job; may be repeated |
| `array` | `str` | create an array job range or selected tasks |
| `array_concurrency` | `str` | run at most N tasks of the array at once, on every executor; requires --array |
| `matrix` | `Sequence[str]` | expand a command into jobs from KEY=VALUE[,VALUE...] dimensions; may be repeated |
| `matrix_exclude` | `Sequence[str]` | exclude matrix combinations matching KEY=VALUE[,KEY=VALUE...]; requires --matrix and may be repeated |
| `json` | `bool` | print allocated job IDs or the dry-run preview as JSON |
| `quiet` | `bool` | suppress success output |
| `dry_run` | `bool` | print what the command would change, and the project revision, without writing |
| `if_revision` | `str` | apply only if the project revision is still this one, as printed by --dry-run |

## `Rotari.change`

```python
Rotari.change(target: Job | str | None = None, *, command: Sequence[str] | None = None, **options: object) -> CommandResult
```

Change queued jobs, or with --run-id the jobs of that run, which replace the queue first; a command after the options replaces the jobs' command; put -- before it when combining with other edits.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `run_id` | `str` | first replace the queue with this run's jobs, then change them |
| `job_id` | `str` | target job ID |
| `job_name` | `str` | target job name |
| `stage` | `str` | change every job in a stage |
| `matrix` | `str` | change every job of a matrix, named by its base job name |
| `all` | `bool` | change every job |
| `executor` | `str` | replace job executor (choices: condor, local, lsf, pbs, sge, slurm, ssh) |
| `executor_options` | `Sequence[str]` | replace the whole list of executor options (to change one, use --set-executor-option); each value is split into words by shell quoting rules; may be repeated |
| `set_executor_option` | `Sequence[str]` | set one of the jobs' own executor options, given as one --NAME=VALUE word such as --mem=56G, keeping the others: each word giving --NAME a value with = is replaced, and the option is appended when none does; an error for a job without executor options of its own or with one giving --NAME without =; short forms such as -p are not matched; may be repeated; not with --executor-option, --clear-executor-options, or --profile |
| `clear_executor_options` | `bool` | clear executor options |
| `profile` | `str` | replace the jobs' executor and executor options with those of this executor profile, a [profiles.NAME] config table; not with --executor, --executor-option, --set-executor-option, or --clear-executor-options |
| `working_directory` | `str` | working directory for the job; by default, the directory where rotari run or retry is started |
| `clear_working_directory` | `bool` | clear the job working directory |
| `env` | `dict or Sequence[str]` | replace job environment variables; may be repeated |
| `set_env` | `dict or Sequence[str]` | add or replace one job environment variable without changing other variables; may be repeated; not with --env or --clear-env |
| `clear_env` | `bool` | clear job environment variables |
| `set_job_name` | `str` | replace job name |
| `depends_on` | `Sequence[str]` | replace prerequisites, each a job, stage, array, or matrix name or a job ID; may be repeated |
| `clear_depends_on` | `bool` | clear prerequisites |
| `depends_on_finished` | `Sequence[str]` | replace prerequisites that only need to finish, whatever their result, each a name or a job ID; may be repeated |
| `clear_depends_on_finished` | `bool` | clear prerequisites that only need to finish |
| `depends_on_task` | `Sequence[str]` | replace the arrays or matrices whose counterpart tasks must succeed first (see add --depends-on-task); may be repeated |
| `clear_depends_on_task` | `bool` | clear task dependencies whose counterparts must succeed |
| `depends_on_task_finished` | `Sequence[str]` | replace the arrays or matrices whose counterpart tasks must finish first, whatever their result; may be repeated |
| `clear_depends_on_task_finished` | `bool` | clear task dependencies whose counterparts only need to finish |
| `artifact` | `Sequence[str]` | replace the declared artifact paths (see add --artifact); may be repeated |
| `clear_artifacts` | `bool` | clear the declared artifact paths |
| `expect_written` | `Sequence[str]` | replace per-job output patterns that warn when missing; may be repeated |
| `clear_expect_written` | `bool` | clear per-job warning-only output patterns |
| `require_written` | `Sequence[str]` | replace per-job output patterns that fail the job when missing; may be repeated |
| `clear_require_written` | `bool` | clear per-job required output patterns |
| `require_readable` | `Sequence[str]` | replace the paths that must be readable on the node before the job's command starts; may be repeated |
| `clear_require_readable` | `bool` | clear the paths that must be readable before the job's command starts |
| `require_gpus` | `str` | replace the GPU count rotari probe checks on the node before the job's command starts (see add --require-gpus) |
| `clear_require_gpus` | `bool` | remove the GPU count checked before the job's command starts |
| `require_free` | `dict or Sequence[str]` | replace the directories and free space rotari probe checks on the node before the job's command starts (see add --require-free); may be repeated |
| `clear_require_free` | `bool` | remove the free space checked before the job's command starts |
| `tag` | `dict or Sequence[str]` | set or replace one KEY=VALUE tag (see add --tag), keeping the job's other tags; may be repeated |
| `clear_tag` | `Sequence[str]` | remove the tag with this key; may be repeated |
| `assume_gpus` | `str` | replace the fallback GPU count (see add --assume-gpus) |
| `clear_assume_gpus` | `bool` | remove the fallback GPU count |
| `assume_cpus` | `str` | replace the fallback CPU count (see add --assume-cpus) |
| `clear_assume_cpus` | `bool` | remove the fallback CPU count |
| `timeout` | `str` | replace the job timeout, such as 90m or 2h |
| `clear_timeout` | `bool` | remove the job timeout |
| `pending_limit` | `str` | replace the job's pending limit, such as 30m (see add --pending-limit) |
| `clear_pending_limit` | `bool` | remove the job's pending limit |
| `retry` | `str` | replace the job's retry limit; 0 disables retries |
| `clear_retry` | `bool` | use the run's --retry limit for the job again and remove its retry delay settings |
| `retry_delay` | `str` | replace the wait before the job's first retry, such as 30s |
| `retry_backoff` | `str` | replace the factor applied to the retry delay for each further retry |
| `retry_max_delay` | `str` | replace the upper limit of the retry delay |
| `retry_on` | `Sequence[str]` | replace the job's retry-on conditions: retry only failures matching one of them (exit:N[,N...], kind:KIND, or cause:NAME); may be repeated |
| `no_retry_on` | `Sequence[str]` | replace the job's no-retry-on conditions: never retry failures matching one of them (exit:N[,N...], kind:KIND, or cause:NAME); may be repeated |
| `clear_retry_on` | `bool` | remove the job's retry-on and no-retry-on conditions, so the run's apply again |
| `array_concurrency` | `str` | replace the array's limit on tasks running at once |
| `clear_array_concurrency` | `bool` | remove the array's limit on tasks running at once |
| `status` | `str` | mark the job with a status that result filters of the next run read in place of its recorded result (choices: success, failed, cancelled, unfinished) |
| `clear_status` | `bool` | remove the job's status mark |
| `quiet` | `bool` | suppress success output |
| `filter_command` | `str` | select jobs whose argv matches this Go regexp |
| `filter_tag` | `dict or Sequence[str]` | select jobs with this tag (see add --tag); when repeated, jobs with every one May be repeated. |
| `filter_stage` | `str` | select jobs in this stage; same as --stage |
| `filter_not_stage` | `Sequence[str]` | exclude jobs in this stage; may be repeated |
| `filter_matrix` | `str` | select jobs of this matrix, named by its base job name; same as --matrix |
| `filter_not_matrix` | `Sequence[str]` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `dry_run` | `bool` | print what the command would change, and the project revision, without writing |
| `if_revision` | `str` | apply only if the project revision is still this one, as printed by --dry-run |

## `Rotari.remove`

```python
Rotari.remove(target: Job | str | Sequence[Job | str] | None = None, **options: object) -> CommandResult
```

Remove queued jobs, or with --run-id jobs of that run, which replace the queue first.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `run_id` | `str` | first replace the queue with this run's jobs, then remove from them |
| `job_ids` | `Sequence[str]` | remove a job; may be repeated |
| `job_name` | `str` | remove a job by name |
| `stage` | `str` | remove every job in a stage |
| `matrix` | `str` | remove every job of a matrix, named by its base job name |
| `all` | `bool` | remove every job |
| `quiet` | `bool` | suppress success output |
| `filter_command` | `str` | select jobs whose argv matches this Go regexp |
| `filter_tag` | `dict or Sequence[str]` | select jobs with this tag (see add --tag); when repeated, jobs with every one May be repeated. |
| `filter_stage` | `str` | select jobs in this stage; same as --stage |
| `filter_not_stage` | `Sequence[str]` | exclude jobs in this stage; may be repeated |
| `filter_matrix` | `str` | select jobs of this matrix, named by its base job name; same as --matrix |
| `filter_not_matrix` | `Sequence[str]` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `dry_run` | `bool` | print what the command would change, and the project revision, without writing |
| `if_revision` | `str` | apply only if the project revision is still this one, as printed by --dry-run |

## `Rotari.copy`

```python
Rotari.copy(target: Run | str | None = None, **options: object) -> CommandResult
```

Copy the latest run's jobs into the queue.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `run_id` | `str` | source run ID; defaults to the latest run |
| `to_project` | `str` | copy into this project's queue instead, creating the project if needed; the copied jobs are unfinished there |
| `failed` | `bool` | short form of --filter-failed |
| `unfinished` | `bool` | short form of --filter-unfinished |
| `success` | `bool` | short form of --filter-success |
| `job_ids` | `Sequence[str]` | copy a job; may be repeated |
| `job_name` | `str` | copy a job by name |
| `stage` | `str` | only copy jobs in this stage, narrowed by any result filter |
| `matrix` | `str` | only copy jobs of this matrix, named by its base job name, narrowed by any result filter |
| `append` | `bool` | append to a non-empty queue |
| `overwrite` | `bool` | replace a non-empty queue |
| `quiet` | `bool` | suppress success output |
| `filter_failed` | `bool` | select jobs with a failed result |
| `filter_unfinished` | `bool` | select jobs without a finished result |
| `filter_success` | `bool` | select jobs with a successful result |
| `filter_exit_code` | `Sequence[str]` | select jobs with this exit code; may be repeated |
| `filter_failure_kind` | `Sequence[str]` | select jobs of this failure kind; may be repeated (choices: timeout, cancelled, blocked, oom, signal, missing_written, unreadable_path, unmet_requirement, budget, error) |
| `filter_diagnosis` | `Sequence[str]` | select failed jobs matching a current diagnosis rule; may be repeated |
| `filter_failure_cause` | `Sequence[str]` | select failed jobs that failure summaries group under this cause; may be repeated |
| `filter_host` | `Sequence[str]` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `filter_label` | `str` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `filter_started_after` | `str` | select jobs started at or after this time |
| `filter_started_before` | `str` | select jobs started before this time |
| `filter_finished_after` | `str` | select jobs finished at or after this time |
| `filter_finished_before` | `str` | select jobs finished before this time |
| `filter_longer_than` | `str` | select jobs running at least this long |
| `filter_shorter_than` | `str` | select jobs running less than this long |
| `filter_command` | `str` | select jobs whose argv matches this Go regexp |
| `filter_tag` | `dict or Sequence[str]` | select jobs with this tag (see add --tag); when repeated, jobs with every one May be repeated. |
| `filter_stage` | `str` | select jobs in this stage; same as --stage |
| `filter_not_stage` | `Sequence[str]` | exclude jobs in this stage; may be repeated |
| `filter_matrix` | `str` | select jobs of this matrix, named by its base job name; same as --matrix |
| `filter_not_matrix` | `Sequence[str]` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `dry_run` | `bool` | print what the command would change, and the project revision, without writing |
| `if_revision` | `str` | apply only if the project revision is still this one, as printed by --dry-run |

## `Rotari.run`

```python
Rotari.run(**options: object) -> Run
```

Execute queued commands, optionally selecting jobs from a run; jobs that depend on a selected job execute too.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `run_id` | `str` | build the run from this saved run without changing the next queue; without it, a result filter copies the latest run only into an empty queue and otherwise uses the queued jobs |
| `use_resubmit_options` | `bool` | when starting from a saved run in this project, append each executed job's saved resubmit options after its normal options; not with --smoke |
| `to_project` | `str` | start the run in this project instead, creating it if needed, from the selected jobs of the saved run (--run-id, else the latest run); all of them execute there and no result is carried |
| `run_name` | `str` | run name label |
| `actor` | `str` | who starts the run, such as an agent's name; recorded with the run and shown by show, runs, lineage, and the Web Activity page |
| `note` | `str` | why this run is made; recorded with the run and shown by show and lineage; add more later with rotari notes add |
| `local_concurrency` | `str` | most local jobs running at once; 0 or unset: no limit |
| `batch_concurrency` | `str` | most jobs submitted at once to each other executor (SSH, Slurm, PBS, LSF, SGE, HTCondor) without its own --<executor>-concurrency; 0 or unset: no limit |
| `total_concurrency` | `str` | most of the run's jobs running or submitted at once, on every executor; 0 or unset: no limit; to count the jobs of every run of a project, basedir, or masterdir, set total in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global] |
| `tag_concurrency` | `dict or Sequence[str]` | most of the run's jobs running or submitted at once with each value of tag KEY, such as idea=10; jobs without the tag are not limited; may be repeated; to count the jobs of every run of a project, basedir, or masterdir, set tag.KEY in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global] |
| `retry` | `str` | retry failed jobs up to N times; explicit cancellations are not retried |
| `retry_on` | `Sequence[str]` | retry only failures matching one of these conditions: exit:N[,N...], kind:KIND, or cause:NAME; jobs with their own conditions keep them; may be repeated |
| `no_retry_on` | `Sequence[str]` | never retry failures matching one of these conditions, checked before --retry-on; jobs with their own conditions keep them; may be repeated |
| `failed` | `bool` | short form of --filter-failed; only execute failed jobs, others carry forward their previous result |
| `unfinished` | `bool` | short form of --filter-unfinished; only execute unfinished jobs, others carry forward their previous result |
| `success` | `bool` | short form of --filter-success; only execute successful jobs, others carry forward their previous result |
| `job_ids` | `Sequence[str]` | only execute this job and the jobs that depend on it, through --depends-on, --depends-on-finished, or --depends-on-task; may be repeated; not with a result filter; others carry forward their previous result |
| `job_name` | `str` | only execute this job by name |
| `stage` | `str` | only execute jobs in this stage, narrowed by any result filter; others carry forward their previous result |
| `matrix` | `str` | only execute jobs of this matrix, named by its base job name, narrowed by any result filter; others carry forward their previous result |
| `partial_array` | `bool` | with a result filter, select array jobs per task instead of all-or-nothing (default true); pass =false to re-execute the whole array when any task matches |
| `async_` | `bool` | return after starting the run |
| `json` | `bool` | print the run ID and attempt states, or the dry-run plan, as JSON |
| `disconnect_action` | `str` | when the client is killed or its terminal closes, detach or cancel (default detach); Ctrl-D or the end of terminal input always detaches (choices: detach, cancel) |
| `quiet` | `bool` | suppress progress and completion output |
| `executor` | `str` | execution executor override (choices: condor, local, lsf, pbs, sge, slurm, ssh) |
| `env` | `str` | caller environment propagation mode (default ALL) (choices: ALL, NONE) |
| `save_env` | `bool` | save the values of the environment the jobs inherit, secrets included, in a file only you can read, until the run finishes, so that rotari continue restores them if the run is interrupted |
| `notify` | `str` | always: notify how the run ended, whatever run_success and run_failure in notifications.toml select; never: notify nothing of this run (default: as notifications.toml says) (choices: always, never) |
| `match_by` | `str` | job identity matching (choices: job-id, fingerprint, id-and-fingerprint) |
| `executor_options` | `Sequence[str]` | option passed to the executor (sbatch/qsub/bsub/condor_submit/ssh) of jobs without their own; each value is split into words by shell quoting rules; may be repeated |
| `watch_dir` | `Sequence[str]` | record which files under this directory, absolute or relative to each job's working directory, each attempt changed, and warn when another job also wrote one; not for SSH jobs; may be repeated |
| `expect_written` | `Sequence[str]` | warn when a successful job wrote no file matching this pattern; relative to each job's working directory or absolute; requires --watch-dir, not supported for SSH; does not change success or retry selection; may be repeated |
| `smoke` | `bool` | instead, try each job the run would execute once, changed as the [smoke] config section says (such as a shorter size and a time limit) and with ROTARI_SMOKE=1, in the project PROJECT.smoke, leaving this project's queue and history unchanged; reports whether each job passed: exited 0 and wrote each expect_written file |
| `then_run` | `bool` | with --smoke, start the real run with the same selection and options once every job passed; when any failed, start nothing and exit non-zero |
| `smoke_env` | `dict or Sequence[str]` | with --smoke, set this variable in each job, over its own value and the [smoke] env; may be repeated |
| `smoke_executor_option` | `Sequence[str]` | with --smoke, give each job this executor option instead of its own and the [smoke] executor options; may be repeated |
| `smoke_timeout` | `str` | with --smoke, each job's timeout instead of its own and the [smoke] timeout, such as 5m |
| `ssh_concurrency` | `str` | SSH executor concurrency |
| `ssh_options` | `Sequence[str]` | SSH executor dispatch options; may be repeated |
| `slurm_concurrency` | `str` | Slurm executor concurrency |
| `slurm_options` | `Sequence[str]` | Slurm executor dispatch options; may be repeated |
| `slurm_submit_interval` | `str` | minimum Slurm submission interval |
| `slurm_submit_retry_limit` | `str` | maximum retries for transient Slurm submission failures |
| `pbs_concurrency` | `str` | PBS executor concurrency |
| `pbs_options` | `Sequence[str]` | PBS executor dispatch options; may be repeated |
| `pbs_submit_interval` | `str` | minimum PBS submission interval |
| `pbs_submit_retry_limit` | `str` | maximum retries for transient PBS submission failures |
| `lsf_concurrency` | `str` | LSF executor concurrency |
| `lsf_options` | `Sequence[str]` | LSF executor dispatch options; may be repeated |
| `lsf_submit_interval` | `str` | minimum LSF submission interval |
| `lsf_submit_retry_limit` | `str` | maximum retries for transient LSF submission failures |
| `sge_concurrency` | `str` | SGE executor concurrency |
| `sge_options` | `Sequence[str]` | SGE executor dispatch options; may be repeated |
| `sge_submit_interval` | `str` | minimum SGE submission interval |
| `sge_submit_retry_limit` | `str` | maximum retries for transient SGE submission failures |
| `condor_concurrency` | `str` | HTCondor executor concurrency |
| `condor_options` | `Sequence[str]` | HTCondor submit commands as KEY=VALUE, such as request_gpus=1; may be repeated |
| `condor_submit_interval` | `str` | minimum HTCondor submission interval |
| `condor_submit_retry_limit` | `str` | maximum retries for transient HTCondor submission failures |
| `filter_failed` | `bool` | select jobs with a failed result |
| `filter_unfinished` | `bool` | select jobs without a finished result |
| `filter_success` | `bool` | select jobs with a successful result |
| `filter_exit_code` | `Sequence[str]` | select jobs with this exit code; may be repeated |
| `filter_failure_kind` | `Sequence[str]` | select jobs of this failure kind; may be repeated (choices: timeout, cancelled, blocked, oom, signal, missing_written, unreadable_path, unmet_requirement, budget, error) |
| `filter_diagnosis` | `Sequence[str]` | select failed jobs matching a current diagnosis rule; may be repeated |
| `filter_failure_cause` | `Sequence[str]` | select failed jobs that failure summaries group under this cause; may be repeated |
| `filter_changed` | `bool` | select queued jobs whose definition changed from the reference run |
| `filter_new` | `bool` | select queued jobs with no matching job in the reference run |
| `filter_host` | `Sequence[str]` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `filter_label` | `str` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `filter_started_after` | `str` | select jobs started at or after this time |
| `filter_started_before` | `str` | select jobs started before this time |
| `filter_finished_after` | `str` | select jobs finished at or after this time |
| `filter_finished_before` | `str` | select jobs finished before this time |
| `filter_longer_than` | `str` | select jobs running at least this long |
| `filter_shorter_than` | `str` | select jobs running less than this long |
| `filter_command` | `str` | select jobs whose argv matches this Go regexp |
| `filter_tag` | `dict or Sequence[str]` | select jobs with this tag (see add --tag); when repeated, jobs with every one May be repeated. |
| `filter_stage` | `str` | select jobs in this stage; same as --stage |
| `filter_not_stage` | `Sequence[str]` | exclude jobs in this stage; may be repeated |
| `filter_matrix` | `str` | select jobs of this matrix, named by its base job name; same as --matrix |
| `filter_not_matrix` | `Sequence[str]` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `dry_run` | `bool` | print what the command would change, and the queue and plan revision, without writing |
| `if_revision` | `str` | apply only if the queue and plan revision is still this one, as printed by --dry-run |

## `Rotari.retry`

```python
Rotari.retry(**options: object) -> Run
```

Run failed and unfinished jobs; with --job-id, run those jobs; jobs that depend on them execute too.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `run_id` | `str` | build the retry from this saved run without changing the next queue; without it, retry copies the latest run only into an empty queue and otherwise uses the queued jobs |
| `use_resubmit_options` | `bool` | when starting from a saved run in this project, append each executed job's saved resubmit options after its normal options; not with --smoke |
| `to_project` | `str` | start the run in this project instead, creating it if needed, from the selected jobs of the saved run (--run-id, else the latest run); all of them execute there and no result is carried |
| `run_name` | `str` | run name label |
| `actor` | `str` | who starts the run, such as an agent's name; recorded with the run and shown by show, runs, lineage, and the Web Activity page |
| `note` | `str` | why this run is made; recorded with the run and shown by show and lineage; add more later with rotari notes add |
| `local_concurrency` | `str` | most local jobs running at once; 0 or unset: no limit |
| `batch_concurrency` | `str` | most jobs submitted at once to each other executor (SSH, Slurm, PBS, LSF, SGE, HTCondor) without its own --<executor>-concurrency; 0 or unset: no limit |
| `total_concurrency` | `str` | most of the run's jobs running or submitted at once, on every executor; 0 or unset: no limit; to count the jobs of every run of a project, basedir, or masterdir, set total in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global] |
| `tag_concurrency` | `dict or Sequence[str]` | most of the run's jobs running or submitted at once with each value of tag KEY, such as idea=10; jobs without the tag are not limited; may be repeated; to count the jobs of every run of a project, basedir, or masterdir, set tag.KEY in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global] |
| `retry` | `str` | retry failed jobs up to N times; explicit cancellations are not retried |
| `retry_on` | `Sequence[str]` | retry only failures matching one of these conditions: exit:N[,N...], kind:KIND, or cause:NAME; jobs with their own conditions keep them; may be repeated |
| `no_retry_on` | `Sequence[str]` | never retry failures matching one of these conditions, checked before --retry-on; jobs with their own conditions keep them; may be repeated |
| `failed` | `bool` | only execute failed jobs, instead of failed and unfinished jobs; others carry forward their previous result |
| `unfinished` | `bool` | only execute unfinished jobs, instead of failed and unfinished jobs; others carry forward their previous result |
| `success` | `bool` | only execute successful jobs, instead of failed and unfinished jobs; others carry forward their previous result |
| `job_ids` | `Sequence[str]` | only execute this job and the jobs that depend on it, through --depends-on, --depends-on-finished, or --depends-on-task, instead of failed and unfinished jobs; may be repeated |
| `job_name` | `str` | only execute this job by name |
| `stage` | `str` | only retry jobs in this stage |
| `matrix` | `str` | only retry jobs of this matrix, named by its base job name |
| `partial_array` | `bool` | with a result filter, select array jobs per task instead of all-or-nothing (default true); pass =false to re-execute the whole array when any task matches |
| `async_` | `bool` | return after starting the run |
| `json` | `bool` | print the run ID and attempt states, or the dry-run plan, as JSON |
| `disconnect_action` | `str` | when the client is killed or its terminal closes, detach or cancel (default detach); Ctrl-D or the end of terminal input always detaches (choices: detach, cancel) |
| `quiet` | `bool` | suppress progress and completion output |
| `executor` | `str` | execution executor override (choices: condor, local, lsf, pbs, sge, slurm, ssh) |
| `env` | `str` | caller environment propagation mode (default ALL) (choices: ALL, NONE) |
| `save_env` | `bool` | save the values of the environment the jobs inherit, secrets included, in a file only you can read, until the run finishes, so that rotari continue restores them if the run is interrupted |
| `notify` | `str` | always: notify how the run ended, whatever run_success and run_failure in notifications.toml select; never: notify nothing of this run (default: as notifications.toml says) (choices: always, never) |
| `match_by` | `str` | job identity matching (choices: job-id, fingerprint, id-and-fingerprint) |
| `executor_options` | `Sequence[str]` | option passed to the executor (sbatch/qsub/bsub/condor_submit/ssh) of jobs without their own; each value is split into words by shell quoting rules; may be repeated |
| `watch_dir` | `Sequence[str]` | record which files under this directory, absolute or relative to each job's working directory, each attempt changed, and warn when another job also wrote one; not for SSH jobs; may be repeated |
| `expect_written` | `Sequence[str]` | warn when a successful job wrote no file matching this pattern; relative to each job's working directory or absolute; requires --watch-dir, not supported for SSH; does not change success or retry selection; may be repeated |
| `smoke` | `bool` | instead, try each job the run would execute once, changed as the [smoke] config section says (such as a shorter size and a time limit) and with ROTARI_SMOKE=1, in the project PROJECT.smoke, leaving this project's queue and history unchanged; reports whether each job passed: exited 0 and wrote each expect_written file |
| `then_run` | `bool` | with --smoke, start the real run with the same selection and options once every job passed; when any failed, start nothing and exit non-zero |
| `smoke_env` | `dict or Sequence[str]` | with --smoke, set this variable in each job, over its own value and the [smoke] env; may be repeated |
| `smoke_executor_option` | `Sequence[str]` | with --smoke, give each job this executor option instead of its own and the [smoke] executor options; may be repeated |
| `smoke_timeout` | `str` | with --smoke, each job's timeout instead of its own and the [smoke] timeout, such as 5m |
| `ssh_concurrency` | `str` | SSH executor concurrency |
| `ssh_options` | `Sequence[str]` | SSH executor dispatch options; may be repeated |
| `slurm_concurrency` | `str` | Slurm executor concurrency |
| `slurm_options` | `Sequence[str]` | Slurm executor dispatch options; may be repeated |
| `slurm_submit_interval` | `str` | minimum Slurm submission interval |
| `slurm_submit_retry_limit` | `str` | maximum retries for transient Slurm submission failures |
| `pbs_concurrency` | `str` | PBS executor concurrency |
| `pbs_options` | `Sequence[str]` | PBS executor dispatch options; may be repeated |
| `pbs_submit_interval` | `str` | minimum PBS submission interval |
| `pbs_submit_retry_limit` | `str` | maximum retries for transient PBS submission failures |
| `lsf_concurrency` | `str` | LSF executor concurrency |
| `lsf_options` | `Sequence[str]` | LSF executor dispatch options; may be repeated |
| `lsf_submit_interval` | `str` | minimum LSF submission interval |
| `lsf_submit_retry_limit` | `str` | maximum retries for transient LSF submission failures |
| `sge_concurrency` | `str` | SGE executor concurrency |
| `sge_options` | `Sequence[str]` | SGE executor dispatch options; may be repeated |
| `sge_submit_interval` | `str` | minimum SGE submission interval |
| `sge_submit_retry_limit` | `str` | maximum retries for transient SGE submission failures |
| `condor_concurrency` | `str` | HTCondor executor concurrency |
| `condor_options` | `Sequence[str]` | HTCondor submit commands as KEY=VALUE, such as request_gpus=1; may be repeated |
| `condor_submit_interval` | `str` | minimum HTCondor submission interval |
| `condor_submit_retry_limit` | `str` | maximum retries for transient HTCondor submission failures |
| `filter_failed` | `bool` | select jobs with a failed result |
| `filter_unfinished` | `bool` | select jobs without a finished result |
| `filter_success` | `bool` | select jobs with a successful result |
| `filter_exit_code` | `Sequence[str]` | select jobs with this exit code; may be repeated |
| `filter_failure_kind` | `Sequence[str]` | select jobs of this failure kind; may be repeated (choices: timeout, cancelled, blocked, oom, signal, missing_written, unreadable_path, unmet_requirement, budget, error) |
| `filter_diagnosis` | `Sequence[str]` | select failed jobs matching a current diagnosis rule; may be repeated |
| `filter_failure_cause` | `Sequence[str]` | select failed jobs that failure summaries group under this cause; may be repeated |
| `filter_changed` | `bool` | select queued jobs whose definition changed from the reference run |
| `filter_new` | `bool` | select queued jobs with no matching job in the reference run |
| `filter_host` | `Sequence[str]` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `filter_label` | `str` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `filter_started_after` | `str` | select jobs started at or after this time |
| `filter_started_before` | `str` | select jobs started before this time |
| `filter_finished_after` | `str` | select jobs finished at or after this time |
| `filter_finished_before` | `str` | select jobs finished before this time |
| `filter_longer_than` | `str` | select jobs running at least this long |
| `filter_shorter_than` | `str` | select jobs running less than this long |
| `filter_command` | `str` | select jobs whose argv matches this Go regexp |
| `filter_tag` | `dict or Sequence[str]` | select jobs with this tag (see add --tag); when repeated, jobs with every one May be repeated. |
| `filter_stage` | `str` | select jobs in this stage; same as --stage |
| `filter_not_stage` | `Sequence[str]` | exclude jobs in this stage; may be repeated |
| `filter_matrix` | `str` | select jobs of this matrix, named by its base job name; same as --matrix |
| `filter_not_matrix` | `Sequence[str]` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `dry_run` | `bool` | print what the command would change, and the queue and plan revision, without writing |
| `if_revision` | `str` | apply only if the queue and plan revision is still this one, as printed by --dry-run |

## `Rotari.notes`

```python
Rotari.notes(*, page: rotari.client.Run | str | None = None, search: str | None = None, all_basedirs: bool = False, config: str | None = None) -> dict[str, object]
Rotari.show_note(note_id: str, *, page: rotari.client.Run | str | None = None, config: str | None = None) -> dict[str, object]
Rotari.add_note(text: str | None = None, *, page: rotari.client.Run | str | None = None, title: str | None = None, document: str | os.PathLike[str] | None = None, url: str | None = None, app: str | os.PathLike[str] | None = None, app_command: collections.abc.Sequence[str] | None = None, config: str | None = None) -> dict[str, object]
Rotari.update_note(note_id: str, text: str | None = None, *, title: str | None = None, document: str | os.PathLike[str] | None = None, url: str | None = None, app: str | os.PathLike[str] | None = None, app_command: collections.abc.Sequence[str] | None = None, page: rotari.client.Run | str | None = None, config: str | None = None) -> dict[str, object]
Rotari.append_note(note_id: str, text: str, *, page: rotari.client.Run | str | None = None, config: str | None = None) -> dict[str, object]
Rotari.remove_note(note_id: str, *, page: rotari.client.Run | str | None = None, config: str | None = None) -> dict[str, object]
```

Keep notes in Markdown on Web UI pages, runs, and job attempts: why a run was made, or what its results showed.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `page` | `str` | the Web UI page, such as /, project/NAME, or project/NAME/run/RUN_ID, or a run ID, or an attempt ID for the notes on that attempt: with list, only its notes; with add, where the note goes (without it, the project's page when a project name is given, or else /); with the others, look for the note only there (needed when its ID is on more than one page) |
| `title` | `str` | with add and update, the note's title, one line; empty for none |
| `from` | `str` | with add and update, copy in a file, such as a report in Markdown, HTML, or PDF, or a directory of pages entered at index.html or index.md, with the images and other files they name; the Web UI opens the copy, which later changes to PATH do not reach. Hidden files are left out, and at most 2000 files and 50 MiB are taken. TEXT may then be left out |
| `url` | `str` | with add and update, link the note to a page elsewhere, such as a tracker's (http or https); cannot be combined with --from. TEXT may then be left out |
| `app` | `str` | with add and update, have the note hold an app: the command after --, which serves pages over HTTP on 127.0.0.1 at the port in ROTARI_LAUNCHER_PORT. The Web UI shows the command and runs it in DIR when a person presses Start app, if rotari web has --allow-exec and no other user can write DIR. Nothing is copied. Cannot be combined with --from or --url. TEXT goes before -- and may be left out |
| `revision` | `str` | with show, print what the note said at revision N, counted from 1, instead of now |
| `search` | `str` | with list, only the notes whose title or text contains every word of TEXT, ignoring case |
| `all_basedirs` | `bool` | with list, the notes of every known state directory (the registered ones and the default one), each under its path; cannot be combined with --basedir |

## `Rotari.reset`

```python
Rotari.reset(**options: object) -> CommandResult
```

Discard the current, not-yet-run queue.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `quiet` | `bool` | suppress success output |
| `dry_run` | `bool` | print what the command would change, and the project revision, without writing |
| `if_revision` | `str` | apply only if the project revision is still this one, as printed by --dry-run |

## `Rotari.wait`

```python
Rotari.wait(selector: Run | str | Sequence[Run | str] | None = None, **options: object) -> dict[str, object] | list[dict[str, object]]
```

Wait for selected runs; a project snapshots its currently active runs.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `disconnect_action` | `str` | when the wait client is killed or its terminal closes, detach or cancel selected runs (default detach); Ctrl-D or the end of terminal input always detaches (choices: detach, cancel) |
| `run_id` | `Sequence[str]` | run ID; may be repeated |
| `timeout` | `str` | maximum wait duration |
| `until_failure` | `bool` | return as soon as a job of the run has failed with no retry left, without waiting for the rest |
| `any` | `bool` | return as soon as one selected run ends, like a shell's wait -n, and name the runs still running, which continue |
| `quiet` | `bool` | suppress normal progress and completion output; keep failure diagnostics and JSON results |
| `all` | `bool` | without a selector, wait for every active run in the basedir, not only those started from this shell |

## `Rotari.show`

```python
Rotari.show(target: Run | Job | Sequence[Run] | Sequence[Job] | None = None, *, run: Run | str | None = None, **options: object) -> dict[str, object] | list[dict[str, object]]
```

Show details for a project, run, job, or attempt.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `run_id` | `str` | run ID or latest |
| `queue` | `bool` | show the current queue even when a run is selected |
| `job_ids` | `str` | job ID |
| `job_name` | `str` | job name |
| `failed` | `bool` | short form of --filter-failed |
| `unfinished` | `bool` | short form of --filter-unfinished |
| `success` | `bool` | short form of --filter-success |
| `stage` | `str` | show jobs in this stage only |
| `matrix` | `str` | show jobs of this matrix only, named by its base job name |
| `logs` | `bool` | print output logs for all jobs |
| `failed_logs` | `bool` | print output logs for failed jobs |
| `no_logs` | `bool` | show one job or attempt's details without logs or automatic following |
| `log_only` | `bool` | print only the log of one job or attempt, unchanged, for a pipe or a file; with --stream or --tail, that part of it |
| `stream` | `str` | show both streams or select stdout/stderr |
| `tail` | `str` | print only the last N lines of each log, with --logs, --failed-logs, --log-only, or a job's output |
| `follow` | `bool` | follow one selected log stream until the run completes |
| `no_pager` | `bool` | print logs directly instead of using a pager |
| `report` | `bool` | print a Markdown report: notes, a job table, and each job's evidence |
| `artifacts` | `bool` | list every artifact candidate of one job attempt instead of its logs |
| `wide` | `bool` | print the run or queue table in full: attempt IDs, submit times, expanded dependencies, whole commands, and the columns that are the same for every job |
| `filter_failed` | `bool` | select jobs with a failed result |
| `filter_unfinished` | `bool` | select jobs without a finished result |
| `filter_success` | `bool` | select jobs with a successful result |
| `filter_exit_code` | `Sequence[str]` | select jobs with this exit code; may be repeated |
| `filter_failure_kind` | `Sequence[str]` | select jobs of this failure kind; may be repeated (choices: timeout, cancelled, blocked, oom, signal, missing_written, unreadable_path, unmet_requirement, budget, error) |
| `filter_diagnosis` | `Sequence[str]` | select failed jobs matching a current diagnosis rule; may be repeated |
| `filter_failure_cause` | `Sequence[str]` | select failed jobs that failure summaries group under this cause; may be repeated |
| `filter_changed` | `bool` | select queued jobs whose definition changed from the reference run |
| `filter_new` | `bool` | select queued jobs with no matching job in the reference run |
| `filter_host` | `Sequence[str]` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `filter_label` | `str` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `filter_started_after` | `str` | select jobs started at or after this time |
| `filter_started_before` | `str` | select jobs started before this time |
| `filter_finished_after` | `str` | select jobs finished at or after this time |
| `filter_finished_before` | `str` | select jobs finished before this time |
| `filter_longer_than` | `str` | select jobs running at least this long |
| `filter_shorter_than` | `str` | select jobs running less than this long |
| `filter_command` | `str` | select jobs whose argv matches this Go regexp |
| `filter_tag` | `dict or Sequence[str]` | select jobs with this tag (see add --tag); when repeated, jobs with every one May be repeated. |
| `filter_stage` | `str` | select jobs in this stage; same as --stage |
| `filter_not_stage` | `Sequence[str]` | exclude jobs in this stage; may be repeated |
| `filter_matrix` | `str` | select jobs of this matrix, named by its base job name; same as --matrix |
| `filter_not_matrix` | `Sequence[str]` | exclude jobs of this matrix, named by its base job name; may be repeated |

## `Rotari.info`

```python
Rotari.info(**options: object) -> dict[str, object]
```

Show the current Rotari context and active run state.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `masterdir` | `str` | master registry directory |

## `Rotari.basedirs`

```python
Rotari.basedirs(**options: object) -> CommandResult
```

List registered state directories as CLI text.

| Option | Value | Description |
| --- | --- | --- |
| `masterdir` | `str` | master registry directory |

## `Rotari.projects`

```python
Rotari.projects(**options: object) -> CommandResult
```

List projects across known state directories.

| Option | Value | Description |
| --- | --- | --- |
| `masterdir` | `str` | master registry directory |

## `Rotari.runs`

```python
Rotari.runs(**options: object) -> list[dict[str, object]]
```

List active runs and recently finished runs across known state directories.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `masterdir` | `str` | master registry directory |
| `since` | `str` | include finished runs in this time window (default 1d), such as 24h or 7d; active or interrupted runs are always included; lifecycle filters narrow the results |
| `filter_running` | `bool` | select runs in the running lifecycle |
| `running` | `bool` | short form of --filter-running |
| `filter_interrupted` | `bool` | select runs in the interrupted lifecycle |
| `interrupted` | `bool` | short form of --filter-interrupted |
| `filter_incomplete` | `bool` | select runs in the incomplete lifecycle |
| `incomplete` | `bool` | short form of --filter-incomplete |
| `filter_finished` | `bool` | select runs in the finished lifecycle |
| `finished` | `bool` | short form of --filter-finished |
| `filter_failed` | `bool` | select runs in the failed lifecycle |
| `failed` | `bool` | short form of --filter-failed |
| `filter_cancelled` | `bool` | select runs in the cancelled lifecycle |
| `cancelled` | `bool` | short form of --filter-cancelled |

## `Rotari.jobs`

```python
Rotari.jobs(**options: object) -> list[dict[str, object]]
```

List running and recently finished jobs across known state directories.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `masterdir` | `str` | master registry directory |
| `since` | `str` | include jobs finished within this duration (default 1d), such as 24h or 7d; unfinished jobs are always included |
| `show` | `str` | list only jobs in these state groups, comma-separated: running (running, waiting, pending, suspended), failed (failed, blocked, cancelled), succeeded, or other (unknown and the rest) |
| `filter_failed` | `bool` | select jobs with a failed result |
| `filter_unfinished` | `bool` | select jobs without a finished result |
| `filter_success` | `bool` | select jobs with a successful result |
| `failed` | `bool` | short form of --filter-failed |
| `unfinished` | `bool` | short form of --filter-unfinished |
| `success` | `bool` | short form of --filter-success |
| `filter_running` | `bool` | select jobs in the running state |
| `running` | `bool` | short form of --filter-running |
| `filter_waiting` | `bool` | select jobs in the waiting state |
| `waiting` | `bool` | short form of --filter-waiting |
| `filter_suspended` | `bool` | select jobs in the suspended state |
| `suspended` | `bool` | short form of --filter-suspended |
| `filter_pending` | `bool` | select jobs in the pending state |
| `pending` | `bool` | short form of --filter-pending |
| `filter_unknown` | `bool` | select jobs in the unknown state |
| `unknown` | `bool` | short form of --filter-unknown |

## `Rotari.status`

```python
Rotari.status(**options: object) -> dict[str, object]
```

List every recorded run in this state directory, without modifying state.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `run_id` | `str` | show only this run |

## `Rotari.lineage`

```python
Rotari.lineage(target: Run | str | Sequence[Run | str] | None = None, **options: object) -> dict[str, object] | list[dict[str, object]]
```

List runs, summarize one run, or compare two runs.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `run_id` | `Sequence[str]` | run to summarize or compare instead of positional IDs; may be repeated |
| `latest` | `bool` | follow each job of the one given run through later retries, copies, and runs that added it again by name, and show its newest run, job ID, and status there |

## `Rotari.usage`

```python
Rotari.usage(**options: object) -> dict[str, object]
```

Summarize wall time and allocated CPU/GPU resource-hours across job attempts, with optional duration estimates by script.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `masterdir` | `str` | master registry directory |
| `by` | `Sequence[str]` | group by a tag key, project, script, stage, job-name, run-id, or job-id; may be repeated |
| `since` | `str` | include attempts started within this window (default 30d), such as 24h or 7d |
| `run_id` | `str` | limit usage to one run (requires a project); without --since, include the whole run |
| `success` | `bool` | include only successful attempts |
| `estimate` | `bool` | estimate median, range, sample count, and match level for each script using successful attempts of the last 90 days |
| `attempts` | `bool` | also list each group's attempts with run, job, start, wall time, CPU/GPU counts, resource-hours, and outcome |

## `Rotari.notifications`

```python
Rotari.notifications(**options: object) -> list[dict[str, object]]
```

List the notifications runs recorded for the Web inbox across known state directories, without marking them read.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `masterdir` | `str` | master registry directory |
| `since` | `str` | include notifications recorded in this time window (default 1d), such as 24h or 7d; notifications are kept for 10 days |
| `unread` | `bool` | list only notifications the Web inbox has not marked read |

## `Rotari.stickies`

```python
Rotari.stickies(*, page: rotari.client.Run | str | None = None, search: str | None = None, all_basedirs: bool = False, config: str | None = None) -> dict[str, object]
Rotari.show_sticky(note_id: str, *, page: rotari.client.Run | str | None = None, config: str | None = None) -> dict[str, object]
Rotari.add_sticky(text: str, *, page: rotari.client.Run | str | None = None, notify: bool = False, config: str | None = None) -> dict[str, object]
Rotari.update_sticky(note_id: str, text: str, *, page: rotari.client.Run | str | None = None, config: str | None = None) -> dict[str, object]
Rotari.append_sticky(note_id: str, text: str, *, page: rotari.client.Run | str | None = None, config: str | None = None) -> dict[str, object]
Rotari.remove_sticky(note_id: str, *, page: rotari.client.Run | str | None = None, config: str | None = None) -> dict[str, object]
```

Keep sticky notes on Web UI pages: a word for whoever opens the page next.

| Option | Value | Description |
| --- | --- | --- |
| `config` | `str` | config file to use |
| `page` | `str` | the Web UI page, such as /, project/NAME, or project/NAME/run/RUN_ID, or a run ID or an attempt ID for the run's page: with list, only its notes; with add, where the note goes (without it, the project's page when a project name is given, or else /); with the others, look for the note only there (needed when its ID is on more than one page) |
| `search` | `str` | with list, only the notes whose text contains every word of TEXT, ignoring case |
| `all_basedirs` | `bool` | with list, the notes of every known state directory (the registered ones and the default one), each under its path; cannot be combined with --basedir |
| `notify` | `bool` | with add, also put the note in the Web inbox as a notification |

<!-- END GENERATED CLI OPTIONS -->

## `Rotari.continue_run`

```python
Rotari.continue_run(target: Run | str | None = None, **options: object) -> Run | CommandResult
```

Continue an interrupted run under a replacement coordinator. `target` may be
a `Run` or run ID; without it, CLI project selection must identify exactly
one interrupted run. Options are `assume_stopped`, `accept_environment_change`,
`dry_run`, `json`, and `async_`. The dry-run result is a `CommandResult`;
otherwise the method returns a `Run` handle for the existing run.

::: rotari
    options:
      members:
        - Job
        - Run
        - FunctionJob
        - FunctionJobs
        - CommandResult
        - RotariError
        - JobError

::: rotari.dask_cluster.DaskCluster
    options:
      inherited_members: true

::: rotari.ray_cluster.RayCluster
    options:
      inherited_members: true

::: rotari.spark_cluster.SparkCluster
    options:
      inherited_members: true
