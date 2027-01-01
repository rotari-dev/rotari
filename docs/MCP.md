# MCP server (experimental)

<iframe src="https://www.youtube-nocookie.com/embed/spA3-LQAJXk" title="What did your AI coding agent run, and why?" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

`rotari mcp` lets an MCP client, such as an AI agent in VS Code, read and
start rotari runs. Agents that can run shell commands should use the
`rotari` CLI instead, as `rotari guide` describes; if they reach the cluster
only through short jobs, `rotari guide short-jobs` explains how they start
runs through a listener with [`rotari mcp --call`](#calls-from-a-shell).

## Set up

Pick the setup that matches where the agent runs.

### Agent on the same machine

Add `rotari mcp` to the MCP client's configuration, for example the
workspace's `.vscode/mcp.json`:

```json
{
  "servers": {
    "rotari": {
      "type": "stdio",
      "command": "rotari",
      "args": ["mcp"]
    }
  }
}
```

The client starts `rotari mcp` and talks to it over stdin/stdout. Give the
absolute path of `rotari` if it is not on the client's `PATH`, and set
`ROTARI_MASTERDIR` in the entry's `env` if your runs are under a non-default
[master directory](#modes-and-options). The agent gets the
[`agent` tools](#agent-tools).

### Agents in short jobs

Use this when the agent runs in short Slurm jobs and its runs must keep
going after the job ends.

1. On a host that allows long-running processes, such as a login host,
   start a listener and leave it running:

   ```sh
   rotari mcp --listen
   ```

   It prints where it listens and how to connect:

   ```text
   rotari mcp listening on unix:/home/me/.local/state/rotari/master/mcp/login1.sock
     master directory: /home/me/.local/state/rotari/master
     tools: cli
     pid: 12345
   Connect by configuring an MCP client to run one of:
     rotari mcp --connect --masterdir /home/me/.local/state/rotari/master    (any host that sees this master directory)
     rotari mcp --connect --endpoint unix:/home/me/.local/state/rotari/master/mcp/login1.sock    (this host)
     rotari mcp --connect --endpoint ssh:login1:/home/me/.local/state/rotari/master/mcp/login1.sock    (another host, over SSH)
   Stop with Ctrl-C or SIGTERM. Sessions are logged on stderr.
   ```

2. Configure the agent's MCP client to run one of those commands:

   ```json
   {
     "servers": {
       "rotari": {
         "type": "stdio",
         "command": "rotari",
         "args": ["mcp", "--connect"]
       }
     }
   }
   ```

   With no `--endpoint`, `--connect` reads the listener's location from the
   master directory and uses SSH when the listener is on another host. If
   the job cannot see the master directory, pass `--endpoint ssh:HOST:PATH`.
   Over SSH it runs `rotari mcp --connect --endpoint unix:PATH` on HOST,
   with non-interactive key authentication (`BatchMode=yes`); for
   `ssh:HOST:PATH`, `rotari` must be on HOST's `PATH`. If SSH fails, the
   bridge exits non-zero with SSH's error.

3. The agent calls [`add`, then `run`](#cli-tools). `run` returns a run ID
   at once. The run keeps going on the listener's host after the connection
   and the job end; any later connection can check it with `status` or
   `show`.

### Calls from a shell

An agent or script without an MCP client can make each call with
`rotari mcp --call`, which connects like `--connect`, makes one tool call,
prints the result, and exits:

```sh
rotari mcp --list-tools
rotari mcp --call add --arguments '{"project": "sweep", "executor": "slurm", "env": ["LR=0.1"], "command": ["python", "train.py"]}'
rotari mcp --call run --arguments '{"project": "sweep"}'
rotari mcp --call status --arguments '{"project": "sweep"}'
```

`--arguments` is the tool's input as a JSON object (`-` reads it from
stdin). `cwd` defaults to the current directory, which must also exist on
the listener's host. The tool's text goes to stdout, or to stderr when the
tool failed, and `--call` exits with the tool's exit code. Exit status 4
means the connection ended before the result arrived, so the outcome is
unknown: check `status` before repeating the call. `--json` prints the
structured result instead of the text.

To keep the listener running after you log out, start it with the site's
approved service manager, for example:

```sh
systemd-run --user --unit=rotari-mcp --property=Restart=on-failure rotari mcp --listen
```

Check the site's policy first. Stopping that service can stop the
coordinators it started, so let active runs finish first. A listener
started inside a Slurm allocation ends with it.

## Modes and options

| Command | What it does | Tools |
| --- | --- | --- |
| `rotari mcp` | Serves one client on stdin/stdout; exits when it disconnects. | `agent` |
| `rotari mcp --listen` | Serves many clients on a Unix socket; keeps running. | `cli` |
| `rotari mcp --connect` | Relays stdin/stdout to a running listener. | the listener's |
| `rotari mcp --call TOOL` | Makes one tool call to a running listener and prints its result. | the listener's |
| `rotari mcp --list-tools` | Lists a running listener's tools and their arguments. | the listener's |

| Option | Meaning |
| --- | --- |
| `--listen [unix:PATH]` | Socket to listen on. Default: `MASTERDIR/mcp/HOST.sock`. A socket path holds at most 107 bytes on Linux and 103 on macOS; a longer one is refused, and a shorter `unix:PATH` avoids it. |
| `--connect` | Connect to the listener recorded in the master directory. |
| `--endpoint unix:PATH` or `ssh:HOST:PATH` | With `--connect`, `--call` or `--list-tools`: connect to this listener instead. |
| `--arguments JSON` | With `--call`: the tool's input as a JSON object; `-` reads it from stdin. Default: `{}`. |
| `--json` | With `--call` or `--list-tools`: print the structured result or the tool list as JSON. |
| `--tools agent` or `cli` | Tool set a server offers, overriding the default above. Not with `--connect`, `--call` or `--list-tools`. |
| `--masterdir DIR` | Master directory. Not with `--endpoint`. |

The master directory is `--masterdir`, else `ROTARI_MASTERDIR`, else
`$XDG_STATE_HOME/rotari/master`, else `~/.local/state/rotari/master`.
The server chooses it once at startup. Both profiles use it for previews,
run registration and global concurrency limits, including a full run after
a smoke test. To use another master directory, contact its listener.
A stdio server and a listener can run at the same time, but only one
listener per master directory. TCP and HTTP are not supported; from
another host, use `ssh:`.

`rotari mcp` exits non-zero if it cannot resolve the master directory or the
server fails. On stdin/stdout, closing stdin ends the session with status 0,
even with responses in flight; malformed input and other transport errors
are failures reported on stderr. `--connect` fails before any MCP output when
the listener is unavailable; it never starts one.

## `cli` tools

The listener's tools run the matching `rotari` command on the listener's
host. Every call needs `cwd`, an absolute directory on that host.

| Tool | Main inputs |
| --- | --- |
| `add` | `project`, `command` (argv array, not a shell string), `env` and `tags` (`KEY=VALUE` arrays), `executor`, `executor_options`, `profile` ([Executor profiles](CONFIGURATION.md#executor-profiles)), `require_written`, `expect_written`, `require_readable`, `require_gpus` (a count), `require_free` (`DIR=SIZE` array), `depends_on`, `depends_on_finished`, `job_name`, `stage`, `working_directory`, `timeout`, `retry`, `array`, `dry_run`, `if_revision` |
| `change` | one `job_id`, or a `job_name`, which edits every queued job of that name and lists them; at least one of `set_env` (`KEY=VALUE` array), `clear_require_written`, `set_executor_options` (`--NAME=VALUE` array), `require_gpus`, `clear_require_gpus`, `require_free` (`DIR=SIZE` array), `clear_require_free`, `timeout`, and `pending_limit`; `restore_run_id` (explicitly restore and replace the next queue); exactly one of `dry_run` or `if_revision` |
| `run` | `project`, `run_name`, `note`, `executor`, `executor_options`, `slurm_options`, `slurm_concurrency`, `batch_concurrency`, `local_concurrency`, `total_concurrency`, `tag_concurrency` (`KEY=N` array), `stage`, `job_ids`, `job_name`, `watch_dirs` ([Watched directories](#watched-directories)) |
| `retry` | as `run`, plus `run_id`, `failed`, `unfinished`, `use_resubmit_options` |
| `continue` | `run_id` or a `project` with one interrupted run, `dry_run`, `assume_stopped`, `accept_environment_change` |
| `status` | `run_id` |
| `show` | `selector`, `run_id`, `job_id`, or `job_name`; `failed`, `unfinished`, `success`, `stage`, `logs`, `failed_logs`, `tail`, `report` |
| `cancel` | `run_id`; optionally `job_ids`, `job_names`, or `stage` |
| `unlock` | `run_id`, `assume_stopped`, `dry_run` |
| `notes_list` | `page`, `search`, `all_basedirs`: the notes on Web UI pages, runs, and job attempts with their IDs, as `rotari notes list --json` gives them |
| `notes_add` | `text`, `from` (a file or a directory of pages on the MCP server host to copy in), `url`, or `app` with `command` (a directory on that host and a command that serves [an app](INSPECT.md#apps) from it, which the user starts in the Web UI), and `page` (a page, a run ID, or an attempt ID) or `project`, `title`: adds a note and returns it with its ID, and with `warnings` of what of a document will not show or why an app will not start; a lost response may have added it, so check `notes_list` before calling again |
| `notes_update` | `id`, and any of `text`, `title`, and `from`, `url`, or `app` with `command`, optionally `page`: replaces them; what the note said before is kept |
| `notes_append` | `id`, `text`, optionally `page`: adds a line to a note |
| `notes_remove` | `id`, optionally `page`: takes a note off its page |
| `stickies_list` | `page`, `search`, `all_basedirs`: the sticky notes on Web UI pages with their IDs, as `rotari stickies list --json` gives them |
| `stickies_add` | `text`, and `project` or `page`, `notify`: puts a sticky note on a page for whoever opens it next, and returns it with its ID |
| `stickies_update` | `id`, `text`, optionally `page`: replaces a sticky note's text, which is not kept |
| `stickies_append` | `id`, `text`, optionally `page`: adds a line to a sticky note |
| `stickies_remove` | `id`, optionally `page`: deletes a sticky note |
| `host_report` | `since`, `all` (text only; JSON lists every host) |
| `usage` | `by` (required array of `project`, `script`, `stage`, `job-name`, `run-id`, `job-id`, or tag keys), `run_id` (requires `project`), `since`, `estimate`, `attempts`, `success` |

- `project`, `basedir`, `format` (`text` or `json`) and `max_lines` are
  accepted where they apply. Text output stops at 40 lines by default and
  then says how much was left out and how to narrow it. Log output (`show`
  with `logs`, `failed_logs`, or `tail`) keeps its last lines instead, where
  a failure's reason usually is, and says first how many earlier lines were
  left out; beyond 64 KiB, the kept end of the output is shown.
- JSON output over 64 KiB is not returned in part: the result says that it
  was truncated, with its size and how to narrow the call. An accepted
  `run`, `retry` or `continue` whose JSON was cut still returns its `run_id`.
- Every value is passed to the command as that value: options as
  `--name=VALUE` and positional values (`show`'s `selector`, `cancel`'s
  `run_id` and `job_ids`, `add`'s `command`) after `--`, so a value that
  starts with `-` is never read as an option. The tools pass only options
  that the command defines.
- `run`, `retry` and `continue` return the `run_id` as soon as the run is accepted;
  their text says `(details truncated)` only when the command's output was
  cut. If `retry` uses a saved run instead of a non-empty queue, the
  preview and receipt identify the source and the jobs left queued
  (`source_run_id` and `bypassed_queue_jobs` in the CLI result).
- `continue` takes over an interrupted run on the listener's host. Unlike
  `retry`, it keeps the same run ID and monitors supported active jobs
  without submitting them again. Preview first, then apply only if allowed:

  ```sh
  rotari mcp --call continue --arguments '{"run_id":"RUN_ID","dry_run":true}'
  rotari mcp --call continue --arguments '{"run_id":"RUN_ID"}'
  ```

  With `"format":"json"` and `--json`, check `result.allowed` in the
  preview: a refusal is still a successful inspection. The second call
  checks again. Set `assume_stopped` only after independently confirming
  that an unverifiable coordinator has stopped. Review any changed
  environment names before setting `accept_environment_change`. Neither
  option overrides a live coordinator or uncertain execution evidence.
  See [Recovering](RECOVERING.md) for reattachment limits.
- `add` returns the CLI's warnings too, for example about environment
  variables or declared outputs.
- `add` returns the new job IDs (`Added job IDs: …`). A later `add` can pass
  one in `depends_on` or `depends_on_finished`, so jobs can be chained
  without naming them; see
  [Dependencies and stages](RUNNING.md#dependencies-and-stages).
- `change` edits one queued job. Preview with `dry_run: true`, then apply the
  same request with `if_revision` from that preview; a stale revision changes
  nothing. `set_env` adds or replaces only the named keys, and its values are
  never returned by the tool. A requested `clear_require_written` is reported
  as a request, not as proof that any requirement was removed.
  `set_executor_options` sets single options of the job's own executor
  options, as `change --set-executor-option` does: `["--mem=56G"]` replaces
  the job's `--mem=...` and keeps its other options, and a job without
  options of its own is refused, since it takes the run's (`retry`'s
  `executor_options`). `timeout` replaces the job's timeout, such as `2h`.
  The response repeats what was requested, such as the options, GPUs, free
  space, timeout, and pending limit; `show` with the
  `job_id` gives the job's resulting options. Use
  `restore_run_id` only when restoring a saved run's queue is intended: it
  replaces the next queue with all of that run's jobs, successful ones
  included, and the response reports how many queued jobs it replaces and
  that the queue now holds the run's jobs. After applying, call `retry` without `run_id` to use the edited
  queue. `change` has no `format` input; its bounded text includes the
  revision and warnings.
- `cancel` confirms that cancellation was accepted, not that jobs have
  exited.
- A call that fails says why in its text, as well as in the structured
  result's `error`.

Both profiles read the workspace config of the call's `cwd`. Neither takes
command defaults from the MCP process's environment. For example, move
`ROTARI_RUN_SLURM_OPTIONS` to `slurm-options` in `[run]` and `[retry]`,
and pass `basedir` explicitly rather than setting `ROTARI_BASEDIR`.
Startup and run tools warn by variable name, never value. This also keeps
an enclosing job's identifiers from redirecting calls. Of `ROTARI_*`,
only the resolved `ROTARI_MASTERDIR`, `ROTARI_ACTOR`, `ROTARI_PRIVATE_STATE`
and the notification setting `ROTARI_WEBHOOK_URL` remain. The caller's
shell environment is not forwarded.

Read `environment`, `environment_summary` and `warnings` at preview and
start (CLI profile: use `dry_run` to preview). They give the mode, source
and names, not values. Both profiles **default to `NONE`**: jobs get
`PATH=/usr/local/bin:/usr/bin:/bin`, their own variables and rotari
metadata, but no inherited `HOME` or virtual environment. The warning
saying so comes once per MCP session for each project; after that, read
`environment` (`"mode": "NONE", "source": "default"`), which every preview
and start still reports. To restore inheritance, put this in the workspace
`.rotari.toml`:

```toml
[environment]
mode = "ALL"
```

This means the server's environment, **not** that of a shell connecting
to a listener. Alternatively, declare `mode = "NONE"` with `pass` names
and literal `set` assignments. There is no per-call mode override. See
[Job environment](CONFIGURATION.md#job-environment) for precedence and
how the same declaration applies to CLI and Python runs.

The socket is the only access control. It is mode `0600` in a directory
that must be yours and not writable by others, and the listener refuses
other users. Any of your own processes that can reach it can run commands as
you through `add` and `run`, so do not loosen these permissions.

## `agent` tools

`rotari mcp` offers these tools by default. Each names the CLI
command that returns the same information. The tools below only read;
importing a manifest and starting a run are in
[Changing a project](#changing-a-project).

| Tool | Input | Returns | CLI equivalent |
| --- | --- | --- | --- |
| `rotari_list_projects` | none | every project of every registered state directory, with its state, queue size, run count, and last run's ID, status, and failed and total job counts | `rotari show` |
| `rotari_run_summary` | `run_id`, optional `all_jobs` | the run's `state` (`running`, `finished`, `interrupted`, or `ended` without a summary), job counts, and failed and blocked jobs grouped by cause, each with its first 10 jobs (the rest counted in `jobs_omitted`, or all with `all_jobs`), exit codes, an example evidence line, the attempt to inspect, and a suggested fix; failures counted by node (`nodes`), with a suggestion to exclude a node where jobs failed at once; and the git or jj revision each repository was at | `rotari lineage RUN_ID` |
| `rotari_wait_run` | `run_id`, optional `timeout_seconds` (1 to 300, default 30), `until_failure`, and `all_jobs` | waits until the run is no longer running, or with `until_failure` until a job has failed with no retry left, then returns what `rotari_run_summary` does and `reason`: `settled`, `failure`, or `timeout` (call again to keep waiting) | `rotari wait RUN_ID --timeout` (`--until-failure`) |
| `rotari_get_job_info` | `run_id`, `job_id` | a report on one job: status, result, what [`rotari probe`](RUNNING.md#saved-probe-reports) found in the attempt, diagnosis, and the log lines around the diagnosis evidence | `rotari show -j ATTEMPT_ID --report` |
| `rotari_check_project` | `basedir_ref`, `project` | whether the project's queued run can start: its state (`ready`, `empty`, `running`, `locked`, or `interrupted`), queued job count, and lock, after validating the queue's jobs, dependencies, and executors | `rotari check PROJECT` (without `--deep`) |
| `rotari_export_run` | `run_id`, optional `format` (`yaml`, `json`, or `toml`) | the finished run as a workflow manifest for reading, with environment values, executor options, and paths redacted; the MCP import tools refuse it until the placeholders are replaced, and `rotari export` gives the full manifest | `rotari export RUN_ID` |
| `rotari_compare_runs` | `run_id`, optional `previous_run_id` and `all_jobs` | which jobs were fixed, still fail, or newly fail, each run's failure cause and whether it changed, which job definitions changed, and whether each repository's code changed; `previous_run_id` defaults to the run that started just before `run_id`, and jobs that did not change are only counted in `hidden_unchanged`, as `rotari lineage` hides them; at most 20 changed jobs are listed, those whose result changed first, and the rest, whose only change is their definition, are counted in `hidden_changed`; `all_jobs` lists every job | `rotari lineage PREVIOUS_RUN_ID RUN_ID` |
| `rotari_host_report` | optional `basedir_ref`, `project`, and `since` (default `7d`) | per host, how job attempts in the registered state directories ended there: counts by outcome and cause, its newest failures with the host's load and memory as each finished (`node_at_finish`), the runs whose failures by node flagged the host with the Slurm `exclude_option` (`succeeded_after_flag` when a job succeeded there since, or a probe since met every requirement the jobs failed on; `probe_passed_after_flag` alone means that a probe passed without checking why they failed), and the node facts of its newest `rotari probe` report; what jobs saw, not the hosts' current state | `rotari host-report --json` |
| `rotari_stickies_list` | optional `basedir_ref`, `page`, and `search` | the sticky notes people and agents left on Web UI pages, with their IDs, most recently updated first, for every registered state directory or the one named; paths and hostnames in the text are redacted | `rotari stickies list` |
| `rotari_stickies_add` | `basedir_ref`, `text`, and `project` or `page`, optional `notify` | puts a sticky note on the page (the project's page, or `/` without either) for whoever opens it next and returns it with its ID; `notify` also adds it to the Web inbox; a lost response may have added it, so check `rotari_stickies_list` before calling again | `rotari stickies add` |
| `rotari_stickies_update` | `basedir_ref`, `id`, `text`, optional `page` | replaces the note's text, which is not kept | `rotari stickies update` |
| `rotari_stickies_append` | `basedir_ref`, `id`, `text`, optional `page` | adds a line to the note with that ID, on the page given or the one that holds it | `rotari stickies append` |
| `rotari_stickies_remove` | `basedir_ref`, `id`, optional `page` | deletes the note and returns it | `rotari stickies remove` |
| `rotari_notes_list` | optional `basedir_ref`, `page`, and `search` | the notes on Web UI pages, runs, and job attempts, with their IDs, most recently updated first, for every registered state directory or the one named; paths and hostnames in the text are redacted | `rotari notes list` |
| `rotari_notes_add` | `text`, `files` (a document given by its text files, each a `path` and `text`), or `url`, and `page` (a run ID or attempt ID, which needs no `basedir_ref`, or a page) or `basedir_ref` and `project`, optional `title` | adds a note in Markdown, kept as given, and returns it with its ID; a note changes no result, so it needs no preview, and `rotari_run_summary` and `rotari_compare_runs` return a run's; a lost response may have added it, so check `rotari_notes_list` before calling again | `rotari notes add` |
| `rotari_notes_update` | `id`, any of `text`, `title`, and `files` or `url`, and `basedir_ref` or `page` | replaces them; what the note said before is kept as an earlier revision | `rotari notes update` |
| `rotari_notes_append` | `id`, `text`, and `basedir_ref` or `page` | adds a line to the note | `rotari notes append` |
| `rotari_notes_remove` | `id`, and `basedir_ref` or `page` | takes the note off its page and returns it | `rotari notes remove` |

A typical session lists projects, summarizes the run with failures, inspects
one job from a failure group's attempt, compares a later run with it, and
leaves what it concluded as a note on the run or the attempt.
Tools that act on a project rather than a run take the `basedir_ref` and
`project` that `rotari_list_projects` returns.

To act as soon as a run ends instead of calling `rotari_wait_run` again,
the user can add a `[command]` section to `notifications.toml`: the run's
coordinator then runs that program on its host when the run ends, with the
event as JSON on stdin. See
[Command notifications](NOTIFICATIONS.md#command-notifications). An agent
should not add one unless the user asks, since it runs a program on the
coordinator's host when runs end. To limit it to one project, put it in that
project's `notifications.toml`; that file replaces the basedir and global
ones for the project rather than merging with them.

A run ID that is not registered in the master directory, or whose run
directory is gone, is reported as a tool error, as is a comparison of runs
from different projects. Run and job IDs must not contain `/` or `\`.

### Changing a project

The tools that change a project come in pairs: a read-only preview and a
write that applies only at the revision the preview returned. An MCP client
can let previews run freely and ask its user before each write; the
read-only tools are annotated as such.

| Preview | Write | Input | CLI equivalent |
| --- | --- | --- | --- |
| `rotari_preview_import` | `rotari_import` | `basedir_ref`, `project`, `manifest` (text), optional `format` (`yaml`, `json`, or `toml`), `overwrite`, and `detail`; the write also `if_revision` | `rotari import --dry-run` / `--if-revision` |
| `rotari_preview_run` | `rotari_start_run` | `basedir_ref`, `project`, optional `retry`, source `run_id`, `use_resubmit_options`, `smoke`, `then_run`, `cwd`, and `watch_dirs` ([Watched directories](#watched-directories)); the write also `if_revision` and optional `run_name` and `note` (why the run is made, RUN-16) | `rotari run` or `retry`, with `--dry-run` / `--async --if-revision`; `rotari run --smoke [--then-run]` |

An import tool returns the plan's summary: each job with its status, an
array's tasks counted by status, the statuses counted over the plan, the
source jobs it drops, and `revision`; with `detail`, also the full plan,
with each command and source attempt, as `rotari import --dry-run --json`
gives it. A preview returns the plan and `revision`; pass that revision as
`if_revision` to the write. If anything wrote the project in between, the
write fails with `project changed since the planned revision` and changes
nothing; preview again. `rotari_preview_run` lists the jobs the run would
execute with historical duration estimates and a concurrency-based total,
planned as the run itself is, and in `uncommitted_files` the scripts they
run that the run's recorded commit would not hold, as `rotari run --dry-run
--json` does (RUN-24, RUN-26); checking a jj repository snapshots its working
copy, as the run would. Its `carried_jobs` list also gives each carried
job's resolved status and the producing attempt when recorded; a null
`exit_code` means attempt evidence is unavailable. These details are bound
to the preview revision. A run preview's revision covers the queue and the
plan, not the project's other runs: a sibling run starting or ending leaves
it valid, while an edit of the queue, or a new latest run for a retry,
refuses the start. `rotari_check_project` returns both kinds of revision:
`revision`, which the edit tools take, and `queue_revision`, which only a
run start takes; a write given the other kind is refused.
`rotari_start_run` returns the
`run_id` of the run it started in the background; follow it with
`rotari_wait_run`, calling it again while it returns `timeout`. Right after
the start, the run may have no jobs yet. If the start response is lost,
repeat the same `rotari_start_run` request with the same `if_revision` and
inputs: it returns the already accepted run ID. Reusing that revision with
different inputs is refused. A new preview is a distinct request and can
start another run, including overlapping work.

To [reuse resubmit options](RECOVERING.md#keep-a-resubmit-exclusion-on-retry)
from a saved run, pass its `run_id` and `use_resubmit_options: true` to
both preview and start. The agent preview reports `resubmit_option_count`
on affected jobs, not the values. Without the flag the plan warns about
omitted additions.

Inside a scheduler allocation, the start still succeeds but includes the
same `warnings` as the CLI; the coordinator cannot outlive that allocation.
A run starts as `rotari run` run in `cwd` would: that directory's workspace
config applies, and jobs without a working directory run in it. The agent
tools read `[run]` (or `[retry]` for a retry), including retries, executor
options, submission settings, `partial-array`, `watch-dir`, `expect-written`
and `run-name`. Explicit `watch_dirs` and `run_name` take precedence.
Job selection comes only from the tool inputs and the actor from the server;
configured selectors and actor produce warnings instead. Inspect `options`
for effective settings and their sources (dispatch options are counted, not
printed). If execution settings change after preview, preview again before
starting. The run has the
concurrency limits `rotari run` (with `retry`, `rotari retry`) would read
there without options: the `*-concurrency` and `tag-concurrency` settings
and `[concurrency.run]` of the config files, and the global, basedir, and
project levels ([Shared concurrency limits](CONFIGURATION.md#shared-concurrency-limits)). `cwd` must
be an absolute directory on the MCP server's host; without it, the server's
own working directory is used, which for a resident listener is wherever it
was started. Preview and start return `cwd_source`: `request` or `server`.
For an interrupted run, summary and wait results add `interruption` with
the recorded stop reason, remaining execution counts, and a path-free
recovery hint. Missing evidence stays unknown and never authorizes recovery.
The MCP server, over stdio or `--listen`, checks the master directory's
coordinator list at start and every 30 seconds, whoever started the listed
runs, and delivers an interrupted, unresponsive, or responsive run to its
saved notification command in a separate process under the
[interruption notification rules](NOTIFICATIONS.md#interrupted-coordinators),
so an agent hears that a run stopped without polling. An unresponsive notice
does not establish that the run stopped.
That notice comes once. After it, each CLI tool's `warnings` name every
interrupted run of the state directory, whichever project the call is for,
until the run is continued, released, or deleted. `rotari_preview_run` and
`rotari_start_run` add the same warning, pointing to
`rotari_preview_continue`.
With `retry`, the run executes only the failed and unfinished jobs and
carries the other results, as `rotari retry` does: those of the queue, such
as one just imported, or of the newest-started settled run when the queue is empty.
With `run_id`, the specified saved run is used regardless of the queue.
If the queue is non-empty, preview and start return `source_run` and
`bypassed_queue_jobs`: the number of jobs left queued, counting each array
task. Without `run_id`, a retry using a non-empty queue reports the latest
settled run's failed or unfinished jobs the queue omits (`omitted_source_jobs`).
Both MCP profiles include [overlapping reruns](RECOVERING.md#rerun-failed-jobs-while-the-project-is-running)
in `warnings` at preview and start. If another run is already rerunning a
selected job from the same source run, inspect that run before starting a
second one; if that run is interrupted, preview `continue` on it instead.
The warning does not prevent a new start.

With `smoke`, the run first tries the jobs it would execute, as
`rotari run --smoke` does ([Smoke runs](RUNNING.md#smoke-runs)): copies run in
project `PROJECT.smoke`, changed as the `[smoke]` config section of the run's
`cwd` (by default the MCP server's working directory) and the project says, with `ROTARI_SMOKE=1`. The
preview names the trial's project and jobs as `smoke`; `rotari_start_run`
returns the smoke run's `run_id` with `project` `PROJECT.smoke` and
`smoke_of` `PROJECT`. When the smoke run has ended, `rotari_run_summary` and
`rotari_wait_run` give each job's verdict, cause, fix, and log paths as
`smoke`. Each job's `logs` lists its attempt's output files, with the
registered state directory replaced by `BASEDIR`, for example
`BASEDIR/projects/PROJECT.smoke/runs/RUN_ID/JOB_ID/attempts/ATTEMPT_ID/output`.
Jobs that never ran have no logs. Evidence still redacts paths and hostnames.
With `then_run`, once every job passed, the real run starts in the project; its
ID is `smoke.then_run_id`, to follow with `rotari_wait_run`. Per-job
`expect_written` and `require_written` declarations are checked without
`watch_dirs`. A smoke run whose config sets
`[smoke].expect_written` needs `watch_dirs`, as `rotari run --smoke` needs
`--watch-dir`.

### Watched directories

`run`, `retry`, `rotari_preview_run`, and `rotari_start_run` take optional
`watch_dirs`, the directories `rotari run --watch-dir` names: absolute, or
relative to each job's working directory (by default the run's `cwd`). Each
attempt's written files in them are recorded. A job's `require_written` and
`expect_written` patterns, even one with no directory such as
`summary.csv`, need no `watch_dirs`. Each value is passed as `--watch-dir=VALUE` and checked as the CLI checks it (no
empty value, newline, or NUL). Without `watch_dirs`, a run watches only the
declared outputs' directories (and, for the `cli` tools, a
`ROTARI_WATCH_DIR` default the listener inherited).

Several runs can execute concurrently in the same project. Starts need no
permission option and keep fixed membership. `rotari_start_run` reports
`interrupted_runs` when unresolved siblings exist: their jobs may survive,
and those runs need recovery before reuse, but unrelated starts are allowed.
Project overviews and `rotari_check` expose active/interrupted run ID arrays;
the overview's `last_run_lifecycle` describes only the latest-started run.
Queue readiness is independent of those collections.
`rotari_check_project` also reports collisions among queued declared outputs
and against recent written history.

To stop or pause a running run, preview first with
`rotari_preview_job_control` (`run_id`, `operation`: `cancel`, `suspend`, or
`resume`, optional `job_names`), which lists the unfinished jobs the operation
reaches. Then call `rotari_cancel`, `rotari_suspend`, or `rotari_resume` with
the `run_id` and, to act on some jobs only, their `job_ids`; without job IDs,
cancel stops the whole run, and suspend and resume act on every running job.
Each fails without effect when the run is no longer running, as
`rotari cancel RUN_ID` does. `rotari_cancel` is annotated as destructive.

To clear the next run's queue, preview with `rotari_preview_reset`
(`basedir_ref`, `project`). It reports how many queued jobs the reset removes
and the revision. `rotari_reset` takes the same input and `if_revision`;
active and interrupted runs are left untouched, and run history is kept, as
with `rotari reset`. The removed `recover_interrupted` argument is rejected
with a hint to use the unlock tools.

To continue an interrupted run in the `agent` profile, call
`rotari_preview_continue` with `basedir_ref`, `project` and `run_id`.
If `allowed`, call `rotari_continue` with the same arguments and the
preview's `revision` as `if_revision`. The same constraints and optional
attestations apply as for the [listener's `continue`](#cli-tools).

To release an interrupted run instead, without touching the queue, preview with
`rotari_preview_unlock` (`basedir_ref`, `project`, optional `run_id` and
`assume_stopped`). It reports the interrupted run, `coordinator` assessment
and identity, `allowed`, `refusal_code`, `applied: false`, recorded-job
warnings, and the revision. A blocked preview is a successful inspection;
inspect `allowed` before applying. Any next-run queue work is retained.
`rotari_unlock` takes the same input and `if_revision`, removes the run's
stale lock, and settles only that run's management state, keeping its queue
and siblings untouched, as
`rotari unlock` does. Ownership is freshly assessed under the state lock,
including without a run lock. Unknown ownership requires explicit
`assume_stopped: true`; verified live ownership cannot be overridden.
Refused applies are tool errors retaining structured `allowed: false` and
`refusal_code` (`coordinator_live`, `coordinator_unknown`, `execution_active`,
or `execution_unknown`) with inspection
guidance naming the recorded host and namespace.
Preview and apply assess managed executions for both finalization and release,
using bounded local, scheduler, and SSH probes within their documented scope.
`execution_checked` is true only for a nonempty inventory with all units
classified active/stopped; true does not imply stopped or allowed. Unknown
evidence remains false. Active executions block recovery even with
`assume_stopped`; unknown evidence requires explicit attestation. Confirm
independently that unknown or unchecked work stopped before applying, and do
not enable attestation blindly in existing automation. See the
[migration guide](OPERATIONS.md#unlock-ownership-checks-and-automation-migration).
Preview/apply also share `action` (`finalize` or `release`) and `repair`
(`complete`, `reason`, `executions`). A complete matching summary repairs
management metadata to finished, preserving recorded results and finish time
and completing applicable client status without replaying notifications.
The inventory includes earlier attempts and carried origins. Verified active
executions always block repair, even with attestation or terminal results;
unknown executions require explicit `assume_stopped`. All stopped executions
need no execution attestation, but coordinator safeguards still apply.
Each execution includes source, observation time, reason and scope; SSH
verification is unsupported and unknown. Only established never-launched units
need no execution attestation. Without it, repair refuses rather than
silently releasing. Incomplete summaries only release to collecting, with
an explanation; malformed/unreadable repair records are errors.
After a release, call
`rotari_preview_run` and `rotari_start_run` with `retry` and `run_id` set to
the recovered run to rerun its failed and unfinished jobs while keeping the
next queue untouched.

The server finds a run's state directory and project through the run
registry of its master directory, the same registry the `rotari` CLI uses to
resolve `--run-id`. It serves only runs and state directories registered
there: it does not fall back to a default state directory or walk other
directories. Results name a state directory by `basedir_ref`, a stable
reference that does not reveal its path, and by `basedir_name`, the last
element of its path; they contain no absolute paths, and errors write
`BASEDIR` for a registered state directory's path. Reports, evidence
lines, and warnings redact paths and hostnames where detected; redaction is not guaranteed
to catch every secret. Queue edits other than import and reset, deleting
history, and `gc` are not exposed. Like every reader, the server removes a
stale lock left by a coordinator that died on its host; the run stays
interrupted until `rotari_unlock`. It does not migrate registries.
