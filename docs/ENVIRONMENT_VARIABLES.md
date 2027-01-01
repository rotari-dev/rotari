# Environment variables

The table below is generated from `rotari schema --json`.

Column meanings:

- **CLI default**: the variable can provide the corresponding CLI option's default value.
- **Job**: the variable is available to commands executed as jobs.
- **Array**: the variable is available to array task commands.
- **Description**: what the variable controls or represents.

`rotari env` prints the same definitions together with whether each variable
is currently set.

Every CLI option has a corresponding environment variable unless its CLI
reference entry says **CLI only**. The option's exact variable is shown in the
CLI reference; by default, names use `ROTARI_<COMMAND>_<OPTION>` with uppercase
letters and hyphens converted to underscores. Shared options may keep a
documented variable name used across commands.

For options available from the CLI, environment, and configuration, values are
resolved in this order: explicit CLI value, environment variable, configuration
values, then built-in default. Ordinary files merge global → cwd workspace →
basedir → project; command sections then override root values. `--config FILE`
replaces automatic discovery with that file. Environment overrides are not
included in the saved merged file-config snapshot. See
[Configuration](CONFIGURATION.md#configuration-files).

A value the option cannot use, such as `ROTARI_RUN_RETRY=lots`, is an error
naming the variable, even when the command line gives the option. An empty
variable leaves an option with a boolean, number, duration, or fixed set of
choices unset; a plain string option takes the empty string.

<!-- BEGIN GENERATED ENVIRONMENT REFERENCE -->

| Variable | CLI default | Job | Array | Description |
| --- | --- | --- | --- | --- |
| `ROTARI_BASEDIR` | yes | yes | yes | State directory; --basedir default. |
| `ROTARI_PROJECT_NAME` | yes | yes | yes | Project name; --project-name default. |
| `ROTARI_MASTERDIR` | yes | no | no | Server registry directory; --masterdir default. |
| `ROTARI_RUN_ID` | yes | yes | yes | Current run ID; --run-id default. |
| `ROTARI_JOB_ID` | yes | yes | yes | Current job ID; --job-id default. |
| `ROTARI_ATTEMPT_ID` | no | yes | yes | Current job attempt ID. |
| `ROTARI_JOB_NAME` | yes | yes | yes | Current job name; --job-name default. |
| `ROTARI_EXECUTOR` | yes | yes | yes | Current executor; --executor default. |
| `ROTARI_EXECUTOR_OPTIONS` | yes | yes | yes | Default scheduler executor options. |
| `ROTARI_RUN_NAME` | yes | yes | yes | Run name; --run-name default. |
| `ROTARI_ACTOR` | yes | no | no | Who starts runs, such as an agent's name; --actor default and the actor of runs started through MCP. |
| `ROTARI_RUN_LOCAL_CONCURRENCY` | yes | yes | yes | Local worker limit, 0 for none; --local-concurrency default. |
| `ROTARI_RUN_BATCH_CONCURRENCY` | yes | yes | yes | Non-local submission limit, 0 for none; --batch-concurrency default. |
| `ROTARI_RUN_SSH_CONCURRENCY` | yes | no | no | SSH worker limit; --ssh-concurrency default. |
| `ROTARI_RUN_SSH_OPTIONS` | yes | no | no | SSH dispatch options; --ssh-options default. |
| `ROTARI_RUN_SLURM_CONCURRENCY` | yes | no | no | Slurm worker limit; --slurm-concurrency default. |
| `ROTARI_RUN_SLURM_OPTIONS` | yes | no | no | Slurm dispatch options; --slurm-options default. |
| `ROTARI_RUN_SLURM_SUBMIT_INTERVAL` | yes | no | no | Slurm submit interval; --slurm-submit-interval default. |
| `ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT` | yes | no | no | Slurm transient submit retry limit; --slurm-submit-retry-limit default. |
| `ROTARI_RUN_PBS_CONCURRENCY` | yes | no | no | PBS worker limit; --pbs-concurrency default. |
| `ROTARI_RUN_PBS_OPTIONS` | yes | no | no | PBS dispatch options; --pbs-options default. |
| `ROTARI_RUN_PBS_SUBMIT_INTERVAL` | yes | no | no | PBS submit interval; --pbs-submit-interval default. |
| `ROTARI_RUN_PBS_SUBMIT_RETRY_LIMIT` | yes | no | no | PBS transient submit retry limit; --pbs-submit-retry-limit default. |
| `ROTARI_RUN_LSF_CONCURRENCY` | yes | no | no | LSF worker limit; --lsf-concurrency default. |
| `ROTARI_RUN_LSF_OPTIONS` | yes | no | no | LSF dispatch options; --lsf-options default. |
| `ROTARI_RUN_LSF_SUBMIT_INTERVAL` | yes | no | no | LSF submit interval; --lsf-submit-interval default. |
| `ROTARI_RUN_LSF_SUBMIT_RETRY_LIMIT` | yes | no | no | LSF transient submit retry limit; --lsf-submit-retry-limit default. |
| `ROTARI_RUN_SGE_CONCURRENCY` | yes | no | no | SGE worker limit; --sge-concurrency default. |
| `ROTARI_RUN_SGE_OPTIONS` | yes | no | no | SGE dispatch options; --sge-options default. |
| `ROTARI_RUN_SGE_SUBMIT_INTERVAL` | yes | no | no | SGE submit interval; --sge-submit-interval default. |
| `ROTARI_RUN_SGE_SUBMIT_RETRY_LIMIT` | yes | no | no | SGE transient submit retry limit; --sge-submit-retry-limit default. |
| `ROTARI_RUN_CONDOR_CONCURRENCY` | yes | no | no | HTCondor worker limit; --condor-concurrency default. |
| `ROTARI_RUN_CONDOR_OPTIONS` | yes | no | no | HTCondor submit commands; --condor-options default. |
| `ROTARI_RUN_CONDOR_SUBMIT_INTERVAL` | yes | no | no | HTCondor submit interval; --condor-submit-interval default. |
| `ROTARI_RUN_CONDOR_SUBMIT_RETRY_LIMIT` | yes | no | no | HTCondor transient submit retry limit; --condor-submit-retry-limit default. |
| `ROTARI_RUN_TOTAL_CONCURRENCY` | yes | no | no | Limit of all the run's running jobs; --total-concurrency default. |
| `ROTARI_RUN_TAG_CONCURRENCY` | yes | no | no | The run's limits per tag value, as KEY=N[,KEY=N...]; --tag-concurrency default, applied over the config key by key. |
| `ROTARI_RUN_RETRY` | yes | yes | yes | Retry count; --retry default. |
| `ROTARI_RUN_ASYNC` | yes | yes | yes | Async run mode; --async default. |
| `ROTARI_RUN_SAVE_ENV` | yes | no | no | Save the inherited environment for continuing an interrupted run; --save-env default for run and retry. |
| `ROTARI_WATCH_DIR` | yes | no | no | One directory in which each attempt's changed files are recorded; --watch-dir default for run and retry. |
| `ROTARI_EXPECT_WRITTEN` | yes | no | no | One expected-written pattern; --expect-written default for run and retry. Requires watched directories and warns without changing job success. |
| `ROTARI_DISCONNECT_ACTION` | yes | no | no | Default action when a synchronous run or wait client disconnects; detach or cancel. |
| `ROTARI_QUIET` | yes | yes | yes | Global quiet mode; --quiet default. |
| `ROTARI_ADD_QUIET` | yes | no | no | Add command quiet mode; --quiet default. |
| `ROTARI_ADD_PROFILE` | yes | no | no | Default for rotari add --profile: the executor profile, a [profiles.NAME] config table, whose executor and executor options added jobs get; ahead of ROTARI_EXECUTOR and configured defaults; empty uses no profile. |
| `ROTARI_COPY_QUIET` | yes | no | no | Copy command quiet mode; --quiet default. |
| `ROTARI_CHANGE_QUIET` | yes | no | no | Change command quiet mode; --quiet default. |
| `ROTARI_REMOVE_QUIET` | yes | no | no | Remove command quiet mode; --quiet default. |
| `ROTARI_RESET_QUIET` | yes | no | no | Reset command quiet mode; --quiet default. |
| `ROTARI_CHECK_QUIET` | yes | no | no | Check command quiet mode; --quiet default. |
| `ROTARI_RUN_QUIET` | yes | yes | yes | Run-specific quiet mode; --quiet default. |
| `ROTARI_WAIT_QUIET` | yes | no | no | Wait command quiet mode; --quiet default. |
| `ROTARI_ARRAY_RANGE` | yes | yes | yes | Array range; --array default. |
| `ROTARI_BIN` | no | yes | yes | Absolute path to the rotari binary. |
| `ROTARI_RUN_DIR` | no | yes | yes | Current run directory. |
| `ROTARI_JOB_DIR` | no | yes | yes | Current job directory. |
| `ROTARI_LABEL_FILE` | no | yes | yes | File the job may write one line to; rotari shows it as the attempt's label. |
| `ROTARI_WATCHED_DIRS` | no | yes | yes | Directories, one per line, in which the job's wrapper lists the files the attempt changed (run --watch-dir); empty when the run watches none, replacing a value inherited from a surrounding run. |
| `ROTARI_OUTPUT_SEARCHES` | no | yes | yes | Wrapper-only searches for the files a job's expect_written and require_written patterns can match; the wrapper removes it before the job command starts. |
| `ROTARI_GPU_COUNT` | no | yes | yes | The GPU count detected by the wrapper or supplied by --assume-gpus; empty when unknown. |
| `ROTARI_ASSUMED_GPU_COUNT` | no | yes | yes | Wrapper-only GPU count fallback supplied by --assume-gpus; the wrapper removes it before the job command starts. |
| `ROTARI_CPU_COUNT` | no | yes | yes | The CPU count detected by the wrapper or supplied by --assume-cpus; empty when unknown. |
| `ROTARI_ASSUMED_CPU_COUNT` | no | yes | yes | Wrapper-only CPU count fallback supplied by --assume-cpus; the wrapper removes it before the job command starts. |
| `ROTARI_CWD` | no | yes | yes | Working directory from which the run started. |
| `ROTARI_ARRAY_TASK_ID` | no | no | yes | Current array task number. |
| `ROTARI_ARRAY_FIRST` | no | no | yes | First array task number. |
| `ROTARI_ARRAY_LAST` | no | no | yes | Last array task number. |
| `ROTARI_ARRAY_SIZE` | no | no | yes | Number of tasks in the array. |
| `ROTARI_WAIT_TIMEOUT` | yes | no | no | --timeout default for wait. |
| `ROTARI_WEB_HOST` | yes | no | no | --host default for web. |
| `ROTARI_WEB_PORT` | yes | no | no | --port default for web. |
| `ROTARI_WEB_STATIC_DIR` | yes | no | no | --static-dir default for web. |
| `ROTARI_WEB_ALLOW_CONTROL` | yes | no | no | --allow-control default for web. |
| `ROTARI_WEB_AUTH_TOKEN` | yes | no | no | --auth-token default for web and tableview; never exposed by the Web UI. |
| `ROTARI_WEB_NOTIFICATIONS` | yes | no | no | --notifications default for web. |
| `ROTARI_WEBHOOK_URL` | no | no | no | Webhook URL; overrides webhook.url in notifications.toml. |
| `ROTARI_UPDATE_CHECK_URL` | no | no | no | Latest-release address the Web UI's Check for updates asks (default: GitHub's, for rotari-dev/rotari). |
| `ROTARI_PRIVATE_STATE` | no | no | no | set to true for 0700/0600 state directory permissions instead of the default 0755/0644 (shared state). |
| `ROTARI_INFO_JSON` | yes | no | no | Default for rotari info --json. |
| `ROTARI_CONFIG_LIST` | yes | no | no | Default for rotari config --list. |
| `ROTARI_CONFIG_FORMAT` | yes | no | no | Default for rotari config --format. |
| `ROTARI_CONFIG_OUTPUT` | yes | no | no | Default for rotari config --output. |
| `ROTARI_CHECK_JSON` | yes | no | no | Default for rotari check --json. |
| `ROTARI_CHECK_DEEP` | yes | no | no | Default for rotari check --deep. |
| `ROTARI_PROBE_HOSTS_PROBE_CONCURRENCY` | yes | no | no | Default for rotari probe-hosts --probe-concurrency. |
| `ROTARI_PROBE_HOSTS_PENDING_LIMIT` | yes | no | no | Default for rotari probe-hosts --pending-limit. |
| `ROTARI_CANCEL_STAGE` | yes | no | no | Default for rotari cancel --stage. |
| `ROTARI_CANCEL_MATRIX` | yes | no | no | Default for rotari cancel --matrix. |
| `ROTARI_CANCEL_WAIT` | yes | no | no | Default for rotari cancel --wait. |
| `ROTARI_RESUBMIT_STAGE` | yes | no | no | Default for rotari resubmit --stage. |
| `ROTARI_RESUBMIT_MATRIX` | yes | no | no | Default for rotari resubmit --matrix. |
| `ROTARI_SUSPEND_STAGE` | yes | no | no | Default for rotari suspend --stage. |
| `ROTARI_SUSPEND_MATRIX` | yes | no | no | Default for rotari suspend --matrix. |
| `ROTARI_RESUME_STAGE` | yes | no | no | Default for rotari resume --stage. |
| `ROTARI_RESUME_MATRIX` | yes | no | no | Default for rotari resume --matrix. |
| `ROTARI_CHANGE_STAGE` | yes | no | no | Default for rotari change --stage. |
| `ROTARI_CHANGE_MATRIX` | yes | no | no | Default for rotari change --matrix. |
| `ROTARI_EXPORT_FORMAT` | yes | no | no | Default for rotari export --format. |
| `ROTARI_EXPORT_TEMPLATE` | yes | no | no | Default for rotari export --template. |
| `ROTARI_IMPORT_OVERWRITE` | yes | no | no | Default for rotari import --overwrite. |
| `ROTARI_IMPORT_JSON` | yes | no | no | Default for rotari import --json. |
| `ROTARI_REMOVE_STAGE` | yes | no | no | Default for rotari remove --stage. |
| `ROTARI_REMOVE_MATRIX` | yes | no | no | Default for rotari remove --matrix. |
| `ROTARI_RUNS_SINCE` | yes | no | no | Default for rotari runs --since. |
| `ROTARI_RUNS_JSON` | yes | no | no | Default for rotari runs --json. |
| `ROTARI_NOTIFICATIONS_SINCE` | yes | no | no | Default for rotari notifications --since. |
| `ROTARI_NOTIFICATIONS_UNREAD` | yes | no | no | Default for rotari notifications --unread. |
| `ROTARI_NOTIFICATIONS_JSON` | yes | no | no | Default for rotari notifications --json. |
| `ROTARI_SHOW_QUEUE` | yes | no | no | Default for rotari show --queue. |
| `ROTARI_SHOW_FAILED` | yes | no | no | Default for rotari show --failed. |
| `ROTARI_SHOW_UNFINISHED` | yes | no | no | Default for rotari show --unfinished. |
| `ROTARI_SHOW_SUCCESS` | yes | no | no | Default for rotari show --success. |
| `ROTARI_SHOW_STAGE` | yes | no | no | Default for rotari show --stage. |
| `ROTARI_SHOW_MATRIX` | yes | no | no | Default for rotari show --matrix. |
| `ROTARI_SHOW_LOGS` | yes | no | no | Default for rotari show --logs. |
| `ROTARI_SHOW_FAILED_LOGS` | yes | no | no | Default for rotari show --failed-logs. |
| `ROTARI_SHOW_NO_LOGS` | yes | no | no | Default for rotari show --no-logs. |
| `ROTARI_SHOW_STREAM` | yes | no | no | Default for rotari show --stream. |
| `ROTARI_SHOW_TAIL` | yes | no | no | Default for rotari show --tail. |
| `ROTARI_SHOW_FOLLOW` | yes | no | no | Default for rotari show --follow. |
| `ROTARI_SHOW_NO_PAGER` | yes | no | no | Default for rotari show --no-pager. |
| `ROTARI_SHOW_JSON` | yes | no | no | Default for rotari show --json. |
| `ROTARI_SHOW_REPORT` | yes | no | no | Default for rotari show --report. |
| `ROTARI_SHOW_ARTIFACTS` | yes | no | no | Default for rotari show --artifacts. |
| `ROTARI_SHOW_WIDE` | yes | no | no | Default for rotari show --wide. |
| `ROTARI_NOTES_JSON` | yes | no | no | Default for rotari notes --json. |
| `ROTARI_STICKIES_JSON` | yes | no | no | Default for rotari stickies --json. |
| `ROTARI_LINEAGE_JSON` | yes | no | no | Default for rotari lineage --json. |
| `ROTARI_JOBS_FORMAT` | yes | no | no | Default for rotari jobs --format. |
| `ROTARI_JOBS_SINCE` | yes | no | no | Default for rotari jobs --since. |
| `ROTARI_JOBS_JSON` | yes | no | no | Default for rotari jobs --json. |
| `ROTARI_JOBS_WIDE` | yes | no | no | Default for rotari jobs --wide. |
| `ROTARI_HOST_REPORT_SINCE` | yes | no | no | Default for rotari host-report --since. |
| `ROTARI_HOST_REPORT_JSON` | yes | no | no | Default for rotari host-report --json. |
| `ROTARI_USAGE_BY` | yes | no | no | Default for rotari usage --by. |
| `ROTARI_USAGE_SINCE` | yes | no | no | Default for rotari usage --since. |
| `ROTARI_USAGE_JSON` | yes | no | no | Default for rotari usage --json. |
| `ROTARI_WAIT_UNTIL_FAILURE` | yes | no | no | Default for rotari wait --until-failure. |
| `ROTARI_WAIT_JSON` | yes | no | no | Default for rotari wait --json. |
| `ROTARI_WAIT_ALL` | yes | no | no | Default for rotari wait --all. |
| `ROTARI_ADD_WORKING_DIRECTORY` | yes | no | no | Default for rotari add --working-directory. |
| `ROTARI_ADD_ENV` | yes | no | no | Default for rotari add --env. |
| `ROTARI_ADD_STAGE` | yes | no | no | Default for rotari add --stage. |
| `ROTARI_ADD_DEPENDS_ON` | yes | no | no | Default for rotari add --depends-on. |
| `ROTARI_ADD_DEPENDS_ON_FINISHED` | yes | no | no | Default for rotari add --depends-on-finished. |
| `ROTARI_ADD_DEPENDS_ON_TASK` | yes | no | no | Default for rotari add --depends-on-task. |
| `ROTARI_ADD_DEPENDS_ON_TASK_FINISHED` | yes | no | no | Default for rotari add --depends-on-task-finished. |
| `ROTARI_ADD_RETRY_DELAY` | yes | no | no | Default for rotari add --retry-delay. |
| `ROTARI_ADD_RETRY_BACKOFF` | yes | no | no | Default for rotari add --retry-backoff. |
| `ROTARI_ADD_RETRY_MAX_DELAY` | yes | no | no | Default for rotari add --retry-max-delay. |
| `ROTARI_ADD_ARRAY_CONCURRENCY` | yes | no | no | Default for rotari add --array-concurrency. |
| `ROTARI_ADD_MATRIX` | yes | no | no | Default for rotari add --matrix. |
| `ROTARI_COPY_FAILED` | yes | no | no | Default for rotari copy --failed. |
| `ROTARI_COPY_UNFINISHED` | yes | no | no | Default for rotari copy --unfinished. |
| `ROTARI_COPY_SUCCESS` | yes | no | no | Default for rotari copy --success. |
| `ROTARI_COPY_STAGE` | yes | no | no | Default for rotari copy --stage. |
| `ROTARI_COPY_MATRIX` | yes | no | no | Default for rotari copy --matrix. |
| `ROTARI_COPY_APPEND` | yes | no | no | Default for rotari copy --append. |
| `ROTARI_COPY_OVERWRITE` | yes | no | no | Default for rotari copy --overwrite. |
| `ROTARI_RUN_FAILED` | yes | no | no | Default for rotari run --failed. |
| `ROTARI_RUN_UNFINISHED` | yes | no | no | Default for rotari run --unfinished. |
| `ROTARI_RUN_SUCCESS` | yes | no | no | Default for rotari run --success. |
| `ROTARI_RUN_STAGE` | yes | no | no | Default for rotari run --stage. |
| `ROTARI_RUN_MATRIX` | yes | no | no | Default for rotari run --matrix. |
| `ROTARI_RUN_PARTIAL_ARRAY` | yes | no | no | Default for rotari run --partial-array. |
| `ROTARI_WEB_DISCONNECT_ACTION` | yes | no | no | Default for rotari web --disconnect-action. |
| `ROTARI_WEB_ALLOW_EXEC` | yes | no | no | Default for rotari web --allow-exec. |
| `ROTARI_WEB_ALLOW_TERMINAL` | yes | no | no | Default for rotari web --allow-terminal. |
| `ROTARI_WEB_TERMINAL_IDLE_TIMEOUT` | yes | no | no | Default for rotari web --terminal-idle-timeout. |
| `ROTARI_WEB_TERMINAL_JOB_PORTS` | yes | no | no | Default for rotari web --terminal-job-ports. |
| `ROTARI_WEB_TERMINAL_MAX_SHELLS` | yes | no | no | Default for rotari web --terminal-max-shells. |
| `ROTARI_WEB_TERMINAL_MAX_SHELLS_PER_PROJECT` | yes | no | no | Default for rotari web --terminal-max-shells-per-project. |
| `ROTARI_WEB_TERMINAL_REPLAY_SIZE` | yes | no | no | Default for rotari web --terminal-replay-size. |
| `ROTARI_WEB_TERMINAL_SHELL` | yes | no | no | Default for rotari web --terminal-shell. |
| `ROTARI_WEB_TERMINAL_SHELL_INTEGRATION` | yes | no | no | Default for rotari web --terminal-shell-integration. |
| `ROTARI_WEB_ALLOWED_HOST` | yes | no | no | Default for rotari web --allowed-host. |

<!-- END GENERATED ENVIRONMENT REFERENCE -->

## Web terminal shells

A shell of the Web terminal (`rotari web --allow-terminal`) gets the
environment `rotari web` started in, less `ROTARI_WEB_AUTH_TOKEN`, with
`TERM=xterm-256color`. Defaults such as `ROTARI_EXECUTOR` therefore apply
in it as they do where the server started. Its place then sets or removes
the variables that name a project:

| Shell | `ROTARI_BASEDIR` | `ROTARI_PROJECT_NAME` |
| --- | --- | --- |
| A project's | its state directory | its project |
| A state directory's own | that state directory | removed |
| Of no project (Activity, History search, Usage) | removed | removed |

So `rotari` typed in a shell of no project never acts on a project named
only in the server's environment. See [Terminal](WEB.md#terminal).
