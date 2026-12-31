# Configuration

Config files, environment variables, run completion webhooks, and shell completion.

## Configuration files

Run the following command to choose a config file location interactively and
generate a template. The available options and their descriptions are shown
there.

```sh
rotari config
```

Use `rotari config --list` to list every existing config file—including
`notifications.toml`—found in the global and basedir locations, cwd workspace
`.rotari.toml`, plus every
project below the basedir. It groups common files under `Common:` and
project-specific files under `Projects:`, with each project name followed by
indented paths. This is an inventory, including files in unselected projects.
Supplying `--project-name` limits the project-specific entries to
that project.

```sh
rotari config --list --basedir DIR
```

The resolution order is:

```text
CLI option (e.g., --retry)
environment variable (e.g., ROTARI_RUN_RETRY)
configuration value (from merged files)
built-in default
```

Commands that load configuration accept `--config FILE` to use a specific
YAML, TOML, or JSON file instead of looking in the project, basedir, workspace, and global
locations. Both `--config FILE` and `--config=FILE` are supported. An explicitly
selected file must exist and parse successfully; `--config` itself cannot be
set by an environment variable or another config file.
An option that may be repeated, such as `--executor-option`, `--env`, or
`--watch-dir`, takes its values from one level only: values on the command
line replace those of the environment and the configuration, rather than
adding to them.
This value precedence applies across commands; see the
[CLI contract](https://github.com/rotari-dev/rotari/blob/main/contracts/03-server-and-command-interfaces.md#cli-presentation).

A value that an option cannot use is an error, not a reason to fall back to
the default. For example, `retry = 1.5`, `quiet = "maybe"`, or
`ROTARI_RUN_RETRY=lots` stops the command with a message naming the option,
the value, and the variable or config file it came from:

```text
invalid retry 1.5 in global config /home/me/.config/rotari/config.toml: want a whole number
```

This applies even when the command line gives the option, so a wrong setting
does not stay unnoticed. A command reports only the options it has: a root
`retry` value is checked by `run` and `retry`, not by `show`. An empty
environment variable, such as `ROTARI_RUN_RETRY=`, leaves an option with a
boolean, number, duration, or fixed set of choices unset. `--help` still
works and lists each problem as a warning.

Command help remains available if the selected configuration file is missing
or malformed: for example, `rotari run --config missing.toml --help` prints a
warning on stderr and help on stdout, exiting successfully. In that case,
help uses built-in and environment defaults rather than configuration values.
When the file loads successfully, help still shows the configured defaults.
Normal execution continues to fail on configuration errors; `--help` used as
an option value or inside an `add`/`change` job command is not a help request.

Without `--config`, ordinary configuration merges **global → workspace →
basedir → project**. Global, basedir, and project directories accept one of
`config.yaml`, `config.toml`, or `config.json`; multiple formats in one scope
are an error. Workspace configuration is only `.rotari.toml` in the **current
working directory**: parent directories are never searched. Malformed or
unreadable discovered files fail with their scope and path.

Maps merge recursively; higher-scope scalars and arrays replace lower ones.
`null` is unspecified and retains the lower value; `false`, `0`, and `""` are
explicit values. After merging, a command section (such as `[run]`) overrides
the root key, even when that section originated in a lower scope. CLI and
environment overrides still win. Output paths such as `export --output` are
command-line-only.

A few `rotari web` options are read only from the global config and a file named
with `--config`, besides the command line and the environment:
`allow-terminal`, `allow-exec`, and `allowed-host`, and `host` and `auth-token`
on a server with job control, the default. A workspace, basedir, or project
config's value for them is ignored with a warning, and so is that of a global
or `--config` file another user could change (one in a group-writable
directory, for example); see
[Setting them in a config or the environment](WEB.md#setting-them-in-a-config-or-the-environment).

### Workspace defaults and initialization

Use `rotari init` when you want **one experiment working directory paired
with its own job and log storage**. Run it once in that directory to record
the basedir and default project. Subsequent commands from the same directory
automatically load those defaults: `add` and `run` use that storage, and
`show` inspects the same experiment without repeating `--basedir` and
`--project-name`.

This is why `init` exists separately from `config`: `rotari config` generates
a template for general configuration, while `rotari init` fills in the two
location defaults that associate a working directory with its experiment
history. They use the same configuration mechanism, not separate kinds of
workspace.

Run `rotari init [BASEDIR [PROJECT]]` from the experiment directory:

```sh
mkdir experiment-a
cd experiment-a
rotari init .rotari-state sweep

rotari add python train.py --lr 0.1
rotari run
rotari show
# Limit the cross-workspace job listing to this experiment's storage.
rotari jobs --basedir .rotari-state
```

It creates `.rotari.toml` with `basedir` and `project-name` filled in; other
settings remain commented out, as in the template from `rotari config`:

```toml
basedir = ".rotari-state"
project-name = "sweep"
```

Both arguments are optional: `BASEDIR` defaults to `.rotari-state` and
`PROJECT` to the current directory's name, so `rotari init` in a repository
named `experiment-a` names its project `experiment-a`. The basedir must be a
relative path; the project must be a single safe name (not `.`, `..`, or
`latest`, and containing no `/` or `\\`). When the directory's name cannot
be a project name, `init` fails and asks for `PROJECT` rather than choosing
another name. `init` prints the basedir and project it wrote, and the
basedir's absolute path.

Because commands use the workspace's project, pass `--project-name` only to
reach another project. `add --project-name NAME` and `import FILE NAME`
create `NAME` if it does not exist; when a config file names a different
project, they warn that they created a project commands without
`--project-name` will not use, which catches a mistyped or guessed name.
Most other commands given a project that does not exist fail and list the
projects in the state directory.

With the example above, job definitions, run history, and captured stdout and
stderr logs live under `experiment-a/.rotari-state`. Initializing another
experiment directory the same way gives it separate storage, even if it uses
the same project name.

`init` also creates the basedir, empty, and registers it, so it is listed by
`rotari basedirs` and in the Web UI sidebar at once; the project is created
by the first `add`. A basedir that already exists is only registered. A
`BASEDIR` that names a non-empty directory other than a basedir is refused
before `.rotari.toml` is written. `init` refuses to overwrite an existing
`.rotari.toml`, and then creates nothing; edit that file to change the
defaults. The association applies only when
invoking rotari from that directory, not its subdirectories. CLI options and
environment variables can override it. It does not change the working
directory in which jobs execute; see
[Workflow and execution environment](CONCEPTS.md#workflow-and-execution-environment).

Coding agents that follow `rotari guide` ask before their first `add` whether
to run `rotari init` in the project root, unless a basedir is already chosen
(by `--basedir`, `ROTARI_BASEDIR`, a config file, or an existing
`./.rotari-state`). An agent that cannot ask uses the default location and
reports where the state went. `init` does not edit `.gitignore`; the agent
suggests adding `.rotari-state` there.

### Defaults for job options

An option that `rotari config` lists in a command's section takes its
default from that section. To give every job added from a workspace the same
executor and scheduler options, uncomment the keys in the `[add]` section of
the `.rotari.toml` that `rotari init` wrote; a second `[add]` table is a TOML
error:

```toml
[add]
executor = "slurm"
executor-option = ["--partition=gpu --exclude=node[01-02]", "--gres=gpu:1"]
```

Each `rotari add` then records them on the job as if they were on its
command line, and `rotari add --help` shows them as defaults. A local job
keeps the options and does not use them. `add --executor-option` on the
command line replaces the configured values, as `ROTARI_EXECUTOR_OPTIONS`
does. To give an added job other options, give them all on its command line;
to change queued jobs, replace them, or set one and keep the others:

```sh
rotari change --job-name eval --executor-option="--partition=cpu"
rotari change --job-name eval --set-executor-option=--mem=56G
```

To choose among several such sets by name, define them as
[executor profiles](#executor-profiles).

Keep these keys in `[add]`, not at the top level of the file. Top-level keys
apply to each command that reads the option, but the edit options of
`rotari change` are command-line-only: configuration and environment defaults
never rewrite existing jobs. Pass an option explicitly to `change` to edit it.
`[run] executor-option` instead applies when a run starts, to jobs without
executor options of their own; see
[Scheduler](EXECUTORS.md#scheduler).

The `[smoke]` section is not a command's defaults: it says what
`rotari run --smoke` changes in each job it tries, such as a shorter `env`,
executor options for trial jobs, and a timeout. Its keys are `env`,
`executor_options`, `slurm_options` and the other `<executor>_options`,
`timeout`, `expect_written`, and `per_matrix`; a smoke run refuses any
other. See [Smoke runs](RUNNING.md#smoke-runs).

### Job environment

`[environment]` applies at **run time**, including `retry`, smoke trials,
their follow-up runs and starts from Python or either MCP profile. It does
not edit queued jobs or their fingerprints. For example:

```toml
[environment]
mode = "NONE"
pass = ["HOME", "LANG"]
set = { PATH = "/work/.venv/bin:/usr/bin:/bin", HF_HOME = "/data/hf" }
```

- Without the section, CLI and Python runs inherit the launching process's
  environment (`ALL`); MCP jobs start with `NONE`. **If the section exists
  after merging, `mode` is required**, including with `run --env` or
  `retry --env`. That flag overrides only a valid declaration's mode.
- `NONE` starts with `PATH=/usr/local/bin:/usr/bin:/bin`, job variables
  and rotari metadata. `pass` adds named variables from the process
  starting the run. Missing names warn. With `ALL`, `pass` is redundant
  and produces a warning. For MCP, the source is the server, never a
  connecting shell. `cwd` chooses the workspace config.
- `set` assigns literal strings in both modes. There is **no expansion**
  of `~`, `$VAR` or other shell syntax. Use absolute paths. Setting `PATH`
  replaces even the `PATH` of a virtual environment activated in your shell.
- Config files merge in the usual order: global, workspace, basedir,
  project. `set` merges by variable name; a nearer `pass` replaces the
  whole list. A lower layer can supply `mode`. `rotari config --list`
  lists the files; `context.json` records the file supplying the mode.
- Highest priority first: rotari metadata, smoke overrides, the job's
  own `--env`, `set`, passed or inherited values, then the standard `PATH`.
  A retry reads current settings for jobs it executes. A resubmit within
  the same run and a smoke follow-up keep the original settings.

Check the mode, source, passed and set names and warnings with `run
--dry-run` before starting. This is **not secret management**. `set` values
are in the original config (including the current Web editor) and the run's
on-disk config snapshot. The Web snapshot view and static config copies
redact them. Explicit
variables may reach remote hosts, wrapper scripts and scheduler records.

### Executor profiles

A profile gives a name to an executor and its options, so a set of
scheduler options is written once instead of being copied into each
`rotari add`. Define it as a `[profiles.NAME]` table in any config file:

```toml
[profiles.large-gpu]
executor = "slurm"
executor-option = ["--partition=p1,p2,p3", "--exclude=gpu12"]

[profiles.small-gpu]
executor = "slurm"
executor-option = ["--partition=p1,p2,p3,p4", "--exclude=gpu12"]
```

and give its name to `add`:

```sh
rotari add --profile large-gpu -- python train.py
```

The job gets the profile's executor and options exactly as if they were
given with `--executor` and `--executor-option`; `show` and `show --json`
list them. `add` prints them as `executor=` and `executor_options=[...]`
(`executor` and `executor_options` with `--json`), so
`rotari add --dry-run --profile large-gpu -- true` previews what a profile
gives. The job records them, not the profile's name, so editing or
removing the profile later does not change jobs already added. A workflow
manifest from `rotari export` likewise carries the options, not a profile,
and has no profile key.

A profile table sets only `executor`, one of the executors `add --executor`
accepts; `executor-option`, a string or list of strings, each split
into words by shell quoting rules; and optionally `require-gpus`, a count,
and `require-free`, a `DIR=SIZE` string or list of them, which the job gets
as [`add --require-gpus` and `--require-free`](RUNNING.md#checking-requirements-before-a-job-starts):

```toml
[profiles.large-gpu]
executor = "slurm"
executor-option = ["--partition=p1,p2,p3", "--gres=gpu:1"]
require-gpus = 1
require-free = ["/scratch=50G"]
```

`--require-gpus` on the command line replaces the profile's count, and
each `--require-free` entry replaces the profile's entry for the same
directory, the others kept; `change --profile` applies them the same way. A profile name is 1 to 64 letters,
digits, `_`, `-`, and `.`. When a command uses a profile, it checks every
profile of the config files it read: an unknown key, an executor it does
not know, or a merged profile without an executor is an error naming the
profile, its file, and the key. An unknown profile name is an error listing
the defined profiles.

The profile replaces the configured `[add] executor` and
`[add] executor-option`. Executor options from `ROTARI_EXECUTOR_OPTIONS` and
then from `--executor-option` on the command line follow the profile's own:

```sh
rotari add --profile large-gpu --executor-option=--time=1:00:00 -- python train.py
# executor slurm, options --partition=p1,p2,p3 --exclude=gpu12 --time=1:00:00
```

`--profile` together with `--executor` is an error, since the profile sets
the executor. To pick a profile by default, set `profile` in `[add]`, or
`ROTARI_ADD_PROFILE`:

```toml
[add]
profile = "large-gpu"
```

Like any default, a more direct choice overrides it. The executor comes
from the first of `--profile`, `ROTARI_ADD_PROFILE`, `ROTARI_EXECUTOR`,
`[add] profile`, and `[add] executor` that is set. So `--executor local`
or `ROTARI_EXECUTOR=local` adds a job that does not use the configured
profile and keeps the configured `[add] executor-option`, as without a
profile; `--profile=` or `ROTARI_ADD_PROFILE=` (empty) also uses no profile.
A configured profile takes precedence over a configured `executor`
whichever file sets them. A job's commands see `ROTARI_EXECUTOR`, so a
`rotari add` inside a job does not apply `[add] profile`; pass `--profile`
there. That job also sees the run's `--executor-option` values in
`ROTARI_EXECUTOR_OPTIONS`, which follow the profile's options.

Profiles merge across config scopes key by key, as other tables do. A
higher scope's `executor` or `executor-option` replaces the lower one's,
and a key it does not set keeps the lower value; `executor-option` is
replaced as a whole list, not appended to. For example, with the global
config above, a project's config with

```toml
[profiles.large-gpu]
executor-option = ["--partition=p1", "--exclude=gpu12"]

[add]
profile = ""
```

makes `large-gpu` mean Slurm with only partition `p1` in that project, and
`profile = ""` turns off an `[add] profile` a lower scope set.

To move queued jobs to a profile, give it to `change`, which replaces their
executor and executor options with the profile's:

```sh
rotari change --stage train --profile small-gpu
```

`change --profile` cannot be combined with `--executor`,
`--executor-option`, or `--clear-executor-options`.

### Project defaults and listings

The location defaults created by `rotari init` select the preferred storage
and project for single-project commands such as `add` and `run`. Read-only
commands such as `show` try that location first, then search other known
basedirs if the requested target is not found. Multiple matches in the
fallback search are reported as ambiguous; use `--basedir` to limit the
search. The defaults do not narrow the cross-workspace listings `projects`,
`runs`, and `jobs`: those commands still scan all known basedirs unless you
explicitly select one.
Use `--basedir .rotari-state` to inspect only the storage below the current
experiment directory, and a command's project filter to narrow it further.
For command examples, see
[Inspecting runs and jobs](INSPECT.md).

### Shared concurrency limits

Run options such as `--local-concurrency` limit one run. To limit the jobs
of several runs together, as when a loop starts one `rotari run` per idea
and must keep at most 50 jobs in all and 10 per idea, set the limits in a
`[concurrency.LEVEL]` table instead of counting `squeue`:

```toml
# ~/.config/rotari/config.toml (the global config)
[concurrency.global]
total = 50       # at most 50 jobs of all runs at once
tag.idea = 10    # and at most 10 with each value of the tag idea
```

There are four levels, which apply together: a job is submitted only when
every limit that applies to it has room.

| Level | Counts the jobs of | Record of the counted jobs |
|---|---|---|
| `global` | every run of every basedir sharing the masterdir | `<masterdir>/limits/` |
| `basedir` | every run of one basedir | `<basedir>/limits/` |
| `project` | every run of one project | `<basedir>/projects/<project>/limits/` |
| `run` | one run | the run's memory |

Each level takes the same keys, each a positive integer. A level, and a key,
has no limit unless it is set.

| Key | Limits the jobs |
|---|---|
| `total` | of every executor |
| `local`, `ssh`, `slurm`, `pbs`, `lsf`, `sge`, `condor` | of that executor kind |
| `batch` | of each non-local kind without its own key, counted per kind, so `batch = 20` lets 20 Slurm and 20 PBS jobs run |
| `tag.KEY` | with each value of the tag KEY that `add --tag KEY=VALUE` sets: `tag.idea = 10` lets 10 jobs of each idea run; jobs without the tag are not limited by it |

A level counts runs that can start from different workspaces with
different `--config` files, so it is read only from files that every run it
counts reads:

| Level | Global config | Basedir config | Project config | Workspace `.rotari.toml`, `--config`, environment, command line |
|---|---|---|---|---|
| `global` | yes | no | no | no |
| `basedir` | yes, for each basedir | yes | no | no |
| `project` | yes, for each project | yes, for each of its projects | yes | no |
| `run` | yes | yes | yes | yes |

Among those files, the nearest wins key by key. The levels above `run` are
read from their files directly, so `--config`, which replaces the other
config files, does not bypass them. A level in another file is an error for
`run`, `run --dry-run`, and `retry` that names the file and where the level
belongs, and the Web UI refuses to save such a file with the same error:

```text
project config /shared/data/state/projects/sweep/config.toml: [concurrency.basedir] belongs in the global or basedir config, which every run it counts reads; move it there
```

The `run` level is the run options in another form: `local` is
`--local-concurrency`, `batch` is `--batch-concurrency`, `slurm` is
`--slurm-concurrency` (and so on for each executor), `total` is
`--total-concurrency`, and `tag.KEY = N` is `--tag-concurrency KEY=N`. They
resolve as other run options do: the command line, then
`ROTARI_RUN_*_CONCURRENCY` (`ROTARI_RUN_TAG_CONCURRENCY` takes
`KEY=N[,KEY=N...]`), then config, where `[run]` and `[concurrency.run]` keys
are one setting; a file that sets both forms of one limit is an error.
`--tag-concurrency` may be repeated and is applied over the config key by
key. Runs started by the MCP `agent` profile read the same run limits from
the config of their `cwd`, not the MCP server's environment.

A job counts from its submission until its result is recorded, including
while the scheduler keeps it pending, so the limits bound submissions as a
count of `squeue` would. A run reads the limits when it starts and keeps
them, with the tags its jobs had then; `change --tag` on the queue does not
change an active run. Runs started before a limit was set, and runs of
rotari versions before these limits, are not counted. A job a limit has no
room for waits without holding back jobs the limit does not apply to, and
`show` names the limit, such as `global tag limit idea=foo (10/10)`;
`rotari status` prints each level's limits and counts under `Limits:`, and
`status --json` gives them in `limits`. For array jobs, a coordinator that
stops, and file systems, see
[Concurrency and scheduler load](EXECUTORS.md#concurrency-and-scheduler-load).

### Usage budgets

A concurrency limit bounds how much runs at once; a budget bounds how much is
used in all, so that a loop nobody watches, such as an agent that starts the
next run from the last one's results, stops at an amount you chose:

```toml
# <basedir>/projects/sweep/config.toml (the project config)
[budget.project]
gpu_hours = 500            # this project, in all
attempts = 2000
since = "2026-12-24"       # leave out attempts that started before (optional)

[budget.project.per."7d"]  # and in the last 7 days
gpu_hours = 50

[budget.project.tag.idea]  # and for each value of the tag idea
gpu_hours = 200
```

| Key | Bounds |
|---|---|
| `gpu_hours`, `cpu_hours` | allocated GPUs or CPU cores times wall time, as [`rotari usage`](RUNNING.md#cpu-allocation-and-core-hours) measures them |
| `wall_hours` | the sum of the jobs' wall time |
| `attempts` | started attempts, retries included |

- **Levels** are `global`, `basedir`, `project`, and `run`, each set in the
  same files as its [concurrency level](#shared-concurrency-limits), the
  nearest file winning bound by bound. All that apply count together. `run`
  counts one run and is read when it starts, without `since`; the others are
  read again while a run is active, so a change reaches it within seconds.
- **`per."WINDOW"`** (from `1h`, such as `24h` or `7d`) counts the time that
  falls in the last WINDOW, including that of a job that started before it.
  `rotari usage --since` instead takes whole attempts by their start.
- **`tag.KEY`** bounds each value of the tag, with its own `per` if wanted.
  Jobs without the tag are not bound by it, so set a total beside it.
- **`since`** is a quoted date (local time) or a time such as
  `"2026-12-24T09:00:00Z"`. Moving it forward starts a new period.

When a budget is used up, running jobs go on to their end. Jobs not started
fail with `not started: budget: …`, naming the budget, what is used, and the
file; their failure kind is `budget`, they are not retried, and jobs that
depend on them are blocked. Jobs already submitted that the scheduler still
holds are cancelled and fail the same way. `run`, `retry`, and their
`--dry-run` refuse to start when no job could, and warn when some could not.
After raising the budget, `rotari retry` runs what is left. `on_limit =
"stop"` names this behavior, the only one so far. The use can pass a budget
by what running jobs still use, and by jobs that start in the seconds between
two checks; `attempts` is exact.

`rotari status` shows each budget and its use under `Budgets:`, and
`status --json` in `budgets`.

A budget needs to know what was used:

- An attempt that recorded no GPU count stops every new start under a
  `gpu_hours` budget, and likewise CPUs under `cpu_hours`, since rotari cannot
  tell what is left. This includes a local job that uses no GPU outside a
  scheduler allocation: add such jobs with `--assume-gpus 0`, or see
  [GPU counts](RUNNING.md#gpu-counts). To go on after such an attempt, set
  `since` later than its start.
- A run that cannot be read, or a budget file that is not valid, also stops
  new starts, with the reason.
- `rotari delete` keeps what the deleted runs used in
  `<basedir>/budget/deleted.jsonl` while a budget counts them, so deleting
  gives nothing back. Files removed by hand are not counted.

A budget guards against accidents, not against someone who can edit the
config: an agent that runs as you can raise it. It counts only what rotari
ran, and allocation, not the site's own accounting. With an `attempts` budget,
coordinators on several hosts need the same file locks as concurrency limits.

### Inspecting and recording configuration

`rotari show` lists the contributing source paths and scopes. The current Web
`View config` lists actual source files by scope/path; select one if several
exist, or open the single file directly. It never presents a merged current
viewer/editor. Saves affect only the selected, validated source. Workspace
context is the Web server's startup cwd, not a viewed job's working directory.
Live and static views use the same source-selection UI; static writes remain
disabled.

On a run page, **Settings** still edits the current settings of its project,
just as on the project page, including configuration generation and
notification settings. These changes apply to future runs, not the saved run.
Use **View config snapshot** in the run action toolbar, next to **Cancel run**
(while running) and **Delete run**, to inspect the configuration saved with
that run. It shows both ordinary and notification config as read-only text,
and is disabled when no snapshot was recorded.

Every run saves one canonical merged **file configuration** as
`configs/config.toml`, from values captured by the client. It excludes CLI
options, environment overrides, and built-in defaults, and does not reread
sources when the supervisor starts. Source paths/scopes are recorded separately
in `context.json`, independently of the snapshot file list. **View config
snapshot** reads the saved copy, including older YAML/JSON snapshots.
A retry is a new invocation using its current configuration, not the old run's.

## Environment variables

The same environment can be used to configure the CLI and to inspect the
currently running job. Variables with a matching CLI option are read as that
option's default; an explicit command-line option always takes precedence. Job
variables are injected into command processes and can also be passed
explicitly to another rotari command.

Each command's `--help` output identifies an option's matching environment
variable, when one is available. For the per-executor options, such as
`--slurm-concurrency`, it writes the variable once as
`ROTARI_RUN_<EXECUTOR>_CONCURRENCY`, where `<EXECUTOR>` is the executor in
upper case, such as `SLURM`.

To mark the runs a code agent starts, set `ROTARI_ACTOR` to a label in the
agent's own environment, for example `"env": {"ROTARI_ACTOR": "claude-code"}`
in Claude Code's settings, or in the shell profile it starts with. `run` and
`retry` record it as the run's actor (`--actor LABEL` overrides it for one
run), and `rotari mcp` records it for the runs it starts. `show`, `lineage`,
`runs --json`, the MCP run summary, the Web run page, and the Activity page
show it; the Activity page can narrow to one actor. rotari never guesses an
actor: a run without one is unlabelled.

See the [environment variable reference](ENVIRONMENT_VARIABLES.md) for the
complete definitions and meanings. Use `rotari env` to print the same list with
values from the current process.

## Notifications

Webhook and browser notifications are configured in `notifications.toml`, which
is separate from the command defaults above. Rotari uses the first one it finds
in the project, the basedir, then the global config directory, without merging
scopes. Unlike ordinary command configuration, it has **no workspace scope**
and does **not inherit** lower-file settings. A project notification file
replaces the global file entirely: an omitted webhook URL does not inherit a
global destination; omitted fields use notification built-in defaults.
Notification snapshots remain separate files and are included in the run's
read-only **View config snapshot** view.

The simplest way to edit it is **Settings** → **Notification config** in
`rotari web`, which edits the file in effect as a form and can create one when
none exists. From the command line, generate one with:

```sh
rotari config --notifications
```

`ROTARI_WEBHOOK_URL` overrides `webhook.url` so the endpoint can stay out of the
file. For the event settings, fields, and Slack/Teams/Discord setup, see
[Notifications](NOTIFICATIONS.md).

## Launcher commands

`rotari web --allow-exec` can run the built-in services (TensorBoard, Jupyter
Lab, MLflow, Aim, Streamlit, Datasette, marimo, Panel, Gradio, VS Code for the Web, and Spark History Server; see
[Built-in services](#built-in-services))
and the commands `launchers.toml` registers, against a job's artifacts from
the Web UI (see
[Launching commands](WEB.md#launching-commands)).
An entry in the file with a built-in's name replaces it, for example to run
TensorBoard from a particular environment.
Rotari reads it **only from the global config directory**
(`$XDG_CONFIG_HOME/rotari/launchers.toml`, by default
`~/.config/rotari/launchers.toml`), never from a workspace, basedir, or project,
and only when `rotari web --allow-exec` starts; edits take effect after a
restart. Generate a commented template with:

```sh
rotari config --launchers
```

The Web UI's Settings menu does the same with **Generate launcher config**.
**Launcher config** shows the file, why `rotari web --allow-exec` would refuse
it, and the commands a restart would load, including whether each one's
program is installed. With `--allow-control`, the same view can edit and save
an existing trusted file; the Web UI validates the TOML and asks you to restart
`rotari web --allow-exec` before changes take effect. Saving is disabled on a
read-only server. A run's launcher config is still this server-wide file, not
part of the run's config snapshot. The generated file has mode `0600` in a
`0700` directory. Rotari refuses the file, and `rotari web --allow-exec` does
not start, unless no other user can change it: the file and every directory
above it, following symlinks, must be owned by you or root and not writable by
group or others (a sticky directory such as `/tmp` is allowed). The error names
the offending path and the `chmod` that fixes it. A missing file only means
that only the built-in services are available; any unknown key, duplicate
name, or setting that does not apply to an entry's mode is an error.
`rotari config --list` shows the file when it exists.

A command whose first program cannot be found on the Web server's `PATH` (or
whose absolute path is not executable) is shown disabled in the Web UI with
that reason, and does not start; this is checked whenever the list is shown,
so installing the program needs no restart. Only the first program is
checked: for `conda run -n ENV tensorboard ...` that is `conda`, not the
environment's TensorBoard. A first word that is a shell builtin, an
expansion, or a relative or `~` path is not checked.

Each `[[launcher]]` entry registers one command:

```toml
[[launcher]]
name = "Line count"                     # the button's label; unique
command = 'wc -l "$ROTARI_LAUNCHER_ARTIFACT"'
targets = ["file"]                      # "file", "directory", or both
mode = "command"                        # "command" runs and exits; "service" serves HTTP
cwd = "target"                          # "target" (default), "parent", or an absolute directory
stop_grace = "5s"                       # SIGTERM to SIGKILL on Stop (default 5s)
```

`command` is shell source run with `/bin/sh -c` (not Bash and not a login
shell) with empty standard input, in the Web server's environment, as the user
running `rotari web`. Rotari never inserts paths into the command text; it sets
these variables, which the command should quote:

| Variable | Value |
| --- | --- |
| `ROTARI_LAUNCHER_ARTIFACT` | absolute path of the selected file or directory |
| `ROTARI_LAUNCHER_CWD` | the working directory chosen by `cwd` |
| `ROTARI_LAUNCHER_PORT` | service mode: the port to listen on |
| `ROTARI_LAUNCHER_BASE_PATH` | service mode: the URL path prefix to serve under |
| `ROTARI_LAUNCHER_TOKEN` | service mode: a secret made for this launch (see [Tokens for services](#tokens-for-services)) |
| `ROTARI_LAUNCHER_TOKEN_FILE` | service mode: a file holding that secret, private to you and removed when the launch ends (see [Tokens for services](#tokens-for-services)) |
| `ROTARI_LAUNCHER_JUPYTER_CONFIG` | service mode: a Jupyter config file that makes that secret the login token (see [Tokens for services](#tokens-for-services)) |

`cwd = "target"` is the selected directory, or a selected file's directory.
Launched commands also get `127.0.0.1,localhost,::1` added to `NO_PROXY` and
`no_proxy`, so loopback traffic never goes through an HTTP proxy, and do not
receive `ROTARI_WEB_AUTH_TOKEN`. To use a tool from a particular environment,
say so in the command, for example
`conda run --no-capture-output -n ENV tensorboard ...`.

### Services

`mode = "service"` registers a command that serves HTTP, such as the
built-in TensorBoard command below. The Web UI opens it through the `rotari web`
port itself, under `/_launch/ID/`, so no further SSH port forward is needed:

```toml
[[launcher]]
name = "TensorBoard"
command = '''tensorboard --logdir "$ROTARI_LAUNCHER_ARTIFACT" --host 127.0.0.1 --port "$ROTARI_LAUNCHER_PORT" --path_prefix "$ROTARI_LAUNCHER_BASE_PATH"'''
targets = ["directory"]
mode = "service"
ready_path = "/"        # under the base path; answers 2xx or 3xx when ready (default "/")
ready_timeout = "60s"   # default 60s
```

The service must listen on exactly `127.0.0.1:$ROTARI_LAUNCHER_PORT`, not
`0.0.0.0`, and serve everything under `$ROTARI_LAUNCHER_BASE_PATH`, which is
how requests arrive; rotari does not rewrite pages, so a program that cannot
write that prefix into its links does not work. For one that writes it but does
not serve under it, as Spark's History Server, `strip_prefix = true` removes it
from each request, including the one for `ready_path`. Requests carry
`X-Forwarded-Host` and `X-Forwarded-Proto` with the address the browser used,
for a program that builds absolute URLs. Rotari picks the port. It
counts the service as ready only when the process listening on the port
belongs to the launch and `ready_path` answers, so another program that took
the port first is never shown; that, a bind to another address, or no answer
within `ready_timeout` fails the launch and stops it, with the reason and the
service's output. A service that exits without ever listening, as when another
process took its port, is restarted once on a new port.

#### Built-in services

These are registered without an entry in `launchers.toml`; each is shown
disabled while its program is not on the Web server's `PATH`, and an entry with
the same name replaces it:

| Name | Offered for | Notes |
| --- | --- | --- |
| TensorBoard | directories | `tensorboard --logdir` on the directory |
| Jupyter Lab | directories | rooted at the directory; requires the launch token (below) |
| MLflow | directories named `mlruns` | file-store tracking data (`MLFLOW_ALLOW_FILE_STORE=true` is set for it) |
| MLflow (SQLite) | files named `mlflow.db` | `sqlite:///` tracking database |
| Aim | directories | an Aim repository (`aim init`); Aim refuses other directories |
| Streamlit | `*.py` files | runs the app |
| Datasette | `*.db`, `*.sqlite`, and `*.sqlite3` files | browses and queries a SQLite file, read-only |
| marimo | `*.py`, `*.md`, `*.markdown`, and `*.qmd` files, and directories | opens the notebook, other Markdown as a new one (which changes the file only when saved from marimo), or a directory's list of notebooks; requires the launch token (below) |
| Panel | `*.py` files | runs the app |
| Gradio | `*.py` files | runs the app; one that sets its own address or port in `launch()` does not work |
| VS Code for the Web | directories | opens the folder in the browser; needs the `code-cli` program (below) and requires the launch token |
| Spark History Server | directories named `spark-events` | Spark's pages about sessions that have ended, from their event logs; needs `spark-class`, which `pip install pyspark` provides, and Java 17 or later. See [Spark's pages after a run](PYTHON_FRAMEWORKS.md#sparks-pages-after-a-run) |

MLflow is limited to those names because it creates its default experiment, or
its tables, in whatever it opens. Each was checked through the proxy, including
Jupyter's kernel and Streamlit's and marimo's WebSocket connections: TensorBoard
2.21, JupyterLab 4, MLflow 3.17, Aim 3, Streamlit 1.65, Datasette 0.65,
marimo 0.25, Panel 1.9, Gradio 6.31, VS Code for the Web 1.145, and Spark 4.3.

VS Code for the Web needs the standalone VS Code CLI on `PATH` under the name `code-cli`.
The `code` in a Remote SSH terminal is a different program without `serve-web`,
and it comes first on `PATH` there, so the built-in does not use that name. On
x86-64 Linux, with `~/.local/bin` on `PATH` (for other systems, see the
[download page](https://code.visualstudio.com/Download)):

```sh
curl -fL -o vscode_cli.tar.gz 'https://code.visualstudio.com/sha/download?build=stable&os=cli-alpine-x64'
tar -xzf vscode_cli.tar.gz
install -m 755 code ~/.local/bin/code-cli
```

Installing it under that name accepts the
[VS Code Server license terms](https://aka.ms/vscode-server-license): the
built-in passes `--accept-server-license-terms`. They limit hosting or sharing
the software for others to use, so check them before you let other people sign
in to a server that offers it. The first launch downloads the Web server, about
700 MB; reload the page until the editor opens. VS Code for the Web can run commands as you,
like Jupyter Lab.

Up to v0.1.32 this built-in was named **VS Code**. An entry of that name in
`launchers.toml` no longer replaces it and is listed beside it; rename the entry
to `VS Code for the Web` to replace it.

#### Tokens for services

A service listens on a loopback port that other users of the same host can
connect to directly, without rotari's token. Each service launch therefore
gets a secret, `ROTARI_LAUNCHER_TOKEN`, and `proxy_headers` makes rotari's
proxy present it on every request, so a service that requires it serves only
through the proxy. The built-in Jupyter Lab, which runs code, uses it:

```toml
[[launcher]]
name = "Jupyter Lab"
command = '''jupyter lab --no-browser --ip=127.0.0.1 --port="$ROTARI_LAUNCHER_PORT" --ServerApp.base_url="$ROTARI_LAUNCHER_BASE_PATH" --config="$ROTARI_LAUNCHER_JUPYTER_CONFIG" --ServerApp.root_dir="$ROTARI_LAUNCHER_ARTIFACT" --ServerApp.allow_remote_access=True --ServerApp.allow_origin='*''''
targets = ["directory"]
mode = "service"
ready_path = "/api"
proxy_headers = { Authorization = "token $ROTARI_LAUNCHER_TOKEN" }
```

Other users of the host can read a process's arguments, so no built-in passes
the token in one. `$ROTARI_LAUNCHER_JUPYTER_CONFIG` is a file, private to you
and holding no secret, that reads your `jupyter_server_config.py` files and then
sets the token from the environment, so a `token = ''` of yours cannot turn
authentication off. Setting `JUPYTER_TOKEN` alone would let it.

A service that takes the token as an HTTP Basic password uses
`$ROTARI_LAUNCHER_BASIC_AUTH`, which `proxy_headers` replaces with the Base64 of
`rotari:` and the token; it is not in the command's environment. The built-in
marimo does (`-q` keeps the sign-in URL out of the launch's output, and the
token goes through standard input because other users of the host can read a
process's arguments):

```toml
[[launcher]]
name = "marimo"
command = '''marimo -q edit "$ROTARI_LAUNCHER_ARTIFACT" --headless --skip-update-check --host 127.0.0.1 --port "$ROTARI_LAUNCHER_PORT" --base-url "$ROTARI_LAUNCHER_BASE_PATH" --token --token-password-file - <<EOF
$ROTARI_LAUNCHER_TOKEN
EOF'''
targets = ["file"]
mode = "service"
patterns = ["*.py"]
ready_path = "/health"
proxy_headers = { Authorization = "Basic $ROTARI_LAUNCHER_BASIC_AUTH" }
```

A service that reads its secret only from a file uses
`$ROTARI_LAUNCHER_TOKEN_FILE`, and a cookie in `proxy_headers` is sent ahead of
the browser's cookies, which the service still receives. The built-in VS Code for the Web
uses both:

```toml
[[launcher]]
name = "VS Code for the Web"
command = '''code-cli serve-web --host 127.0.0.1 --port "$ROTARI_LAUNCHER_PORT" --server-base-path "$ROTARI_LAUNCHER_BASE_PATH" --connection-token-file "$ROTARI_LAUNCHER_TOKEN_FILE" --accept-server-license-terms --disable-telemetry --default-folder "$ROTARI_LAUNCHER_ARTIFACT"'''
targets = ["directory"]
mode = "service"
ready_path = "/version"
proxy_headers = { Cookie = "vscode-tkn=$ROTARI_LAUNCHER_TOKEN" }
```

The proxy drops the browser's own `Authorization` header, and the browser never
sees the token, with one exception: VS Code for the Web puts it in a browser cookie that its
page reads, so other pages served from the same rotari address may be able to
read it. Launch VS Code for the Web only next to services you trust.
TensorBoard, MLflow, Aim, Streamlit, Datasette, Panel,
Gradio, and Spark History Server cannot require a token, so another user of the host who finds their port can read what they
show; launch them only where that is acceptable.

`patterns = ["*.py"]` limits any command to targets whose name matches one of
the patterns. `file_patterns = ["*.py"]` limits only files, for a command with
both targets that also takes a directory of any name; it cannot be combined with
`patterns`.

## Shell completion

Completion scripts are available for Bash, Zsh, and Fish:

```sh
# Install for the default shell reported by $SHELL
rotari completion install

# Select the shell explicitly when running a nested shell
rotari completion install bash
rotari completion install zsh
rotari completion install fish
```

`completion install` adds a marked block to the shell configuration only when
it is absent, so running it again does not duplicate it. Start a new shell, or
source the shell configuration, to apply it to the current shell.

Completion covers subcommands, command options, executor values, run selection
values, and the `server` subcommands. Options with a fixed set of values, such
as `--executor/-e`, also reject other values during parsing. Dynamic candidates
include project names, saved run IDs, and job IDs; job ID candidates come from
the current queue and saved runs, or only from the selected run when
`--run-id/-r` is present. For manual setup, `rotari completion bash`,
`rotari completion zsh`, and `rotari completion fish` print the raw completion
scripts. Run `rotari completion --help` to list the subcommands.
