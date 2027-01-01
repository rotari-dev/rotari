# Server and command interfaces

This file covers the server control surface, read projections, client lifecycle,
and CLI presentation. Web-specific UI and asset behavior live in
[05-web-assets-and-static-export.md](05-web-assets-and-static-export.md).

Representative implementation and tests:

- [internal/server/serve.go](../internal/server/serve.go),
  [internal/server/client.go](../internal/server/client.go), and
  [internal/server/serve_test.go](../internal/server/serve_test.go) for the
  server lease, the pipe connection to the run client, request dispatch,
  active-run tracking, and the detach and disconnect protocol.
- [cmd/rotari/server.go](../cmd/rotari/server.go) and
  [cmd/rotari/server_test.go](../cmd/rotari/server_test.go) for server
  commands and the `Operations` that perform run work. The request handlers
  live in [internal/supervisor](../internal/supervisor/operations.go) and
  [cmd/rotari/run_command.go](../cmd/rotari/run_command.go). `cancel`,
  `suspend`, and `resume` do not use the server: the CLI
  ([cmd/rotari/job_control.go](../cmd/rotari/job_control.go)) and the Web UI
  call [internal/jobcontrol](../internal/jobcontrol/jobcontrol.go) in their
  own process.
- [cmd/rotari/show.go](../cmd/rotari/show.go) and
  [cmd/rotari/show_test.go](../cmd/rotari/show_test.go) for CLI projections.
- [cmd/rotari/wait.go](../cmd/rotari/wait.go) and
  [cmd/rotari/wait_test.go](../cmd/rotari/wait_test.go) for wait output and
  run selection.

## Server and read projections

- A server (the supervisor) serves one run of one project. `run` and `retry`
  start a new one for every run, as a child process that inherits their
  working directory and environment (RUN-3 in
  [02-run-lifecycle-and-execution.md](02-run-lifecycle-and-execution.md#run-lifecycle)),
  and never reuse a running one. A supervisor rejects a second run request,
  but independent supervisors in the same project are allowed. It stops when its run ends, when its client
  leaves without a run request, or after a minute without one. Its lease
  (`server.lock`) and PID file (`server.pid`) live in
  `projects/<project>/supervisors/<instance-id>/`. The candidate instance ID
  becomes the accepted run ID; pending instances are not run history. Durable
  behavior belongs in files, not memory. Covered by
  [internal/server/serve_test.go](../internal/server/serve_test.go) and
  [internal/server/client_test.go](../internal/server/client_test.go).
- The run client and its supervisor talk over two pipes the supervisor
  inherits as descriptors 3 and 4, not over a socket, so `run` needs no Unix
  socket and works in sandboxes that block them, whatever the length of the
  base directory. Only that client can reach the supervisor. The supervisor
  marks the descriptors close-on-exec, so jobs do not hold them, and its
  first message says whether it took the lease. Covered by
  [internal/server/client_test.go](../internal/server/client_test.go).
- A supervisor is running while its lease is locked. `server status`, `show`,
  and `server list` check the lock and read the PID file without contacting
  the supervisor; the check never creates the lease file, and a starting
  supervisor retries the lease briefly so a check does not make it fail.
  A supervisor removes its PID file once its jobs have ended, so `show`
  reports a supervisor without one as starting or finishing; a starting
  supervisor using that same lease directory waits for it (COORD-7 in
  [04-coordination-and-safety.md](04-coordination-and-safety.md)).
  `server status` and `server shutdown` act on every supervisor instance of every
  project in the base directory that has one, and report `server is not
  running` when none does. `server shutdown` sends it `SIGTERM` and waits for
  the lease to be released; a supervisor without a PID record is waited for
  until it writes one or exits. Shutting a supervisor down leaves its run
  interrupted with its jobs still running; `cancel` is how to stop a run.
  `server list` shows the supervisors registered in the master directory,
  keyed by project and instance ID. Cleanup unregisters only its own instance.
- **CLI-57** When a project's supervisors cannot be read, `server status`
  and `server shutdown` name that project in an error, still list or stop
  the other projects' supervisors, and exit non-zero. `info` likewise names
  a project whose supervisors or runs cannot be read, in an error and under
  `unreadable_projects` in its JSON, reports the other projects, and exits
  non-zero. Implemented by `runningSupervisors` in
  [cmd/rotari/server.go](../cmd/rotari/server.go) and `buildInfoReport` in
  [cmd/rotari/info.go](../cmd/rotari/info.go);
  covered by `TestServerCommandsActOnOtherProjectsWhenOneCannotBeRead` in
  [conformance/03-interfaces](../conformance/03-interfaces/).
- **CLI-58** An incomplete run (one with neither a summary nor a lock, such
  as a run `unlock` released) says what it left. `runs` shows `incomplete
  (released, N of M jobs unfinished)`, or `incomplete (released, retried by
  RUN)` once a later run of the project took jobs from it (a command whose
  `origin.run_id` names it); a run without a release record shows `no
  summary` in place of `released`. `runs --json` and the Web run JSON carry
  `released` (`released_at`, `assume_stopped`, `counts` from the shared
  status chain, `retried_by`), and the Web run JSON also `released_label`.
  Its STARTED comes from its run ID. The lifecycle value and its filter stay
  `incomplete`. Implemented by `runview.LoadReleased` in
  [internal/runview/released.go](../internal/runview/released.go); covered
  by `TestRunsSaysWhatAReleasedRunLeft` in
  [conformance/03-interfaces/released_run_test.go](../conformance/03-interfaces/released_run_test.go).
- A detached server discards its output until it accepts a run (RUN-53), so
  `runServer` writes a `start failed`
  event to `server.log` when it cannot start for any reason other than
  another server holding the lease, and sends the reason to its client;
  `server.Start` reports it with the log's path, as it does when the server
  exits or does not become ready.
- Every supervisor of a base directory writes lifecycle, request, and error
  events, each prefixed with its project, to `<basedir>/server.log`. Before an
  event would make the regular file exceed 1 MiB, it is truncated and the new
  event is written. A run's own warnings go to its progress journal, not to
  `server.log`, which gets one line with their count when the run ends, or
  the warnings themselves when the run has no journal; a panic while a run
  executes, in the run's goroutine or in one of its dispatcher goroutines (a
  lane's submission, a native array's submission, or the wait for a
  submitted job), is written there with the run ID and its stack before it
  ends the supervisor (RUN-36; `TestDispatcherGoroutinePanicsReachTheRun`).
- The optional Python interface invokes the installed CLI with `subprocess` and
  must not implement queue or execution semantics itself.
- `wait --json` emits one versioned run result per selected run, using NDJSON
  for multiple runs, including a project's active-run snapshot.
- **CLI-34** `add --json` reports the allocated job ID(s) and original argv;
  `run --async --json` reports the accepted run ID without waiting for a
  scheduler allocation. `run`, `wait`, `show`, `lineage`, and `status` JSON
  results include `schema_version: 1` (per row in the existing lineage
  array). A project `show` with open runs versions both its envelope and each
  run row. Async receipts and `status` use each run's own start time and
  lifecycle, including when several runs are active. Machine state is
  `queued`, `running`, `succeeded`, `failed`,
  `cancelled`, `interrupted`, or `unknown`, and a run's machine state is the
  same in `run`, `wait`, `show`, `lineage`, and `status`: a run whose
  coordinator stopped before it finished is `interrupted`, with
  `interruption` in `status` (not assessing executions) and `show`; a smoke
  run whose checks failed is `failed`; a run that finishes while it is read
  reads as running or finished, never `unknown`. When `wait --json` stops at
  `--timeout`, its object keeps the run's state and adds `timed_out: true`,
  with `cli_exit_code` 4. A missing native ID is null, not an invented
  allocation. Slurm `evidence` includes `node_list` and `elapsed_seconds`
  when available from accounting (DUR-10), preserving zero seconds and
  omitting missing fields. The JSON run/wait client exit codes are 0 for success or
  acceptance, 1 for confirmed failure/cancellation, 2 for usage, 3 for
  retryable submission failure, and 4 for an indeterminate outcome.
  Inspection of a known failed run is a successful read. `status` includes
  old runs and does not clean up stale locks. See the [CLI projection](../cmd/rotari/machine_json.go)
  and [binary tests](../conformance/03-interfaces/machine_output_test.go),
  [machine_states_test.go](../conformance/03-interfaces/machine_states_test.go).
- `wait` polls for the run's `summary.json`. While it is missing, `wait` also
  inspects the project state, removing a stale lock
  (SAFE-11); when the run is no longer active (for example, interrupted
  because its supervisor exited), it
  prints how to inspect and recover the run and exits 1 (4 with `--json`) instead of waiting
  forever. A malformed summary is treated as still being written while its
  run is active; if the run has ended without a valid summary, `wait` reports
  that failure. A summary from a newer state version fails with an upgrade
  message. A readable summary is returned only after the project has stopped
  running that run; if the run was interrupted after writing it, `wait` reports
  the interruption rather than treating it as finalized. Removing a stale
  lock does not end the interruption: the metadata still records the run
  until `unlock`.
- Exact-run `show --json` emits one object with the resolved location, available run
  summary, and saved commands. With `--run-id` and `--job-id`, it emits a job
  view with the selected command's expanded jobs, whether each has finished,
  and a resolved result when available, using the same fallback chain as
  human-readable show. Array command IDs include all tasks. See
  [implementation](../cmd/rotari/show_json_job.go) and
  [tests](../cmd/rotari/show_json_job_test.go). JSON modes are additive;
  default CLI output remains human-facing.
- For a concurrent-format project with open runs, project `show --json`
  emits `{base_dir, project_name, runs, next_queue}`. `runs` contains each
  active/interrupted run's existing singular shape without its own
  `next_queue`; the shared queue appears once at the envelope level.
  Legacy and exact-run response shapes remain supported.
 - `show RUN` compares the current queue with that run's saved commands by job
  ID. Its changed count uses the same definition-field comparison as `lineage`,
  including environment, stage, timeout, and retry settings; see
  [`cmd/rotari/show.go`](../cmd/rotari/show.go),
  [`internal/runlineage/runlineage.go`](../internal/runlineage/runlineage.go), and
  [`cmd/rotari/main_test.go`](../cmd/rotari/main_test.go).

## Client connection lifecycle

The startup pipe carries the run request and one acceptance or rejection. For
a synchronous `run` / `retry`, acceptance includes the committed run ID and
transfers client-liveness responsibility to the per-client attachment session;
the pipe is then closed normally. The pipe does not carry steady-state
progress or controls. `run --async` returns after the same startup acceptance
without creating an attached session. `wait` resolves an existing run and
joins the same follower/session lifecycle without starting or re-executing it.

Each attached client has an independent session record and process-held lock
under the project's `.rotari-attachments/` directory. Current attachment is
derived from live sessions, not a mutable count or a single boolean in
the run's ownership lock; legacy locks without the session marker retain their historical
fallback. The supervisor treats a session as live while its lock is held,
including while its process is suspended. After a same-host process dies, the
released lock and recorded process-start identity distinguish death from PID
reuse. A remote host cannot be verified locally and is treated as unknown/live,
not proved dead. The supervisor checks for stale sessions while the run is
executing; the detection interval is 100 ms plus filesystem and cancellation
latency. If liveness cannot be read or verified, it does not infer a
disconnect. Thus `--disconnect-action cancel` detects same-host `SIGKILL`, but
does not promise to detect a lost remote client.

- Ctrl-C requests cancellation of the fixed run ID (all selected active run
  IDs for multi-run `wait`) and exits with status 130. It is independent of
  the unexpected-disconnect policy; execution finalizes after jobs stop.
- Ctrl-D releases only the caller's session and leaves execution uncancelled.
  Other live clients remain attached. A sync `run` returns to the background;
  `wait` merely stops following.
- Unexpected disconnect defaults to detach. `--disconnect-action cancel` or
  `ROTARI_DISCONNECT_ACTION=cancel` asks the supervisor to cancel after it
  proves a local client session dead; explicit CLI options take precedence.
- Ctrl-Z suspends the client while its process-held lock remains held, so it
  is not mistaken for a disconnect. If it is later terminated, the selected
  disconnect policy applies.
- An async run has no attached client until a later client enters via `wait`.
  Web and MCP reads are not attachments. Completed runs use the saved summary
  and do not create a live session. Supervisor death still means interruption,
  not successful completion.
- The startup request reserves the initiating session before launch and binds
  it to the run ID before acceptance. If the acknowledgement is lost after
  binding, the client does not retry; its released lock leaves a record the
  supervisor can inspect and apply the configured policy to.

## CLI presentation

- **CLI-21** `info` reports the resolved master directory, base directory,
  selected project (marking it when not yet created) or available choices,
  visible config files, supervisors, run locks, and active or
  interrupted runs. Execution evidence uses the shared SAFE-16 assessment
  for local and scheduler attempts, including terminal outcomes, earlier
  attempts and carried origins. JSON exposes `execution_assessment` counts
  and per-unit evidence; text prints counts and reasons separately from
  recorded job outcomes. Each run's inline
  job counts include jobs with a recorded final result and carried results as
  `finished`, and those of them that failed also as `failed`; terminal
  attempts awaiting a retry and `pending` jobs, not yet dispatched, are counted as
  `pending`. It changes no state except removing a stale lock (SAFE-11), and
  reports the lock as found. Lock-based coordinator liveness is reported only
  for local locks. Each active or interrupted run also reports coordinator
  ownership independently of the run lock, using the identity persisted in
  its context: `live`, `stopped`, or `unknown`, with a reason and observation
  time. Only the same host and PID namespace can verify process identity;
  missing legacy identity or unavailable evidence is unknown. A management
  completion marker is not proof of process death. Coordinator assessment
  implementation
  is shared in [`internal/project/coordinator.go`](../internal/project/coordinator.go),
  with evidence tests in
  [`internal/project/coordinator_test.go`](../internal/project/coordinator_test.go).
  Execution assessment is shared with finalization repair, never silently
  substituted for the recorded outcome or public run lifecycle.
  Human-readable output uses the standard CLI colors only on a
  terminal; JSON and redirected output remain plain. The implementation is in
  [`cmd/rotari/info.go`](../cmd/rotari/info.go), with CLI and non-mutation
  coverage in [`cmd/rotari/info_test.go`](../cmd/rotari/info_test.go) and
  [`conformance/03-interfaces/info_test.go`](../conformance/03-interfaces/info_test.go).
- **CLI-22** A command that rotari prints for the user to run next, such as
  a `retry:` line of `lineage` or the failure summary of `show`, names
  `--basedir` only when the project's state directory is not the one a
  command started in the same place would use: `ROTARI_BASEDIR`, then the
  configured `basedir`, then the default. A printed command that names a run
  then needs no location at all. Every printed command works as printed. The
  same holds for commands built outside `cmd/rotari`: the recovery commands
  of a command that refuses an interrupted project (`project.EnsureIdle`,
  `project.RerunCommand`), which use the renderer a CLI process installs with
  `project.SetCommandLocation`, and the supervisor's retry source notice,
  which uses the location the client sends in its request. The Web UI, MCP,
  and the supervisor itself keep naming `--basedir`, since their readers'
  environment is unknown. The rule is implemented once, in
  [`cmd/rotari/hint_location.go`](../cmd/rotari/hint_location.go)
  (`hintLocation`, `runHintLocation`), with coverage in
  [`cmd/rotari/main_test.go`](../cmd/rotari/main_test.go)
  (`TestHintLocationOmitsImplicitBaseDir`),
  [`conformance/03-interfaces/failure_groups_test.go`](../conformance/03-interfaces/failure_groups_test.go),
  and `TestRefusalAndSourceHintsNameOnlyANonImplicitBaseDir` in
  [`conformance/03-interfaces/refusal_hints_test.go`](../conformance/03-interfaces/refusal_hints_test.go).
- **CLI-23** The job table of `show` for a run, `show -j`, and `jobs --wide`
  (or a `jobs --format` with `%e`) report
  each job's elapsed time: from when its attempt started (the `started_at`
  its wrapper recorded in `status.json`, or its submission when none is
  recorded) to its finish, or for a running job until now, so time a task
  waited after submission, such as for its array's concurrency limit in the
  scheduler, is not counted; a carried job reads the attempt that produced
  its result. It is followed by how long ago the job last wrote to its logs
  (`quiet DURATION`) or `no output` when it has written none. `jobs --json`
  gives the same as `elapsed_seconds` and `quiet_seconds`. The time
  `jobs --format %t` prints is the attempt's submission, so its column is
  `SUBMITTED`; `jobs --json` gives it as `submitted_at`, left out when none
  was recorded, and keeps `started_at`, the same time or, without one, the
  recorded start of the attempt or run. The last write is a log's
  modification time, which on NFS is the file server's clock. When the run's
  `heartbeat.json` shows that clock to be 5 seconds or more off (the beat's
  own time against the file's modification time, `state.FileClockOffset`),
  the quiet time is corrected by the difference; a run without a readable
  heartbeat is not corrected. Logs an executor
  keeps on another host are not seen. The start is chosen once, by
  `jobstatus.RunStart`, and the run time measured once, by
  `jobstatus.MeasureRunTime` in
  [`internal/jobstatus/times.go`](../internal/jobstatus/times.go), and
  formatted by `joblist.FormatRunTime` in
  [`internal/joblist/joblist.go`](../internal/joblist/joblist.go), which the
  Web jobs page also uses; the Web API's `elapsed` for a job and for each
  attempt starts the same way. Covered by
  `TestQuietTimeCorrectsTheFileServersClock` in
  [`internal/jobstatus/times_test.go`](../internal/jobstatus/times_test.go) and
  [`conformance/03-interfaces/show_elapsed_test.go`](../conformance/03-interfaces/show_elapsed_test.go).
- **CLI-24** `show --logs` and `--failed-logs` list a run's jobs in the
  order the run defines them, executed and carried alike, so the members of a
  matrix and the tasks of an array stay together; they list only jobs, not
  other directories of the run. `--tail N` prints only the last N lines of
  each log there and in a job's own view, and is rejected with any other
  view. Implemented by `showRunLogs` and `printJobStreams` in
  [`cmd/rotari/show.go`](../cmd/rotari/show.go); covered by
  [`conformance/03-interfaces/show_logs_tail_test.go`](../conformance/03-interfaces/show_logs_tail_test.go).
- **CLI-1** `check --json` reports the same project state, run identifier,
  queue count, lock, and runnable result as the human-readable `check`
  output.
- **CLI-2** The human-readable `jobs` table keeps every column's visible start
  position aligned across rows, including when status values are colorized.
  ANSI escape sequences are presentation only and do not count toward a
  column's width. The implementation is in
  [`cmd/rotari/jobs.go`](../cmd/rotari/jobs.go), with the end-to-end check in
  [`conformance/03-interfaces/jobs_presentation_test.go`](../conformance/03-interfaces/jobs_presentation_test.go).
- **CLI-59** When stdout is a terminal and `--wide` is not given, the
  tables of `show` (a run's jobs and the queue), `jobs`, `runs`, and
  `projects` fit the terminal's width (from the terminal, else `COLUMNS`).
  Until a table fits, its columns shrink in this order, each only when the
  earlier ones cannot fit it: COMMAND is truncated with `…`; FINISHED shows
  the time of day for today and the date otherwise; HOSTS is folded into a
  line above the table when every job has the same hosts or none; the job
  name is truncated with `…`. ID columns are never shortened, so a table can
  stay wider than a very narrow terminal. Widths count East Asian wide
  characters as two columns, and so does the shortening to `...` that `show`
  and `jobs` apply to commands even outside a terminal, which cuts between
  characters (`joblist.ShortenText`, covered by
  `TestShortenedCommandsKeepWholeCharacters`). On a terminal, BASEDIR in `runs` and `projects`
  is shown from `~` under the home directory; the `show -b` hint keeps the
  whole path. `--wide`, output that is not a terminal (a pipe or file), and
  `jobs --format`, which cannot be combined with `--wide`, print the full
  table as before. Implemented by `textTable.fit` in
  [`cmd/rotari/table.go`](../cmd/rotari/table.go) and `stdoutTableWidth` in
  [`cmd/rotari/terminal.go`](../cmd/rotari/terminal.go); covered by
  `TestListTablesFitTheTerminal` in
  [`conformance/03-interfaces/table_width_test.go`](../conformance/03-interfaces/table_width_test.go).
- **CLI-60** `rotari probe` reports what the calling process can use (CPUs
  and cgroup quota, host memory and cgroup limit, the NVIDIA GPUs
  `nvidia-smi` lists narrowed by `CUDA_VISIBLE_DEVICES` and the CUDA version
  their driver supports, and the file system
  of the working directory, `TMPDIR`, and each named directory) and exits 1
  when a requirement (`--require-gpus`, `--require-cuda`, `--require-cuda-init`,
  `--require-cpus`, `--require-memory`, `--require-free DIR=SIZE`, `--require-writable DIR`,
  `--require-readable PATH`, which follows RUN-42's rule under the timeout)
  is not met. A fact it cannot determine is unknown, never zero, and a
  requirement on it is not met. `--require-cuda-init` is met when, in a
  process of its own under the timeout, the driver's `libcuda.so.1` loads,
  `cuInit` succeeds, and it counts a device; it is tried with `python3`, and
  unknown without it. Each unmet requirement prints a stderr line
  starting with `rotari probe: requirement not met:`, which the local
  diagnosis "Probe requirement not met on the node" matches, so a job
  guarded by it fails with that diagnosis and `lineage` groups the failures
  with their hosts. An unmet requirement that every node shares has a
  `scope` in the report and ends its line with a note: `--require-gpus`
  beyond `--allocated-gpus N` (the GPUs allocated to the job; refused
  without `--require-gpus`) is `allocation`, ending `(the job's allocation
  has N GPUs, the same on every node)`, and `--require-free` short on a
  network file system (nfs, cifs, smb2, lustre, gpfs, beegfs, ceph, panfs)
  is `shared`, ending `(a shared TYPE file system, the same on every
  node)`; the diagnosis "Probe requirement not met on any node" matches
  such a line instead, and suggests no node exclusion. A shortfall within
  the allocation, or on another file system, has none. It writes only in directories named by `--path`,
  `--require-free`, and `--require-writable`, removing its test file, and in
  the attempt's own probe reports (CLI-61), and reads no configuration,
  basedir, or project; invalid values exit 1 without a report. Facts and verdicts are in
  [`internal/hostprobe`](../internal/hostprobe/), the command in
  [`cmd/rotari/probe.go`](../cmd/rotari/probe.go); covered by
  [`conformance/03-interfaces/probe_test.go`](../conformance/03-interfaces/probe_test.go).
- **CLI-61** Inside a job (`ROTARI_JOB_DIR` naming an attempt's job
  directory, one holding its `command.json`), `rotari probe` saves its
  report, the `--json` document, as one file per probe under the attempt's
  `probes/`, at most 20 of at most 256 KiB, written whole by rename with the
  job directory's permissions. When it cannot save (the directory is not an
  attempt's, as an SSH job's is not on the remote host, or the write
  fails), it prints a `WARNING: rotari probe: the report is not saved in the
  attempt:` stderr line and its exit code still follows the requirements;
  outside a job it saves nothing and says nothing. The shown attempt's
  reports, in the order they were made, are in `show JOB` (a `Probe:`
  verdict line and one line per report), in each attempt row of
  `show --json` and `/api/run` (`probes`, `probe_verdict`, and
  `probes_error`), on the Web run page (WEB.md), in the job report of
  `show --report` and the agent MCP's `rotari_get_job_info` (a `- Probe:`
  line and one line per report), and in `bugreport`; an
  unreadable report is an entry with its error, never skipped. The verdict
  is `ok` when every report met its requirements, else `FAIL` with the
  unmet requirements of the latest report that had any. Saved by
  `state.WriteAttemptProbe` in
  [`internal/state/attempt_probes.go`](../internal/state/attempt_probes.go),
  read by `jobstatus.ReadProbes` and `jobstatus.ProbeVerdict` in
  [`internal/jobstatus/attempt_probes.go`](../internal/jobstatus/attempt_probes.go);
  covered by `TestProbeInAJobIsSavedInTheAttempt` and
  `TestProbeOutsideAnAttemptSavesNothing` in
  [`conformance/03-interfaces/probe_test.go`](../conformance/03-interfaces/probe_test.go).
- **CLI-62** `rotari host-report [PROJECT]` reads the runs of the known state
  directories (or `--basedir`'s, or one project's) and counts, per host, every
  attempt a run executed whose finish, or for a running attempt now, falls
  within `--since` (default 7d): failed, failed within 60 seconds, succeeded,
  and running, with the failures by cause as `lineage` names them, and the
  newest time of each. Each cause names its newest failure, and each host
  lists its newest failures (at most 20, newest first), each with its time,
  state directory, project, run, job, attempt, cause, how long it ran, and
  whether its run flagged the host (`node_issue`), and, where the attempt
  recorded it, how busy the host was as it finished (`node_at_finish`,
  RES-42), which counts, orders, and flags nothing; `failure_marks` give the
  time and `node_issue` of the newest 1000 for a timeline, and
  `success_marks` the times of the newest 1000 successes. The text shows
  each cause's newest time and the three newest failures, those whose run
  flagged the host marked as a possible node issue and red on a terminal, each
  with its `node_at_finish` as `at failure:`. An attempt counts once, on its single recorded host,
  named as CLI-65 names it (Slurm's single node when its wrapper recorded
  no host or no Slurm node name), with the hostnames that differ in `hostnames`; carried results,
  cancelled and resubmitted attempts, attempts whose outcome is unknown, and
  attempts on several hosts or with no host are left out. Older attempts
  count with their own results, the latest with the job's result as the run
  resolved it. A host is flagged only where a run's Failures by node
  (CLI-48) suggested it; the flags list those runs, newest first, with the
  newest flag's Slurm `--exclude` option; a host where a job succeeded
  after its last failure in a flagging run is marked `succeeded_after_flag`
  and its text suggests no `--exclude`. An attempt that only probed (a run of
  the `probe-hosts` project, or a job whose command is `rotari probe`) is no
  such success: it clears the flag only when every failure on the host in
  the flagging runs was of a job that its own probe stopped, or its wrapper
  at a path it could not read (CLI-48), and each requirement
  so found not met was later met by a probe that required at least
  as much. A failure for any other cause, which no probe is known to check,
  keeps the flag. `probe_passed_after_flag` is the time of the newest probe
  that passed since, when no other job succeeded: with
  `succeeded_after_flag` it cleared the flag, and alone the flag stands, as
  the text says. From the attempts' `rotari probe`
  reports it gives the newest report's facts of the node (driver, its CUDA
  version, host memory, and disks on file systems other than shared ones)
  and counts attempts that saw fewer usable GPUs than allocated; facts of the
  job's allocation are never shown as the host's. The requirements of the
  newest report that had any are given apart, as `checked` (its time,
  attempt, `met`, and each requirement with what was found), and in text on
  a `probe checks` line, those not met first. They do not flag a host. Every
  host has a `probe_target` as in CLI-48,
  with the state directory that records it (`base_dir`) and, unless it is
  `host_unconfirmed`, the ready `command`. It is made for the newest run that flagged the host, else the
  run that last had a failure there, else the run that last ran there, a run
  of the `probe-hosts` project only when no other ran there: that run's state
  directory, and what its attempts on the host needed, the failed ones where
  any failed. To these it adds, as CLI-48 does, what any probe report of the
  host in the report found not met and no later one met. Text prints it as `probe:`,
  with its `not checked:` line, only for a flagged host without a
  later success; the agent tool leaves it out.
  Flagged hosts without
  such a success come first, then the most quick failures, then the most
  failures; on a terminal, a flagged host without such a success is red;
  the text lists 20 unless `--all`, and says the report is what
  jobs saw, not the hosts' current state; `--json` lists every host and the problems. A state
  directory, project, or run that cannot be read is a `WARNING:` and a JSON
  problem, the rest still counted; none readable, or a `PROJECT` no state
  directory has, exits 1. The MCP agent tool `rotari_host_report`, the cli
  tool `host_report`, and the Python client's `host_report()` return the
  same report; the agent tool names state directories by `basedir_ref` and
  hides their paths. Gathered by `hostreport.Collect` and
  `hostreport.Build` in [`internal/hostreport`](../internal/hostreport/);
  covered by `TestHostReportGathersAttemptsPerHostAcrossRuns`,
  `TestHostReportShowsWhatAProbeChecked`,
  `TestHostReportShowsTheNodesLoadAtAFailure`, and
  `TestHostReportShowsTheNodeFactsOfProbeReports` in
  [`conformance/03-interfaces/host_report_test.go`](../conformance/03-interfaces/host_report_test.go).
- **CLI-63** `rotari probe-hosts` submits one round of probes with
  `--executor`, else the configured executor, else `local`. On Slurm it
  lists the nodes of `--partition`, or the `--hosts` named, with `sinfo`,
  less the `--exclude-hosts`, and for each node in a state that takes jobs (idle, mixed, allocated,
  completing, planned, with no state suffix) adds one job to the state
  directory's `probe-hosts` project that runs this rotari binary's `probe`,
  by its absolute path, with the checks given (`--require-gpus`, which also
  passes `--allocated-gpus` of the same count, `--require-cuda`, `--require-cuda-init`,
  `--require-free`, `--require-writable`, `--require-readable`, `--path`). `--partition` takes several partitions,
  comma-separated, listed one `sinfo` at a time in the order given; a node
  in more than one is probed once, in the first that lists it, and each
  job is submitted with `--partition` of the partition its node was taken
  from, given in the plan's jobs as `partition`. A host of `--hosts` that is
  in the default partition gets no `--partition`; any other gets the first
  partition `sinfo` lists it in that is up. A
  repeated partition is refused. Every other node, an excluded host
  (`excluded`), and a named host `sinfo` does not list (`unknown`), is
  skipped and named in the output and in the run's note; an excluded host
  that none of the partitions or hosts lists is refused. Each job is
  pinned with `--nodelist=HOST` and `--nodes=1`, has a 5-minute `--time` and a `--deadline` of
  `--pending-limit` (default 10m, 1m to 24h) plus that time from its
  submission, so Slurm removes a job it cannot start in time, and asks for
  one task, one CPU, 1G of memory, and the GPUs `--require-gpus` requires
  (one for `--require-cuda` or `--require-cuda-init` alone) unless an `--executor-option` sets that
  option; options that set where the job runs or how long it may wait or
  run are refused. Before adding anything, under the project's
  `probe-hosts.lock`, it refuses a project queue that holds jobs and a
  project config file it did not write, and writes
  `[concurrency.project] total` of `--probe-concurrency` (default 2) in the
  project's `config.toml` (RUN-38). It then adds the jobs with `rotari add`
  (each named `probe-HOST`, which begins its Slurm job name as squeue
  shows it, tagged `host=HOST`, and with `--assume-gpus` of the GPUs its
  checks need and `--assume-cpus 1`, which count only where no scheduler
  gives a count, so that a usage budget (RUN-56) can be checked after it) and starts the run,
  named `probe-hosts`, with `rotari run --async`, and
  prints the run ID; `--dry-run` lists the hosts, the skipped hosts, the
  command, and each job's options without submitting. A request it cannot
  honor, or with no host left to probe, exits 1 before submitting; when an
  `add` or the `run` fails, such as for a usage budget, it removes the jobs it
  added from the queue, so that the next round can start.
  With `pbs`, `lsf`, or `sge`, `--queue` (several, comma-separated, as
  `--partition`) or `--hosts` names the hosts: PBS lists `pbsnodes -a`
  nodes whose `queue` or `resources_available.Qlist` names the queue
  (free, job-busy, job-exclusive, job-sharing, and resv-exclusive take
  jobs), LSF the `HOSTS:` of `bqueues -l` (host groups through `bmgroup`,
  `all` for every host, `~` exclusions) with `bhosts -w` states (ok,
  closed_Full, closed_Excl), and Grid Engine the `qstat -f` instances of
  the queue, whose state letters, other than `a`, make them unusable. Each
  job is pinned with `-l select=1:host=HOST:ncpus=1:mem=1gb` (plus
  `:ngpus=N`) and `-l walltime=00:05:00` on PBS, `-m HOST -n 1 -W 5` (plus
  `-gpu num=N`) on LSF, and `-l h_rt=0:5:0` with `-q QUEUE@HOST`, or
  `-l hostname=HOST` for a named host, on Grid Engine, which asks for no
  GPUs; `-q QUEUE` on PBS and LSF. Options or resources that set these are
  refused. With `condor`, which has no queues that list hosts, only `--hosts`
  names them: `condor_status` gives their states (Unclaimed, Claimed,
  Matched, Preempting, and Backfill take jobs), and each job has the submit commands `requirements=Machine ==
  "HOST"`, `allowed_execute_duration=300`, `request_cpus=1`,
  `request_memory=1GB`, and `request_gpus=N`; its `--executor-option`s are
  submit commands too. Each is added with `add --pending-limit` of `--pending-limit`
  (RUN-55). `--partition` is refused off Slurm, and `--queue` on it.
  With `ssh`, each `--hosts` host, less the `--exclude-hosts`, gets a job
  whose first executor option, the ssh target, is the host, followed by
  the `--executor-option`s, each starting with `-`; no state is
  checked, so an unreachable host fails its probe, and `--require-gpus`
  passes no `--allocated-gpus`. With `local`, one job probes the host
  rotari runs on, named by its hostname. ssh and local jobs are added with
  a 5-minute `--timeout` (the plan's `timeout`) and no pending limit; a
  `--pending-limit`, and with local `--hosts`, `--exclude-hosts`, or an
  `--executor-option`, is refused, as is `--partition` off Slurm.
  Implemented in [`internal/probehosts`](../internal/probehosts/) and
  `executor.ListNodes`; covered by
  `TestProbeHostsSubmitsOneProbePerUsableHost`,
  `TestProbeHostsTakesSeveralPartitionsAndExclusions`,
  `TestProbeHostsUnderAUsageBudget`,
  `TestProbeHostsNamesThePartitionOfANamedHost`,
  `TestProbeHostsRefusesWhatItCannotHonor`,
  `TestProbeHostsRunsLocallyAndOverSSH`, and `TestProbeHostsOnPBSLSFAndSGE` in
  [`conformance/03-interfaces/probe_hosts_test.go`](../conformance/03-interfaces/probe_hosts_test.go).
- **CLI-64** `rotari config --probe-hosts` writes the commented template of
  `probe-hosts.toml`, the schedules of scheduled host probes (WEB-96), into
  the state directory, the only place rotari reads it, with mode 0600; it
  never replaces an existing file. `--output -` prints the template instead;
  any other `--output`, a `--format` other than TOML, and `--list`,
  `--notifications`, `--launchers`, or `--project-name` with it are refused
  with exit 1, writing nothing. The template holds no schedule. Implemented
  by `writeProbeHostsTemplate` in
  [`cmd/rotari/probe_hosts.go`](../cmd/rotari/probe_hosts.go) and
  `probehosts.WriteTemplate`; covered by
  `TestConfigWritesTheProbeHostsTemplate` in
  [`conformance/03-interfaces/probe_hosts_test.go`](../conformance/03-interfaces/probe_hosts_test.go).
- **CLI-65** A host is named as the scheduler knows it wherever rotari
  counts jobs per host: an attempt whose wrapper ran on one Slurm node and
  recorded its `SLURMD_NODENAME` counts on that Slurm name, not its
  hostname, which may be a fully qualified name; so does one on one host
  whose wrapper recorded no `SLURMD_NODENAME` (an older wrapper) where
  Slurm's accounting names a single node, on that node; an attempt whose
  wrapper never started counts on Slurm's single allocated node; other attempts on
  their recorded hostname. `host-report` also counts an attempt known only by
  a hostname on the Slurm node that other attempts it read recorded with that
  hostname, unless they name several nodes, and its flags then name that
  node. The rest holds for a run's Failures by node
  (`lineage`, `lineage --json` `nodes`, `rotari_run_summary`, the Web run
  summary) and their `retry:` and `resubmit:` hints, and for `host-report`
  (CLI-62, WEB-95), whose hosts give the differing hostnames as
  `hostnames`, after the name in its text and on the Web page, where either
  name keeps a host's row. `--filter-host` matches a job's recorded
  hostname and, for a job on one Slurm node, the node's Slurm name, so the
  hints select the jobs they name. Failure groups keep listing the recorded
  hostnames (RES-40). Implemented by `jobstatus.Execution`,
  `jobstatus.Hostname`, and `AttemptAttributes` in
  [`internal/jobstatus`](../internal/jobstatus/); covered by
  `TestSlurmNodesGoByTheirSlurmNames` and
  `TestHostReportCountsAHostnameOnItsSlurmNode` in
  [`conformance/02-lifecycle/slurm_node_names_test.go`](../conformance/02-lifecycle/slurm_node_names_test.go).
- **CLI-66** `rotari version` (and `--version`) prints, after its version line
  and a release's notes link (WEB-37), `Installed from:` and the distribution
  the binary was built for: `release binary`, `Python package (pip)`,
  `Homebrew`, `container image`, or `go install`. Each distribution's build
  stamps its own name; a versioned build with none, or one this rotari does
  not know, says `unknown` rather than a guess. A build of a local checkout,
  which names its commit on the version line, has no such line, but
  `Module version:` and the version that Go derived from the checkout's tags
  and commit, unless it knew none, as in a shallow clone. The version line
  stays `dev`, since at a tag the derived version is the release's. `bug-report`
  gives the same line after the version (CLI-26). The name says
  what the binary was built for, not where the file is: a copy keeps it. A
  `go install MODULE@VERSION` build, which nothing stamps, is recognized by a
  module version without a commit, and reports that version, not `dev`.
  Any argument but `--help` is an error: the command prints its usage on
  stderr, no version, and exits 1.
  Implemented by [`version.go`](../cmd/rotari/version.go); covered by
  `TestVersionNamesTheInstallSource`,
  `TestVersionOfADevBuildNamesItsModuleVersion`, and `TestVersionRejectsArguments` in
  [`conformance/03-interfaces/version_test.go`](../conformance/03-interfaces/version_test.go)
  and, for `go install`, by the unit test `TestGoInstallVersion`.
- **CLI-67** `status` shows each usage budget (RUN-56) the config files set
  now for the global and basedir levels and each listed project: `Budgets:`
  in text, `budgets` in `--json`, each with its `level`, `project`, `since`,
  and `bounds` (`quantity`, `window_seconds`, `tag` and `value`, `used`,
  `allowed`, `remaining`, `exceeded`, `unknown`, `source`). `unknown` is why
  the use cannot be told; `error` why a level cannot be read. It writes
  nothing. Implemented by [`status_budgets.go`](../cmd/rotari/status_budgets.go);
  covered by `TestBudgetStopsNewStarts`.
- **CLI-3** For every CLI option that can be supplied by the command line, its
  matching environment variable, and configuration, precedence is explicit
  command-line value, then environment, then configuration, then the built-in
  default. Within configuration, the command-specific section takes precedence
  over the root value. For `quiet`, a command-specific environment variable
  takes precedence over `ROTARI_QUIET`. A repeated option takes its values
  from the highest level that gives any: command-line values replace the
  environment's and configuration's, and the environment's replace the
  configuration's (`replacingValue` in
  [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go)); an executor
  profile's own options are the exception, which `add` documents.
  `--config FILE` selects the config
  source; it does not change this value precedence. This applies to every
  command exposing such options. The shared loaders are in
  [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go) and
  [`cmd/rotari/config.go`](../cmd/rotari/config.go); the external check
  enumerates each command exposing `--config` in the CLI schema in
  [`conformance/03-interfaces/options_test.go`](../conformance/03-interfaces/options_test.go).
- **CLI-37** Mutation options of `change` are command-line-only. Values in
  configuration or environment cannot silently edit jobs; this includes
  repeatable `--set-env KEY=VALUE`. Defaults for new jobs belong in `[add]`.
  Implemented in
  [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go), with a built-binary
  check in [`conformance/03-interfaces/change_config_test.go`](../conformance/03-interfaces/change_config_test.go).
- **CLI-38** `rotari usage --by KEY [--by KEY ...]` groups recorded execution
  time by tag keys or `project`, `script`, `stage`, and `job-name`, across
  registered basedirs by default or one selected basedir/project. Its default
  window is `30d`; `--since` accepts the same duration syntax as `jobs`.
  Every started attempt whose `started_at` is in the window counts, including
  retries and failures; `--success` keeps only successful attempts. Failed
  attempts are counted separately, while cancelled and unknown outcomes are
  not failed. Carried results add no attempt. Wall time is from `started_at`
  to `finished_at`, or to now for a running attempt; CPU core-hours multiply
  that time by the recorded CPU count and divide by 3600, and GPU hours
  multiply it by the recorded GPU count. These are allocated resource-hours,
  not process utilization. An attempt without a recorded count contributes to
  wall time but not the corresponding resource-hours, and increments
  `CPU UNKNOWN` or `GPU UNKNOWN` once per distinct project/run/job in the
  group. CLI-45 says how an attempt without a recorded end, or one that
  cannot be measured, counts. `--json` returns the same groups and totals; each group and total
  split CPU and GPU hours into succeeded, failed, and other outcomes
  (`succeeded_cpu_hours`, `failed_cpu_hours`, `other_cpu_hours`, and the
  corresponding GPU fields), and give `cpu_unknown_wall_seconds` and
  `gpu_unknown_wall_seconds`. `tag_keys` lists the tag keys of the counted
  jobs, and `groups` and `tag_keys` are `[]`, not null, when there are none.
  `--attempts` lists each group's attempts after the table (in JSON,
  `attempt_list`), each with its basedir, project, run, job, attempt ID, start
  and finish, wall time, CPU and GPU counts and sources, resource-hours, and
  outcome (`success`, `failed`, `cancelled`, `running`, or `unknown`). The Web
  UI's `/api/usage` returns the same JSON (WEB-76).
  Implemented by [`internal/usage`](../internal/usage/usage.go), called from
  [`cmd/rotari/usage.go`](../cmd/rotari/usage.go), and covered by
  [`conformance/03-interfaces/usage_test.go`](../conformance/03-interfaces/usage_test.go).
- **CLI-42** `run-id` and `job-id` are built-in `--by` keys; `job-id` groups
  matching IDs across runs and projects, while `--by run-id --by job-id`
  keeps each run's job distinct. Built-ins (`project`, `script`, `stage`,
  `job-name`, `run-id`, `job-id`) take precedence over same-named tags: each
  shadowed tag on a counted job warns, and `tag_keys` does not list it, so
  the Web does not offer it as a grouping; an unknown tag key
  warns instead of presenting every value as `(none)`, and the warning names
  the built-in keys. `--run-id ID` requires
  a project, refuses an empty or unknown run ID, and filters to that run; without an
  explicit `--since`, it includes the whole run, otherwise the requested
  window still applies. `--run-id` has no environment default, and JSON
  reports `run_id`. Implemented in
  [`internal/usage/usage.go`](../internal/usage/usage.go) and
  [`cmd/rotari/usage.go`](../cmd/rotari/usage.go); covered by
  [`TestUsageGroupsAndFiltersByRunAndJob`](../conformance/03-interfaces/usage_test.go).
- **CLI-44** `status` and `show` report the run's saved `concurrency`:
  `executors` gives each executor's effective individual job `limit` (0 for
  no limit, RUN-44), winning `option` and `source`, and `arrays` records any
  separate array limits.
  A run without this record never inherits current settings. Active runs
  explain recorded waits in `jobs[].wait_reason` (`show`) and
  `runs[].attempts[].wait_reason` (`status`), distinguishing an unfinished
  prerequisite, occupied slots, and a scheduler queue with the reason the
  scheduler last gave (Slurm `%r`, PBS `comment`). Each wait's `wait` object
  carries its `kind` (`rotari_limit`, `dependency`, `awaiting_dispatch`,
  `scheduler_capacity`, `scheduler_account_limit`, `scheduler_blocked`,
  `scheduler_other`, `scheduler_queue`), the raw `scheduler_reason`, made one
  line and bounded, and `observed_at`; an unknown reason is
  `scheduler_other`, never another kind. `status` runs add `waits` with
  counts `by_kind` and each executor's `occupied` slots and `limit`. The Web
  API's run (`/api/run` and the project state) gives the same `wait_reason`
  and `wait` on its jobs and `waits` on an active run. This is a snapshot,
  not a scheduler probe. `status -r ID` retains the collection shape.
  See [run.go](../internal/supervisor/run.go), [wait.go](../internal/runview/wait.go),
  [scheduler_reason.go](../internal/executor/scheduler_reason.go),
  [loader.go](../internal/web/loader.go) (`setWaits`)
  and `TestRunConcurrencyAndWaitReasons` in
  [machine_output_test.go](../conformance/03-interfaces/machine_output_test.go).
- **CLI-43** `show --json` includes each started attempt's `wall_seconds`,
  `cpu_hours`, and `gpu_hours`, measured by the same function as `usage`, and
  each job's totals for attempts in that run. Carried results add no usage.
  Implemented by [`showJSONAttempts`](../cmd/rotari/show_json_job.go) with
  [`jobstatus.RunUsage`](../internal/jobstatus/measure.go).
  Covered by
  [`TestShowJSONIncludesSharedUsageMeasurements`](../conformance/03-interfaces/usage_test.go).
- **CLI-45** One attempt is measured by one function,
  [`jobstatus.RunUsage`](../internal/jobstatus/measure.go), for `usage`,
  `/api/usage`, duration estimates (`run --dry-run`, previews, and
  `/api/queue-estimates`), `show --json`, and the run page, and one attempt
  that cannot be measured fails none of them. An attempt starts at its
  wrapper's `started_at`. One the shared status chain finished without a
  finish time, such as an attempt the scheduler recorded as out of memory
  while its wrapper's `status.json` still says running, or one finalized as
  `OutcomeUnknown`, is measured up to its run's end: the summary's
  `finished_at`; without a summary, the coordinator's last heartbeat once it
  is older than `state.HeartbeatStaleAfter` plus `state.HeartbeatClockMargin`
  (six minutes; a live coordinator rewrites it every 30 s), so an
  interrupted run stops adding hours at its last beat; or for a run `unlock`
  released without a summary, the recovery time, or the last heartbeat when
  that is earlier. A `continue` takeover does not end the run, and its new
  coordinator's beats keep it live. So is a
  still-running attempt of a run that has ended,
  whose outcome is then `unknown`, not running. Such an attempt is marked
  `end_estimated` and counted in `estimated_ends`. A running attempt whose
  start is after the reader's clock has run for no time. An attempt whose
  records cannot be read or parsed, whose finish is before its start, or
  that finished without a finish time while its run has not ended, is
  counted as an attempt (and as failed when it failed) but `unmeasured`,
  with no wall time or resource-hours: `usage` names it, with the reason, in
  a warning and in `unmeasured_attempts`, counts it in each group's
  `unmeasured`, and lists it with `--attempts`; `show --json` gives the
  attempt's `usage_error` and the job's `usage.unmeasured_attempts`; the run
  page shows the reason in the job row and the count in the run summary.
  Duration estimates use only measured successful attempts.
  Covered by
  [`TestOneUnmeasurableAttemptDoesNotFailUsage`](../conformance/03-interfaces/usage_test.go),
  `TestUsageEndsAnInterruptedRunAtItsLastHeartbeat`, and the unit tests in
  [`measure_test.go`](../internal/jobstatus/measure_test.go).
- **CLI-46** A `[profiles.NAME]` table in any config file names an executor
  and its options: it sets only `executor`, one `add --executor` accepts, and
  `executor-option`, a string or list of strings. Scopes merge it key by
  key, so a higher scope's `executor-option` list replaces a lower one's.
  `add --profile NAME`, `ROTARI_ADD_PROFILE`, or `[add] profile` gives the
  job the profile's executor and options exactly as `--executor` and
  `--executor-option` would; they replace the configured `[add] executor`
  and `[add] executor-option`, and `ROTARI_EXECUTOR_OPTIONS` and then the
  command line's `--executor-option` values follow the profile's options.
  The order is `--profile`, `ROTARI_ADD_PROFILE`, `ROTARI_EXECUTOR`,
  `[add] profile`, `[add] executor`: an executor given more directly than
  the profile wins, and the configured options stay as without a profile.
  `--profile` with `--executor` on the command line is an error, and an
  empty profile name selects no profile. The job records the executor and
  options, never the profile's name, so later edits of the profile change no
  queued job; `add`, with `--dry-run` too, prints them (`executor=` and
  `executor_options=[...]`, and `executor` and `executor_options` in
  `--json`); workflow manifests carry the options, not a profile. An
  unknown profile is an error listing the defined profiles, or saying none
  is defined and how to define one, and names the variable or file that gave
  it. Using a profile checks every profile of the invocation's config files;
  a mistake (an unknown key, an executor `add` does not accept, an option
  that is not a string or does not split by shell quoting rules, or a merged
  profile without an executor) is an error naming the profile, its file and
  the key. Implemented in
  [`internal/executorprofile`](../internal/executorprofile/profile.go) and
  [`cmd/rotari/executor_profile.go`](../cmd/rotari/executor_profile.go);
  covered by `TestAddProfileRecordsItsExecutorAndOptions` in
  [`conformance/03-interfaces/executor_profiles_test.go`](../conformance/03-interfaces/executor_profiles_test.go).
- **CLI-47** `change --profile NAME` sets the selected queued jobs' executor
  and replaces their executor options with the profile's, resolved and
  checked as CLI-46 says. It is command-line-only (CLI-37), and given with
  `--executor`, `--executor-option`, or `--clear-executor-options` it is an
  error that changes no job. Implemented in
  [`cmd/rotari/change.go`](../cmd/rotari/change.go); covered by
  `TestChangeProfileReplacesExecutorAndOptions` in
  [`conformance/03-interfaces/executor_profiles_test.go`](../conformance/03-interfaces/executor_profiles_test.go).
- **CLI-49** `change --set-executor-option --NAME=VALUE` sets one option in
  each selected job's own executor options and keeps the others. The value
  must split by shell quoting rules into exactly one word of that form, where
  NAME starts with a letter or digit followed by letters, digits, `-`, or
  `_`. Every word of the job's options that begins with `--NAME=` is
  replaced in place, also inside an option that holds several words, which
  is then rejoined with quoting that splits back into the same words; a word
  for another name, such as `--mem-per-cpu=` for `--mem`, is kept. When no
  word gives NAME, the option is appended as a new one. The flag may be
  repeated with distinct names. It is an error that changes no job when a
  selected job has no executor options of its own (it takes the run's or
  the queue's), when its options give `--NAME` as a bare word (the value
  may be the next word), when its options do not split by shell quoting
  rules, when a value is not one `--NAME=VALUE` word, when one name is
  given twice, and with `--executor-option`, `--clear-executor-options`, or
  `--profile`. It is command-line-only (CLI-37). For an active run, the
  printed `resubmit` command (RUN-41) gives only the set options, which
  follow the job's own. Implemented in
  [`internal/queueops/executor_options.go`](../internal/queueops/executor_options.go)
  and [`cmd/rotari/change.go`](../cmd/rotari/change.go); covered by
  `TestChangeSetsOneExecutorOptionKeepingTheOthers` in
  [`conformance/03-interfaces/executor_profiles_test.go`](../conformance/03-interfaces/executor_profiles_test.go).
- **CLI-39** `rotari usage --by script --estimate` adds each script's median,
  range, successful-attempt sample count, and `script` match level from the
  successful attempts in the selected projects that started within the last
  90 days, the history every duration estimate reads (a run that finished
  earlier is not opened, and a finished run's samples are kept in the
  process while its summary is unchanged). `--since` continues to limit
  the usage totals, not the estimate; `--estimate` with any other grouping is
  refused. JSON carries the same estimate per group. Implemented by
  [`internal/usage.EstimateScripts`](../internal/usage/estimate.go) and
  [`cmd/rotari/usage.go`](../cmd/rotari/usage.go); covered by
  `TestRunPreviewAndUsageReportHistoricalDurationEstimates` in
  [`conformance/03-interfaces/duration_estimate_test.go`](../conformance/03-interfaces/duration_estimate_test.go).
- **CLI-40** `rotari runs`, Web project/run-list and activity summaries, and
  passive interruption notifications read recorded interruption notices
  without probing job executions or contacting schedulers. Old interrupted
  runs remain visible. Notices retain stop evidence and recovery guidance,
  explicitly say execution counts were not assessed, and omit
  `never_submitted`, `running`, and `unknown` rather than reporting false
  zeros. Detailed `show`, `info`, and Web run details retain DUR-13's fresh
  assessment; recovery checks are unchanged. Implemented in
  [`internal/runview/interruption.go`](../internal/runview/interruption.go),
  [`internal/runlist`](../internal/runlist/runlist.go), and
  [`internal/runwatch`](../internal/runwatch/runwatch.go); covered by
  `TestInterruptedListingsDoNotProbeExecutions` in
  [`conformance/04-coordination/coordinator_death_test.go`](../conformance/04-coordination/coordinator_death_test.go).
- **CLI-31** A run's coordinator records the rotari binary it runs in the run's
  `context.json` (`coordinator.binary`: `version`, `executable`, `size`, `modified`), and a detached
  `rotari web` records the same in its record (WEB-40); both are optional, absent in records an older rotari
  wrote, which older binaries ignore. Two binaries differ when the executable's path, size, or modification
  time differs; the version alone does not decide. When `rotari wait` attaches to a run whose coordinator is
  live and runs a different binary, it prints one line on stderr, also with `--json`, before following:
  `Note: run R is managed by rotari V (PATH), not this rotari V' (PATH').`, or `a different build of rotari V
  (PATH), not this one (PATH').` when the versions match. `rotari web --detach` reporting a running server,
  `rotari web --shutdown`, and a foreground `rotari web` noting a detached one print
  `Note: the detached rotari web (PID N) runs ...` the same way. The same binary, a record without one, and a
  coordinator that is not live print nothing. When this binary cannot be looked at, the note says the
  comparison could not be made and why. None of it changes a command's outcome. `rotari run` reporting an
  active run says nothing. Implemented in `cmd/rotari/binary_note.go`, `model.RunBinary`, and
  `projectrun.Runner.Binary`; covered by
  [`TestNotesAnotherRotariBinary`](../conformance/03-interfaces/binary_note_test.go) and the unit tests
  `TestBinaryNote` and `TestRunBinaryDiffers`.
- **CLI-30** An option value from the environment or a config file that the
  option cannot use is an error naming the option, the value, and its
  source: the variable, or the config scope and path. Examples are a boolean
  other than true or false, a number with a fraction for a whole-number
  option, a duration that does not parse, a value outside an option's
  choices, a table for a repeated option, and a list or table for a
  single-valued option, including `basedir` and `project-name`. The command
  fails even when a later source or the command line gives the option, and is
  never run with the built-in default in its place. A command reports only
  the options it has, so a root config value fails only the commands that
  read it. A top-level table named after a command, such as `[retry]` or
  `[wait]` in the template `rotari init` writes, is that command's section,
  not a value of another command's option of the same name. An empty variable leaves an option with typed values (boolean,
  number, duration, or choices) unset; a plain string option takes the empty
  string. `--help` still shows, with each problem as a warning on stderr and
  the built-in default in its place; a basedir or project name that cannot be
  used is a configuration error and follows CLI-17. Implemented in
  [`cmd/rotari/configured_value.go`](../cmd/rotari/configured_value.go), used
  by the option helpers in [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go),
  by `configLocation` in [`cmd/rotari/config.go`](../cmd/rotari/config.go),
  and by `readWebConfigured` for WEB-36; tested in
  [`conformance/03-interfaces/configured_values_test.go`](../conformance/03-interfaces/configured_values_test.go).
- **CLI-4** `show` for a run, `lineage RUN`, and the Web API's run
  `lineage_summary` group the run's failed and blocked jobs by the same
  causes, in text and in their `failures` JSON. Each job is classified on its
  own result, so array tasks and matrix members fall into their own causes: a
  block, cancellation, or timeout that rotari recorded comes first, then the
  job's latest saved rule diagnosis, then its remaining failure kind. A
  scheduler's time limit or a job's own exit 124, as from GNU `timeout`, is not
  rotari's timeout, which also records `timed out after ...`: it has the failure
  kind `timeout`, but its cause comes from its diagnosis or its other kinds, so
  its group does not advise `change --timeout`. A `missing_written` group's
  fix says that a retry alone checks the same declaration, and how to
  replace or clear it with `change -r RUN_ID --job-name NAME`
  (`--require-written`, `--clear-require-written`, keeping a warning with
  `--expect-written`) before `retry`. Groups
  list the most frequent cause first. A group's example line is its first
  job's matched diagnosis line, else its single-node logless startup summary
  (CLI-36), else its recorded error or saved `last_output_line`.
  Two or more such failed jobs on the same single node in the displayed
  run add a possible node issue and an `--exclude=NODE` suggestion to the
  first affected group, counting across causes. Count each executed job's final result once,
  excluding carried results. This changes neither cause nor retry selection.
  Each group counts its jobs by the distinct hosts of
  the attempts that produced their results, most first (`hosts` in JSON,
  `hosts: gpu12 ×5, gpu07 ×1` in text, the five most frequent and a count of
  the rest; RES-31); a job that never ran adds no host. In text, each group of the project's last
  finished run also prints a `retry:` command that previews a rerun of only
  that group's jobs, by `--filter-failure-cause` (SEL-11), which classifies
  each job as the groups do; it works as printed, also when the jobs of one
  group have another group's failure kind or diagnosis. The Web run page's
  Failure causes section shows the same command. `show` groups only the jobs its table
  lists. A job's cause is decided once, by `model.FailureCause` in
  [`internal/model/failure_cause.go`](../internal/model/failure_cause.go);
  the groups are built in
  [`internal/runlineage/failures.go`](../internal/runlineage/failures.go)
  (`FailureGroups`, with `TestFailureCauseFilterSelectsEachGroupExactly`
  checking them against the filter); the CLI text is in
  [`cmd/rotari/failure_groups.go`](../cmd/rotari/failure_groups.go), and the
  end-to-end check is
  [`conformance/03-interfaces/failure_groups_test.go`](../conformance/03-interfaces/failure_groups_test.go).
- **CLI-48** `lineage RUN` and the Web API's run `lineage_summary` count,
  per host where any of the run's jobs failed, how its jobs ended there:
  failed, failed within 60 seconds of their start, succeeded, and running
  (`nodes` in JSON, `Failures by node:` in text, the most quick failures
  first, at most ten hosts in text). Each executed job counts once, on the
  single host of the attempt that produced its result, timed from its
  wrapper's start or, without one, by Slurm's elapsed time; carried results,
  cancellations, and jobs on several hosts or with no host or start are left
  out, and a run whose counted jobs all ran on one host lists none. A host
  where two or more jobs failed within 60 seconds and none succeeded or ran
  longer, while a job on another host did, gets a `suggestion`. A quick
  failure does not count among those two when a job failed with the same
  cause (as `lineage` groups it) and exit code on a working host, one where
  a job succeeded or ran longer: it is the job's own. Neither does an unmet
  requirement that every node shares (RES-41), which in turn is another
  cause than one of the node's own. The same cause only on
  hosts where nothing worked leaves each its suggestion, and a Slurm job that
  failed at startup without logs always counts. The host's counts include
  every failure. The suggestion is for Slurm
  jobs to exclude it, with `exclude_option` `--exclude=NODE`, where NODE is
  the host's Slurm node name as RES-40 decides it from its failed jobs, and
  for other executors to check it. For jobs with their own executor options it says
  to add the option to them, since a run's `--executor-option` does not
  reach those jobs (`own_executor_options`). In text, while the run is
  active a suggested Slurm host prints a `resubmit:` command for the host's
  jobs with the option; once the run has finished as the project's last
  run, a `retry:` preview with `--filter-host HOST` and the option, unless
  the jobs have their own options; both work as printed, the resubmit after
  its confirmation. A suggested host also has a `probe_target`; for one
  whose Slurm node name is recorded, it is the `probe-hosts` (CLI-63) options that look at it
  now: `executor` `slurm`, `host`, `require_gpus` `1` when a job that failed
  quickly there had or asked for GPUs, and `require_writable`, at most three
  of the directories those jobs ran in. It also asks again, the newest ten,
  what the probes of the jobs that failed there found not met and no later
  one met, requiring at least as much: `require_gpus` (no more than the
  job was allocated, one when that is unknown), `require_cuda`, `require_cuda_init`,
  `require_free` (`DIR=SIZE`, from the size the report shows, a fraction
  rounded up to a MiB), `require_writable`, before the jobs' directories, and
  `require_readable`. A path that a job's wrapper could not read (RUN-42)
  counts as such a finding: the job's working directory and all of its
  `--require-readable` paths, since the error names only the first.
  Left out is what is not the node's: a shortage with a `scope`, CPUs and
  memory, and GPUs the job was not allocated. Text prints it as a `probe:` command,
  whatever became of the run since, which works as printed and records the
  probe in the run's state directory. `not_checked`, in text a `not checked:`
  line under the command, names the causes of those failures that the probe
  does not look at, as `lineage` groups them, the most frequent first: every
  cause but an unmet requirement of a job's own probe, or a path that its
  wrapper could not read (RUN-42), whose missed checks are
  all asked again, and "CUDA/GPU unavailable" (unless the driver is too old)
  and "NVIDIA GPU driver/device error" of a job with a GPU, for which
  `require_cuda_init` is asked. It is asked too when the log of one of the quick
  failures with a GPU, at most ten of them and the last 64 KiB of each, has a
  line that shows a fault of the GPU or its driver; that line is the host's
  `gpu_fault` (`job_id`, `evidence`), in text `GPU fault in the log of job`,
  and changes neither the cause recorded for the job nor the suggestion. A host known only by its hostname, as
  one of another executor's jobs, has a `probe_target` with `host_unconfirmed`:
  its `executor` is the jobs' own, else their run's, empty when neither was
  recorded, and since that may not know the host by its hostname, text prints
  no `probe:` command for it. The agent tool `rotari_run_summary`
  leaves `probe_target` out. A suggested host also gives `highest_load`, its
  node's load (RES-42) at the quick failure with the highest one-minute load
  average, in text as `at its busiest failure:`; it plays no part in the
  suggestion. The Web run page shows each suggestion under
  Failure causes, with a Probe now button (WEB-97). Counted by `NodeFailures` in
  [`internal/runlineage/nodes.go`](../internal/runlineage/nodes.go), from the
  attempt measured by `jobstatus.Execution` in
  [`internal/jobstatus/times.go`](../internal/jobstatus/times.go); the text
  and commands are in
  [`cmd/rotari/failure_groups.go`](../cmd/rotari/failure_groups.go)
  (`writeNodeFailures`, `nodeFailureHints`). Tested by
  [`TestFailuresByNodeSuggestExcludingANodeWhereJobsFailedQuickly`](../conformance/03-interfaces/failure_groups_test.go)
  and `TestFailuresByNodeLeaveOutTheJobsOwnFailures` in the same file.
- **CLI-51** `lineage RUN` prints the run's `Lifecycle:` as `show` does
  (`runLifecycleText` in [`cmd/rotari/show.go`](../cmd/rotari/show.go)): for
  an interrupted run, the coordinator's recorded stop (the signal, time,
  host, and allocation) or that no stop reason was recorded, the counts of
  jobs never submitted, running, and unknown, and the `unlock` and rerun
  commands. `lineage RUN --json` gives the same `interruption` object as
  `show --json`, `info --json`, and the Web run. Tested by
  `TestCoordinatorSIGTERMExplainsInterruptedRun` (recorded stop) and
  `TestOutputsOfJobsFinishingAfterTheCoordinatorAreJudged` (no recorded
  stop) in
  [`conformance/04-coordination`](../conformance/04-coordination/).
- **CLI-50** `lineage --latest RUN` follows each job of one run through the
  project's later runs, in start order, and reports the newest run that has
  the job, its job ID there, and its status, counted as `lineage RUN` counts
  a run. A later job continues an earlier one when its recorded origin
  names that job or a job that already continued it: retries and copies
  record origins, and `run` records one for a job whose definition matches
  the latest settled run; in one later run, these origins are matched
  first. A later job that no origin ties to the run's jobs continues the
  job of the same name (or, unnamed, the same job ID) that no origin in
  that run continues, unless two of the jobs share the name. Each job
  reports whether its newest result was carried and whether it was matched
  by origin or by name, and `--json` adds the later runs that continued any
  job and the newest run's lifecycle. `--latest` without exactly one run ID
  is a usage error. The matching is
  [`runlineage.Latest`](../internal/runlineage/latest.go) and the command
  `showLatest` in [`cmd/rotari/lineage.go`](../cmd/rotari/lineage.go).
  Tested by
  [`TestLineageLatestFollowsJobsToTheirNewestRun`](../conformance/03-interfaces/lineage_latest_test.go)
  and [`TestChangeRestoreKeepsSuccessBeforeRunCancellation`](../conformance/02-lifecycle/retry_provenance_test.go).
- **CLI-53** `run --dry-run --json` and `retry --dry-run --json` return
  `carried_jobs` in run-snapshot order, with the queued job, its source run
  and job, producing attempt and run when recorded, resolved status,
  acceptance, and exit code (`null` when no attempt evidence exists). Text
  previews summarize carried results by status and identify the source of
  each non-success. `--if-revision` also binds the carried source, attempt
  and verdict, so a change to any of them invalidates the plan. Implemented
  by `CarriedJobPreviews` and `PlanRevision` in
  [internal/projectrun](../internal/projectrun/); tested by
  `TestRetryPreviewsCarriedAttemptInCLIAndMCP`,
  `TestChangeRestoreKeepsSuccessBeforeRunCancellation` and
  `TestPlanRevisionIncludesCarriedProvenanceAndVerdict`.
- **CLI-54** A `change` that replaces a job's command alongside another
  edit requires `--` before the command. This prevents a split option value
  or a trailing guard flag from silently becoming part of a replacement
  command and applying the edit. The rejection happens before the queue is
  restored or written. An explicit separator still permits the combined
  edit; a command-only replacement remains accepted without one. Implemented
  in [`cmd/rotari/change.go`](../cmd/rotari/change.go); covered by
  `TestChangeRejectsSplitWordsAsACommandAlongsideEdits` in
  [`conformance/03-interfaces/change_command_separator_test.go`](../conformance/03-interfaces/change_command_separator_test.go)
  and `TestCmdChangeUpdatesExecutorEnvironmentAndCommandByJobID`.
- **CLI-55** One run that cannot be read, such as one whose `commands.json`
  or summary does not parse or whose attempts cannot be listed, fails none
  of `usage`, `/api/usage`, or duration estimates (`run --dry-run`,
  previews, `/api/queue-estimates`, `usage --estimate`) over a window or a
  set of projects. None of its attempts is counted or sampled; the others
  are. `usage` names it, with its state directory and the reason, in a
  warning and in `unreadable_runs` (`basedir`, `project`, `run_id`,
  `error`), once even when the history could not read it either; a
  preview warns `duration estimates: …`, and `/api/queue-estimates` lists
  it in `unreadable_runs`. A report of that one run (`--run-id`) has
  nothing else to show, so it fails with the reason. Implemented in
  [`internal/usage`](../internal/usage/usage.go) (`ScanAttempts`,
  `LoadHistory`); covered by `TestOneUnreadableRunDoesNotFailUsage` in
  [`conformance/03-interfaces/usage_test.go`](../conformance/03-interfaces/usage_test.go)
  and in [`internal/usage/usage_test.go`](../internal/usage/usage_test.go).
- **CLI-56** `rotari jobs --show GROUPS` lists only jobs in the named state
  groups, comma-separated: `running` (running, waiting, pending,
  suspended), `failed` (failed, blocked, cancelled), `succeeded`, and
  `other` (the rest); an unknown, repeated, or empty group is refused. The
  groups are `joblist.StateGroup`, which the Web UI's Recent jobs page
  (WEB-93) shares, and narrow together with the result and state options.
  A failed job's `--json` row has `failure_cause` (`kind`, `name`, as
  `runlineage.Failure` gives them) and `followup` (`state`:
  `still_failing`, `fixed`, `failed_again`, `in_progress`, or `unknown`;
  `latest_run_id`, `latest_job_id`): its job followed through the
  project's later runs in start order (`runview.RunsByStart`) with
  `runlineage.Latest`; later runs that only carried the failure on leave
  it still failing, and once a later run failed the job again it is
  `failed_again` even if newer ones only carried that on. With only failed jobs asked for (`--failed`, or `--show
  failed`) the default table adds `CAUSE` and `SINCE`. A state directory
  whose jobs cannot be read, a run whose job list cannot be, or a run a
  follow-up cannot read, is named in a
  warning and the rest is listed; the command fails only when no state
  directory could be read. Implemented in
  [`internal/joblist`](../internal/joblist/across.go) (`CollectAcross`,
  `Select`, `AnnotateFailures`) and
  [`cmd/rotari/jobs.go`](../cmd/rotari/jobs.go); covered by
  `TestJobsShowsStateGroupsAndFailureCauses` and
  `TestJobsNamesAnUnreadableRunAndKeepsFailedAgain` in
  [`conformance/03-interfaces/jobs_groups_test.go`](../conformance/03-interfaces/jobs_groups_test.go)
  and the tests in
  [`internal/joblist/across_test.go`](../internal/joblist/across_test.go).
- **CLI-5** `projects` shows each project's
  last run and its result, and the commands it suggests work as printed, with
  their placeholders filled in, for every listed project. A suggestion names
  the basedir when a listed project lies outside the default state
  directory, since `ROTARI_BASEDIR` counts as an explicit `--basedir`. The
  list is in [`cmd/rotari/projects.go`](../cmd/rotari/projects.go)
  (`showProjectsForBaseDirs`), with the end-to-end check in
  [`conformance/03-interfaces/project_list_test.go`](../conformance/03-interfaces/project_list_test.go).
- **CLI-6** The listing window, `jobs --since` and `runs --since`, takes a Go
  duration such as `24h` or `90m`, or a whole number of days such as `7d`;
  anything else is rejected. The commands default to `1d`; running jobs and
  active, interrupted, or incomplete runs are included regardless of age.
  `jobs --since 0` keeps unfinished jobs and excludes finished history;
  use `--running` or `--filter-running` to select only running-state jobs.
  The Web Recent jobs page selects windows and ranges instead (WEB-23). Both commands
  parse it with
  `joblist.ParseSince` in [`internal/joblist/joblist.go`](../internal/joblist/joblist.go),
  with the end-to-end check in
  [`conformance/03-interfaces/jobs_presentation_test.go`](../conformance/03-interfaces/jobs_presentation_test.go).
- **CLI-28** `runs` lifecycle filters select the `STATUS` lifecycle labels:
  `running`, `interrupted`, `incomplete`, `finished`, `failed`, and `cancelled`.
  Each `--filter-*` form has a shorter alias, multiple lifecycle filters
  combine with OR, and the selected statuses are further narrowed by `--since`.
  CLI metadata drives help, schema, and shell completion; filtering is applied
  after the normal recent-run window. Covered by
  [`cmd/rotari/lists.go`](../cmd/rotari/lists.go),
  [`conformance/03-interfaces/jobs_presentation_test.go`](../conformance/03-interfaces/jobs_presentation_test.go),
  and the contract row in [`contracts/README.md`](README.md).
- **CLI-27** Result filters have discoverable named options:
  `--filter-failed`, `--filter-unfinished`, and `--filter-success`, with
  `--failed`, `--unfinished`, and `--success` as short forms. `jobs` also has
  named execution-state options such as `--filter-running` (`--running`).
  Result filters combine with each other using OR; for `jobs`, result and
  state filters combine using AND across the two dimensions. CLI metadata
  drives help, schema, and shell completion. Result selection is shared
  through `jobResultOptions` and `jobfilter.Filter.Selects`; state matching
  for `jobs` filters the collected `joblist.Row` projection. Covered by
  [`cmd/rotari/job_filter_flags_test.go`](../cmd/rotari/job_filter_flags_test.go),
  [`cmd/rotari/jobs_test.go`](../cmd/rotari/jobs_test.go), and
  [`conformance/03-interfaces/jobs_presentation_test.go`](../conformance/03-interfaces/jobs_presentation_test.go).
- **CLI-7** The commands that change a project's queue or run history
  (`add`, `change`, `copy`, `delete`, `import`, `remove`, `reset`) take
  `--dry-run`, which writes nothing and prints the change and the project
  revision (`project.Revision`, a hash of `queue.json` and `meta.json`, so
  any run's start or end changes it) that `check` also reports, and
  `--if-revision REVISION`, which applies the
  change only while the project is still at that revision, compared under the
  state lock, and prints the new revision. A stale revision fails and changes
  nothing. The rule is implemented once in `project.EditGuarded` and
  `project.EditQueueGuarded` in
  [`internal/project/edit.go`](../internal/project/edit.go); the end-to-end
  check is
  [`conformance/03-interfaces/guard_test.go`](../conformance/03-interfaces/guard_test.go).
  After restoring a run and applying an edit, [`change --run-id`](../cmd/rotari/change.go)
  confirms once that only the queue changed, not the saved run, and that the
  queue now holds all of that run's jobs, successful ones included. The line
  precedes any new revision and is absent on dry runs, failures, `--quiet`
  and edits without a restore. An edit of an empty queue fails, saying that
  `--run-id` would first copy all of a run's jobs into the queue
  (`TestRunRestoringEditsSayTheyReplaceTheQueue`).
  `run` and `retry` take the same options: `--dry-run` lists the jobs the run
  would execute, planned by `projectrun.Runner.PlanRun` as the run itself is,
  with each task of an array that runs whole listed (`run.PlanRerun` keys the
  plan by job ID) and a job that executes only because a job it depends on
  executes marked `depends_on_rerun=NAME` (`run.Plan.RerunDependencies`). The
  revision a run preview prints is the queue's revision
  (`project.QueueRevision`, a hash of `queue.json` alone, starting with `q`)
  and, after a dot, a hash of the jobs the plan executes and carries, any
  resubmit options it reuses (RUN-47), and the run it builds from when the
  plan depends on it: a snapshot of a saved run, carried results, or a
  selection by a scope, results or `--filter-*` conditions
  (`projectrun.PlanRevision`). A plain run of the queue executes every queued
  job whichever run is the latest, so its revision leaves the latest run out.
  `--if-revision` with it starts the run only while the queue is at that
  revision and the run's own plan has the same hash, compared again by the
  supervisor when it begins the run, so a start whose options select other
  jobs than its preview is refused and changes nothing
  (`projectrun.CheckRunQueueRevision`, `projectrun.CheckRunPlanRevision`).
  Another run of the project starting or ending changes neither (CORE-5).
  `check` reports both revisions: `revision`, the project revision that the
  edits above take, and `queue_revision`, which without a plan hash guards
  the queue only. The kinds are not interchangeable: an edit given a run's
  revision and a run given a project revision are refused with
  `project.ErrRevisionKind`, naming the kind the command takes, never
  compared. For async starts, the accepted revision and request fingerprint
  are recorded: replaying the same request returns its run ID, while
  different inputs with that revision are refused (RUN-49). A fresh preview
  can still intentionally create an independent run: when the accepted start
  left the queue unchanged, such as a retry of a saved run, the fresh preview
  reports the next revision that no start has taken
  (`projectrun.RunRevision.Plan`), and a synchronous start with the accepted
  revision is refused. Covered by
  `TestRunPreviewMatchesTheRun` in
  [`conformance/03-interfaces/guard_test.go`](../conformance/03-interfaces/guard_test.go)
  and `TestSiblingRunsLeaveARunPreviewValid` in
  [`conformance/02-lifecycle/concurrent_runs_test.go`](../conformance/02-lifecycle/concurrent_runs_test.go).
- **CLI-11** When a command names a project that its state directory does not
  have, the error lists the available projects in the selected state directory,
  sorted by name, with a `--project-name` hint, or `(none)` when it has no
  projects. If that list cannot be read, it is omitted rather than reported
  as empty. The error also lists the other registered state directories that have a
  project of that name, each with its last run's ID, status, and failure
  count, and says to select one with `--basedir`; cross-basedir `jobs` can list
  the project without extra flags, and `rotari basedirs` shows the registered
  state directories. A project that no registered state directory has gets
  no alternate-directory hint.
  Implemented once in `resolve.RegisteredProjectBaseDirs`, used by
  `resolve.RequireProject` and `rotari jobs`; checked by
  `TestMissingProjectNamesWhereItIs` in
  [`conformance/03-interfaces/project_list_test.go`](../conformance/03-interfaces/project_list_test.go)
  and `TestMissingTargetDiagnostics` in
  [`conformance/01-resolution/missing_project_test.go`](../conformance/01-resolution/missing_project_test.go).
- **CLI-8** `run` and `retry` reject `--async` with `--dry-run`: a preview does
  not start a run, so asynchronous return behavior cannot apply. The rejection
  names both options and changes no project state; see
  [`cmd/rotari/run_command.go`](../cmd/rotari/run_command.go) and
  [`conformance/03-interfaces/pairruns/flag_pair_run_test.go`](../conformance/03-interfaces/pairruns/flag_pair_run_test.go).
- **CLI-9** `run` and `retry` report selector/result-filter conflicts in either
  flag order. Stage or matrix scopes combine with result filters; direct job
  selectors do not combine with result or `--filter-*` selectors. Dry-run
  plans use the same rules: partial arrays select individual matching tasks;
  `--partial-array=false` plans the whole array when any task matches. See
  [`internal/projectrun/plan.go`](../internal/projectrun/plan.go) and
  [`conformance/03-interfaces/pairruns/flag_pair_run_test.go`](../conformance/03-interfaces/pairruns/flag_pair_run_test.go).
- **CLI-10** When `run --dry-run --run-name NAME` is given, the preview includes
  `run_name=NAME` in its summary. A dry run does not persist or reserve that
  name. See [`cmd/rotari/run_command.go`](../cmd/rotari/run_command.go) and
  [`conformance/03-interfaces/pairruns/flag_pair_run_test.go`](../conformance/03-interfaces/pairruns/flag_pair_run_test.go).
- **CLI-12** `wait --json` emits one JSON object for a completed run; with
  `--until-failure`, it emits the running run ID and its final-failure groups
  when it returns before completion. The wait is bounded by the selected
  `--timeout`, whose explicit CLI value takes precedence over environment and
  configuration. Checked by
  [`conformance/03-interfaces/pairruns/flag_pair_wait_test.go`](../conformance/03-interfaces/pairruns/flag_pair_wait_test.go).
- **CLI-14** For a completed run, text `wait` prints the same completion
  message as `run`, including each summary, carried, and origin line exactly
  once and ending with a newline. For a failed run, the message groups the
  failed and blocked jobs by cause as `lineage RUN` does, marks carried
  failures, and does not list each failed job, so it stays short however many
  jobs fail. Both use
  [`cmd/rotari/run_completion.go`](../cmd/rotari/run_completion.go);
  checked by [`conformance/03-interfaces/wait_test.go`](../conformance/03-interfaces/wait_test.go).
- **CLI-19** Synchronous `run`/`retry` and `wait` enter one post-start follower
  and per-client attachment lifecycle. The startup pipe carries only request
  and acceptance/rejection (with the committed run ID); progress and control
  after acceptance use the run's files and shared job-control operation.
  Each client owns a separate process-held session lock and record under
  `.rotari-attachments/`. Aggregate attachment is derived from live sessions;
  ending one client never detaches another, and implicit waiters register
  their own session for each still-running run under the project state lock,
  so several waiters can follow one run. An async
  run creates no session until `wait` attaches. Web and MCP reads are not
  attachments.

  Text followers render job-start, retry, final-failure, and progress-count
  events from `progress.jsonl`, draining final events before completion. A
  final failure's event gives the job's recorded error, such as a rejected
  submission, on one line cut to 200 bytes (`TestLiveFailureNamesItsError`);
  a plain non-zero exit has none. Every
  progress count, including the first, is out of the jobs the run executes, not
  the results it carries. `run`
  reads from the run's beginning; `wait` prints `=== Run attached ===` and the
  latest progress snapshot, skips older event history, and does not replay
  progress for an already finished run. An absent journal remains compatible
  with old runs. Partial lines are deferred; malformed complete lines are
  reported and skipped without losing later events. Quiet suppresses normal
  progress and completion but keeps diagnostics, errors, run warnings, and
  timeouts. JSON
  never emits text progress, still holds a session while following an active
  run, and emits results in selector order. Ctrl-D releases only the caller's
  session, and a detached synchronous `run`/`retry` names its run ID and the
  `rotari wait` command that follows it (`TestRunTerminalControlsPrintOutcomeOnce`
  in [`conformance/03-interfaces/run_terminal_test.go`](../conformance/03-interfaces/run_terminal_test.go));
  timeout and `--until-failure` also release only that session without
  cancelling work. Ctrl-C cancels every still-active selected run and exits
  130. Explicitly selected active runs may have multiple followers and warn
  when another session is attached. The warning inspects the run phase, lock,
  and attachment under the project state lock and tolerates the run lock
  being removed afterward by completion, so a successful or cancelled run
  does not become a missing-lock error. Checked
  by `TestWarnAttachedWaitTargetSerializesWithRunCompletion` and
  `TestWarnAttachedWaitTargetToleratesRemovedRunLock` in
  [`cmd/rotari/wait_test.go`](../cmd/rotari/wait_test.go) and
  `TestWaitInterruptCancelsRun` in
  [`conformance/03-interfaces/wait_test.go`](../conformance/03-interfaces/wait_test.go).
  Implicit selection skips any run with a
  valid session.

  Unexpected disconnect defaults to detach. With
  `--disconnect-action cancel` / `ROTARI_DISCONNECT_ACTION=cancel`, the
  supervisor detects a same-host dead process by its released session lock and
  recorded process-start identity, then requests cancellation of that fixed
  run ID. A suspended client retains its lock. A remote client's liveness is
  unknown and is treated as live; cancel-on-disconnect cannot promise to detect
  a lost remote client. Detection polls every 100 ms plus filesystem and
  cancellation latency. Startup sessions are reserved before launch and bound
  before acceptance; a lost acknowledgment is not retried, and a bound stale
  session remains observable to the supervisor. Implemented in
  [`cmd/rotari/run_command.go`](../cmd/rotari/run_command.go),
  [`cmd/rotari/wait.go`](../cmd/rotari/wait.go),
  [`internal/attachment/session.go`](../internal/attachment/session.go),
  [`internal/server/client.go`](../internal/server/client.go),
  [`internal/server/serve.go`](../internal/server/serve.go), and
  [`internal/supervisor/run.go`](../internal/supervisor/run.go). Package and
  binary checks include `TestWaitAttachmentIsSharedAndImplicitWaitFollowsIt`,
  `TestConcurrentImplicitWaitReservationsAreIndependent`,
  `TestWaitWithoutSelectorWaitsForRunsThisProcessStarted`,
  `TestSynchronousRunInterruptCancelsAcceptedRun`,
  `TestSessionLivenessSurvivesSuspendAndDetectsSIGKILL`,
  `TestRunClientDisconnectDetachesByDefaultAndCanCancel`, and
  `TestWaitClientDisconnectDetachesByDefaultAndCanCancel`.
- **CLI-32** `wait` takes several selectors, which may name runs of different
  state directories, such as those of other repositories, and by default
  returns when every selected run has ended, with the highest exit code.
  `wait --any` returns as soon as one selected run has ended, or with
  `--until-failure` has a final failure, as a shell's `wait -n` does. It
  reports every selected run that ended by then, in selector order and with
  the highest of their exit codes, stops following the others without
  cancelling them, and in text output lists them under `Still running:` with a
  `rotari wait --any` command that waits for the next. A selected run that has
  already ended ends the wait at once, as do projects and run names with no
  active run, which select their latest ended run. A timed-out run does not
  count as ended: when every selected run times out, `wait --any` exits 1.
  `--any` is command-line-only, so neither the environment nor configuration
  changes when an unchanged `wait` command returns. Implemented in
  [`cmd/rotari/wait.go`](../cmd/rotari/wait.go); checked by
  `TestWaitAnyReturnsWhenTheFirstRunEnds` in
  [`conformance/03-interfaces/wait_test.go`](../conformance/03-interfaces/wait_test.go).
- **CLI-33** An unknown command under `notes`, `stickies`, or `server` reports the
  available subcommands. `notes --json` and `stickies --json` additionally point to
  their `list --json`. An unknown top-level command exits 1 naming a
  close command or the available ones, whatever options follow it, `--help`
  included: options are read only for commands that exist. Implemented in
  [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go) and
  [`cmd/rotari/main.go`](../cmd/rotari/main.go), and checked by
  [`conformance/03-interfaces/subcommand_guidance_test.go`](../conformance/03-interfaces/subcommand_guidance_test.go).
- **CLI-52** An unknown long option names the command's options it most
  likely meant: up to three options it begins, such as `--project-name (-p)`
  for `--project`, or else the single closest one within two edits, and
  nothing when that is ambiguous. Every command reports it alike, including
  `add` and `change`, which read only the options before the job command,
  followed by a pointer to the command's help; with `--json` it is the
  error's `message`. The option is still rejected: rotari does not guess
  which option was meant. Implemented by `cliFlagErrorIn` in
  [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go), and checked by
  `TestUnknownOptionsNameTheOptionMeant` in
  [`conformance/03-interfaces/subcommand_guidance_test.go`](../conformance/03-interfaces/subcommand_guidance_test.go).
- **CLI-15** A single-value CLI option may be specified only once in an
  invocation; a second occurrence is rejected before command effects. Options
  declared repeatable remain repeatable, including short and long aliases of
  the same option. The shared checks are in
  [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go), with parser tests in
  [`cmd/rotari/cli_spec_test.go`](../cmd/rotari/cli_spec_test.go) and an
  executable-level check in
  [`conformance/03-interfaces/flag_pair_projections_test.go`](../conformance/03-interfaces/flag_pair_projections_test.go).
- **CLI-16** `show` of one executed job lists the artifact candidates its
  attempt recorded (RUN-9) after the command: what the showing host finds at
  each path now (`file`, `directory`, `other`, `missing`, or `unknown` for a
  path whose base is unknown or ambiguous), the path relative to the job's working
  directory when under it, and where it was found. When a candidate comes
  solely from a bare positional argument to a recognized shell script, is
  missing in the working directory and names a regular file beside the
  script, it reads `unknown` and its origin names that possible file.
  Its recorded path, preview target and discovery notes do not change.
  It lists at most 20 and
  names `show -j ATTEMPT --artifacts` for the rest; an attempt without a
  record reads `(not recorded)`, unlike `none found`, and one whose record
  cannot be read, or cannot be found because the run that carries it is
  unreadable, reads `unreadable` with the reason (`error` in JSON and the Web
  API; `TestListArtifactsReportsAnUnreadableRecord`). `--artifacts` lists
  every candidate and the discovery notes instead of the logs, requires one
  job, and is rejected with log, follow, stream, JSON, report, queue, list,
  and result-filter options. `show -j JOB --json` carries the same listing per
  job. A carried job shows the candidates of the attempt that produced its
  result. The listing is built once in `jobstatus.ListArtifacts`
  ([internal/jobstatus/artifacts.go](../internal/jobstatus/artifacts.go)) and
  printed by [`cmd/rotari/show_artifacts.go`](../cmd/rotari/show_artifacts.go);
  covered by `TestShowListsArtifactCandidates` and
  `TestShowDistinguishesWrapperArgumentsFromMissingFiles` in
  [conformance/03-interfaces/artifacts_test.go](../conformance/03-interfaces/artifacts_test.go).

- **CLI-17** Configuration-loading commands remain able to show their help
  when configuration loading fails: they warn on stderr, show help using
  built-in and environment defaults on stdout, and exit zero. Successfully
  loaded configuration still supplies help defaults. Normal execution fails
  on configuration errors; help tokens used as option values, after `--`, or
  within `add`/`change` job commands do not bypass that failure.
  `add --help` explains automatic comparison of explicit environment keys,
  without promising required-variable inference. `run`/`retry --help`
  distinguish post-execution overlap/expected-write warnings from prevention
  and direct users to `rotari config --notifications` and `[command]` for
  coordinator-side finish hooks. The same guidance is in `schema --json`
  and the generated CLI reference.
  Implemented in [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go) and
  [`cmd/rotari/config_help.go`](../cmd/rotari/config_help.go), with parser tests
  in [`cmd/rotari/config_help_test.go`](../cmd/rotari/config_help_test.go) and
  binary coverage in
  [`conformance/03-interfaces/config_help_test.go`](../conformance/03-interfaces/config_help_test.go).

- **CLI-18** A successful `add` warns on stderr when an added execution unit
  shares its fingerprint with another unit in the resulting queue. It reports
  each affected fingerprint group once, with job IDs and available names,
  asking whether the same command was accidentally added twice rather than
  using fingerprint terminology, without rejecting or deduplicating jobs.
  Unrelated existing duplicates do
  not warn. The warning remains visible with `--quiet` and in `--dry-run`
  previews. Array tasks are separate units and matrix members retain their
  expanded parameters; equality uses the existing fingerprint definition,
  not executor, timeout, or retry settings. Implemented in
  [`internal/queueops/add.go`](../internal/queueops/add.go) and rendered by
  [`cmd/rotari/add.go`](../cmd/rotari/add.go), with binary coverage in
  [`conformance/03-interfaces/add_warning_test.go`](../conformance/03-interfaces/add_warning_test.go).
- **CLI-25** rotari starts a job's command without a shell, so an argument
  such as `$LR` or `${LR}` reaches the command as written. A successful
  `add`, and a `change` that replaces the command, warn once on stderr,
  naming each such argument and showing how to read the variable or run the
  command through `sh -c`; the jobs are still added or changed. A command a
  shell runs with `-c` (`sh`, `bash`, `dash`, `zsh`, or `ksh`) is not warned
  about, since its shell expands the script. The rule is
  `model.UnexpandedVariables`, used by `queueops`; covered by
  `TestAddWarnsAboutUnexpandedVariables` in
  [`conformance/03-interfaces/add_warning_test.go`](../conformance/03-interfaces/add_warning_test.go).
- **CLI-35** A successful `add`, preview included, warns on stderr when an
  added job does not set a variable that the earlier job of the same script
  set with `--env`, naming the variables, the earlier job and its project,
  and the `--env` options to add; the jobs are still added. Values are not
  compared, nor `ROTARI_*` variables or matrix dimensions. The earlier job is
  the last job of the same script in the project's queue, or, when it has
  none, in the other projects of the basedir whose queues changed in the
  last 30 days, most recently changed first. The script is the command's
  program, or the script or module an interpreter (`python`, a shell, `uv
  run`, `env`) is given; for `sh -c SCRIPT`, that of the script's first
  command. Added jobs lacking the same variables of the same earlier job,
  such as matrix members, share one warning. A `change --env` that leaves a
  job without a variable it had warns that `--env` replaces the whole
  environment. `change --set-env KEY=VALUE` adds or replaces a key without
  dropping the others; it is incompatible with `--env` and `--clear-env`,
  and cannot override a matrix dimension. Implemented in
  [`internal/queueops/env_drift.go`](../internal/queueops/env_drift.go);
  covered by `TestAddWarnsAboutAForgottenEnvironmentVariable` and
  `TestChangeWarnsWhenEnvDropsAVariable` and
  `TestChangeSetEnvMergesOnlySelectedKeys` in
  [`conformance/03-interfaces/add_warning_test.go`](../conformance/03-interfaces/add_warning_test.go).
- **CLI-41** `add`, `change`, and workflow import warn without refusing when
  per-job `expect_written` or `require_written` declarations may collide with
  another queued job or a recent declaration in another project of the same
  basedir. `check` and MCP `rotari_check_project` report queued collisions;
  run/retry previews report collisions among selected jobs and against recent
  written history (RUN-34). Covered by
  `TestDeclaredOutputCollisionsWarnAtAddAndRunPreview` in
  [`conformance/02-lifecycle/declared_outputs_test.go`](../conformance/02-lifecycle/declared_outputs_test.go).
- **CLI-26** `bug-report` collects evidence for a rotari bug report: the
  build, what it was installed from (CLI-66), and its executable's SHA-256
  and modification time, the host, the basedir's
  filesystem type and clock offset from the host, registered basedirs and
  whether they exist, the bounded Web event history from the master directory,
  configuration files, `ROTARI_*` variables, `info` and `check --deep`,
  the end of `server.log`, and, for a run (`--run-id`, the run of an attempt
  ID given with `--job-id`, or else the run `show` would show: the active
  run, then an interrupted run, then the latest run, found without removing
  a stale lock, which is itself evidence), the run's state files including
  `cancels.jsonl` (CAN-9), which identifies each job's latest attempt and
  whether it was finished when the cancellation was handled, and
  `heartbeat.json`, the state files of every attempt of its jobs that did
  not succeed or that `--job-id` names, the
  last 64 KiB of their output, their `scheduler_events.jsonl`, and the
  scheduler's queue and accounting queries run now. It prints a Markdown
  summary, or with `--output` writes a new `.tar.gz` holding the summary and
  the files; an existing file is never replaced. Secrets appear in neither,
  with or without `--no-redact`: values under keys that look secret in
  configuration and state files, `ROTARI_*` values that look secret, and job
  environment values other than rotari's own `ROTARI_*` ones are replaced
  with `[REDACTED]`. `--no-redact` only keeps paths and hostnames. Job output
  and command lines are not scanned for secrets, and the summary says so.
  Path redaction replaces paths and nothing else: JSON, JSON Lines, and TOML
  files, and the summary's copies of JSON files, are redacted in their
  decoded strings, so an escape such as `\n` is never read as part of a
  path and a Windows path's escaped backslashes do not hide it; other text
  is matched only where an absolute path or a drive letter of its own can
  start, not inside a word, a longer path, or a URL.
  Implemented in [`internal/bugreport`](../internal/bugreport/); covered by
  `TestBugReportNeverIncludesSecrets`, `TestBugReportRedactsOnlyPaths`, and
  `TestBugReportCollectsTheActiveRunAndItsCancels` in
  [`conformance/03-interfaces/bug_report_test.go`](../conformance/03-interfaces/bug_report_test.go).

- CLI colors are semantic presentation, not machine-readable output. They are
  emitted only on TTY streams; redirected and piped output remains plain text.
- Red denotes errors and failed results; green denotes success; yellow denotes
  warnings, running/blocked state, retries, and recovery/cancellation; cyan
  denotes informational labels and suggested actions; white denotes values.
- Parsers and tests must rely on text, not ANSI sequences or color choice.
- `check --json` emits the same result as its text view. `queued` is a JSON
  number when known and `null` when an active or interrupted project's queue
  cannot be read; `run_id` is omitted when no run is associated with the state.
  JSON output is emitted even if quiet is configured, including for a runnable
  project; see [implementation](../cmd/rotari/check.go) and
  [tests](../cmd/rotari/check_test.go).
- `show` uses a lazy pager. `--no-pager` and non-TTY output go directly to
  stdout. On a TTY, output of at most 24 lines is direct; longer output uses
  `$PAGER`, defaulting to `less -R`. Pager failure falls back to stdout.
- **CLI-29** `show --no-logs` shows one job or attempt's normal details,
  including notes and artifacts, without log contents or automatic log
  following, including on a TTY during an active run. It works for array
  tasks, matrix members, older attempts, and carried results; queued jobs
  show their definition. It rejects a project, run, or whole-array target
  and combinations with `--logs`, `--failed-logs`, `--follow`, `--stream`,
  `--tail`, `--json`, `--report`, `--artifacts`, or `--wide`.
  Implemented in [`cmd/rotari/show.go`](../cmd/rotari/show.go), tested in
  [`cmd/rotari/show_no_logs_test.go`](../cmd/rotari/show_no_logs_test.go) and
  [`conformance/03-interfaces/show_no_logs_test.go`](../conformance/03-interfaces/show_no_logs_test.go).
- **CLI-68** `show --log-only` prints the log of one job or attempt and nothing
  else on stdout: no details, notes, or labels, also for an interrupted run or a
  carried job, whose log is the one RES-27 names. The bytes are unchanged, except
  that a newline separates stdout stored apart from stderr if stdout ends without
  one. `--tail N` prints the last N lines of each stream. `--stream` selects a
  stream stored apart, and is refused for a merged log rather than ignored. An
  empty log succeeds; a job without a log fails and says why on stderr. A job
  that is queued again has its log in the latest run. It does not follow a running
  job. It rejects a project, run, or whole-array target and combinations with
  `--logs`, `--failed-logs`, `--no-logs`, `--follow`, `--json`, `--report`,
  `--artifacts`, `--wide`, or `--queue`. It has no environment variable, which
  would break other views. The Python client's `Job.log()` returns its output.
  Implemented in [`cmd/rotari/show_log_only.go`](../cmd/rotari/show_log_only.go),
  tested in
  [`conformance/03-interfaces/show_log_only_test.go`](../conformance/03-interfaces/show_log_only_test.go).
- **CLI-36** `show -j` prints as `Status:` the outcome the shared chain
  resolved (`jobstatus.Job.Outcome`), never a wrapper's process exit that a
  later step overrode: a required-output miss reads as that failure (RUN-33).
  When a latest attempt has no terminal attempt record and the run records an
  error for it, in its summary or in the attempt's `final_result.json` (such
  as a failed scheduler submission), `show -j` shows that resolved failure as
  `Status: CODE (ERROR)` and in the Attempts table and explains the error when
  its log is absent. Recorded text in the `Status:` line is printed on one
  line, control characters replaced by spaces, and cut after 500 characters.
  Older attempts do not inherit the latest summary result. When the selected logs of a
  failed Slurm attempt have no content, `show -j`, `--logs` and `--failed-logs`
  show its recorded Slurm ID, any saved queue and accounting observations,
  the default output routing, and commands to check accounting and log paths.
  For `FAILED`, `NODE_FAIL` or `BOOT_FAIL` from `sacct` with no logs,
  summarize the recorded allocation node list, elapsed seconds, State and raw ExitCode (DUR-10)
  when available. Zero through five seconds is a startup failure. An empty
  selected stream alone does not establish that both logs are empty.
  Diagnosis records `no_log` only for empty or absent output, never a read
  error. Startup failures mention a possible node issue, not a proven cause.
  An affected job also shows the same-node hint (CLI-4) once failures are final,
  suggesting `--exclude` without changing submission options.
  This does not query Slurm or read a guessed file. See
  [scheduler.go](../internal/model/scheduler.go) and
  `TestSlurmStartupFailuresNameNodeAndElapsedTime` in
  [failure_groups_test.go](../conformance/03-interfaces/failure_groups_test.go).
  Implemented in
  [`cmd/rotari/show.go`](../cmd/rotari/show.go), covered by
  [`conformance/03-interfaces/show_summary_failure_test.go`](../conformance/03-interfaces/show_summary_failure_test.go).
- **CLI-20** Every command option has a corresponding CLI-default environment
  variable, named by its explicit mapping or `ROTARI_<COMMAND>_<OPTION>`.
  Options marked `CommandLineOnly` in the CLI specification are the only
  exceptions: explicit configuration selection, safety/confirmation and
  revision guards, one-invocation filters, explicit job-definition/path
  settings, and the schema protocol switch must not be supplied implicitly.
  The CLI reference marks these exceptions as `CLI only`.
  The CLI schema and `rotari env` list the mapping; the mapping
  and exception coverage are checked by
  [`cmd/rotari/main_test.go`](../cmd/rotari/main_test.go) and
  [`conformance/03-interfaces/environment_contract_test.go`](../conformance/03-interfaces/environment_contract_test.go).

### Quiet output contract

- `--quiet` and `ROTARI_QUIET=true` are equivalent global defaults for all
  commands that support quiet output. Each command also accepts its own
  environment default (`ROTARI_ADD_QUIET`, `ROTARI_COPY_QUIET`,
  `ROTARI_CHANGE_QUIET`, `ROTARI_REMOVE_QUIET`, `ROTARI_RESET_QUIET`,
  `ROTARI_CHECK_QUIET`, `ROTARI_RUN_QUIET`, or `ROTARI_WAIT_QUIET`), which overrides the global
  value. `retry` shares `ROTARI_RUN_QUIET`. Config files support
  root `quiet` and command-specific values such as `add.quiet` and `run.quiet`
  with the same precedence.
  The shared environment-variable mapping is defined in
  [`cmd/rotari/environment.go`](../cmd/rotari/environment.go) and
  [`cmd/rotari/cli_spec.go`](../cmd/rotari/cli_spec.go).
- For `run`, quiet is carried in the server request as `Request.Quiet`; the
  client suppresses successful progress and completion output. Job failures,
  startup errors, and other command errors remain visible, and synchronous
  `run` still returns a non-zero status when a job fails.
- The same success-silent/error-visible rule applies to queue-editing commands
  (`add`, `copy`, `change`, `remove`, `reset`, and `check`). The protocol field
  is defined in [`internal/server/protocol.go`](../internal/server/protocol.go),
  with client behavior covered by
  [`cmd/rotari/server_test.go`](../cmd/rotari/server_test.go).
  The machine-readable `check --json` output is not suppressed by quiet.

## MCP tools

`rotari mcp` serves the agent profile over stdio by default, or its separate
CLI profile over stdio or a resident Unix socket; see
[docs/MCP.md](../docs/MCP.md). The tools present the same shared functions
as the CLI and hold no rules of their own.

- **MCP-1** A tool that changes a project comes as a read-only preview and a
  write. The preview (`rotari_preview_import`, `rotari_preview_run`) changes
  nothing and returns the revision the CLI's `--dry-run` prints, planned as
  it plans: the project revision that `check` reports for an import, and that
  revision with the plan's hash for a run (CLI-7). The write (`rotari_import`,
  `rotari_start_run`) requires that revision and applies only while it still
  holds; otherwise it fails and changes nothing. A run the write starts
  executes the jobs its preview listed, and a start whose inputs plan other
  jobs is refused. `use_resubmit_options` opts into RUN-47 on both calls;
  the agent preview gives a `resubmit_option_count` per affected job instead
  of disclosing option values. Start output includes `interrupted_runs` when unresolved
  siblings exist, warning that jobs may survive and recovery precedes reuse.
  `rotari_check` and project overviews expose `active_runs` and
  `interrupted_runs` separately from readiness and `last_run_lifecycle`.
  The tools are in
  [`internal/mcp/write.go`](../internal/mcp/write.go), with the end-to-end
  check in
  [`conformance/03-interfaces/mcp_test.go`](../conformance/03-interfaces/mcp_test.go).
- **MCP-2** `rotari_export_run` returns a run's workflow manifest as a
  view for reading: environment values and executor options are replaced
  with `[REDACTED]` and paths are redacted where detected, while
  `rotari export` keeps them. The MCP import tools refuse a manifest that
  still holds such a placeholder. Implemented in
  [`internal/mcp/export.go`](../internal/mcp/export.go); checked by
  `TestMCPExportIsARedactedViewThatImportRefuses` in
  [`conformance/03-interfaces/mcp_test.go`](../conformance/03-interfaces/mcp_test.go).
- **MCP-3** `rotari_run_summary` reports a run's `state` as `rotari wait`
  decides it, with `project.RunPhaseOf`: `running` while the run holds the
  run's own lock, from the moment `rotari_start_run` returns its ID,
  then `finished`, `interrupted`, or `ended`. A run that has not written its
  jobs yet is `running` with no jobs, not an error. No MCP tool's error
  names a state directory: each tool is added through one wrapper that
  replaces registered basedirs with `BASEDIR`. The `warnings` of the import,
  check, preview, and start tools do so too and redact other paths and
  hostnames where detected (`agentWarnings`, `TestRunToolsWarnWithoutPaths` in
  [`internal/mcp/write_test.go`](../internal/mcp/write_test.go)). `rotari_wait_run` waits for
  at most `timeout_seconds` (1 to 300, default 30) until the run is no
  longer running (`settled`), or with `until_failure` until a job has failed
  with no retry left (`failure`, from `runview.FinalFailureGroups`, which
  `rotari wait --until-failure` also uses), and otherwise returns `timeout`.
  Implemented in
  [`internal/project/run_phase.go`](../internal/project/run_phase.go),
  [`internal/mcp/server.go`](../internal/mcp/server.go), and
  [`internal/mcp/wait.go`](../internal/mcp/wait.go); checked by
  `TestMCPWritesApplyOnlyAtThePreviewedRevision`, which follows a started
  run through MCP alone, and `TestMCPWaitReturnsOnTheFirstFinalFailure`.
- **MCP-4** `rotari_preview_job_control` lists, without changing anything,
  the unfinished jobs of a running run that an operation reaches, chosen as
  `rotari cancel`, `suspend`, and `resume` choose them
  (`jobcontrol.Controller.Select` with `jobcontrol.States`). `rotari_cancel`,
  `rotari_suspend`, and `rotari_resume` take the run ID and optional job IDs
  and act as the CLI does with a positional run ID: only while that exact
  run is active, otherwise failing without effect. Without job IDs,
  cancel stops the whole run. Implemented in
  [`internal/mcp/control.go`](../internal/mcp/control.go); checked by
  `TestMCPJobControlActsOnlyOnThePreviewedRunningRun` in
  [`conformance/03-interfaces/mcp_test.go`](../conformance/03-interfaces/mcp_test.go).
- **MCP-5** `rotari_preview_reset` reports, without changing anything, how
  many queued jobs a reset removes and the revision. `rotari_reset` applies
  only at that revision, clears only the queue, and leaves active or
  interrupted runs untouched, as `rotari reset` does through `project.Reset`.
  An old `recover_interrupted` argument is rejected with an instruction to
  use unlock. Implemented in [`internal/mcp/reset.go`](../internal/mcp/reset.go);
  checked by `TestMCPResetOnlyClearsTheQueue` in
  [`conformance/03-interfaces/mcp_test.go`](../conformance/03-interfaces/mcp_test.go).
- **MCP-6** Closing stdin ends `rotari mcp` cleanly (exit status 0),
  including when responses are still in flight. Malformed input remains a
  failure reported on stderr. Implemented in
  [`cmd/rotari/mcp.go`](../cmd/rotari/mcp.go), with error classification checks
  in [`cmd/rotari/mcp_test.go`](../cmd/rotari/mcp_test.go); checked through the
  binary by `TestMCPStdinEOF` in
  [`conformance/03-interfaces/flag_pair_mcp_test.go`](../conformance/03-interfaces/flag_pair_mcp_test.go).
- **MCP-7** `rotari_preview_unlock` reports, without changing anything, the
  interrupted run an unlock would recover, with what that run's jobs last
  reported and whether some may still be running, and the revision.
  `rotari_unlock` applies only at that revision, refuses a run whose
  coordinator is alive on the server's host, and keeps the queue, as
  `rotari unlock` does through `project.Unlock`. Implemented in
  [`internal/mcp/unlock.go`](../internal/mcp/unlock.go) and
  [`internal/project/unlock.go`](../internal/project/unlock.go); checked by
  `TestMCPUnlockRecoversAnInterruptedRun` in
  [`conformance/03-interfaces/mcp_test.go`](../conformance/03-interfaces/mcp_test.go).
- **MCP-8** `rotari mcp --listen` serves independent sequential and concurrent
  MCP sessions on a Unix socket with mode `0600`, in a private default
  directory with mode `0700`. Connections are limited to the owning UID.
  Closing one client does not stop the listener or another session. On start
  the listener prints its socket, master directory, tool set, and connect
  commands on stdout, and it logs each session's start and end on stderr. A
  socket path longer than the system's Unix socket address holds (107 bytes
  on Linux, 103 on macOS), whether explicit or the default
  `MASTERDIR/mcp/HOST.sock`, is refused before binding with an error that
  names the path, its length, and the limit, and suggests
  `--listen unix:/absolute/path`. The
  listener and endpoint lifecycle are implemented in
  [`internal/mcptransport`](../internal/mcptransport/); covered by
  `TestListenerServesMultipleIndependentSessions`,
  `TestListenSecuresSocketAndRefusesSecondListener`,
  `TestListenAndConnectRefuseSocketPathsTooLongForTheSystem`,
  `TestMCPListenRefusesSocketPathsTooLongForTheSystem`, and
  `TestMCPListenerCLIProfileSurvivesClientAndListenerExit`.
- **MCP-9** A listener holds one lease per master directory, removes only a
  stale socket named by the previous endpoint record, and removes only its own
  socket and record at shutdown. It refuses to remove unrecognized paths or
  another host's endpoint. Implemented in
  [`internal/mcptransport/endpoint.go`](../internal/mcptransport/endpoint.go);
  covered by `TestListenRemovesRecordedStaleSocket`,
  `TestListenRejectsAnotherHostsEndpoint`, and
  `TestListenRefusesUnrecognizedSocketPath`.
- **MCP-10** `rotari mcp --connect` bridges stdio to the recorded local or
  SSH listener; `--endpoint` can name an explicit `unix:` or `ssh:` address.
  Over SSH it runs `rotari mcp --connect --endpoint unix:SOCKET` on the
  listener's host: the recorded executable for a recorded endpoint, and
  `rotari` from the remote `PATH` for an explicit `ssh:` address.
  An unavailable endpoint exits nonzero with a connection error before any
  MCP protocol output; when the SSH command ends, the bridge ends with it
  even if its stdin is still open. The bridge never starts a listener or
  replays a call.
  Options the chosen mode would ignore are errors: `--tools` with
  `--connect` (the listener chooses its tools), a command-line `--masterdir`
  with `--endpoint`, and `--listen` with `--connect`. TCP addresses are
  rejected for both `--listen` and `--endpoint`.
  Implemented in
  [`internal/mcptransport/connect.go`](../internal/mcptransport/connect.go)
  and [`cmd/rotari/mcp.go`](../cmd/rotari/mcp.go);
  covered by `TestConnectRelaysACompleteMCPSession`,
  `TestConnectRejectsSSHOptionInjection`,
  `TestMCPConnectMissingListenerFailsBeforeProtocolTraffic`,
  `TestMCPConnectOverSSHReachesTheListener`,
  `TestMCPRejectsOptionsTheModeWouldIgnore`, and
  `TestMCPListenerCLIProfileSurvivesClientAndListenerExit`.
- **MCP-11** The `cli` profile exposes `add`, `change`, `run`, `retry`, `continue`, `status`,
  `show`, `cancel`, `unlock`, `usage`, and `host_report` as typed MCP inputs mapped to the
  corresponding CLI argv. It runs the CLI in required absolute `cwd`, whose
  workspace config the command reads, sets the listener's master directory,
  and preserves CLI validation, warnings, and exit status rather than
  duplicating command behavior. Neither profile inherits command defaults
  or job context from the server environment. Of `ROTARI_*`, the server
  keeps only the resolved master directory, actor, private-state setting
  and webhook URL. Startup and run tools warn about ignored command defaults
  by name, not value. The CLI profile passes `project` once, as
  `--project-name`, so `unlock` and `usage` (whose `run_id` needs it) accept
  it. `usage` requires `by`, and its schema names the built-in keys.
  `run` and `retry` record `started_by`
  as `mcp`. `continue` takes a registered `run_id` or a `project` with one
  interrupted run. `dry_run` assesses without mutation; `assume_stopped` and
  `accept_environment_change` have the same limits as in the CLI. An apply
  reassesses the run and reports a refusal as a tool error, not a receipt.
  `change` edits one exact queued job, only after an explicit
  preview or with the preview's required revision; it may set environment
  keys, request clearing required-written outputs, set single executor
  options as CLI-49 does (`set_executor_options`), replace or clear the
  probe requirements as `change --require-gpus`, `--require-free`, and
  their `--clear-*` forms do (RUN-54), or replace the timeout or the
  pending limit (RUN-55),
  and may restore a run's queue only when explicitly named. Its output
  hides environment values and names every requested change, with the values
  of the executor options, probe requirements, timeout, and pending limit.
  `add` takes `pending_limit` as
  `--pending-limit`.
  Implemented in
  [`internal/mcp/cli.go`](../internal/mcp/cli.go) and
  [`cmd/rotari/mcp.go`](../cmd/rotari/mcp.go); covered by
  `TestCLIToolsExposeInputsAndReturnWarningsAndAsyncRunID`,
  `TestEveryCLIToolSupportsJSONOutput`,
  `TestCLIChangeRequiresPreviewRevisionAndHidesEnvironmentValues`,
  `TestCLIChangeResponseNamesEveryRequestedChange`,
  `TestMCPChangePreviewsGuardsAndRetriesEditedQueue`,
  `TestMCPChangeReplacesAndClearsProbeRequirements`,
  `TestMCPIgnoredDefaults`, `TestMCPCLIEnvironmentIgnoresCommandDefaults`,
  `TestMCPAgentRunsHonorConcurrencyLimits`,
  `TestMCPCLIContinuesInterruptedRun`,
  `TestMCPCLIToolsAcceptEveryInput`,
  `TestMCPCallMakesOneToolCallFromAShell`, and
  `TestMCPListenerCLIProfileSurvivesClientAndListenerExit`.
- **MCP-12** Both profiles use the server's startup master directory
  (`--masterdir` over `ROTARI_MASTERDIR`) for preview, run registration and
  global limits, including smoke and its follow-up run. A non-dry-run
  `run`, `retry` or `continue` from a resident listener is
  asynchronous and returns the accepted `run_id` without waiting for job
  completion. `continue` returns the same ID, not a new run. Disconnecting
  the client or terminating only the listener process does not stop the
  separately started coordinator. New runs record `started_by.interface`
  as `mcp`. Implemented in
  [`cmd/rotari/mcp.go`](../cmd/rotari/mcp.go); covered by
  `TestMCPAgentUsesServerMasterDir`, `TestMCPSmokeRunTriesJobsThenStartsTheRealRun`,
  `TestMCPCLIContinuesInterruptedRun` and
  `TestMCPListenerCLIProfileSurvivesClientAndListenerExit`.
- **MCP-13** CLI-profile tools such as `run`, `retry` and `continue` support concise text by default and
  `format=json`. Text defaults to 40 lines and accepts 1–400; output beyond
  the limit reports omitted lines and narrowing inputs. One bounding rule
  applies to all text: log output (`show` with `logs`, `failed_logs`, or
  `tail`) keeps its last lines after a line counting the earlier ones left
  out, and other text keeps its first lines before such a line. Captured
  subprocess output is bounded and drained, keeping both its start and its
  end, so a log beyond the capture limit still shows its end. JSON is never
  returned partially: oversized output is marked truncated with its size and
  narrowing hint, and its error says that it was truncated, while an
  accepted run ID is retained when present, also as `format=json`'s result.
  A truncated `continue` preview is never an acceptance even though it
  names a run ID. `run`, `retry` and `continue` text says `(details truncated)` only when output was
  cut. A write whose result cannot be
  identified is reported as an unknown outcome, not a successful receipt.
  `cancel` JSON wraps its one CLI invocation in a typed acceptance receipt.
  A failed call's text content states its error, also when the command
  printed no text or its input was refused before the CLI ran.
  The `change` tool has no `format` input because `change` has no JSON
  command output; it uses the same bounded text, returning only environment
  keys (never values), the explicit restore count, warnings, and revision.
  Implemented in [`internal/mcp/cli.go`](../internal/mcp/cli.go) and
  [`cmd/rotari/mcp.go`](../cmd/rotari/mcp.go); covered by
  `TestEveryCLIToolSupportsJSONOutput`,
  `TestCLIStatusFiltersExactRunAndCapsText`,
  `TestCLIToolErrorTextStatesTheError`,
  `TestCLIRunTruncationPreservesAcceptedRunID`,
  `TestCLIContinueTruncationDistinguishesPreviewFromReceipt`,
  `TestMCPCLIContinuesInterruptedRun`,
  `TestCLIOutputBoundingKeepsALogsEnd`,
  `TestCLIMutatingTimeoutHasUnknownOutcome`,
  `TestMCPCLIShowKeepsAFailedJobsLastLogLines`,
  `TestCLIChangeRequiresPreviewRevisionAndHidesEnvironmentValues`,
  `TestMCPChangePreviewsGuardsAndRetriesEditedQueue`,
  `TestLimitedCLIWriterDrainsAndCountsTruncatedOutput`,
  `TestMCPCallMakesOneToolCallFromAShell`, and
  `TestMCPListenerCLIProfileSurvivesClientAndListenerExit`.
- **MCP-14** `rotari mcp --call TOOL` and `rotari mcp --list-tools` make one
  request to the listener that `--connect` would reach, through the same
  relay, and exit; they never start a listener or repeat a call.
  `--arguments` takes a JSON object, `-` reads it from stdin, and omitting
  it sends `{}`; when the tool takes `cwd` and the arguments omit it, the
  caller's current directory is sent. `--call` prints the tool's text on
  stdout, or on stderr when the tool failed, and exits with the tool's
  `exit_code`, or 1 when a failed result has none; `--json` prints the
  structured result instead. Invalid `--arguments`, a tool the listener does
  not offer (the error lists the tools it offers), and a call the listener
  refuses exit 1 without running the tool. When the connection ends before
  the result arrives, `--call` exits 4: the outcome is unknown.
  `--list-tools` prints each tool's description and argument names, or with
  `--json` the tools as the listener describes them. `--call` and
  `--list-tools` cannot be combined with each other, `--listen`,
  `--connect`, or `--tools`; `--arguments` requires `--call`, and `--json`
  requires one of them. Implemented in
  [`cmd/rotari/mcp_call.go`](../cmd/rotari/mcp_call.go) and
  [`internal/mcptransport/call.go`](../internal/mcptransport/call.go);
  covered by `TestRunMCPCallExitsWithTheToolsOutcome`,
  `TestMCPCallMakesOneToolCallFromAShell`,
  `TestMCPConnectOverSSHReachesTheListener`, and
  `TestMCPRejectsOptionsTheModeWouldIgnore`.
- **MCP-15** Each CLI-profile tool builds its argv with one builder against
  the CLI's own command definitions (`cliCommandSpecs`): every option value
  is passed as `--name=VALUE`, every positional value (`show`'s `selector`,
  `cancel`'s `run_id` and `job_ids`, `add`'s `command`) follows `--`, and an
  option the command does not define, or one given in another shape, is
  refused before the CLI runs. The one exception is the ID and text given to
  `notes_add` and `notes_update` with `app`, which go before `--` because the
  app's command follows it: one that starts with `-` is passed after a space,
  which the CLI trims from a text. A value starting with `-` is therefore never
  read as an option: `cancel` with `run_id` `--help` fails and cancels
  nothing, and `show` with selector `--project-name=other` shows no other
  project. Implemented in
  [`internal/mcp/cliargs.go`](../internal/mcp/cliargs.go) and
  [`cmd/rotari/mcp.go`](../cmd/rotari/mcp.go) (`mcpCLICommand`); covered by
  `TestCLIArgumentsRefuseOptionsTheCommandLacks`,
  `TestMCPCLIToolsPassOnlyOptionsTheCLIDefines`,
  `TestMCPCLIPositionalValuesAreNeverOptions`, and
  `TestMCPChangePreviewsGuardsAndRetriesEditedQueue`, and
  `TestMCPCLIToolsAcceptEveryInput`, which calls every tool with each of its
  inputs through the binary.
- **MCP-16** `rotari_preview_run` and `rotari_start_run` take an optional
  absolute `cwd` on the server's host and plan and start the run as
  `rotari run` run there would: its workspace config (including `[smoke]`)
  applies, and jobs without a working directory run in it. Without `cwd`,
  the server's own working directory is used. Both return `cwd_source`,
  `request` or `server`. Both profiles give `environment` and an
  `environment_summary` at preview and start. The mode and its source are
  recorded in `context.json`, not inherited values.
  A relative or missing `cwd` is refused before
  anything starts. Both resolve and report the execution settings of `run`
  (or `retry`) there, with tool inputs overriding defaults. Configured job
  selectors and actor warn and do not apply. The preview revision guards
  execution settings as well as job selection; a change requires a new
  preview. Implemented in [`cmd/rotari/run_options.go`](../cmd/rotari/run_options.go),
  [`internal/mcp/write.go`](../internal/mcp/write.go) and
  [`cmd/rotari/mcp.go`](../cmd/rotari/mcp.go); covered by
  `TestRunToolsStartFromTheGivenCWD` and
  `TestMCPAgentRunStartsFromTheGivenCWD`, `TestMCPAgentRunSettingsMatchCLI`
  and `TestMCPAgentResolvesRunOptionsAtPreviewAndStart`.
- **MCP-17** The CLI-profile `run` and `retry` and the agent profile's
  `rotari_preview_run` and `rotari_start_run` take optional `watch_dirs`,
  passed as the CLI's `--watch-dir` fills the run request (`--watch-dir=VALUE`
  for the CLI profile, `PlanRequest.WatchDirs` and the start request's
  `WatchDirs` for the agent profile) and validated only by
  `model.ValidateWatchDirs` at that shared boundary. A relative directory is
  relative to each job's working directory. A job whose declared output has
  no directory prefix runs with or without `watch_dirs` (RUN-33). With
  `watch_dirs`, a smoke run may check `[smoke].expect_written`.
  Without `watch_dirs`, behavior is unchanged. Implemented in
  [`internal/mcp/cli.go`](../internal/mcp/cli.go),
  [`internal/mcp/write.go`](../internal/mcp/write.go), and
  [`internal/mcp/smoke.go`](../internal/mcp/smoke.go); covered by
  `TestRunToolsPassWatchDirs`, `TestRunToolsPreviewAndStartASmokeRun`,
  `TestMCPCLIToolsPassOnlyOptionsTheCLIDefines`, and
  `TestMCPRunWatchDirsReachTheRun`.
- **MCP-18** The CLI-profile `notes_list`, `notes_add`, `notes_update`,
  `notes_append`, and `notes_remove` run the matching `rotari notes`
  subcommand (RUN-16, WEB-114) with `--json`, so the result holds the note IDs
  that the tools that change a note take. `page` names a page, a run ID, or an
  attempt ID, as `--page` does. IDs and text are positional values after `--`
  (MCP-15), and the text is one value, kept with its newlines. `notes_add`
  and `notes_update` also take `from` or `url` (WEB-115), or `app` with
  `command` (WEB-116), with which
  `notes_add` needs no text. `notes_update` takes any of `title`, `text`, and
  one of those; an empty `title` removes the title, and a call with none is
  refused. A note of nothing but blank text and an empty `id` are refused before
  the CLI runs. Like the CLI, the tools have no dry run and no `if_revision`: a
  note changes no result. A write whose response is lost after dispatch reports
  `outcome: unknown` and says to check `notes_list`, since calling again could
  add a note or line twice. Implemented in
  [`internal/mcp/cli_page_notes.go`](../internal/mcp/cli_page_notes.go), with
  the sticky-note tools (MCP-19); covered by
  `TestCLIPageNoteToolsRunTheirSubcommand`,
  `TestCLIPageNoteWriteTimeoutPointsToTheList`,
  `TestMCPCLIToolsPassOnlyOptionsTheCLIDefines`, and
  `TestMCPCLINotesOnARunAnAttemptAndAPage`.
- **MCP-19** The CLI-profile `stickies_list`, `stickies_add`,
  `stickies_update`, `stickies_append`, and `stickies_remove` run the matching
  `rotari stickies` subcommand (WEB-62,
  WEB-68 to WEB-71) with `--json`, so the result holds the note IDs that
  the tools that change a note take. The argv builder places the subcommand, which only
  the tool's code names, before the options, and refuses a subcommand the
  command does not define and a command with subcommands built without one;
  the ID and text are positional values after `--` (MCP-15). Each tool takes
  only the inputs its subcommand reads: `basedir`, and for `stickies_list`
  `page`, `search`, and `all_basedirs` (not with `basedir`); for
  `stickies_add` `project`, `page`, `notify`, and `text`; for
  `stickies_update` and `stickies_append` `id`, `page`, and `text`; for
  `stickies_remove` `id` and `page`. Blank text is refused before
  the CLI runs; the CLI's own checks (unknown or ambiguous ID, length, page)
  report as its errors, and a `notify` whose inbox entry fails after the note
  is saved returns the CLI's exit 1 and its partial-success error (WEB-69). A
  write whose response is lost after dispatch, or whose JSON is truncated,
  reports `outcome: unknown` and says to check `stickies_list`, since
  calling again would add a second note or line. Implemented in
  [`internal/mcp/cli_page_notes.go`](../internal/mcp/cli_page_notes.go) and
  [`internal/mcp/cliargs.go`](../internal/mcp/cliargs.go); covered by
  `TestCLIPageNoteToolsRunTheirSubcommand`,
  `TestCLIPageNoteWriteTimeoutPointsToTheList`,
  `TestCLIArgumentsPlaceOnlyADefinedSubcommandFirst`,
  `TestMCPCLIToolsPassOnlyOptionsTheCLIDefines`, and
  `TestMCPCLIStickiesToolsShareNotesWithTheCLI`.
- **MCP-20** Both tool profiles use the merged `[environment]` of RUN-3.
  Without it, preview and start default to `NONE`, warn about standard
  `PATH` and absent `HOME`, and explain how to opt into `ALL`. An MCP
  session gets that warning once for each project, the first time, with a
  note that it is not repeated: the response's `warnings` (and, in the CLI
  profile, its text and `result.warnings`) leave it out afterwards, while
  every response still reports `environment` and `environment_summary`. A
  new session, or another project, gets it again. In the CLI profile, a
  project is named by the call's `cwd`, `basedir` and `project` as given.
  Other environment warnings (unset `pass` names, `pass` in `ALL`) are
  given every time. Inheritance
  and `pass` refer to the server, not the connecting shell. There is no
  per-call mode override. Agent approval covers the declaration including
  literal assignments, but results show names only. Implemented by
  [environment resolution](../internal/config/environment.go) and the
  [agent](../internal/mcp/write.go) and [CLI](../internal/mcp/cli.go) tools,
  once per session by [session notices](../internal/mcp/session_notices.go);
  covered by `TestRunEnvironmentAcrossLaunchers` and
  `TestDefaultEnvironmentWarningOncePerSessionAndProject`.
- **MCP-21** Agent `rotari_preview_run` returns `carried_jobs` in snapshot
  order, identifying each carried job's source, resolved status and
  producing attempt and run when recorded. A missing attempt is represented
  without invented exit-code evidence. The plan revision binds this
  provenance and verdict, so a change between preview and start is refused.
  Implemented by `CarriedJobPreviews` and `PlanRevision` in
  [`internal/projectrun`](../internal/projectrun/) and the agent response in
  [`internal/mcp/write.go`](../internal/mcp/write.go); covered by
  `TestRetryPreviewsCarriedAttemptInCLIAndMCP` and
  `TestPlanRevisionIncludesCarriedProvenanceAndVerdict`.
- **MCP-22** The agent profile's `rotari_notes_list`, `rotari_notes_add`,
  `rotari_notes_update`, `rotari_notes_append`, and `rotari_notes_remove` read
  and write notes as `rotari notes` does (RUN-16, WEB-114), through the `notes`
  package. `page` is a page, a run ID, or an attempt ID; the last two find
  their state directory by the run, and a `basedir_ref` given with them must
  be that one. Any other target needs the `basedir_ref` of
  `rotari_list_projects`; without `page`, a note goes on the `project`'s page
  or the home page. The tools that change a note find its page by its ID
  unless `page` is given. Listing covers every registered state directory
  unless one is named. A note changes no result or project revision, so there
  is no preview and no `if_revision`, unlike the profile's other writes
  (MCP-1). `files` gives a note a document (WEB-115) by the relative path and
  the text of each file, since the profile takes no path of the host, and `url`
  a link; for the same reason it registers no app (WEB-116). A note is stored as given; every answer redacts paths and hostnames
  in its text, and errors name no state directory (MCP-3). A refused call
  writes nothing. Calling again after a lost response can add the note twice,
  so check `rotari_notes_list` first. Implemented in
  [`internal/mcp/page_notes.go`](../internal/mcp/page_notes.go), with the
  sticky-note tools (MCP-23); covered by
  `TestAgentNoteToolsOnARunAnAttemptAndAPage` and
  `TestMCPAgentNotesOnARunAndAnAttempt`.
- **MCP-23** The agent profile's `rotari_stickies_list`,
  `rotari_stickies_add`, `rotari_stickies_update`, `rotari_stickies_append`,
  and `rotari_stickies_remove` read and write the
  sticky notes of Web UI pages as the `rotari stickies` subcommands do, through the `stickies` package, so the CLI, the Web UI, and
  both MCP profiles see the same notes. They name a state directory by the
  `basedir_ref` of `rotari_list_projects` and return no path: listing
  covers every registered state directory unless one is named, and
  redacts paths and hostnames in the text as run notes are redacted
  (MCP-22); a note is stored as given. Without `page`, a note goes on the
  `project`'s page or the home page (`pagekey.Of`, which the CLI uses
  too); the tools that change a note find its page by its ID and refuse an ID on no page
  or on several. Like notes, they change no project revision and have no
  preview; a lost response may have written, so list before calling again.
  Implemented in [`internal/mcp/page_notes.go`](../internal/mcp/page_notes.go);
  covered by `TestAgentStickyToolsLeaveAndReadNotes` and
  `TestMCPAgentStickiesLeaveAndReadNotes`.
- **MCP-24** The agent profile's `rotari_host_report` returns the report of
  `rotari host-report` (CLI-62) for every registered state directory, the
  one named by `basedir_ref`, or one `project` in it, within `since`. It
  names the state directory of each flag, each cause's newest failure, and
  each listed failure by `basedir_ref` and its name, and returns no state
  directory path, in those, problems, or probe facts' disk paths. It leaves
  out `failure_marks` and `success_marks`, which are for the Web UI's timeline. It changes nothing. Implemented in
  [`internal/mcp/host_report.go`](../internal/mcp/host_report.go); covered
  by `TestHostReportGathersAttemptsPerHostAcrossRuns`.
