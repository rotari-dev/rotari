# Concepts

Projects, queues, runs, IDs, dependencies, and how rotari resolves the state directory and project.

## Projects, queues, runs, and state
### Project and queue
A project has one mutable queue of jobs ready to run and an immutable history
of completed runs. The live queue is `queue.json`. A run takes the queue when
it starts: its jobs move into `runs/<run-id>/commands.json`, and the queue is
left empty, keeping its default executor settings. Retries and filtered reruns
start new runs, so earlier history stays unchanged.

The queue therefore always holds the next run's jobs, never the jobs of a run
that has started:

- While the project is `idle`, the queue is the current work target and the
  default place to add or edit jobs.
- While runs are active, the project view shows those runs, and
  `add`, `copy`, `change`, `remove`, `import`, and `reset` prepare the next
  run in the queue. `reset` clears only that queue; it does not affect the
  active runs. Another ordinary `run` starts the queued batch immediately
  alongside them; no permission option is needed.
- An interrupted run remains a recovery target, but does not prevent
  unrelated runs from starting. Starting one warns about possibly surviving
  jobs without marking the interrupted run ended. Before reusing its results,
  preview `unlock --dry-run` and recover only after confirming unknown work
  stopped; verified active execution blocks recovery. Unknown evidence needs
  explicit `--assume-stopped`. Failed and unfinished jobs are rerun from the
  run with `rotari retry --run-id RUN_ID`.

```text
<basedir>/projects/<project>/
├── queue.json                 # current queue
├── meta.json                  # latest-started pointer and unsettled run lifecycles
├── limits/                    # jobs the project's concurrency limits count, when it has some
├── run-locks/<run-id>          # each run's PID, host, and PID namespace
├── supervisors/<instance-id>/  # each supervisor's lease and PID record
└── runs/
    └── <run-id>/              # immutable run history
        ├── commands.json      # command snapshot
        ├── context.json       # execution context and config snapshot paths
        ├── sources.json       # git or jj revision the executed jobs ran from
        ├── notes.jsonl        # notes on the run and its jobs, appended only
        ├── heartbeat.json     # rewritten every 30 s by the run's coordinator while it is active
        ├── cancels.jsonl      # each cancel request: who asked, which jobs, what happened, appended only
        ├── stale_lock_removed.json  # which command removed the lock of a run whose coordinator looked dead
        ├── summary.json       # run result
        └── <job-id>/
            └── attempts/<attempt-id>/
                ├── command.json
                ├── output     # merged log by default; stdout/stderr when separate
                ├── stdout     # separate-mode standard output
                ├── stderr     # separate-mode standard error
                ├── status.json
                └── ...        # executor-specific state
```

Files may appear incrementally while a run is active. When reading state
directly, treat a missing optional file as an incomplete result, not as a
success.

A project that runs on a schedule also has `workflow.yaml`, its
[workflow definition](WORKFLOW_MANIFESTS.md#workflow-definitions), and
`workflow-state.json`, whether it is on; see [Schedules](#schedules).

### Run and state

Each run records its own command snapshot, success/failure status, logs, and
metadata. The run empties the queue when it starts, and when it finishes, the
runner updates the project state and leaves the completed run immutable,
except for notes that `rotari note` appends, which makes retry loops and inspection easy to
reason about without losing the earlier outcome.

```mermaid
flowchart LR
  add([rotari add]) --> queue[(queue.json)]
  queue --> run([rotari run])
  run --> history[(runs/run-id/<br/>commands, logs, results)]
  run --> empty[(queue.json: empty)]
  empty -. next run .-> add

  classDef command fill:#e0e7ff,stroke:#4f46e5,color:#1e1b4b
  class add,run command
```

Each added command has a stable job ID. Use `add --job-name NAME` to give a
job a readable label, and `run --run-name NAME` (or `ROTARI_RUN_NAME`) to label
a run; the generated IDs remain available for unambiguous commands and paths. `run` saves the complete command
snapshot under `runs/<run-id>/`, together with a summary and each attempt's
configured log. By default stdout and stderr are merged into `output`;
`add --log-mode separate` stores them as `stdout` and `stderr`.
Repeated `--output FILE` and `--error FILE` add external destinations without
changing the internal log mode. If `--error` is omitted, stderr follows the
`--output` destinations too. Missing parent directories are created on the
execution host before the command starts; `--open-mode truncate` truncates
destinations once, while append is the default.
The queue was emptied at start; finishing never clears newly queued jobs.
The run can then be inspected or used
with selections such as `rotari retry`. The next `add` starts a new batch while
keeping the previous run history. Use `delete` to remove saved run logs
explicitly. Use `run --async` when an experiment should continue after the
terminal returns.

### Concurrent runs in one project

```sh
rotari add -p sweep -- python long_experiment.py
rotari run -p sweep --async
rotari add -p sweep -- python extra_experiment.py
rotari run -p sweep --async
rotari show -p sweep
rotari wait sweep
```

The second run does not change the first run's jobs. Adding jobs to an
already-started run is not supported. There is still one shared next queue:
two agents preparing it do not get separate drafts. Competing starts consume
the queued batch only once; a later ordinary start finds an empty queue.

Run options such as `--local-concurrency` limit one run: two runs with local
concurrency 8 can execute 16 jobs together. A run has no limit unless one is
set. To limit the jobs of several runs together, set a shared level in
config: `[concurrency.project]` in the project's config counts every run of
the project, `[concurrency.basedir]` every run of the basedir, and
`[concurrency.global]` every run of every basedir sharing the masterdir:

```toml
# <basedir>/projects/sweep/config.toml
[concurrency.project]
total = 16
tag.idea = 4
```

A job these limits have no room for waits, and `show` names the limit, such
as `project total limit (16/16)`; `rotari status` prints each level's counts.
See [shared concurrency limits](CONFIGURATION.md#shared-concurrency-limits).
Rotari does not isolate shared scripts, working directories, data, or output
paths. Give independent experiments distinct output locations.

`wait sweep` snapshots the active runs at invocation and excludes later
starts. Ctrl-C cancels only that selected set. Use `wait --run-id RUN_ID`
to follow just one run. Likewise, use `cancel RUN_ID` or
`resubmit RUN_ID JOB_ID --cancel` when repeated job IDs would be ambiguous.
`--yes` does not broaden selection.

`check sweep` reports queue readiness separately from active/interrupted IDs.
The latest run means latest started, not the last one to finish; default
saved-result sources use the newest-started settled run.

### Schedules

Three things hold jobs, and they differ in how long they keep them:

| | What it is | Kept in | Lasts |
| --- | --- | --- | --- |
| Queue | The draft of the next run | `queue.json` | Until a run takes its jobs |
| Workflow definition | Jobs, and when and where to run them | `workflow.yaml` | Until you delete it |
| Run | The record of one execution | `runs/<run-id>/` | Unchanged once finished |

A schedule is a project with a workflow definition. It is a project of its own,
not a setting of the one whose queue you scheduled. Scheduling the queue of
project `exp` as `nightly` makes the project `nightly`, with a copy of the
jobs:

```mermaid
flowchart TB
  subgraph exp ["Project exp: where you work"]
    queue[("Queue<br/>draft of the next run")]
    runs[("Runs you started")]
  end
  subgraph nightly ["Project nightly: the schedule"]
    definition[("Workflow definition<br/>when, where, and a copy of the jobs")]
    rounds[("Runs, one for each round")]
  end
  queue -- "rotari run<br/>takes the jobs" --> runs
  queue -- "Schedule…<br/>copies the jobs" --> definition
  definition -- "rotari web, each time:<br/>copies the jobs into a new run" --> rounds
  definition -. "Edit jobs<br/>copies them back" .-> queue
```

- **Scheduling copies, running takes.** The queue of `exp` keeps its jobs when
  you schedule it, and loses them when you run it. A schedule that runs
  [once](RUNNING.md#run-a-queue-on-a-schedule) is the exception: it takes them,
  as a run does.
- **The two are then apart.** What you add to the queue of `exp` reaches
  `nightly` only when you schedule it again under that name, which replaces
  the jobs there.
- **The queue of `nightly` is for the rounds.** Each round puts its jobs there
  for the moment it starts, so leave it empty: with other jobs in it, no round
  starts.
- **One project can have several schedules,** such as `nightly` and `weekly`,
  each a project with its own copy.

See [Run a queue on a schedule](RUNNING.md#run-a-queue-on-a-schedule) for how
to make one.

### Reusing results across runs

There are two ways to associate new-run jobs with earlier results:
**explicit carry-forward**, using a saved run or `copy` to retain the source
run/job/attempt, and **fingerprint matching**, comparing recorded command
inputs when you add the jobs again with new IDs. Both then use the same result
selection: `retry` reruns failed and unfinished jobs and carries successes
forward; an unfiltered `run` executes all queued jobs.
When a scheduler cannot establish a job's result, rotari records the outcome
as `unknown`, not as a known failure or success. `jobs --unknown` finds these
jobs; `--failed` and automatic `retry` do not treat them as known failures.
A run with an unknown outcome still exits non-zero so callers do not mistake
uncertainty for success.

A fingerprint describes the command, explicit job environment and working
directory, matrix values, and array task number. It is not a hash of scripts,
data, inherited environment, or source revision, and it is not an artifact
cache or file freshness check. See [Rerunning a job-generating
script](RECOVERING.md#rerunning-a-job-generating-script) before relying on
automatic matching.

### Workflow and execution environment

A queue, a run's command snapshot, and an exported workflow describe the
command layer only: each job's command, its own `--env` and
`--working-directory`, and scheduling settings such as dependencies,
timeouts, and retries. Without a [job environment](CONFIGURATION.md#job-environment)
declaration, the CLI takes the directory and environment from the shell
that starts the run:

```sh
cd ~/exp-a && rotari run   # jobs start in ~/exp-a with this shell's environment
cd ~/exp-b && rotari retry # jobs start in ~/exp-b with this shell's environment
```

So the same queue or workflow can be run again from another directory, or
after activating another environment, without editing it. Pin a job to a
directory or variable with `add --working-directory` or `add --env` when it
must not depend on where it is run from. CLI and Python starts default to
`ALL`, MCP starts to `NONE`. Use `--env=NONE` on the CLI to omit ordinary
caller variables except those explicitly passed.
Job `--env` values still apply in either mode, and `PWD` always reflects the
effective job working directory. `ALL` may propagate secrets to remote
executors and scheduler records, so it is not secret management.

This holds whatever else is running: every run has its own supervisor process,
started by `run` or `retry` as its child, so one run never takes the directory
or environment of another. The run records its caller's directory in
`context.json`, and jobs see it as `ROTARI_CWD`; the caller's environment is
not recorded in that context file. The `environment` entry records the
mode and its source. For MCP, `cwd` selects the working directory, not
the environment: inherited variables come from the server.

### IDs and location resolution

Rotari uses three different IDs:

| ID | Meaning |
| --- | --- |
| `run-id` | One execution of a project queue. It identifies the run snapshot, summary, and history. |
| `job-id` | A logical job in a queue or run. For an array, expanded task IDs look like `job-id-1`, `job-id-2`, and so on. |
| `attempt-id` | One concrete execution of one logical job, including a retry. It identifies the attempt output and status. |

The `run-id` identifies a run and provides its project location. An
`attempt-id` identifies one job execution and provides its `job-id` and
`run-id`, so the command can resolve the same project location from the attempt
alone.

A run ID begins with the UTC second the run started, as in
`20261112-030405-1a2b3c4d`. The latest-started run of a project is the one the
project last started, not the last one to finish. When that run
has been deleted, it is the run that started last; runs begun in the same
second are ordered by when they actually started. `latest` is the newest
such settled run. Default reusable sources for `copy`, `export`, and filtered
`run` / `retry` skip active and interrupted runs, while project `show` and
`wait` consider all active runs. The commands and the Web UI use the same
start order, whatever the runs' names or file times.

`show` accepts a `RUN_ID`, `ATTEMPT_ID`,
`JOB_ID`, or job name as its optional positional argument. The associated run,
project, and basedir are resolved automatically when the selector identifies
them.

| Selector | Information available for resolution | Options that can be omitted |
| --- | --- | --- |
| `show RUN_ID` | `run-id`, `basedir`, and `project` | `--basedir/-b`, `--project-name/-p` |
| `show ATTEMPT_ID` | `attempt-id`, `job-id`, `run-id`, `basedir`, and `project` | `--basedir/-b`, `--project-name/-p`, `--run-id/-r` |
| `show JOB_ID` / `show JOB_NAME` | unambiguous matching job, with queue priority over run candidates | `--job-id/-j`, `--job-name` |

When a selector matches more than one project, run, or job, `show` reports an
ambiguous-selector error instead of choosing silently. Use explicit options to
disambiguate. The option forms remain available when composing commands or
when an exact run/job context is required:

```sh
# These are equivalent exact selectors
rotari show -b BASE_DIR -p PROJECT_NAME -r RUN_ID
rotari show -r RUN_ID
rotari show RUN_ID # ID can be passed positionally; -r can be omitted

rotari show -b BASE_DIR -p PROJECT_NAME -r RUN_ID -j ATTEMPT_ID
rotari show -j ATTEMPT_ID
rotari show ATTEMPT_ID
```

The following commands accept an `ATTEMPT_ID` as their `--job-id/-j` selector:

- `ATTEMPT_ID` supported: `show`, `cancel`, `suspend`, `resume`, `copy`,
  `run`, `retry`.
- `ATTEMPT_ID` not supported: `add`, `change`, `remove`, `delete`, `wait`.
  These commands operate on queue definitions or whole runs, not individual attempts.

`ATTEMPT_ID` and `RUN_ID` include the run and job context needed for resolution.
`JOB_ID` does not, so the following `JOB_ID` forms are equivalent only when no
other searched run or queue contains the same job ID.

```sh
rotari show -b BASE_DIR -p PROJECT_NAME -r RUN_ID -j JOB_ID
rotari show -j JOB_ID

rotari copy -b BASE_DIR -p PROJECT_NAME -r RUN_ID -j JOB_ID
rotari copy -r RUN_ID -j JOB_ID
```

Projects, run IDs, and job IDs can also be passed positionally when a command
accepts one. A positional argument means the same thing whatever options are
given, and options may follow it, except in `add` and `change`:

```sh
rotari show PROJECT_NAME
rotari show JOB_ID
rotari copy -j JOB_ID RUN_ID
rotari remove JOB_ID OTHER_JOB_ID
rotari delete RUN_ID
rotari unlock PROJECT_NAME --run-id RUN_ID
rotari cancel JOB_ID OTHER_JOB_ID
rotari cancel RUN_ID
rotari suspend ATTEMPT_ID
rotari resume ATTEMPT_ID
rotari export RUN_ID_OR_PROJECT [OUTPUT_FILE]
rotari import FILE PROJECT
```

These positional forms cannot be combined with the corresponding `--run-id/-r`
or `--job-id/-j` option. For export, `TARGET` names a project or run; use
`--project-name/-p` when explicitly combining a project and a run. `delete`
without an ID still removes all saved runs.
For `cancel`, `suspend`, and `resume`, a positional `JOB_ID` or `ATTEMPT_ID`
selects jobs the same way `--job-id/-j` does; a bare `RUN_ID` only locates the
target run through the run registry and is not itself a job selector, so it
behaves like omitting `--job-id/-j` (all running jobs in that run). The run
must be the project's active run: a finished run's ID is an error rather than
acting on whatever run is active now. An array job's ID selects its running
tasks, and without `--project-name/-p` a `JOB_ID` is looked for in the active
run of every project.

Without `--basedir/-b`, the read-only commands `show`, `wait`, `export`,
`lineage`, `info`, and `check` search the basedir selected by options or
defaults first. If they do not find the requested project or selector there,
they also search the default and registered basedirs (see `rotari basedirs`).
If multiple targets match in that fallback search, the error lists the
candidates; pass `--basedir` to limit the search. Commands that run or change
jobs, such as `run`, `copy`, `change`, and `cancel`, use only the state
directory they resolve. With `-p`, a job selector stays within the named
project; a project default from the environment or config is only preferred,
so a missed job selector falls back across projects.

## Dependencies and stages

Jobs can depend on other jobs, named by their name or job ID, or on a stage:
a dependent job waits until its prerequisites succeed, or, with `--depends-on-finished`, until they finish
regardless of result. Stages group jobs that may run concurrently and provide
a convenient dependency barrier. See
[Dependencies and stages](RUNNING.md#dependencies-and-stages) for usage and
selection options.

## State and project resolution

Rotari resolves the state directory before it resolves the project name. The
first matching state-directory entry wins:

The resolution order for the state directory is:
1. `--basedir/-b` option
2. `ROTARI_BASEDIR` environment variable
3. Cwd `.rotari.toml` `basedir`, then global config `basedir`
4. `./.rotari-state` (if it exists in the current directory)
5. Default location (`$XDG_STATE_HOME/rotari` or `~/.local/state/rotari`)

The resolution logic for the project name when `--project-name/-p` is omitted is:
1. `--project-name/-p` option
2. `ROTARI_PROJECT_NAME` environment variable
3. Selected basedir, cwd workspace, then global config `project-name`
4. Automatically select if exactly one project exists in the state directory
5. Default project name (`default`) if no projects exist yet (if multiple projects exist, an error will prompt you to specify one)

`rotari init [BASEDIR [PROJECT]]` writes cwd workspace defaults and creates
their basedir, empty and registered, but no project. `rotari basedirs create
PATH` creates an empty basedir anywhere, as the Web UI's sidebar **+** does.
Workspace discovery never searches parents. Normal config values merge
global → workspace → basedir → project; location keys are restricted to avoid
cycles. See [Configuration](CONFIGURATION.md#configuration-files).

When a basedir that you name with `--basedir`, `ROTARI_BASEDIR`, or a config
`basedir` does not exist, commands that only read state, such as `check`,
`show`, `jobs`, and `projects`, warn that it does not exist and say where it
came from, so a mistyped path does not look like an empty basedir. They
otherwise treat it as empty, since a basedir that was not created ahead of
time exists only after its first run; commands that write state, such as
`add`, create it. The default
location reads as empty before your first run, without a warning. Commands
that list every registered basedir emit one aggregate warning when directories
were removed, while continuing to list the others. Use `rotari gc --dry-run`
to review stale entries and `rotari gc` to remove them from the registry; the
Web UI marks them **missing** until then.

These rules apply consistently to commands that do not identify an existing
run through its run registry. Use `--basedir/-b` and `--project-name/-p` when a
command must target a specific location explicitly.

## Internal execution model

How `run` executes jobs through a per-run supervisor is described in
[Code architecture](ARCHITECTURE.md#processes).
