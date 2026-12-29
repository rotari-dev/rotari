# Coordination, durability, and safety

Representative implementation and tests:

- [internal/state/lock.go](../internal/state/lock.go) and
  [internal/state/lock_test.go](../internal/state/lock_test.go) for lock
  inspection, with project-state coverage in
  [internal/project/inspect_test.go](../internal/project/inspect_test.go).
- [internal/state/store.go](../internal/state/store.go) and
  [internal/state/store_test.go](../internal/state/store_test.go) for
  persisted-state load and write contracts.
- [internal/executor/registry.go](../internal/executor/registry.go) and
  [internal/executor/registry_test.go](../internal/executor/registry_test.go)
  for the executor registry, job ownership, and local host checks.
- [internal/jobcontrol/jobcontrol.go](../internal/jobcontrol/jobcontrol.go)
  and [internal/jobcontrol/jobcontrol_test.go](../internal/jobcontrol/jobcontrol_test.go)
  for cancel, suspend, and resume.

## Job execution durability

- **DUR-1** Every executor runs the command through a self-reporting wrapper that writes
  the attempt's `status.json` with phase, exit code, and hosts.
- **DUR-2** The wrapper records status independently of the process that launched it, so
  scheduler accounting lag cannot hide the result.
- **DUR-3** The local executor uses the same wrapper. If the run's supervisor is
  killed, the orphaned local job still finishes and records its own status,
  which `show` and `jobs` then report, instead of leaving no result.
- **DUR-4** Detached supervisors are not automatically restarted. Crash detection is
  file-backed: the run lock records the supervisor PID and host, and readers
  inspect per-job status files and missing summaries to report an active or
  interrupted run. Recovery remains an explicit operator action; `continue`
  may hand the same run to a replacement coordinator without restarting active
  jobs. The one exception is a cluster the user turned on in `clusters.toml`,
  whose interrupted runs `rotari web` continues under ADOPT-7 (WEB-100).
- **DUR-5** Readers consume this state through one fallback chain: the attempt's
  `status`, then a terminal `status.json`, then a terminal
  `scheduler_status.json`, and finally the run's recorded result, which
  alone decides a job that never ran, such as one blocked by a failed
  dependency. The recorded result is the run's `summary.json` result or,
  before the run writes its summary, its carried result (DUR-7) or, for a job
  that will not run, the `final_result.json` in its job directory, so a job
  blocked while its run is active reads as `blocked`; a resubmit that reopens
  the job (CAN-10) removes that file, and the job is `pending` again. A summary result still supplies acceptance, blocked state,
  hosts, and diagnoses when an attempt file decides the exit code. The latest
  attempt of a run that has not ended, whose run lock names a live
  coordinator (or one on another host whose heartbeat is fresh), whose exit is recorded but whose `final_result.json` is not yet is
  not the job's result: the run may still check its outputs, retry it, or wait
  out its retry delay, so the job reads as an unfinished `running` until the
  run records the file or its summary, as the run itself answers a resubmit or
  cancel. `cancel --wait` still counts such a job as stopped. `show` of a
  run and of a job, `jobs`, reports, and the Web UI all use it, so they never
  disagree about a job; each labels a job as `show` does, through
  `jobstatus.DisplayLabel`, including `success (accepted)` and `(carried)`. The summary result belongs to the latest attempt, so
  a selected older attempt (`show ATTEMPT_ID`, its `--json` view, or the Web
  UI attempt selector)
  resolves from its own files only and shows its own timestamps. Before
  the summary exists, job details in `show` and the Web API take a finalized
  failure's diagnosis, and the error as the run classified it (such as a
  cancellation), from the latest attempt's `final_result.json`, without
  changing the resolved exit code (`jobstatus.Job.DetailResult`); `lineage`,
  MCP lineage, `wait --until-failure`, and the Web lineage summary count
  diagnoses and group failures from the same result. A missing file supplies
  no diagnosis; an unreadable one reports `unavailable` with the read error.
  Whether a job has its final result, which no retry replaces, is
  `jobstatus.Job.Final`: the run's recorded result or that file beside the
  latest attempt. The Web API's `final`, failure groups, and dependency wait
  reasons read it; a file that cannot be checked is an error, not a job
  awaiting retry.
- **DUR-6** `unlock` does not kill or reconcile leftover jobs and requires the
  operator to confirm they have stopped. `continue` is a separate recovery
  action that reconciles persisted results and reattaches supported active
  jobs; jobs that were still running keep running and record their result.
- **DUR-7** Before it dispatches any job, a run records the results it carries
  forward from earlier runs in `carried.json` beside `commands.json` (a
  `model.RunSummary` holding only those results). Until the run writes
  `summary.json`, readers take a carried job's result from it, so `show`,
  `lineage`, `jobs`, the Web API, and the MCP tools read a carried job as its
  carried result rather than as running. The recent-jobs listing also marks
  that result as `(carried)` and uses the origin attempt's timestamps. Job
  control (`cancel`,
  `suspend`, `resume`, their previews and filters) does not reach it; a
  cancel naming a carried job fails. A job with an origin but no recorded
  result is one the run will still execute. Written in
  [internal/projectrun/execute.go](../internal/projectrun/execute.go), read
  through `jobstatus.RecordedResults` and `runlineage.IsCarried`; recent jobs
  use [internal/joblist/joblist.go](../internal/joblist/joblist.go); checked by
  `TestCarriedJobsReadAsCarriedDuringTheRun` in
  [conformance/03-interfaces/carried_test.go](../conformance/03-interfaces/carried_test.go).
- **DUR-8** Run lifecycle, best-effort per-job execution state, and the initiating
  client's connection history are separate display dimensions. Job readers
  distinguish recorded nonterminal phases from terminal results and unknown
  state; `jobs` keeps attempts from interrupted runs visible, and a recorded
  `running` phase does not prove the executor is still alive.
  The client record distinguishes `detached (async)` from `detached (Ctrl-D)`
  with detached-first labels and is reported as unknown when the supervisor
  cannot be verified. The Web UI prefers the server's `client_label`, falling
  back to the same labels when absent. `runs`, `show`, and the Web
  API use the shared projections in
  [internal/runview](../internal/runview/client.go) and
  [internal/jobstatus](../internal/jobstatus/job.go); checked by
  `TestCLIAndWebAgreeOnJobResults` and `TestJobOutlivesKilledSupervisor` in
  [conformance/04-coordination](../conformance/04-coordination/), and detached
  labels in `TestAsyncStartHintsWork` in
  [conformance/02-lifecycle/cancel_test.go](../conformance/02-lifecycle/cancel_test.go).
- **DUR-9** `delete` of one run or of every run also removes the deleted
  runs' client-attachment state from the project directory: the run's
  session-attachment marker and session records no live client holds. It
  leaves other runs' attachment state alone. Implemented by
  `attachment.ForgetRun` in [internal/attachment](../internal/attachment/session.go),
  called from [internal/queueops/delete.go](../internal/queueops/delete.go);
  checked by `TestDeleteRemovesRunAttachmentState` in
  [conformance/04-coordination](../conformance/04-coordination/).
- **DUR-10** When a scheduler job leaves the queue without a finished
  `status.json`, as when its node hangs and the job is killed or its wrapper
  recorded a cancel, and scheduler accounting supplies its result, the
  attempt keeps the hosts and `started_at` its wrapper recorded: the
  `status.json` written from accounting and the attempt's result carry them,
  so `--filter-host`, the start-time filters, and `show -j` still find where
  and when it ran. Slurm also keeps the terminal allocation's `NodeList`,
  raw `ExitCode` (`code:signal` as `sacct_exit_code`),
  and nonnegative `ElapsedRaw` seconds when available. If the wrapper has
  no hosts, a single allocated node supplies the host, never a compressed
  list or an unallocated placeholder. These optional fields do not decide
  the outcome. See [slurm.go](../internal/executor/slurm.go) and
  `TestSlurmStartupFailuresNameNodeAndElapsedTime` in
  [failure_groups_test.go](../conformance/03-interfaces/failure_groups_test.go).
  Wrapper preservation is implemented once for Slurm, PBS, SGE, LSF, and HTCondor in
  `resolveMissingSchedulerState` in
  [internal/executor/scheduler_shared.go](../internal/executor/scheduler_shared.go);
  checked by `TestAccountingResultKeepsTheWrapperStart` in
  [conformance/04-coordination](../conformance/04-coordination/accounting_start_test.go).
- **DUR-11** A scheduler query failure never decides a job's result. A job
  becomes unknown as unavailable only when its queue has answered, for the
  whole accounting wait, that it no longer holds the job, and neither
  accounting nor the wrapper's `status.json` gives a result. The queue answers so with an
  empty listing or with the scheduler's message for a job it no longer
  knows: Slurm's `Invalid job id specified`, PBS's `Unknown Job Id` or
  `Job has finished`, and LSF's `Job <N> is not found`; `condor_q` prints nothing. While the queue
  query fails instead, as when the controller is unreachable or its
  configuration cannot be read, waiting continues however long that lasts,
  and a job that is still running gets the result its wrapper records.
  Implemented once for Slurm, PBS, SGE, LSF, and HTCondor in `waitForSchedulerResult`
  and `resolveMissingSchedulerState` in
  [internal/executor/scheduler_shared.go](../internal/executor/scheduler_shared.go);
  checked by package tests in
  [internal/executor/scheduler_shared_test.go](../internal/executor/scheduler_shared_test.go),
  [internal/executor/slurm_test.go](../internal/executor/slurm_test.go), and
  [conformance/04-coordination/slurm_outage_test.go](../conformance/04-coordination/slurm_outage_test.go),
  which keeps an outage active beyond the 60-second accounting wait while the
  wrapper continues to report a running job.
- **DUR-12** When the scheduler and wrapper cannot establish a job's outcome,
  rotari records `unknown` with a non-zero exit code rather than calling it a
  known failure or success. `jobs --unknown` selects it; `--failed` and
  automatic `retry` do not treat it as a known failure. Implemented in
  [`internal/model/status.go`](../internal/model/status.go),
  [`internal/model/selection.go`](../internal/model/selection.go), and
  [`internal/executor/scheduler_shared.go`](../internal/executor/scheduler_shared.go);
  checked by
  [`internal/executor/scheduler_shared_test.go`](../internal/executor/scheduler_shared_test.go)
  and `TestUnknownSchedulerOutcomeIsNotReportedAsFailure` in
  [`conformance/04-coordination/status_views_test.go`](../conformance/04-coordination/status_views_test.go).

- **DUR-13** When an active coordinator receives SIGTERM, it first
  best-effort saves `context.json.coordinator.stop`: `stopped_by: signal
  SIGTERM`, `at`, `host`, and the enclosing scheduler allocation, if known.
  It abandons scheduling without cancelling issued work, fabricating final
  pending results, finalizing the run, or releasing its run lock; siblings
  and the next queue are unchanged. A finished run gains no stop record.
  Record writing and selected notifications share NOT-8's ten-second
  shutdown budget. SIGKILL cannot record a reason.
  Interrupted `show`, `runs`, `info`, their JSON, Web run/list views, and MCP
  summary/wait results share recorded stop evidence and recovery guidance
  from `runview`. JSON's `interruption` contains `stop` when known,
  `crash` when no stop was recorded and the coordinator log ends with a
  crash report (RUN-53), `message`, and `recovery`. Detailed `show`, `info`, Web run details, and
  MCP use `runview.LoadInterruption` to add `never_submitted`, `running`,
  and `unknown`. Lightweight listings and passive notifications omit those
  unassessed counts and explain their absence (CLI-40). Counts use SAFE-7's
  execution inventory and bounded probes: expanded tasks/matrix members,
  deduplicated by producing run/job across attempts and carried origins.
  Positive undispatched evidence is required for `never_submitted`; partial
  publication is unknown, and any active attempt keeps its job active.
  The allocation ending is only a possible cause, never inferred proof.
  The recovery hint first offers `continue --run-id RUN --dry-run` and
  `continue --run-id RUN` (ADOPT-1), then, as the alternative, says to check
  remaining work before `unlock`, then `run --unfinished --run-id`; MCP omits
  filesystem paths. These details
  change neither interruption classification nor recovery authorization:
  live execution still refuses unlock, unknown still needs attestation.
  Implemented in [projectrun/context.go](../internal/projectrun/context.go),
  [runview/interruption.go](../internal/runview/interruption.go), and
  [coordinator_stop.go](../cmd/rotari/coordinator_stop.go); covered by
  `TestCoordinatorSIGTERMExplainsInterruptedRun`,
  `TestInterruptedListingsDoNotProbeExecutions`,
  `TestCoordinatorNotificationHasTenSecondDeadline`, and
  `TestMCPWarnsAndExplainsCoordinatorInterruption`.
- **DUR-14** An interrupted run stays in view, whichever project a reader
  works in, until it is continued, released, or deleted. `status`, `runs`,
  `jobs`, `show`, `lineage`, `wait`, `run`, `retry`, `add`, `change`, and
  `usage` print one `WARNING:` line on stderr naming every interrupted run of
  the state directory they use: the oldest five with their unfinished,
  failed, and unknown job counts, how many more, and the command that previews
  continuing the oldest. `runs` and `jobs` without a state directory, which
  list every registered one, show interrupted runs in their own output
  instead. Stdout, including JSON, is unchanged. MCP CLI tools
  pass the line on in `warnings`, and the agent profile's run preview and
  start add the same line, naming `rotari_preview_continue` instead of a
  command with a path. The check changes nothing, so a stale lock is left
  for the project's own reader (SAFE-11). It probes no executors, and job
  counts come from the shared status chain (DUR-5). Implemented in
  [runview/interrupted_runs.go](../internal/runview/interrupted_runs.go) and
  [interrupted_notice.go](../cmd/rotari/interrupted_notice.go); covered by
  `TestInterruptedRunsStayInViewFromOtherProjects`.

## Continuing interrupted runs

- **ADOPT-1** `rotari continue` is an explicit action on the same saved run.
  Its dry-run is read-only. When an active local attempt is verifiably
  reattachable on the current host and PID namespace, continuation monitors
  that attempt without submitting a new one, then records its result and
  finalizes the original run. Each successful handover records one
  `run.continued` inbox event per coordinator generation; a later generation
  can record another `run.interrupted` event.
- **ADOPT-2** A live coordinator always prevents takeover. A stopped
  coordinator permits it; unknown coordinator ownership requires the
  operator's explicit `--assume-stopped` attestation.
- **ADOPT-3** Continuation uses the run's saved, versioned options and rejects
  a changed execution environment unless the operator explicitly accepts the
  changed variable names. Runs without supported recovery state are refused
  with the `unlock` and `retry --run-id` alternative.
- **ADOPT-4** Takeover increments a durable coordinator generation and
  replaces run ownership. Every coordinator write and dispatch is fenced by
  that generation; a superseded coordinator cannot submit, record completion,
  or finalize. The run lock's host, PID, and namespace only describe the
  owner to readers: a changed value of the same generation does not stop a
  live coordinator. If publishing a later takeover record or registering the
  new coordinator fails, takeover restores the previous state; if rollback
  itself fails, it keeps the new generation so the previous coordinator
  remains fenced and reports the rollback error.
- **ADOPT-5** Continuation refuses active SSH attempts and any execution with
  unknown status rather than resubmitting it. The operator must use the
  `unlock` and `retry --run-id` path when that attempt cannot be safely
  monitored. `TestGuardedStartSurvivesLostSchedulerReply` in
  [concurrent_runs_test.go](../conformance/02-lifecycle/concurrent_runs_test.go)
  interrupts a coordinator after scheduler acceptance but before the native
  ID arrives and checks the submission count across replay and takeover.
- **ADOPT-6** `run` and `retry --save-env`, off by default and also settable
  in a config or as `ROTARI_RUN_SAVE_ENV`, save the values of the environment
  the run's jobs inherit: all but the login session's variables that ADOPT-3
  ignores, or with mode `NONE` the passed ones. Continuing such a run, by any
  interface, needs no accepted change: the new supervisor restores that
  environment before it dispatches, removing variables added since, so later
  jobs and the scheduler commands that submit them see what the run started
  with, and the assessment runs the scheduler's commands in it too.
  `ROTARI_MASTERDIR`, `XDG_STATE_HOME`, and `HOME`, which decide the master
  directory, are not restored but compared as ADOPT-3 says. The preview says
  `environment_saved`. The values are in the run's `saved_environment.json`,
  mode `0600` whatever the state's own mode; the Web server and exports never
  serve that file, and it is removed when the run finishes or is unlocked. A
  file that does not match the run's fingerprints is refused without quoting
  it. A refused change without a saved environment names the option.
  Implemented in
  [`internal/projectrun/saved_environment.go`](../internal/projectrun/saved_environment.go)
  and [`internal/state/saved_environment.go`](../internal/state/saved_environment.go);
  covered by `TestContinueRestoresTheSavedEnvironment` and
  `TestSavedEnvironmentIsOptionalAndRemovedByUnlock` in
  [saved_environment_test.go](../conformance/04-coordination/saved_environment_test.go),
  with [saved_environment_test.go](../internal/projectrun/saved_environment_test.go).
- **ADOPT-7** `rotari continue --all` hands every interrupted run of every
  registered state directory and the default one, or of an explicit
  `--basedir`, to a new background coordinator when ADOPT-2, ADOPT-3, and
  ADOPT-5 allow it without `--assume-stopped` or
  `--accept-environment-change`, which it refuses, as it refuses a run ID and
  `--project-name`. It also leaves a run that was being cancelled
  (`cancelling`) and one already continued three times within the last hour,
  by whomever (`continued_often`), which a site that keeps ending supervisors
  would otherwise restart for ever; an explicit `continue RUN_ID` still may.
  It reports each run as continued, refused with a code, the reason, and the
  command that looks into it, or failed; a run whose coordinator is on another
  host and has been silent past the heartbeat's limit is refused naming that
  host, and a live run is not mentioned. It exits 1 when anything is left.
  `--dry-run` changes nothing. Two passes at once continue a run once
  (ADOPT-4). Implemented in
  [`internal/autocontinue/pass.go`](../internal/autocontinue/pass.go) and
  [`internal/projectrun/unattended.go`](../internal/projectrun/unattended.go);
  covered by `TestContinueAllContinuesWhatNeedsNoAttestation` and
  `TestContinueAllStopsAfterRepeatedStops`.

Implementation and tests: the wrapper is built in
[`internal/executor/wrapper.go`](../internal/executor/wrapper.go), with
[`cmd/rotari/job_executor_test.go`](../cmd/rotari/job_executor_test.go).
Continuation assessment and takeover are shared by the interfaces in
[`internal/projectrun/continuation.go`](../internal/projectrun/continuation.go)
and [`internal/projectrun/takeover.go`](../internal/projectrun/takeover.go);
rollback and coordinator fencing are checked in
[`internal/projectrun/takeover_test.go`](../internal/projectrun/takeover_test.go).
The CLI gates and local reattachment are covered through the binary in
[`conformance/04-coordination/durability_test.go`](../conformance/04-coordination/durability_test.go).
DUR-3, DUR-4, and DUR-6 are checked through the binary by
[`conformance/04-coordination/durability_test.go`](../conformance/04-coordination/durability_test.go), which
kills a run's supervisor with SIGKILL. DUR-5 is implemented by
`jobstatus.ReadAttempt`, `jobstatus.ResolveAttempt`, and `jobstatus.Job.DetailResult`
in [`internal/jobstatus`](../internal/jobstatus/), with tests in
[`internal/jobstatus/attempt_test.go`](../internal/jobstatus/attempt_test.go),
[`internal/jobstatus/job_test.go`](../internal/jobstatus/job_test.go),
`TestLoadJobsSelectedOlderAttemptIgnoresSummary` in
[`internal/web/loader_test.go`](../internal/web/loader_test.go), and
`TestShowJobOlderAttemptIgnoresLatestSummary` in
[`cmd/rotari/show_test.go`](../cmd/rotari/show_test.go). Every step of the
chain is checked across `show`, `jobs`, reports, and the Web API by
`TestStatusFallbackChainAgreesAcrossViews`, and saved diagnoses during a run by
`TestDiagnosisBeforeRunFinishes` in
[`conformance/04-coordination/status_views_test.go`](../conformance/04-coordination/status_views_test.go).

## Shared-state coordination

- **COORD-1** Controlling a local job (`cancel`, `suspend`, or `resume`, from
  the CLI or the Web UI) from a host other than the one it runs on fails with
  an error naming that host, instead of reporting that the job is not running
  or signalling an unrelated process with the same PID. So does controlling
  it from another PID namespace on the same host, such as a sandbox or
  container, naming both namespaces; nothing is recorded or signalled. A
  job, client, or coordinator in another namespace reads as unknown or
  running there, never as gone. A record from an earlier rotari without a
  namespace is checked as before.
- **COORD-2** A whole-run cancel of a run whose coordinator runs on another
  host fails the same way, naming that host, instead of reporting success
  while the run goes on. So does one from another PID namespace on the same
  host, such as a sandbox or container, naming both namespaces.
- **COORD-3** A run lock from another host counts as running: `check`
  reports the project `locked`, and the commands of SAFE-2 are rejected. Its
  coordinator cannot be checked, so the lock stays until the operator
  confirms that the coordinator and jobs stopped and uses
  `unlock --assume-stopped` when ownership is unknown (SAFE-4, SAFE-13). The same holds
  for a lock written in another PID namespace on this host, which the lock
  records as `pid_namespace`: a sandbox or container cannot see the
  coordinator's PID. A lock without `pid_namespace`, from an earlier rotari,
  is checked by its PID by lock readers; that alone is not verified live
  ownership for recovery. `unlock` uses the durable identity and requires
  attestation when it cannot verify ownership. Covered with COORD-2 by
  `TestLockFromAnotherPIDNamespaceIsLocked` in
  [conformance/04-coordination/stale_lock_test.go](../conformance/04-coordination/stale_lock_test.go).
  This is coordination, not distributed locking: it cannot fence a host
  after a network partition.
- **COORD-4** A scheduler job whose scheduler command is not installed fails
  with an error naming the command, which `show` of the job reports.
  Scheduler executors and SSH work from any host with the required access,
  but their commands must be installed on the host issuing the request.
- **COORD-5** With `ROTARI_PRIVATE_STATE=true`, new state and registry paths
  are owner-only (`0700` directories, `0600` files); otherwise they are
  `0755`/`0644`, less the umask. Existing paths keep their mode, so changing
  the setting can leave mixed permissions. The static Web export
  (`web --static-dir`) always writes publishable `0755`/`0644` output.
- **COORD-6** `suspend` and `resume` validate every selected running job's
  host and executor support before signalling any job. If a scheduler command
  itself fails after earlier jobs were acted on, the error names those jobs.
  The shared implementation is
  [`internal/jobcontrol/jobcontrol.go`](../internal/jobcontrol/jobcontrol.go);
  unit coverage is in
  [`internal/jobcontrol/active_run_test.go`](../internal/jobcontrol/active_run_test.go)
  and CLI/Web conformance is in
  [`conformance/04-coordination/private_state_test.go`](../conformance/04-coordination/private_state_test.go).
- **COORD-7** A synchronous `run`, `retry`, or `wait` returns once the run is
  finalized and its run lock removed, which can be before the run's
  supervisor has released its lease and exited. The supervisor removes its
  PID record (`server.pid`) when its jobs have ended, before the run lock.
  A new run uses a distinct lease in `supervisors/<instance-id>` and does
  not wait for a sibling's lease, including while that sibling finishes.
  Within the same lease directory, `Acquire` still waits briefly for a
  starting/finishing owner and refuses a live owner. The removal is `Withdraw` in
  [`internal/server/lease.go`](../internal/server/lease.go), called through
  `projectrun.Runner.ExecutionEnded`, with unit
  coverage in
  [`internal/server/serve_test.go`](../internal/server/serve_test.go) and
  conformance in
  [`conformance/04-coordination/finishing_supervisor_test.go`](../conformance/04-coordination/finishing_supervisor_test.go).
- **COORD-8** A scheduler submission that fails transiently is retried, six
  times by default after 1, 2, 4, 8, 16, and 30 seconds. Transient failures
  are a controller or transport that does not answer, a configuration file
  the submit command cannot read, and a submit command that a `PATH` entry
  names but that cannot be reached, such as a symlink into a mount that has
  stopped responding. A command no `PATH` entry names is not installed and
  fails at once (COORD-4). A job whose retries run out fails with the
  scheduler's error, the number of retries, and the option and environment
  variable that allow more; `show` reports it, and diagnosis names it a
  scheduler submission failure. Every failed submit command is also saved
  in each affected attempt's `scheduler_events.jsonl`, before another
  submission is tried, including every task of a native array. Its `submit`
  event records the time, one-based submission number, retry limit, error
  and command output, and either `retrying` with the next delay or `failed`.
  This history survives a successful retry, quiet output, and sync or async
  supervisor execution; `bug-report --job-id ATTEMPT_ID` includes it even
  for a job that succeeded. If saving the failure fails, submission stops
  with both errors rather than silently retrying without evidence.
  The classification and retries are
  `classifySchedulerSubmissionFailure`, `schedulerSubmissionRetries`, and
  `submitJobs`
  in
  [`internal/executor/scheduler_shared.go`](../internal/executor/scheduler_shared.go),
  using the bounded event log in
  [`internal/executor/scheduler_events.go`](../internal/executor/scheduler_events.go),
  with unit coverage in
  [`internal/executor/scheduler_shared_test.go`](../internal/executor/scheduler_shared_test.go)
  and
  [`internal/executor/slurm_test.go`](../internal/executor/slurm_test.go),
  and conformance in
  [`conformance/04-coordination/submit_retry_test.go`](../conformance/04-coordination/submit_retry_test.go).

Design and implementation notes:

- Shared-base operation relies on exclusive file creation, atomic rename, and
  advisory `flock` semantics from the shared filesystem. See
  [`internal/state/lock.go`](../internal/state/lock.go) and
  [`internal/state/lock_test.go`](../internal/state/lock_test.go).
- The state lock serializes queue consumption and shared metadata mutations.
  `run-locks/<run-id>` prevents conflicting ownership of one run, not
  independent starts in the same project. See
  `AcquireStateLock` and `AcquireRunLock` in
  [`internal/state/lock.go`](../internal/state/lock.go), and
  `TestConcurrentRunsFinishIndependently` in
  [`internal/projectrun/lifecycle_test.go`](../internal/projectrun/lifecycle_test.go).
- Project locks are scoped to project directories, so different projects largely
  isolate queue and run state. Server, registry, and filesystem state remain
  common base-level dependencies.
- `jobcontrol.Controller.Control` and `CancelJobs` signal local jobs by process
  group. The wrapper's PID is also its process-group ID via `Setpgid`, so a
  negative PID reaches both the wrapper and its command.
  Whether a recorded process (host, PID namespace, PID, process start) can
  be observed from here is decided once, by `state.ObserveProcess` and
  `state.ObserveProcessGroup`
  ([process_identity.go](../internal/state/process_identity.go)): same, gone,
  reused, another host, another namespace, or unverifiable. The PID namespace
  and start time come from `state.PIDNamespace` and `state.ProcessStart`
  ([process_platform.go](../internal/state/process_platform.go)): on Linux,
  the `/proc` namespace link and field 22 of `/proc/PID/stat`; on macOS,
  `none`, which means a platform without PID namespaces where every process on
  the host shares one PID space, and `p_starttime` from `sysctl kern.proc.pid`.
  The BSDs record `none` and no start time; other platforms record neither.
  A record whose namespace is empty, such as one an earlier rotari wrote on
  macOS, stays unverified. Local `cancel`,
  `suspend`, `resume`, and process-group liveness, client attachments, launch
  origins, the run lock, the coordinator check, and the execution probe all
  use it. `executor.LocalElsewhere` refuses a job that the run's `context.json`
  host or the job's own `job.json` places elsewhere (COORD-1), and
  `runnerHostMismatch` in `internal/jobcontrol` compares the host with
  the selected run's ownership lock (COORD-2), before any signal.
- `schedulerCommandHint` turns missing scheduler binaries into explicit errors
  and preserves scheduler stdout/stderr, including explanations for rejected
  operations on queued jobs (COORD-4).
- Finalization rechecks that the selected run's lock belongs to it while
  holding the state lock. New locks are written to a temporary file and
  published without replacing an existing lock, preventing partial JSON.
- State and registry trees use centralized permission helpers (COORD-5);
  `webui.GenerateStatic` is the intentional exception.

COORD-1 to COORD-5 are checked through the binary by
[`conformance/04-coordination/private_state_test.go`](../conformance/04-coordination/private_state_test.go),
which rewrites the host recorded in `context.json` and the run lock to
stand for another host, and COORD-1's namespace case by
[`conformance/04-coordination/pid_namespace_test.go`](../conformance/04-coordination/pid_namespace_test.go),
which runs rotari in a new PID namespace with `unshare` and skips where that
is not permitted.

## Concurrency and safety

Current metadata uses phase `concurrent` as a format discriminator, with
`runs` keyed by run ID for unsettled and temporarily finalized entries.
Each run's lifecycle comes from that entry and `run-locks/<run-id>`, never
from job-level outcomes. State version remains 3. Older writers reject the
unknown project phase. An idle legacy project migrates under `state.lock`;
a live/interrupted legacy project must settle before migration and still
uses the original project-wide `running.lock` restrictions.

| Selected run | Ownership | Reuse as a source | New unrelated run |
| --- | --- | --- | --- |
| Active | live/local or unverifiable remote owner | rejected | allowed |
| Interrupted | running/cancelling metadata without an active owner | recovery required | allowed, with warning |
| Settled | no active/interrupted ownership | allowed | allowed |

- **SAFE-1** `check` reports queue readiness (`ready` or `empty`) separately
  from `active_runs` and `interrupted_runs`; `show` reports each run's
  lifecycle. A killed coordinator leaves only its run interrupted.
  Removing a stale local lock does not settle it. Legacy projects retain
  `running`, `locked`, and `interrupted` readiness states until migration.
- **SAFE-2** Active runs do not block unrelated `run` or `retry` starts.
  Reusing an active run as a saved source remains forbidden. Deleting a
  settled historical run is allowed beside active siblings, but deletion
  containing an active/interrupted run, including whole-project deletion,
  is rejected. Queue edits and `reset` affect only the next queue.
- **SAFE-3** An interrupted run may remain unresolved while other work
  starts. CLI starts warn on stderr at acceptance, even with `--quiet`,
  naming unresolved runs and possibly surviving jobs. Structured acceptance
  and MCP start output carry `interrupted_runs`; Python retains CLI warnings
  in the returned run's `stderr`. Nothing marks the interrupted run ended.
  Reusing it via run/retry, copy, or export requires recovery; deleting it
  remains forbidden. Errors name the run and give recovery guidance.
  For a single interrupted run, the start warning and recovery hints offer
  `continue --dry-run` and `continue` with that run's ID before `unlock`. Printed
  `unlock` commands keep `--assume-stopped` out of the command line and
  explicitly name `unlock --assume-stopped` separately, requiring
  independent confirmation of termination before using it (SAFE-13). See `project.AssumeStoppedHint`
  in [inspect.go](../internal/project/inspect.go) and
  `TestInterruptedProjectNeedsRecovery` in
  [private_state_test.go](../conformance/04-coordination/private_state_test.go).
- **SAFE-4** `unlock` recovers an interrupted run: it leaves the queue as it
  is and settles only the target's management state. Sibling runs and
  latest-started metadata are preserved. A complete trustworthy summary repairs
  finalization under SAFE-15; otherwise recovery releases the target and
  names the `retry --run-id` command that reruns the failed/unfinished jobs,
  since the run took them from the queue when it started (CORE-3, RUN-12).
  `rotari unlock`, the MCP
  unlock tools, and the Web UI's Recover dialog (`/api/unlock`) share
  `project.Unlock` in
  [internal/project/unlock.go](../internal/project/unlock.go), covered by
  `TestUnlockByProjectState`. A `--run-id` selects that run; without one,
  multiple open runs are ambiguous and their IDs are reported. It
  refuses a run whose durable coordinator identity is verified alive,
  including without a lock and even with an override. Unknown ownership
  requires explicit `--assume-stopped` (SAFE-13), including remote and legacy
  records; a lock's PID alone is not positive-live identity evidence.
  Ownership is assessed afresh under the state lock for every apply.
  Execution assessment runs outside the state lock; apply reacquires it and
  rejects changed target lifecycle, ownership, coordinator or execution
  evidence, requiring a fresh preview. Unrelated queue and sibling changes
  do not invalidate the target recovery fingerprint.
  Successful recovery records authorization evidence in the existing run
  context without changing coordinator identity, queue or recorded results.
  Without `--run-id`, `unlock` of an idle project with no lock, or a project
  that does not exist, succeeds as a no-op and does not modify or create state.
  `TestCLIFlagPairUnlock` and `TestCLIFlagPairUnlockSafety` in
  [conformance/03-interfaces/pairruns/flag_pair_unlock_test.go](../conformance/03-interfaces/pairruns/flag_pair_unlock_test.go)
  check flag-order parity, retained state, and local-live, mismatched-run,
  remote, and lockless recovery using synthetic locks after fixture execution
  has stopped.
- **SAFE-5** `reset` clears only the queue for the next run and keeps run
  history. It is allowed while a run is running or interrupted, and never
  changes that run's state. Recovery is done separately with `unlock`.
- **SAFE-6** A command asks for confirmation only when stdin is a terminal.
  Otherwise `copy` into a non-empty queue fails with a message naming
  `--append`/`--overwrite`.
- **SAFE-7** Before recovering an interrupted run, the MCP unlock preview
  reports how many of its jobs' latest attempts have not recorded a final
  status; `unlock` prints the same warning when it recovers such a run. The
  scan reads files only, so a job killed without writing its status still
  appears to be running. Implemented in `scanInterruptedRunJobs` in
  [internal/project/inspect.go](../internal/project/inspect.go) over
  `state.LatestAttemptDirs`; checked by
  `TestUnlockRefusesLiveExecutions` and `TestMCPUnlockRecoversAnInterruptedRun`.
  CLI dry-run, MCP preview, and the Web preview (`GET /api/unlock`) also
  report coordinator ownership, permission, execution evidence, and refusal
  codes through shared `project.Unlock`; `TestUnlockFinalizationRepair` runs
  each variant over all three, and `TestUnlockRefusesLiveExecutions` checks
  the Web's refusal too.
  Both finalization and ordinary release check execution evidence under
  SAFE-16; active always refuses, unknown requires attestation, and
  `execution_checked` is true only for a nonempty inventory with scoped
  active/stopped classifications.
  `TestUnlockOwnershipAndDryRun` in
  [conformance/03-interfaces/unlock_test.go](../conformance/03-interfaces/unlock_test.go)
  checks CLI/MCP parity and nonmutation.
- **SAFE-13** Unknown coordinator ownership needs explicit attestation
  (`--assume-stopped` on the CLI, `assume_stopped` in MCP and Python).
  Verified live identity cannot be overridden. Refused applies return a
  machine-readable `coordinator_live` or `coordinator_unknown` code and
  inspection guidance naming the recorded host and PID namespace when
  available; original-host access alone may not restore PID visibility.
  Missing or insufficient identity, remote location and inaccessible
  evidence are unknown, not verified live. Malformed/unreadable context
  remains an error, not an overridable unknown. The operator must still
  independently confirm job termination. No configuration/environment
  variable enables the override. Shared policy is in
  [internal/project/unlock.go](../internal/project/unlock.go), tested by
  `TestUnlockCoordinatorPolicy`, `TestUnlockRejectsMalformedContext`, and
  `TestUnlockReassessesCoordinatorAtApply` in
  [internal/project/unlock_test.go](../internal/project/unlock_test.go).
  `TestUnlockOwnershipAndDryRun` checks it through CLI and MCP.
- **SAFE-14** `unlock --dry-run` and its Python projection expose the same
  permission, ownership evidence and revision as MCP unlock preview without
  changing project metadata, run locks, context, queue or results. A blocked
  preview succeeds as an inspection with `allowed: false`; refused applies
  fail (MCP `isError: true`) and retain structured refusal evidence. CLI JSON
  is selected with `--json`. MCP apply still requires `if_revision`, but the
  preview never bypasses a fresh ownership check. Checked by
  `TestUnlockOwnershipAndDryRun`, and by flag-pair tests in
  [conformance/03-interfaces/pairruns/flag_pair_unlock_test.go](../conformance/03-interfaces/pairruns/flag_pair_unlock_test.go).
- **SAFE-15** Unlock repairs management metadata to `finished` only when
  metadata names the selected running/cancelling run and its valid summary
  exactly covers the expanded commands, including array tasks and matrix
  members, without duplicate/missing results or invalid attempt associations.
  Carried outcomes must agree with their origins and explicit status marks.
  The inventory includes earlier attempts and incomplete launch records.
  Ownership still follows SAFE-13. Execution evidence follows SAFE-16:
  unknown executed or possibly executed units require explicit
  `--assume-stopped`; recorded terminal outcomes alone never establish
  termination. Without that attestation an otherwise repairable run refuses
  with `execution_unknown`, rather than silently choosing release.
  Only entries established never launched need no execution attestation.
  Repair uses `state.FinalizeRun`, preserves results, commands, origins, run
  ID and recorded finish time, completes applicable client status, and never
  replays notifications/hooks or consumes the next queue. Recovery evidence
  precedes mutation; partial cleanup can be retried. A readable but incomplete
  or inconsistent summary permits only `release` to collecting, with an
  explicit explanation, never invented results. Malformed/unreadable repair
  records are errors. Preview/apply expose `action` and `repair` through the
  shared policy and reassess the inventory at apply.
  Implemented in [internal/project/repair.go](../internal/project/repair.go),
  with unit cases in
  [internal/project/repair_test.go](../internal/project/repair_test.go).
  `TestUnlockFinalizationRepair` in
  [conformance/03-interfaces/unlock_test.go](../conformance/03-interfaces/unlock_test.go)
  checks CLI/MCP parity, execution refusal, expanded inventory, release,
  preserved state and repeated recovery.
- **SAFE-16** Read-only execution assessment is shared by `info` and
  finalization repair, independently of recorded outcomes. It inventories
  expanded commands, all attempts (including incomplete publication), and
  original executions behind carried results. Each unit reports identity,
  backend, state (`active`, `stopped`, `unknown`), source, observation time,
  scope and reason. New local attempts record host, PID namespace, group PID
  and leader start time in the existing `job.json`. Only matching host and
  namespace permit group inspection. An absent group establishes stopped;
  an existing group with matching leader start time establishes active.
  Missing/mismatching leader identity, surviving leaderless groups,
  inaccessible evidence and legacy identities are unknown, not stopped;
  possibly live groups are explicitly marked. Descendants leaving the
  recorded group are outside the probe's scope.
  Scheduler probes use bounded, rate-limited fresh queue/accounting queries
  and backend-owned parsers. Queued, held and suspended jobs are active;
  positive activity overrides terminal outcomes and is not overridable.
  Stopped requires a matching unique terminal accounting record and a
  successful classifiable queue query without active evidence. A queue
  command that exits non-zero saying the scheduler no longer holds the job
  (Slurm's "Invalid job id specified", PBS's unknown or finished job, LSF's
  "is not found"), the answer job polling reads the same way, is such a query
  showing the job absent; any other queue failure is not. Queue absence
  alone, wrong/ambiguous native identities, unknown states, query failures
  and missing accounting are unknown. SGE's whole-queue XML is fetched once
  per assessment, including its pending-job section. HTCondor is asked at the
  recorded schedd, and an ad without the attempt's `RotariAttemptID` is a
  wrong identity. Queries use the current
  scheduler environment and cannot inspect compute-node process groups.
  SSH attempts persist a private remote token. A bounded SSH query verifies
  the remote process identity and process group through `/proc` and the
  process-group table; absent state, unavailable process-table evidence and
  failed queries remain unknown. Descendants that leave the group are outside
  scope. Remote token state is
  retained for 30 days and pruned on a later SSH wrapper only when the
  recorded process group is absent, or when no process was recorded but the
  job's completion was; active or unverifiable groups are kept.
  The wrapper prunes after its job has started and recorded its process, and
  examines only state past the retention, so retained state never delays a
  job's start, however many SSH jobs ran on the host.
  For both finalization and ordinary release, active execution refuses with
  `execution_active` even with attestation; unknown refuses with
  `execution_unknown` unless attested; all stopped units need no execution
  attestation. Coordinator safeguards still apply. `execution_checked` is
  true only for a nonempty inventory whose units all have active/stopped
  evidence within scope, not a synonym for stopped or allowed. Execution
  probes run outside the state lock, then revalidate queue/meta and relevant
  run evidence under the lock before applying.
  Probes never signal, submit, rewrite results or infer successful outcomes.
  Implemented in
  [internal/executor/execution_probe.go](../internal/executor/execution_probe.go)
  and [internal/project/execution.go](../internal/project/execution.go), with
  focused tests in
  [internal/executor/execution_probe_test.go](../internal/executor/execution_probe_test.go)
  and [internal/project/execution_test.go](../internal/project/execution_test.go).
  `TestUnlockFinalizationRepair`,
  `TestUnlockExecutionEvidenceOverridesTerminalOutcome`, and
  `TestUnlockReadsAJobTheSchedulerForgotAsStopped` in
  [conformance/03-interfaces/unlock_test.go](../conformance/03-interfaces/unlock_test.go)
  check CLI/MCP parity, unoverridable activity, terminal/live conflicts,
  verified stopped repair, unknown legacy evidence, read-only previews, and
  release without attestation of a job the scheduler forgot.
  `TestSSHJobReadsAsRunning` in
  [conformance/02-lifecycle/ssh_executor_test.go](../conformance/02-lifecycle/ssh_executor_test.go)
  checks a loopback SSH job's active evidence on a host holding thousands of
  retained token directories, and that they are kept; the pruning order is
  checked by `TestSSHWrapperStartsTheJobBeforePruning` in
  [internal/executor/ssh_test.go](../internal/executor/ssh_test.go).
- **SAFE-8** While a project is running or interrupted, `add`, `copy`,
  `change`, `remove`, `import`, and `reset` edit the queue for the next run,
  since the run took its own jobs when it started (CORE-3). They leave the
  project's concurrent-format marker and every run lifecycle unchanged. `copy`
  rejects the running run, whose results are not final, and the interrupted
  run until `unlock`. Implemented by `project.EditQueueGuarded` in
  [internal/project/edit.go](../internal/project/edit.go) and
  `project.EnsureRunSettled` in
  [internal/project/inspect.go](../internal/project/inspect.go), covered by
  `TestEditQueueKeepsTheRunsPhase` and through the binary by
  `TestQueueEditsBesideAnActiveRun` and `TestResetClearsQueueBesideActiveRun` in
  [conformance/04-coordination/private_state_test.go](../conformance/04-coordination/private_state_test.go).
- **SAFE-9** `reset --recover` and `ROTARI_RESET_RECOVER` are rejected with an
  instruction to recover an interrupted run with `unlock`; neither is silently
  accepted. Checked through the binary by `TestResetRejectsRemovedRecoveryOptions`.
- **SAFE-10** When the selected run is the project's active or interrupted
  run and the next queue is non-empty, `show` displays the run snapshot and the
  next queue separately. JSON keeps the run's `commands` snapshot and adds
  `next_queue`; it never substitutes the next queue for the run's jobs.
  `check` continues to report the next queue's count. Checked through the
  binary by `TestShowActiveRunIncludesNextQueue`.
- **SAFE-11** Every command and interface that reads a project's run lock
  (CLI, Web API, and MCP alike) removes a stale lock: one recorded for this
  host and PID namespace whose coordinator PID is no longer alive. It removes the lock only once
  the project passes the consistency checks below, and only while holding the
  project state lock, at least shared, so it never removes a lock that a
  starting run has just written. A lock that fails the checks is left in
  place and reported. While another holder has the state lock exclusively,
  the reader leaves the lock for a later command instead of waiting. Removal
  changes nothing else: an interrupted run stays interrupted through
  `meta.json` until `unlock`, and output describes the lock as found. The
  removal is recorded in the run's `stale_lock_removed.json`: the lock as
  found and the removing command, PID, host, and PID namespace, which
  `bug-report` collects. A lock
  from another host or PID namespace is never stale (COORD-3). One implementation decides
  this, `Inspect`, `InspectRunLock`, and `InspectConsistent` in
  [internal/project/inspect.go](../internal/project/inspect.go); covered by
  `TestReadersRemoveStaleLockOnlyWhenConsistentAndUnlocked` in
  [internal/project/inspect_test.go](../internal/project/inspect_test.go)
  and through the binary, the Web API, and MCP by
  `TestCommandsRemoveStaleRunLock` in
  [conformance/04-coordination/stale_lock_test.go](../conformance/04-coordination/stale_lock_test.go)
  and `TestMCPRemovesStaleRunLock` in
  [conformance/03-interfaces/mcp_test.go](../conformance/03-interfaces/mcp_test.go).
- **SAFE-12** `delete --project -p NAME` and the Web API's
  `POST /api/delete-project` delete a whole idle project: its directory, with
  the queue, run history, client-attachment state, and project-scope
  configuration and notification files, and its runs' run registry entries.
  Other projects, and basedir, workspace, and global configuration, are left
  alone. The project leaves every listing at once: under the state lock its
  directory is renamed out of `projects/`, and it is removed after the lock
  is released. If that removal fails, for example on NFS while another
  process holds a file open, the project is still reported deleted, with a
  warning that names the leftover directory. On the CLI the project must be
  named by `--project-name/-p` on the command line; one that would come from
  `ROTARI_PROJECT_NAME`, `.rotari.toml`, or a configuration file is refused.
  `--project` cannot be combined with a run ID or `--all`, and takes
  `--dry-run` and `--if-revision` (CLI-7). A running or interrupted project
  is rejected as SAFE-2 and SAFE-3 say, and a missing project as CLI-11
  says. Implemented once by `Editor.DeleteProject` in
  [internal/queueops/delete.go](../internal/queueops/delete.go), which
  [cmd/rotari/delete.go](../cmd/rotari/delete.go) and
  [internal/webui/webui.go](../internal/webui/webui.go) call; covered by
  `TestDeleteProjectRemovesOnlyThatProject` and
  `TestDeleteProjectRejectsActiveRun` in
  [internal/queueops/delete_test.go](../internal/queueops/delete_test.go)
  and through the binary and the Web API by
  `TestDeleteProjectRemovesOnlyThatProject` in
  [conformance/04-coordination/private_state_test.go](../conformance/04-coordination/private_state_test.go).

Further rules:

- Before `check` reports an active or interrupted run, and before `run` or
  `reset` acts on that project state, rotari verifies that lock and metadata run
  IDs agree, the run ID is a safe path element, and the run directory and
  initial `context.json` exist. An interrupted run must also have its
  `commands.json` snapshot. A run writes `commands.json` before it takes the
  run lock, so an active run has it as well; the check still tolerates an
  active run without it, as an earlier rotari could leave one. A stale lock
  is removed only after these checks succeed (SAFE-11).
- The message for an interrupted run lists the jobs whose `status` or
  `status.json` is still non-terminal, with phase and last-update time;
  missing or unparseable job status counts as still running. The detail warns
  before `unlock`; it does not change what recovery may do.
- Server management is separate (`server status`, `server shutdown`); project
  commands do not stop or query a supervisor as a side effect. Only `run` and
  `retry` start one, for their own run.
- Destructive commands reject ambiguous targets, and exact IDs never degrade
  into latest-item selection.
- JSON writes use the common atomic helper. Optional fields must retain
  backward-compatible reads, and unrelated history must not be rewritten. See
  [`internal/state/store.go`](../internal/state/store.go) and
  [`internal/state/store_test.go`](../internal/state/store_test.go).

Implementation and tests: `project.Inspect` in
[`internal/project/inspect.go`](../internal/project/inspect.go) derives the
state, and `project.EnsureIdle` is the shared check for `run` and `delete`,
which reaches it through `project.Edit`. Queue edits go through
`project.EditQueue`, which takes the state lock and checks only that the
project state is consistent. `project.InterruptedRunDetail` builds the job detail.
`unlock` is [`cmd/rotari/unlock.go`](../cmd/rotari/unlock.go). Prompts go
through `isTerminal`, which asks for termios settings, so `/dev/null`, pipes,
and files are not terminals; see
[`cmd/rotari/terminal.go`](../cmd/rotari/terminal.go) and
[`cmd/rotari/terminal_test.go`](../cmd/rotari/terminal_test.go). SAFE-1 to
SAFE-6 are checked through the binary by
[`conformance/04-coordination/private_state_test.go`](../conformance/04-coordination/private_state_test.go).

## State load and write contracts

- **STATE-1** A command that reads `queue.json`, `commands.json`, or
  `summary.json` written by a newer rotari, with a greater `state_version`,
  fails with a message to upgrade rotari and leaves the file as it was. It
  never reads such a file by dropping the fields it does not know. The Web UI
  lists such a run as `unreadable`, showing the upgrade message on its page,
  and still shows the project's other runs.
- **STATE-2** These files without `state_version`, written before versioning,
  are read as version 1 and keep working.
- **STATE-3** Reading history never rewrites it: the commands and Web views
  that read a finished run leave its files as they were, whatever version
  they carry.
- **STATE-4** Load samples are observational: blank or malformed lines in
  `load_samples.jsonl` are skipped, and `show` and the Web UI still work.

STATE-1 to STATE-4 are checked through the binary by
[`conformance/04-coordination/private_state_test.go`](../conformance/04-coordination/private_state_test.go).

The `internal/state` package is the shared boundary for persisted project and
run data. How it implements these rules and the rest of the state layout:

- `LoadMeta` treats a missing `meta.json` as a new project and returns the
  collecting default with an RFC3339 `updated_at`. Existing metadata with an
  empty phase or timestamp receives the same defaults. Other read errors,
  including invalid JSON, are returned to the caller.
- `LoadQueue` treats a missing `queue.json` as an empty queue. Other read and
  decode errors are returned. `ReadQueueFile` reads the same files but returns
  `os.ErrNotExist` for a missing one, for callers such as restoring a run's
  `commands.json`, where a missing snapshot is an error.
  Job lookup through `resolve.JobInRun` likewise treats a missing snapshot as
  no jobs (including a run still starting), but returns other read, decode,
  and version errors rather than reporting a missing job. `run`, `retry`,
  `copy`, and `show` preserve those errors for job-name lookup. Covered by
  [`internal/resolve/job_snapshot_test.go`](../internal/resolve/job_snapshot_test.go)
  and [`conformance/04-coordination/job_lookup_test.go`](../conformance/04-coordination/job_lookup_test.go).
- `queue.json`, `commands.json`, `summary.json`, and `carried.json` carry `state_version`
  (`model.StateVersion`). `Store.WriteJSON` stamps the current version on every
  `model.Queue` and `model.RunSummary` it writes, without changing the
  caller's value. `LoadQueue`, `ReadQueueFile`, and `LoadRunSummary` read files
  without the field as version 1 and reject a newer version with
  `ErrNewerStateVersion`, telling the user to upgrade, instead of dropping
  fields this binary does not know. Read these files only through those
  loaders so the check applies. A reader that treats a run's `commands.json`
  or `summary.json` as optional calls `state.CheckRunVersions` first, so a
  newer file is refused rather than read as missing. Covered by `TestWriteJSONStampsStateVersion`
  and `TestLoadStateAcceptsLegacyAndRejectsNewerVersions` in
  [`internal/state/store_test.go`](../internal/state/store_test.go).
- Version policy: an added optional field does not change the version.
  For example, each result of a run summary carries the job's `name`, such
  as `train[3]`, so that `wait --json`, `show --json`, and the MCP tools can
  tell array tasks apart; summaries written before it have no `name`, and
  readers must not require it.
  Renaming, removing, or reinterpreting a field bumps `model.StateVersion`;
  the loaders then convert every older version in memory after decoding, and
  the conversion is recorded here with the old and new field mapping.
  Historical run files are never rewritten just to upgrade them. `meta.json`,
  `context.json`, and per-job files are not versioned yet.
- `LoadRunSummary` and `LoadContext` do not invent missing state. A missing
  or invalid file is returned as an error so callers can distinguish a run in
  progress from a completed run.
- `ReadJobTimestamp` resolves the latest valid attempt and returns an empty
  string for an unsafe path element, unsupported state filename, or missing
  file. `ReadAttemptTimestamp` applies the same file-name boundary to an
  already resolved attempt directory.
- `LoadLocalJobResult` requires the `finished_at` marker and a numeric
  `status` file. It returns the saved command and exit code, and treats
  missing, unsafe, or malformed state as no local result rather than
  fabricating one.
- `WriteJSON` and `Store.WriteJSON` create parent directories, write through a
  temporary file, apply the configured file mode, and publish with rename.
  Directory, encoding, permission, and rename failures are returned.
- Each file is replaced atomically, but `queue.json` and `meta.json` are not
  replaced together. Idle queue edits (`add`, `copy`, `change`, `remove`,
  `reset`, `import`) go through `project.WriteIdleQueue`, which writes the collecting
  metadata first and the queue second: the metadata change is harmless for an
  idle project, so a failed queue write leaves the previous queue in place.
  Run finalization and interrupted-run recovery keep their own order (queue
  first), so a failed metadata write leaves the project interrupted and
  recoverable instead of idle with a stale queue. See
  [`internal/project/edit.go`](../internal/project/edit.go) and
  [`internal/project/edit_test.go`](../internal/project/edit_test.go).
- `AppendLoadSample` creates the sample file as needed and appends one JSONL
  record. `ReadLoadSamples` ignores missing files, blank lines, and malformed
  records because load sampling is observational metadata, not run state.

When behavior crosses these boundaries, add a focused test at the public
command or persisted-state boundary. Keep CLI metadata, completion, user-facing
usage docs, and this document synchronized only where their contracts actually
change.
