# Run lifecycle and execution semantics

## Job logs

- **LOG-1** Each attempt records stdout and stderr according to its
  `log_mode`: `merge` is the default and records one combined `output` log;
  `separate` records `stdout` and `stderr` independently. The mode is
  independent of external output destinations. Covered by
  `TestJobStreamsPersistSeparately` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go).
- **LOG-2** `add --output FILE` and `add --error FILE` may each be repeated.
  They add external stdout/stderr destinations without replacing the attempt
  log. If `--output` is supplied without `--error`, stderr is routed to the
  `--output` destinations too; specifying `--error` routes stderr only to the
  `--error` destinations. This is independent of internal `log_mode`.
  Duplicates within either option are rejected; the same destination may be
  used in both lists to combine them externally.
- **LOG-3** Missing parent directories for external output destinations are
  created on the execution host before the command starts. A destination open
  or directory creation failure fails the job before its command starts;
  scheduler-native submission failure remains distinct from a failure on the
  execution host.
- **LOG-4** External destinations append by default; `--open-mode truncate`
  truncates each unique destination once before execution. When stdout and
  stderr are directed to the same destination, their combined ordering is not
  guaranteed.

## Run lifecycle

- **RUN-1** A filtered rerun executes the selected jobs, carries completed
  results outside the selection into the new run, and leaves the source run
  unchanged.
- **RUN-2** A run-level retry limit retries a failed job within the same run
  until it succeeds or the limit is exhausted; a successful retry makes the
  run successful.
- **RUN-3** At run start, rotari captures the caller's absolute working
  directory. On every executor, that directory is the default job working
  directory; a job's `--working-directory` overrides it, and a relative value
  is resolved against the caller's directory. The resulting path is interpreted
  on the execution host. If it is missing, inaccessible, or not a directory
  there, the job fails before its command starts; SSH and scheduler executors
  must not silently fall back to a login or scheduler default directory. The
  caller is responsible for making the path available on remote hosts (for
  example, through a shared mount); host-specific path mapping is not implied.
  Absent `[environment]`, `run` and `retry` default to `ALL` from the CLI
  and `NONE` from MCP (MCP-20). When present after merging, the table
  requires `mode = "ALL"` or `"NONE"` even with a CLI `--env` override.
  `pass` replaces lower lists and selects caller variables in `NONE`
  (missing names warn; under `ALL` a redundant list warns). `set` merges
  by name, using literal strings. From highest to lowest priority: rotari
  metadata, smoke overrides, explicit job variables, `set`, passed or
  inherited variables, then the standard `PATH` under `NONE`. A retry
  reloads this declaration; a resubmit and a smoke follow-up keep it.
  See [resolution](../internal/config/environment.go),
  [application](../internal/run/environment.go), `TestRunEnvironmentAcrossLaunchers`
  and `TestRunEnvironmentLayersAndRetry`.
  `--env=NONE` suppresses ordinary caller variables. Both modes preserve
  rotari-managed job metadata and the job's own `--env` values; job values
  override caller values, and rotari metadata is authoritative on name
  collisions. A run started from within an array task does not pass that task's
  `ROTARI_ARRAY_*` variables on under `ALL`, unless `pass` names them: only the
  run's own array tasks have them (`TestSurroundingArrayTaskIsNotInherited`).
  Rotari uses each executor's native environment transfer option
  where available and compensates for documented executor differences. The
  Scheduler-generated variables may be present when a scheduler supplies them;
  rotari guarantees propagation of caller values, not an identical set of
  scheduler metadata variables across executors.
  `PWD` is set to the effective job working directory, not copied from the caller; relative job
  `--working-directory` values are resolved against the caller's directory.
  `NONE` retains
  a standard executable `PATH`, job `--env`, and rotari-managed metadata while
  suppressing other caller variables unless declared. `ALL` forwards
  values, not just variable names, and is not a secret-management mechanism:
  sensitive values can reach remote jobs and scheduler records. The run's
  `context.json` and `ROTARI_CWD` record the caller's directory; they do not
  assert that the path exists on a remote host.

- **RUN-4** When a new run uses the `id-and-fingerprint` matching mode, Job
  ID/Origin matching is resolved first. Expanded execution units already
  matched that way are removed from the fingerprint candidates. The remaining
  normal jobs, array tasks, and matrix leaves form one candidate set. A
  fingerprint is computed from the command/argv, final explicitly stored
  `add --env` values, explicitly stored `add --working-directory` after `.` and
  `..` normalization, expanded matrix parameters, and array task number. It
  does not include job ID, name, executor settings, timeout, retry settings,
  DAG, or the array/matrix range as a whole. Fingerprints are recalculated
  from the current queue and historical `commands.json`; they are not
  persisted. Matching uses `(fingerprint, queue occurrence)` after ID matches
  have been removed. If counts differ for a fingerprint, all current units
  with that fingerprint are new work. A missing historical input makes that
  historical unit ineligible rather than using a weaker fallback.

- **RUN-5** Importing a manifest job without source provenance creates new
  work. The next `run` executes that job without looking up a previous-run
  result. Implemented in [internal/run/rerun.go](../internal/run/rerun.go) and
  covered by `TestImportedWorkflowRunsFreshJobs` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go).
- **RUN-6** `wait --until-failure` returns, with status 1 and the failures
  grouped by cause, as soon as a job of the waited run has failed with no
  retry left; a failed attempt that the run will retry does not count, and a
  run that finishes first is reported as `wait` reports any run. A job's
  result is final once the run records `final_result.json` for its attempt;
  [internal/runview/run.go](../internal/runview/run.go) marks it `Final`, and
  [cmd/rotari/wait.go](../cmd/rotari/wait.go) waits on it. Covered by
  `TestWaitUntilFailureReturnsAtAFinalFailure` and
  `TestWaitUntilFailureIgnoresAFailureTheRunRetries` in
  [conformance/02-lifecycle/wait_failure_test.go](../conformance/02-lifecycle/wait_failure_test.go).
- **RUN-7** In `--depends-on` and `--depends-on-finished`, a named array
  job's name stands for all of its tasks, as a stage name stands for its jobs
  and a matrix name for its members: `--depends-on train` waits for every
  task of the array `train` to succeed, and `--depends-on-finished train` for
  every task to finish. The expansion is in `QueueToJobs` in
  [internal/model/model.go](../internal/model/model.go); covered by
  `TestArrayNameDependsOnEveryTask` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go).
- **RUN-37** `--depends-on` and `--depends-on-finished` name a prerequisite
  by a job, stage, array, or matrix name, or by a job ID in the queue: a
  plain job's or matrix member's ID stands for that job and an array's ID for
  all its tasks, as the array's name does. One resolver,
  `ResolvePrerequisites` in
  [internal/model/prerequisites.go](../internal/model/prerequisites.go),
  called from `QueueToJobs`, turns both into the job IDs that validation, the
  engine, rerun expansion, and wait reasons follow; the queue keeps the
  value as written. So that each value has one reading, `ValidateStageNames`
  refuses a job, stage, or matrix name that is another job's ID or an array
  task's ID, and a dependency on one array task (`--depends-on-task` is for
  matching tasks); `add` never generates an ID that is a name in the queue.
  An ID dependency survives `change --set-job-name`, keeps `remove` from
  taking its prerequisite, follows a job `copy` gives a new ID, and is
  exported as the prerequisite's name (refused for an unnamed one), since
  `import` assigns new IDs. `show JOB` prints it with the job's name after
  it. Covered by `TestDependenciesByJobID` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go)
  and `TestMCPAddDependsOnAReturnedJobID` in
  [conformance/03-interfaces/mcp_cli_arguments_test.go](../conformance/03-interfaces/mcp_cli_arguments_test.go).
- **RUN-22** With `--depends-on-task NAME` (and
  `--depends-on-task-finished NAME`), an array task waits only for the task of
  NAME with the same ID, and a matrix member only for the members of NAME with
  the same values of the keys both matrices have (both, for matrices of
  arrays). The rules are in
  [internal/model/task_dependencies.go](../internal/model/task_dependencies.go):
  `QueueToJobs` adds each job's counterparts to its `DependsOn` /
  `DependsOnFinished`, so the engine blocks only the tasks whose counterpart
  failed, and a rerun that re-executes a counterpart re-executes its
  dependents. Jobs that do not match (a single job on either side, different
  task IDs, no shared matrix key, a member without a counterpart, an array
  against a matrix without arrays, a stage) are refused by `add` and `change`
  when NAME is queued, by a manifest, and by every run start, with a message
  suggesting `--depends-on`; if the rules fail where nothing reports it, the
  job gets a dependency no job satisfies, never none. `copy` keeps, drops,
  rewrites, or refuses a task dependency as
  [docs/RECOVERING.md](../docs/RECOVERING.md#choosing-which-jobs-rerun)
  describes. Covered by `TestTaskDependenciesWaitOnlyForCounterparts` and
  `TestTaskDependencyFailureBlocksOnlyItsCounterparts` in
  [conformance/02-lifecycle/task_dependencies_test.go](../conformance/02-lifecycle/task_dependencies_test.go).
- **RUN-8** A workflow manifest's `matrix_exclude` and `rotari add`'s
  `--matrix-exclude` omit each Cartesian combination matching all assignments
  in any exclusion rule. The CLI option requires `--matrix`; supplying it
  without a matrix is an error, as is a rule that names one dimension twice,
  in the CLI and in every manifest format. Normalized exclusions are stored
  with matrix provenance, and queue/run export followed by import preserves
  the same effective combinations. Covered by
  `TestWorkflowMatrixExclusionExportImport` and
  `TestMatrixExclusionRejectsRepeatedDimension` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go).
- **RUN-9** Each attempt that a run submits records its artifact candidates
  in the attempt's `artifacts.json`: file and directory references found
  statically in the job's command arguments, the shell code and shell
  scripts it runs, the Python files it names, its own `--env` and matrix
  values, its `--output`/`--error` destinations, the paths declared with
  `add --artifact`, and the configuration files those reference, each with the
  accepting rule and where it was found. Relative references are resolved on
  the attempt's working directory. A candidate is not a claim that the path
  exists or was written by the job, and discovery never changes the job's
  execution or result. Declared paths are kept by `change` (`--artifact`
  replaces them, `--clear-artifacts` clears them), copy, export, and import,
  and are not part of the job's fingerprint. An attempt without the file has
  no discovery
  information, not no associated files. The rules are in
  [internal/artifact](../internal/artifact/) and the recording in
  [internal/projectrun/artifacts.go](../internal/projectrun/artifacts.go);
  covered by `TestStartedAttemptRecordsArtifactCandidates` in
  [conformance/02-lifecycle/artifacts_test.go](../conformance/02-lifecycle/artifacts_test.go).
  [Artifact candidate rules](#artifact-candidate-rules) lists every rule
  with examples of what is recorded and what is not.
- **RUN-10** An edited `status` in an imported manifest applies to what it is
  written on. A plain job's `status` is the job's own. An `instances` entry's
  `status` applies to that matrix combination or array task. A matrix or array
  job has no status of its own: export writes none, a leaf missing from
  `instances` keeps its source result, even when `instances` is empty, and
  import rejects a job-level `status` rather than ignoring it. The one value accepted is the
  aggregate of the linked source results that earlier exports wrote, so those
  manifests still import. A leaf the source never ran, such as a task added
  by widening an array, has no result to keep and stays unfinished rather
  than accepted. The rules are `desiredStatus` and `checkGroupStatus` in
  [internal/workflow/reconcile.go](../internal/workflow/reconcile.go);
  covered by `TestImportedArrayWideningExecutesNewTasks` and
  `TestImportedGroupStatusKeepsUnlistedLeafResults` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go),
  and by `TestReconcileGroupStatusComesOnlyFromInstances`,
  `TestReconcileLeavesNewArrayTasksUnfinished`, and
  `TestFromRunGivesGroupStatusesOnlyToInstances` in
  [internal/workflow](../internal/workflow/).
- **RUN-11** Export and import select the latest command snapshot by the
  latest leaf finish time (or submission time for unfinished leaves), falling
  back to run finish time. If timestamps tie, the last listed run wins; random
  run ID suffixes do not define ordering. Selection is implemented in
  [internal/workflow/source.go](../internal/workflow/source.go) and
  [internal/workflow/reconcile.go](../internal/workflow/reconcile.go), covered
  by `TestMergeRunsUsesListedOrderForSameTimestamp` and
  `TestListedCommandRunUsesListedOrderForSameTimestamp` and
  `TestLatestMatrixMemberUsesListedOrderForSameTimestamp` in
  [internal/workflow/reconcile_test.go](../internal/workflow/reconcile_test.go),
  and through the CLI by
  `TestWorkflowExportUsesListedRunOrderForTimestampTies` in
  [conformance/02-lifecycle/workflow_snapshots_test.go](../conformance/02-lifecycle/workflow_snapshots_test.go).
- **RUN-12** A run that ended without writing `summary.json`, such as an
  interrupted run after `unlock`, can be the source of a filtered rerun. Its
  jobs' results resolve through the jobstatus chain from their latest
  attempts or the results the run carried; a job that never finished has no
  result and counts as unfinished. Implemented by `unsummarizedRunResults` in
  [internal/projectrun/origins.go](../internal/projectrun/origins.go), covered
  by `TestPlanRunReadsResultsOfARunWithoutSummary` in
  [internal/projectrun/plan_test.go](../internal/projectrun/plan_test.go) and
  through the CLI by `TestRerunOfAnInterruptedRun` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go).
  A run that failed after acceptance has a summary, and its jobs that never
  started have no result in it, so they are unfinished in the same way
  (RUN-35).
- **RUN-13** `run --run-id RUN` and `retry --run-id RUN` build the new run's
  command snapshot from the settled source run without copying it through
  `queue.json`; the next queue's bytes remain unchanged. The project revision
  still changes when the new run updates metadata. A result
  selection on an empty queue follows the same path from the latest run.
  `--overwrite` is rejected for both commands; replacing or appending to the
  next queue remains the job of `copy`.
  When a same-project saved snapshot bypasses a non-empty queue, the
  preview and start identify the resolved source run and the number of
  queued jobs left untouched (each array task counts separately). This
  is information, not a warning or confirmation prompt. JSON receipts
  report `source_run_id` and `bypassed_queue_jobs`; the agent MCP profile
  uses `source_run` and `bypassed_queue_jobs`. The count is omitted when
  no queue is bypassed. The new run keeps its own `run_id`.
  Implemented by [`PlanRun`](../internal/projectrun/plan.go),
  [`queueops.Editor.CopySnapshot`](../internal/queueops/copy.go),
  [`Runner.Begin`](../internal/projectrun/lifecycle.go) and
  [`SavedRunNotice`](../internal/projectrun/source_notice.go); checked by
  `TestPreviewRunCopiesSavedSourceWithoutChangingNextQueue`,
  `TestBeginAndFinishKeepQueueForSourceSnapshot`,
  `TestBeginRunUsesSavedSnapshotAndLeavesQueueUntouched`,
  `TestRetryFromSavedRunLeavesNextQueueUntouched`,
  [TestSavedRunIdentifiesBypassedQueue](../conformance/02-lifecycle/lifecycle_test.go),
  [TestMCPRetryFromSavedRunKeepsNextQueue](../conformance/03-interfaces/mcp_test.go)
  and [TestMCPCLIRetryIdentifiesBypassedQueue](../conformance/03-interfaces/mcp_cli_arguments_test.go).
- **RUN-14** When `run` or `retry` uses a non-empty queue for a result
  selection, the preview and run report which failed or unfinished jobs from
  the latest run are absent from the queue and how to include them. The report
  does not change queue selection or execution. MCP preview and start return
  the same structured source run and omitted job IDs. Implemented in
  [`PlanRun`](../internal/projectrun/plan.go) through
  `OmittedFailedOrUnfinished`; checked by
  `TestPlanRunReportsFailedSourceJobsOmittedByNonEmptyQueue`,
  `TestRetryReportsFailedJobsOmittedByNonEmptyQueue`, and
  `TestRunToolsReportFailedJobsOmittedByQueue`.
- **RUN-23** A `run` or `retry`, or its preview, whose selection executes no
  job fails with exit status 1 before any run is recorded: a result
  selection or `--filter-*` option that matches nothing, such as a mistyped
  `--filter-failure-cause`, or a plain `retry` after every job succeeded.
  With `--to-project` no project is created. `copy` refuses a selection that
  matches nothing the same way. The error names where the jobs came from,
  `run RUN` when the snapshot is copied from that run and `queue "PROJECT"`
  otherwise, counts those jobs by result, and lists their failures by cause,
  most frequent first and quoted as `--filter-failure-cause` takes them
  (SEL-11). MCP `rotari_preview_run` and `rotari_start_run` return the same
  error. Implemented by `checkExecutesAJob` in
  [`PlanRun`](../internal/projectrun/plan.go) and by
  [`run.NoMatchingJobsError`](../internal/run/no_match.go), which
  [`queueedit.Copy`](../internal/queueedit/copy.go) also uses; checked by
  `TestPlanRunRefusesASelectionThatExecutesNoJob` in
  [internal/projectrun/plan_test.go](../internal/projectrun/plan_test.go),
  `TestNoMatchingJobsErrorListsCausesTheFilterAccepts` in
  [internal/run/plan_test.go](../internal/run/plan_test.go), and through the
  CLI by `TestSelectionThatMatchesNoJobIsRefused` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go).
- **RUN-15** Before it dispatches any job, a run records in `sources.json`
  the version-control revision of each repository that its executed jobs'
  working directories belong to, so the record names the code a run
  executed. A jj repository, colocated with git or not, is read after
  snapshotting its working copy, which adds one jj operation; the run records
  the working-copy commit ID, which covers edits nobody committed, and its
  change ID. A git repository records `HEAD`, whether tracked files had
  uncommitted changes, and the number of untracked paths (neither tracked nor
  ignored, an untracked directory counted once, whatever
  `status.showUntrackedFiles` says), which views show as
  `(uncommitted changes)`, `(N untracked paths)`, both, or `(clean)`. A
  directory in no repository is not recorded, and a
  failed read records why. Carried jobs add nothing, because they did not run
  in this run. `show` for a run and `lineage RUN` list the sources, `show -j`
  gives the job's own, and `lineage RUN_A RUN_B` compares each repository as
  `changed`, `unchanged`, or `unknown`: a side did not record it or could not
  read it, or a git working tree had uncommitted changes, so the same commit
  may hold different code. Untracked paths alone do not make it `unknown`;
  when the two sides' descriptions differ, both are printed. `lineage
  --json`, the MCP run summary and
  comparison, and the Web API run carry the same records; MCP names each
  repository by its last path element, as it names a basedir. Reading is
  [`internal/sourcerev`](../internal/sourcerev/sourcerev.go), recording is
  `projectrun.Runner.Execute`, and the comparison is
  `runlineage.CompareSources` on `model.CompareSourceRevisions`.
  Each attempt of an executed job also records, as the run submits it, the
  revision of its working directory's repository in the attempt's
  `source.json` (`model.AttemptSource`: `revision`, null when it was in no
  repository; the run's `run_revision`; `change`, the comparison above from
  the run's to the attempt's; `differs`; `read_at`), so code committed or
  edited during the run, by hand or by an earlier job, is recorded with the
  attempts that started from it. `differs` is set when `change` is not
  `unchanged` and the two are described differently: another commit, a git
  tree that became dirty, a failed read (recorded with its error, never as
  unchanged), or a lost repository; untracked paths alone, or uncommitted
  git changes on the same commit both times, do not differ. A read is
  shared through `sourcerev.Recent`: each repository is read by one caller
  at a time, and a read is reused by attempts submitted less than
  `sourcerev.RecentWindow` (one second), or the time the read took if that
  is longer, after it ended, when it started after the last attempt of the
  run ended, so an attempt never takes a read from before a
  job it depends on ended; the run's own reads seed it. A read never takes
  git's index lock, so it does not fail a git command run beside it, and a
  version-control command is given up after `sourcerev.Timeout`. An attempt that
  differs adds a run warning (RUN-36), `job J attempt A started from R2,
  the run recorded R1 in ROOT`, once per revision of a repository, and
  after ten revisions one last warning that later ones are not warned
  about; a record that cannot be written is a run warning too, and the
  attempt still runs. `show -j` prints the attempt's record as `Source:`,
  adding `; the run recorded R1` when it differs, and an attempt without one
  (from an older rotari) the run's; `show -j --json` gives `source` for the
  job's shown attempt (also the run's fallback) and for each of its
  `attempts`, the Web API's attempts give `source` and `source_label`, the
  Web job row flags an attempt that differs, and `bug-report` collects the
  file. A scheduler job reads when it is submitted, not when it starts.
  Implemented by `attemptSources` in
  [internal/projectrun/attempt_source.go](../internal/projectrun/attempt_source.go)
  and [internal/sourcerev/recent.go](../internal/sourcerev/recent.go);
  covered by `TestAttemptSourceComparisonAndWarning` and
  `TestRecentReusesAReadWithinItsWindowUntilInvalidated`. The whole
  rule is covered through the binary by
  [`conformance/02-lifecycle/sources_test.go`](../conformance/02-lifecycle/sources_test.go),
  the attempts by `TestAttemptRecordsTheRevisionItStartedFrom` and
  `TestAttemptRecordsAJJWorkingCopyEdit`.
- **RUN-24** A preview of a run or retry (`--dry-run`, text or `--json`, and
  MCP `rotari_preview_run`) reports each file the executed jobs run as code
  whose content the commit RUN-15 would record does not hold. The files
  are the shell scripts and Python files artifact discovery finds a job
  running: a recognized shell's script operand and each `.sh` or `.py` file
  named by an argument, an environment value, or shell source, including
  scripts read in turn (`artifact.CodeFiles`), with relative names resolved
  on the job's working directory as the run resolves it, against the
  directory the preview runs in. In git, such a file is reported when it is
  `untracked`, `ignored`, or `modified` (uncommitted changes, staged or
  not); in jj, when the working-copy snapshot, which the check takes as the
  run would, leaves it out (`untracked`). A repository that cannot be checked
  reports its files as `unknown` with the error, never as committed. Files
  in no repository, missing files, and the files of carried jobs are not
  reported. Text output prints one `WARNING:` line per file on stderr,
  naming the jobs that run it and the file relative to its repository,
  even through a symlinked working directory. JSON and MCP keep the input
  absolute path and list the files in `uncommitted_files`
  (`path`, `root`, `vcs`, `state`, `error`, `job_ids`), always a list. The
  report does not change the plan, its revision, or the exit status, and a
  run that is not a preview does not check. Python imports, modules run with
  `-m`, programs without those extensions, and paths built at run time are
  not found; a committed file can still be stale, and edits made after the
  run starts are not checked (each attempt records its revision, RUN-15).
  Implemented by
  [`projectrun.UncommittedCode`](../internal/projectrun/uncommitted.go) on
  [`sourcerev.CheckFiles`](../internal/sourcerev/sourcerev.go); covered by
  `TestRunPreviewWarnsAboutUncommittedCode` in
  [`conformance/02-lifecycle/sources_test.go`](../conformance/02-lifecycle/sources_test.go)
  and `TestMCPRunPreviewListsUncommittedCode` in
  [`conformance/03-interfaces/mcp_test.go`](../conformance/03-interfaces/mcp_test.go).
- **RUN-25** `run --watch-dir DIR` and `retry --watch-dir DIR`, repeated
  or set in the configuration, record the files each attempt changed in DIR,
  absolute or relative to the job's working directory. The job's wrapper
  makes a marker in the attempt directory just before the command starts
  and, however the attempt ends (exit, failure, timeout, cancel), lists the
  regular files in DIR newer than it in the attempt's `written.txt`, one
  absolute path per line as the job's host sees it, stopping after 10,000.
  The marker and the files share the filesystem's clock, so paths built
  inside the program are found on every host that shares the directory.
  When a job's final attempt ends, the coordinator adds its listing to the
  basedir's index (`written/index.jsonl`, attempts of the last 30 days, all
  projects) and records in the job's result, as `written_overlaps`, each
  other job's attempt that wrote one of its files: `overwrote` when that
  attempt had finished before this one started, `written_while_both_ran`
  when their run times overlapped, since each listing then holds the
  other's files. An attempt with the same job fingerprint (the same work
  run again) is not reported, nor is one that started after this one
  finished, which reports this one itself. A result lists at most the 10
  newest such attempts, each naming at most 20 of the shared files with
  their count, and counts the rest as `written_overlaps_omitted`, which
  every place that shows the overlaps also reports, so the result and the
  run summary that repeats it stay small however many jobs share a file.
  A failure to read, record, or
  compare the listing, and a listing cut at the limit, is `written_error`.
  Neither changes the job's outcome. The run's progress output prints a
  `WARNING:` block naming the other job, its project, run, and attempt, and
  the files; `show` of the job and of its run print `Written files:` lines;
  `show -j JOB --artifacts`, its JSON, and the Web UI's Artifacts list add
  the files as "Written by this attempt", marking those another job wrote,
  and the Web run page marks the job; notifications of the `job.finished` event
  carry them as the `written_overlaps` field. An empty value, or one with a newline or NUL,
  is refused. Without `--watch-dir` nothing is listed and no index is kept.
  Per-job `expect_written` and `require_written` declarations also add their
  literal directory prefixes to that job's watched directories (RUN-33).
  SSH jobs and Web UI run starts do not watch; MCP run starts watch the
  directories their `watch_dirs` name (MCP-17). Implemented by
  [`internal/executor/wrapper.go`](../internal/executor/wrapper.go) and
  [`internal/written`](../internal/written/written.go), recorded in
  [`internal/projectrun/written.go`](../internal/projectrun/written.go);
  covered by `TestRunWarnsWhenAJobOverwritesAnotherJobsFiles` and
  `TestRunWithoutWatchedDirectoriesRecordsNoWrittenFiles` in
  [`conformance/02-lifecycle/written_files_test.go`](../conformance/02-lifecycle/written_files_test.go).
- **RUN-26** Before starting a coordinator inside a scheduler allocation,
  `run` and `retry` warn on stderr without refusing the run, for synchronous
  and asynchronous starts. The same text is in the run's JSON `warnings`
  and MCP start result; `rotari web` warns when starting, not when merely
  reporting an already-running detached server. Detection uses
  `SLURM_JOB_ID`, `PBS_JOBID`, `LSB_JOBID`, or `JOB_ID` together with
  `SGE_ROOT`, independently of the jobs' selected executor. A valid
  `SLURM_JOB_END_TIME` Unix timestamp adds the allocation's announced end;
  an invalid value explicitly reports that its end time is unknown. No
  allocation means no warning. The coordinator snapshots the allocation in
  its run context. A detached coordinator survives a disconnected terminal,
  not the enclosing scheduler allocation. Implemented by
  [model/coordinator.go](../internal/model/coordinator.go); covered by
  `TestSchedulerAllocationWarnsBeforeRun`,
  `TestSchedulerAllocationWarnsBeforeWebStartup`, and
  `TestMCPWarnsAndExplainsCoordinatorInterruption`.
- **RUN-27** `run --smoke` (MCP `rotari_preview_run` and `rotari_start_run`
  with `smoke`) does not run project `P`'s jobs; it tries them. It plans
  `P`'s run as `run` would, with the same selection, filters, and options
  (so `retry --smoke` tries the failed and unfinished jobs a retry would
  execute), and runs a copy of each job that run would execute, once, in
  project `P.smoke` of the same basedir, created as needed. The copies keep their
  job IDs and names; a job they depend on that the run carries or leaves
  out counts as it would in the real run. `P`'s queue, definitions, and
  runs are not changed, so `P`'s results, `--failed`/`--unfinished` reruns,
  `--match-by`, and lineage never see the trial. The trial's `--watch-dir`
  listings go to their own index (`written/smoke/index.jsonl`), so trials
  are compared only with trials and real runs only with real runs (RUN-25).
  Because the copies share IDs and names, a lookup without a project
  (`--project-name`, `ROTARI_PROJECT_NAME`, or config) prefers the real
  project: project inference ignores `P.smoke` beside `P` (RES-2), and a
  job ID, job name, or run name that matches in both `P` and `P.smoke` of
  one basedir means `P`'s, in every command and in `cancel`, `suspend`, and
  `resume`'s search of active runs. `-p P.smoke`, a run ID, or an attempt ID
  reaches the trial. `--smoke` cannot be combined with `--to-project`;
  `--dry-run` reports the plan with the trial it would run first (JSON
  `smoke`: `project`, `settings`, `then_run`, `try`). Implemented by
  [`internal/smoke`](../internal/smoke/settings.go) (`Plan`, `BuildQueue`)
  and the supervisor's
  [`planSmoke`](../internal/supervisor/smoke.go); the lookup preference by
  `resolve.preferRealProjects` in
  [`internal/resolve/scope.go`](../internal/resolve/scope.go). Covered by
  `TestSmokeRunTriesJobsInItsOwnProject` and
  `TestSmokeRunChecksWrittenFilesBeforeTheRealRun` in
  [`conformance/02-lifecycle/smoke_test.go`](../conformance/02-lifecycle/smoke_test.go).
- **RUN-28** What a trial changes comes from the `[smoke]` config section
  (loaded as RES-23 describes; for MCP, from the MCP server's working
  directory and the project's basedir and project). `env` (a table of `NAME = VALUE`) sets each
  variable over the job's own value; `<executor>_options` (such as
  `slurm_options`) replaces the executor options of that executor's jobs,
  and `executor_options` those of jobs whose executor has none listed;
  `timeout` replaces each job's timeout. Every copy also gets
  `ROTARI_SMOKE=1`, which `env` cannot set, and no retries or retry
  conditions. `per_matrix = "first"` tries only the first executed member
  of each matrix and task of each array; `"all"`, the default, tries every
  one. `run --smoke-env NAME=VALUE` (repeated) merges by name over the
  config's `env`; `--smoke-executor-option` (repeated) replaces every
  config executor option for every executor; `--smoke-timeout` replaces
  `timeout`. An unknown key, an invalid value, a variable that is a
  dimension of a tried matrix, and any `--smoke-*` or `--then-run` flag
  without `--smoke` are refused before anything runs. The real job's
  definition and fingerprint are unchanged. Implemented by
  `smoke.ParseConfig`, `Settings.Apply`, and `BuildQueue` in
  [`internal/smoke`](../internal/smoke/queue.go); covered by
  `TestSmokeRunTriesJobsInItsOwnProject` and, through MCP,
  `TestMCPSmokeRunTriesJobsThenStartsTheRealRun` in
  [`conformance/03-interfaces/mcp_test.go`](../conformance/03-interfaces/mcp_test.go).
- **RUN-29** When a smoke run's jobs have ended, each is judged and the
  verdicts are kept in the run's `smoke.json`. A job passes when it
  succeeded (so within its smoke timeout) and its final attempt's listing
  (RUN-25) holds a file matching each `[smoke].expect_written` and each
  per-job `expect_written` and `require_written` declaration (RUN-33). A
  pattern is relative to the job's working directory,
  or absolute when it starts with `/`; `*` and `?` match within a name,
  `**` any number of names, and `{a,b}` alternatives. `expect_written`
  without `--watch-dir` is refused, and so is MCP's without `watch_dirs`. A listing that is missing, unreadable, or cut at its limit is
  noted with the verdict. The completion output prints `=== Smoke run
  passed ===` or `failed`, and for each job `PASS` or `FAIL`, its status and
  exit code, its log, and for a failure the cause, an evidence line, a fix
  (for a smoke timeout, naming `--smoke-timeout`), and the patterns nothing
  matched. `run --json`, `wait --json`, `lineage --json` of the run, and
  `status` carry the record as `smoke`; MCP `rotari_run_summary` and
  `rotari_wait_run` carry it as `smoke`, including each job's `logs` with
  the registered state directory replaced by `BASEDIR` and evidence paths
  redacted; the Web API run carries it as `smoke`, and the Web run page
  labels the run "smoke" and shows the verdicts. A smoke run with a job
  that did not pass, that ended before its jobs were judged, or whose real
  run `--then-run` could not start, fails: `run` and `wait` exit 1 even
  when every job succeeded. Implemented by
  `smoke.Evaluate` in [`internal/smoke/record.go`](../internal/smoke/record.go)
  and `judgeSmoke` in
  [`internal/supervisor/smoke.go`](../internal/supervisor/smoke.go), with
  MCP output in [`internal/mcp/smoke.go`](../internal/mcp/smoke.go);
  covered by `TestSmokeRunTriesJobsInItsOwnProject`,
  `TestSmokeRunChecksWrittenFilesBeforeTheRealRun`, and
  `TestMCPSmokeRunTriesJobsThenStartsTheRealRun`.
- **RUN-30** With `--then-run` (MCP `then_run`, which needs `smoke`), the
  smoke run's supervisor starts the real run in `P` once every trial job
  passed: the same selection and options, the same run name, and `P`
  unchanged since the trial was planned, or the real run is refused and the
  record says why (`then_run_error`). When a job failed, it starts nothing.
  The record names the real run as `then_run_id`. A synchronous `run`
  follows the real run as `wait` does and exits with its code; with
  `--json` it prints two lines: the smoke run's object, then the real
  run's. With `--async`, or after a detach, the CLI does not follow it;
  `wait` on the smoke run names the real run and how to wait for it.
  Implemented by `startThenRun` in
  [`internal/supervisor/smoke.go`](../internal/supervisor/smoke.go) and
  `followThenRun` in [`cmd/rotari/run_command.go`](../cmd/rotari/run_command.go);
  covered by `TestSmokeRunChecksWrittenFilesBeforeTheRealRun` and
  `TestMCPSmokeRunTriesJobsThenStartsTheRealRun`.
- **RUN-31** A run or retry preview (`--dry-run`, text or `--json`, and MCP
  `rotari_preview_run`) estimates each executed job from successful, finished
  attempts in the selected basedir's projects that started within the last
  90 days, skipping one that cannot be measured (CLI-45). It uses the first non-empty
  match tier: identical fingerprint; the same script with at least one
  shared environment or matrix value and no differing shared values; then
  the same script. Each attempt is one sample. The estimate reports median,
  minimum, maximum, sample count, and match level; no history is `null`, not
  zero. The run estimate is present only when every executed job has one:
  the longest median when `--local-concurrency` can run every job at once,
  as it always can without a limit (reported as concurrency 0), otherwise the greater of the longest median and the sum of medians divided
  by concurrency. Its method and concurrency are reported. This is a
  scheduling heuristic: it does not simulate dependencies or scheduler
  queues. Estimates and non-blocking declared-output collision warnings do
  not affect selection, the preview revision, or the run's outcome (RUN-34).
  Implemented by
  [`internal/usage.EstimateJobs`](../internal/usage/estimate.go) through
  [`projectrun.Runner.PreviewRun`](../internal/projectrun/plan.go); covered
  with script-group estimates by
  `TestRunPreviewAndUsageReportHistoricalDurationEstimates` in
  [`conformance/03-interfaces/duration_estimate_test.go`](../conformance/03-interfaces/duration_estimate_test.go).
- **RUN-32** `run`/`retry --expect-written PATTERN` is an opt-in warning
  check, repeatable and available through normal command configuration,
  `ROTARI_EXPECT_WRITTEN`, and Python's `expect_written` option. It requires
  valid patterns and non-empty `--watch-dir` settings. Patterns match each
  executed job's final successful attempt's written listing, relative to its
  working directory or absolute, with the same `**` and `{a,b}` rules as
  smoke expectations. Relative checks recognize existing directory symlink
  aliases without requiring recorded files to still exist. Existing unchanged
  files and writes from earlier attempts do not satisfy the check. Array tasks
  and matrix members are checked individually; carried results keep their
  original warnings and are not checked again. Unmatched patterns persist as
  `missing_written`; incomplete or unreadable listings and failures of needed
  directory inspection persist as `written_error`.
  Warnings never change exit codes, outcomes, dependency release, or
  retry/result selection. Failed, cancelled, and never-started work is not
  checked for successful output. SSH work selected for execution is refused
  before run creation, including in dry-run previews.
  CLI progress, `show`, attempt artifact listings, Web job/artifact views and
  JSON expose the warnings. The notification field `missing_written` lists
  the patterns and follows the channel's existing `job_success` selection.
  The normal warning option applies to both a smoke trial and its
  `--then-run` run; `[smoke].expect_written` remains an independent strict
  trial verdict. Per-job `expect_written` and `require_written` declarations
  are separate from this run-wide warning option (RUN-33). Web/MCP start
  forms do not accept these CLI run options.
  Directory watching remains mtime-based, not attribution to a process:
  concurrent writers should use separate working directories or output
  paths. Implemented by
  [`internal/written/expected.go`](../internal/written/expected.go),
  [`internal/projectrun/written.go`](../internal/projectrun/written.go), and
  [`internal/projectrun/plan.go`](../internal/projectrun/plan.go); covered by
  `TestRunExpectedWrittenWarnings`,
  `TestExpectedWrittenWarningsFollowCarriedResults`,
  `TestExpectedWrittenRejectsUncheckableRequests`, and
  `TestSmokeRunChecksWrittenFilesBeforeTheRealRun` in
  [`conformance/02-lifecycle`](../conformance/02-lifecycle/).
- **RUN-33** Jobs may declare repeatable `expect_written` (warning-only) and
  `require_written` (failure) patterns through `add`, `change`, workflow
  manifests, and the Web change API. One expansion, shared by planning,
  watching, the after-attempt check, collision warnings, and smoke verdicts,
  substitutes exactly the job's `--env` and matrix variables,
  `$ROTARI_ARRAY_TASK_ID` on an array task, and `$ROTARI_JOB_DIR` (the
  attempt's directory); a pattern naming any other variable, such as `$PWD`,
  is refused before the run is accepted. The working directory is joined
  literally, never globbed. When an attempt ends, however it ends, the job's
  wrapper searches each expanded pattern (`written.OutputSearches`, passed
  as the wrapper-only `ROTARI_OUTPUT_SEARCHES`, which the command does not
  see) for regular files newer than the attempt's marker, starting at the
  pattern's literal directory and only as deep as the pattern reaches
  (unbounded below a `**`), and records up to 10,000 per search in the
  attempt's `declared-written.txt`; the attempt is judged from that file, so
  a pattern with no directory needs no `--watch-dir` (MCP `watch_dirs`) and
  the watched-directory listing's 10,000-line cut does not affect it. A
  pattern still unmatched whose search was cut is an uncheckable listing. An
  attempt without that file, from a wrapper that predates it, is judged from
  `written.txt`. `$ROTARI_JOB_DIR` is allowed only at a pattern's start,
  refused elsewhere before the run is accepted. Each pattern's literal
  directory is also added to the job's watched directories (RUN-25), and
  declarations on SSH jobs are refused before run creation. Only the
  jobs a run executes are checked, before and after it is accepted: a queued
  job its selection leaves out never stops it. Each successful
  attempt is checked before the run engine processes it: a required miss or an
  uncheckable listing fails the attempt as `missing_written`, so retries,
  dependency release, filters, and `retry --failed` agree. Warnings and
  required misses persist per attempt and are resolved by the shared
  `jobstatus` chain; carried results are not checked again. `show -j` prints
  a required miss as the job's `Status:` and its `Written files:` from that
  resolved result, for the latest and an older attempt, before and after the
  run's summary. Smoke verdicts
  read the verdict the trial recorded for each attempt, so they check both
  declarations as the real run would; a smoke `expect_written` setting is
  added to each trial job's warning declarations and checked before the trial
  is accepted like run-level `--expect-written`. Covered by
  `TestRequiredWrittenFailureBlocksDependentsAndIsRetryable`,
  `TestDeclaredOutputsAreSearchedByTheirPatterns`,
  `TestRunChecksOutputDeclarationsOfTheJobsItExecutesOnly`,
  `TestOutputPatternVariablesAreRefusedOrExpandedBeforeAcceptance`,
  `TestDeclaredOutputsInAWorkingDirectoryWithGlobCharacters`, and
  `TestSmokeVerdictExpandsOutputPatternVariables` in
  [`conformance/02-lifecycle/declared_outputs_test.go`](../conformance/02-lifecycle/declared_outputs_test.go),
  `TestShowJobStatusFollowsTheResolvedOutcome` in
  [`conformance/03-interfaces/show_summary_failure_test.go`](../conformance/03-interfaces/show_summary_failure_test.go),
  and through MCP by `TestMCPRunWatchDirsReachTheRun`.
- **RUN-46** An attempt that finished after its coordinator stopped, and so
  was never checked by it, is judged when read: if the run recorded no final
  result for it (the run judges before recording one) and its wrapper
  recorded `declared-written.txt`, readers judge it against the
  declarations in the attempt's `command.json` with the same RUN-33 check,
  without writing the verdict. `show` (text and `--json`), `show -j ID --artifacts`, `lineage`,
  the Web run, and retry's carrying all use that verdict through the shared
  `jobstatus` chain, so a job that wrote its required outputs succeeds and a
  job that missed one fails as `missing_written` naming it; after `unlock`,
  `retry` reruns only the latter. An attempt whose declarations cannot be
  read still fails closed as an unverified output. Covered by
  `TestOutputsOfJobsFinishingAfterTheCoordinatorAreJudged` in
  [`conformance/04-coordination/unjudged_outputs_test.go`](../conformance/04-coordination/unjudged_outputs_test.go).
- **RUN-47** When `run` or `retry` builds a snapshot from a saved run of
  the same project, the preview and start warn about executed jobs whose
  resubmit additions (CAN-12) are omitted by default. `--use-resubmit-options`
  instead appends each executed job's saved additions, in order, after its
  normal options. A task never receives a sibling's additions. The preview
  reports them as `resubmit_executor_options` on each affected `execute`
  entry and binds them to its revision. The new run keeps the additions
  separately, without editing either snapshot's definitions or the next
  queue. The flag is refused for a queued, cross-project or smoke run,
  when no executed job has additions, or when a job cannot take them.
  Implemented by `planResubmitOptions` in
  [internal/projectrun/plan.go](../internal/projectrun/plan.go) and `Begin` in
  [internal/projectrun/lifecycle.go](../internal/projectrun/lifecycle.go).
  Covered by `TestResubmitPreviewAndRetryOptions` in
  [conformance/02-lifecycle/resubmit_test.go](../conformance/02-lifecycle/resubmit_test.go)
  and `TestSavedResubmitOptionsStayWithExecutedTasks` in
  [internal/projectrun/plan_test.go](../internal/projectrun/plan_test.go).
- **RUN-48** Restoring a finished or ended run with `change -r RUN` or
  `remove -r RUN` makes each job and array task's origin resolve to the
  result recorded by that run. When cancellation finishes the run (CAN-2),
  jobs that already succeeded keep their successes. A carried result keeps
  its producing attempt from earlier history; a job with no result in the
  selected run does not fall back to an older incoming origin. Active and
  interrupted runs keep their saved origins because their partial results
  may still change. Ordinary edits of an existing queue do not rebase its
  explicit origins. Both `change -r` and `remove -r` use the shared
  `restoreSnapshot` in
  [internal/queueops/change.go](../internal/queueops/change.go) using the
  shared origin rules in [internal/queueedit/copy.go](../internal/queueedit/copy.go)
  and resolved read-side results from [internal/runview/run.go](../internal/runview/run.go).
  Covered by `TestChangeRestoreUsesTheSelectedRunsResults`,
  `TestChangeRestoreKeepsSuccessBeforeRunCancellation`,
  `TestChangeRestoreUsesTheSelectedArrayTaskResults`, and
  `TestRemoveRestoreUsesTheSelectedRunResults` in
  [conformance/02-lifecycle/retry_provenance_test.go](../conformance/02-lifecycle/retry_provenance_test.go)
  and `TestChangeOfExecutorSettingsNamesResubmitForTheActiveRun` in
  [internal/queueops/change_test.go](../internal/queueops/change_test.go).
- **RUN-49** A `run` or `retry` accepted with `--if-revision` records
  that revision and a fingerprint of its request in project lifecycle
  metadata, so one preview starts one run. Repeating the same guarded async
  request returns the original run ID,
  even after it finishes; reusing the revision with different inputs is
  refused. A new preview produces a different revision and may intentionally
  start another run, so this is request replay protection, not a reservation
  against independently planned overlapping work. A start that left the
  queue unchanged, such as a retry of a saved run, would otherwise leave a
  fresh preview of the same plan at the accepted revision, so the preview
  reports the next revision that no start has taken
  (`projectrun.RunRevision.Plan`); a synchronous start with an accepted
  revision, its own or an async one's, is refused. A smoke run never
  changes the queue, and its start is recorded in the smoke project, whose
  accepted revisions the preview passes over too, so a trial after a fix
  outside the queue is a new one; the real run it starts still takes the
  revision that was tried. The `queue_revision` that `check` reports moves on
  in the same way (`projectrun.RunRevision.QueueOnly`), with `-1`, `-2` and
  so on after the queue's revision; it guards only the queue, so a start
  takes it whatever its options, MCP's `rotari_start_run` included. A
  repeated start is answered before its plan is checked, by the client too
  (`projectrun.StartAccepted`), so it returns its run even when that run, or
  the real run of a smoke run, has since changed the queue or the run it was
  planned from. Implemented in
  [`internal/supervisor/start_idempotency.go`](../internal/supervisor/start_idempotency.go)
  and recorded by [`projectrun.Begin`](../internal/projectrun/lifecycle.go).
  Covered by `TestAsyncRetryWithSameRevisionReturnsAcceptedRun`,
  `TestGuardedStartSurvivesLostSchedulerReply` and
  `TestFreshPreviewOfAnAcceptedPlanIsANewRequest`, and
  `TestSynchronousStartAppliesItsPreviewOnce`,
  `TestCheckedQueueRevisionStartsOneRunEach` and
  `TestRepeatedStartIntoAnotherProjectReturnsItsRun` in
  [`conformance/02-lifecycle/concurrent_runs_test.go`](../conformance/02-lifecycle/concurrent_runs_test.go),
  `TestPreviewAfterATrialIsANewRequest` in
  [`conformance/02-lifecycle/smoke_test.go`](../conformance/02-lifecycle/smoke_test.go),
  and `TestMCPStartRunReplaysAcceptedRevision` and
  `TestMCPStartRunTakesTheCheckedQueueRevision` in
  [`conformance/03-interfaces/mcp_test.go`](../conformance/03-interfaces/mcp_test.go).
- **RUN-52** `run` and `retry` previews and starts warn when a job selected
  for execution shares its recorded source run ID and source job ID with
  an unfinished execution in an active run of the same project. Compare
  execution plans, not fingerprints, producing attempts or output paths.
  Count each array task separately. Exclude carried jobs on both sides and
  jobs with final results, but include pending work and automatic retry
  delays. An interrupted run that has not been unlocked counts too, since
  its jobs may still run without a coordinator; there a job also counts
  only if it may have been dispatched, so one with positive evidence that no
  attempt was dispatched (no job directory, or only a cancel marker) is
  excluded. The warning names the run, source run and matching source job
  IDs, and for an interrupted run says it may still be rerunning them and
  points to `rotari continue -r RUN --dry-run`. It neither reserves work
  nor changes selection, plan revision or outcome. Implemented in
  [`projectrun.rerunWarnings`](../internal/projectrun/rerun_warnings.go).
  Covered by `TestConcurrentSavedJobsKeepControlRunScoped` in
  [`conformance/02-lifecycle/concurrent_runs_test.go`](../conformance/02-lifecycle/concurrent_runs_test.go)
  and `TestRetryWarnsAboutAnActiveRerunInCLIAndMCP` and
  `TestRetryWarnsAboutAnInterruptedRerunInCLIAndMCP` in
  [`conformance/03-interfaces/mcp_test.go`](../conformance/03-interfaces/mcp_test.go).
- **RUN-34** Run/retry planning, previews, and starts report non-blocking warnings for
  colliding declared outputs among selected jobs and against recent written
  history. Literal equality, literal/glob matches, and identical globs are
  reported, after the shared RUN-33 expansion (`$ROTARI_JOB_DIR` as the job's
  directory in the run, the working directory joined literally); patterns
  still naming a variable, as before a run exists, and intersections between
  different globs are not compared. Covered by
  `TestDeclaredOutputCollisionsWarnAtAddAndRunPreview` and
  `TestDeclaredOutputsInAWorkingDirectoryWithGlobCharacters` in
  [`conformance/02-lifecycle/declared_outputs_test.go`](../conformance/02-lifecycle/declared_outputs_test.go).
- **RUN-42** A job may list paths, through repeatable `add --require-readable
  PATH`, workflow manifests' `require_readable`, Python `add()`, MCP `add`,
  and the Web change API (WEB-87), that must be readable on the node before
  its command starts. Paths are literal: `~` and `$VAR` are not expanded, a
  relative path is relative to the job's working directory, and an empty
  path or one with a NUL or newline is refused before the queue changes
  (`model.ValidateRequireReadable`). `change --require-readable` replaces the
  list and `change --clear-require-readable` clears it; both together are
  refused. Export and import keep the list, `show` (text and `--json`)
  gives it, and it is not part of the fingerprint. Every executor's wrapper
  (local, the schedulers' plain and array-task wrappers, and SSH's remote
  script) checks each path on the node after the attempt has recorded its
  host and start time, after its cancellation and timeout handling is set
  up, and after changing to the working directory (RUN-43): a path passes
  when `test -r` holds and, for a directory, `test -x` too. On the first
  failure the command never runs; the attempt ends with exit code 1, its
  stderr log ends with `rotari: required path is not readable on HOST:
  PATH`, and its result's error is `required path not readable on HOST:
  PATH`, from the wrapper's `status.json` for the local and scheduler
  executors and, for SSH, from that last stderr line when the remote exit
  status is 1. Paths are shell-quoted in the wrapper and JSON-escaped in the
  recorded error. The prefixes are `model.UnreadablePathLogPrefix` and
  `model.UnreadablePathErrorPrefix`, shared by the wrappers and the
  classification (RES-40). Implemented by `prestartShell` in
  [internal/executor/wrapper.go](../internal/executor/wrapper.go), the array
  wrapper in
  [internal/executor/scheduler_shared.go](../internal/executor/scheduler_shared.go),
  `sshPrestartError` in [internal/executor/ssh.go](../internal/executor/ssh.go),
  and [internal/executor/local.go](../internal/executor/local.go). Covered
  by `TestRequiredReadablePathsAreCheckedOnTheNodeBeforeTheCommand`,
  `TestRequiredReadablePathsAreEditedAndKept`, and
  `TestRequiredReadablePathsAreCheckedOnSlurmNodes` in
  [`conformance/02-lifecycle/require_readable_test.go`](../conformance/02-lifecycle/require_readable_test.go),
  and by the unit tests in
  [internal/executor/require_readable_test.go](../internal/executor/require_readable_test.go).
- **RUN-43** Every job's wrapper changes to the job's working directory on
  the node after the attempt has recorded its host and start time, not
  before, so a directory the node cannot enter fails the attempt with its
  host recorded instead of leaving it without a status: the command never
  runs, the attempt ends with exit code 1, its stderr log ends with
  `rotari: working directory is not accessible on HOST: DIR`, and its
  result's error is `working directory not accessible on HOST: DIR`
  (`model.InaccessibleWorkdirErrorPrefix`), classified as RES-40 says. This
  holds for the local, scheduler (plain and array-task), and SSH executors
  as RUN-42 describes. The job directory under the basedir, which holds the
  status file, must still be reachable from the node. Covered by
  `TestInaccessibleWorkingDirectoryIsRecordedWithItsHost` and
  `TestRequiredReadablePathsAreCheckedOnSlurmNodes` in
  [`conformance/02-lifecycle/require_readable_test.go`](../conformance/02-lifecycle/require_readable_test.go).
- **RUN-54** A job may require, through `add --require-gpus N` and
  repeatable `add --require-free DIR=SIZE`, workflow manifests'
  `require_gpus` and `require_free`, executor profiles' `require-gpus` and
  `require-free`, Python `add()`, MCP `add` and `change`, and the Web change API
  (WEB-94), that `rotari probe` (CLI-60) find at least N usable GPUs and
  each DIR writable with SIZE free on the node before its command starts.
  N is 0 to 100000; each entry names its DIR once and is otherwise refused
  as `probe` refuses it (`model.ValidateProbeRequirements`), before the
  queue changes. DIR is literal and relative to the working directory. A
  profile's count is replaced by `--require-gpus`, and each
  `--require-free` entry replaces the profile's entry for the same DIR;
  `change --profile` applies a profile's requirements the same way.
  `change --require-gpus` and `--require-free` replace the count and the
  list, `--clear-require-gpus` and `--clear-require-free` clear them, and a
  value with its clear is refused. Export and import keep them, `show`
  (text and `--json`) gives them, `copy` keeps them, and they are not part
  of the fingerprint. Every executor's wrapper (local, the schedulers' plain
  and array-task wrappers, and SSH's remote script) runs `rotari probe` with
  them after the checks of RUN-42 and RUN-43, in the job's environment
  (as `--env-mode` gives it to the command), by the absolute path of the
  coordinator's own binary, never one found on `PATH`; a job without them
  needs no rotari binary on the node. For `--require-gpus`, the wrapper also
  passes `--allocated-gpus N`, the GPU count it detected in its own full
  environment (RES-36: Slurm, `PBS_GPUFILE`, or `CUDA_VISIBLE_DEVICES`,
  never `--assume-gpus`), which `--env-mode NONE` hides from the probe. The probe saves its report in the
  attempt (CLI-61) and its stderr goes to the job's. Any exit other than 0
  ends the attempt with exit code 1 without running the command: its
  stderr log ends with `rotari: requirement not met on HOST: DETAIL`, and
  its error is `requirement not met on HOST: DETAIL`, DETAIL being the
  first requirement the probe found not met, `cannot run PATH to check the
  requirements` when the binary cannot be run there, or `rotari probe could
  not check the requirements (exit N)`. SSH reads the error from that last
  stderr line, as RUN-42 does. A smoke trial checks the requirements
  unchanged. The prefixes are `model.UnmetRequirementLogPrefix` and
  `model.UnmetRequirementErrorPrefix`, shared by the wrappers and the
  classification (RES-41). Implemented by `JobPrestart` and
  `prestartShell` in
  [internal/executor/wrapper.go](../internal/executor/wrapper.go), with
  [internal/model/probe_requirements.go](../internal/model/probe_requirements.go)
  and [internal/executorprofile/profile.go](../internal/executorprofile/profile.go).
  Covered by `TestJobRequirementsAreCheckedByProbeBeforeTheCommand` and
  `TestJobRequirementsAreEditedKeptAndTakenFromProfiles` in
  [`conformance/02-lifecycle/require_probe_test.go`](../conformance/02-lifecycle/require_probe_test.go),
  and by the unit tests in
  [internal/executor/probe_prestart_test.go](../internal/executor/probe_prestart_test.go).
- **RUN-55** `add --pending-limit DURATION` (1m to 720h) gives a job a
  pending limit, recorded in the queue and the job spec as `pending_limit`
  and part of the job's definition as `timeout` is; `change
  --pending-limit` replaces it and `--clear-pending-limit` removes it, and
  `show` of the job prints it. Only a job whose own executor (from `-e`,
  a profile, or the configured executor) is slurm, pbs, lsf, sge, or condor takes
  it: queue validation refuses it otherwise, so `add` refuses it for a job
  with `local`, `ssh`, or no executor of its own, and `change` refuses to
  give such a job another executor.
  The submission records it beside `submitted_at` in the attempt's
  `job.json`. While the runner waits for the job, once the scheduler has
  reported it only as queued (pending, held, or waiting), its wrapper has
  written no status, and `submitted_at` plus the limit has passed, the
  runner cancels it with `scancel`, `qdel`, `bkill`, or `condor_rm` and records a
  `pending-limit` event; a cancel that fails is tried again at the next
  poll. The job's result, unless it started on a host, fails with exit 1
  and "the scheduler did not start the job within its pending limit of
  D; rotari cancelled it", so `--failed` selects it and no host is
  charged. A runner that reattaches counts from the recorded
  `submitted_at`; time waiting in rotari does not count. Implemented by
  `waitForSchedulerResult` and `pendingLimitOf` in
  [internal/executor/scheduler_shared.go](../internal/executor/scheduler_shared.go),
  `ValidateQueue` in
  [internal/projectrun/validate.go](../internal/projectrun/validate.go),
  and `model.ParsePendingLimit`. Covered by
  `TestPendingLimitCancelsAJobStillQueued` and
  `TestPendingLimitNeedsASchedulerAndCanBeChanged` in
  [`conformance/02-lifecycle/pending_limit_test.go`](../conformance/02-lifecycle/pending_limit_test.go),
  by `TestCondorPendingLimitRemovesAnIdleJob` in
  [condor_test.go](../conformance/02-lifecycle/condor_test.go),
  and by `TestWaitForSchedulerResultCancelsAJobPastItsPendingLimit`.
- **RUN-56** Usage budgets (RES-43) bound the GPU-hours, CPU core-hours,
  wall hours, and attempts of the runs their level counts, in all since
  `since`, in a rolling window, or for each value of a tag. Attempts are
  measured as `usage` measures them (CLI-38), running ones up to now; a
  window takes the part of an attempt's time inside it; carried results add
  nothing; an attempt submitted and not ended counts as an attempt. Just
  before each attempt is submitted, on every path (local, one by one, or a
  native array, whose refused tasks are left out, the others going one by one
  where the scheduler takes no array with gaps), the coordinator checks
  every budget that applies. One that is used up, or whose use cannot be told
  (an attempt without the count it needs, one that cannot be measured, a run
  or budget file that cannot be read), refuses it: the attempt fails with
  exit 1 and `not started: budget: ` and the budget, its use, and its file,
  as failure kind and cause `budget`, without a retry, and its dependents
  are blocked. Running jobs go on. The levels above the run are read again
  during the run, every few seconds or less often when reading takes long.
  An attempt submitted that the scheduler still holds once an hours budget
  refuses it is cancelled by the wait that RUN-55's pending limit uses, only
  while the scheduler reports it queued and its wrapper has written no
  status, and fails with the same error on no host; a budget file that
  cannot be read does not cancel anything. An `attempts` budget is exact
  between runs: the check and an entry in `budget/attempts.jsonl` of the
  level's state directory are made under that directory's `flock`, widest
  level first, after the lock self-test of RUN-38. `run`, `retry`, and their
  previews are refused when no job to execute could start, and warn when
  some could not. Implemented by [internal/budget](../internal/budget/),
  [internal/projectrun/budget.go](../internal/projectrun/budget.go),
  `Dispatcher.refusedStart` in [internal/run/dispatch.go](../internal/run/dispatch.go),
  and `RequestUnstartedStop` in
  [internal/executor/scheduler_shared.go](../internal/executor/scheduler_shared.go);
  covered by the `TestBudget*` tests and `TestAttemptsBudgetIsSharedExactly`
  in [conformance/02-lifecycle/budget_test.go](../conformance/02-lifecycle/budget_test.go),
  `TestProbeHostsUnderAUsageBudget`, and the unit test
  `TestDispatcherLeavesRefusedTasksOutOfAnArray`.
- **RUN-57** Deleting runs, one, all, or with their project, does not give
  back what they used: while a budget above the run level counts the project,
  `delete` first appends each submitted attempt's times, counts, and tags to
  `<basedir>/budget/deleted.jsonl`, and fails, deleting nothing, when it
  cannot. A run still there after a deletion that failed counts once. A run whose use cannot be read is kept as unknown as of its
  deletion. Implemented by `KeepDeleted` in
  [internal/budget/record.go](../internal/budget/record.go); covered by
  `TestBudgetStopsNewStarts` and, for a failed deletion, by the unit test
  `TestDeletedAttemptsCountOnce`.
- **RUN-58** HTCondor starts a job's command at most once per attempt, though
  it would by itself start an evicted or released job again from the
  beginning. The submit description keeps a job that has started from being
  matched again (`requirements`) and has HTCondor remove it once it is idle
  or held (`periodic_remove`), which also holds with no coordinator; the
  wrapper claims its start by creating a directory and, started again, does
  not run the command. The runner removes such a job and fails the attempt
  with exit 1 and "HTCondor evicted the job after it started" or "HTCondor
  held the job after it started", whichever of the two removed it, so that only rotari's own `--retry` runs
  the command again, as a new attempt. The attempt fails only once HTCondor
  has accepted the removal. A job held before it started waits when the
  user held it (`condor_hold`, `hold = true`), and otherwise is removed and
  fails with "HTCondor could not start the job and held it" and the reason.
  Executor options are submit commands, `KEY=VALUE`; one that is not, and
  one that rotari sets or that would break this rule (`max_retries`,
  `on_exit_remove`, `periodic_release`, file transfer, and the like), stops
  the run before anything is submitted. Queries, removal, suspension, and
  resumption name the schedd recorded in the attempt's `job.json`, except that this
  host's own schedd, when named by a hostname without a domain, which
  HTCondor's `-name` refuses, is asked as the default one, and an ad
  counts only when it carries the attempt's ID.
  Implemented in [internal/executor/condor.go](../internal/executor/condor.go),
  `condorWrapperScript` in
  [internal/executor/wrapper.go](../internal/executor/wrapper.go), and
  `ValidateQueue` in
  [internal/projectrun/validate.go](../internal/projectrun/validate.go).
  Covered by `TestCondorAttemptRunsOnce`,
  `TestCondorRefusesOptionsItCannotHonor`, and
  `TestCondorCancelRemovesAQueuedJob` in
  [conformance/02-lifecycle/condor_test.go](../conformance/02-lifecycle/condor_test.go),
  by [unit tests](../internal/executor/condor_test.go), and against HTCondor
  by `TestSchedulerContainerCondorRunsAnAttemptOnce`.
- **RUN-35** A run that fails after the supervisor accepted it, before it
  could run its jobs or record their results, is finished, not left looking
  unfinished: `summary.json` records exit code 1, status `failed`, the
  error as the run-level `error` field (one line, control characters
  removed, bounded), and the results the run had (carried ones before
  dispatch, every job's after it). Each job it was to execute and never
  started gets a final result marked `not_started` with that cause in its
  job directory; the shared jobstatus chain reads such a job as `not
  started` and unfinished, never as finished, so `--unfinished` reruns
  select it (RUN-12) and machine `state` reports it `failed` with the cause
  as its message. `Runner.Run` returns the failure; the supervisor answers a
  synchronous request with it and journals it in `progress.jsonl` as an
  `error`-level event before finishing the run, so `run` and `wait` print
  it. `show`, `status`, `lineage`, `run`/`wait`/`show`/`status --json`, MCP
  `rotari_run_summary` and `rotari_wait_run`, the Web API and run page, and
  `bug-report` read the error through `runview.RunError`. A smoke run whose
  execution failed is not judged: its trial fails and `--then-run` starts
  nothing. A failure to write the summary itself leaves the run without one,
  for `unlock` to repair. Implemented by `Runner.Execute` /
  `recordFailure` in
  [internal/projectrun/execute.go](../internal/projectrun/execute.go),
  `Runner.Run` in
  [internal/projectrun/lifecycle.go](../internal/projectrun/lifecycle.go),
  and `jobstatus.ResolveJob` in
  [internal/jobstatus/job.go](../internal/jobstatus/job.go); covered by
  `TestRunRecordsAFailureAfterAcceptance` in
  [internal/projectrun/failure_test.go](../internal/projectrun/failure_test.go),
  `TestRunFailureAfterAcceptanceIsJournaledAndReturned` and
  `TestSmokeTrialWhoseRunFailedIsNotJudged` in
  [internal/supervisor](../internal/supervisor/), and through the binary by
  `TestAcceptedRunFailureIsRecorded` in
  [conformance/03-interfaces/run_failure_test.go](../conformance/03-interfaces/run_failure_test.go),
  which runs a binary built with the `rotari_fault_injection` tag
  (`ROTARI_FAULT_EXECUTE`), since planning refuses every known input that
  would reach this point.
- **RUN-36** A run's own warnings, such as a final result, output verdict,
  or resubmit request its supervisor failed to record, a job it failed to
  cancel, a notification it could not deliver, an attempt that started
  from code other than the run recorded (RUN-15), or its executors' warnings
  (a scheduler submission retried after a transient failure, a local job
  whose identity could not be recorded; `executor.WarningConfigurer`, given
  each run's warning function in place of the process's log), are journaled in the run's
  `progress.jsonl` as events with level `warning`, one per warning, with
  control characters other than newlines and tabs removed and the text cut
  at 4096 bytes. A synchronous run prints them as they come, also with
  `--quiet`; the `run` and `wait` completion counts them; `show` lists the
  last 20; the JSON results give `run_warnings` (`count`, `recent`),
  `rotari_run_summary` and the Web run detail give `warnings`, and
  `bug-report` counts them. Other writers append with
  `state.AppendRunWarning`, which never creates a journal the supervisor did
  not start. `server.log` gets one count line per run with warnings, or the
  warnings themselves when the run has no journal. Implemented by
  `progressStream` in
  [internal/supervisor/run.go](../internal/supervisor/run.go) and
  [internal/state/run_warnings.go](../internal/state/run_warnings.go);
  covered by `TestRunWarningsAreJournaledAndCounted`,
  `TestRunWarningsGoToServerLogWithoutAJournal`, and
  `TestSupervisorPanicIsLoggedWithItsRun` in
  [internal/supervisor](../internal/supervisor/), and through the binary by
  `TestRunWarningsReachEveryInterface` in
  [conformance/03-interfaces/run_warnings_test.go](../conformance/03-interfaces/run_warnings_test.go)
  and `TestSchedulerSubmissionRetryIsARunWarning`,
  with a binary built with the `rotari_fault_injection` tag
  (`ROTARI_FAULT_WARNING`).
- **RUN-53** From the moment a supervisor accepts a run (a new run once
  `Begin` records it, or a continued run), its standard output and standard
  error go to the run's `coordinator.log` instead of the null device, so its
  job lines, what it prints, and the Go runtime's report if it crashes stay
  with the run. Each coordinator appends a section headed `=== rotari
  coordinator started TIME: PID N on HOST, VERSION ===`; the file has the
  state file mode and is never truncated. Before acceptance, output is still
  discarded and a failed start goes to `server.log`. A log that cannot be
  opened, or a job whose ID is `coordinator.log`, leaves the output discarded
  and is reported in `server.log`; the run goes on. For an interrupted run
  with no recorded stop (DUR-13), the first line of the last crash report in
  the latest section (`panic: `, `fatal error: `, or a fatal signal such as
  `SIGABRT: `, with a `[signal ...]` line that follows it), control
  characters removed and cut at 1024 bytes, is the interruption's `crash`
  and is added to its `message`; only the last 4 MiB of the log are read.
  A crash report is shaped as the Go runtime writes one: after the headline,
  its indented continuation lines, the `[signal ...]` line, and a fatal
  signal's `PC=` line, the log ends (`GOTRACEBACK=none`) or a blank line and
  a goroutine header or `runtime stack:` follow. A line of a job's command
  in a job line, which is not quoted, is therefore not taken for a crash
  unless a whole report follows it.
  The synchronous `run` and `wait` ending name it too, and `bug-report`
  includes the log's end and names the crash. A log that cannot be read is
  said in the message without its path. Implemented by `captureOutput` in
  [internal/supervisor/run.go](../internal/supervisor/run.go),
  `captureCoordinatorOutput` in [cmd/rotari/server.go](../cmd/rotari/server.go),
  [internal/state/coordinator_log.go](../internal/state/coordinator_log.go),
  and [internal/runview/interruption.go](../internal/runview/interruption.go);
  covered by the tests in
  [internal/state/coordinator_log_test.go](../internal/state/coordinator_log_test.go)
  and `TestRunCapturesOutputOnceAccepted` in
  [internal/supervisor](../internal/supervisor/), and through the binary by
  `TestCoordinatorKilledAfterAScriptShapedLikeACrash` and `TestCoordinatorCrashIsKeptWithTheRun` in
  [conformance/03-interfaces/coordinator_crash_test.go](../conformance/03-interfaces/coordinator_crash_test.go),
  with a binary built with the `rotari_fault_injection` tag
  (`ROTARI_FAULT_CRASH`).
- **RUN-16** A run can carry notes: why it was made, and what its results
  showed. `run --note TEXT` and `retry --note TEXT` (and the MCP
  `rotari_start_run` `note`) record the run's first note when it starts; a
  dry run shows the note and records nothing. `rotari notes add --page RUN_ID
  TEXT` adds a note to a run, and `--page ATTEMPT_ID` to one job attempt of it,
  while the run is active or after it finished; the same command, the Web UI,
  Python, and both MCP profiles (MCP-18, MCP-22) change and remove notes and
  put them on every other page too (WEB-114). Notes are kept in the run's
  `notes.jsonl`, the one run file that changes after a run finishes, and only
  by appending: an update or a removal is a further line, so what a note said
  before stays readable, and a removed note does not come back. A line written
  before notes had an ID gets one from its line number and content. A note
  never changes a result, so `notes` takes neither
  `--dry-run` nor `--if-revision` (CLI-7). A note is trimmed and must have 1
  to 4000 characters, unless it holds a document, a link (WEB-115), or an app (WEB-116). `show` for a run lists every note, naming a job note's
  job; `show -j` lists that job's notes; `lineage RUN` and `lineage RUN_A
  RUN_B` list each run's notes; the `lineage` run history shows each run's
  first run note and, in its `CODE` column, whether the code changed since
  the run before (RUN-15). `lineage --json`, the Web API run, and the MCP run
  summary and comparison carry the notes; MCP redacts paths in them. The Web
  API also gives each job its own notes, which the run page shows behind a
  job's `Notes` button beside `Output` and `Artifacts`, disabled for a job
  without notes; the run's own notes appear, rendered as Markdown, in the
  run report behind the run page's `Report` button, and job notes are rendered
  as Markdown in their modal. The Web renderer escapes raw HTML and permits
  only HTTP(S) links. Implemented in
  [`internal/notes`](../internal/notes/notes.go), with the file in
  [`internal/state/notes.go`](../internal/state/notes.go) and the record in
  [`internal/model/note.go`](../internal/model/note.go). Covered by
  [`conformance/02-lifecycle/notes_test.go`](../conformance/02-lifecycle/notes_test.go)
  and `TestMCPCLINotesOnARunAnAttemptAndAPage`.
- **RUN-17** A run records how it was started, as `started_by` in its
  `context.json`: the interface its request came through (`cli` for `run` and
  `retry`, `mcp` for `rotari_start_run`), always, and an actor label only
  when the starter gave one. The CLI takes `--actor LABEL`, else
  `ROTARI_ACTOR`; `rotari mcp` takes its own `ROTARI_ACTOR`. rotari never
  detects an agent, and a run without an actor is unlabelled. A label is
  trimmed, at most 64 characters, and without control characters
  (`model.NormalizeActor`); an invalid one is rejected before the run starts.
  `show` for a run and `lineage RUN` print `Started by:`, and `runs --json`,
  `lineage --json`, the MCP run summary, the Web API run, and
  `/api/activity` carry `started_by`; the Activity page marks labelled runs
  and narrows to one actor or to unlabelled runs. Runs from before the record
  have none. Covered by
  [`conformance/03-interfaces/started_by_test.go`](../conformance/03-interfaces/started_by_test.go).
- **RUN-18** `copy --to-project NAME` and the Web API `/api/copy`
  `to_project` copy jobs from a settled run of the source project into the
  queue of another project in the same basedir, creating it when absent
  (named as `add` names a new project; a dry run creates nothing). The
  source project may be running. Selection, the omitted-prerequisite check,
  and `--append`/`--overwrite` work as for a copy within one project, against
  the destination queue. Origins resolve only within a project's own runs,
  so a job copied into another project gets no `Origin` or `TaskOrigins` and
  is marked unfinished: `run` and `retry` in the destination execute it,
  whether or not the destination has a previous run, and never carry a
  result to it from an earlier run of the destination under the same job ID.
  A result selection in a project without a previous run plans from the
  queue. The decision is `queueedit.Run.Foreign` in
  [internal/queueedit/copy.go](../internal/queueedit/copy.go), set by
  `queueops.Editor.CopyTo` in [internal/queueops/copy.go](../internal/queueops/copy.go).
  Covered by `TestCopyFromAnotherProjectMarksJobsUnfinished`,
  `TestCopyToAnotherProject`, and through the binary and the Web API by
  `TestCopyIntoAnotherProject` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go).
- **RUN-19** `run --to-project NAME` and `retry --to-project NAME` start a
  run in another project of the basedir, creating it when absent (with
  `--async` too), from a
  settled run of the source project: `--run-id`, else its latest run, never
  its queue. The source project may be running; the destination must be
  idle (SAFE-2). The selection (result filters, `--job-id`, `--stage`,
  `--matrix`, `--filter-*`) is applied to the source run's results when the
  snapshot is built, `--partial-array` narrowing an array to its selected
  tasks, and the selected jobs are copied as RUN-18 copies them. The run
  executes every copied job and carries nothing; jobs that depend on them
  run only when selected themselves. Neither project's queue changes
  (RUN-13). `--filter-changed`, `--filter-new`, and `--match-by` compare
  with the destination's own runs and are rejected. A rejected start leaves
  no destination behind, and `--dry-run` creates none. Implemented by
  `projectrun.Runner.foreignSnapshot` in
  [internal/projectrun/plan.go](../internal/projectrun/plan.go), which
  returns the request the run executes with as `PlannedRun.Request`, and
  `queueedit.CopyRequest.PartialArray`. Covered by
  `TestCopyPartialArrayNarrowsToSelectedTasks`,
  `TestPlanRunFromAnotherProjectAppliesTheSelectionToTheSource`, and
  through the binary by `TestRetryInAnotherProject` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go).
- **RUN-20** `add --array-concurrency N` (manifest `array_concurrency`,
  `change --array-concurrency` / `--clear-array-concurrency`) limits how many
  tasks of one array run at once, on every executor, apart from the run's
  `--local-concurrency` and `--<executor>-concurrency`, which still do not
  count native scheduler arrays. It requires an array and a positive N. When
  the executor can limit a native array (`executor.ArrayThrottler`: Slurm
  `--array=...%N`, LSF `NAME[...]%N`), the tasks go to the scheduler as one
  array with the limit; otherwise (local, SSH, SGE, HTCondor, PBS) they are submitted
  one by one and the dispatcher's per-array gate holds each until the array
  has room, without holding back other jobs. Tasks submitted on their own
  while tasks of the same array are counted, such as retries, also go
  through the gate, which counts a native task once its wrapper has written a
  status; such a task can start just before the scheduler starts another
  native task, so with retries the count may briefly exceed N. Implemented by
  `lane.next` and `canSubmitArray` in
  [internal/run/dispatch.go](../internal/run/dispatch.go); covered by
  `TestArrayConcurrencyLimitsTasksSubmittedOneByOne`,
  `TestArrayConcurrencyCountsStartedNativeTasksForRetries` in
  [internal/run/array_concurrency_test.go](../internal/run/array_concurrency_test.go),
  the executor argument tests, and through the binary by
  `TestArrayConcurrencyLimitsRunningTasks` in
  [conformance/02-lifecycle/array_concurrency_test.go](../conformance/02-lifecycle/array_concurrency_test.go).

- **RUN-21** `--retry-on CONDITION` and `--no-retry-on CONDITION` (on
  `add`, `change`, `run`, and `retry`; manifests `retry_on` and
  `no_retry_on`; `change --clear-retry-on`) gate a failed job's retries
  while its retry limit allows another attempt. A condition is
  `exit:N[,N...]`, `kind:KIND`, or `cause:NAME`, checked as
  `--filter-exit-code`, `--filter-failure-kind`, and
  `--filter-failure-cause` check theirs and matched by the same code
  (`jobfilter.RetryRule`, built on the filter's result matching), so a
  retry and a selection cannot disagree about a failure; an invalid
  condition is an error at `add`, `change`, import, and run start. A
  failure matching a `--no-retry-on` condition is not retried; with
  `--retry-on` conditions, only a failure matching one of them is. A job
  with conditions of its own uses only those; otherwise the run's apply.
  Kind and cause conditions read the failure's diagnosis, so a failure is
  diagnosed before the decision, and that diagnosis is the one its final
  result keeps. When the log could not be read, a kind or cause condition
  the recorded facts do not match is undecided: it neither stops nor
  allows a retry; a retry that no condition then allows says so in
  `retry_skipped`, and a retry that proceeds is noted in the run log. A
  stopped failure is final at once: its result carries `retry_skipped`
  (such as `no-retry-on exit:3`), shown by `show JOB` as `Retry skipped:`,
  in `show --json`, `summary.json`, and `/api/run`, and on the Web run
  page; `--depends-on-finished` dependents start, `--depends-on`
  dependents are blocked, and `wait --until-failure` returns. Explicit
  cancellations stay unretried (CAN-4), without `retry_skipped`.
  Implemented by [retry_rule.go](../internal/jobfilter/retry_rule.go) and
  `Runner.decideRetry` in
  [execute.go](../internal/projectrun/execute.go); covered by
  [retry_rule_test.go](../internal/jobfilter/retry_rule_test.go),
  `TestShouldRetryKeepsTheResultItDecidedOn` in
  [lifecycle_test.go](../internal/run/lifecycle_test.go), and through the
  binary by `TestRetryConditionsGateRetries` in
  [conformance/02-lifecycle/retry_conditions_test.go](../conformance/02-lifecycle/retry_conditions_test.go).

- A queue, a run's command snapshot, and an exported workflow hold the command
  layer only: each job's command, its own `--env` and `--working-directory`,
  and its scheduling fields. The working directory and environment a run uses
  otherwise come from its declaration and caller at run time and are not part of the
  workflow, so the same queue or workflow can be run again from another
  directory or shell. The caller's working directory is recorded in
  `context.json`, along with environment mode, source, declaration path
  and names, never inherited values.
- The caller context is captured per run, not taken from a reusable supervisor:
  `run` starts a supervisor child (`startSupervisorProcess` in
  [cmd/rotari/server.go](../cmd/rotari/server.go) and `server.Start` in
  [internal/server/client.go](../internal/server/client.go)). The existing
  `TestRunUsesCallersDirectoryAndEnvironment` in
  [conformance/02-lifecycle/lifecycle_test.go](../conformance/02-lifecycle/lifecycle_test.go)
  checks local execution. `TestDeclaredEnvironmentOnSchedulers` runs Slurm,
  PBS, LSF, SGE and HTCondor wrappers under fake schedulers; `TestSSHExecutorRunsRemoteCommandAndRecordsResult`
  checks explicit variables on fake SSH. RUN-3 remains partial until executor-specific
  tests cover the common directory and explicit `--env` guarantees, including
  failure on an unavailable remote directory.

- Queue-editing commands mutate `queue.json`. Starting a run assigns a new ID,
  snapshots the queue, the config actually loaded for the run, and any active
  notification config, records context, and marks
  it active. Completion writes results and summary, updates metadata, clears the
  consumed queue, and removes the active lock. Completed run snapshots, results,
  logs, and config copies remain immutable until the run is explicitly deleted.
- The supervisor resolves the reference run and checks selection planning under
  the project state lock before `Begin` creates a run, for both synchronous and
  asynchronous starts. A planning error leaves the queue and metadata unchanged,
  with no new run or lock. `Begin` keeps the accepted plan (the queue with
  fingerprint matches applied, the jobs to execute, and the carried results)
  in the run's `accepted_plan.json`, and execution runs it without planning
  again, so a source that becomes unreadable after acceptance changes
  nothing and no check made before acceptance is repeated with other
  inputs. A run without an accepted plan (started by an older rotari, which
  only happens to a run interrupted across an upgrade; or recorded without
  one) is refused at execution and finishes failed (RUN-35); its jobs rerun
  with `retry --unfinished`. A run's context that cannot be read also fails
  execution instead of running its jobs from no directory. See
  [run preparation](../internal/supervisor/run.go),
  [execution](../internal/projectrun/execute.go) and
  [accepted plan](../internal/projectrun/accepted.go),
  [preflight tests](../internal/supervisor/supervisor_test.go), and
  `TestExecuteRunsThePlanAcceptedBeforeItsSourceDisappeared` in
  [lifecycle tests](../internal/projectrun/lifecycle_test.go).
- Retries and filtered runs always create new history and never modify their
  source run. `--retry N` retries a failed job up to N additional times within
  the same run. A job's own `Retry` (`add --retry`, manifest `retry`) replaces
  that limit for the job (`JobSpec.RetryLimit`). A failed job with retries
  left is started again as soon as its result arrives, or after
  `JobSpec.RetryDelayFor` when it has `retry_delay` (multiplied by
  `retry_backoff` per further retry and capped by `retry_max_delay`); other
  jobs never hold it back. Attempt numbers count per job. A failed job is one
  whose result has a non-zero exit code and is not explicitly cancelled.
  Covered by `TestPerJobRetryOverridesRunRetry`,
  `TestExecuteJobsSpacesRetriesWithBackoff`, and
  `TestExecuteMixedRunHonorsPerJobRetry`.
- An explicit cancellation is terminal for the current run. A job marked
  cancelled, or whose recorded execution state is `cancelled`, is not
  automatically retried by that run's `--retry` loop, even if its exit code is
  non-zero.
- A later explicit `rotari retry` may select a cancelled job through the normal
  `failed`/`unfinished` result filters. This is a new run, so it is a new user
  decision to execute the job again.
- `retry` is `run` with `--failed --unfinished` as its default selection,
  used only when neither a result filter nor a job selector is given; with
  `--job-id` it runs those jobs, like `run`. It is not an alias of
  `run --failed --unfinished`, which would reject `--job-id` (see "Selector
  combinations" in [06-selectors.md](06-selectors.md)). It does not have a
  separate `ROTARI_RETRY_*` environment-variable namespace. It shares the
  corresponding `ROTARI_RUN_*` defaults, including `ROTARI_RUN_RETRY`,
  `ROTARI_RUN_ASYNC`, and `ROTARI_RUN_QUIET`.
- A queued job that `change` edits keeps its recorded result, whether the
  edit is its command, environment, working directory, or a scheduling field
  such as the timeout. Only a status mark (`change --status`) replaces it:
  `unfinished` discards the result, so a rerun treats the job as unfinished,
  never matches it by `--failed` or `--success`, and never carries that
  result. Implemented by `applyMutation` in
  [internal/queueops/change.go](../internal/queueops/change.go) and
  `jobResult` in [internal/run/rerun.go](../internal/run/rerun.go); covered
  by the "changed" rows of `TestSelectorTable` in
  [conformance/06-selectors/selector_test.go](../conformance/06-selectors/selector_test.go) and
  `TestPlanRerunMarkedStatuses`.
- In a filtered run, selected jobs execute. Completed jobs outside the
  selection carry forward their result and an origin pointing to the original
  attempt's stdout and stderr; jobs without a completed result remain unfinished.
  Carry-forward writes reused results only to the destination run and records
  the source run and job so both streams remain traceable.
- `copy` without a selection restores every command from the current project's
  latest run. Result filters belong on the following `run`, allowing the full
  restored queue to be inspected or edited before execution. A filtered `run`
  selects work from each queued command's origin result and carries forward
  completed non-matching results. If the queue is empty, `run --failed` and
  other result-filtered runs build their snapshot directly from the selected
  `--run-id`, or the project's latest run when it is omitted, without writing
  the next queue. Copy-side result filters remain
  available for intentionally restoring only a subset.
- Dependencies use unique job names within a queue. Unknown names, duplicates,
  and cycles are rejected before execution. `add` also rejects a duplicate job
  name immediately, without writing the queue, so that mistake is never deferred
  to execution time. A `--depends-on` name may still refer to a job added later
  in the same queue, so unknown-name and cycle checks remain deferred to the
  execution boundary.
- A queued command may belong to a named stage. A dependency name that matches
  a stage expands to every job in that stage before dependency validation and
  execution. Stage members run concurrently; all must succeed before a
  dependent job is ready. Stage names and explicit job names share a namespace
  and therefore cannot collide. Commands without an explicit job name receive
  a runtime-only name derived from their job ID when they are stage members.
  See [stage expansion](../internal/model/model.go), [queue dependency
  validation](../internal/model/dependencies.go), [stage barrier test](../cmd/rotari/mixed_run_test.go),
  and [copy preservation test](../internal/queueops/copy_test.go).
- An array queue command has an inclusive `first-last` range or an explicit
  comma-separated task list. Runtime expansion creates one `JobSpec` and
  persisted job directory per selected task. Local executors run those tasks as
  independent processes. Slurm, PBS, and LSF may submit a complete contiguous
  range as one native array; SGE and HTCondor use independent jobs. Sparse selections fall
  back to independent submissions so scheduler support for sparse native
  arrays is not required. See the [SGE executor](../internal/executor/sge.go)
  and its [tests](../internal/executor/sge_test.go).
- A matrix `add` expands its repeated `KEY=VALUE[,VALUE...]` dimensions before
  persistence. Every Cartesian-product combination is stored as an independent
  queue command with its own generated job ID, a derived job name when the
  base command has one, and ordinary `KEY=VALUE` environment entries.
  Matrix and array expansion can be combined; the array is applied to each
  matrix combination. Expanded commands also store matrix group provenance so
  queue and run export can reconstruct the compact declaration. Workflow
  manifests may add `matrix_exclude` partial assignments, and `add` may take
  repeatable `--matrix-exclude KEY=VALUE[,KEY=VALUE...]` rules; a generated
  combination is omitted when it matches every assignment in any rule. The
  normalized rules are part of matrix provenance, and queue/run export retains
  them. Group validation and manifest reconciliation use the effective
  combinations after exclusion, not the full Cartesian product. Partial
  `copy` or `remove`, and a `change` that leaves the group's members
  inconsistent with it, clear provenance for the affected group rather
  than presenting an incomplete group as the original matrix. A `change
  --matrix`, `--stage`, or `--all` that changes every member the same way
  keeps it ([bulk change tests](../cmd/rotari/change_test.go)). A dependency on
  the group's base name resolves to every member only while provenance exists,
  so clearing it rewrites such dependencies to the member names that remain.
  `copy` keeps a base-name dependency when the whole group is copied;
  otherwise every excluded member must have succeeded, and the dependency is
  rewritten to the copied members.
  Legacy snapshots
  without provenance export as independent jobs. See
  [matrix validation](../internal/model/dependencies.go),
  [matrix queue mutation tests](../internal/queueops/carry_state_test.go),
  [manifest compilation](../internal/workflow/manifest.go), and
  [matrix export tests](../internal/workflow/export_test.go). The
  `matrix_exclude` export/import contract is covered by
  [matrix expansion tests](../internal/model/model_test.go),
  [workflow manifest tests](../internal/workflow/manifest_test.go),
  [workflow reconciliation tests](../internal/workflow/reconcile_test.go), and
  [binary conformance](../conformance/02-lifecycle/lifecycle_test.go).
- Result-based selection (`--failed`/`--unfinished`/`--success` in `copy`, and
  in rerun when `--partial-array=false`) and copied-job origin status operate on
  the unexpanded `QueuedCommand`, but results are recorded per expanded task ID.
  Matching an array command therefore aggregates its task results
  (`model.AggregatedJobResult`): it is "finished" only once
  every task has a result, and any non-zero task exit code marks it failed as a
  whole.
- When `copy` selects a job without one of its prerequisites, it removes that
  dependency. An omitted prerequisite without a successful source result
  rejects the copy before the destination queue is written. For a stage
  dependency, only the omitted stage members must have succeeded; the
  dependency stays while any member is copied, because copied members keep
  their stage and the name resolves to them. A retry that re-executes one
  failed stage member therefore keeps its dependents waiting for it. See
  [copy rules](../internal/queueedit/copy.go),
  [copy unit tests](../internal/queueedit/copy_test.go), and
  [partial stage copy tests](../internal/queueops/copy_test.go).
- A filtered run carries or re-executes jobs by their origin's result; a job
  without an origin uses the reference run's result instead. The reference
  run is `--run-id` when given, otherwise the project's last run, and it is
  resolved once, before `Begin` records the new run as the last one:
  `projectrun.ReferenceRun`, called from the supervisor's `prepareRun`
  ([internal/supervisor/run.go](../internal/supervisor/run.go)).
  `run.PlanRerun` never reads the last run itself; a job that needs a
  reference run it was not given fails planning with `ErrNoReferenceRun`. See
  `TestPrepareRunResolvesReferenceRunBeforeBegin`
  ([internal/supervisor/supervisor_test.go](../internal/supervisor/supervisor_test.go))
  and `TestPlanRerunFallsBackToReferenceRun`
  ([internal/run/plan_test.go](../internal/run/plan_test.go)).
- `run`/`retry` default to `--partial-array=true`. For a filtered rerun,
  `run.PlanRerun` evaluates each array task's own result against the
  selection instead of the aggregate, so only the
  matching tasks (for example, the failed ones) re-execute while the rest carry
  their own result forward into the new run's summary. Each carried task's
  `Origin` is recorded in `QueuedCommand.TaskOrigins`, keyed by task ID such as
  `id-1`, separately from the whole-command `Origin` field. This is needed
  because one array command can have some tasks freshly executed and others
  carried in the same run. A task's origin is decided once, by
  `model.TaskOrigin`: its own `TaskOrigins` entry, or else the array's
  `Origin` narrowed to the same task (RES-30). `--partial-array=false`
  restores the older whole-array behavior: any match re-executes every task,
  using only the whole-command `Origin`.
- A run-exported workflow manifest records compact status and attempt
  provenance. Import validates source attempts and preserves their origins and
  explicit status marks in the queue; the normal run selection determines
  execution. An unfiltered `run` executes every queued job, including imported
  jobs with successful source results. `retry` defaults to failed and
  unfinished jobs, carrying other completed results forward; a changed
  definition alone does not force execution, so a previously successful job
  must be marked `unfinished` if it should run again. New jobs without source
  provenance are unfinished. Matrix combinations and array tasks retain
  independent results and status marks. A leaf without its own manifest
  attempt is recovered from the listed source run that supplied its command (the same
  latest-run rule as export): snapshots are ordered by the latest leaf finish
  or submission time, falling back to run finish time, and ties select the
  last run in the manifest's `run_ids` order. Run ID suffixes are not an
  ordering signal. A result carried into that run resolves to
  the attempt's original run, so a task re-executed by a filtered retry is
  reused rather than replaced by its earlier failure. Manual acceptance creates a destination
  result with exit code zero and `accepted: true`, while `Origin` continues to
  reference the immutable failed source result and output. `show` run and job
  views and the Web job table all read the destination result first, so they
  display `success (accepted)`; `show` job then shows the accepted source
  attempt named by `Origin`, not merely the source's latest attempt. The
  import plan reports each job's decoded source run, job, attempt, and status
  (per task for arrays; the human view shows only the attempt ID, which
  encodes the run and job IDs, and the status) and lists exported source jobs that the manifest no
  longer describes as `remove`; each job line ends with `command=`, whose value
  runs to the end of the line. On a TTY, `execute` lines are green like other
  successful queue changes such as `add`, `reuse` lines are cyan because they
  only report a carried result, and `accept` and `remove` lines are yellow, following the CLI color rules in
  [03](03-server-and-command-interfaces.md#cli-presentation). A source job is kept when the manifest names
  one of its attempts for a non-matrix job, its matrix member ID or its name
  is still queued, or it is unnamed, has no attempts, and an identical
  definition is still queued. A `matrix_exclude` rule that removes a source
  member reports that member as `remove`, even when other members remain;
  this report never affects reconciliation. See
  [workflow reconciliation](../internal/workflow/reconcile.go) and its
  [unit tests](../internal/workflow/reconcile_test.go),
  [run planning](../internal/run/rerun.go) and its
  [unit tests](../internal/run/plan_test.go),
  [workflow integration tests](../cmd/rotari/import_test.go),
  [workflow reconciliation edge cases](../cmd/rotari/workflow_manifest_errors_test.go),
  [accepted result display tests](../cmd/rotari/workflow_accepted_display_test.go),
  and [import plan tests](../cmd/rotari/workflow_import_plan_test.go).
- An `ATTEMPT_ID` passed to `copy --job-id` identifies one exact execution
  attempt. A normal job ID selects the latest attempt. For an array task
  attempt, copy narrows the source command to a sparse array containing only
  that task; multiple task attempt IDs are grouped into one sparse command
  where possible. `run --job-id ATTEMPT_ID` and
  `retry --job-id ATTEMPT_ID` use the same copy-then-execute path.
- Jobs run event by event: `ExecuteJobs` in
  [internal/run/engine.go](../internal/run/engine.go) re-checks the waiting
  jobs whenever a result arrives or a retry delay passes, and starts each job
  as soon as its prerequisites allow, without waiting for unrelated jobs. It
  never relies on scheduler-native dependency features such as Slurm's
  `--dependency`, which keeps dependency semantics identical across every
  executor, including mixes of local and remote ones in the same run. A
  prerequisite whose failure is final prevents its `--depends-on` dependents
  from executing; each is persisted with a non-zero result and `blocked by
  failed dependency` error. When `run cancel` marks the project `cancelling`,
  the engine starts no more retries and records jobs that never started as
  `cancelled before start`. Covered by
  `TestExecuteJobsRetriesAndUnblocksWithoutWaitingForOtherJobs` and
  `TestExecuteJobsStopsRetryingWhenStopped` in
  [internal/run/lifecycle_test.go](../internal/run/lifecycle_test.go).
- `DependsOnFinished` (`--depends-on-finished`, manifest `depends_on_finished`)
  is Slurm's `afterany`: the dependent starts once each prerequisite succeeded
  or has a final failure. A result is final when the job will not run again:
  a success, a failure without retries left or that `ShouldRetry` rejects
  (for example, an explicit cancellation), or a result carried from an
  earlier run. Blocking a job settles its result, so the engine re-checks the
  waiting jobs and `afterany` dependents of blocked jobs still start. Both lists share validation (unknown names, cycles across
  kinds, and stage and matrix expansion); a name listed in both on one command
  is rejected. Covered by the `TestFinishedDependency*` tests in
  [internal/run/lifecycle_test.go](../internal/run/lifecycle_test.go) and
  `TestExecuteMixedRunStartsFinishedDependentAfterFailure` in
  [cmd/rotari/mixed_run_test.go](../cmd/rotari/mixed_run_test.go).
- A result-filtered rerun also executes every job whose `DependsOnFinished`
  names an executing job, transitively through such edges
  (`expandFinishedDownstream` in [internal/run/rerun.go](../internal/run/rerun.go)),
  because an `afterany` job may have succeeded on a failed prerequisite's
  output. `copy` requires an omitted `DependsOnFinished` prerequisite to have
  finished with any result, rather than to have succeeded.
- The server protocol version is 11: run requests carry their source policy
  and exact-attempt copy intent (10 took the queue at Begin; 9 made a
  supervisor serve one run of one project; 8 moved `cancel`, `suspend`, and
  `resume` out of the server; 7 added
  a stage or matrix scope to run requests, 6 the retry delay fields, 5 per-job
  `retry`, 4 `timeout`, 3 `depends_on_finished`). A `run` client talks only
  to the supervisor it started from its own executable, so ping reports the
  version for diagnosis, not negotiation.
- `change`, `remove`, and the `--stage`/`--matrix` scope of `run`, `retry`,
  `copy`, and `show` select queue commands through one rule, `model.SelectCommands` in
  [internal/model/command_selector.go](../internal/model/command_selector.go):
  by job IDs, a job name, a stage, a matrix base name, or all. An array command
  is selected as a whole, and naming one of its tasks is an error that points
  to the array job. A scope narrows a result filter; jobs outside it carry
  their results forward (`PlanRerun` in
  [internal/run/rerun.go](../internal/run/rerun.go), `Copy` in
  [internal/queueedit/copy.go](../internal/queueedit/copy.go)). The server
  checks the scope before it creates the run. See
  [selector tests](../internal/model/command_selector_test.go) and
  [scoped plan tests](../internal/run/plan_test.go).
- A job `Timeout` is enforced inside the job wrappers, not by the supervisor,
  so it counts running time on every executor.
  [internal/executor/wrapper.go](../internal/executor/wrapper.go) builds a
  watchdog shared by the status wrapper (local, Slurm, PBS, LSF), the native
  array wrapper, and the SSH wrapper. After the timeout it marks the attempt
  timed out, sends SIGTERM to the job's process group, waits 30 seconds, and
  sends SIGKILL if the job is still running. The wrapper records exit code 124
  (`TimeoutExitCode`) with `timed out after ...` as the error; the local
  executor and SSH `Wait` apply the same result when the wrapper itself was
  killed or only the exit code is known. Because the watchdog signals process
  group 0, a status wrapper with a timeout first makes itself a process group
  leader: the local executor already starts it that way, and otherwise it
  re-executes itself under `setsid`, which keeps its PID. It reads its process
  group from `/proc/$$/stat`, falling back to `ps -o pgid= -p`, because
  BusyBox `ps` (as on the OpenPBS test image) rejects `-p`. If it still is not a
  leader, it skips the watchdog and logs that the timeout is not enforced
  rather than signal a group it does not own. The SSH wrapper signals the
  command's own `setsid` group. Covered by
  [internal/executor/timeout_test.go](../internal/executor/timeout_test.go)
  and `TestExecuteMixedRunRecordsJobTimeout`, and against real schedulers by
  `TestSchedulerContainerStopsTimedOutJob`.

### Artifact candidate rules

These rules and examples define what RUN-9 records. Each row is a command
typed in a working directory that contains the files shown in this section.
"Recorded" lists the candidates of the job's first attempt, in record order,
written relative to the working directory (absolute paths stay absolute).
Whether a file exists, and whether the job fails, does not matter. Where the
first column names a `PATH-R` or `PATH-D` rule, every recorded candidate was
accepted by that rule. `TestArtifactCandidateExamples` in
[conformance/02-lifecycle/artifacts_test.go](../conformance/02-lifecycle/artifacts_test.go)
runs every row exactly as written, so a change to a row is a change to the
contract. The rule IDs match
[the discovery plan](../development/2026-10-03-artifact-discovery/plan.md).

One value is decided in this order: a value an exclusion matches is not
recorded; otherwise the first positive rule that matches records it;
otherwise it is not recorded.

<!-- artifact-examples:start -->

#### Where values are read

<!-- artifact-example-file: conf/keys.yaml -->
```yaml
log_dir: logs
cache_dir: [c1, c2]
```

| Source | Key context | Command | Recorded |
| --- | --- | --- | --- |
| An argument | none | `rotari add -- train results/a` | `results/a` |
| `--name=value` | `name` | `rotari add -- train --log-dir=logs` | `logs` |
| `--name value` | `name`, for the next word unless it is an option | `rotari add -- train --log-dir logs` | `logs` |
| `key=value` with an identifier key | `key` | `rotari add -- train log_dir=logs` | `logs` |
| `=` after a non-identifier | none: one value | `rotari add -- train out/a=b.csv` | `out/a=b.csv` |
| A word starting with one `-` | skipped whole | `rotari add -- train -oresults/a` | nothing |
| An `--env` or matrix value | the variable name | `rotari add --env LOG_DIR=logs -- true` | `logs` |
| A string in a configuration file named by an argument or environment value | its key; a sequence item takes its sequence's key | `rotari add -- train conf/keys.yaml` | `conf/keys.yaml`, `logs`, `c1`, `c2` |
| `--output` / `--error` | not classified (`PATH-D1`) | `rotari add --output logs/a --error logs/b -- true` | `logs/a`, `logs/b` |

#### Exclusions

<!-- artifact-example-file: conf/interpolated.yaml -->
```yaml
a_dir: "${x}/a"
b_dir: "$HOME/b"
c_dir: "$(pwd)/c"
d_dir: "`pwd`/d"
e_dir: "{{ root }}/e"
f_dir: "%(root)s/f"
g_dir: "out/*.csv"
h_dir: "out/run?.csv"
i_dir: "out/run[0-9].csv"
j_dir: "~/j"
```

<!-- artifact-example-file: py/plot.py -->
```python
"""Plot the training curves to outputs/loss.png."""
OUTPUT = "outputs/loss.png"
DATA = "My Data/train.csv"
print("Wrote outputs/loss.png.")
```

| Rule | Condition | Command | Recorded |
| --- | --- | --- | --- |
| `PATH-X1` | Empty or blank | `rotari add -- train --log-dir '' --cache-dir ' '` | nothing |
| `PATH-X1` | A URL or URI (`scheme://`, `mailto:`, `data:`, `urn:`), other than a local `file:` or `sqlite:` URI (`PATH-R6`) | `rotari add -- train https://example.org/a.png s3://bucket/a ftp://host/a.csv postgresql://db/m mailto:me@example.org` | nothing |
| `PATH-X1` | A number or numeric ratio | `rotari add -- train --log-dir 10 0.001 1e-3 inf 1/2 0.5/1.5` | nothing |
| `PATH-X1` | A regular expression (`^…`, `.*`, `.+`, `\.`, `\d`, `\w`, `\s`, `(?`, `[^`) | `rotari add -- train '^results' '.*/a.csv' 'a\.csv' 'a/\d+'` | nothing |
| `PATH-X1` | A sentence: whitespace inside and a final period, such as a docstring or a log message; a path with spaces is still classified | `rotari add -- python3 py/plot.py` | `py/plot.py`, `outputs/loss.png`, `My Data/train.csv` |
| `PATH-X1` | The same in arguments | `rotari add -- train 'Saved to results/a.png.' results/v1.` | `results/v1.` |
| `PATH-X1` | A control character, such as a newline in code | `rotari add -- train "$(printf 'a/b\nc.csv')"` | nothing |
| `PATH-X1` | An environment search-path list (name ending in `PATH`, value with `:`) | `rotari add --env PYTHONPATH=src:lib --env LD_LIBRARY_PATH=/a:/b -- true` | nothing |
| `PATH-X2` | In a configuration file: `$NAME`, `${…}`, `$(…)`, backquotes, `{{ }}`, `%(name)s`, glob characters, or a leading `~` | `rotari add -- train conf/interpolated.yaml` | `conf/interpolated.yaml` |
| `PATH-X2` | Not in arguments: argv reaches the program literally | `rotari add -- train '${x}/a' 'out/*.csv' '~/data'` | `${x}/a`, `out/*.csv`, `~/data` |
| `PATH-X3` | A special device or descriptor | `rotari add --output /dev/null -- train /dev/stderr /dev/fd/3 /proc/self/fd/1 /dev//null` | nothing |
| `PATH-X5` | The arguments of `echo` or `printf` | `rotari add -- echo a/b.csv` | nothing |
| `PATH-X5` | The same behind a launcher | `rotari add -- timeout 5 printf '%s' a/b.csv` | nothing |
| `PATH-X5` | Not when `echo` is only an argument | `rotari add -- cat echo a/b.csv` | `a/b.csv` |

#### Interpreter code (PATH-X4)

The code operand of an interpreter at the start of the command, or behind
`env`, `timeout`, or `srun` (up to four nested launchers), is never
classified as one value. A shell's code is inspected as shell source (see
the next table); Python, Perl, and Node code is not searched. Options before
the code option are parsed; an option not listed here is taken as a flag
that consumes no word. Words after the code operand are classified as
usual. `srun`'s `--job-name`/`-J` and `--partition`/`-p` values
are skipped when looking for the interpreter; `srun` rows are in the package
tests, because running them would submit jobs.

| Interpreter | Code option and value options | Command | Recorded |
| --- | --- | --- | --- |
| `sh`, `dash` | `-c` in an option bundle; `-o`/`+o VALUE`; the code is the first operand | `rotari add -- sh -c 'cat a/b' name x/y` | `a/b`, `x/y` |
| `bash` | also `-O`/`+O VALUE`, `--rcfile FILE`, `--init-file FILE`; bundles such as `-lc`, `-xec` | `rotari add -- bash -o pipefail -lc 'cat a/b'` | `a/b` |
| `bash` | the code is the first operand after `-c`, even after other flags or `--` | `rotari add -- bash -c -e -- 'cat a/b'` | `a/b` |
| `zsh` | like `bash`, without `--rcfile`/`--init-file` | `rotari add -- zsh -c 'cat a/b'` | `a/b` |
| `python`, `python2`, `python3`, `python3.N`, `pypy`, `pypy3` | exactly `-c CODE`; `-W`, `-X`, `--check-hash-based-pycs VALUE` (or attached/`=` forms) | `rotari add -- python3 -X dev -c 'print("a/b")'` | nothing |
| `python` | a `-c` after the script belongs to the script | `rotari add -- python3 train.py -c a/b.yaml` | `train.py`, `a/b.yaml` |
| `perl` | `-e`/`-E CODE`; `-I`, `-M`, `-m VALUE`; option values remain candidates | `rotari add -- perl -I ./lib -e 'print "a/b"'` | `lib` |
| `node` | `-e`/`--eval`/`-p`/`--print CODE`; `-r`/`--require`, `--import VALUE` | `rotari add -- node --require ./hook.js -e '"a/b"'` | `hook.js` |
| `node` | `--eval=CODE` / `--print=CODE` carry the code | `rotari add -- node --eval='"a/b"'` | nothing |
| `env`, `timeout` | launchers are scanned for the first interpreter | `rotari add -- env A=1 timeout 5 python3 -c 'print("a/b")'` | nothing |
| other commands | not launchers: the code is one ordinary argument, not shell source (known false positive) | `rotari add -- nice bash -c 'cat a/b'` | `cat a/b` |

#### Shell source (PATH-R1, PATH-E1)

The code of a recognized shell (`sh`, `dash`, `bash`, `zsh`) is parsed, never
run. Each simple command's words are classified like argv, with the same
interpreter and text-command rules, and the literal target of a
file-opening redirection is a `PATH-R1` reference whatever it looks like.
A word counts only when its value is fixed: quotes are removed, and a plain
`$NAME` or `${NAME}` expands only for a value rotari fixes for the attempt
(`PATH-E1`): `ROTARI_ARRAY_TASK_ID`, `ROTARI_JOB_DIR`, and the job's own
`--env` and matrix values, unless the source assigns the name itself. After
the first `cd`, `pushd`, or `popd`, relative references in that source are
skipped. Shell source inside shell source (`bash -c`, or a quoted-delimiter
heredoc read by a shell) is inspected up to three levels deep.

| Rule | Condition | Command | Recorded |
| --- | --- | --- | --- |
| `PATH-R1` | `>`, `>>`, `<`, `2>`, `<>`, `>|` | `rotari add -- bash -c 'a > r1; b >> r2; c < r3; d 2> r4; e <> r5; f >\| r6'` | `r1`, `r2`, `r3`, `r4`, `r5`, `r6` |
| `PATH-R1` | `&>` and `&>>` in `bash` and `zsh` | `rotari add -- bash -c 'a &> r7; b &>> r8'` | `r7`, `r8` |
| `PATH-R1` | Any literal target, with quoted spaces, or a number | `rotari add -- sh -c 'a > "result table"; b > 123'` | `result table`, `123` |
| `PATH-R1` | Not descriptor duplication or closing | `rotari add -- bash -c 'a 2>&1; b <&0; c >&-'` | nothing |
| `PATH-R1` | Not a here-document or here-string read as data | `rotari add -- bash -c "$(printf 'cat <<EOF\nr.csv\nEOF\ncat <<< a/b.csv')"` | nothing |
| `PATH-R1` | Not a target with an unresolved expansion or a process substitution | `rotari add -- bash -c 'a > "$OUTPUT"; b > "$(date)"; c > >(cat)'` | nothing |
| `PATH-R1` | Not a special device | `rotari add -- bash -c 'a > /dev/null 2> /dev/stderr'` | nothing |
| Commands | Words classified like argv; `echo` text is not | `rotari add -- bash -c 'python train.py --out results/x; echo a/b.csv > log.txt'` | `train.py`, `results/x`, `log.txt` |
| Commands | Globs, brace expansion, and a leading `~` are not fixed | `rotari add -- bash -c 'cat *.csv a/{x,y}.csv ~/x.csv'` | nothing |
| Commands | After `cd`, relative references are skipped | `rotari add -- bash -c 'cat a.csv; cd sub; cat b.csv > /nonexistent/out.txt'` | `a.csv`, `/nonexistent/out.txt` |
| Nesting | A shell inside shell source | `rotari add -- bash -c "bash -c 'cat a/b.csv'"` | `a/b.csv` |
| Nesting | A heredoc with a quoted delimiter read by a shell | `rotari add -- bash -c "$(printf "bash <<'SH'\npython train.py > result.csv\nSH")"` | `train.py`, `result.csv` |
| Nesting | Not an unquoted delimiter, which the outer shell expands first | `rotari add -- bash -c "$(printf 'bash <<SH\ncat a/b.csv\nSH')"` | nothing |
| Nesting | Not a heredoc read by another program | `rotari add -- bash -c "$(printf "python3 <<'PY'\nprint('a/b.csv')\nPY")"` | nothing |
| `PATH-R1` | `PATH-E1`: a job's own variable expands | `rotari add --env LR=0.1 -- bash -c 'true > "res/$LR.csv"'` | `res/0.1.csv` |
| `PATH-R1` | `PATH-E1`: not an operator form, an inherited variable, or a name the source assigns | `rotari add --env LR=0.1 -- bash -c 'a > "${LR:-x}.csv"; b > "$HOME/x.csv"; LR=5; c > "out/$LR.csv"'` | nothing |
| Arguments | argv is not shell source: `$` stays literal | `rotari add --env LR=0.1 -- train 'res/$LR.csv'` | `res/$LR.csv` |

Each array task and the attempt directory expand to their own values; that
is checked by `TestShellVariablesDifferPerArrayTask`, because an array job has
one row per task.

#### Shell scripts

A shell script the job runs is read and inspected like shell code: the
script operand of a recognized shell, in argv or in shell source, and every
`.sh` file an argument, environment value, or shell source names. The
invoking shell decides the dialect; otherwise the script's `#!` line does,
directly or through `env`, and a script without one is read as Bash. A
script whose `#!` names another interpreter is not read. Each script is read
once per attempt, within the same size limit as configuration files and the
same three levels of nesting. Relative references in a script resolve on the
job's working directory, not on the script's directory.

<!-- artifact-example-file: scripts/run.sh -->
```sh
python train.py --config conf/train.yaml > logs/train.log
```

<!-- artifact-example-file: scripts/job -->
```sh
cat data/in.csv
```

<!-- artifact-example-file: scripts/outer.sh -->
```sh
#!/bin/sh
bash scripts/inner.sh
cat data/outer.csv
```

<!-- artifact-example-file: scripts/inner.sh -->
```sh
cat data/inner.csv
```

<!-- artifact-example-file: scripts/tool.sh -->
```sh
#!/usr/bin/env python3
open("data/py.csv")
```

<!-- artifact-example-file: scripts/e1.sh -->
```sh
true > "res/$LR.csv"
```

| Script | Condition | Command | Recorded |
| --- | --- | --- | --- |
| Operand | The script a shell runs, and a configuration file it names | `rotari add -- bash scripts/run.sh` | `scripts/run.sh`, `train.py`, `conf/train.yaml`, `logs/train.log`, `results` |
| Operand | Without a `.sh` extension | `rotari add -- sh scripts/job` | `scripts/job`, `data/in.csv` |
| `.sh` | A `.sh` argument, and a script it runs | `rotari add -- timeout 5 scripts/outer.sh` | `scripts/outer.sh`, `scripts/inner.sh`, `data/outer.csv`, `data/inner.csv` |
| `#!` | Not a script whose `#!` names another interpreter | `rotari add -- scripts/tool.sh` | `scripts/tool.sh` |
| Missing | A script that cannot be read is still a candidate | `rotari add -- bash scripts/missing.sh` | `scripts/missing.sh` |
| `PATH-E1` | The job's own variables expand in a script | `rotari add --env LR=0.1 -- bash scripts/e1.sh` | `scripts/e1.sh`, `res/0.1.csv` |

#### Python files

A `.py` file named by an argument, an environment value, or shell source is
read, never run or imported, and split into tokens only. The `default` of
each `add_argument` call is classified with the call's option name as key;
every other string literal is classified with the name it is assigned or
passed to (`save_dir = "ckpt"`, `f(log_dir="logs")`) or the dictionary key
before it as key. f-strings, bytes, strings with `{}` or `%` placeholders,
globs, and `~` are skipped, and paths built in code are not reconstructed.
Modules run with `-m`, imported files, and `-c` code are not read. A
configuration file named in Python is read.

<!-- artifact-example-file: py/train.py -->
```python
import argparse
parser = argparse.ArgumentParser()
parser.add_argument("--output-dir", default="results")
parser.add_argument("--config", default="conf/train.yaml")
parser.add_argument("--format", default="png")
args = parser.parse_args()
SAVE_DIR = "checkpoints"
# open("commented/out.csv")
open("data/train.csv")
open(f"results/{args.format}.pt")
open("results/{}.pt".format(1))
open("results/%d.pt" % 1)
```

| Python | Condition | Command | Recorded |
| --- | --- | --- | --- |
| File | argparse defaults, then other literals; placeholders and comments are not | `rotari add -- python3 py/train.py` | `py/train.py`, `results`, `conf/train.yaml`, `checkpoints`, `data/train.csv` |
| File | The same through shell code | `rotari add -- bash -c 'python3 py/train.py'` | `py/train.py`, `results`, `conf/train.yaml`, `checkpoints`, `data/train.csv` |
| Module | Not a module run with `-m` | `rotari add -- python3 -m py.train` | nothing |

#### Positive rules

| Rule | Condition | Command | Recorded |
| --- | --- | --- | --- |
| `PATH-R2` | Starts with `/`, `./`, or `../` | `rotari add -- train /data/in ./x ../y` | `/data/in`, `x`, `../y` |
| `PATH-R3` | Contains `/` | `rotari add -- train results/a results/` | `results/a`, `results` |
| `PATH-R3` | Known false positives | `rotari add -- train meta-llama/Llama-3-8B origin/main 2026/10/03` | `meta-llama/Llama-3-8B`, `origin/main`, `2026/10/03` |
| `PATH-R4` | A basename with one of these extensions, in any case | `rotari add -- train a.yaml a.yml a.json a.toml a.csv a.tsv a.jsonl a.txt a.png a.jpg a.jpeg a.svg a.pdf a.npy a.npz a.h5 a.hdf5 a.pt a.pth a.sh a.py B.PNG` | `a.yaml`, `a.yml`, `a.json`, `a.toml`, `a.csv`, `a.tsv`, `a.jsonl`, `a.txt`, `a.png`, `a.jpg`, `a.jpeg`, `a.svg`, `a.pdf`, `a.npy`, `a.npz`, `a.h5`, `a.hdf5`, `a.pt`, `a.pth`, `a.sh`, `a.py`, `B.PNG` |
| `PATH-R4` | Any other suffix, a version, or an extension alone | `rotari add -- train a.ckpt a.log v1.2.3 .json results` | nothing |
| `PATH-R5` | Key `path`, `file`, or `dir` | `rotari add -- train --path p1 --file f1 --dir d1` | `p1`, `f1`, `d1` |
| `PATH-R5` | Key ending in `_path`, `_file`, or `_dir` | `rotari add -- train --data-path p2 --log-file f2 --save-dir d2` | `p2`, `f2`, `d2` |
| `PATH-R5` | Key `output`, `out`, or `input`, value not a format name | `rotari add -- train --output o1 --out o2 --input i1` | `o1`, `o2`, `i1` |
| `PATH-R5` | Key ending in `_output`, `_out`, or `_input`, value not a format name | `rotari add -- train --eval-output o3 --save-out o4 --train-input i2` | `o3`, `o4`, `i2` |
| `PATH-R5` | Format names under an output or input key: every `PATH-R4` extension without its dot, `text`, `html`, `xml`, `md`, `markdown`, `table`, `stdout`, `stderr`, `stdin`, in any case | `rotari add -- train --output yaml --output yml --output json --output toml --output csv --output tsv --output jsonl --output txt --output png --output jpg --output jpeg --output svg --output pdf --output npy --output npz --output h5 --output hdf5 --output pt --output pth --output sh --output py --output text --output html --output xml --output md --output markdown --output table --output stdout --output stderr --input stdin --out JSON` | nothing |
| `PATH-R5` | Other keys | `rotari add -- train --name n --format f --dir-name d --outdir o --output-format t --dropout r --filename x --paths y` | nothing |
| `PATH-R5` | Keys compare case-insensitively, `-` as `_`, by the last dotted part, ignoring `--`, `+`, `++`, `~` | `rotari add -- train --LOG-DIR k1 trainer.log_dir=k2 +x.save_dir=k3 ++y.out_dir=k4 '~cache_dir=k5'` | `k1`, `k2`, `k3`, `k4`, `k5` |
| `PATH-R5` | Environment variable names are keys | `rotari add --env OUTPUT=e1 --env CACHE_DIR=e2 --env MODEL=e3 -- true` | `e1`, `e2` |
| `PATH-R6` | A local `file:` URI records the path it names (`file:///p`, `file://localhost/p`, `file:/p`, `file:./p`, `file:p`), percent-decoded, without a query | `rotari add -- train file:///data/a file://localhost/data/b file:./c file:d%20e` | `/data/a`, `/data/b`, `c`, `d e` |
| `PATH-R6` | A `sqlite:` URI, as experiment trackers take one: `sqlite:///rel.db` is relative, `sqlite:////abs.db` absolute | `rotari add --env MLFLOW_TRACKING_URI=sqlite:///runs/mlflow.db -- train sqlite:////data/m.db?mode=ro` | `/data/m.db`, `runs/mlflow.db` |
| `PATH-R6` | Not a file on another host, an in-memory or empty SQLite database, or a malformed escape | `rotari add -- train file://server/a sqlite:// sqlite:///:memory: sqlite://m.db file:///a%zz` | nothing |
| `PATH-D1` | The job's log destinations; stderr follows `--output` without `--error` | `rotari add --output logs/out.log --output logs/copy.log -- true` | `logs/out.log`, `logs/copy.log` |
| `PATH-D2` | Paths declared with `add --artifact`, not classified; a plain `$NAME` expands with `ROTARI_ARRAY_TASK_ID`, `ROTARI_JOB_DIR`, and the job's own variables; globs and other `$` text stay literal | `rotari add --env LR=0.1 --artifact 'sweep/$LR.csv' --artifact results/ --artifact 'logs/*.txt' -- true` | `sweep/0.1.csv`, `results`, `logs/*.txt` |

#### Examples

<!-- artifact-example-file: conf/train.yaml -->
```yaml
out_dir: results
lr: 0.1
format: png
plot: ${out_dir}/plot.png
data: https://example.org/data.csv
```

| Command | Recorded | Why |
| --- | --- | --- |
| `rotari add -- python train.py --lr 0.1` | `train.py` | The job's own script is a candidate (`.py`) |
| `rotari add -- python train.py --config conf/train.yaml` | `train.py`, `conf/train.yaml`, `results` | The configuration file is read: `out_dir` is a path key; `format`, the interpolated `plot`, and the URL are not paths |
| `rotari add --env CONFIG=conf/train.yaml -- true` | `conf/train.yaml`, `results` | A configuration file named by an environment value is read too |
| `rotari add -- ./run.sh /data/input` | `run.sh`, `/data/input` | A script path and an absolute input |
| `rotari add -- train metrics.csv` | `metrics.csv` | A path need not exist |
| `rotari add -- train '>' out.txt` | `out.txt` | argv is not shell code: `>` is a literal word, and `out.txt` an ordinary argument |
| `rotari add -- bash -c 'python train.py > out/log.txt'` | `train.py`, `out/log.txt` | Shell code is parsed: the script is a command argument, and the redirection target a `PATH-R1` reference |
| `rotari add -- timeout 1h bash -c 'cat conf/train.yaml'` | `conf/train.yaml`, `results` | The same through a launcher; a configuration file named in shell source is read too |

#### Configuration files

A YAML, JSON, or TOML file named by an argument or environment value is
read, and each string value in it is classified like an argument, with its
own key as context. The file itself is a candidate first. Relative values are
resolved on the job's working directory, not on the file's directory.

<!-- artifact-example-file: conf/nested.yaml -->
```yaml
train:
  checkpoint_dir: ckpt
  data:
    - data/train.csv
    - data/valid.csv
  log_file: train.log
eval:
  output: eval_results
  report: report.pdf
```

<!-- artifact-example-file: conf/skipped.yaml -->
```yaml
name: baseline
optimizer: adam
output: png
dir_name: results
lr: 0.001
resume: true
url: https://example.org/model.pt
plot: ${out_dir}/plot.png
home: ~/data
pattern: logs/*.txt
```

<!-- artifact-example-file: conf/combine.yaml -->
```yaml
out_dir: results
filename: plot.png
```

<!-- artifact-example-file: conf/anchors.yaml -->
```yaml
base: &base
  cache_dir: cache
run: *base
extra: !include other.yaml
explicit: !!str kept.csv
```

<!-- artifact-example-file: conf/run.json -->
```json
{"output_dir": "out", "inputs": ["a/1.csv", "a/2.csv"], "seed": 1, "model": {"weights_path": "/models/w.pt"}}
```

<!-- artifact-example-file: conf/run.toml -->
```toml
log_dir = "logs"
[data]
train = "data/train.tsv"
[[stages]]
out = "stage1"
[[stages]]
out = "stage2"
```

<!-- artifact-example-file: conf/parent.yaml -->
```yaml
child: conf/child.yaml
```

<!-- artifact-example-file: conf/child.yaml -->
```yaml
deep_dir: deep
```

<!-- artifact-example-file: conf/broken.json -->
```json
{"out_dir": "results",
```

| Command | Recorded | Why |
| --- | --- | --- |
| `rotari add -- train --config conf/nested.yaml` | `conf/nested.yaml`, `ckpt`, `data/train.csv`, `data/valid.csv`, `train.log`, `eval_results`, `report.pdf` | Nested mappings and sequences in source order; a sequence item takes its sequence's key (`data`); `ckpt` is resolved on the working directory, not on `conf/` |
| `rotari add -- train --config conf/skipped.yaml` | `conf/skipped.yaml` | Bare names under other keys, a format name under `output`, `dir_name` (not a path key), numbers, booleans, URLs, interpolation, `~`, and globs are not recorded |
| `rotari add -- train --config conf/combine.yaml` | `conf/combine.yaml`, `results`, `plot.png` | Separate keys are never joined into `results/plot.png` |
| `rotari add -- train --config conf/anchors.yaml` | `conf/anchors.yaml`, `cache`, `kept.csv` | Aliases are not followed and custom tags such as `!include` are not evaluated; an explicit `!!str` is a string |
| `rotari add -- train --config conf/run.json` | `conf/run.json`, `a/1.csv`, `a/2.csv`, `/models/w.pt`, `out` | JSON keys are read in sorted order |
| `rotari add -- train --config conf/run.toml` | `conf/run.toml`, `data/train.tsv`, `logs`, `stage1`, `stage2` | TOML tables and arrays of tables, keys in sorted order |
| `rotari add -- train --config conf/parent.yaml` | `conf/parent.yaml`, `conf/child.yaml` | A configuration file named inside one is recorded but not read |
| `rotari add -- train --config conf/broken.json` | `conf/broken.json` | A file that does not parse yields no references |
| `rotari add -- train --config missing.yaml` | `missing.yaml` | A file that cannot be read is still a candidate |
| `rotari add --output logs/run.yaml -- true` | `logs/run.yaml` | A log destination is never read as configuration |

<!-- artifact-examples:end -->

## Cancellation

These rules describe what a caller observes; they hold for synchronous and
asynchronous runs, for the CLI and the Web UI, and whichever process sends
the request, on the host that owns the run.

- **CAN-1** A whole-run cancel of an active run (`rotari cancel` with no job
  selection or only the run ID, or the Web UI's cancel-run) stops every job of
  the run that is running, and no job of the run starts afterwards; a retry
  waiting out its delay ends at once, within a second, and the job is not
  retried (`TestCancelSelectsAJobWaitingOutItsRetryDelay`). A job that
  ends between the request and the signal is already stopped, so it does not
  fail the cancel; nor does a local job still being launched, with no process
  recorded yet, which the recorded cancel stops
  (`TestLocalCancelAcceptsAJobBeingLaunched`), nor a job waiting out a retry
  delay, which is only marked, as its scheduler may no longer know the
  attempt that ended (`TestWholeRunCancelPassesAJobTheSchedulerForgot`). A
  job that cannot be cancelled fails the request but does not keep it from
  the other jobs; once a scheduler's cancel command times out, that
  scheduler's other jobs are marked cancelled and reported without asking it
  again (jobcontrol's `TestCancelReachesTheJobsAfterOneThatFails`). A cancelled job's wrapper sends SIGTERM to its command and
  records the job cancelled only once the command has exited, so a command
  may clean up first; a command still running 30 seconds later is recorded
  cancelled and its process group killed. A command that exits sooner is
  recorded without waiting out the rest of the grace period, even if it exits
  while the cancellation watchdog is starting. A whole-run `cancel --wait` therefore
  returns with no process of the run's jobs left. Implemented by the status
  wrapper's `on_signal` in [internal/executor/wrapper.go](../internal/executor/wrapper.go);
  covered by `TestLocalCancelWaitsForCommandToExit`,
  `TestLocalCancelKillsCommandIgnoringTerm`,
  `TestCancelWatchdogHandlesSignalBeforeTrap`,
  `TestCancelWatchdogRetriesLostStopSignal`, and
  `TestCancelledJobsStopBeforeTheyAreRecorded`.
- **CAN-2** A cancelled run still finishes: it writes its summary, every job
  has a recorded result, the running lock is removed, and the project returns
  to idle. Cancellation never leaves the run interrupted, so no `unlock` is
  needed before the next `add` or `run`.
- **CAN-3** `rotari cancel --wait` returns once the cancelled run has finished,
  and exits 0. With a job selection it returns once each selected job has
  stopped, without waiting for the rest of the run: its latest attempt has
  ended and, for a local job, no process of it is left; a job not dispatched
  yet has stopped once the cancel marks it, since it then never starts. It
  times out after five minutes. Implemented by
  `Controller.finishJobCancelMessage` in
  [internal/jobcontrol/jobcontrol.go](../internal/jobcontrol/jobcontrol.go);
  covered by `TestCancelJobWaitReturnsOnceTheJobStopped`.
- **CAN-4** Cancelling one job (`rotari cancel JOB_ID`, or the Web UI's
  cancel-job) stops only that job. The rest of the run keeps running and
  finishes normally, including when its previous attempt has finished and a
  run-level or job-level retry is waiting out its delay. The run's `--retry`
  does not start the cancelled job again: a cancel is final unless the job is
  resubmitted (CAN-10). A job waiting out its delay is selected as pending by
  `--job-name` and the filters (SEL-12), and the run takes its cancel within
  a second instead of when the delay ends: the engine checks for a cancel of
  the job every second of the delay (`EngineOptions.RetryCancelled`, as it
  checks `Stopped`) and then lets the pre-submit check record it. Covered by
  `TestCancelJobDuringRetryDelayPreventsRetry`,
  `TestCancelSelectsAJobWaitingOutItsRetryDelay`, and
  `TestCLIFlagPairCancel`, which also checks selected matrix and array jobs.
- **CAN-5** A job that a cancel stopped, whether the whole run's or its own,
  records a cancelled result: its error is `cancelled`, keeping an earlier
  error in parentheses. `--filter-failure-kind cancelled` selects it, and
  failure groups list it as `cancelled` rather than by its exit code or
  signal. Like other causes rotari records (blocked, timeout), it is not
  counted in the run's diagnosis summary, and text summaries never print
  `no_match`, which only says that no rule applied. The result is set once, when the job reaches its final result, in
  [internal/projectrun/execute.go](../internal/projectrun/execute.go); covered
  by `TestCancelledJobsReadAsCancelled` in
  [conformance/02-lifecycle/cancel_test.go](../conformance/02-lifecycle/cancel_test.go).
- **CAN-6** Cancelling a job that has not started yet, such as one waiting
  for a dependency, keeps it from starting: when the run reaches it, the job
  records a cancelled result instead of being submitted. Every path that
  submits jobs checks this first: local jobs, scheduler jobs, and the tasks of
  a native array, which is then submitted without them. A job queued behind
  a full concurrency limit, the lane's own or another, is checked again
  every few seconds while it waits, so its cancel is recorded without
  waiting for a slot. Implemented once in
  `Dispatcher.cancelledBeforeStart` in
  [internal/run/dispatch.go](../internal/run/dispatch.go); covered by
  `TestDispatcherNeverSubmitsACancelledJob`, `TestCancelledPendingJobNeverStarts`, and `TestCancelledQueuedJobEndsWhileItsLaneIsFull` in
  [conformance/02-lifecycle/cancel_test.go](../conformance/02-lifecycle/cancel_test.go).
  A cancel, of the job or the whole run, that reaches a job after this check
  but before its submission is recorded finds nothing to signal; the job is
  cancelled as soon as it is submitted instead. The cancel records its request
  and then looks for the submitted job again, and the run looks for the request
  once each job is submitted (a local job once its process has started), so
  one of them always sees the other. Implemented by `Dispatcher.afterSubmit` in
  [internal/run/dispatch.go](../internal/run/dispatch.go), its
  `CancelSubmitted` callback in
  [internal/projectrun/execute.go](../internal/projectrun/execute.go), and
  `Controller.CancelJobs`; covered by
  `TestCancelReachingJobDuringSubmissionStopsIt` in
  [internal/projectrun/cancel_race_test.go](../internal/projectrun/cancel_race_test.go).
- **CAN-7** The message `run --async` and `retry --async` print once the run
  starts ends its last line, and the commands it suggests work as printed:
  `rotari wait ... --run-id RUN_ID` waits for that run, and
  `rotari cancel ... RUN_ID` cancels that run and no other. Written by
  `Operations.StartRun` in
  [internal/supervisor/run.go](../internal/supervisor/run.go); covered by
  `TestAsyncStartHintsWork`.
- **CAN-8** A run whose whole-run cancel was requested (from `cancel`, Ctrl-C,
  a disconnect policy, the Web UI, or MCP) and that did not succeed is
  recorded with status `cancelled` and exit code 1, so tools that read only
  the exit code still see it fail. `runs`, `show`, `projects`, reports, the
  Web UI, and the `run`/`wait` completion message show it as cancelled, and
  notifications treat it as a failure. Cancelling selected jobs does not
  make a run cancelled. Recorded by `run.BuildRunSummary` from the project's
  `cancelling` phase in
  [internal/projectrun/execute.go](../internal/projectrun/execute.go); covered
  by `TestWholeRunCancelRecordsCancelledRun`.
- **CAN-9** Every cancel request for a run, whole-run or of selected jobs,
  from `cancel` (`cli`), Ctrl-C in `wait` or an attached `run` (`wait`), a
  disconnect policy (`disconnect`), the Web UI (`web`), or MCP (`mcp`), is
  appended as one JSON line to the run's `cancels.jsonl`: when it was
  handled (nanoseconds), its source, the handling process's PID, host, and
  PID namespace, whether it was whole-run and the IDs it requested, and for
  each job it acted on, in job ID order, the latest attempt ID it observed
  (when present) and its state (`none`, `unfinished`, or `finished`),
  `executor` (cancelled through its executor), `marker` (marked cancelled
  before it was submitted or after its latest attempt ended), or
  `marker+executor` (marked cancelled and also
  cancelled through its executor), with the error of each job it could not
  cancel; the request's own error lists the first ten.
  A request that
  fails after its run is
  known, such as one refused for another host, is recorded with its error;
  one refused before, such as one for a project with no active run, has no
  run and no record. A request that waits records itself before waiting,
  so a wait that hangs still leaves it. A record that cannot be written is
  a warning after a successful request and part of a failed one's error.
  It holds no command lines or environment. `bug-report` bundles it
  (CLI-26). Implemented by `jobcontrol.Controller.Cancel` and `CancelJobs`;
  covered by `TestBugReportCollectsTheActiveRunAndItsCancels`,
  `TestCancelJobDuringRetryDelayPreventsRetry`, and
  jobcontrol's `TestCancelRecordsEachRequest`.

Whole-run and job cancel go through `jobcontrol.Controller`
([internal/jobcontrol/jobcontrol.go](../internal/jobcontrol/jobcontrol.go)).
Covered by [conformance/02-lifecycle/cancel_test.go](../conformance/02-lifecycle/cancel_test.go).

### Resubmitting jobs of the active run

- **CAN-10** `rotari resubmit JOB_ID ...` (and the Web UI's Resubmit, through
  `/api/resubmit`) runs selected jobs of the project's active run again as
  new attempts in the same run. A job whose result is final and failed,
  including a cancelled one, is reopened: its jobs blocked by it wait for
  its new result instead of staying blocked, and the run's status and exit
  code follow the new results. A resubmitted attempt does not use up a
  retry: the job keeps its full `--retry` for its later attempts. Until its
  next attempt starts, such as while it waits for a slot, a reopened job, and
  one that runs again because it depends on it, is unfinished and reads as
  `pending`, not by the result being replaced, so `wait -j` waits for it, and
  a cancel by name or filter reaches it (CAN-4); `continue` runs it again.
  The replaced attempt keeps its own outcome and is marked `reopened`. Array job
  IDs stand for their tasks, and attempt IDs of the run for their jobs.
  Decided by the engine's `resubmit` in
  [internal/run/engine.go](../internal/run/engine.go); covered by
  `TestResubmitUnblocksTheDependentsOfAFailedJob`,
  `TestResubmitStopsAndRerunsARunningJob` and
  `TestResubmittedJobWaitsUnfinished`.
- **CAN-11** A selected job that is running or has not started is skipped
  unless `--cancel` (the dialog's "Stop running jobs first") is given, or,
  with `--executor-option`, its next attempt has not been submitted yet
  (RUN-40); with `--cancel`, a running job is stopped and then runs again, and its stopped attempt
  reads as `resubmitted`, not `cancelled`, in `show`, `jobs`, and the Web
  UI; one that succeeds before the stop keeps its success. A job that
  succeeded, a job blocked by a failed dependency, and a job carried from
  an earlier run are skipped, each with its reason. A request that
  resubmitted or updated nothing exits 1. Covered by
  `TestResubmitStopsAndRerunsARunningJob` and
  `TestResubmitUnblocksTheDependentsOfAFailedJob`.
- **CAN-12** `--executor-option` (repeated) is appended to the job's effective
  executor options for its later attempts in this run only by default (RUN-47), including the
  next attempt of a job not submitted yet (RUN-40): the queue and
  the run's job definitions keep the job's own, which `retry` starts from,
  and the output names the `retry --use-resubmit-options` preview and the
  alternative `rotari change` commands that include the job's own options
  before the new additions: one per
  resubmitted queued command, naming an array rather than its tasks since
  `change` takes one job ID, the first with `--run-id` restoring the run
  when the queue is empty (CAN-13's hint names the requested jobs the same
  way). Running them gives the queue the options. The
  added options are kept in the run's `resubmit-options.json` and shown as
  `Resubmit options:` by `show JOB`, `resubmit_executor_options` in
  `show --json` and the Web API, and in the run page's options column. A
  job on the local executor is skipped when options are given. Tasks with
  different effective options are never submitted in one native array.
  Covered by `TestResubmitOptionsApplyToLaterAttemptsInTheRun` and
  `TestResubmitOptionsKeepTasksOutOfASharedNativeArray`.
- **CAN-13** `resubmit` acts only on the active run, and never starts a
  run. Without one, or when the run ends before it answers, it fails, naming
  the `rotari retry` command (and `rotari change` for the options) that does
  the same after the run; the Web API answers the same error. Implemented by
  `jobcontrol.Controller.Resubmit` in
  [internal/jobcontrol/resubmit.go](../internal/jobcontrol/resubmit.go) and
  the run's resubmit service in
  [internal/projectrun/resubmit.go](../internal/projectrun/resubmit.go),
  which refuses requests left when the run ends; covered by
  `TestResubmitNeedsTheActiveRun`.
- **CAN-14** Every non-preview resubmit request the run handles is appended as one JSON
  line to the run's `resubmits.jsonl`: when, its request ID and source
  (`cli` or `web`), the IDs it requested, `cancel`, its executor options,
  what it did to each job with the reason for each skip, and its error. A
  stop it asked for adds a line, with `stop`, once the stopped attempt has
  ended. Covered by `TestResubmitStopsAndRerunsARunningJob` and
  `TestResubmitOptionsApplyToLaterAttemptsInTheRun`.
- **CAN-15** `resubmit --dry-run` asks the active run for its decisions
  without asking for confirmation, even for a filtered selection. It lists
  skip reasons and, for each accepted job, the command, executor and options
  in order (effective base, earlier additions, new additions). It exits 1
  when none qualify. It never stops a job, even with `--cancel`, reopens or
  updates jobs, saves options, or writes a resubmit record. The decisions
  are not reserved for a later real request. Preview requests have a
  distinct filename so older coordinators cannot execute them. Implemented
  by [internal/state/resubmit.go](../internal/state/resubmit.go),
  [internal/projectrun/resubmit.go](../internal/projectrun/resubmit.go) and
  [internal/run/engine.go](../internal/run/engine.go); covered by
  `TestResubmitPreviewAndRetryOptions`, `TestResubmitStopsAndRerunsARunningJob`
  and `TestResubmitGivesOptionsToJobsNotSubmittedYet` in
  [conformance/02-lifecycle/resubmit_test.go](../conformance/02-lifecycle/resubmit_test.go).
- **RUN-40** With `--executor-option`, with or without `--cancel`, a
  selected job of the active run whose next attempt has not been submitted
  to its executor yet (waiting for its dependencies, a retry delay, or a
  free slot, including one queued in an executor lane) is `updated`: it is
  not stopped, gets no extra attempt, and keeps its place, and that attempt
  and its later ones in this run are submitted with the options appended to
  its own, so a repeated scalar option such as Slurm's `--partition` takes
  the new value. Whether a job has been submitted is decided under the
  dispatcher's submission lock, so a job reported `updated` is never
  submitted with the old options; a native array whose tasks' options came
  to differ is submitted per task. A job already submitted or running is
  skipped, naming `--cancel` and, for Slurm, `scontrol update` with its
  Slurm job ID. Without options, `--cancel` acts as CAN-11 says. The
  request fails (exit 1) only when no job
  was resubmitted or updated. Decided by the engine's `resubmit` in
  [internal/run/engine.go](../internal/run/engine.go) with the dispatcher's
  `UpdateUnsubmitted` and `claim` in
  [internal/run/dispatch.go](../internal/run/dispatch.go); covered by
  `TestResubmitGivesOptionsToJobsNotSubmittedYet` in
  [conformance/02-lifecycle/resubmit_test.go](../conformance/02-lifecycle/resubmit_test.go)
  and the unit tests `TestResubmitOptionsUpdateJobsNotSubmittedYet` and
  `TestUpdateUnsubmittedRacingTheSubmission`.
- **RUN-41** `change` never changes an active run: it edits the queue for
  the next run. When it changes the executor options of queued commands
  whose jobs an active run has not finished (`--run-id` restoring that run,
  or a queue holding the same commands), it warns on stderr (and in the Web
  API's `warnings`) that the run keeps its options, with one `rotari
  resubmit -b DIR -p PROJECT --run-id RUN --executor-option=...` command
  per set of new options naming every such job, so jobs waiting out a retry
  delay are included; for `--set-executor-option` (CLI-49), the new options
  are only those set, which then follow the job's own; the warning says that resubmit appends the options,
  skips jobs already submitted, and exits 1 only when none took them. A
  change of executor, or of options to none, gets a warning that resubmit
  cannot apply it. Its effect on the queue and its exit code are unchanged;
  a failure to read the active run is a warning too. Implemented by
  `activeRunExecutorWarnings` in
  [internal/queueops/active_run_note.go](../internal/queueops/active_run_note.go)
  with `jobcontrol.UnfinishedJobs`; covered by
  `TestResubmitGivesOptionsToJobsNotSubmittedYet` and the unit test
  `TestChangeOfExecutorSettingsNamesResubmitForTheActiveRun`.

## Validation and readiness

- `run`, `reset`, and `check` share the same project-state inspector. Like
  every reader of the run lock, they remove a stale local lock only after
  consistency checks pass (SAFE-11); `check` changes nothing else.
- `run` and `check` share queue loading and preflight validation: dependency
  resolution, executor names and option tokenizing, SSH target requirements,
  reserved native-array options, array range/task consistency, expanded job ID
  uniqueness, non-empty commands, environment assignments, and process-compatible
  working-directory values.
- Preflight does not execute or contact an executor and does not require local
  or remote working directories to exist.
- `check` reports a remote-host lock as unverifiable rather than probing its PID.
  In concurrent-format projects it succeeds for a valid, non-empty queue
  regardless of active/interrupted siblings, which are reported separately.
  Legacy live/interrupted projects still block until they settle and migrate.
- `check --deep` extends preflight with current-host checks. It resolves
  `/bin/sh`, the configured SSH executable, or the scheduler submit command for
  each effective executor. Local job commands are resolved through `/bin/sh`
  using the job's environment and working directory. Only local working
  directories are checked; no SSH or scheduler connection is made.

## Run orchestration and executor responsibilities

- `projectrun.Runner` ([internal/projectrun](../internal/projectrun/)) is
  the single run lifecycle for every run, regardless of executor mix. The
  run's supervisor calls it for synchronous runs (`Operations.Run` in
  [internal/supervisor/run.go](../internal/supervisor/run.go)) and
  asynchronous ones (`Operations.StartRun`) alike; the two differ only in
  whether the client stays attached:
  - `Begin`, under the project state lock, validates/migrates the project,
    writes `context.json` and the fixed command snapshot, takes
    `run-locks/<run-id>` with the supervisor's PID, registers the run and its
    lifecycle, and consumes the queue only when it was the source.
    Rollback removes only this start's records, preserving siblings and
    existing canonical history.
  - `Execute` snapshots the queue to `commands.json`, plans the selection,
    expands array plans, dispatches to executors, and writes the run summary.
  - `Finish` records the final load and finalizes only its lifecycle
    (`Finalize`, which checks that the run lock still belongs to the run), and
    removes the run lock unless it belongs to another run. The lock is removed
    even when finalization fails, so that run reads as interrupted rather
    than running. The next queue, siblings, and latest-started pointer stay unchanged.
  Covered by [internal/projectrun/lifecycle_test.go](../internal/projectrun/lifecycle_test.go)
  and [cmd/rotari/mixed_run_test.go](../cmd/rotari/mixed_run_test.go).
  Commands are enqueued by `add` and started by `run`; `run --async` returns
  once the supervisor has begun the run.
- Per-executor full-run orchestrators must not be added outside this path.
  Extend `JobExecutor` methods or `projectrun.Runner.Execute` instead.
- Run dispatch (`Dispatcher` in [internal/run/dispatch.go](../internal/run/dispatch.go))
  keeps one lane per executor for the whole run: a local concurrency lane and
  one independent lane per non-local executor. Each lane is a FIFO queue: jobs
  start in the order they became ready, which is queue order for jobs ready
  together, and a job holds a slot only while it is submitted or running, so
  a finished job's slot goes to the next queued job at once instead of after a
  whole batch. Jobs that start together still submit one after another in
  queue order, because schedulers such as Slurm order pending jobs by
  submission; only waiting for results runs in parallel. Covered by
  `TestDispatcherStartsQueuedJobsInOrder`. Array tasks that become
  ready together are still submitted as one native array without taking
  slots, unless a limit other than the run's executor-kind limits applies
  to them (RUN-38); retried tasks are submitted individually or as a sparse
  array. Jobs
  on a scheduler lane are waited on concurrently, so
  `schedulerQueryGate` in
  [internal/executor/scheduler_shared.go](../internal/executor/scheduler_shared.go)
  spaces scheduler state and accounting queries 200ms apart per process;
  reading a job's wrapper `status.json` is not gated. Covered by
  `TestDispatcherRefillsSchedulerSlotsAsJobsFinish`.
- Against real schedulers, the `TestSchedulerContainer*` tests in
  [cmd/rotari/scheduler_container_run_test.go](../cmd/rotari/scheduler_container_run_test.go)
  build rotari into the state directory mounted at `/state` and run it inside
  the Slurm, PBS, SGE, or HTCondor container of the scheduler integration workflow: an
  immediate retry, refilled concurrency slots, a timeout, `--depends-on` and
  `--depends-on-finished` after a failure, a retry of one array task, and
  function jobs of the Python client.
  They skip unless `ROTARI_SCHEDULER_CONTAINER_TEST=1`; running them also
  needs `ROTARI_SCHEDULER_EXECUTOR`, `SCHEDULER_CONTAINER`, `SCHEDULER_USER`,
  and `SCHEDULER_STATE_DIR` (the host directory mounted at `/state`), which
  [scripts/scheduler-integration.sh](../scripts/scheduler-integration.sh)
  sets after starting the container. The
  [scheduler integration workflow](../.github/workflows/scheduler-integration.yml)
  runs that script; it also runs locally, including against a downloaded LSF
  Community Edition, which CI cannot download.
- **RUN-44** A run has no concurrency limit unless one is set.
  `local-concurrency` limits local jobs and `batch-concurrency` the jobs each
  non-local executor keeps submitted; an executor's own
  `<executor>-concurrency` overrides `batch-concurrency` for it, and
  job-specific executor options remain highest priority. Each comes from the
  command line, its `ROTARI_RUN_*_CONCURRENCY` variable, or a `[run]` config
  key or its `[concurrency.run]` form (RUN-38). An unset or 0 `local-concurrency` or `batch-concurrency` is no limit,
  an unset or 0 `<executor>-concurrency` uses `batch-concurrency`, and any
  negative value is a usage error. Without a limit every ready local job
  starts and every ready scheduler job is submitted, still one after another
  in queue order. `status` and `show`
  give such an executor `limit` 0 and print `NAME=no limit`, with the
  option's source when 0 was set. The MCP `run` tool starts a run without a
  limit unless its concurrency arguments set one. Implemented by `LaneLimit`
  in [internal/executor/contracts.go](../internal/executor/contracts.go) and
  the lanes in [internal/run/dispatch.go](../internal/run/dispatch.go);
  covered by `TestRunWithoutConcurrencySettingsHasNoLimit` in
  [conformance/02-lifecycle/default_concurrency_test.go](../conformance/02-lifecycle/default_concurrency_test.go).
- **RUN-38** Concurrency limits apply at four levels, each a config table
  with the same keys: `[concurrency.global]` counts the jobs of every run
  sharing the masterdir, `[concurrency.basedir]` those of one basedir,
  `[concurrency.project]` those of one project, and `[concurrency.run]`
  those of one run. `total` limits all jobs; `local`, `ssh`, `slurm`,
  `pbs`, `lsf`, `sge`, and `condor` the jobs of that executor kind; `batch` the jobs
  of each non-local kind without its own key, counted per kind; and
  `tag.KEY` the jobs with each value of tag KEY, so jobs without the tag are
  not limited by it. Values are positive integers; a level has no limit
  unless a key is set, and all levels apply together. A job counts from its
  submission, including while the scheduler keeps it pending, until its
  result is recorded, with the tags its run's job spec had when the run
  started. The run level's executor-kind keys are the lanes RUN-44
  describes (`local-concurrency`, `batch-concurrency`, and
  `<executor>-concurrency` are their run options); its `total` and
  `tag.KEY` (`--total-concurrency`, `--tag-concurrency KEY=N`) are counted
  in the run's memory. The other levels count in a record of one file per
  counted attempt under `<masterdir>/limits/`, `<basedir>/limits/`, or
  `<basedir>/projects/<project>/limits/`, named by a hash of the attempt's
  identity. A run reads the global, basedir, and project limits at start
  (RES-39) and keeps them; it registers at a level only if that level had
  limits then, so runs started before a limit was set, and runs of older
  rotari versions, are not counted. Checking and registering hold each
  level's `limits/lock` `flock`, taken global, then basedir, then project,
  so two runs cannot both take the last slot; a self-test once per run and
  level (a second non-blocking lock of a probe file must fail with
  `EWOULDBLOCK`), or any unexpected lock error, fails the run instead of
  running unlimited. Coordinators on several hosts need a file system with
  locks coherent across hosts, as the project state lock already does. A
  job a full limit applies to is skipped where the lane picks its next job:
  it takes no lane slot and does not hold back jobs the limit does not apply
  to, and queued jobs are looked at again every few seconds, with jitter,
  since other runs free slots without telling this one. A cancel that
  reaches a held job records it cancelled at once. Under any limit other
  than the run level's executor-kind keys, array tasks are submitted one by
  one, each counted, instead of as a native array. The record is
  bookkeeping, never job state; an entry that cannot be read fails the
  submission of the job being checked with an error naming the file
  instead of running unlimited. Runs that the MCP agent profile starts
  (`rotari_start_run`) read the run level from the config of their `cwd`
  (not the MCP server's environment), and the other levels as every run does.
  The global level uses the server's startup master directory (MCP-12).
  Implemented by [internal/limits](../internal/limits/) (`record.go`,
  `gate.go`), [internal/run/limits.go](../internal/run/limits.go), and the
  lanes in [internal/run/dispatch.go](../internal/run/dispatch.go); covered
  by `TestConcurrencyLimitsHoldOnlyTheJobsTheyApplyTo` in
  [conformance/02-lifecycle/concurrency_limits_test.go](../conformance/02-lifecycle/concurrency_limits_test.go)
  and `TestMCPAgentRunsHonorConcurrencyLimits` and `TestMCPAgentUsesServerMasterDir` in
  [conformance/03-interfaces/mcp_concurrency_limits_test.go](../conformance/03-interfaces/mcp_concurrency_limits_test.go).
- **RUN-39** A job a shared limit counts stays counted until it ends, even
  if its coordinator stops. The run removes an attempt's entry once its
  result is recorded, on every exit path, and its remaining entries when it
  finishes. A coordinator that is killed, or a run stopped while its
  scheduler jobs go on, leaves its entries, because those jobs may still
  run, including a coordinator on another host whose liveness cannot be
  checked. When a limit is full, the run holding the lock first removes the
  entries whose attempt recorded a finished `status.json` and, for entries
  registered on its own host, those whose run has a summary or whose run
  directory is gone. Another host may see a run directory at another path
  or not at all, so an entry from another host is removed only on its
  attempt's recorded finished status. Any other entry stays counted until
  its run releases it or `rotari unlock` recovers its run, which removes the
  run's entries at every level and fails if it cannot. Implemented by
  `ended` and `ReleaseRun` in [internal/limits](../internal/limits/) and
  [internal/project/unlock.go](../internal/project/unlock.go); covered by
  `TestCrashedRunKeepsItsSlotsUntilUnlock` in
  [conformance/02-lifecycle/concurrency_limits_test.go](../conformance/02-lifecycle/concurrency_limits_test.go).
- **RUN-45** A job a shared limit or the run's `total` or `tag.KEY` limit
  holds shows the wait `LEVEL KEY limit (n/N)`, such as `global total limit
  (50/50)`, `basedir slurm limit (20/20)`, `project tag limit idea=foo
  (10/10)`, or `run total limit (8/8)`, in `show`, `show --json`, queue
  views, and `/api/run` (wait kind `rotari_limit`); the run level's
  executor-kind limits keep `NAME concurrency limit (n/N)`. Views read the
  record without its lock and name a limit only when the run has it and the
  count is at it; when several limits hold a job they name, as for the
  other waits, the one the dispatcher checks first: a dependency, the
  array's limit, the lane, the run's total or tag limit, then the shared
  levels from global down. A view that cannot read the record shows the
  other reasons instead of failing. `rotari status` prints under `Limits:`
  one line per level that has limits, with each limit, its current count
  (tag values with running jobs), and the files that set it, and
  `status --json` gives them in `limits` (`global`, `basedir`, and
  `projects` by name, each with `limits`, `running`, `sources`, `record`,
  and `error`). Implemented by [internal/runview/wait.go](../internal/runview/wait.go),
  `Holding` and `Current` in [internal/limits/view.go](../internal/limits/view.go),
  and [cmd/rotari/status.go](../cmd/rotari/status.go); covered by
  `TestConcurrencyLimitsHoldOnlyTheJobsTheyApplyTo`.
- The former Slurm-only orchestration path was removed because it duplicated this
  responsibility and became dead after the shared execution path replaced it.
- `JobExecutor` is the scheduler boundary. Implementations share lifecycle and
  result semantics where supported; scheduler metadata belongs in the job's run
  directory.
- Polling executors persist normalized scheduler state in
  `scheduler_status.json`, with the scheduler's `reason` for not starting the
  job (Slurm `%r`, PBS `comment`) from the last answered queue query, made one
  line and cut at 200 characters. Read projections use it without querying
  schedulers directly.
- Polling executors also append to the attempt's `scheduler_events.jsonl`
  each failed submit command (COORD-8), each change in a queue or accounting
  query's outcome (state, `missing`, or the error with the command's output)
  and, last, where the result came from
  (`wrapper`, `accounting`, `queue`, or `unavailable`). Repeated queue/accounting
  outcomes add no line; repeated submission failures do. Error text is
  bounded to 1000 bytes plus an ellipsis, and the file stops growing after
  reaching 256 KiB. Submission reports a log-write or size-limit failure
  instead of continuing without a record; polling diagnostics remain
  best-effort. It is evidence for diagnosing
  scheduler problems; no reader derives job state from it. Covered by
  `TestSchedulerEventsRecordQueueOutageAndRecovery` and
  `TestSchedulerEventsRecordEachResultSource` in
  [internal/executor/scheduler_events_test.go](../internal/executor/scheduler_events_test.go).
- When a job ends without a wrapper result, as one cancelled while pending
  does, its result comes from scheduler accounting. For Slurm, only
  `COMPLETED` gives exit code 0: `CANCELLED by UID` with `ExitCode 0:0`
  records exit code 1 and error `cancelled`. `ExitCode 0:N` for a signal number
  N records 128+N, as a shell would report it, and a nonzero code wins over the
  signal; `0:N` for any other N, such as `OUT_OF_MEMORY` with `0:125`, records
  exit code 1. PBS's `Exit_status` of 256+N also records 128+N, except for a
  job deleted while running, which keeps the recorded status. Covered by
  `TestPBSAccountingReadsTorqueAndOpenPBSRecords` in
  [internal/executor/pbs_test.go](../internal/executor/pbs_test.go) and
  `TestWaitSlurmJobFailureBoundariesWithFakeSlurm` in
  [internal/executor/slurm_test.go](../internal/executor/slurm_test.go).
  Only an ended sacct state (`COMPLETED`, `FAILED`, `CANCELLED`, `TIMEOUT`,
  and the like) is a result. A state such as `RUNNING`, `PENDING`, or
  `REQUEUED`, which sacct reports when squeue cannot show the job, for example
  because slurmctld is overloaded, is recorded in `scheduler_status.json` and
  waiting continues. If all three sources fail to establish the outcome of
  a Slurm attempt, it finishes tracking as `unknown`, does not count as a
  confirmed job failure, and is not automatically retried. The accounting
  wait for a job without a queue entry, accounting result, or wrapper
  status starts again whenever the
  queue or accounting shows the job, so it never carries over from an earlier
  query failure, and it starts and ends only on polls where the queue
  answers that it no longer holds the job (DUR-11): a failed queue query
  neither starts nor ends it. A job squeue still shows in an ended state,
  such as `FAILED`, waits the same way: the wrapper's status or accounting,
  which keep the real exit code and hosts and which an NFS attribute cache
  or slurmdbd can delay, settles it when either appears within the wait,
  and the squeue state only once the wait is over, even if squeue has
  forgotten the job by then, unless it showed the job active again after
  that state
  (`TestWaitForSchedulerResultWaitsForTheWrapperAfterATerminalQueueState`,
  `TestWaitForSchedulerResultKeepsATerminalQueueStateTheQueueForgets`). Covered by
  `TestWaitSlurmJobKeepsWaitingWhileAccountingReportsActive`,
  `TestWaitSlurmJobKeepsWaitingWhileSlurmCommandsFail`, and
  `TestSlurmJobStateReadsInvalidJobIDAsLeftQueue` in
  [internal/executor/slurm_test.go](../internal/executor/slurm_test.go) and
  `TestWaitForSchedulerResultRestartsAccountingWaitAfterQueueReportsJob`,
  `TestWaitForSchedulerResultKeepsWaitingThroughQueryFailures`, and
  `TestWaitForSchedulerResultCompletesAccountingWaitOnlyWhenQueueAnswers` in
  [internal/executor/scheduler_shared_test.go](../internal/executor/scheduler_shared_test.go).
  For PBS, the exit status is read from `qstat -xf` as Torque's
  `exit_status` or OpenPBS's `Exit_status`, and OpenPBS substate 91, a
  deleted job, records error `cancelled` and a non-zero exit code even
  without an exit status. Covered by
  `TestPBSAccountingReadsTorqueAndOpenPBSRecords` in
  [internal/executor/pbs_test.go](../internal/executor/pbs_test.go) and, with
  job history on, `TestSchedulerContainerJobDeletedInQueueFails`.
  Grid Engine's `qacct` keeps no record of a job that never started. An SGE
  job that leaves the queue having been seen only as pending, whose wrapper
  never wrote a status, and that has no accounting record when the accounting
  wait ends records a non-zero exit code and an error saying it left the Grid
  Engine queue before it started, probably deleted while queued, instead of
  the unavailable error; its `scheduler_events.jsonl` result source is still
  `unavailable`. Covered by
  `TestWaitForSchedulerResultReportsJobThatLeftQueueBeforeStarting` in
  [internal/executor/scheduler_shared_test.go](../internal/executor/scheduler_shared_test.go)
  and `TestSchedulerContainerJobDeletedInQueueFails`.
  A job rotari cancels reads as cancelled (CAN-5) even when the scheduler
  keeps no accounting for it, as PBS without job history does: the cancel
  records its marker before asking the scheduler to delete the job, in
  `Controller.CancelJobs` in
  [internal/jobcontrol/jobcontrol.go](../internal/jobcontrol/jobcontrol.go).
  Covered by `TestCancelJobsCancelsOwnedAndMarksUnsubmittedJobs` in
  [internal/jobcontrol/jobcontrol_test.go](../internal/jobcontrol/jobcontrol_test.go)
  and, against real schedulers, by
  `TestSchedulerContainerCancelledPendingJobReadsAsCancelled` in
  [cmd/rotari/scheduler_container_run_test.go](../cmd/rotari/scheduler_container_run_test.go),
  and by `TestWaitForSchedulerResultUsesCancelMarkerWhenSchedulerForgetsJob`
  in [internal/executor/scheduler_shared_test.go](../internal/executor/scheduler_shared_test.go).
- Repeated scheduler queue or accounting query failures use a shared
  per-process exponential polling backoff, capped at 30 seconds. A successful
  query restores the normal polling interval; wrapper `status.json` remains an
  independent terminal-result source throughout the backoff, which has no
  limit: query failures alone never fail a job (DUR-11). An answer that the
  scheduler no longer knows the job is not a failure (PBS and LSF purge
  ended jobs). Covered by `TestPBSJobStateReadsUnknownJobAsLeftQueue` in
  [internal/executor/pbs_test.go](../internal/executor/pbs_test.go) and
  `TestLSFJobStateReadsJobNotFoundAsLeftQueue` in
  [internal/executor/lsf_test.go](../internal/executor/lsf_test.go).
- Scheduler submission uses the same per-process timing boundary. Explicit
  controller or transport failures, an unreadable scheduler configuration
  file, and a submit command that `PATH` names but cannot reach retry six
  times by default, after 1, 2, 4, 8, 16, and 30 seconds (COORD-8); a run's
  `--<executor>-submit-retry-limit` changes the count. Each failure is saved
  in the attempt's `scheduler_events.jsonl` with its retry decision,
  independently of supervisor stdout, and a failure that outlasts its retries
  says how many it had and which option allows more. Permanent
  configuration or authorization errors, and a submit command that is not
  installed, do not retry. Timeouts and submit responses without a usable
  native job ID are ambiguous and must not be retried automatically because
  the scheduler may have accepted the job.
- Each scheduler has an independent per-process submit gate with a 100ms
  minimum interval. The gate applies to ordinary submissions, native arrays,
  and retry attempts, but does not coordinate across rotari processes.
- Per-run executor settings can raise the scheduler-specific submit interval
  and change the transient-submit retry limit. Settings are copied into an
  immutable executor instance for the run, so one server process cannot mutate
  the registered executor policy of another run.
- Scheduler display names may offer inspection commands, but must not be the
  only way to locate state. `jobcontrol.Controller.Control` also writes
  `scheduler_status.json` immediately after successful suspend/resume calls,
  including for executors whose `Wait` loop does not poll that file.
- Task wrappers normalize scheduler-specific task indexes into
  `ROTARI_ARRAY_TASK_ID` and related `ROTARI_ARRAY_*` variables. Job wrappers
  expose stable run, project, job, directory, working-directory, and
  executable-path variables prefixed with `ROTARI_`.
- Slurm supports native sparse arrays, so a selected task list such as
  `1,3,4` is submitted as `sbatch --array=1,3,4`. Other scheduler executors
  use native arrays only for complete ranges and submit sparse selections as
  independent jobs.
- `QueuedCommand.Environment` stores user-supplied `KEY=VALUE` entries from
  `--env`. Values are passed to every executor and copied into run snapshots.
  Generated `ROTARI_*` variables override user values, and invalid names are
  rejected at every queue mutation boundary.
- `QueuedCommand.WorkingDirectory` is copied into each expanded `JobSpec` and
  applied before commands start by local, SSH, Slurm, PBS, and LSF executors.
  An SSH path is resolved on the remote host, not from local `context.json`.
- The SSH executor treats its first executor option as the target host and the
  rest as `ssh` options. It records output and final status locally and does not
  require the remote host to mount the run directory. Once the local `ssh`
  process has started, it records the attempt's `status.json` as running on
  the target host, so `show`, `jobs`, and the Web UI read the job as
  `running (recorded)`, as they read a local job; the phase covers the
  connection as well as the remote command. It starts each command in a
  remote process group and records the PID plus Linux `/proc` start time under
  an owner-only runtime directory keyed by a random token. Cancellation opens
  another SSH connection and signals the group only when the current process
  start time and group ID match the recorded values. Its native ID remains the
  local SSH process ID for in-process waiting; legacy jobs without remote
  metadata can only cancel that local SSH process while the supervising rotari
  process remains alive.

## External integrations

- **NOT-1** Notifications are configured only by `notifications.toml`, resolved from the
  first scope that has one: project, then basedir, then the global config
  directory. Scopes are not merged. `ROTARI_WEBHOOK_URL` overrides
  `webhook.url` so the endpoint can stay out of the file. A run resolves its
  webhook settings when it starts and snapshots the file with its other
  configs, so editing the file mid-run does not change that run.
- `webhook.job_failure`, `webhook.job_success`, `webhook.run_failure`, and
  `webhook.run_success` select which events are sent; a run is a success when
  its exit code is 0, and any other run, including a cancelled one, is a
  failure. Jobs report only their final result, so retried attempts, blocked jobs, and jobs cancelled before
  they start are reported once. Events that occur within ten seconds of the
  first pending event are sent as one `POST`, and a run's completion flushes
  the pending batch immediately. `webhook.fields` selects the reported fields
  from the shared vocabulary ([implementation](../internal/notification/payload.go),
  [tests](../internal/notification/event_test.go)) and `webhook.max_jobs`
  bounds the listed jobs. When `webhook.web_url` is set to the root of a
  `rotari web` server, the selected `link` field opens the matching run under
  its own basedir's route, so one global or basedir file links runs of any
  basedir, and, for job events, focuses that job in the Web UI;
  service-specific encoders provide a clickable link. `webhook.format`
  selects the generic rotari JSON
  payload or a supported service-specific payload. Delivery errors are warnings
  and do not change run status; rotari keeps no delivery ledger and does not
  retry.
- **NOT-2** Each run also records every batch above, before any channel's
  event selection and whatever its Webhook settings, under the master
  directory its process resolves: one file per run,
  `<masterdir>/notifications/<run-id>.jsonl`, appended by that run's
  process (or an interruption observer under NOT-4), one JSON record per line written
  in a single write. A record keeps the run's basedir, project, run ID, and
  each event's values of the shared field vocabulary, never the job's
  environment or executor options. A record that cannot be written is a
  warning and does not change the run's result. A run file whose last write
  is more than 10 days old is not read and is removed by a later append. The
  Web inbox (WEB-21) shows these records. A run whose process stops before
  finalizing reports no completion, and `unlock` recovering it reports
  nothing (SAFE-15). Implemented in
  [notificationlog](../internal/notificationlog/log.go) and
  [notifydelivery](../internal/notifydelivery/manager.go); covered by
  `TestWebInboxShowsNotificationsRecordedWhileClosed`.
- **NOT-3** `rotari notifications [PROJECT]` lists run notifications and
  explicit sticky messages oldest first, rendered as the Web inbox renders them
  (`notificationlog.Entries`, shared with WEB-21), of every state directory
  known to the master directory or only the one `--basedir` names, and of one
  project when `PROJECT` or `--project-name` names it (not both; a name with
  `/` or `\` is refused). `--since DURATION` (default `1d`) bounds the
  records' age. It leaves out records whose bell is off (NOT-13), saying on
  stderr how many. It reads the inbox's read cursor of each entry's basedir
  (WEB-21), marks the entry unread after it, and lists only those with
  `--unread`, but never writes the inbox state. `--json` prints `created_at`,
  `id`, `basedir`, `project`, `run_id`,
  `title`, `body`, and `unread`, with `page` for a sticky message (whose
  `run_id` is empty); an unreadable record is a warning on stderr.
  Implemented in [notifications.go](../cmd/rotari/notifications.go); covered
  by `TestNotificationsListRecordedNotificationsWithoutReadingThem`.
- **NOT-4** A run whose coordinator stopped without finishing it is
  reported once as `run.interrupted`. A coordinator receiving SIGTERM reports
  its own run. Otherwise a checker of the coordinator list (NOT-9) on the
  coordinator's host and in its PID namespace finds the listed process gone
  by its PID and start time, and then inspects the run's project with
  `project.Inspect` under the shared state lock, leaving a busy project to
  its next check. Only the interrupted classification (SAFE-1), not a stale
  heartbeat or stop record alone, permits detection; a run that finished or
  was removed only leaves the list. Whoever first takes the run's
  `interrupted` claim, an `O_EXCL` file beside its list entry, records one
  `run.interrupted` event in its master directory's notification file and
  delivers it, and the entry and its claims are then removed, so neither a
  later checker nor another master directory reports it again. A checker
  that finds the entry removed while it claims records and delivers the
  event only if the notification file does not hold it for that coordinator
  generation, so checkers racing at once neither lose nor repeat it.
  The event carries the run's identity, `run_status: interrupted`, and the
  recorded explanation and recovery hint of DUR-13, without execution
  probes or invented execution counts, exit codes, or success/failure
  totals (CLI-40). `run_failure` selects it;
  the inbox titles it "rotari: run interrupted".
  The signal handler delivers the saved `[command]` and Webhook within its
  shutdown budget (NOT-8); a checker starts the `[command]` detached
  (NOT-10) and never sends the Webhook. A failed or killed sender is not
  retried: the claim precedes external delivery, so this is at-most-once
  invocation, not guaranteed delivery. Runs whose coordinator an older
  rotari started are not listed (their context has no `coordinator.listed`);
  until they end, `show` (except queue-only views), `info`, `check`,
  `lineage`, `wait`, a new run/retry, MCP starts, and `rotari web` (its
  basedir and registered basedirs, at startup and every 30 seconds) inspect
  their resolved projects for them as before, claiming through the
  notification file's once-only record, which lasts its ten-day retention,
  and deliver detached. `jobs`, `runs`, and `projects` no longer inspect
  projects. Missing projects are skipped without warnings or creation.
  Inspection and delivery errors are warnings (the Web watcher logs when an
  error appears or changes).
  Implemented in [runwatch](../internal/runwatch/check.go) and
  [coordinator_stop.go](../cmd/rotari/coordinator_stop.go); covered by
  `TestCoordinatorSIGTERMExplainsInterruptedRun`,
  `TestReaderReportsKilledCoordinatorOnce`,
  `TestKilledCoordinatorIsReportedOnceAcrossCheckers`,
  `TestMCPServersReportKilledCoordinators`,
  `TestWebRecordsInterruptedRunsOnce`, and
  `TestWebOnFreshBasedirDoesNotWarnAboutInterruptedRuns`, and runwatch's
  `TestCheckerReportsADeadLocalCoordinatorOnce` and
  `TestCheckerReportsARunRemovedBeforeItsClaim`.
- **NOT-6** While a run is active, its coordinator rewrites `heartbeat.json`
  in the run directory when the run starts and every 30 seconds until it
  finishes: a sequence number that changes with every beat, the
  coordinator's clock, and its host, PID, and PID namespace. The file is
  replaced through a rename, so readers see whole beats; a failed write is
  reported on the coordinator's log when writing starts to fail and when it
  recovers, and never stops the run. A run directory removed meanwhile is
  such a failure, and no beat makes it again
  (`TestHeartbeatDoesNotMakeARemovedRunDirectoryAgain`). A checker of the
  coordinator list (NOT-9) on another host or PID namespace than a listed
  coordinator cannot settle its death. It reads the run's heartbeat and
  keeps, per checking host and beside the run's entry, the sequence number
  it last saw change and when, by its own clock, so clocks that differ
  between hosts do not matter. Once the number has not changed for 6
  minutes (ten beats plus NOT-7's minute) by that host's clock, the first
  checker to claim the occurrence records `run.unresponsive` and delivers it
  detached to the saved `[command]` (NOT-10), never the Webhook; when the
  number moves again, `run.responsive` (`run_status` `running`) follows the
  same way. Each (run, event kind, occurrence) is delivered once: a run may
  go unresponsive, recover, go unresponsive again, and then be found dead.
  The events carry the run's project, ID, name and start time, the
  heartbeat's host and time, and, for `run.unresponsive`, `run_status`
  `unresponsive`, `silent_seconds`, and a `message`, rendered whatever
  fields are chosen: no heartbeat from that host for that long, that the
  coordinator's death is not established, how to check (`ssh HOST ps -p
  PID`, and the allocation's `squeue -j`, `qstat`, `bjobs`, or `qstat -j`
  when the coordinator ran in one), and not to unlock or resubmit on that
  notice alone. `run_failure` selects both; the inbox titles them "rotari:
  run unresponsive" and "rotari: run responsive again". A stale heartbeat
  proves nothing: the events never change the run, its lock, or what
  `unlock` requires (SAFE-16). A run whose metadata no longer records it
  running or cancelling leaves the list. A run without `heartbeat.json` is
  never reported; one that cannot be read or decoded is a check warning
  that names it. For an unlisted remote run (NOT-4), `rotari web` keeps its
  older pass: during the passes of NOT-4 it remembers each such run's
  sequence number and when, by its own clock, it last saw it change, and
  records one `run.unresponsive`, for the Web inbox and
  `rotari notifications` only, once it has seen the number unchanged for 5
  minutes, unless the run's notification file already has one; a server
  that starts waits 5 minutes before it can report a run. Implemented in
  [heartbeat.go](../internal/projectrun/heartbeat.go),
  [state/heartbeat.go](../internal/state/heartbeat.go), and
  [runwatch](../internal/runwatch/check.go); covered through the binary by
  `TestOtherHostCoordinatorGoesUnresponsiveThenResponsive` and
  `TestWebWaitsForAStoppedRemoteHeartbeat` (the heartbeat a run writes, and
  no report within 5 minutes) and, with an injected clock, by runwatch's
  `TestCheckerReportsAnUnresponsiveRemoteCoordinatorPerOccurrence` and
  `TestWatcherReportsARemoteRunWhoseHeartbeatStopped`.
- **NOT-8** A `[command]` section in the `notifications.toml` a run started
  with makes the run's coordinator run `argv`, without a shell, once for each
  batch of the run's events that the section's filters select (by default
  once, when the run ends), on its host and in the directory `run` was
  started in. The batch is on stdin as the Webhook's generic JSON, and
  `ROTARI_EVENT`, `ROTARI_PROJECT`, `ROTARI_RUN_ID`, and for a run's end
  `ROTARI_RUN_STATUS` and `ROTARI_EXIT_CODE` are in its environment, with
  the run's absolute basedir as `ROTARI_BASEDIR` and its project as
  `ROTARI_PROJECT_NAME`, replacing values the coordinator inherited. The
  environment never holds `ROTARI_WEB_AUTH_TOKEN` or `ROTARI_WEBHOOK_URL`,
  nor the variables that describe a rotari job (a job's own ID, attempt ID,
  name, directories, label file, resource counts, and array task) that a
  coordinator started inside one inherited. The coordinator waits for it up to `timeout` (default 5 minutes, at most 10),
  then kills its process group. On SIGTERM, stop recording and selected interruption
  notifications have a shared ten-second shutdown budget, regardless of a
  longer command timeout; command and Webhook delivery run concurrently.
  For `run.interrupted`, `ROTARI_RUN_STATUS=interrupted` and
  `ROTARI_EXIT_CODE` is unset, including when the parent inherited it; for
  `run.unresponsive` and `run.responsive` (NOT-6), `ROTARI_RUN_STATUS` is
  `unresponsive` or `running`. The signal handler or the checker that claims
  the event invokes the saved command once under NOT-4 and NOT-6; a checker
  starts it detached (NOT-10) with its own environment, less the variables
  above, in the original run's working directory. A context with no
  notification snapshot uses defaults, not a command configured after the
  run started.
  Interrupted payloads include the DUR-13 explanation and recovery even
  when those details are not among the selected fields.
  Its outcome, and at most 256 KiB of its output per run, are appended to
  `notify-command.log` in the run directory, which names the program but
  not its arguments and, past 1 MiB, is moved to `notify-command.log.1`
  before the next write; neither its failure nor its time-out changes the
  run's result. The coordinator's other delivery warnings, such as a
  Webhook that fails or settings it cannot load, go to the same log, to the
  project server's `server.log`, and to the run's progress journal (RUN-36),
  where `show`, `wait`, the Web run page, and `bug-report` list them. A `[command]` section without a program
  in `argv`, an argument holding NUL, a non-positive, unparsable, or over-10-minute
  `timeout`, or an unknown key is a configuration error. The Web API reports whether a command is set and the
  section's other settings, never `argv`. A save through it, which needs
  control, keeps the file's `argv` unless it asks to replace it; it then
  sets the new `argv`, or removes the section when that is empty, and
  refuses the section's settings without a program. Implemented in
  [notification/config.go](../internal/notification/config.go),
  [notifydelivery/command.go](../internal/notifydelivery/command.go),
  [coordinator_stop.go](../cmd/rotari/coordinator_stop.go), and
  [webui.go](../internal/webui/webui.go); covered by
  `TestNotificationCommandRunsWhenARunEnds` in
  [conformance/02-lifecycle/notify_command_test.go](../conformance/02-lifecycle/notify_command_test.go)
  plus `TestCoordinatorSIGTERMExplainsInterruptedRun`,
  `TestCoordinatorNotificationHasTenSecondDeadline`, and
  `TestReaderReportsKilledCoordinatorOnce` in
  [conformance/04-coordination/coordinator_death_test.go](../conformance/04-coordination/coordinator_death_test.go),
  and `TestWebSetsButNeverRevealsTheNotificationCommand` in
  [conformance/05-web/notify_command_config_test.go](../conformance/05-web/notify_command_config_test.go).
- **NOT-9** A run's coordinator lists itself in its master directory once
  its run is accepted: `<masterdir>/coordinators/<run-id>.json` names the
  basedir, project, run ID, host, PID namespace, PID and process start time,
  and the allocation it runs in, with a `<run-id>.d` directory beside it for
  the run's once-only claims and per-host heartbeat observations; the run's
  context records `coordinator.listed`. The coordinator keeps rewriting the
  run's `heartbeat.json` (NOT-6) and removes the entry when the run is
  finalized, or after reporting its own interruption (NOT-4). Every
  `rotari` command a person or agent runs checks the default master
  directory's list at its start, whoever started the listed runs, except
  internal `__*` commands (the project server, detached delivery, the job
  wrapper and its log helper), `completion`, `--help`, `version`, and any
  command inside a rotari job (`ROTARI_RUN_DIR` or `ROTARI_JOB_ID` set),
  such as one an array task runs. A command skips the check when this host
  checked within the last 30 seconds by its own clock, as a per-host stamp
  beside the entries records; the stamp is rewritten by write and rename
  without a lock, so parallel commands never wait for each other, and a
  master directory where no coordinator was ever listed costs one `stat`.
  `rotari web` (each of its master directories) and `rotari mcp` (stdio and
  `--listen`) check at start and every 30 seconds instead. An entry, list,
  or heartbeat that cannot be read is a warning on stderr that names it,
  never written to `--json` stdout and never skipped silently, at most once
  per check (the servers warn when a problem appears or changes).
  Implemented in [runwatch](../internal/runwatch/coordinators.go) and
  [coordinator_check.go](../cmd/rotari/coordinator_check.go); covered by
  `TestKilledCoordinatorIsReportedOnceAcrossCheckers`,
  `TestJobsAndCommandLoopsDoNotCheckTheCoordinatorList`,
  `TestOtherHostCoordinatorGoesUnresponsiveThenResponsive`,
  `TestReaderReportsKilledCoordinatorOnce`, and
  `TestMCPServersReportKilledCoordinators`, and runwatch's
  `TestDueRateLimitsChecksPerHost` and `TestCheckerReportsAnUnreadableEntry`.
- **NOT-10** A command or server that finds a stopped run (NOT-4) or an
  unresponsive or responsive one (NOT-6) records the event and starts its
  delivery to the run's saved `[command]` in a separate `rotari __notify`
  process in its own session, and returns without waiting for it; the
  event reaches that process through an unlinked file on stdin. The process
  runs the command under NOT-8's rules, up to its timeout, and writes its
  own failures to the run's `notify-command.log`. Implemented in
  [notifydelivery/detach.go](../internal/notifydelivery/detach.go); covered
  by `TestReaderDoesNotWaitForTheNotificationCommand`.
- **NOT-11** A run's config snapshot keeps its `notifications.toml` with the
  command's `argv` and the Webhook URL replaced by `<redacted>`, in the
  canonical form the Web UI writes; the whole file is kept as
  `notifications.private.toml` in the run directory, mode 0600, which only
  delivery reads. `/api/config?run_id=` and static exports serve the
  redacted form, also for runs whose snapshot predates redaction, and an
  unparsable snapshot not at all. A run with a redacted snapshot and no
  private copy fails to load its notification settings with an error,
  never falling back to defaults. A Webhook failure is reported without
  its URL. The Web save rule for `argv` (NOT-8) is
  `notification.ApplyCommandSave`. Implemented in
  [notification/config.go](../internal/notification/config.go),
  [projectrun/context.go](../internal/projectrun/context.go), and
  [notifydelivery/settings.go](../internal/notifydelivery/settings.go);
  covered by `TestWebSetsButNeverRevealsTheNotificationCommand`.
- **NOT-12** `run` and `retry` take `--notify always|never`, from the command
  line alone, kept in the run's context, so that `continue` and a checker of
  the run (NOT-4, NOT-6) follow it. `always` sends every event of the run
  itself to the inbox, the Webhook when one is configured, and the `[command]`
  when it is, whatever they select, and leaves job events to them; `never`
  sends none of the run's or its jobs' events. Another value is refused.
  Implemented in [notification/event.go](../internal/notification/event.go)
  (`Includes`); covered by `TestRunNotifyOverridesTheSettings` in
  [run_notify_test.go](../conformance/05-web/run_notify_test.go).
- **NOT-13** Every basedir and every project has a notification bell, on
  unless switched off (WEB-106). While a project's own bell or its basedir's
  is off, none of its notifications reaches the inbox, `rotari
  notifications`, the desktop, the Webhook, or the `[command]`, also for a
  run started with `--notify always` (NOT-12) and for interrupted and
  unresponsive runs (NOT-4, NOT-6). Its runs still write their records
  (NOT-2). An explicit sticky message follows the bell of the project it
  names, else its basedir's. The bells that are off are kept in
  `<masterdir>/notifications/muted.json`, changed under a lock, and read at
  each delivery and each listing, not when a run starts, so switching one
  also affects active runs; what was not sent is not sent later. A process
  that resolves another master directory does not see them. When the file
  cannot be read, delivery goes ahead with a warning in the run's
  `notify-command.log`, and the inbox and `rotari notifications` report the
  error. Deleting a project turns its bell back on. Implemented in
  [notificationlog/muted.go](../internal/notificationlog/muted.go) (`Mutes`)
  and [notifydelivery/muted.go](../internal/notifydelivery/muted.go); covered
  by `TestNotificationBellsStopEveryChannel`,
  `TestDeletingAProjectForgetsItsBell`, and `TestBellsStopEveryDelivery`.
- **NOT-7** A running run whose lock names another host or PID namespace,
  and whose heartbeat's own time is at least 6 minutes (NOT-6's 5, plus a
  minute for clock skew) before the reader's clock, is marked where its
  lifecycle is shown: `show` and `runs` print `running (no heartbeat from
  HOST for Nm)`, their `--json` and the Web `/api/project` and `/api/run`
  keep `lifecycle` `running` and add `heartbeat_warning` with the same text,
  and the Web run list and run page show it as a warning beside the
  lifecycle. A heartbeat that cannot be read or whose time does not parse is
  marked `heartbeat unreadable: ...`. A local run, a run without a heartbeat,
  and a run that beat recently are not marked. The mark is computed when the
  view is read, needs no `rotari web`, and, like NOT-6, proves nothing and
  changes nothing. The rule is `runview.HeartbeatWarning` in
  [heartbeat.go](../internal/runview/heartbeat.go), used by every view;
  covered by `TestStaleRemoteHeartbeatIsShownBesideRunning` and runview's
  `TestHeartbeatWarningOnlyForAStaleRemoteRun`.
- Failure diagnosis is local and rule-based. It evaluates a failed job's
  recorded scheduler error and configured log against a fixed set of documented
  signatures after case, ANSI-escape, and whitespace normalization. It makes no
  network request and reports only matched signatures, each citing its latest
  matching line, ordered from the latest evidence to the earliest with the
  scheduler error treated as later than the log; the generic Python-exception entry is
  dropped when a specific rule explains the same line
  ([rules.go](../internal/diagnose/rules.go),
  [rules_test.go](../internal/diagnose/rules_test.go)). When
  a failed run is finalized, the analysis is saved on its `summary.json` result
  as an informational snapshot; it never affects run status, retry planning,
  dependency resolution, or scheduler control. `diagnosis_status` records
  `matched`, `no_match`, or `unavailable` (with the reason in
  `diagnosis_note`), and `diagnoses` lists only recognized diagnoses.
  When the output was read, `last_output_line` saves its last nonblank line,
  without ANSI escapes, text a carriage return overwrote, or the lines that
  shortening and stream separation add.
  `diagnosis_rules` is a hash of the rule definitions and matcher revision;
  saved analyses are never recomputed, and `show`, `report`, and the Web UI
  mark a matched or no-match analysis whose hash differs from the current
  rules as produced by earlier rules. Results saved before these fields existed
  are converted when decoded: a lone no-match or unavailable entry becomes the
  status, and they carry no rules hash
  ([analysis.go](../internal/diagnose/analysis.go),
  [analysis_test.go](../internal/diagnose/analysis_test.go),
  [job_result_test.go](../internal/model/job_result_test.go)). `showJob`
  reads the saved analysis for CLI job detail. The Web UI shows `Diagnosis`
  on failed jobs and enables it as soon as the job's final analysis is
  recorded, even while the run continues (DUR-5). A failed attempt awaiting
  retry has no final analysis and the control stays disabled.
- **NOT-5** A failed job needs no recognized output of its own to be diagnosed.
  The lines that the job wrapper's shell reports when the command is missing or
  dies by a crash signal are recognized. When nothing in the error or log is,
  exit code 127 or a 128+N code that names a signal rule gives that rule's
  diagnosis, citing `exit code N`, except for a cancelled job, so saved results,
  failure groups, and `--filter-diagnosis` agree. Other unrecognized failures
  stay `no_match`. The failure kind `signal` still reads the exit code, whatever
  the diagnosis. Implemented in
  `diagnose.DiagnoseDefault`; covered by `TestFailuresWithoutOutputAreDiagnosed` in
  [conformance/03-interfaces/failure_groups_test.go](../conformance/03-interfaces/failure_groups_test.go).
  For failed Slurm attempts, completion may also save bounded `sacct`
  allocation and step memory evidence. An exact `OUT_OF_MEMORY` state can
  diagnose a failure without logs; exit 137 or RSS alone cannot. `MaxRSS` is
  compared with `ReqMem` only for supported values with a per-node request.
  The evidence is informational and does not change the scheduler result.
  Covered by `TestSlurmOutOfMemoryAccountingAppearsInFailureDiagnosis` in the
  same conformance file.
