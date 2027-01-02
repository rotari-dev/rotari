# Code architecture

This is a map of the code: which process does what, which package owns which
responsibility, and which functions a command passes through. Read it before
changing code you have not touched before.

It describes structure, not rules. The behavior that must be preserved (state
layout, fallback chains, locking, path rules) is in
[contracts/README.md](../contracts/README.md). User-facing behavior is in the
[README](https://github.com/rotari-dev/rotari#documentation) and the guides
it links to.

## Processes

Rotari is one binary, but at runtime it plays several roles. Knowing which
process a piece of code runs in explains most of the structure.

```mermaid
flowchart LR
  subgraph clients["user shell"]
    runcli(["rotari run / retry"])
    waitcli(["rotari wait"])
    direct(["rotari add / copy / change / cancel<br/>show / jobs / usage / export ..."])
    webcli(["rotari web<br/>(HTTP)"])
      mcpcli(["rotari mcp<br/>(stdio MCP)"])
  end
  subgraph sup["one per active run of a project"]
    supervisor["supervisor<br/>rotari __server<br/>executes the run's jobs"]
  end
  files[("&lt;basedir&gt;/projects/&lt;project&gt;/<br/>queue.json, meta.json, runs/..., .rotari-attachments/...")]
   nodes["wrapper scripts on<br/>Slurm / PBS / LSF / SGE / HTCondor / SSH nodes"]

  runcli -->|"starts as a child"| supervisor
  runcli -->|"request / acceptance over startup pipes"| supervisor
  runcli -->|"session, progress journal, summary"| files
  waitcli -->|"session, progress journal, summary"| files
  supervisor -->|read / write| files
  direct -->|"read / write under state lock"| files
  webcli -->|"read, edit queue"| files
   mcpcli -->|"read job report"| files
  nodes -->|write attempt status.json| files

   classDef command fill:#e0e7ff,stroke:#4f46e5,color:#1e1b4b
  class runcli,direct,webcli command
```

- **CLI client.** Every `rotari <command>` invocation. Most commands (`add`,
  `copy`, `change`, `show`, `jobs`, `usage`, `export`, ...) read and write the project
  files directly under the project's state lock. Only `run` and `retry` go
  through the supervisor; `cancel`, `suspend`, and `resume` signal jobs from
  the calling process, as the Web UI does.
- **Supervisor.** `rotari __server`, started by `run` and `retry` through
  `startSupervisor` ([cmd/rotari/server.go](../cmd/rotari/server.go)) for
  each run, and stopped when that run ends. The source still calls it the
  *server*. It serves one run of one project. Pipes inherited as descriptors
  3 and 4 carry only the initial request and acceptance/rejection (including
  the accepted run ID); they are closed after that handoff. It holds a lease
  (`server.lock`, `server.pid`) in `supervisors/<instance-id>/` under the
  project directory. The private candidate ID becomes the accepted run ID;
  pending supervisors are not history. Multiple instances may coexist.
  Because it is a child of the `run` command, it and
  the run's jobs inherit that command's working directory and environment,
  which is why a supervisor is never reused (RUN-3 in
  [contracts](../contracts/02-run-lifecycle-and-execution.md#run-lifecycle)).
  It is not an authority for state: everything it knows is also on disk.
  Startup detects the enclosing scheduler allocation through
  `model.DetectSchedulerJob`; CLI, JSON, MCP, and Web startup share the warning.
  Detaching survives a terminal disconnect, not scheduler cgroup termination.
  On SIGTERM, the server closes the runner's interrupt channel, then
  `cmd/rotari/coordinator_stop.go` persists `coordinator.stop` under a deadline-aware state lock
  before claiming and delivering `run.interrupted`. The total shutdown budget
  is ten seconds, including command/Webhook delivery and cleanup.
- **Run execution.** Every run, sync or async, executes inside its
  supervisor; see [Sync, async, and continued runs](#sync-async-and-continued-runs).
  Before execution, `projectrun` saves its coordinator identity (host, PID,
  PID namespace, and process start time) in `context.json` and the
  versioned `coordinator_owner.json`, separate from the removable execution
  lock. The owner record and lock carry a generation; the coordinator checks
  both before submissions, result and summary writes, finalization, and each
  heartbeat, and a superseded coordinator stops without finalizing. It records
  successful management completion after finalization and lock cleanup,
  without treating that marker as process death. `project.AssessCoordinator` owns the read-only
  live/stopped/unknown assessment used by `info`, including when the run lock
  has disappeared.   `project.Unlock` reuses it to gate recovery: live refuses, unknown requires
  explicit attestation, and stopped permits recovery. Execution probes run
  outside the state lock; unlock then reacquires it and compares a recovery
  fingerprint covering the target's lifecycle, ownership and execution
  evidence before applying; unrelated sibling/queue edits do not invalidate it.
  `rotari continue` uses the same ownership gate, then `Runner.Takeover`
  increments the generation under the project state lock. It loads the run's
  saved options and accepted plan, rebuilds attempt counters and results from
  the run directory, and passes active attempts to executor `Reattach`
  implementations. The existing run engine then handles reattached and
  never-submitted work in the same run; it does not create a replacement run.
  CLI dry-run, MCP preview, and the Web's `GET /api/continue` return the same
  continuation assessment without mutation; CLI, MCP, Python, and the Web's
  Recover dialog (`internal/webui/continuation.go`) expose preview and apply.
  The dialog continues only when the preview allows it and otherwise uses the
  existing `unlock` release flow.
  Recovery authorization is recorded in the existing run context, without
  changing the coordinator record. `project`'s `repair.go` validates summary
  completeness against expanded commands, carried origins/status marks and
  all relevant attempts. Unlock either finalizes matching interrupted
  metadata through `state.FinalizeRun` with the recorded finish time and
  applicable client cleanup,   or explains a release of that run's management state.
  It never replays `projectrun.Runner` callbacks. Unknown executions require
  explicit attestation for repair; terminal records are not termination
  evidence. Expanded array origins use `model.TaskOrigin`, the same
  domain rule that run planning and `model.Queue.OriginOf` use; pinned and unpinned origins
  keep their respective attempt semantics. `project.AssessExecutions` reuses
  the repair inventory's job/attempt/origin traversal for read-only `info`.
  Executor-owned `ExecutionProber` classifies local groups, fresh scheduler
  queue/accounting observations using backend parsers, and SSH remote groups
  through a private per-attempt token. Local attempts
  durably publish host/PID namespace/start identity in `job.json`; incomplete
  publication stays unknown. Probes are bounded and rate-limited, with
  per-assessment SGE whole-queue caching. Verified active evidence blocks
  recovery even with attestation and terminal outcomes; stopped evidence
  removes execution attestation. Unknown/unsupported evidence remains
  explicit. `runview.LoadInterruption` reuses this inventory and its positive
  undispatched evidence for remaining-job counts and recovery hints across
  CLI, Web, and MCP details. `runview.LoadInterruptionNotice` reads only
  recorded stop evidence and recovery hints for `runlist`, Web summaries,
  and `runwatch` notifications, omitting unassessed counts. These passive paths
  never probe executions. A recorded stop signal is descriptive, never recovery
  authorization. The runner and dispatcher share an interrupt channel that
  abandons scheduling without cancellation, pending-result finalization, or
  lifecycle/lock cleanup. Process-group and scheduler scopes are not machine-wide audits.
  SSH state is retained for 30 days and safely pruned only when no matching
  process group remains, or no process was recorded but the job finished; the remote wrapper prunes in the background after
  its job has started, examining only expired state. Both finalization and ordinary release use the
  execution assessment; stale snapshots are rejected after lock reacquisition.
- **Web server.** `rotari web` ([cmd/rotari/web.go](../cmd/rotari/web.go) parses flags; [internal/webui](../internal/webui/) serves).
   `webMasterOptions` binds the registry callbacks, queue editor and inbox for
   the startup masterdir and each `--add-masterdir`. Each gets its own watcher,
   basedir list and usage cache. [masterdirs.go](../internal/webui/masterdirs.go)
   routes additional registries by a prefix on the basedir ID, not by changing
   the process environment. Authentication, terminals, launches, event log
   and server lifetime remain server-wide.
   The root without a basedir mount is Home, drawn in the browser
   ([web_app_home.js](../internal/webui/assets/web_app_home.js)) from
   `/api/activity` and each basedir's `/api/projects`; a basedir's All
   projects page is `/projects/` below its mount.
   The sidebar's Recently viewed
   ([web_app_recent_views.js](../internal/webui/assets/web_app_recent_views.js),
   also on Recent jobs) is kept in the browser's local storage only.
   [web_app_tooltips.js](../internal/webui/assets/web_app_tooltips.js) holds the
   application pages' tooltip and the list of what it explains.
   It lists registered basedirs and lightweight project/run metadata, checks
   project locks across the selected basedir, and loads a project's queue and
   run summaries only when that project is opened. Job/attempt details load
   only for the selected run or active runs. The notification inbox reads the
   records runs left in the master directory (`/api/notifications`), not the
   run state. Beside the handlers, `cmd/rotari/web.go` checks each master
   directory's coordinator list (`runwatch.Checker`) at startup and every 30
   seconds, as `rotari mcp` does and as every other command does at its
   start at most once per 30 seconds per host
   ([coordinator_check.go](../cmd/rotari/coordinator_check.go)). A
   coordinator lists itself when its run is accepted (`registerRun`) and
   leaves the list when the run is finalized. A checker settles a local
   coordinator's death by PID and start time and then inspects its project;
   a remote one's heartbeat yields `run.unresponsive` and `run.responsive`.
   Each event is claimed once per occurrence with an `O_EXCL` file beside
   the run's entry, recorded for the inbox, and delivered by a detached
   `rotari __notify` (`notifydelivery.StartDetached`); the stopping
   coordinator's own claim (`runwatch.StopInterrupted`) shares it. For
   unlisted runs of older coordinators, the Web server still runs
   `runwatch.Watcher.Report` and some CLI readers the project-scoped
   `ReportInterrupted`, sharing `notificationlog.Log.AppendOnceContext`.
   Readers never deliver Webhooks.
   With `--allow-exec`, on by default, `startWebScheduler`
   ([cmd/rotari/scheduler.go](../cmd/rotari/scheduler.go)) runs one
   `periodic.Scheduler` for the whole server, at startup and every minute;
   the hidden `rotari __scheduler` runs the same one without a Web server.
   Its kinds are `queueschedule.Kind`, `probehosts.Kind`, and
   `autocontinue.Kind`. The first two pass over every registry's state
   directories and start rounds that are runs, through `internal/rounds`: it
   decides under a lock which are due, fills the project's empty queue, starts
   the run through the `rotari` binary, and records it in the project's
   `schedules.json`. A scheduled queue is the workflow
   definition (`workflow.yaml`) of a project, whose jobs each round imports
   into that project's queue; `/api/schedules`
   ([internal/webui/schedules.go](../internal/webui/schedules.go)) makes and
   changes them. A probe's jobs are added to the
   `probe-hosts` project from `probe-hosts.toml`, through the same `submit` that
   `rotari probe-hosts` uses. `/api/probe-hosts`
   ([internal/webui/probe_hosts.go](../internal/webui/probe_hosts.go)) reads
   and saves the files through `probehosts.Inspect` and `SaveSpecs` with or
   without the scheduler. The third runs `rotari continue --all --json` over
   ssh on each due cluster of the global `clusters.toml` and records the
   answers in the default master directory; `/api/clusters`
   ([internal/webui/clusters.go](../internal/webui/clusters.go)) reads and
   saves that file. `/api/probe-hosts/round`
   ([internal/webui/probe_round.go](../internal/webui/probe_round.go)) submits
   one host's `runlineage.ProbeTarget` through `probehosts`, the round whose
   command (`ProbeTarget.Command`) `lineage` and `host-report` print, with the
   executor chosen on the page.
   The dedicated history-search API scans only the user-selected basedir,
   project, and run scopes, or every registered basedir when asked for all,
   without expanding the lightweight `/api/state` index. It reads runs' sources
   and notes, and jobs' logs, only for a request with a condition on them.
   The activity API (`/api/activity`) lists runs across every registered
   basedir through `internal/runlist`, as `rotari runs` does, for one bounded
   time range: runs outside it are skipped by run ID and directory time
   without being opened, and details are read for listed runs only.
   The usage API (`/api/usage`, [internal/webui/usage.go](../internal/webui/usage.go))
   builds the report `rotari usage --json` prints with the same
   `internal/usage` calls (`Scopes`, `ScanAttempts`, `Scan.Report`). Every
   reader measures an attempt with `jobstatus.RunUsage`, which reads it
   through the shared status chain and its run's end: usage scans, duration
   history, run-page loading, carried usage, and `show --json`. An attempt it
   cannot measure is reported as unmeasured with its reason rather than
   failing the reader, and run/job totals use `jobstatus.SumUsage`. The API's `run` filter maps
   to `usage --run-id`. `/api/queue-estimates` estimates a project's queued jobs with
   `History.EstimateJobs` and `EstimateTotal`, as `run --dry-run` does.
   `LoadHistory` reads the successful attempts of the last 90 days, opens no
   run that finished earlier, and keeps each finished run's samples in the
   process while its summary is unchanged. The server keeps each scan and
   successful history for a minute, so regrouping reads no run again.
   Expanding another basedir reads only its project directory names. Static
   export remains a complete snapshot. Its control endpoints (`/api/copy`,
   `/api/cancel-job`, ...) call the same internal operations as the CLI.
   With `--allow-exec`, it also starts the commands registered in the global
   `launchers.toml` through one `internal/launcher` manager
   ([cmd/rotari/web_launch.go](../cmd/rotari/web_launch.go) builds it;
   [internal/webui/launches.go](../internal/webui/launches.go) serves the
   API). Each launch runs under its own `rotari __launch` wrapper process,
   which holds the read end of a pipe only the Web server can write: when the
   Web server exits, even by SIGKILL, every wrapper stops its command's
   process group. A service launch listens on a loopback port the manager
   picks; once `launcher.VerifyListener` shows that the listener belongs to
   the launch and its readiness path answers, `/_launch/ID/`
   ([internal/webui/launch_proxy.go](../internal/webui/launch_proxy.go))
   forwards requests to it unchanged, checking ownership again for every new
   upstream connection. `/_views/` ([internal/webui/view_tabs.go](../internal/webui/view_tabs.go),
   [view_tabs.js](../internal/webui/assets/view_tabs.js)) holds the rotari page, Table viewers, services, and notes' pages in an
   iframe each, behind tabs, since each rotari link loads a new page;
   [web_views.js](../internal/webui/assets/web_views.js) takes a page there. Launches are not runs: they take no project lock and write
   nothing under a basedir; their output lives in a private
   `$TMPDIR/rotari-web-launches-*` directory removed at shutdown, or by the
   next Web server if this one was killed.
   **Open in VS Code**, or another editor, runs nothing on the server: the page frame's
   [web_editor.js](../internal/webui/assets/web_editor.js) opens a URL of the editor's scheme, from where the browser
   keeps which editor it uses and how that reaches this host, and `/api/editor-target`
   ([internal/webui/editor.go](../internal/webui/editor.go)) says where an artifact is; `/api/log-links`
   ([internal/webui/log_links.go](../internal/webui/log_links.go), which also finds the paths in shells' output) which paths in a
   job's log are files.
   With `--allow-terminal`, it holds shells in an `internal/terminal` `Keeper`
   ([cmd/rotari/web_terminal.go](../cmd/rotari/web_terminal.go) builds it;
   [internal/webui/terminal.go](../internal/webui/terminal.go) serves them at `/_terminal/shells`,
   `/_terminal/here`, and `/_terminal/ws`, groups them by project, by basedir for a basedir's own pages, or as of no project, and serves the panel's own window
   at `/_terminal/window`; `/_terminal/projects` says what each project with shells last ran, counted by the run page's Jobs card groups
   (`jobCountGroup`, in Go and JS alike); `/_terminal/shells/ID/links` which words of its output are run IDs, job IDs, or paths that exist, with a file's line ([internal/webui/terminal_links.go](../internal/webui/terminal_links.go)); `/_terminal/shells/ID/dirs` the directories of its group's history and where its project's recent runs started ([internal/webui/terminal_dirs.go](../internal/webui/terminal_dirs.go)); `/_terminal/shells/ID/preview` says where a shell is and what it runs, which
   [internal/terminal](../internal/terminal) finds from its process without attaching; the panel's Explorer lists a
   shell's directory or any other at `/_terminal/files`, changes, downloads, and uploads files under `/_terminal/files/` through
   [internal/fileops](../internal/fileops),
   ([internal/webui/terminal_files.go](../internal/webui/terminal_files.go)) and opens files through
   `/api/tableview-sources` with a path), where the Table viewer also edits text files
   ([internal/webui/table_view_edit.go](../internal/webui/table_view_edit.go)) and makes, moves, and deletes files
   ([internal/webui/table_view_files.go](../internal/webui/table_view_files.go)). Pages only attach to
   shells, since each link reloads the page, and the panel in
   [web_shell.js](../internal/webui/assets/web_shell.js) loads xterm.js when first opened and connects only to the
   tab shown. Its project link can be turned off per browser tab, keeping the terminal's selected group and pane
   layout across page loads and handing them to its separate window and back. A per-window identifier lets the
   window save that state in its opening tab's session storage even while the page reloads. A project choice
   asks the opener to navigate synchronously, before the terminal window replaces its own document. On macOS,
   [internal/terminal](../internal/terminal/) reads a foreground process's argument vector through `kern.procargs2`,
   keeping argument boundaries without starting `ps` for every output chunk. A shell is not a run: it takes no
   project lock and writes
   nothing under a basedir.
   `/_terminal/ports` ([internal/webui/terminal_ports.go](../internal/webui/terminal_ports.go)) lists, finds, opens,
   adds, edits, and removes ports that the user's programs listen on; the top bar's **Ports** shows them. The relay ([internal/webui/port_relay.go](../internal/webui/port_relay.go))
   shows a port in a browser tab or, with a session made for frames, in a tab of `/_views/`. It goes around the whole handler chain: a request for `pPORT.localhost` never reaches the Web UI's guards, sign-in, or
   routes, and has a session of its own that a ticket from the Web UI starts.
   [internal/portlistener](../internal/portlistener/) says for each connection whose the port is, and
   [internal/openedports](../internal/openedports/) keeps the list.
   `/api/log-addresses` ([internal/webui/log_addresses.go](../internal/webui/log_addresses.go)) says on which host a web
   address in a job's log is, from `jobstatus.AttemptPlace`, and how it opens. Its `/open` puts a port of a job on another
   host in the relay ([internal/webui/job_ports.go](../internal/webui/job_ports.go)), at `pPORT-ID.localhost`, until the job
   ends; [internal/nodeport](../internal/nodeport/) asks that host whose the port is, and connects, over `ssh`.
   `/api/run-links` ([internal/webui/run_links.go](../internal/webui/run_links.go)) lists the addresses in all logs of a
   run, which [internal/logaddress](../internal/logaddress/) finds, reading on from where the last request stopped.
   With `--detach` ([cmd/rotari/web_detach.go](../cmd/rotari/web_detach.go)), the command checks its options,
   then starts itself again in a session of its own with its output in `<masterdir>/web/<host>.log`, and returns once
   that process reports its address on an inherited pipe. The background process holds the host's `flock` lease and
   writes `<masterdir>/web/<host>.json`; [internal/webdetach](../internal/webdetach/) finds, records, and compares
   detached servers and keeps the log bounded, and [internal/lease](../internal/lease/) holds and probes the lease for it
   and for the run supervisor's `server.lock`.
   At a terminal, or with `--disconnect-action detach`, `rotari web` is a client
   ([cmd/rotari/web_client.go](../cmd/rotari/web_client.go)). It starts the server the same way, but with
   pipes for its output and a lifeline whose end the server watches, and stays attached. Ctrl-C asks the server
   to stop, and Ctrl-D asks it to detach: it takes the host's lease, records itself, and moves its output onto
   the log with `dup3`. A disconnect, or the lifeline closing however the client went, follows the disconnect
   action. Without a terminal, with the default action, `rotari web` serves in its own process.
   When a detached server runs with the options given, the client attaches to it instead
   ([cmd/rotari/web_reattach.go](../cmd/rotari/web_reattach.go)): with no pipe to that server, it follows its log
   (`webdetach.TailLog`), watches its lease and record (`webdetach.Ended`), and stops it with SIGTERM on Ctrl-C.
   `rotari web --shutdown` ([cmd/rotari/web_shutdown.go](../cmd/rotari/web_shutdown.go)) finds that server the same
   way. It reads what its shells run from the process table (`terminal.ServerShells`), since it has no token to ask
   the server, then sends SIGTERM and waits for the lease. `POST /_server/shutdown`
   ([internal/webui/shutdown.go](../internal/webui/shutdown.go)) calls `Options.Shutdown`, which `serveWeb` wires to
   the same shutdown as SIGINT and SIGTERM.
- **Jobs and wrappers.** Local jobs are child processes of the supervisor.
  Scheduler jobs run elsewhere through a generated wrapper script that writes
  the attempt's `status.json`, which the supervisor polls.
  The executor's shared submission loop writes every failed submit command
  to the affected attempts' `scheduler_events.jsonl` before retrying,
  independently of the supervisor's own stdout/stderr, which are discarded
  until it accepts a run and then go to the run's `coordinator.log`
  (`supervisor.Operations.CaptureOutput`). These records
  remain after success and are collected by `bug-report`; they do not
  determine job status.
  `rotari resubmit` and `/api/resubmit` reach the running engine through
  files: `jobcontrol.Controller.Resubmit` writes a request under the run's
  `resubmit/requests/`, the run's resubmit service
  ([internal/projectrun/resubmit.go](../internal/projectrun/resubmit.go))
  hands it to the engine (`run.EngineOptions.Resubmits`), which decides per
  job, and writes the answer under `resubmit/responses/` and a line in
  `resubmits.jsonl`. A job not submitted yet is updated in place through
  `Dispatcher.UpdateUnsubmitted`, which shares the lock under which a lane
  claims a job for submission and reads its options. `resubmit --dry-run`
  and `/api/resubmit-preview` use a `.json.preview` request that older
  coordinators ignore. The same engine decides without applying changes;
  the service reports the effective options instead of writing an audit
  line, and the client removes the exchange without stopping any jobs.
  For `run` or `retry` from a saved snapshot, `Runner.PlanRun` warns about
  dropped additions or, with `--use-resubmit-options`, binds the executed
  jobs' additions to the plan revision. `Runner.Begin` initializes the new
  run's `resubmit-options.json` so the same dispatch path applies them.

### Sync, async, and continued runs

Both modes run the same lifecycle, `projectrun.Runner.Run`, inside the run's
supervisor; they differ only in whether the client stays attached.

| | Sync run (`rotari run`) | Async run (`rotari run --async`) |
| --- | --- | --- |
| Client | Enters the shared file-backed attachment/follower flow | Returns after the startup acceptance |
| Process that executes the jobs | The supervisor | The supervisor |
| PID in `run-locks/<run-id>` | The supervisor | The supervisor |
| Entry point | `supervisor.Operations.Run` ([internal/supervisor/run.go](../internal/supervisor/run.go)) | `supervisor.Operations.StartRun`, which runs `Runner.Run` in a goroutine |

`rotari continue` uses the same sync/async client behavior but sends a
continuation request for an existing run. Its supervisor takes ownership
before execution and uses the saved run options rather than the replacement
CLI's run settings.

```text
sync:   client ─request/accept─▶ supervisor: Begin → Run (Execute → Finish)
  └─ attachment session ──▶ progress journal / summary / controls
async:  client ─request/accept─▶ supervisor: Begin ──▶ "Run started" to client
                                     └─ Run (Execute → Finish), then the supervisor exits
```

The supervisor is started with `setsid`, detached from the client's terminal
session, so a run keeps going when an async client returns or an attached
client detaches with Ctrl-D. Synchronous `run`/`retry` and `wait` use the same
post-start follower and session lifecycle. Each client has its own
process-held lock and record under `.rotari-attachments/`; attachment state is
derived from valid sessions, not a count or the legacy run-lock boolean.
The supervisor checks sessions while the run executes. A same-host client
death, including `SIGKILL`, releases its lock; Linux process start-time identity
prevents a reused PID from being mistaken for the original process, and a
suspended client keeps its lock. A remote host cannot be verified locally, so
its session is conservatively treated as live. Unexpected disconnects detach
by default; `--disconnect-action cancel` or
`ROTARI_DISCONNECT_ACTION=cancel` asks the supervisor to cancel a run after it
proves the client dead. Explicit Ctrl-C still cancels, Ctrl-D detaches, and
Ctrl-Z suspends the client.

Both modes use the same progress observer. The supervisor records run-start,
job-start, retry, failure, and completion-count events in the run's
`progress.jsonl`, independently of the starting client's quiet setting, and
clients read the journal after startup acceptance. Journaling is best-effort
and does not determine execution or finalization. A colliding job ID disables
journaling rather than changing the job's behavior; reader I/O failures warn
and fall back to result-only waiting. `rotari wait` incrementally
reads these events while waiting for the authoritative finalized summary and
uses the same CLI progress renderer and cancellation boundary as synchronous
`run`/`retry`. JSON wait omits text events but still holds an attachment while
following an active run.
See [progress observer](../internal/supervisor/run.go),
[journal I/O](../internal/state/progress.go), and
[attachment sessions](../internal/attachment/session.go) and the shared
[wait](../cmd/rotari/wait.go).

Because the filesystem is the shared medium, any process can die and the next
one can reconstruct what happened from the files. That is why so much code
takes a `state.ProjectPaths` and not an in-memory object.

## Packages

Dependencies point one way: `cmd/rotari` imports every `internal` package, and
no `internal` package imports `cmd/rotari`.

```mermaid
flowchart TB
  cmd["cmd/rotari<br/>CLI flags, wiring, output"]
   mcpadapter["internal/mcp<br/>MCP tools over shared packages"]
  projectrun["projectrun<br/>run lifecycle"]
  project["project<br/>state machine, idle edits"]
  resolve["resolve<br/>selectors to run and job"]
  queueops["queueops<br/>queue and history edits"]
  report["report<br/>diagnosis evidence"]
  bugreport["bugreport<br/>bug report bundle"]
  joblist["joblist<br/>recent jobs"]
  runwatch["runwatch<br/>interrupted runs for the inbox and command"]
  notifydelivery["notifydelivery<br/>Webhook, command, inbox record"]
  supervisor["supervisor<br/>server request work"]
  webui["webui<br/>Web handlers and assets"]
  launcher["launcher<br/>launched commands<br/>(imports nothing from rotari)"]
  tableview["tableview<br/>Table viewer reads<br/>(imports only pathglob)"]
  smoke["smoke<br/>smoke-run trials and verdicts"]
  pathglob["pathglob<br/>path glob matching<br/>(imports nothing from rotari)"]
  subgraph l2["orchestration and projections"]
    server
    run
    jobcontrol
    web
    jobstatus
    workflow
    queueedit
   runlineage
    diagnose
      jobfilter
      artifact
      artifactsource
  end
  subgraph l1["adapters"]
    executor
    state
    runregistry
    notificationlog
    stickies
    notes
    pagekey
    attachment
    config
  end
  model["model<br/>(imports nothing from rotari)"]

  cmd --> projectrun
  cmd --> project
  cmd --> resolve
  cmd --> queueops
  queueops --> project
  queueops --> resolve
  queueops --> queueedit
  queueops --> runview
  queueops --> executor
  queueops --> state
  queueops --> jobstatus
  queueops --> attachment
  cmd --> report
  cmd --> bugreport
  bugreport --> report
  bugreport --> web
  bugreport --> executor
  bugreport --> config
  bugreport --> state
  cmd --> mcpadapter
   mcpadapter --> report
   mcpadapter --> resolve
   mcpadapter --> runview
   mcpadapter --> project
   mcpadapter --> state
   mcpadapter --> jobcontrol
  report --> web
  report --> project
  report --> diagnose
  cmd --> joblist
  joblist --> jobstatus
  joblist --> runview
  joblist --> project
  cmd --> supervisor
  cmd --> attachment
  supervisor --> server
  supervisor --> attachment
  runview --> attachment
  supervisor --> projectrun
  supervisor --> jobcontrol
  cmd --> webui
  cmd --> launcher
  webui --> web
  webui --> queueops
  webui --> jobcontrol
  webui --> report
  webui --> joblist
  webui --> tableview
  tableview --> pathglob
  supervisor --> smoke
  mcpadapter --> smoke
  webui --> smoke
  smoke --> projectrun
  smoke --> written
  written --> pathglob
  config --> state
  resolve --> project
  resolve --> runregistry
  resolve --> state
  project --> jobstatus
  project --> executor
  project --> state
   run --> jobfilter
   queueedit --> jobfilter
   server --> jobfilter
  cmd --> l2
  projectrun --> run
  projectrun --> executor
  projectrun --> state
  projectrun --> jobstatus
  server --> executor
  run --> executor
  jobcontrol --> executor
  jobcontrol --> state
  jobcontrol --> jobstatus
   jobcontrol --> resolve
  web --> jobstatus
  web --> runview
  web --> diagnose
  web --> state
  jobstatus --> executor
  jobstatus --> state
  jobstatus --> jobfilter
  jobstatus --> diagnose
  workflow --> state
  artifactsource --> artifact
  projectrun --> artifactsource
  jobstatus --> artifact
  executor --> state
  runregistry --> state
  notificationlog --> state
  stickies --> state
  stickies --> pagekey
  notes --> state
  notes --> pagekey
  pagekey --> state
  webui --> stickies
  webui --> notes
  webui --> notificationlog
  runwatch --> project
  runwatch --> notificationlog
  notifydelivery --> notificationlog
  attachment --> state
  l1 --> model
  l2 --> model
```

Arrows mean "imports". `cmd/rotari` imports every `internal` package, and
every package imports `model`; those edges are drawn once per group.

`go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./internal/...` prints
the current graph if this list drifts.

The boundary rules in
[contracts/00-overview.md](../contracts/00-overview.md#go-package-boundaries)
are checked against this graph by
[internal/archtest](../internal/archtest/boundaries_test.go).

| Package | Owns | Start reading at |
| --- | --- | --- |
| [internal/model](../internal/model/) | Domain types and pure rules: queue, queued command, job spec, result, summary, selections, command selectors, dependencies, arrays, and a failed result's failure kinds and the one cause failure summaries and `--filter-failure-cause` share. No I/O. | `model.go`, `selection.go`, `command_selector.go`, `dependencies.go`, `failure_cause.go` (`FailureCause`) |
| [internal/state](../internal/state/) | The filesystem: path resolution and validation, JSON load/write, locks, run and attempt directory listing. A run's `commands.json`, `summary.json`, and `carried.json` are read together, once, as a `RunSnapshot`; a job's latest attempt is found with one listing (`LatestAttempt`); readers read independent runs and jobs with `ReadEach`, at most `ReadConcurrency` at a time. A basedir's projects are listed only by `ProjectNames`, which tells a missing basedir (`ErrBaseDirMissing`) from one without projects. Runs are ordered only by `RunsNewestFirst`, next to the run ID format (`NewRunID`, `RunIDStart`). Whether a recorded process can be observed from here is decided only by `ObserveProcess` and `ObserveProcessGroup`, from the platform facts `PIDNamespace` and `ProcessStart` (per-platform files: `/proc` on Linux, `none` and `sysctl` on macOS). No execution policy. | `paths.go`, `project_paths.go`, `store.go`, `lock.go`, `run_files.go` (`LoadRunSnapshot`), `read_each.go`, `project_names.go`, `run_order.go`, `process_identity.go`, `process_platform*.go`, `attempt_probes.go` (`WriteAttemptProbe`, `ReadAttemptProbes`) |
| [internal/executor](../internal/executor/) | How one job attempt is started, waited for, cancelled, and suspended: local processes, Slurm, PBS, LSF, SGE, HTCondor, SSH, wrapper scripts; at completion, failed Slurm attempts can collect bounded supplementary `sacct` state and memory evidence; `SlurmNodes` lists a partition's or named nodes' states from `sinfo`. No run semantics. | `contracts.go` (`JobExecutor`), `local.go`, `slurm.go`, `slurm_memory_completion.go`, `slurm_nodes.go`, `sge.go`, `condor.go` |
| [internal/project](../internal/project/) | Per-run lifecycle and ownership inspection from `meta.json` and `run-locks/`, with legacy `running.lock` fallback; shared stale-lock cleanup (SAFE-11), open-run enumeration, migration/startability, settled-source guards, consistency, target-scoped recovery, and queue edits under the project state lock. CLI recovery locations use `SetCommandLocation` (CLI-22). | `concurrent.go` (`OpenRuns`, `EnsureStartable`, `MigrateRunState`), `inspect.go` (`Inspect`, `InspectRunLockFor`), `run_phase.go` (`RunPhaseOf`), `edit.go` (`EditQueue`, `CreateQueueGuarded`), `unlock.go` (`Unlock`) |
| [internal/resolve](../internal/resolve/) | Location and job-name rules shared by the commands that read existing state: a run ID through the run registry, an `att_` attempt ID, the latest-run fallback, run names, and job IDs or names looked up in the queue and latest runs, in one state directory or, for read-only commands without `--basedir`, across the default and registered ones. show's and wait's own selector orders build on it. | `resolve.go` (`ExistingRun`, `RunID`, `Jobs`, `JobIDsByName`), `scope.go` (`Scope`) |
| [internal/config](../internal/config/) | Scope-aware global/cwd workspace/basedir/project discovery, location-key cycle validation, recursive file-value merging and immutable canonical TOML snapshots; YAML, TOML, JSON parsing; whether each file read is private, so that no other user can change it (`internal/trustedfile`). Runtime option meanings stay in `cmd/rotari`, including which options only a private global or `--config` file may set. | `layers.go` (`LoadScope`, `Load`, `Merge`, `Loaded.Snapshot`, `CheckPrivate`), `config.go` |
| [internal/executorprofile](../internal/executorprofile/) | Executor profiles: the `[profiles.NAME]` tables of the config layers, checked, merged key by key across scopes, and looked up by name, for `add --profile` and `change --profile`, with the requirements (`require-gpus`, `require-free`) a profile gives a job. Which of a profile and an executor applies, and how the command line's requirements combine with a profile's, is decided in `cmd/rotari`. | `profile.go` (`Load`, `Set.Lookup`) |
| [internal/notification](../internal/notification/) | `notifications.toml`: its schema, scope lookup, validation, serialization, and the shared job/run event and batch model used by both webhook and browser notifications, including the browser inbox text (`NewBrowserMessage`, `NewStickyMessage`) and the event facts a record may keep (`Event.Recordable`). It also owns the Web UI basedir route (`WebBaseDirID`) that `internal/webui` serves and webhook links point to. It owns the secrets rules: `Redact` for what others can read of a run's snapshot, and `ApplyCommandSave`, the Web save rule for the command's `argv`. Delivery is `internal/notifydelivery`'s; the browser channel is `internal/webui`'s. | `config.go` (`Load`, `Marshal`, `Redact`, `ApplyCommandSave`), `event.go` (`NewBatch`), `browser.go` (`NewBrowserMessage`) |
| [internal/notificationlog](../internal/notificationlog/) | The master directory's notification records for the Web inbox: `<masterdir>/notifications/<run-id>.jsonl`, one file per run for its own batches and a once-only `run.interrupted` claim shared by its signal handler and readers through `AppendOnceContext`, plus independent sticky-message records under `messages/`; all are kept for 10 days. It also owns the inbox's shared read/cleared cursors of each basedir (`inbox-state.json`) and the notification bells that are off (`muted.json`), whose one rule, `Muted.Mutes`, the inbox, `rotari notifications`, and delivery share. `Entries` renders run records with project browser settings and explicit sticky messages for both the Web inbox and `rotari notifications`. Knows nothing of HTTP. | `log.go` (`Append`, `AppendOnceContext`, `AppendStickyMessage`, `Records`, `Advance`), `muted.go` (`Muted`, `SetBells`), `entries.go` (`Entries`) |
| [internal/pagekey](../internal/pagekey/) | The keys of the Web UI pages that notes and stickies are on: the page's route, an arbitrary string rather than a path, with the page used when none is named (`Of`) and a run's (`OfRun`, `Run`). | `pagekey.go` |
| [internal/notes](../internal/notes/) | The Markdown notes on Web UI pages, runs, and job attempts: a run's in its directory, every other page's in `<basedir>/notes.jsonl`, both read and appended by `internal/state` as `model.NoteRecord` lines and folded into notes by `internal/model`. `Add`, `Update`, `Append`, and `Remove` each append one line, the last three under `<basedir>/notes.lock`, so what a note said before stays readable (`Show`). A note's document is copied beside the notes file, into `note-documents/DIGEST/` (`Source`, `OpenDocument`), and `references.go` finds what of it will not show. A note's app is a directory and a command, which `StartableApp` gives out only when `internal/trustedfile` finds that no other user could have written it. | `notes.go`, `document.go`, `references.go`, `app.go` |
| [internal/stickies](../internal/stickies/) | The sticky notes users put on Web UI pages, `<basedir>/stickies.json`, a map from a page key (the Web UI route, an arbitrary string rather than a path) to that page's notes, plus per-page deleted-ID tombstones, saved atomically under a lock file with limits on active notes, pages, and text; `Add` appends one note, `Append` adds a line to one (found with `PagesWith`), `Update` replaces its text, `Remove` deletes it, and `SaveSeen` keeps the notes a browser has not seen, prevents a stale save from restoring a deleted note, and keeps the text and colour of notes changed since it read them; an omitted `created_at` keeps the stored value for an existing note. Every save sets a note's `updated_at` when its text or colour changes, and `LatestFirst` orders pages and notes by it. Independent of run notes and of every job, run, and result. Knows nothing of HTTP. | `stickies.go` (`Load`, `Save`, `SaveSeen`, `Add`, `Append`, `PagesWith`, `Pages`, `LatestFirst`, `Search`) |
| [internal/notifydelivery](../internal/notifydelivery/) | Delivery of a run's notifications: which settings apply to a run (its private start copy, never a file added later), whether a bell stops it (`muted`, read at each delivery), a coordinator's batching (`Manager`, 10-second window, flushed at the run's end), the inbox record of each batch, the Webhook encoders and `SendWebhook`, and the command channel (`RunCommand`, a bounded `notify-command.log`, an environment without the Web token or Webhook URL), detached delivery for checkers (`StartDetached`, `rotari __notify`), and delivery warnings (`Warn`, to `notify-command.log` and a caller's log). Every call is bounded by its caller's context; failures are warnings. | `manager.go` (`Manager`), `settings.go` (`LoadRunSettings`), `command.go` (`RunCommand`), `webhook.go` (`SendWebhook`), `interrupted.go` (`DeliverInterrupted`), `detach.go` (`StartDetached`), `warn.go` (`Warn`) |
| [internal/runwatch](../internal/runwatch/) | Finding runs that stopped: the master directory's coordinator list (`List`: entries, once-only claims per run and occurrence, per-host heartbeat observations, the per-host check stamp) and its `Checker`, which settles a local coordinator's death by PID and start time and then classifies the run with `project.Inspect`, and judges a remote one by its heartbeat (`run.unresponsive`, `run.responsive`); `StopInterrupted` for a stopping coordinator. The older per-project passes (`Watcher.Report`, `ReportInterrupted`) serve only unlisted runs. Records events for the inbox and hands delivery to a callback; never sends Webhooks. | `coordinators.go` (`List`), `check.go` (`Checker`), `runwatch.go` (`StopInterrupted`, `Watcher.Report`, `ReportInterrupted`) |
| [internal/runregistry](../internal/runregistry/) | The master directory's run index, `<masterdir>/runs/<run-id>.json`: register, look up, unregister, and find stale entries for `gc`. | `registry.go` |
| [internal/basedirregistry](../internal/basedirregistry/) | The master directory's basedir index, `<masterdir>/basedirs/<ref>.json`: register, list (`Discover`, falling back to the run registry), find missing ones for `gc`, and `Registry.Create`, the one way a basedir is created without a project, used by `basedirs create`, `init`, and `POST /api/create-basedir` (RES-34). | `registry.go`, `create.go` |
| [internal/attachment](../internal/attachment/) | Per-client run attachments: process-held locks, host and PID-start identity, attachment aggregation, stale-client policy handoff, initiating-client startup reservations, and removal of a deleted run's attachment state (`ForgetRun`, called by `delete`). It does not render CLI output. | `session.go` |
| [internal/projectrun](../internal/projectrun/) | One project's run against its files: `Begin` (context, command snapshot, run lock, registry, running metadata; consumes the queue only for queue-based runs), `Execute` (snapshot, plan, source revisions of the executed jobs, dispatch, summary), and `Finish` (final context, metadata finalization, lock removal). Saved-run snapshots are constructed under the project state lock without editing the next queue. Shared by sync and async runs and by cancellation. Also checks queues, plans declared-output collisions, derives watched directories, and classifies required-output results before the run engine processes them. | `lifecycle.go`, `execute.go`, `output_check.go`, `plan.go`, `plan_revision.go` (`RunRevision` and `PlanRevision`, the revision a run preview prints and a start checks), `uncommitted.go` (`UncommittedCode`, the scripts a preview's executed jobs run that the source record would not hold), `validate.go` |
| [internal/run](../internal/run/) | Run rules without file access: which jobs execute or are carried forward, the error for a selection that matches none, dependency unblocking, retries, per-executor lanes and concurrency, the summary contents. | `rerun.go` (`PlanRerun`), `no_match.go` (`NoMatchingJobsError`), `engine.go` (`ExecuteJobs`), `dispatch.go` (`Dispatcher`) |
| [internal/limits](../internal/limits/) | Concurrency limits shared across runs: the `[concurrency.LEVEL]` tables of the files each level may be set in (`CheckFile`, `Load`), and each level's record of counted attempts under `<masterdir>/limits/`, `<basedir>/limits/`, or `<basedir>/projects/<project>/limits/`: registering under the level's `flock` after a lock self-test, release, pruning of ended attempts, `unlock`'s `ReleaseRun`, and the read-only counts and wait reasons of views. No CLI, Web, or executor knowledge. | `config.go` (`Load`), `gate.go` (`Gate`), `record.go`, `view.go` (`Read`, `Current`) |
| [internal/budget](../internal/budget/) | Usage budgets: the `[budget.LEVEL]` tables (`CheckFile`, `Load`, placed as `internal/limits` places its levels), the attempts each level counts, measured by `jobstatus.RunUsage`, whether a job may start (`Gate`), the `flock`ed journal that makes `attempts` exact, and the use of deleted runs (`KeepDeleted`, called by `internal/queueops`). `internal/projectrun` asks the gate before each submission and requests the stop of attempts still queued, which `internal/executor`'s scheduler wait carries out. | `config.go`, `measure.go`, `gate.go` (`Gate`, `Current`), `record.go` |
| [internal/jobstatus](../internal/jobstatus/) | Read side: turns attempt files, per-attempt output-check records, and the run's recorded results (the summary, or before it the carried results a run records at start) into one displayed result, outcome (`outcome.go`), finality, and timestamps, and reads the hosts, times, and log that job filters judge, and the artifact candidates and `rotari probe` reports an attempt recorded, following carried jobs to their attempt. Shared by CLI and Web. | `job.go` (`RecordedResults`), `outcome.go`, `attempt.go`, `times.go`, `facts.go`, `artifacts.go`, `attempt_probes.go` (`ReadProbes`, `ProbeVerdict`) |
| [internal/written](../internal/written/) | The files each attempt wrote in its run's watched directories (`run --watch-dir` or a job's declared-output prefix): reads an attempt's `written.txt`, keeps the basedir's index of the last 30 days under `written/`, and finds overlapping writes and declaration collisions. Turns a job's declared outputs into the searches its wrapper makes (`ROTARI_OUTPUT_SEARCHES`) and judges them from the attempt's `declared-written.txt`. Owns expected-written validation and matching, shared by per-attempt output checks, run warnings (`projectrun/written.go`), and smoke verdicts (`smoke/record.go`). | `written.go` (`Record`, `Overlaps`, `ReadListing`), `search.go` (`OutputSearches`), `expected.go` (`ValidateExpected`, `CheckExpected`, `CheckSearched`), `expand.go` (`Judge`, `JudgeWatched`), `collisions.go`, `declarations.go`, `text.go` (`Describe`, `DescribeMissing`) |
| [internal/smoke](../internal/smoke/) | Smoke runs (`run --smoke`): the `[smoke]` settings and their flag overrides, the trial queue copied from a planned run of the real project (`Plan`, `BuildQueue`), and each trial job's verdict, kept in the run's `smoke.json` (`Evaluate`, `Record`). The supervisor runs and judges the trial; the CLI, MCP, and Web UI read the record. | `settings.go`, `queue.go`, `record.go` |
| [internal/pathglob](../internal/pathglob/) | Matches slash-separated paths against glob patterns with `**` and `{a,b}`, for table views of directories and the shared expected-written checks in `written`. | `pathglob.go` (`Expand`, `Match`) |
| [internal/runview](../internal/runview/) | Read-side loading of a persisted run snapshot and resolution of each job's displayed status, a project's runs in start order, the run lifecycle and initiating-client connection projection, the one-run summary, and the failures with no retry left that `wait --until-failure` stops on. Shared by run comparison, history views, CLI status displays, the Web run lineage summary, and the MCP tools. | `run.go` (`LoadRun`, `LineageStatus`), `client.go` (`ClientStatus`, `RunLifecycleLabel`), `order.go` (`RunsByStart`, `Summary`, `FinalFailureGroups`) |
| [internal/supervisor](../internal/supervisor/) | The work behind supervisor requests: sync and async runs, explicit continuation of an interrupted run, including preflight selection planning, and smoke runs' trial planning, judging, and `--then-run` start (`smoke.go`). Implements `server.Operations` and returns plain-text messages; the completion message the client prints is built in `cmd/rotari` from the run's files. | `run.go` (`Operations.Run`, `StartRun`, `prepareContinuation`) |
| [internal/server](../internal/server/) | Supervisor startup transport: request/acceptance types, inherited startup pipes, the lease and liveness check, and idle shutdown. The pipe is closed after run acceptance; ongoing progress and attachment are file-backed. Work is delegated to an `Operations` interface. | `protocol.go`, `serve.go`, `client.go`, `lease.go` |
| [internal/jobcontrol](../internal/jobcontrol/) | Cancel, suspend, resume of running jobs through executors. | `jobcontrol.go` |
| [internal/webui](../internal/webui/) | The Web UI: HTTP handlers and JSON API, static export, embedded assets, the auth wrapper and its narrow authentication-event interface, the cross-site guard every live server applies to state-changing requests (`WithControlGuard`) and the wider one for launching and the terminal (`WithExecGuard`), the launch API, the `/_launch/` service proxy, and the Table viewer's page and API (`/tableview/`, `TableViewHandler` for `rotari tableview`, and `GenerateStaticTableView` for its static snapshot). CLI metadata, environment definitions, the config template, and the launcher manager come in through `Options`. | `webui.go` (`handler`), `auth.go` (`WithAuthToken`), `options.go`, `artifacts.go`, `artifact_files.go`, `launches.go`, `launch_guard.go` (`WithControlGuard`, `WithExecGuard`), `launch_proxy.go`, `static_demo.go` (the published demo's export, which also records the read-only live server's answers for Home, Usage, Host report, Scheduled, duration estimates, stickies, the inbox, and example History searches, writes a Table viewer snapshot of each exported table and the page of tabs that opens them, and marks every page with the demo banner; the hidden `rotari web --static-demo` and `--static-demo-searches`), `static_demo_apps.go` (recorded apps, such as TensorBoard, that a demo opens on the artifacts they are for; the hidden `--static-demo-apps`), `table_view.go`, `table_view_static.go`, `table_view_shell.go` (a terminal shell's directory, or a path from the Explorer, in the Table viewer), `terminal.go` and `terminal_files.go` (the terminal's routes and the Explorer's listing), `assets/` |
| [internal/weblog](../internal/weblog/) | Bounded Web server startup and authentication evidence under the master directory: allow-listed JSON Lines records, nonblocking delivery from requests, cross-process single-write appends, rotation, and event rate limits. Used by live `rotari web` and `rotari tableview`; static exports write nothing. | `log.go` (`Recorder`) |
| [internal/webdetach](../internal/webdetach/) | The one detached `rotari web` per user and host: its files under `<masterdir>/web/` named by host, finding it through its lease (removing a crashed one's record), holding the lease and publishing its record (never the token), comparing a request's settings with its own, and its log's rotation at start and copy-and-truncate while it runs. Knows nothing of HTTP or of starting processes. | `webdetach.go` (`Find`, `Hold`, `Settings.Differences`, `OpenLog`, `KeepLogBounded`) |
| [internal/lease](../internal/lease/) | A process's `flock` claim on a file for its lifetime, and the non-blocking probe that reports a holder or an error, never a dead holder. Used by `internal/server`'s supervisor lease, `internal/webdetach`, and `internal/openedports`. | `lease.go` (`Hold`, `TryLock`, `Probe`) |
| [internal/launcher](../internal/launcher/) | Commands a user registered in `launchers.toml` and runs against an artifact from the Web UI: the file's schema, read only when `internal/trustedfile` finds that no other user can change it, the manager of one Web server's launches (start, reuse, stop, limits, rotating output), the `rotari __launch` wrapper that stops a launch's process group when the Web process exits for any reason, and the check that a service port belongs to the launch. Knows nothing of jobs, runs, or HTTP. | `manager.go` (`Manager`), `registry.go` (`LoadRegistry`), `wrapper.go` (`RunWrapper`), `listener.go` (`VerifyListener`) |
| [internal/trustedfile](../internal/trustedfile/) | The StrictModes-style check, as OpenSSH makes it, that no other OS user can write or replace a file or directory: it and every directory leading to it owned by the user or root and not writable by group or others, sticky directories excepted, following symlinks one at a time. Used for `launchers.toml`, the launcher runtime directory, and the configs `rotari web` reads its exposure options from. Knows nothing of what the files hold. | `trustedfile.go` (`Open`, `Directory`, `Resolve`) |
| [internal/portlistener](../internal/portlistener/) | Which processes listen on a TCP port that a loopback connection reaches, and whether they are this user's: `/proc` on Linux, `lsof` and `netstat` on macOS. Used by `internal/launcher` for a launch's own port and by the Web UI's relayed ports. Knows nothing of launches, terminals, or HTTP. | `portlistener.go` (`Lookup`), `find_linux.go`, `find_darwin.go` (`Find`), `proc.go` (`StatusFromProc`, for the tables of another host) |
| [internal/logaddress](../internal/logaddress/) | The web addresses in a log: what is one (the rules of the log dialog's `logAddresses` in `web_app_logs.js`), whether it is on the job's host, and a reader that goes on where it stopped. Knows nothing of jobs or HTTP. | `logaddress.go` (`Find`, `Reader`) |
| [internal/nodeport](../internal/nodeport/) | A TCP port of another host's loopback, through the user's own `ssh`: whose it is, from that host's `/proc/net/tcp` judged by `internal/portlistener`, and a connection over the input and output of `ssh -W`. Used by the Web UI for the ports of jobs. Knows nothing of jobs or HTTP. | `nodeport.go` (`Node`) |
| [internal/openedports](../internal/openedports/) | The ports a host's Web UI lists, opened or added there, with the name and path the user set and the program last opened on each, in `<masterdir>/web/<host>.ports.json`; never whether one runs. Knows nothing of HTTP or of who listens. | `openedports.go` (`Store`) |
| [internal/terminal](../internal/terminal/) | Interactive shells on pseudo-terminals: starting one in a session of its own with exactly the environment it is given, input, output, and resizing, and ending it when its terminal closes. `Keeper` holds up to a limit of shells, overall and per group, that outlive their attachments, each with recent output to replay, how much of it was taken before, and take-over by its newest attachment, a limit on how long they run with nothing attached to any of them, and each group's recent directories, read at a shell's prompt after Enter and kept only in memory. Knows nothing of jobs, runs, or HTTP. | `session.go` (`Start`, `Session`), `keeper.go` (`Keeper`, `Attachment`) |
| [internal/tableview](../internal/tableview/) | What the Table viewer reads: delimited files split on a chosen separator, JSON Lines files, Markdown and supported source/config document kinds, which of them a file's name says it is (`IsRegistered`), what the start of another file's contents looks like (`Detect`), or a directory's immediate children and explicitly expanded subdirectories as rows or as files grouped by stem, indexed once per version so a page is read from a nearby checkpoint, filtered, sorted, described, and paged, and properties of image, audio, video, and PDF files its cells name. Callers supply a `Target`, the file and the roots it may be read under; every file must be lexically under a root and is opened through `os.Root`, or with symlinks followed when the caller sets `FollowLinks` (the Web UI does, for a request that could use the terminal). Knows nothing of jobs, runs, or HTTP. | `target.go` (`Target`, `RootOf`, `MediaTypes`), `delimited.go`, `jsonl.go`, `table.go` (`Table`), `filter.go`, `describe.go`, `media.go` (`Probe`), `directory.go` (`OpenDirectory`) |
| [internal/fileops](../internal/fileops/) | Changes to files for the terminal's Explorer and the Table viewer: making a folder or an empty file, moving without replacing anything (`renameat2` with `RENAME_NOREPLACE` on Linux) and never across file systems, copying a file or link (never a folder) with a name of its own beside it on request, removing, writing an upload under a temporary name renamed into place (`WriteNew`), writing a folder as a zip while reading it (`WriteZip`), and saving an edited text file over the contents that were read, keeping what was not edited (`ReadEdit`, `SaveEdit`). Every new name is one path element (`CheckName`). Knows nothing of jobs, runs, or HTTP. | `fileops.go` (`CheckName`, `Mkdir`, `CreateFile`, `Move`, `CopyFile`, `CopyName`, `Remove`), `transfer.go` (`WriteNew`, `WriteZip`, `ZipName`), `edit.go` (`ReadEdit`, `SaveEdit`), `rename_linux.go`, `rename_other.go` |
| [internal/web](../internal/web/) | JSON projections of runs, jobs, attempts, timelines, the folded dependency graph, and the graph of the commits runs ran from, for the Web UI. | `loader.go`, `graph.go` (`BuildGraph`), `source_graph.go` (`BuildSourceRepository`) |
| [internal/queueops](../internal/queueops/) | Queue and run-history edits shared by the CLI and Web UI: add, change, remove, copy, and deleting runs or a whole project (`DeleteProject`). Loads and saves the files around `internal/queueedit` through the `internal/project` edit sequence, resolves finished or ended run results when restoring a saved queue, owns `ValidateJobs`, and builds saved-run command snapshots in memory for `projectrun`. | `editor.go` (`Editor`), `change.go`, `copy.go` |
| [internal/queueedit](../internal/queueedit/) | Pure queue edits, such as building a queue from an earlier run (`copy`, `retry`). | `copy.go` |
| [internal/workflow](../internal/workflow/) | Workflow manifests: `export` merge and `import` reconciliation; and workflow definitions, a manifest's jobs with their triggers. | `definition.go`, `manifest.go`, `export.go`, `reconcile.go` |
| [internal/workflowstate](../internal/workflowstate/) | Applies workflow manifests to saved project state: reads saved runs as sources to reconcile a manifest, imports a manifest into the queue under a `project.Guard`, and loads a settled run for export. Shared by `rotari import`, `rotari export`, and the MCP import and export tools. | `import.go` (`Import.Apply`), `sources.go`, `export.go` (`LoadSettledRun`) |
| [internal/runlist](../internal/runlist/) | Runs across state directories for `rotari runs`: which runs are listed, their lifecycle, client status, and order, as recorded values. | `runlist.go` (`Collect`, `Recent`) |
| [internal/joblist](../internal/joblist/) | Recent job attempts across state directories and their projects for `rotari jobs` and the Web UI's Recent jobs page: which attempts are listed, their order, and how their times read; the state groups both choose by (`StateGroup`, `Select`, which leaves `--failed` and the like to `jobfilter.Filter.Selects`); a state directory that cannot be read reported while the rest is listed (`CollectAcross`); and a failed row's cause (`runlineage.Failure`) and follow-up, its job followed through the project's later runs in `runview.RunsByStart` order with `runlineage.Latest` (`AnnotateFailures`). | `joblist.go` (`Collect`), `across.go` (`CollectAcross`, `Select`), `failure.go` (`AnnotateFailures`) |
| [internal/usage](../internal/usage/) | Shared attempt measurements for run pages and `show --json`, plus attempt-history reporting for `rotari usage` and the Web UI's Usage page: grouping by job tags or built-in fields, wall, CPU core-hours, and GPU hours split by outcome, explicit unknown resource counts, per-attempt lists, and successful-duration estimates shared with run previews and the Web UI's queue. A `Scan` of a window's attempts can be grouped again without reading runs. | `measure.go` (`MeasureAttempt`, `SumMeasurements`), `usage.go` (`Collect`, `ScanAttempts`, `Scan.Report`), `estimate.go` (`LoadHistory`, `EstimateJobs`, `EstimateScripts`, `EstimateTotal`) |
| [internal/report](../internal/report/) | The redacted evidence report for AI-assisted diagnosis, shared by `show --report` and the Web UI. Reads jobs through `internal/web`'s projection. | `report.go` (`Build`) |
| [internal/bugreport](../internal/bugreport/) | `rotari bug-report`: collects the executable identity, host, basedir filesystem and clock, registered basedirs, Web events, configuration, `server.log`, and a run's state files, the end of its `coordinator.log`, job output, and scheduler queries (`executor.ProbeSchedulerJob`) into a Markdown summary or a `.tar.gz` bundle. Secrets are always removed; paths and hostnames unless asked not to. `info` and `check` results come from `cmd/rotari` as files. | `bugreport.go` (`Collect`), `environment.go`, `run.go`, `redact.go`, `tar.go` (`WriteTarGz`) |
| [internal/mcp](../internal/mcp/) | MCP tools that `rotari mcp` (`cmd/rotari/mcp.go`) serves. The `agent` profile provides read-only project/run inspection, redacted export, previewed revision-guarded writes, job control, reset, continuation and unlock through shared packages. The separate `cli` profile maps typed tools to the installed CLI subprocess, building each argv (with a subcommand, for `notes` and `stickies`) against the CLI's command definitions (passed in by `cmd/rotari` as `Options.CLICommand`, since `internal/mcp` does not import it) and bounding its output without reproducing CLI rules. The `change` tool exposes only one-job, revision-guarded queue edits and formats its response without environment values. | `server.go` (`NewServer`), `cli.go` (`NewCLIServer`), `cliargs.go` (argv builder), `tools.go`, `wait.go`, `export.go`, `write.go`, `control.go`, `reset.go`, `continuation.go`, `unlock.go`, `session_notices.go` (a warning given once per MCP session, MCP-20) |
| [internal/mcptransport](../internal/mcptransport/) | Resident MCP transport: a single-user Unix socket listener with endpoint lease and record, peer UID checks, independent concurrent sessions, shutdown cleanup, and a stdio bridge that can reach a local socket or a listener over SSH. It owns transport only; MCP tools remain in `internal/mcp`. | `endpoint.go` (`Listen`), `serve.go` (`Listener.Serve`), `connect.go` (`Connect`, `Relay`), `call.go` (`Dial`) |
| [internal/runlineage](../internal/runlineage/) | Comparison and summaries of loaded runs for `lineage`, including whether each repository's code changed between two runs, the grouping of a run's failures by cause that `show`, `lineage`, and the Web UI share, and the per-node failure counts that `lineage` and the Web UI share. | `runlineage.go`, `failures.go` (`FailureGroups`), `nodes.go` (`NodeFailures`), `probe_target.go` (`ProbeTarget`: what a probe of a host checks, with what `hostprobe.StillUnmet` says earlier probes missed), `sources.go` (`CompareSources`) |
| [internal/jobfilter](../internal/jobfilter/) | The conditions of the `--filter-*` options that narrow a job selection, evaluated without file access; callers supply what a condition needs about each job, and an error when they cannot read it. | `filter.go` (`Filter`, `Selects`) |
| [internal/artifact](../internal/artifact/) | Artifact candidate discovery: the one classifier that decides whether a command argument, environment value, or configuration string is a file or directory reference, with the accepting rule and provenance, the structural YAML/JSON/TOML walk of referenced configuration files, static inspection of shell code with `mvdan.cc/sh`, and lexical inspection of Python files. Reads no files; callers supply the job definition and a `SourceReader`. | `classify.go` (`Classify`), `command.go`, `discover.go` (`FromJob`), `config.go` (`Discover`, `CodeFiles`, `ConfigReader`), `shell.go`, `python.go` |
| [internal/artifactsource](../internal/artifactsource/) | The only file access of artifact discovery: reads a referenced configuration file if it is a regular file within the size limit, without blocking on FIFOs or devices, and caches each configuration file's parse and each script's contents per version for one run. | `read.go` (`Read`), `cache.go` (`Cache`) |
| [internal/sourcerev](../internal/sourcerev/) | Reads the git or jj revision of the repository holding a directory, for the run's `sources.json` and each attempt's `source.json`; `Recent` shares one read of a repository among attempts submitted within a second of its end, or within the time it took if longer, and since the last attempt ended. A jj working copy is snapshotted first, so its commit ID covers uncommitted edits. Also reports which given files that revision would not hold (`CheckFiles`: untracked, ignored, or modified in git; outside the jj snapshot). `ReadHistory` reads the commits that connect recorded ones, and `ReadPublished` finds which of them a remote has and where its website shows them; `ReadCommit` reads what one commit changed, within limits; all without a snapshot, any write, or the network. Holds no run rules: `projectrun` chooses the directories and files. | `sourcerev.go` (`Read`, `ReadAll`, `CheckFiles`), `recent.go` (`Recent`), `history.go` (`ReadHistory`), `published.go` (`ReadPublished`), `show.go` (`ReadCommit`) |
| [internal/hostreport](../internal/hostreport/) | What `rotari host-report` gathers: every executed attempt of the runs in a window, across state directories and projects, counted on its single host by outcome and failure cause (`runlineage.Failure`), the runs where `runlineage.NodeFailures` flagged the host, and the node facts of its newest `rotari probe` report (allocation facts and shared file systems left out; `jobstatus.FewestGPUsSeen` counts attempts that saw fewer GPUs than allocated). Reads attempts through `runview.LoadRun` and `jobstatus.ListAttempts`; knows nothing of the CLI or HTTP. | `collect.go` (`Collect`), `report.go` (`Build`, `Report`), `probe_target.go` (which run a host's probe is made for), `gather.go` (`Gather`, `Output`: the `--json` output and `/api/hosts` answer, shared with MCP) |
| [internal/autocontinue](../internal/autocontinue/) | Continuing interrupted runs that nobody asked to continue one by one: the pass of `rotari continue --all` over a host's state directories, each run decided by `projectrun.AssessUnattended`, and the clusters of `clusters.toml` on which `rotari web --allow-exec` runs that pass over ssh, a kind of `internal/periodic` with its records and lock. | `pass.go` (`Pass`, `Report`), `clusters.go` (`Parse`, `SaveSpecs`), `kind.go` (`Kind`) |
| [internal/periodic](../internal/periodic/) | Periodic work of any kind: when a task's next round is due, by interval or time of day, from what is recorded of its last, the retry after an error, and the loop over the kinds and their scopes, with each scope's problem and when it last looked. What a round does, its settings, records, and lock belong to each `Kind`. | `periodic.go` (`Record`, `Kind`, `Scheduler`), `when.go` (`When`) |
| [internal/probehosts](../internal/probehosts/) | What `rotari probe-hosts` submits: it plans one `rotari probe` job per usable host (from `--hosts` or a partition's nodes, skipping down or drained ones), pinned to the host with a Slurm time limit and a `--deadline` that removes it if not started within the pending limit, writes the project's shared concurrency limit to its own `config.toml`, and adds and runs the jobs through `rotari add` and `rotari run` in the `probe-hosts` project under a lease. It also owns `probe-hosts.toml`, the schedules `rotari web --allow-exec` submits (parsing, the owner and mode check, the template, saving in its layout over a revision), and submits and records their due rounds as a kind of `internal/periodic`. | `probehosts.go` (`Prepare`, `Start`, `EnsureLimit`), `schedule.go` (`Parse`, `Load`, `Save`, `Template`), `scheduler.go` (`Kind`, `Inspect`, `SaveSpecs`) |
| [internal/queueschedule](../internal/queueschedule/) | Queues that `rotari web --allow-exec` runs on a schedule, a kind of `internal/periodic`: the workflow definition of a project (`workflow.yaml`), written from a queue or by hand, its state (`workflow-state.json`), and the round that imports its jobs into that project's queue. | `file.go` (`Spec`), `kind.go` (`Kind`, `Inspect`, `Create`, `Update`, `Delete`, `ToQueue`) |
| [internal/rounds](../internal/rounds/) | Rounds of periodic work that are runs, whatever fills the queue: which are due, decided under a lock, skipping one while the previous is active; submitting through the `rotari` binary into an empty queue, taking the jobs back when the run does not start; and the project's `schedules.json`. | `rounds.go` (`Pass`, `Submission`, `Records`) |
| [internal/schedulefile](../internal/schedulefile/) | What the files of periodic work share: the owner and mode check, durations and times of day, the revision a save names, and the comments a save would drop. | `schedulefile.go` |
| [internal/hostprobe](../internal/hostprobe/) | What `rotari probe` reports and checks: the process's CPUs (affinity and cgroup v1/v2 quota), memory (host total and cgroup limit), NVIDIA GPUs (`nvidia-smi` narrowed by `CUDA_VISIBLE_DEVICES`, device files), and disks (`statfs` and a write check, each under a timeout), and the verdict of each requirement. Its sources are injectable for tests. Knows nothing of jobs, runs, or configuration. | `probe.go` (`Probe`, `Report`), `requirements.go` (`Requirements`, `Verdict`; size and `DIR=SIZE` parsing are `model.ParseSize` and `model.ParseFreeRequirement`, shared with `add --require-free`), `cgroup.go`, `gpus.go`, `disks.go` |
| [internal/diagnose](../internal/diagnose/) | Rule-based failure diagnosis from recorded errors and logs, plus structured Slurm out-of-memory accounting evidence. | `analysis.go`, `job.go` |
| [internal/updatecheck](../internal/updatecheck/) | The Web UI's Check for updates: asks GitHub's latest-release endpoint (or `ROTARI_UPDATE_CHECK_URL`) when called, validates the reply, compares it with the running release version, keeps a successful answer for ten minutes, and shares one request among concurrent checks. Nothing calls it except a click in the page. Also names a release version's GitHub release page (`ReleaseNotesURL`), without the network, for `rotari version` and the Settings menu. Knows nothing of jobs, runs, or the Web UI. | `updatecheck.go` (`Checker`, `Check`, `ReleaseNotesURL`) |
| [internal/archtest](../internal/archtest/) | Tests only: the package boundary rules checked against the import graph. | `boundaries_test.go` |
| [internal/doclinks](../internal/doclinks/) | Tests only: relative links and `#anchor` links in the root Markdown files, `contracts/`, and `docs/`. | `links_test.go` |
| [conformance](../conformance/) | Tests only: contract checks against the built binary and the Web API. The root package imports only the standard library and the harness, `conformance/support`; the harness and the subdirectories may import `internal/` packages to prepare or read state. Document-to-directory mapping is in `layout.json`; tests are being migrated under the matching contract groups. | `harness_test.go`, `contracts_test.go`, `layout.json` |

The interface flag-pair suites are split between
[03-interfaces](../conformance/03-interfaces/),
[pairedits](../conformance/03-interfaces/pairedits/), and
[pairruns](../conformance/03-interfaces/pairruns/),
[pairweb](../conformance/03-interfaces/pairweb/), and
[pairjobcontrol](../conformance/03-interfaces/pairjobcontrol/) to keep each Go
package within the default test timeout. They share the public-binary fixture,
schema sampling, bounded subprocess invocation, and restored state through
[conformance/support/pairs.go](../conformance/support/pairs.go). No pair is
skipped in short or race mode.

Many `internal` functions take callbacks or hook fields
(`projectrun.Runner`, `run.BatchLaneCallbacks`, `run.OriginResults`, `server.Operations`). This is
how `cmd/rotari` supplies file access and output without the internal package
importing it. When a callback's body is long, the logic probably belongs in an
internal package.

### Where does new code go?

- Can it be explained without paths, files, or locks, and does it only define
  or validate rotari concepts? `internal/model`.
- Does it read or write a file or directory layout? `internal/state`.
- Does it decide the next execution step of a run? `internal/run`.
- Does it start, record, or finish a project's run on disk? `internal/projectrun`.
- Does it decide whether a project may be edited, or save an idle edit?
  `internal/project`.
- Does it edit a project's queue or run history on disk for more than one
  interface (CLI, Web, supervisor)? `internal/queueops`, with the pure queue
  transformation in `internal/queueedit`.
- Does it talk to a process or scheduler? `internal/executor`.
- Does it decide what status a job shows? `internal/jobstatus`.
- Does it decide which base directory, project, run, or job a selector
  names? `internal/resolve`.
- Is it a Web handler, the static export, or a Web asset? `internal/webui`.
- Does it start or stop a command the user registered for artifacts?
  `internal/launcher`.
- Does it read, filter, or page what the Table viewer shows?
  `internal/tableview`; its page and API are `internal/webui`
  (`table_view.go`, and `table_view_static.go` for a static snapshot).
- Is it flag parsing, message wording, or colors? `cmd/rotari`.

## Files in cmd/rotari

Configuration loading in `config.go` stages global/workspace → basedir selection
→ basedir config → project selection → project config. `config_selectors.go`
retains location provenance when file defaults meet registry selectors.
`init_workspace.go` writes cwd defaults after creating their basedir through
`basedirregistry.Registry.Create`. The run client passes captured
file values through `server.Request.FileConfig` to `projectrun.Start`, so
`Begin` writes the merged snapshot without reopening ordinary source files.
Notification discovery/snapshots stay independent. Web options capture the
startup workspace directory; current views select validated real sources and
run views read saved snapshots.

`cmd/rotari` is the largest package. Each command has a `cmdXxx` function,
dispatched from `run` in [main.go](../cmd/rotari/main.go).

| Role | Files |
| --- | --- |
| Entry and dispatch | `main.go` |
| Flag metadata, help, config defaults, completion | `cli_spec.go`, `config.go`, `completion.go`, `schema.go`, `guide.go`, `environment.go` |
| Queue editing (flags and output; `add`, `change`, `copy`, `remove`, and `delete` call `internal/queueops`) | `add.go`, `change.go`, `copy.go`, `remove.go`, `reset.go`, `delete.go`, `gc.go`, `unlock.go` |
| Starting a run (client side; the supervisor side is `internal/supervisor`), and the run level of the concurrency limits (`[concurrency.run]` and its run options, also for MCP agent-profile runs) | `run_command.go`, `job_executor.go`, `run_limits.go` |
| Default run registry wiring (`registerRun`, `resolveRunLocation`) | `run_registry.go` |
| Wiring the run lifecycle (`projectRunner`) and its failure diagnosis | `project_run.go`, `diagnosis.go` |
| Supervisor process wiring and its server registry | `server.go`, `registry.go` |
| Read-only context, configuration, supervisor, and run overview (`info`) | [info.go](../cmd/rotari/info.go) |
| Bug report options, run selection, and the `info` and `check` facts it passes to `internal/bugreport` | [bug_report.go](../cmd/rotari/bug_report.go) |
| `basedirs` (`list`, `create`), `projects`, and `runs` command flags and dispatch; `basedirs create` output in [basedirs.go](../cmd/rotari/basedirs.go), and the Web UI's `/api/create-basedir` in [internal/webui/create_basedir.go](../internal/webui/create_basedir.go) | [lists.go](../cmd/rotari/lists.go) |
| Read-only inventory of every run in the current basedir; shared JSON projection of run state and attempt identity for CLI clients | [status.go](../cmd/rotari/status.go), [machine_json.go](../cmd/rotari/machine_json.go) |
| `notes` and `stickies` commands: their subcommands (`list`, `show`, `add`, `update`, `append`, `remove`), options, `--page` lookup, and output are shared in `page_notes.go`, over `internal/notes` and `internal/stickies`. The Web UI serves them as `/api/notes` ([internal/webui/notes.go](../internal/webui/notes.go)), opens notes' documents at `/note/` ([internal/webui/note_documents.go](../internal/webui/note_documents.go)), whose files under `/_note_files/TICKET/` need no session, starts their apps there through `internal/launcher` (`/api/note-app`, [internal/webui/note_apps.go](../internal/webui/note_apps.go)), and `/api/stickies` ([internal/webui/stickies.go](../internal/webui/stickies.go)), which can list the stickies of every basedir | [page_notes.go](../cmd/rotari/page_notes.go), [notes.go](../cmd/rotari/notes.go), [stickies.go](../cmd/rotari/stickies.go) |
| `notifications` command: run notifications and explicit sticky messages rendered by `notificationlog.Entries`, as the Web inbox renders them | [notifications.go](../cmd/rotari/notifications.go) |
| Project discovery and list rendering (`showProjectsForBaseDirs`) | [projects.go](../cmd/rotari/projects.go) |
| Registered basedir list rendering | [basedirs.go](../cmd/rotari/basedirs.go) |
| Job control | `job_control.go`, `wait.go` |
| Reading results | `show.go`, `show_artifacts.go`, `jobs.go`, `diff.go`, `check.go` |
| Workflow manifests | `export.go`, `import.go`, `workflow_source.go` |
| `web` command and the Web UI's CLI metadata (`webOptions`) | `web.go` |
| `web --allow-exec` (launcher file, manager, token, allowed hosts) and `config --launchers` | `web_launch.go` |
| `tableview` command (the Table viewer for one path) | `tableview.go` |
| Notifications and terminal output | `coordinator_stop.go`, `color.go`, `terminal*.go` |
| Failures by cause and by node, the completion message that `run` and `wait` print (`formatRunCompletion`), and the location options of printed next-step commands (`hintLocation`) | `failure_groups.go`, `run_completion.go`, `hint_location.go` |

## Walkthroughs

### `rotari add`

1. `cmdAdd` ([add.go](../cmd/rotari/add.go)) parses flags into
   `model.QueuedCommand` values.
2. `queueops.Editor.Add` ([internal/queueops/add.go](../internal/queueops/add.go))
   resolves `state.ProjectPaths` and calls `project.EditQueue` ([internal/project/edit.go](../internal/project/edit.go)),
   which takes the state lock, checks the project is idle, loads
   `queue.json`, runs the callback that appends the new commands, and writes
   `meta.json` and then `queue.json`.

`change`, `copy`, and `remove` follow the same path through their
`queueops.Editor` methods, and `import` through its own callback; `delete`
uses `project.Edit` for the lock and idle check alone, and `delete --project`
(`Editor.DeleteProject`) moves the project directory out of `projects/` under
the lock and removes it after. `copy --to-project`
(`Editor.CopyTo`) reads the run from the source project and edits, or
creates, the destination's queue under the destination's lock only. The Web
UI and the supervisor call the same `queueops.Editor` methods.

No supervisor is involved.

### `rotari run`

Client side, in [run_command.go](../cmd/rotari/run_command.go):

1. `cmdRun` resolves the target project and source-selection options.
   `projectrun.PlanRun` builds the fixed snapshot under the state lock:
   an explicit saved source bypasses the queue, while default source fallback
   for filtered run/retry uses the newest-started settled run. With
   `--to-project`, the request names the destination project and carries the
   source project in `SourceProject`; planning (`projectrun.PlanRun`) builds
   the snapshot from the source run with the selection already applied.
   For previews and starts, [rerun warnings](../internal/projectrun/rerun_warnings.go)
   compare selected job origins with the execution lists in active and
   interrupted siblings' accepted plans. `jobstatus.Job.Final` excludes jobs
   already settled, and in an interrupted run `Attempt.Undispatched` excludes
   jobs never dispatched.
2. `startSupervisor` starts a new supervisor for this run as a child process,
   so it inherits the command's working directory and environment, and waits
   for its ready message on the inherited pipes. Each instance has its own
   lease; active siblings do not prevent startup.
3. Before a synchronous request it reserves a client session. It sends
  `server.Request{Op: OpRun}`; the server accepts once the run is committed
  and returns the run ID and unresolved sibling IDs. The CLI warns on stderr
  at acceptance, including in quiet mode. It then closes the startup pipe and enters the same
  file-backed follower as `wait`. The async path reads its single start
  response and returns without attaching.

Supervisor side:

1. `server.Server.Handle` ([internal/server/serve.go](../internal/server/serve.go))
   dispatches `OpRun` to `supervisor.Operations.Run` (sync) or `StartRun`
   (async) in [internal/supervisor/run.go](../internal/supervisor/run.go);
   [server.go](../cmd/rotari/server.go) only builds the `Operations`.
2. `Run` / `StartRun` share `prepareRun`: take the
   state lock, validate/migrate the project and source, and plan the run. Then
   `projectrun.Runner.Begin`
   ([internal/projectrun/lifecycle.go](../internal/projectrun/lifecycle.go))
   writes `context.json`, the queue as `runs/<run-id>/commands.json`, and the
   accepted plan as `accepted_plan.json` (`projectrun/accepted.go`), takes
   run ownership at `run-locks/<run-id>`, registers the run, adds its lifecycle
   to `meta.json`'s `runs` map, and records the latest-started ID. It consumes
   the queue only when the queue was the source, keeping its defaults.
3. `Runner.Run` then executes the run in the supervisor. Both sync and async
  runs journal progress; a supervisor monitor checks bound client sessions
  and applies same-host disconnect cancellation when configured. Sync `Run`
  returns after execution while its startup response has already been sent;
  async `StartRun` answers once and continues in a goroutine. The supervisor
  stops once the run ends.

Execution, in `Runner.Execute`
([internal/projectrun/execute.go](../internal/projectrun/execute.go)):

1. Read the run's `accepted_plan.json`: the queue `PlanRun` accepted, with
   fingerprint matches applied, and its selection (`Runner.PlanSelection` →
   `run.PlanRerun`, run once, before acceptance): which jobs execute and
   which results are carried from an earlier run. Nothing is planned again;
   a run without the file fails. Convert the queue to `model.JobSpec`s and
   validate IDs and dependencies.
2. Resolve working directories from `context.json` and add each executed
   job's declared-output directories to its watches.
3. Rewrite `runs/<run-id>/commands.json` with fingerprint matches and carried
   origins.
4. `run.NewDispatcher` builds one lane per executor with its own concurrency.
   A run with a `total` or `tag.KEY` limit, or with shared limits that
   `projectrun.PlanRun` read through `limits.Load` and recorded in the run's
   context, also gets a limiter (`internal/run/limits.go`, over a
   `limits.Gate` for the shared levels) that each lane asks before it starts
   a job, skipping jobs a full limit holds.
   `run.ExecuteJobs` ([internal/run/engine.go](../internal/run/engine.go)) is
   the loop: start jobs whose dependencies are satisfied, collect results,
   retry, and stop if this run is being cancelled.
5. Each lane calls the executor's `Submit` and `Wait`
   ([internal/executor/contracts.go](../internal/executor/contracts.go)).
   The executor writes attempt files under
   `runs/<run-id>/<job-id>/attempts/<attempt-id>/`. The run discovers each
   attempt's artifact candidates (`internal/artifact`) when it assigns the
   attempt ID and writes them to the attempt's `artifacts.json` once the
   attempt has been submitted (`artifactRecorder` in
   [internal/projectrun/artifacts.go](../internal/projectrun/artifacts.go)).
6. `run.BuildRunSummary` builds the summary, with diagnoses attached, and it
   is written to `summary.json`.

Finish, in `Runner.Finish`:

1. Record the final load in `context.json`.
2. `Finalize` finalizes `meta.json`
   (`state.FinalizeRun`) after checking that the run lock is still this run's,
   then reports the finished run to the notification hook, which flushes any
   pending job events with it: the batch is appended to the master
   directory's notification record and, when configured, sent to the
   Webhook.
3. Remove the run lock.

A smoke run (`run --smoke`, MCP `smoke`) is a run of project `P.smoke`
whose `server.Request.Smoke` (`smoke.Request`: the source project, the
`[smoke]` settings with the flags applied, and `ThenRun`) names `P`. The
client creates `P.smoke` and starts its supervisor. There, `prepareRun`
calls `planSmoke` ([internal/supervisor/smoke.go](../internal/supervisor/smoke.go)),
which plans `P`'s run under `P`'s state lock with `smoke.Plan` and copies
the jobs it would execute with `smoke.BuildQueue`; `planProjectRun` then
takes that trial queue, under `P.smoke`'s lock, as the run's snapshot, so
neither project's queue is consumed and the two locks are never nested.
`writeSmokeRecord` writes the run's `smoke.json`, and the run's `--watch-dir`
listings go to the separate `written/smoke` index. The runner's
`ExecutionEnded` hook calls `judgeSmoke` before `Finish`: `smoke.Evaluate`
judges each job and, when all passed and `ThenRun` is set, `startThenRun`
asks `Operations.StartThenRun` (built in
[server.go](../cmd/rotari/server.go)) to start `P`'s real run in its own
supervisor, pinned to the planned revision. The client prints the verdicts
(`formatSmokeResult` in [smoke.go](../cmd/rotari/smoke.go)) and follows the
real run with `followThenRun`.

### `rotari show` and the Web UI

1. `cmdShow` ([show.go](../cmd/rotari/show.go)) or a Web handler
   ([internal/webui](../internal/webui/webui.go)) resolves the
   run and job directories through `internal/state`.
2. Each job's outcome comes from `internal/jobstatus` (`ReadJob`,
   `ResolveAttempt`, `Timestamps`), which falls back from the attempt's
   `status` file to its wrapper `status.json`, scheduler status, and recorded
   run result. Before the run summary exists, `Job.DetailResult` also reads
   the latest failed attempt's saved diagnosis from `final_result.json`; it
   is the only diagnosis rule, which `runview.LoadRun` (lineage, MCP
   lineage, failure groups) uses too. `Job.Outcome` is the resolved outcome
   `show -j` prints as `Status:`, so a renderer never switches on the result
   source, and `Job.Final` is whether no retry follows, for the Web API,
   failure groups, and dependency wait reasons.
3. The CLI passes concurrency option sources to the supervisor. At admission
   it saves the executor limits from `RunSettingsMap.LaneLimit` (also used by
   the dispatcher) and array limits in `context.json`. `status` and `show`
   use `runview.WaitSnapshot` to explain waits from the active run's recorded
   job states, without querying schedulers or reloading launch settings.
4. The CLI formats text; `internal/web` ([loader.go](../internal/web/loader.go))
   builds JSON for the browser.

Never read status files directly in a renderer; go through `jobstatus` so the
CLI and Web UI agree.

### `rotari cancel`

1. `cmdCancel` ([job_control.go](../cmd/rotari/job_control.go)) resolves the
   project, the run `-r/--run-id`, a bare run ID or an attempt ID names, and the job IDs with
   `resolve.JobSelection`, and calls `jobcontrol.Controller.Cancel` in its own
   process.
2. `jobcontrol.Controller.Cancel`
   ([internal/jobcontrol/jobcontrol.go](../internal/jobcontrol/jobcontrol.go)),
   which finds the running run through its run lock, rejects a named run that
   is not the active one, expands array job IDs to tasks, marks `meta.json` as
   `cancelling` for a whole-run cancel, and calls the executor's `Cancel` for
   each running job. For a job not submitted yet it writes a `cancelled`
   marker, then checks again whether the run has submitted it meanwhile.
3. The run loop sees the cancelled results and the `cancelling` phase, and
   stops starting or retrying jobs. Once it has submitted a job, the
   dispatcher (`Dispatcher.afterSubmit`) cancels it if the phase or a marker
   shows that a cancel reached it during submission.
4. With `--wait`, `Cancel` polls until the run lock is released, or for a job
   selection until each selected job has stopped
   (`Controller.finishJobCancelMessage`).

### `rotari mcp`

`rotari mcp` ([mcp.go](../cmd/rotari/mcp.go)) serves either the `agent` MCP
profile over stdio (the default) or the separate `cli` profile over stdio or
a resident Unix socket. `--listen` serves multiple sessions; `--connect`
bridges stdio to the endpoint record or an explicit local/SSH endpoint.
`--call` and `--list-tools` ([mcp_call.go](../cmd/rotari/mcp_call.go)) run
an in-process MCP client over the same bridge (`mcptransport.Dial`) for one
request, mapping the tool's `exit_code` to the process exit status. The
listener defaults to `cli` tools, while `--tools agent` keeps the existing
agent-facing interface. Before serving either profile, the process pins the
master directory and drops inherited command defaults. Agent preview and
start resolve execution options from each call's config layers using the
same [option bindings](../cmd/rotari/run_options.go) as the CLI, without
changing CLI globals. The preview revision guards the effective settings.
A `cli` tool runs a rotari subprocess in the supplied absolute `cwd`,
setting the internal MCP run origin. Both launch paths resolve
[`[environment]`](../internal/config/environment.go) from the merged file
config before starting a supervisor (MCP defaults to `NONE`, CLI to `ALL`).
The supervisor records provenance and names in `context.json` and reads
passed values from its own environment. `run.PrepareJobEnvironments` merges
these defaults below each job's explicit variables, after fingerprint
matching, using the same explicit-variable path for all executors. `run`,
`retry` and `continue` use the CLI's asynchronous path, so the accepted coordinator starts
on the listener host and is independent of the client job and session. A
service manager may still stop its entire process cgroup, including those
coordinators. Socket permissions and peer UID checks restrict connections to
the owning user; no application-level authentication is provided.

The user guide is
[docs/MCP.md](MCP.md), the rules are MCP-1 to MCP-7 in
[contracts/03-server-and-command-interfaces.md](../contracts/03-server-and-command-interfaces.md),
and the listener/CLI-profile contracts are MCP-8 to MCP-14. The original
agent-profile design is in the
[agent interface plan](../development/2026-10-02-mcp-agent-interface/plan.md).

- **A presentation layer.** Each tool calls the functions the CLI uses:
  - `runview` and `runlineage` for summaries and comparisons;
  - `workflowstate` for import and export;
  - `projectrun` to plan a run;
  - `jobcontrol` for cancel, suspend, and resume;
  - `project.Reset` for reset.

  `internal/mcp` adds no selection, status, or grouping rule of its own, so a
  fix in a shared package reaches the CLI, the Web UI, and MCP together.
  What only the binary can do comes in as `mcp.Options`: starting a
  supervisor (`startRunForMCP`), new job IDs, invoking the CLI, and the
  CLI's command definitions (`mcpCLICommand`). `internal/mcp` does not
  import `cmd/rotari`.
- **Add tools for demonstrated MCP-only gaps.** Do not expose CLI commands
  or flags through MCP just for parity. Add a task-shaped tool when an
  MCP-only agent trial shows that an existing workflow cannot be completed,
  or takes disproportionate calls or output; otherwise, do not expand the
  MCP surface. Record the trial outcome and update the plan's shared behavior
  map when adding a capability.
- **Located through the master directory.** A run is found by its ID in the
  run registry (`resolve.RegisteredRun`). A project is found by
  `basedir_ref`, a hash from the basedir registry, and its name. No tool
  takes or returns a path. Every tool is added through `addTool`, which
  replaces registered directories in error messages with `BASEDIR`.
- **Preview, then apply at a revision.** Each tool that changes a project
  comes as a read-only preview and a write:
  - an edit's preview returns `project.Revision`, a hash of `queue.json`
    and `meta.json`; the write requires that revision and applies through
    the same `project.Guard` as the CLI's `--dry-run` / `--if-revision`, so
    it fails without effect if anything wrote the project in between;
  - a run preview returns `projectrun.RunRevision.Plan`: the queue revision
    (`project.QueueRevision`, `queue.json` alone) and the plan's hash, so
    another run of the project starting or ending leaves it valid.

  Job control guards by run ID instead, because a running run's state
  changes continuously: it acts only while that run is the active one. The
  MCP client's per-tool permission is the approval. Previews are annotated
  read-only, and `rotari_cancel` and `rotari_reset` destructive.
- **Starting and following a run.** `rotari_start_run` copies from the last
  run under the guard when `projectrun.RunSource` says to, then sends an
  async run request whose `IfRevision` the supervisor checks again before
  `Begin`. The supervisor records the accepted revision and request
  fingerprint, so the same async request returns its existing run ID if
  repeated, even after the run finishes; a new preview is a distinct request.
  It returns the run ID. `rotari_wait_run` and `rotari_run_summary`
  read the run's state through `project.RunPhaseOf`, which `rotari wait`
  also uses.
- **Bounded, redacted output.** Evidence lines and the export view are
  redacted by pattern, and the full manifest stays with `rotari export`.
  Summaries list 10 jobs per failure group, and comparisons list 20 changed
  jobs, unless `all_jobs` is set; the rest are counted.

## Naming pitfalls

- **Project vs. queue.** A project owns one queue, and much of the code still
  uses `queue` or `QueueName` for the project name
  (`server.Request.QueueName`, `queueName` variables). They mean the project.
- **Server vs. supervisor.** The background coordinating process is called the
  supervisor in documentation, and `server` in code (`internal/server`,
  `rotari server`). The HTTP process is the Web server.
- **Import aliases.** `cmd/rotari` imports `internal/run` as `runcontract` and
  `internal/server` as `serverinternal`, because `run` and `server` are
  already function names in `package main`.
- **Job vs. attempt.** A job has a stable ID within a run; each execution of it
  (including retries) is an attempt with its own directory and an `att_` ID.
