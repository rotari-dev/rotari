# rotari guide setup: choosing where state goes before the first add

Read this before the first `rotari add` in a repository, when no state
directory has been chosen, or when every `add` would repeat the same
executor options.

## Check whether a state directory was chosen

A state directory (basedir) holds a project's queue, logs, and results. One
has been chosen if any of these is set: `--basedir`, `ROTARI_BASEDIR`, a
`basedir` in a file `rotari config --list` shows, or an existing
`./.rotari-state`. If none is, ask the user whether to run `rotari init` in
the project root instead of using the shared default location. Tell them
that state (queue, logs, results) will be kept in `./.rotari-state`, which
usually belongs in `.gitignore`, and that `.rotari.toml` is read only from
the current directory, never its parents, so later commands must run from
there. If you cannot ask, do not run `init`: use the default location and
report where the state went.

## What `rotari init` writes

`rotari init [BASEDIR [PROJECT]]` writes cwd `.rotari.toml` and creates its
empty, registered basedir, but no project; it does not overwrite existing
settings, and refuses a BASEDIR that is a non-empty directory other than a
basedir. BASEDIR must be relative. PROJECT defaults to the current
directory's name; `init` prints both.

## Configuration files

Workspace files are not inherited from parents. Ordinary command config
merges global → workspace → basedir → project, while `--config FILE`
replaces that discovery. CLI and environment overrides win, but runs
snapshot only merged file values. Notifications select one
project/basedir/global file without merging.

Options that every `add` would repeat, such as the executor and its
scheduler options, belong in the `[add]` section that `init` wrote, whose
lines are commented out: set `executor = "slurm"` and
`executor-option = ["--partition=gpu", "--gres=gpu:1"]` there rather than
adding a second `[add]`, which fails to parse. Do not put them at the top
level if you want defaults only for new jobs: run options there can also apply
to jobs without their own options. `change` does not read configuration or
environment defaults; its mutation options must be passed explicitly.
`add --executor-option` adds to the configured values;
`change --executor-option` replaces a job's whole list, and
`change --set-executor-option=--mem=56G` sets one option, keeping the
others. `add --help` shows the defaults.

When jobs need different sets of these, such as partitions by GPU memory,
define each once as a `[profiles.NAME]` table with `executor` and
`executor-option` keys and pass `add --profile NAME` instead of copying the
options; `change --profile NAME` moves queued jobs to one. The job records
the resolved options, not the name. Inside a job, `[add] profile` is not
applied (`ROTARI_EXECUTOR` is set there), so pass `--profile` explicitly.

Limits shared by several runs are tables `[concurrency.global]`,
`[concurrency.basedir]`, and `[concurrency.project]` with keys `total`, an
executor kind such as `slurm`, `batch`, or `tag.KEY`. They are read only
from their own files, never from a workspace or `--config` file: global
only in the global config, basedir also in the basedir config, project
also in the project config; `run` names the file of a misplaced one.
`rotari status` shows them and their counts under `Limits:`.

Usage budgets are tables `[budget.LEVEL]` in the same files, with
`gpu_hours`, `cpu_hours`, `wall_hours`, or `attempts`, in all, per window
(`[budget.project.per."7d"]`), or per value of a tag
(`[budget.project.tag.idea]`). `rotari status` shows what is left under
`Budgets:`; check it before planning a long series of runs. The user sets
them: do not raise one, or move its `since`, without being asked. Under
`gpu_hours`, add jobs that use no GPU with `--assume-gpus 0` when they run
locally; an attempt with an unknown count stops every new start.

## Projects

In a workspace, commands use its `.rotari.toml` project, so omit
`--project-name/-p`; `rotari show` prints the Base directory, Project, and
Config it resolved. Pass `-p` (or `ROTARI_PROJECT_NAME`) only for another
project or outside a workspace: `add -p NAME` and `import FILE NAME` create
a missing project, and warn when a config names a different one, which
commands without `-p` keep using. A project in another state directory is
named in the error, with how to select it.

Use `rotari projects` to list projects, `rotari basedirs` to find state
directories, and `rotari runs` to list run history; `rotari show` inspects
the selected project, run, job, or attempt. With no selector it requires
one uniquely resolved project and directs ambiguous cases to
`rotari projects`. A command given a run ID or attempt ID retained from
JSON, such as `show -j ATTEMPT_ID`, finds its state directory and project
itself without `--basedir`.

## Disposable trials

For disposable trials, set `ROTARI_MASTERDIR` and `XDG_STATE_HOME` to
dedicated temporary directories for every `rotari` invocation; this keeps
scratch projects and removed basedirs out of the normal registry. Use
`rotari gc --dry-run` to inspect stale entries before removing them.
