package main

import (
	"flag"
	"os"
	"strings"

	"github.com/rotari-dev/rotari/internal/executorprofile"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/queueops"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/written"
)

// cmdChange updates queued jobs or prepares a modified follow-up run from a
// completed run snapshot.
func cmdChange(args []string) int {
	fs := flag.NewFlagSet("change", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	filterOptions := cliJobFilterOptions(fs, definitionJobFilters)
	basedir := cliString(fs, "basedir", "")
	queueNameOption := cliString(fs, "project-name", "")
	runID := cliString(fs, "run-id", "")
	jobID := cliString(fs, "job-id", "")
	jobName := cliString(fs, "job-name", "")
	allJobs := cliBool(fs, "all", false)
	executor := cliString(fs, "executor", "")
	workingDirectory := cliString(fs, "working-directory", "")
	clearWorkingDirectory := cliBool(fs, "clear-working-directory", false)
	var executorOptions stringSliceFlag
	cliValue(fs, &executorOptions, "executor-option")
	var setExecutorOptions stringSliceFlag
	cliValue(fs, &setExecutorOptions, "set-executor-option")
	clearExecutorOptions := cliBool(fs, "clear-executor-options", false)
	profile := cliString(fs, "profile", "")
	var environment stringSliceFlag
	cliValue(fs, &environment, "env")
	var setEnvironment stringSliceFlag
	cliValue(fs, &setEnvironment, "set-env")
	clearEnvironment := cliBool(fs, "clear-env", false)
	setJobName := cliString(fs, "set-job-name", "")
	var dependsOn stringSliceFlag
	cliValue(fs, &dependsOn, "depends-on")
	clearDependsOn := cliBool(fs, "clear-depends-on", false)
	var dependsOnFinished stringSliceFlag
	cliValue(fs, &dependsOnFinished, "depends-on-finished")
	clearDependsOnFinished := cliBool(fs, "clear-depends-on-finished", false)
	var dependsOnTask, dependsOnTaskFinished stringSliceFlag
	cliValue(fs, &dependsOnTask, "depends-on-task")
	clearDependsOnTask := cliBool(fs, "clear-depends-on-task", false)
	cliValue(fs, &dependsOnTaskFinished, "depends-on-task-finished")
	clearDependsOnTaskFinished := cliBool(fs, "clear-depends-on-task-finished", false)
	var artifacts stringSliceFlag
	cliValue(fs, &artifacts, "artifact")
	clearArtifacts := cliBool(fs, "clear-artifacts", false)
	var expectWritten, requireWritten stringSliceFlag
	cliValue(fs, &expectWritten, "expect-written")
	clearExpectWritten := cliBool(fs, "clear-expect-written", false)
	cliValue(fs, &requireWritten, "require-written")
	clearRequireWritten := cliBool(fs, "clear-require-written", false)
	var requireReadable stringSliceFlag
	cliValue(fs, &requireReadable, "require-readable")
	clearRequireReadable := cliBool(fs, "clear-require-readable", false)
	requireGPUs := cliInt(fs, "require-gpus", 0)
	clearRequireGPUs := cliBool(fs, "clear-require-gpus", false)
	var requireFree stringSliceFlag
	cliValue(fs, &requireFree, "require-free")
	clearRequireFree := cliBool(fs, "clear-require-free", false)
	var tagValues, clearTags stringSliceFlag
	cliValue(fs, &tagValues, "tag")
	cliValue(fs, &clearTags, "clear-tag")
	gpus := cliInt(fs, "assume-gpus", 0)
	clearGPUs := cliBool(fs, "clear-assume-gpus", false)
	cpus := cliInt(fs, "assume-cpus", 0)
	clearCPUs := cliBool(fs, "clear-assume-cpus", false)
	timeout := cliString(fs, "timeout", "")
	clearTimeout := cliBool(fs, "clear-timeout", false)
	pendingLimit := cliString(fs, "pending-limit", "")
	clearPendingLimit := cliBool(fs, "clear-pending-limit", false)
	retry := cliInt(fs, "retry", 0)
	clearRetry := cliBool(fs, "clear-retry", false)
	retryDelay := cliString(fs, "retry-delay", "")
	retryBackoffText := cliString(fs, "retry-backoff", "")
	retryMaxDelay := cliString(fs, "retry-max-delay", "")
	var retryOn, noRetryOn retryConditionFlag
	cliValue(fs, &retryOn, "retry-on")
	cliValue(fs, &noRetryOn, "no-retry-on")
	clearRetryOn := cliBool(fs, "clear-retry-on", false)
	arrayConcurrency := cliInt(fs, "array-concurrency", 0)
	clearArrayConcurrency := cliBool(fs, "clear-array-concurrency", false)
	status := cliString(fs, "status", "")
	clearStatus := cliBool(fs, "clear-status", false)
	quiet := cliBool(fs, "quiet", false)
	guard := cliGuardFlags(fs)
	if err := parseLeadingFlags(fs, args); err != nil {
		return 1
	}
	if len(fs.Args()) > 0 && changeHasAdditionalEdits(fs) && !hasOptionTerminatorBeforePositional(fs, args) {
		printError("a replacement command combined with other edits must follow --; quote option values that contain spaces")
		return 1
	}
	scope, err := filterOptions.scope()
	if err != nil {
		printError(err)
		return 1
	}
	selector := model.CommandSelector{Name: *jobName, Stage: *filterOptions.stage, Matrix: *filterOptions.matrix, All: *allJobs}
	if scope.Stage != "" {
		selector.Stage = scope.Stage
	}
	if scope.Matrix != "" {
		selector.Matrix = scope.Matrix
	}
	if *jobID != "" {
		selector.IDs = []string{*jobID}
	}
	if selector.Kinds() != 1 ||
		(len(fs.Args()) == 0 && *executor == "" && len(executorOptions) == 0 && len(setExecutorOptions) == 0 && !*clearExecutorOptions && !cliOptionSet(fs, "profile") && *workingDirectory == "" && !*clearWorkingDirectory && len(environment) == 0 && len(setEnvironment) == 0 && !*clearEnvironment &&
			*setJobName == "" && len(dependsOn) == 0 && !*clearDependsOn && len(dependsOnFinished) == 0 && !*clearDependsOnFinished &&
			len(dependsOnTask) == 0 && !*clearDependsOnTask && len(dependsOnTaskFinished) == 0 && !*clearDependsOnTaskFinished && len(artifacts) == 0 && !*clearArtifacts && len(expectWritten) == 0 && !*clearExpectWritten && len(requireWritten) == 0 && !*clearRequireWritten && len(requireReadable) == 0 && !*clearRequireReadable && !cliOptionSet(fs, "require-gpus") && !*clearRequireGPUs && len(requireFree) == 0 && !*clearRequireFree && len(tagValues) == 0 && len(clearTags) == 0 && !cliOptionSet(fs, "assume-gpus") && !*clearGPUs && !cliOptionSet(fs, "assume-cpus") && !*clearCPUs && *timeout == "" && !*clearTimeout && *pendingLimit == "" && !*clearPendingLimit && !cliOptionSet(fs, "retry") && !*clearRetry &&
			*retryDelay == "" && *retryBackoffText == "" && *retryMaxDelay == "" && len(retryOn) == 0 && len(noRetryOn) == 0 && !*clearRetryOn && !cliOptionSet(fs, "array-concurrency") && !*clearArrayConcurrency && *status == "" && !*clearStatus) ||
		(*executor != "" && !executorRegistry.Known(*executor)) {
		printError("usage: " + cliUsage("change"))
		return 1
	}
	mutatedExecutor, mutatedExecutorOptions, clearMutatedExecutorOptions := *executor, []string(executorOptions), *clearExecutorOptions
	// A profile's requirements apply as add applies them, unless cleared.
	var profileRequirements executorprofile.Profile
	if cliOptionSet(fs, "profile") {
		for _, name := range []string{"executor", "executor-option", "set-executor-option", "clear-executor-options"} {
			if cliOptionSet(fs, name) {
				printErrorf("--profile cannot be combined with --%s: the profile sets the executor and its options", name)
				return 1
			}
		}
		resolved, err := executorProfile(*profile)
		if err != nil {
			printError(err)
			return 1
		}
		mutatedExecutor, mutatedExecutorOptions = resolved.Executor, resolved.ExecutorOptions
		profileRequirements = resolved
		clearMutatedExecutorOptions = len(resolved.ExecutorOptions) == 0
	}
	if selector.Group() && (len(fs.Args()) > 0 || *setJobName != "") {
		printError("a new command or --set-job-name needs a single job selected with --job-id or --job-name")
		return 1
	}
	if err := model.ValidateEnvironment(environment); err != nil {
		printErrorf("invalid --env: %v", err)
		return 1
	}
	if err := model.ValidateEnvironment(setEnvironment); err != nil {
		printErrorf("invalid --set-env: %v", err)
		return 1
	}
	if err := model.ValidateArtifacts(artifacts); err != nil {
		printErrorf("invalid --artifact: %v", err)
		return 1
	}
	if err := written.ValidateDeclaredPatterns(append(append([]string(nil), expectWritten...), requireWritten...)); err != nil {
		printErrorf("invalid output declaration: %v", err)
		return 1
	}
	if *clearExpectWritten && len(expectWritten) > 0 || *clearRequireWritten && len(requireWritten) > 0 {
		printError("a written pattern and clearing that pattern cannot be combined")
		return 1
	}
	if err := model.ValidateRequireReadable(requireReadable); err != nil {
		printErrorf("invalid --require-readable: %v", err)
		return 1
	}
	if *clearRequireReadable && len(requireReadable) > 0 {
		printError("--require-readable and --clear-require-readable cannot be combined")
		return 1
	}
	changedRequireGPUs, err := probeCountOption(fs, "require-gpus", requireGPUs)
	if err != nil {
		printError(err)
		return 1
	}
	if err := model.ValidateProbeRequirements(nil, requireFree); err != nil {
		printErrorf("invalid --require-free: %v", err)
		return 1
	}
	if *clearRequireGPUs && changedRequireGPUs != nil || *clearRequireFree && len(requireFree) > 0 {
		printError("a requirement and clearing it cannot be combined")
		return 1
	}
	if profileRequirements.RequireGPUs != nil || len(profileRequirements.RequireFree) > 0 {
		if !*clearRequireGPUs {
			changedRequireGPUs, _ = probeRequirements(profileRequirements, changedRequireGPUs, nil)
		}
		if !*clearRequireFree {
			_, requireFree = probeRequirements(profileRequirements, nil, requireFree)
		}
	}
	tags, err := model.ParseTags(tagValues)
	if err != nil {
		printErrorf("invalid --tag: %v", err)
		return 1
	}
	var jobGPUs *int
	if cliOptionSet(fs, "assume-gpus") {
		if err := model.ValidateGPUs(gpus); err != nil {
			printErrorf("invalid --assume-gpus: %v", err)
			return 1
		}
		if *clearGPUs {
			printError("--assume-gpus and --clear-assume-gpus cannot be combined")
			return 1
		}
		jobGPUs = gpus
	}
	var jobCPUs *int
	if cliOptionSet(fs, "assume-cpus") {
		if err := model.ValidateCPUs(cpus); err != nil {
			printErrorf("invalid --assume-cpus: %v", err)
			return 1
		}
		if *clearCPUs {
			printError("--assume-cpus and --clear-assume-cpus cannot be combined")
			return 1
		}
		jobCPUs = cpus
	}
	if cliOptionSet(fs, "array-concurrency") && *arrayConcurrency < 1 {
		printError("invalid --array-concurrency: must be 1 or more")
		return 1
	}
	if *clearRetryOn && (len(retryOn) > 0 || len(noRetryOn) > 0) {
		printError("--clear-retry-on cannot be combined with --retry-on or --no-retry-on")
		return 1
	}
	if cliOptionSet(fs, "array-concurrency") && *clearArrayConcurrency {
		printError("--array-concurrency and --clear-array-concurrency cannot be combined")
		return 1
	}
	filter := filterOptions.filter()
	retryBackoff, err := parseRetryBackoff(*retryBackoffText)
	if err == nil {
		err = model.ValidateRetryBackoff(*retryDelay, retryBackoff, *retryMaxDelay)
	}
	if err != nil {
		printError(err)
		return 1
	}

	if *queueNameOption == "" && *runID == "" {
		target, found, err := resolve.QueueWithJobs(cliScope(fs, *basedir), selector)
		if err != nil {
			printError(err)
			return 1
		}
		if found {
			*basedir, *queueNameOption = target.BaseDir, target.ProjectName
		}
	}
	baseDir, queueName, err := resolveCLIExistingRun(*basedir, *queueNameOption, *runID)
	if err != nil {
		printError(err)
		return 1
	}
	editor := guard.editor()
	editor.Warn = func(message string) { printWarningf("%s", message) }
	message, err := editor.ChangeWithFilter(baseDir, queueName, *runID, selector, filter, queueops.Mutation{
		Executor: mutatedExecutor, ExecutorOptions: mutatedExecutorOptions, ClearExecutorOptions: clearMutatedExecutorOptions, SetExecutorOptions: setExecutorOptions,
		Environment: environment, ClearEnvironment: *clearEnvironment, SetEnvironment: setEnvironment,
		WorkingDirectory: *workingDirectory, ClearWorkingDirectory: *clearWorkingDirectory, SetJobName: *setJobName,
		DependsOn: dependsOn, ClearDependsOn: *clearDependsOn,
		DependsOnFinished: dependsOnFinished, ClearDependsOnFinished: *clearDependsOnFinished,
		DependsOnTask: dependsOnTask, ClearDependsOnTask: *clearDependsOnTask,
		DependsOnTaskFinished: dependsOnTaskFinished, ClearDependsOnTaskFinished: *clearDependsOnTaskFinished,
		Artifacts: artifacts, ClearArtifacts: *clearArtifacts,
		ExpectWritten: expectWritten, ClearExpectWritten: *clearExpectWritten,
		RequireWritten: requireWritten, ClearRequireWritten: *clearRequireWritten,
		RequireReadable: requireReadable, ClearRequireReadable: *clearRequireReadable,
		RequireGPUs: changedRequireGPUs, ClearRequireGPUs: *clearRequireGPUs,
		RequireFree: requireFree, ClearRequireFree: *clearRequireFree,
		Tags: tags, ClearTags: clearTags,
		GPUs: jobGPUs, ClearGPUs: *clearGPUs,
		CPUs: jobCPUs, ClearCPUs: *clearCPUs,
		Timeout: *timeout, ClearTimeout: *clearTimeout, PendingLimit: *pendingLimit, ClearPendingLimit: *clearPendingLimit, Retry: optionalRetry(fs, *retry), ClearRetry: *clearRetry,
		RetryDelay: *retryDelay, RetryBackoff: retryBackoff, RetryMaxDelay: *retryMaxDelay,
		RetryOn: retryOn, NoRetryOn: noRetryOn, ClearRetryOn: *clearRetryOn,
		ArrayConcurrency: *arrayConcurrency, ClearArrayConcurrency: *clearArrayConcurrency,
		Status: *status, ClearStatus: *clearStatus,
		Command: fs.Args(),
	})
	if err != nil {
		printError(err)
		return 1
	}
	if *runID != "" && !*guard.dryRun {
		message += "\n" + queueops.RestoredQueueConfirmation
	}
	guard.printResult(message, *quiet)
	return 0
}

// optionalRetry returns the --retry value when it was given.
func optionalRetry(fs *flag.FlagSet, value int) *int {
	if !cliOptionSet(fs, "retry") {
		return nil
	}
	return &value
}

func changeHasAdditionalEdits(fs *flag.FlagSet) bool {
	selectorsAndGuards := map[string]bool{
		"basedir": true, "project-name": true, "run-id": true, "job-id": true, "job-name": true,
		"all": true, "stage": true, "matrix": true,
		"failed": true, "unfinished": true, "success": true,
		"dry-run": true, "if-revision": true, "json": true, "quiet": true,
	}
	additionalEdit := false
	fs.Visit(func(option *flag.Flag) {
		name := cliCanonicalFlagName(option.Name)
		if selectorsAndGuards[name] || strings.HasPrefix(name, "filter-") {
			return
		}
		additionalEdit = true
	})
	return additionalEdit
}

func hasOptionTerminatorBeforePositional(fs *flag.FlagSet, args []string) bool {
	for i := 0; i < len(args); i++ {
		name, hasValue, isOption, endOptions := cliArgumentOption(args[i])
		if endOptions {
			return true
		}
		if !isOption {
			return false
		}
		option := fs.Lookup(cliCanonicalFlagName(name))
		if option == nil {
			return false
		}
		if cliOptionConsumesNextArgument(option, hasValue) {
			i++
		}
	}
	return false
}
