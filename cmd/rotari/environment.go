package main

import (
	"fmt"
	"os"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

const (
	envBaseDir                   = "ROTARI_BASEDIR"
	envProjectName               = "ROTARI_PROJECT_NAME"
	envMasterDir                 = "ROTARI_MASTERDIR"
	envRunID                     = "ROTARI_RUN_ID"
	envJobID                     = "ROTARI_JOB_ID"
	envAttemptID                 = "ROTARI_ATTEMPT_ID"
	envJobName                   = "ROTARI_JOB_NAME"
	envExecutor                  = "ROTARI_EXECUTOR"
	envExecutorOpts              = "ROTARI_EXECUTOR_OPTIONS"
	envWatchDir                  = "ROTARI_WATCH_DIR"
	envExpectWritten             = "ROTARI_EXPECT_WRITTEN"
	envRunName                   = "ROTARI_RUN_NAME"
	envActor                     = "ROTARI_ACTOR"
	envRunLocalConc              = "ROTARI_RUN_LOCAL_CONCURRENCY"
	envRunBatchConc              = "ROTARI_RUN_BATCH_CONCURRENCY"
	envRunSSHConc                = "ROTARI_RUN_SSH_CONCURRENCY"
	envRunSSHOptions             = "ROTARI_RUN_SSH_OPTIONS"
	envRunSlurmConc              = "ROTARI_RUN_SLURM_CONCURRENCY"
	envRunSlurmOptions           = "ROTARI_RUN_SLURM_OPTIONS"
	envRunSlurmSubmitInterval    = "ROTARI_RUN_SLURM_SUBMIT_INTERVAL"
	envRunSlurmSubmitRetryLimit  = "ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT"
	envRunPBSConc                = "ROTARI_RUN_PBS_CONCURRENCY"
	envRunPBSOptions             = "ROTARI_RUN_PBS_OPTIONS"
	envRunPBSSubmitInterval      = "ROTARI_RUN_PBS_SUBMIT_INTERVAL"
	envRunPBSSubmitRetryLimit    = "ROTARI_RUN_PBS_SUBMIT_RETRY_LIMIT"
	envRunLSFConc                = "ROTARI_RUN_LSF_CONCURRENCY"
	envRunLSFOptions             = "ROTARI_RUN_LSF_OPTIONS"
	envRunLSFSubmitInterval      = "ROTARI_RUN_LSF_SUBMIT_INTERVAL"
	envRunLSFSubmitRetryLimit    = "ROTARI_RUN_LSF_SUBMIT_RETRY_LIMIT"
	envRunSGEConc                = "ROTARI_RUN_SGE_CONCURRENCY"
	envRunTotalConc              = "ROTARI_RUN_TOTAL_CONCURRENCY"
	envRunTagConc                = "ROTARI_RUN_TAG_CONCURRENCY"
	envRunSGEOptions             = "ROTARI_RUN_SGE_OPTIONS"
	envRunSGESubmitInterval      = "ROTARI_RUN_SGE_SUBMIT_INTERVAL"
	envRunSGESubmitRetryLimit    = "ROTARI_RUN_SGE_SUBMIT_RETRY_LIMIT"
	envRunCondorConc             = "ROTARI_RUN_CONDOR_CONCURRENCY"
	envRunCondorOptions          = "ROTARI_RUN_CONDOR_OPTIONS"
	envRunCondorSubmitInterval   = "ROTARI_RUN_CONDOR_SUBMIT_INTERVAL"
	envRunCondorSubmitRetryLimit = "ROTARI_RUN_CONDOR_SUBMIT_RETRY_LIMIT"
	envRunRetry                  = "ROTARI_RUN_RETRY"
	envRunAsync                  = "ROTARI_RUN_ASYNC"
	envRunSaveEnv                = "ROTARI_RUN_SAVE_ENV"
	envDisconnectAction          = "ROTARI_DISCONNECT_ACTION"
	envQuiet                     = "ROTARI_QUIET"
	envAddQuiet                  = "ROTARI_ADD_QUIET"
	envAddProfile                = "ROTARI_ADD_PROFILE"
	envCopyQuiet                 = "ROTARI_COPY_QUIET"
	envChangeQuiet               = "ROTARI_CHANGE_QUIET"
	envRemoveQuiet               = "ROTARI_REMOVE_QUIET"
	envResetQuiet                = "ROTARI_RESET_QUIET"
	envCheckQuiet                = "ROTARI_CHECK_QUIET"
	envRunQuiet                  = "ROTARI_RUN_QUIET"
	envWaitQuiet                 = "ROTARI_WAIT_QUIET"
	envArrayRange                = "ROTARI_ARRAY_RANGE"
	envResetRecover              = "ROTARI_RESET_RECOVER"
	envWaitTimeout               = "ROTARI_WAIT_TIMEOUT"
	envWebHost                   = "ROTARI_WEB_HOST"
	envWebPort                   = "ROTARI_WEB_PORT"
	envWebStaticDir              = "ROTARI_WEB_STATIC_DIR"
	envWebAllowControl           = "ROTARI_WEB_ALLOW_CONTROL"
	envWebAuthToken              = "ROTARI_WEB_AUTH_TOKEN"
	envWebDisconnectAction       = "ROTARI_WEB_DISCONNECT_ACTION"
	envWebNotifications          = "ROTARI_WEB_NOTIFICATIONS"
	envWebhookURL                = "ROTARI_WEBHOOK_URL"
	envUpdateCheckURL            = "ROTARI_UPDATE_CHECK_URL"
	envPrivateState              = "ROTARI_PRIVATE_STATE"
	envBin                       = "ROTARI_BIN"
	envInternalStartedBy         = "ROTARI_INTERNAL_STARTED_BY"
	envRunDir                    = "ROTARI_RUN_DIR"
	envJobDir                    = model.EnvJobDir
	envCWD                       = "ROTARI_CWD"
	envArrayTaskID               = model.EnvArrayTaskID
	envArrayFirst                = "ROTARI_ARRAY_FIRST"
	envArrayLast                 = "ROTARI_ARRAY_LAST"
	envArraySize                 = "ROTARI_ARRAY_SIZE"
)

var propagatedEnvironmentVariables = []string{
	envBaseDir, envProjectName, envMasterDir, envRunID, envJobID, envAttemptID, envJobName,
	envExecutor, envExecutorOpts, envRunName, envRunLocalConc, envRunBatchConc,
	envRunSSHConc, envRunSSHOptions, envRunSlurmConc, envRunSlurmOptions,
	envRunSlurmSubmitInterval, envRunSlurmSubmitRetryLimit,
	envRunPBSConc, envRunPBSOptions, envRunPBSSubmitInterval, envRunPBSSubmitRetryLimit,
	envRunLSFConc, envRunLSFOptions, envRunLSFSubmitInterval, envRunLSFSubmitRetryLimit,
	envRunSGEConc, envRunSGEOptions, envRunSGESubmitInterval, envRunSGESubmitRetryLimit,
	envRunCondorConc, envRunCondorOptions, envRunCondorSubmitInterval, envRunCondorSubmitRetryLimit,
	envRunTotalConc, envRunTagConc, envRunRetry, envRunAsync, envDisconnectAction, envQuiet, envRunQuiet, envArrayRange,
}

func environmentDefinitions() []webprojection.EnvironmentDefinition {
	definitions := []webprojection.EnvironmentDefinition{
		{Name: envBaseDir, CLIDefault: true, Job: true, Array: true, Description: "State directory; --basedir default."},
		{Name: envProjectName, CLIDefault: true, Job: true, Array: true, Description: "Project name; --project-name default."},
		{Name: envMasterDir, CLIDefault: true, MCPServer: true, Description: "Server registry directory; --masterdir default."},
		{Name: envRunID, CLIDefault: true, Job: true, Array: true, Description: "Current run ID; --run-id default."},
		{Name: envJobID, CLIDefault: true, Job: true, Array: true, Description: "Current job ID; --job-id default."},
		{Name: envAttemptID, Job: true, Array: true, Description: "Current job attempt ID."},
		{Name: envJobName, CLIDefault: true, Job: true, Array: true, Description: "Current job name; --job-name default."},
		{Name: envExecutor, CLIDefault: true, Job: true, Array: true, Description: "Current executor; --executor default."},
		{Name: envExecutorOpts, CLIDefault: true, Job: true, Array: true, Description: "Default scheduler executor options."},
		{Name: envRunName, CLIDefault: true, Job: true, Array: true, Description: "Run name; --run-name default."},
		{Name: envActor, CLIDefault: true, MCPServer: true, Description: "Who starts runs, such as an agent's name; --actor default and the actor of runs started through MCP."},
		{Name: envRunLocalConc, CLIDefault: true, Job: true, Array: true, Description: "Local worker limit, 0 for none; --local-concurrency default."},
		{Name: envRunBatchConc, CLIDefault: true, Job: true, Array: true, Description: "Non-local submission limit, 0 for none; --batch-concurrency default."},
		{Name: envRunSSHConc, CLIDefault: true, Description: "SSH worker limit; --ssh-concurrency default."},
		{Name: envRunSSHOptions, CLIDefault: true, Description: "SSH dispatch options; --ssh-options default."},
		{Name: envRunSlurmConc, CLIDefault: true, Description: "Slurm worker limit; --slurm-concurrency default."},
		{Name: envRunSlurmOptions, CLIDefault: true, Description: "Slurm dispatch options; --slurm-options default."},
		{Name: envRunSlurmSubmitInterval, CLIDefault: true, Description: "Slurm submit interval; --slurm-submit-interval default."},
		{Name: envRunSlurmSubmitRetryLimit, CLIDefault: true, Description: "Slurm transient submit retry limit; --slurm-submit-retry-limit default."},
		{Name: envRunPBSConc, CLIDefault: true, Description: "PBS worker limit; --pbs-concurrency default."},
		{Name: envRunPBSOptions, CLIDefault: true, Description: "PBS dispatch options; --pbs-options default."},
		{Name: envRunPBSSubmitInterval, CLIDefault: true, Description: "PBS submit interval; --pbs-submit-interval default."},
		{Name: envRunPBSSubmitRetryLimit, CLIDefault: true, Description: "PBS transient submit retry limit; --pbs-submit-retry-limit default."},
		{Name: envRunLSFConc, CLIDefault: true, Description: "LSF worker limit; --lsf-concurrency default."},
		{Name: envRunLSFOptions, CLIDefault: true, Description: "LSF dispatch options; --lsf-options default."},
		{Name: envRunLSFSubmitInterval, CLIDefault: true, Description: "LSF submit interval; --lsf-submit-interval default."},
		{Name: envRunLSFSubmitRetryLimit, CLIDefault: true, Description: "LSF transient submit retry limit; --lsf-submit-retry-limit default."},
		{Name: envRunSGEConc, CLIDefault: true, Description: "SGE worker limit; --sge-concurrency default."},
		{Name: envRunSGEOptions, CLIDefault: true, Description: "SGE dispatch options; --sge-options default."},
		{Name: envRunSGESubmitInterval, CLIDefault: true, Description: "SGE submit interval; --sge-submit-interval default."},
		{Name: envRunSGESubmitRetryLimit, CLIDefault: true, Description: "SGE transient submit retry limit; --sge-submit-retry-limit default."},
		{Name: envRunCondorConc, CLIDefault: true, Description: "HTCondor worker limit; --condor-concurrency default."},
		{Name: envRunCondorOptions, CLIDefault: true, Description: "HTCondor submit commands; --condor-options default."},
		{Name: envRunCondorSubmitInterval, CLIDefault: true, Description: "HTCondor submit interval; --condor-submit-interval default."},
		{Name: envRunCondorSubmitRetryLimit, CLIDefault: true, Description: "HTCondor transient submit retry limit; --condor-submit-retry-limit default."},
		{Name: envRunTotalConc, CLIDefault: true, Description: "Limit of all the run's running jobs; --total-concurrency default."},
		{Name: envRunTagConc, CLIDefault: true, Description: "The run's limits per tag value, as KEY=N[,KEY=N...]; --tag-concurrency default, applied over the config key by key."},
		{Name: envRunRetry, CLIDefault: true, Job: true, Array: true, Description: "Retry count; --retry default."},
		{Name: envRunAsync, CLIDefault: true, Job: true, Array: true, Description: "Async run mode; --async default."},
		{Name: envRunSaveEnv, CLIDefault: true, Description: "Save the inherited environment for continuing an interrupted run; --save-env default for run and retry."},
		{Name: envWatchDir, CLIDefault: true, Description: "One directory in which each attempt's changed files are recorded; --watch-dir default for run and retry."},
		{Name: envExpectWritten, CLIDefault: true, Description: "One expected-written pattern; --expect-written default for run and retry. Requires watched directories and warns without changing job success."},
		{Name: envDisconnectAction, CLIDefault: true, Description: "Default action when a synchronous run or wait client disconnects; detach or cancel."},
		{Name: envQuiet, CLIDefault: true, Job: true, Array: true, Description: "Global quiet mode; --quiet default."},
		{Name: envAddQuiet, CLIDefault: true, Description: "Add command quiet mode; --quiet default."},
		{Name: envAddProfile, CLIDefault: true, Description: "Default for rotari add --profile: the executor profile, a [profiles.NAME] config table, whose executor and executor options added jobs get; ahead of ROTARI_EXECUTOR and configured defaults; empty uses no profile."},
		{Name: envCopyQuiet, CLIDefault: true, Description: "Copy command quiet mode; --quiet default."},
		{Name: envChangeQuiet, CLIDefault: true, Description: "Change command quiet mode; --quiet default."},
		{Name: envRemoveQuiet, CLIDefault: true, Description: "Remove command quiet mode; --quiet default."},
		{Name: envResetQuiet, CLIDefault: true, Description: "Reset command quiet mode; --quiet default."},
		{Name: envCheckQuiet, CLIDefault: true, Description: "Check command quiet mode; --quiet default."},
		{Name: envRunQuiet, CLIDefault: true, Job: true, Array: true, Description: "Run-specific quiet mode; --quiet default."},
		{Name: envWaitQuiet, CLIDefault: true, Description: "Wait command quiet mode; --quiet default."},
		{Name: envArrayRange, CLIDefault: true, Job: true, Array: true, Description: "Array range; --array default."},
		{Name: envBin, Job: true, Array: true, Description: "Absolute path to the rotari binary."},
		{Name: envRunDir, Job: true, Array: true, Description: "Current run directory."},
		{Name: envJobDir, Job: true, Array: true, Description: "Current job directory."},
		{Name: model.EnvLabelFile, Job: true, Array: true, Description: "File the job may write one line to; rotari shows it as the attempt's label."},
		{Name: executor.WatchedDirsVariable, Job: true, Array: true, Description: "Directories, one per line, in which the job's wrapper lists the files the attempt changed (run --watch-dir); empty when the run watches none, replacing a value inherited from a surrounding run."},
		{Name: executor.OutputSearchesVariable, Job: true, Array: true, Description: "Wrapper-only searches for the files a job's expect_written and require_written patterns can match; the wrapper removes it before the job command starts."},
		{Name: executor.GPUsVariable, Job: true, Array: true, Description: "The GPU count detected by the wrapper or supplied by --assume-gpus; empty when unknown."},
		{Name: executor.AssumedGPUsVariable, Job: true, Array: true, Description: "Wrapper-only GPU count fallback supplied by --assume-gpus; the wrapper removes it before the job command starts."},
		{Name: executor.CPUsVariable, Job: true, Array: true, Description: "The CPU count detected by the wrapper or supplied by --assume-cpus; empty when unknown."},
		{Name: executor.AssumedCPUsVariable, Job: true, Array: true, Description: "Wrapper-only CPU count fallback supplied by --assume-cpus; the wrapper removes it before the job command starts."},
		{Name: envCWD, Job: true, Array: true, Description: "Working directory from which the run started."},
		{Name: envArrayTaskID, Array: true, Description: "Current array task number."},
		{Name: envArrayFirst, Array: true, Description: "First array task number."},
		{Name: envArrayLast, Array: true, Description: "Last array task number."},
		{Name: envArraySize, Array: true, Description: "Number of tasks in the array."},
		{Name: envWaitTimeout, CLIDefault: true, Description: "--timeout default for wait."},
		{Name: envWebHost, CLIDefault: true, Description: "--host default for web."},
		{Name: envWebPort, CLIDefault: true, Description: "--port default for web."},
		{Name: envWebStaticDir, CLIDefault: true, Description: "--static-dir default for web."},
		{Name: envWebAllowControl, CLIDefault: true, Description: "--allow-control default for web."},
		{Name: envWebAuthToken, CLIDefault: true, Description: "--auth-token default for web and tableview; never exposed by the Web UI."},
		{Name: envWebNotifications, CLIDefault: true, Description: "--notifications default for web."},
		{Name: envWebhookURL, MCPServer: true, Description: "Webhook URL; overrides webhook.url in notifications.toml."},
		{Name: envUpdateCheckURL, Description: "Latest-release address the Web UI's Check for updates asks (default: GitHub's, for rotari-dev/rotari)."},
		{Name: envPrivateState, MCPServer: true, Description: "set to true for 0700/0600 state directory permissions instead of the default 0755/0644 (shared state)."},
	}
	seen := make(map[string]bool, len(definitions))
	for _, definition := range definitions {
		seen[definition.Name] = true
	}
	for _, command := range cliCommandSpecs {
		for _, spec := range command.Flags {
			if spec.CommandLineOnly {
				continue
			}
			name := cliCommandEnvironmentVariable(command.Name, spec.Name)
			if seen[name] {
				continue
			}
			seen[name] = true
			definitions = append(definitions, webprojection.EnvironmentDefinition{
				Name: name, CLIDefault: true,
				Description: fmt.Sprintf("Default for rotari %s --%s.", command.Name, spec.Name),
			})
		}
	}
	return definitions
}

// cmdEnvironment prints Rotari environment variable definitions and current
// values for CLI, job, and array contexts.
func cmdEnvironment(args []string) int {
	if len(args) != 0 {
		printError("usage: " + cliUsage("env"))
		return 1
	}
	fmt.Println("VARIABLE\tVALUE\tCLI\tJOB\tARRAY\tDESCRIPTION")
	for _, definition := range environmentDefinitions() {
		value := "-"
		if current, ok := os.LookupEnv(definition.Name); ok {
			value = current
		}
		fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\n", definition.Name, value, yesNo(definition.CLIDefault), yesNo(definition.Job), yesNo(definition.Array), definition.Description)
	}
	return 0
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "-"
}
