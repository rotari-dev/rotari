# Resolution, configuration, and registry

Representative implementation and tests:

- [internal/resolve/resolve.go](../internal/resolve/resolve.go) and
  [internal/resolve/resolve_test.go](../internal/resolve/resolve_test.go)
  for run, attempt, run-name, and job selector resolution shared by the
  commands, and [internal/state/config.go](../internal/state/config.go) and
  [internal/state/project.go](../internal/state/project.go) for base
  directory, master directory, and project resolution.
- [internal/config/config.go](../internal/config/config.go) and
  [internal/config/config_test.go](../internal/config/config_test.go) for
  config file locations, scope, and formats, and
  [cmd/rotari/config.go](../cmd/rotari/config.go) and
  [cmd/rotari/config_test.go](../cmd/rotari/config_test.go) for how config
  values become CLI option defaults and their precedence.
- [internal/runregistry/registry.go](../internal/runregistry/registry.go)
  and [internal/runregistry/registry_test.go](../internal/runregistry/registry_test.go)
  for run-location indexing and stale-entry garbage collection.
- [internal/basedirregistry/registry.go](../internal/basedirregistry/registry.go)
  and [internal/basedirregistry/registry_test.go](../internal/basedirregistry/registry_test.go)
  for basedir discovery indexing.
- [cmd/rotari/completion.go](../cmd/rotari/completion.go) and
  [cmd/rotari/coverage_extra_test.go](../cmd/rotari/coverage_extra_test.go)
  for shell completion; `TestShellCompletionCandidates` in
  [cmd/rotari/completion_shell_test.go](../cmd/rotari/completion_shell_test.go)
  drives the generated scripts in Bash, Zsh, and Fish for every command,
  subcommand, option, and option value in the CLI metadata.
- [cmd/rotari/guide.go](../cmd/rotari/guide.go) and
  [cmd/rotari/guide_test.go](../cmd/rotari/guide_test.go) for the agent
  guide.

## Resolution rules

The per-command view of these rules, with job selectors, is in
[06-selectors.md](06-selectors.md).

**RES-1** Without a run-location lookup, base directories resolve in this order:

1. `--basedir`
2. `ROTARI_BASEDIR`
3. Cwd workspace `basedir`, then global config `basedir`
4. `./.rotari-state` when present
5. `$XDG_STATE_HOME/rotari`
6. `~/.local/state/rotari`

- **RES-2** Projects resolve from `--project-name` (or the command's positional
  project), then `ROTARI_PROJECT_NAME`, then selected basedir, cwd workspace,
  and global file defaults, then the only project in the resolved base directory,
  where a smoke project `P.smoke` beside its project `P` does not count (RUN-27).
  With no projects the name is `default`; multiple projects require an explicit
  choice. `show` displays a selected project's details; use `projects` to list
  projects and `basedirs` to list known state directories.
- **RES-3** Commands that read or edit a missing project fail with
  `project "x" does not exist`, except `check` reports an empty, non-runnable queue without
  creating a project (exit status 1), and `unlock` without `--run-id` succeeds
  without creating a project. `add`, `import`, and `reset` create projects;
  `reset` on a missing project succeeds with an empty queue. `wait` requires a
  selected project to exist and never creates one; explicit `--run-id`
  selection also requires its run.
- **RES-4** `check` and `reset` accept one optional positional project name as an
  alternative to `--project-name`; supplying both is a usage error.
- **RES-5** `jobs` also accepts one optional positional project name to filter the
  selected basedir's projects; it takes precedence over environment and config
  project defaults, and cannot be combined with an explicit `--project-name`.
  Its implicit basedir is the non-config cwd-local/XDG/home default; use CLI
  `--basedir` to choose a different basedir.
- **RES-6** `export` accepts one positional copy target and an optional output file
  (`export TARGET [FILE]`). The target names a project or saved run ID. When
  both a project and a run must be named explicitly, `--project-name` names
  the project and the positional target names the run. `--run-id` may still be
  repeated for merging saved runs.
- **RES-7** `unlock` likewise accepts one optional positional project name.
  `--run-id` selects one open run. Without it, ownership locks and lifecycle
  metadata must identify at most one candidate; multiple candidates require
  an explicit ID. Legacy ownership still uses `running.lock`.
- **RES-8** `basedirs` (or `basedirs list`) lists state directories known to
  the basedir, run, and live-server registries under the resolved master
  directory, naming the registry each came from; this discovery is not
  exhaustive.
**RES-26** Aggregate views do not use an implicit `project-name` from
`ROTARI_PROJECT_NAME` or any config scope to narrow results; only an explicit
CLI project selector does so. Listing commands are `basedirs`, `projects`,
`runs`, and `jobs`; `show` is a detail command and does not fall back to a list.
Basedir defaults are command-specific:

- `projects` ignores implicit project and basedir defaults, listing projects
  across known basedirs plus the cwd-local/XDG/home default state directory.
  CLI `--basedir` limits it to that basedir.
- `runs` and `jobs` ignore implicit project and basedir defaults. By default
  they scan registered basedirs plus the cwd-local/XDG/home default basedir;
  CLI `--basedir` limits either view to one directory. `runs --since` and
  `jobs --since` default to `1d`; active or interrupted runs and running jobs
  remain visible regardless of age.
  A positional project or CLI `--project-name` explicitly filters that scope.
- `show` uses ordinary project resolution. A unique project selected through
  explicit options, defaults, or sole-project discovery is shown in detail; if
  there are multiple projects and no selector, it errors and directs the user
  to `rotari projects`. A positional project name selects that project's
  detail view. Without CLI `--basedir`, a project named positionally or with
  `--project-name` is looked for in the implicit basedir first and then
  across the default and registered basedirs (SEL-13 in
  [06-selectors.md](06-selectors.md)).
- Argumentless `lineage` ignores implicit project defaults but retains normal
  basedir precedence: CLI, environment, workspace/basedir/global file defaults,
  then local/XDG/home fallback. It selects the sole existing project, errors
  when none exist, and lists multiple candidates with guidance to pass
  `--project-name`. `lineage PROJECT` continues to mean run IDs, which resolve
  through the run registry.
- `config --list` ignores implicit project defaults but retains normal basedir
  precedence: CLI, environment, workspace/global file defaults, then
  local/XDG/home fallback. It inventories every project config in that basedir;
  CLI `--project-name` narrows the inventory.

The listing commands use `--basedir` to narrow their normal cross-basedir
scope; a separate `--all-basedirs` switch is not needed. Implementation:
[list commands](../cmd/rotari/lists.go) and [jobs target handling](../cmd/rotari/jobs.go). Tests:
[list command regressions](../cmd/rotari/show_projects_test.go),
[jobs regressions](../cmd/rotari/jobs_test.go), and
[built-binary conformance](../conformance/01-resolution/aggregate_target_defaults_test.go).

Other non-location option defaults remain applicable to aggregate views.

**RES-29** There is one run order, decided once by `state.RunsNewestFirst`
next to the run directory layout:

- The newest run is `meta.json`'s `last_run_id` when it names a run
  directory. Finishing another run does not change `last_run_id`.
- The others are ordered by the UTC start second in the run ID
  (`YYYYMMDD-HHMMSS-XXXXXXXX`). Runs that share a second are ordered by when
  their coordinator recorded itself (`recorded_at` in `context.json`), read
  only for those runs; a run without it, from an earlier rotari, sorts by its
  ID among them, after those that have it. A `context.json` that cannot be
  read for this is an error naming the run.
- A run directory whose name records no start is the oldest, by name.

Directory modification times and the random tail of the ID play no part.
The run that history commands use without `--run-id` (RES-15), `latest`
(RES-12, the newest settled run in this order), the last run a `delete`
leaves, the newest two plus every open run the Web UI index shows, and the order of runs and the
latest run on its pages all follow it; the Web API sends the order as each
project's `run_order`. Implementation: [run_order.go](../internal/state/run_order.go);
tests: [unit](../internal/state/run_order_test.go) and
[built-binary conformance](../conformance/01-resolution/run_order_test.go).
`runs` lists runs across projects by their recorded start time;
for a run whose start it cannot read, it uses the start in the run ID.

**RES-30** A job's origin, where its carried or marked result came from,
is decided once by `model.Queue.OriginOf`: a command's `Origin` for its ID,
and for a task of an array its own `TaskOrigins` entry, or else the array's
`Origin` narrowed to the same task (`model.TaskOrigin`, which run planning
uses too). `model.QueueOriginsByJobID` is the same rule for every job of a
run. A task of an array whose run records only the array's origin therefore
reads as carried in `show`, `jobs`, the Web run view, and their logs, as
it is selected by `--failed` and the other filters. `state.LoadRunOrigin`
returns an error when the run's `commands.json` cannot be read, and each
reader says what that means: `show --follow`, `show` of a carried job, the
run report, and `/api/log` report it; filter facts and artifact discovery,
which have no way to report an error, read the attempt as not found, as
for their other files. A carry from a deleted run is not an error.
Implementation: [model.go](../internal/model/model.go),
[run_files.go](../internal/state/run_files.go),
[facts.go](../internal/jobstatus/facts.go); tests:
[unit](../internal/model/origin_test.go) and
[built-binary conformance](../conformance/01-resolution/task_origin_test.go).

**RES-31** Each attempt's facts are read from that attempt's own files by
`jobstatus.ListAttempts`: its number in the run, the hosts and start time
its wrapper's `status.json` records, its `submitted_at` and `finished_at`,
and its own result. The run's summary belongs to the latest attempt and is
never lent to an older one, so an attempt that a retry moved off a host
still names that host. `show JOB` lists the attempts in a table (number,
attempt ID, hosts, start, finish, status with a failure's exit code and
kinds) and prints `Hosts:` for an older attempt from its own status file;
`show --json` gives `attempts` oldest first and `/api/run` newest first,
both with `attempt_number`, `hosts`, and the times. `jobs --format %h` and
`jobs --json` give the hosts of the attempt the row shows (the producing
attempt for a carried job). Failure groups count each group's jobs by the
distinct hosts of the attempts that produced them, most first, in `show`,
`show --json`, and the Web run page; a job that never ran has no host.
Implementation: [attempt_facts.go](../internal/jobstatus/attempt_facts.go),
[failures.go](../internal/runlineage/failures.go); tests:
[unit](../internal/jobstatus/attempt_test.go) and
[built-binary conformance](../conformance/01-resolution/attempt_hosts_test.go).

**RES-32** Each attempt may write a short label to the file
`$ROTARI_LABEL_FILE` names, `label` in its attempt directory.
`jobstatus.ReadLabel` reads at most 4 KiB of it, and `jobstatus.SanitizeLabel`
keeps its first line, removes CSI, OSC, and other escape sequences and C0, C1,
and DEL control characters, turns a tab into a space, replaces invalid UTF-8
with U+FFFD, trims spaces, and cuts it at a character boundary to 200 bytes
ending in `…`. A missing file is no label. The opened file must be regular;
a FIFO is rejected without waiting for a writer. A non-regular or unreadable
file is an error naming it, shown as `(unreadable)` in tables, `unreadable (...)` by
`show JOB`, and `label_error` in JSON, never as no label. `show` (a LABEL
column, `Label:` and the attempt table of `show JOB`), `show --json` and
`jobs --json` (`label` on the job and each attempt), `jobs --format %l`,
`/api/run`, the run report, and failure groups show the label of the attempt
the job shows: the producing attempt for a carried job. `--filter-label RE`
selects jobs whose label matches through `jobfilter.Filter`, as the other
attribute filters do. Native scheduler arrays are named after their array:
`rotari:PROJECT/JOB_NAME` on Slurm and LSF, and `rotari-` and the job name in
PBS's 15 bytes.
Implementation: [label.go](../internal/jobstatus/label.go),
[filter.go](../internal/jobfilter/filter.go),
[scheduler_shared.go](../internal/executor/scheduler_shared.go); tests:
[unit](../internal/jobstatus/label_test.go) and
[built-binary conformance](../conformance/01-resolution/task_labels_test.go).

**RES-35** A job carries KEY=VALUE tags: `add --tag KEY=VALUE` sets them,
`change --tag KEY=VALUE` sets or replaces one key and keeps the others,
`change --clear-tag KEY` removes one, and `copy`, `export`, and `import`
keep them. Queue and run manifest round trips keep the matrix group and
each member's own tags, including a member whose tags were cleared.
A key is 1 to 64 ASCII letters, digits, `_`, `-`, or `.`; a
value is trimmed, valid UTF-8, without control characters, and 1 to 200
characters. `model.ParseTags` refuses an invalid tag and a key given twice,
and `change` refuses a key both set and cleared, each without changing the
queue. Tags are not part of `model.Fingerprint`, so retagging a job does not
make it changed work for `--filter-changed` or `--match-by`. `show JOB`
prints `Tags:`, the queue and run tables of `show --wide` have a TAGS
column, `show --json` and `/api/run` give `tags` on each job, change output
lists `tag+=` and `tag-=` entries, and the `tags` notification field gives
them as sorted KEY=VALUE entries. `--filter-tag KEY=VALUE`, repeatable,
selects the jobs holding every given tag through
`jobfilter.Filter.MatchesCommand`, for each command that takes definition
filters.
Implementation: [tags.go](../internal/model/tags.go),
[change.go](../internal/queueops/change.go),
[filter.go](../internal/jobfilter/filter.go); tests:
[unit](../internal/model/tags_test.go) and
[built-binary conformance](../conformance/01-resolution/job_tags_test.go).

**RES-36** Each attempt's `status.json` records its GPU count as `gpus` with
its source `gpus_source`, in every record the wrapper writes, or neither when
the count is unknown; it is never guessed. A job's optional fallback, from 0
to 100000, is set by `add --assume-gpus N`, replaced by
`change --assume-gpus N`, removed by `change --clear-assume-gpus` (both
together are refused, as is an invalid count,
without changing the queue), and kept by `copy`, `export`, and `import`,
including each matrix member's own count (`matrix_gpus`; a manifest whose
members differ leaves out the base `gpus`). The count is not part of
`model.Fingerprint`. `run.PrepareJobEnvironments` sets `ROTARI_GPU_COUNT`
empty and `ROTARI_ASSUMED_GPU_COUNT` to the fallback, over user and inherited values. The
wrapper detects Slurm's `SLURM_GPUS_ON_NODE` × `SLURM_JOB_NUM_NODES` (0 in a
Slurm job with neither it nor `CUDA_VISIBLE_DEVICES`) as `slurm`, then
`PBS_GPUFILE` lines (0 when missing) as `pbs_gpufile`, then
`CUDA_VISIBLE_DEVICES` on one host as `cuda_visible_devices`; detected counts
take precedence. Only when none is detectable does it use
`ROTARI_ASSUMED_GPU_COUNT` as `assumed`. It exports the resolved count as
`ROTARI_GPU_COUNT` to the job, empty when unknown, and removes the fallback
variable before the command starts; a value that is not a plain count is
unknown, and the wrapper still records the attempt. Scheduler accounting
keeps the recorded count. The SSH executor records only the
`--assume-gpus` fallback. `show JOB` prints a queued job's `Assumed GPUs: N`,
and the attempt's `GPUs: N (SOURCE)`, or the fallback as `assumed` before the
attempt records one; its attempts table has a GPUS column once an attempt
recorded a count; `show --json` and `/api/run` give the job's `gpus` fallback
and each attempt's resolved `gpus` and `gpus_source`, read by
`jobstatus.ListAttempts`.
Implementation: [wrapper.go](../internal/executor/wrapper.go),
[gpus.go](../internal/model/gpus.go),
[environment.go](../internal/run/environment.go),
[attempt_facts.go](../internal/jobstatus/attempt_facts.go); tests:
[unit](../internal/executor/gpus_test.go) and
[built-binary conformance](../conformance/01-resolution/attempt_gpus_test.go).

**RES-37** Each attempt's `status.json` records a verified CPU allocation as
`cpus` with `cpus_source`, or neither when unknown. The wrapper totals
`SLURM_JOB_CPUS_PER_NODE` (including compressed multi-node values) as
`slurm`, then `LSB_DJOB_NUMPROC` as `lsf`, then `Cpus` of the slot ad
`_CONDOR_MACHINE_AD` names as `condor`; these take precedence over the
optional `add --assume-cpus N` fallback (1 to 100000, source `assumed`).
Other scheduler, local, and SSH values are not guessed. The fallback is
replaced by `change --assume-cpus`, removed by
`change --clear-assume-cpus`, and kept by `copy`, `export`, and `import`,
including individual matrix members (`matrix_cpus`). It is not part of
`model.Fingerprint` and does not reserve CPUs. `run.PrepareJobEnvironments`
sets `ROTARI_CPU_COUNT` to the resolved count (empty when unknown) and
`ROTARI_ASSUMED_CPU_COUNT` to the fallback, over user and inherited values;
the wrapper removes the fallback variable before starting the command.
`show JOB`, `show --json`, `/api/run`, and each attempt's facts expose the
fallback or recorded count and its source.
Implementation: [wrapper.go](../internal/executor/wrapper.go),
[cpus.go](../internal/model/cpus.go),
[environment.go](../internal/run/environment.go),
[attempt_facts.go](../internal/jobstatus/attempt_facts.go); tests:
[unit](../internal/executor/cpus_test.go) and
[built-binary conformance](../conformance/01-resolution/attempt_cpus_test.go).

**RES-38** The local executor's wrapper does not read an enclosing scheduler
allocation as the job's own counts. A local job started inside a Slurm, PBS,
LSF, SGE, or HTCondor allocation inherits variables such as `SLURM_JOB_ID`,
`SLURM_GPUS_ON_NODE`, `SLURM_JOB_CPUS_PER_NODE`, `PBS_GPUFILE`, and
`LSB_DJOB_NUMPROC`, and `_CONDOR_MACHINE_AD`, which describe the whole allocation; with several local
jobs at once each would claim all of it. So the local wrapper reads no
scheduler variable: its GPU count is `CUDA_VISIBLE_DEVICES` when the job's
own environment (`--env` or an inherited run value the wrapper exports) sets
it, or when no allocation encloses the job (no `SLURM_JOB_ID`, `PBS_JOBID`,
`PBS_GPUFILE`, `LSB_JOBID`, `_CONDOR_JOB_AD`, or SGE `JOB_ID`), then the `--assume-gpus`
fallback; its CPU count is only the `--assume-cpus` fallback. The job still
sees the inherited variables. Scheduler executors' wrappers detect as RES-36
and RES-37 describe.
Implementation: [wrapper.go](../internal/executor/wrapper.go)
(`LocalStatusWrapperScript`) and [local.go](../internal/executor/local.go);
tests: [unit](../internal/executor/gpus_test.go) and
[built-binary conformance](../conformance/01-resolution/attempt_gpus_test.go).

**RES-39** Each concurrency level (RUN-38) is read only from the config
files that every run it counts reads. `[concurrency.global]` may be set
only in the global config; `[concurrency.basedir]` in the global config,
where it applies to each basedir, or the basedir config;
`[concurrency.project]` in those or the project config; and
`[concurrency.run]` in any config file, including a workspace config and a
`--config` file. Among the files a level may be set in, the nearest wins key
by key. The levels above run are read from their files directly, so a
`--config` file, which replaces the config layers, does not bypass them.
The run level is resolved as run options are: command line, environment,
then config, where `[concurrency.run]` keys and the `[run]` (or `[retry]`,
or top-level) `*-concurrency` options are two forms of one setting. A
level in a file it may not be set in, one file that sets a run limit in
both forms, an unknown key, and a value that is not a positive integer make
`run`, `run --dry-run`, and `retry` fail with an error naming the file, and
for a misplaced level where it belongs, before any run starts. A Web UI
config save that would make such an error is refused with it, leaving the
file unchanged.
Implementation: `CheckFile` and `Load` in
[internal/limits/config.go](../internal/limits/config.go),
[cmd/rotari/run_limits.go](../cmd/rotari/run_limits.go), and
`saveSelectedConfig` in [internal/webui/webui.go](../internal/webui/webui.go);
tests: [unit](../internal/limits/limits_test.go) and built-binary
conformance ([run](../conformance/01-resolution/concurrency_levels_test.go),
[Web save](../conformance/05-web/config_save_limits_test.go)).

**RES-43** `[budget.LEVEL]` tables set usage budgets (RUN-56) at the levels of
RES-39, each only in the files its concurrency level may be set in, read from
those files directly so a `--config` file does not bypass them; the nearest
file wins for each quantity, tag, and window. The `run` level comes from the
run's merged config, as it was at the start, and takes no `since`. A level in
a file it may not be set in, an unknown key, an amount that is not positive
(or, for `attempts`, whole), a window under 1h, an unquoted or invalid
`since`, and any `on_limit` but `stop` make `run`, `run --dry-run`, and
`retry` fail with an error naming the file, and a Web UI config save is
refused with it. Implemented by [internal/budget/config.go](../internal/budget/config.go);
covered by `TestBudgetConfigIsCheckedWhereItIsSet` and `TestBudgetScopes` in
[conformance/02-lifecycle/budget_test.go](../conformance/02-lifecycle/budget_test.go).

**RES-40** A result whose error starts with
`model.UnreadablePathErrorPrefix` or `model.InaccessibleWorkdirErrorPrefix`
(RUN-42, RUN-43) has the failure kind `unreadable_path`, whatever words the
path holds. Its cause, which failure groups and `--filter-failure-cause`
use, is `unreadable_path`: after `blocked` and `cancelled`, before
`missing_written`, rotari's timeout, and any saved diagnosis, since the
command never ran. `--filter-failure-kind unreadable_path` and retry
conditions `kind:unreadable_path` select it; the first log diagnosis rule,
"Required path not readable on the node" (kind `unreadable_path`), matches
the check's stderr line or recorded error ahead of other rules matching
words of the path on the same line. `lineage RUN` (text and `--json`), `show`
failure groups, and the Web run summary group these failures under the
cause with their hosts, and only this group's suggestion names the hosts
and how to avoid them on retry (`--executor-option=--exclude=NODE,...` on
Slurm). Each NODE is the node's name for Slurm, which `--exclude` takes and
a fully qualified hostname may not be: the `slurm_node` the wrapper records
in `status.json` from `SLURMD_NODENAME`, else the single node of the
terminal accounting row, else the recorded host, as for results recorded
before `slurm_node` was. The hosts listed, and those `--filter-host`
matches, stay the recorded hostnames. Each attempt, latest and older, of the local and scheduler
executors gives the error, its hosts, and its start time in `show JOB` and
`show --json`: the shared `jobstatus` chain takes a finished wrapper's error
when the exit code the executor recorded agrees with it. An SSH job's result
carries the error RUN-42 reads from its stderr. Implementation:
[failure_kind.go](../internal/model/failure_kind.go),
[failure_cause.go](../internal/model/failure_cause.go),
[default_rules.go](../internal/diagnose/default_rules.go),
[failures.go](../internal/runlineage/failures.go) (`hostFailureSuggestion`, `excludeNames`),
and [attempt.go](../internal/jobstatus/attempt.go); tests:
[unit](../internal/model/failure_kind_test.go),
[lineage](../internal/runlineage/failures_test.go),
[wrapper](../internal/executor/slurm_node_test.go), and
[built-binary conformance](../conformance/02-lifecycle/require_readable_test.go)
(`TestRequiredReadablePathsAreCheckedOnTheNodeBeforeTheCommand`).

**RES-41** A result whose error starts with
`model.UnmetRequirementErrorPrefix` (RUN-54) has the failure kind
`unmet_requirement`, whatever words the requirement holds. Its cause is
`unmet_requirement`, after `blocked`, `cancelled`, and `unreadable_path`
and before `missing_written`, rotari's timeout, and any saved diagnosis,
since the command never ran. `--filter-failure-kind unmet_requirement`,
`--filter-failure-cause unmet_requirement`, and retry conditions
`kind:unmet_requirement` select it. `lineage RUN`, `show` failure groups,
and the Web run summary group these failures under the cause with their
hosts, and the group's suggestion names the hosts and how to avoid them on
retry, by their Slurm node names as for `unreadable_path` (RES-40). A
failure whose error ends with a note that every node shares the shortfall
(CLI-60: GPUs beyond the job's allocation, or a shared file system), as
`model.UnmetRequirementScope` reads it, names no host to exclude; the
suggestion says instead to request more GPUs or lower `--require-gpus`, or
to free space or lower `--require-free`, and a group with both kinds
excludes only the hosts of the others. The kind and cause stay
`unmet_requirement`. The probe's own `rotari probe: requirement
not met:` line in the log also gets the diagnosis of CLI-60. Implementation:
[failure_kind.go](../internal/model/failure_kind.go),
[failure_cause.go](../internal/model/failure_cause.go), and
[failures.go](../internal/runlineage/failures.go) (`hostFailureSuggestion`);
tests: [unit](../internal/executor/probe_prestart_test.go) and
[built-binary conformance](../conformance/02-lifecycle/require_probe_test.go)
(`TestJobRequirementsAreCheckedByProbeBeforeTheCommand`).

**RES-42** Each attempt's `status.json` records how busy the wrapper's node
was as `node_at_start`, in every record from the first, and `node_at_finish`,
in the final one, however the attempt ends in the wrapper: success, failure,
timeout, cancellation, or a failed check before the command. Each has the
node's `load` averages (`one`, `five`, `fifteen`), its online `cpus`, and
`memory_available_bytes` with `memory_total_bytes`, from `/proc/loadavg`,
`/proc/stat`, and `/proc/meminfo`. A file that is missing or malformed, as on
macOS, leaves its values out, and none of them changes the exit code, status,
failure kind or cause, a suggestion, or a flag. `show JOB` prints
`Node at start:` and `Node at failure:` for a failed attempt only;
`show --json` and `/api/run` give both for each attempt that recorded them,
and the Web run page shows the second under a failed job's hosts. Results
recorded before have neither. `rotari probe` reports the same values of the
node it runs on as `node`, which no requirement reads. Implementation:
`nodeLoadShell` in [wrapper.go](../internal/executor/wrapper.go),
[node_load.go](../internal/model/node_load.go), and
[hostprobe](../internal/hostprobe/node_load.go); tests:
[unit](../internal/executor/node_load_test.go) and
[built-binary conformance](../conformance/01-resolution/node_load_test.go)
(`TestAttemptsRecordTheirNodesLoad`).

**RES-28** A basedir that does not exist is told apart from one that exists
without projects, once, by `state.ProjectNames`; each reader decides what a
missing basedir means for it:

- A command that only reads state (`check`, `show`, `export`, `jobs`,
  `runs`, `notifications`, `projects`, `lineage`) warns on stderr
  `basedir PATH does not exist (from SOURCE); nothing has run there yet` when
  the basedir given to it on the command line, in `ROTARI_BASEDIR`, or in
  config does not exist; SOURCE is `--basedir`, the variable, or the config
  scope and path. It otherwise behaves, with the same exit status, as for an
  existing basedir without state: a basedir named in a shell profile, or by
  a `.rotari.toml` written before `init` created basedirs (RES-24), exists
  only after its first run, and RES-3 still applies. `wait` without a selector stays silent (RES-16), and `--help` does
  not warn. Commands that write state, such as `add`, `import`, and `run`,
  create the basedir they are given.
- The implicit default basedir (RES-1 steps 4 to 6) may not exist before its
  first run; readers find it empty, as they find an existing basedir without
  projects.
- Commands that read every registered basedir (`jobs`, `runs`,
  `notifications`, `projects` without `--basedir`, and
  `stickies list --all-basedirs`) emit one aggregate warning
  on stderr with the number of registered basedirs whose directories are gone,
  pointing to `rotari gc --dry-run` to review their paths and `rotari gc` to
  remove them. They list the other basedirs.
- The Web UI marks such a basedir `missing` in `/api/basedirs` and in the
  sidebar; `/api/projects` for it answers 404 naming it, and the history
  search reports it as not searched. The server's own basedir before its
  first run lists its `default` project. The interrupted-run pass (NOT-4)
  finds no runs in a missing basedir.

Implemented by [internal/state/project_names.go](../internal/state/project_names.go),
`warnMissingGivenBaseDir` in [cmd/rotari/config.go](../cmd/rotari/config.go),
`jobsBaseDirs` in [cmd/rotari/jobs.go](../cmd/rotari/jobs.go), and
`projectNames` and `basedirEntries` in
[internal/webui/webui.go](../internal/webui/webui.go). Tested by
[built-binary conformance](../conformance/01-resolution/missing_basedir_test.go).
- **RES-9** Project names and job IDs are single path elements, never relative or
  absolute paths.
- **RES-10** Empty values, `.`, `..`, absolute paths, and values containing `/` or `\`
  are rejected before filesystem access, by the CLI and by the Web API alike.
- **RES-11** Persisted timestamps use UTC RFC3339. Human-readable CLI and web views use the
  IANA timezone from `TZ` when valid, otherwise Go's local timezone.
- **RES-12** A supplied `--run-id` is exact, except that the reserved value `latest`
  selects the latest settled (completed, neither active nor interrupted) run
  in the run order of RES-29. `latest` is accepted wherever a
  run is given, as `--run-id` or positionally; the exceptions are `unlock`,
  whose `--run-id` confirms the locked run, and `cancel`, `suspend`, and
  `resume` and `resubmit`, which require an active run. It is reserved: `add`, `change`,
  `import`, and `run --run-name` reject a new project, run, job, stage, or
  matrix named `latest`; existing ones keep
  working through options. Existing-run commands use the master registry for
  its base directory and project.
- **RES-13** A run ID or attempt ID alone resolves the base directory, project, and run
  in every command that takes one; see "Complete IDs" in
  [06-selectors.md](06-selectors.md).
- **RES-14** Explicit location options take priority, but conflicts with the registry fail.
  File-derived location defaults are not explicit registry constraints; their
  provenance is retained through CLI parsing. An unregistered run uses normal resolution for compatibility, while a missing
  explicit run is an error with no latest fallback.
- **RES-15** Without `--run-id`, history consumers use the newest run in the
  run order of RES-29: `meta.json` `last_run_id`, then the latest start.
  Reusable-source selection (copy, export, filtered run/retry) instead chooses
  the newest-started settled run, excluding every active/interrupted run,
  and fixes that source when planning. Explicit sources and carried origins
  must also be settled. When no run is settled yet, the refusal names the
  newest run and how to wait for it or recover it, rather than saying the
  project has no previous run. Ordinary `run` on an empty queue still fails.
  `show` prefers all open runs, or a non-empty idle queue before history,
  and `export` picks a non-empty queue before settled history; see
  [06-selectors.md](06-selectors.md) for the options that skip the queue.
- **RES-16** `wait` without a selector, like a shell's `wait`, scans the
  resolved basedir's projects and waits concurrently for the active runs that
  its own parent process (shell, script, or program) started, as each run's
  context records the host, PID, and process start time of the process that
  ran `run` or `retry`. Whether another client is attached does not matter.
  Runs started elsewhere, including from the Web UI or MCP, are left out;
  `--all` waits for every active run instead and cannot be combined with a
  selector or `--project-name`. Each interrupted run of the same scope gets a
  warning on stderr naming it and how to inspect and recover it, without
  changing the exit code. If no run of the scope is active, it succeeds; when
  other active runs exist it says so on stderr and points to `--all`, and
  otherwise it prints nothing. Explicitly selecting an active attached run,
  including through its project, warns and then waits on it.
  A positional selector is resolved in this order: `latest`, a project name, a
  run name, then a run ID. A project snapshots all of its active runs at
  invocation, attached or detached; later starts are excluded. Existing
  interrupted siblings are warned about but do not join the active snapshot.
  Ctrl-C cancels only the selected set. With no active run, a project
  returns the latest-started run's result (or interruption error), as a
  finished run ID does, so a run that ends before `wait` starts is not an
  error. A run name follows its matching run; matching latest runs in several
  projects are ambiguous.
  If a selected project does not yet exist, `wait` fails without creating it;
  a name that matches neither a project nor a run is an error. A project
  selected by `--project-name/-p` without a selector follows the same
  snapshot-or-latest rule. A missing explicitly selected project or run is an
  error. With no selector or `--project-name`, the runs chosen as above are
  waited on concurrently, ignoring `ROTARI_PROJECT_NAME`.
  An explicit `--run-id` bypasses this selector resolution.
  Implementation: [project wait resolution](../cmd/rotari/wait.go).
  Tests: [option and environment resolution](../cmd/rotari/wait_project_test.go)
  and [selector conformance](../conformance/01-resolution/export_target_test.go).
- **RES-17** Run lookup applies to history commands (`show`, `wait`, `copy`, `change`,
  `remove`, `delete`, and rerun selection), not state-creating commands such as
  `add` or a plain new `run`.
- **RES-18** `cancel`, `suspend`, `resume` and `resubmit` accept an explicit
  `-r/--run-id ID` naming the active run, with no environment or config
  default. Invalid or conflicting IDs fail before any control operation.
  They accept positional selectors or repeated
  `--job-id/-j` (mutually exclusive with each other) and accept plain job IDs,
  `att_` attempt IDs, and a bare run ID in the same list. A bare run ID
  locates the target run through the run registry; it is stripped before the
  remaining IDs are sent as job selectors, so passing only a run ID behaves
  like omitting `--job-id/-j` (all running jobs in that run). The run a bare
  run ID or an attempt ID names must itself be active; a settled run
  is an error, never a request for an active sibling. Without a run selector,
  repeated job IDs across open runs are ambiguous even with `-p` or `--yes`.
  Mixing IDs that resolve to different runs is rejected. See "Job control" in
  [06-selectors.md](06-selectors.md).
- **RES-19** Multiple run IDs passed to `wait` are resolved independently, so one command
  may wait for runs from different projects or base directories.
- **RES-20** Shell completion follows the same location rules with narrower candidates:
  `project-name` lists project directories, `run-id` lists saved runs, and
  `job-id` lists queue and saved-run job IDs according to the selected run.
  Completion generation is implemented for Bash, Zsh, and Fish, and
  `rotari completion install` writes the appropriate shell-specific script for
  the detected or requested shell.
- **RES-21** Missing state directories produce no completion candidates instead of a shell
  error.
- **RES-22** A state directory or master directory given relative to the
  working directory, by `--basedir`, `ROTARI_BASEDIR`, `--masterdir`, or
  `ROTARI_MASTERDIR`, including one that goes up with `..`, is resolved to
  its absolute path before use, so every command accepts it and the
  registries record the absolute path. Implemented once in
  `state.ResolveBaseDir` and `state.ResolveMasterDir` in
  [internal/state/config.go](../internal/state/config.go); checked by
  `TestRelativeStateDirectoriesResolveAgainstTheWorkingDirectory`.
- **RES-27** A job carried into a run shows the log of the attempt that
  produced its result, however many runs it was carried through: `show` for
  the job, `show --logs`, `--log-only`, `show --follow`, the Web API's `/api/log` and
  output word cloud, and the run page's Log and Artifacts buttons, which ask
  for the job in the run being viewed. `show --logs`, `--follow`, and the Web
  find that attempt through `jobstatus.ResultAttemptDir` in
  [internal/jobstatus/facts.go](../internal/jobstatus/facts.go), as
  `FilterJob` and the run report (WEB-8) do. `show` for the job walks the
  same carries one run at a time and notes each run it was carried through,
  so the path to the attempt is visible. `--follow` reads the merged
  `output` log when the job wrote one, carried or not. Checked by `TestCarriedJobLogsFollowEveryCarry` in
  [conformance/05-web/carried_logs_test.go](../conformance/05-web/carried_logs_test.go),
  three carries deep.

Implementation and tests for these rules:

- Location, project, and run resolution, including `latest` and the
  missing-project error: `resolve.ExistingRun`, `resolve.ExistingRunID`,
  `resolve.RequireProject`, `resolve.ProjectNames`, and `resolve.IsRunID` in
  [internal/resolve/resolve.go](../internal/resolve/resolve.go), with
  [internal/resolve/resolve_test.go](../internal/resolve/resolve_test.go) and
  [cmd/rotari/export_test.go](../cmd/rotari/export_test.go). Reserved names:
  `model.ValidateReservedName`.
- Path elements (RES-9, RES-10): `state.IsValidPathElement` and
  `state.ResolveProjectPaths` in
  [internal/state/paths.go](../internal/state/paths.go), also applied by
  `jobcontrol.Controller.CancelJobs` and the Web handlers; checked end to end
  by [conformance/06-selectors/paths_test.go](../conformance/06-selectors/paths_test.go).
- Display times (RES-11): `model.FormatDisplayTimestamp` in
  [internal/model/time.go](../internal/model/time.go) and
  `joblist.FormatTimestamp` format in `time.Local`; checked end to end by
  `TestDisplayTimesFollowTZ` in
  [conformance/01-resolution/display_time_test.go](../conformance/01-resolution/display_time_test.go).

## Configuration files

**RES-23** Ordinary configuration loads and merges global → cwd workspace →
selected basedir → selected project. Workspace discovery reads only cwd
`.rotari.toml`, never ancestors. Other scopes accept one `config.yaml`,
`config.toml`, or `config.json`; duplicate formats and malformed/unreadable
discovered files fail with scope/path diagnostics. A file removed between being
found and being read is looked for again, not unreadable. Maps recurse, arrays and
scalars replace, null is unspecified, and false/zero/empty strings are explicit.
After merging, command sections override root values, including cross-scope
conflicts. CLI/environment precedence remains CLI-3. `--config FILE` replaces
automatic discovery, not an additional layer.

Location loading is staged: global/workspace before basedir resolution,
basedir config before project resolution, then project config. A basedir
config forbids `basedir` but may set `project-name`; a project config forbids
both, including command sections, with errors rather than ignored values.
Ambiguous projects load only the known scopes and remain the command's decision.
Registered run/attempt locations supply config locations without making file
defaults explicit conflicting selectors.

**RES-24** `rotari init [BASEDIR [PROJECT]]` atomically creates cwd
`.rotari.toml` using the same workspace TOML template as `rotari config`, with
only `basedir` and `project-name` values filled in; other option assignments
remain commented out. Omitted arguments default to `.rotari-state` and the
current directory's name, respectively, so a repository's project is named
as people and agents call the repository; when that name cannot name a
project (`latest`, or the root directory), init fails, says why, and asks
for PROJECT instead of choosing another name. Basedir must be non-empty
and relative; project must be a safe, non-reserved path element. Init writes
only active location defaults and refuses to replace any existing workspace
file or symlink, preserving its settings and creating nothing. Otherwise it
creates the basedir, resolved against cwd, by the rule of RES-34, before it
writes the file, so a basedir RES-34 refuses leaves no workspace file; it
creates no project or queue (the first `add` does). It prints the basedir
and project it wrote and what RES-34 did.

**RES-33** `add`, `import`, or `reset` that creates a project named by
`--project-name`, `ROTARI_PROJECT_NAME`, or the PROJECT argument of `import`
or `reset` warns
on stderr when a config file sets a different `project-name`, naming the new
project and its state directory, the configured project, and the file that
configures it: commands without a project name would not see the new
project's jobs, so a guessed or mistyped name is caught where it is made.
`--dry-run` warns that it would create the project. The project is still
created and its jobs written, since naming a new project is how a second
project is created, and a script may `reset` before its first `add` (RES-3).
Writing to an existing project, to the configured one, or with no configured
project-name does not warn; nor does `copy --to-project`, whose purpose is
another project. Most other commands given a project that does not exist
fail and list the state directory's projects; `check` reports it empty. The
check is `warnOfUnconfiguredProject` in
[cmd/rotari/add.go](../cmd/rotari/add.go), called by `add`, by `import`
in [cmd/rotari/import.go](../cmd/rotari/import.go), and by `reset` in
[cmd/rotari/reset.go](../cmd/rotari/reset.go), with conformance in
[conformance/01-resolution/workspace_config_test.go](../conformance/01-resolution/workspace_config_test.go).

**RES-34** `rotari basedirs create PATH` creates an empty basedir and
registers it under the resolved master directory, without a project; PATH
is resolved against cwd. A missing PATH (with its parents, including a
registered basedir whose directory is gone) or an empty directory gets its
`projects` directory and is registered. A directory that has `projects`,
or is registered already, is an existing basedir: it is registered if it
was not and nothing else changes. A non-empty directory without `projects`,
a path that is not a directory, and a path with control characters are
refused with exit 1 and are not changed or registered. It prints `Created
basedir PATH`, `Registered existing basedir PATH`, or `Basedir PATH already
exists and is registered`, with PATH absolute. `rotari basedirs` without a
subcommand still lists (RES-8); another subcommand, a missing PATH, or more
than one is an error. The rule is `basedirregistry.Registry.Create` in
[internal/basedirregistry/create.go](../internal/basedirregistry/create.go),
which `init` (RES-24) and the Web UI (WEB-75) use too; conformance is
[conformance/01-resolution/create_basedir_test.go](../conformance/01-resolution/create_basedir_test.go).

**RES-25** Every new run saves canonical merged file values as
`configs/config.toml`, captured by the client and passed to the supervisor
without rereading ordinary source files. CLI/env overrides and built-in
defaults are excluded, including when no file config exists (empty snapshot).
Source scope/path metadata is independent of snapshot filename/path metadata.
Notification snapshots remain separate. Run views are read-only and use the
saved copy; older TOML/YAML/JSON snapshots and the legacy allow-listed fallback
remain readable. A retry uses the new invocation's configuration.

Implemented by [internal/config/layers.go](../internal/config/layers.go),
[cmd/rotari/config.go](../cmd/rotari/config.go),
[cmd/rotari/config_selectors.go](../cmd/rotari/config_selectors.go),
[cmd/rotari/init_workspace.go](../cmd/rotari/init_workspace.go), and
[internal/projectrun/context.go](../internal/projectrun/context.go). Tests:
[merge/scope tests](../internal/config/layers_test.go),
[CLI workspace tests](../cmd/rotari/workspace_config_test.go),
[immutable snapshot tests](../internal/projectrun/config_snapshot_test.go), and
[binary conformance](../conformance/01-resolution/workspace_config_test.go).

- `config` generates scope-appropriate templates from CLI metadata. YAML/JSON
  nulls are unspecified; TOML uses comments. Command-line-only options are
  excluded. `config --list` inventories global, cwd workspace, basedir, and
  project files, including separate notification files but no workspace
  notifications. Duplicate formats can still be inventoried. Interactive
  generation offers global, workspace TOML, basedir, project, stdout, and
  arbitrary paths. `show` lists contributing source paths/scopes.
- Current Web `View config` lists actual source scope/path pairs, opens a single
  file directly, and selects among multiple files; there is no merged current
  viewer/editor. Control-gated saves identify and validate the selected source
  against allowed targets, parse its format, apply location restrictions, and
  atomically write only that source. A save that would add, change, or remove
  `auth-token` is refused (WEB-36). Workspace context is server startup cwd,
  not viewed-job cwd. Generation uses the same scope-aware CLI templates.
  Live and static exports retain the same source-selection UI, with static
  writes refused. Settings on a run page use the same current sources and
  editing/generation actions as its project page; changes do not alter the
  saved run. The run action toolbar's **View config snapshot** opens the saved
  command and notification configuration together as read-only text, separate
  from Settings, and is disabled when no snapshot was recorded. The run
  snapshot view and static config copies redact `[environment]` `set`
  values (RUN-3); the original
  sources and on-disk snapshot retain them. Covered by
  `TestWebWorkspaceSourceSelectionAndRunSnapshot`.
  Implemented by `loadWebConfigFiles`, `saveSelectedConfig`, `loadRunConfigFiles`,
  and `generateWebConfig` in
  [internal/webui/webui.go](../internal/webui/webui.go), tested by
  [workspace source tests](../internal/webui/workspace_config_test.go) and
  [legacy/static config tests](../internal/webui/webui_test.go) and
  [run toolbar tests](../internal/webui/run_jobs_test.go).

## Notification configuration

- Notification settings live in `notifications.toml`, which is separate from
  the command-default config above and is never merged into it. `rotari config
  --notifications` writes the template; the flag is command-line-only and the
  file is TOML regardless of `--format`.
- Lookup chooses the first `notifications.toml` found in
  `projects/<project>/`, then the resolved basedir, then
  `$XDG_CONFIG_HOME/rotari` (or `~/.config/rotari`). Lower-priority scopes are
  ignored rather than merged, with no workspace scope. Omitted keys use
  notification built-in defaults; a project file does not inherit a lower-file
  webhook URL. An unknown or duplicated key fails parsing
  instead of being ignored.
- `[webhook]` and `[browser]` accept the same settings but hold independent
  values: `job_failure`, `job_success`, `run_failure`, `run_success`, `fields`,
  and `max_jobs`, plus `url`, `web_url`, and `format` for webhooks. `link`
  selects click navigation for browser notifications or an absolute event URL
  for webhooks; webhook links are omitted when `web_url` is empty.
  `ROTARI_WEBHOOK_URL` overrides `webhook.url`.
- `[terminal]` holds `command_failure` and `command_success` (default true) and `min_seconds` (default 30, not
  negative), which say which commands ended in the Web terminal's shells are notified on the desktop (WEB-55). For a
  terminal shell the file is its group's: a project's, a basedir's own (basedir, then global), or, for a shell of no
  project, the global one alone. The Web UI editor has a Terminal commands group for them.
- A run resolves its webhook settings when it starts and snapshots the file
  with its other configs, so later edits do not change that run. `rotari web`
  validates the file for its own basedir at startup and applies each
  project's current browser settings when it renders the inbox (WEB-21).
- `fields` order is the order notifications show values. The Web UI editor
  shows a saved order as it is, lets each selected field move up or down, and
  saves the fields in the order shown; unselected fields and **Use default
  order** follow `notification.AvailableFields`, which puts the project, job
  name, and outcome before IDs. Built-in defaults follow the same order.
  Covered by `TestDefaultNotificationFieldsIncludeRunAndAttemptIDs` in
  [`internal/notification/config_test.go`](../internal/notification/config_test.go)
  and `TestNotificationConfigEditorOrdersFields` in
  [`internal/webui/notification_field_order_test.go`](../internal/webui/notification_field_order_test.go).
- The Web UI's `notification-config`, `generate-notification-config`, and
  `save-notification-config` endpoints are control-gated, accept a project name
  rather than a filesystem path, validate content before writing, and write
  atomically. Read responses mask the webhook URL and report only whether one
  is set; a save keeps the stored URL unless the request explicitly changes it.
  Implemented by [`internal/notification`](../internal/notification) and
  `loadWebNotificationConfig`, `generateWebNotificationConfig`, and
  `saveWebNotificationConfig` in
  [`internal/webui/webui.go`](../internal/webui/webui.go), with tests in
  [`internal/notification/config_test.go`](../internal/notification/config_test.go)
  and `TestWebNotificationConfig*` in
  [`internal/webui/webui_test.go`](../internal/webui/webui_test.go).

## Shell completion

- Completion is generated from the same CLI metadata as command help. Each
  shell offers a command's own options only, completes values for options
  with fixed `Values` and for `--project-name`, `--run-id`, and `--job-id`,
  and completes on the first TAB after Zsh autoloads the script from `fpath`.
  Job ID candidates skip a run's config snapshot directory. Covered by
  `TestShellCompletionCandidates` in
  [`cmd/rotari/completion_shell_test.go`](../cmd/rotari/completion_shell_test.go).
- `completion` and `server` dispatch on a subcommand instead of parsing a
  FlagSet, so they check `-h`/`--help` before dispatch and call
  `printSubcommandHelp` in [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go).
  It prints the usage and subcommand descriptions from the same metadata to
  stderr with exit status 1, matching FlagSet help. Covered by
  `TestSubcommandCommandsPrintHelp` in
  [`cmd/rotari/coverage_extra_test.go`](../cmd/rotari/coverage_extra_test.go).
- A string option whose CLI metadata declares `Values` uses those values for
  parse-time choice validation as well as completion and schema generation.
- CLI environment defaults are declared in one flag-to-variable mapping, used
  for both default values and command-help descriptions.
- Flag registration looks up metadata in the parsing command's spec
  (`cliCommandFlag`, keyed by the FlagSet name), so commands that share a flag
  name keep their own help text; internal commands without metadata fall back
  to the first definition. The config template uses the same per-command
  lookup. Covered by `TestFlagHelpUsesTheParsingCommandsDescription`.
- Per-executor run settings (`--<executor>-concurrency`, `-options`,
  `-submit-interval`, `-submit-retry-limit`) are read by the function that
  `cliExecutorRunSettings` returns, which callers invoke after `fs.Parse`.
  Covered by `TestExecutorRunSettingsIncludeCommandLineValues`.
- It covers subcommands, options, executor values, run-selection values, and
  `server` subcommands.
- Installation appends a marked rotari block only when it is absent, making
  repeated installs idempotent.
- Dynamic candidates follow the resolution rules above:
  - `project-name` lists project directories.
  - `run-id` lists saved runs.
  - `job-id` lists the current queue and saved runs, or only the selected run
    when `--run-id` is present. Run IDs found through the master registry are
    included in this selected-run lookup.

## Agent guide

- `rotari guide` prints, in order, the opening paragraph of
  [`cmd/rotari/assets/agent_guide.md`](../cmd/rotari/assets/agent_guide.md),
  the topic index, the rest of that file (the core: rules every session
  needs and the typical loop), then the common options and a one-line index
  of the commands generated from `cliCommandSpecs`. The files are embedded
  with Go `embed`. The topic index comes before the core because agent
  tools often truncate long output. The guide stays short because agents
  read it first, and points to `rotari COMMAND --help` for options.
  `TestAgentGuideIndexesEveryCommand` fails when a command is missing from
  the index. Keep the hand-written part free of flag lists and update its
  examples when the commands they use change. The guide directs agents to
  versioned JSON for IDs and outcome handoffs, text summaries for
  diagnosis, and forbids automatic resubmission when an outcome is unknown;
  `TestAgentGuideUsesJSONForHandoffsAndProtectsUnknownRuns` covers these
  instructions.
- A situation most sessions do not reach is a topic, embedded from
  [`cmd/rotari/assets/guide/`](../cmd/rotari/assets/guide/) and registered
  in `guideTopics`: `rotari guide TOPIC` prints only that topic, and the
  guide's index lists every topic with a one-line summary that starts with
  the situation in which to read it. An unknown topic exits 1 and names the
  topics. The topics are `setup`, `waiting`, `failures`,
  `experiment-design`, `reporting`, `manifests`, `notifications`, and
  `short-jobs` (starting runs through `rotari mcp --listen` when an agent
  reaches the cluster only through short jobs). A topic restates the core
  facts it relies on, since it may be read without the core. Covered by
  `TestCmdGuidePrintsGuideAndTopics`. `reporting` says which form results
  take (WEB-114 to WEB-116) and how to keep one note current;
  `TestGuideReportingUsesOptionsNotesHas` checks its commands.
- A rule whose omission causes harm stays in the core as a short sentence
  that names the topic explaining it, so an agent that never opens the topic
  still follows it: ask before `rotari init`, do not resubmit an unknown
  outcome, do not start runs inside a short job, give outputs distinct
  paths, do not add a notification `[command]`, and do not `unlock` or
  resubmit on `run.unresponsive` alone. Covered by
  `TestAgentGuideCoreKeepsSafetyRules`.
- `rotari COMMAND --help` (or `-h`) prints, to stdout with exit 0, the
  command's description, usage, subcommands, and every option of its
  `cliCommandSpecs` entry, with `cliFlagDescription` and the option's
  effective default after config files and the environment; the `--filter-*`
  options come under their own heading. The per-executor options, such as
  `--slurm-concurrency`, come under an "Executor options" heading, one entry
  per kind that names every executor's option, with the environment variable
  written as `ROTARI_RUN_<EXECUTOR>_...`. A default or the choices are stated
  once, also where the description states the default. The help names the
  command the user typed, also where commands share a FlagSet, as `retry`
  shares `run`'s. Implemented once in `writeCommandHelp`; covered by
  `TestCommandHelpCoversEveryOptionAndExitsZero` and
  `TestCommandHelpStatesEachNoteOnce`. The generated CLI and Python API
  references list an option's choices from the schema.
- Like `schema`, `guide` skips config loading, so a broken config file does not
  hide it.
- The top-level usage (bare `rotari`, `rotari --help`, `-h`, or `help`) starts
  by pointing coding agents to `rotari guide`. The help forms exit 0; a bare
  `rotari` still exits 1. Covered by `TestTopLevelUsagePointsAgentsToGuide`.

## Run registry

Run IDs contain a UTC timestamp and random suffix. They are collision-resistant
but do not encode a location. The master directory stores one index record per
run:

```text
<masterdir>/runs/<run-id>.json -> { base_dir, project_name, run_id }
```

The master directory resolves, and is also used for server discovery, in this
order:

1. `ROTARI_MASTERDIR`
2. `$XDG_STATE_HOME/rotari/master`
3. `~/.local/state/rotari/master`

- Register a run before exposing location-independent commands.
- A run's directory and initial `context.json` are written before its registry
  entry. During normal execution, a missing `summary.json` may mean the run is
  still active, but a registry entry whose run directory is missing is stale.
  Existing-run commands must report that case and direct the user to `rotari gc`
  rather than falling back to another run.
- Re-registering the same mapping is idempotent; mapping an existing ID to a
  different location fails.
- The registry is only an index. Run files remain authoritative.
- Deleting a run through CLI or web history controls removes its registry entry
  after the run files and metadata are updated.
- Runs deleted outside rotari can leave orphaned registry entries.
  `rotari gc [MASTERDIR]` removes them, and basedir records whose basedir is
  gone; its optional positional master directory is an alternative to
  `--masterdir`. Each removal checks again that the entry is unchanged and its
  directory still absent. `rotari gc --dry-run` lists the candidates without
  removing anything.
- Automatic garbage collection is not performed. Malformed or invalid registry
  files are reported and left untouched for manual inspection.

Basedir discovery preserves these behaviors:

- `basedirs create`, `init`, and the Web UI's `POST /api/create-basedir`
  register the basedir they create (RES-34).
- Commands that create or adopt project state register its basedir
  idempotently; [`TestCommandsThatCreateAProjectRegisterItsBasedir`](../cmd/rotari/config_test.go)
  covers the creating commands. Read-only commands such as `show` and `jobs`,
  and `--dry-run`, do not register it.
- Existing installations remain discoverable when the basedir index is empty;
  the run registry provides a backfill or fallback path.
- Deleting a run removes its run-registry entry but does not remove the
  basedir's discovery record. A stale basedir record is skipped when its
  directory cannot be read; garbage collection does not delete state
  directories.

The non-normative [basedir discovery registry implementation note](../docs/internal/contracts/basedir-discovery.md)
records the index layout and wiring details.

### Why the registry is run-scoped

The registry is intentionally indexed by `run-id`, not by job or attempt. A
run is the smallest unit needed to recover `base_dir` and `project_name`, while
all jobs and attempts are already owned by that run's directory. Registering
every job or every retry attempt would multiply the number of master-index
records and accelerate registry growth without adding location information.

An `attempt-id` must therefore not introduce a second registry. The current
format is the readable, path-safe value
`att_<run-id>-<job-id>-<attempt-number>`. Generated run IDs have a fixed
24-byte format, so decoding uses that fixed boundary and the final numeric
component; hyphens in an array task ID remain part of the job ID. The ID is
self-contained without copying `base_dir` or `project_name` into every attempt
ID, and the existing run registry resolves the basedir and project from its
decoded run ID. The attempt directory and its metadata remain authoritative.

This format deliberately depends on current ID invariants: run IDs are
generated by Rotari in the fixed timestamp/random format, and job IDs are
generated path-safe values (array task suffixes are also supported). If run or
job IDs become freely user-defined, the parser must gain escaping, length
prefixes, or a versioned format. The format is an identifier, not encryption;
it exposes run and job IDs. IDs written in the former JSON/Base64 format are
not decoded by the new parser and require migration or an explicit legacy
reader if old state must remain addressable.
