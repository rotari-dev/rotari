# Changelog

What changed in each rotari release, newest first. The same notes are on each
[GitHub release](https://github.com/rotari-dev/rotari/releases). Releases up to
v0.1.36 have no notes; their GitHub releases link the commits they contain.

## v0.1.39 — 2026-12-18

### Breaking

- **MCP:** Both MCP profiles ignore command defaults inherited from the server's
  environment and warn by name. Move defaults such as `ROTARI_RUN_SLURM_OPTIONS`
  and `ROTARI_WATCH_DIR` to the workspace config or supply tool arguments.
- **CLI, MCP, Python client, Web UI:** MCP jobs now default to `NONE`: standard `PATH`, job variables and rotari
  metadata, without inherited `HOME` or virtual environments. To restore
  inheritance from the MCP server, put `mode = "ALL"` under `[environment]`.
  The same section applies to CLI and Python runs, which still default to
  `ALL`. A declaration requires `mode`; use `pass` to select names and `set`
  for literal values. Web run snapshots hide `set` values.

### Added

- **CLI, Web UI, Python client:** `rotari change --set-env KEY=VALUE` adds or replaces named environment variables without dropping the job's other variables. `--env` remains a whole-environment replacement.
- **MCP:** The MCP `cli` profile can preview and revision-guarded apply a one-job queue edit, including adding environment keys or clearing required-written outputs.
- **CLI, MCP:** Run previews, receipts and `context.json` identify the job environment mode
  and its source without listing inherited values.
- **Web UI:** `rotari web` shows a small patterned icon before each state directory, project, and run name: in the sidebar, the page path, tables (Home, All projects, a project's runs, Recent jobs, Activity, Usage, the queue, and History search results), and the chosen item of the History search and Usage menus. The icon is drawn from the state directory's path, the project's state directory and name, or the run's state directory, project, and run ID, so each one gets the same icon on every page, and a same-named project or run elsewhere gets a different one.

### Changed

- **CLI:** `rotari bug-report` now includes the latest attempt ID and observed state for each job in cancellation records, making delayed-retry cancellations easier to diagnose.
- **CLI:** `rotari lineage` prints run summaries and failure causes before full run notes, so long notes no longer hide the results.
- **Web UI:** The run page's load average section names the host whose load it charts, the host the run's supervisor ran on, as `Load average (HOST)`, so it is not taken for a job's host.
- **CLI, MCP, Python client:** `run` and `retry` now say when they use a saved run instead of the next
  queue and how many jobs stay queued. `change --run-id` confirms that it
  edited only the queue, not the saved run.
- **CLI, Web UI, MCP, Python client:** Failed Slurm jobs can include `sacct` state and memory evidence in their diagnosis, including comparable peak and requested memory, without treating exit 137 alone as proof of out-of-memory.
- **Web UI:** `rotari web` now opens on a **Home** page that says which server answers (rotari version, binary, masterdir, host, process ID, and start time, also at `GET /api/server`) and lists every registered state directory with its path, number of projects, and runs of the last 7 days (running, all, failed, and the latest), below the runs running now. The rotari brand and a new **Home** link in the sidebar return to it, and the sidebar's Views links now have icons. A state directory's **All projects** page moved to `/projects/` (`/_basedir/ID/projects/`); links to `/_basedir/ID/` still open it. Static exports are unchanged.

### Fixed

- **CLI, Web UI, MCP:** Cancelling a job during a retry delay now prevents its next attempt from starting.
- **MCP, Server:** Runs started through MCP now register and share global concurrency limits
  in the server's `--masterdir`, even when `ROTARI_MASTERDIR` is unset or
  points elsewhere. This also applies to the full run after a smoke test.
- **MCP:** Agent-profile runs now honor configured execution settings such as retry
  counts, executor options, watched directories, and whole-array retries.
  Preview shows their sources and must be repeated if they change. Configured
  job selectors and actor are ignored with a warning.
- **Web UI:** While `rotari web` loads a page, it no longer titles every page **All projects**: the page shows a loading indicator until its contents arrive, and a page whose first load fails is titled **Could not load rotari state** above the server's message.

## v0.1.38 — 2026-12-17

### Breaking

- **CLI, Web UI, Python client, MCP:** A run no longer limits itself to 8 local jobs and 8 submitted jobs per executor
  unless told otherwise: without `--local-concurrency`, `--batch-concurrency`, or
  `--<executor>-concurrency` (or the same keys in `[run]` config), every ready
  job starts or is submitted at once. `0` also means no limit, and a negative
  value is an error, including a negative `--<executor>-concurrency`, which
  was silently ignored. `rotari status` shows `local=no limit`, `run --dry-run`
  estimates with `concurrency=none`, and the Web usage page estimates as if
  every queued job runs at once. To keep the old behavior, set
  `local-concurrency = 8` and `batch-concurrency = 8` under `[run]` in your
  config.

### Added

- **CLI, Python client, MCP:** Executor profiles: define an executor and its options once as a
  `[profiles.NAME]` table in a config file, such as
  `[profiles.large-gpu]` with `executor = "slurm"` and
  `executor-option = ["--partition=p1,p2", "--exclude=gpu12"]`, and add jobs
  with `rotari add --profile large-gpu` instead of copying the options. The job
  records the profile's executor and options in place of the configured
  `[add]` ones, with any `--executor-option` appended; later edits of the
  profile do not change it. `[add] profile` and `ROTARI_ADD_PROFILE` set a
  default profile, and `rotari change --profile NAME` moves queued jobs to
  one. The Python client and the MCP `add` tool take `profile` too. See
  "Executor profiles" in docs/CONFIGURATION.md.
- **CLI, Web UI, MCP, Python client:** `rotari lineage RUN_ID` prints `Failures by node:`, counting on each host where jobs failed how many failed, failed within 60 seconds, succeeded, and are running. A host where two or more jobs failed within 60 seconds while jobs ran on other hosts, such as a node that cannot see a file system, gets a suggestion to exclude it, with a `resubmit:` command while the run is going or a `retry:` preview once it has finished. `lineage --json`, `rotari_run_summary`, and the Web API carry the counts as `nodes`, and the Web run page shows the suggestion under Failure causes.
- **CLI, Web UI, Python client, MCP:** `rotari add --require-readable PATH` checks on the node, before the job's command starts, that a path such as a shared file system's directory can be read. On a node that cannot see it, the job fails at once without running its command, with the error `required path not readable on HOST: PATH`. Such failures have the failure kind `unreadable_path`, and `rotari lineage` lists their hosts and suggests excluding them, such as with `--executor-option=--exclude=HOST` on Slurm. A working directory the node cannot enter is now recorded the same way, with its host, instead of leaving the attempt without a status. `change`, workflow manifests (`require_readable`), the Python client, MCP `add`, and the Web change API take the paths too.
- **CLI, Web UI, Python client:** `rotari resubmit --executor-option` now gives the new options to jobs of the active run that have not been submitted yet, such as those waiting for a dependency, a free slot, or a retry delay: they are reported as `updated`, keep their place, and are submitted with the options appended (for Slurm, a later `--partition` wins), without being stopped or run an extra time. Jobs already submitted are still skipped, naming `--cancel` and, for Slurm, `scontrol update`. `rotari change`, which edits only the queue for the next run, now prints the `rotari resubmit` command that applies new executor options to an active run's unfinished jobs, and the Web UI shows that warning when a queued job is saved.
- **CLI, Web UI, Python client, MCP:** Concurrency limits across runs: `[concurrency.global]`,
  `[concurrency.basedir]`, and `[concurrency.project]` tables limit the jobs
  submitted or running at once of every run, of a basedir, or of a project,
  with keys `total`, an executor kind such as `slurm`, `batch`, and `tag.KEY`
  (`tag.idea = 10` allows 10 jobs per value of the tag `idea`), so a loop of
  several runs no longer has to count `squeue`. They are read only from the
  global, basedir, or project config, and the Web UI won't save one elsewhere.
  `[concurrency.run]` takes the same keys for one run, with the new
  `run`/`retry` options `--total-concurrency` and `--tag-concurrency KEY=N`. A
  held job shows a wait such as `global total limit (50/50)`, and
  `rotari status` lists the limits and counts under `Limits:`. Runs started
  by the MCP `agent` profile now honor these and `[concurrency.run]` limits.
  Runs started before a limit was set, or by older versions, are not counted.
  See "Shared concurrency limits" in docs/CONFIGURATION.md.

### Changed

- **CLI, MCP:** `rotari unlock --help`, the MCP `unlock` tool, and `rotari guide` now say
  what `--dry-run` prints (whether `unlock` may recover the run, whether it
  would finalize or release it, and the evidence about its coordinator and
  jobs) and to run it before `rotari unlock`.

### Fixed

- **CLI, Python client:** `rotari change --executor-option` accepts repeated values, and the Python client passes a list as separate options.

## v0.1.37 — 2026-12-17

### Breaking

- **CLI, Web UI:** `rotari web` now has the Web terminal (`--allow-terminal`) and command
  launching (`--allow-exec`) on by default, as it already requires sign-in.
  It says so when it starts, and with a generated token, how to serve without
  authentication. Turn either off with `--allow-terminal=false` or
  `--allow-exec=false`, in the environment, or in any config;
  `--allow-control=false` and `--static-dir` turn both off. Because the
  terminal is now on, `host` and `auth-token` in a workspace, basedir, or
  project config are ignored with a warning: set them on the command line, in
  the environment, or in the global config. A detached server started by an
  earlier version runs with different options; stop it with
  `rotari web --shutdown` before starting a new one.

### Added

- **Python client:** Edit, remove and copy queued work from Python, preview a queue reset, and
  query runs, jobs, status, lineage, usage and notifications as decoded JSON.
  The client can also list projects and state directories, inspect the current
  context, and list, add or append to Web UI sticky notes.
- **CLI, Web UI:** Releases now come with notes, on GitHub and in the documentation's Changelog.
  A release build links its own notes from the Web UI's Settings menu, and
  `rotari version` prints the link on a second line.

### Changed

- **Web UI:** Job notes in the Web UI are rendered as Markdown, like run notes. Raw HTML remains escaped, and links are limited to HTTP(S).
