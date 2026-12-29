package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/attachment"
	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/resolve"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/sourcerev"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/usage"
	"github.com/rotari-dev/rotari/internal/written"
)

// cmdRun starts a run, optionally building its snapshot from historical run
// results or selected attempts before submitting work to the supervisor.
func cmdRun(args []string) int {
	return runJobs(args, "")
}

// errJobsWithResultFilter rejects a job named directly together with a result
// filter: naming the job already says what to execute.
const errJobsWithResultFilter = "--job-id or --job-name cannot be combined with --failed, --unfinished, or --success"

// errJobsWithFilter rejects a job named directly together with a --filter-*
// condition, for the same reason.
const errJobsWithFilter = "--job-id or --job-name cannot be combined with --filter-* options"

const terminalDetachByte = 0x04

// runJobs is run, and retry with defaultSelection: the result selection used
// when neither a result filter nor a job is given.
func runJobs(args []string, defaultSelection string) int {
	startedBy := model.StartedBy{Interface: model.StartedByCLI}
	if os.Getenv(envInternalStartedBy) == model.StartedByMCP {
		startedBy.Interface = model.StartedByMCP
	}
	if err := os.Unsetenv(envInternalStartedBy); err != nil {
		printErrorf("failed to clear internal run origin: %v", err)
		return 1
	}
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	queueNameOption := cliString(fs, "project-name", "")
	toProject := cliString(fs, "to-project", "")
	runIDOption := cliString(fs, "run-id", "")
	useResubmitOptions := cliBool(fs, "use-resubmit-options", false)
	jobNameOption := cliString(fs, "job-name", "")
	jsonOutput := cliBool(fs, "json", false)
	if rejectRunOverwrite(args) {
		return usageCode(*jsonOutput)
	}
	readOptions := cliDefaults().runOptions(fs)
	noteOption := cliString(fs, "note", "")
	actorOption := cliString(fs, "actor", "")
	var retryOn, noRetryOn retryConditionFlag
	cliValue(fs, &retryOn, "retry-on")
	cliValue(fs, &noRetryOn, "no-retry-on")
	filterOptions := cliJobFilterOptions(fs, queueRunJobFilters)
	var jobIDs stringSliceFlag
	cliValue(fs, &jobIDs, "job-id")
	async := cliBool(fs, "async", false)
	disconnectAction := cliString(fs, "disconnect-action", serverinternal.DisconnectActionDetach)
	quiet := cliBool(fs, "quiet", false)
	notify := cliString(fs, "notify", "")
	envMode := cliString(fs, "env", model.EnvModeAll)
	matchBy := cliString(fs, "match-by", model.MatchByIDAndFingerprint)
	smokeOptions := cliSmokeFlags(fs)
	guard := cliGuardFlags(fs)
	if err := cliParse(fs, args); err != nil {
		return usageCode(*jsonOutput)
	}
	request := readOptions()
	request.UseResubmitOptions = *useResubmitOptions
	var override *string
	if cliOptionSet(fs, "env") {
		override = envMode
	}
	mcp := startedBy.Interface == model.StartedByMCP
	var err error
	request.Environment, request.EnvironmentSet, err = config.RunEnvironment(cliFileConfig, cliConfigLayers, mcp, override)
	if err != nil {
		printError(err)
		return usageCode(*jsonOutput)
	}
	note := ""
	if cliOptionSet(fs, "note") {
		text, err := model.NoteText(*noteOption)
		if err != nil {
			printError(err)
			return usageCode(*jsonOutput)
		}
		note = text
	}
	actor, err := model.NormalizeActor(*actorOption)
	if err != nil {
		printError(err)
		return usageCode(*jsonOutput)
	}
	if *async && *guard.dryRun {
		printError("--async cannot be combined with --dry-run, which starts no run; preview without --async, then start the run with --async --if-revision REVISION, taking REVISION from the preview")
		return usageCode(*jsonOutput)
	}
	if *disconnectAction != serverinternal.DisconnectActionDetach && *disconnectAction != serverinternal.DisconnectActionCancel {
		printErrorf("invalid disconnect action %q (choose detach or cancel)", *disconnectAction)
		return usageCode(*jsonOutput)
	}
	if cliOptionSet(fs, "notify") && *notify != model.NotifyAlways && *notify != model.NotifyNever {
		printErrorf("invalid --notify %q (choose always or never)", *notify)
		return usageCode(*jsonOutput)
	}
	if err := model.ValidateWatchDirs(request.WatchDirs); err != nil {
		printError(err)
		return usageCode(*jsonOutput)
	}
	if err := written.ValidateExpected(request.ExpectWritten, len(request.WatchDirs) > 0); err != nil {
		printErrorf("--expect-written: %v", err)
		return usageCode(*jsonOutput)
	}
	smokeSettings, err := smokeOptions.settings(fs, len(request.WatchDirs) > 0)
	if err != nil {
		printError(err)
		return usageCode(*jsonOutput)
	}
	if *smokeOptions.enabled && cliOptionSet(fs, "to-project") {
		printError("--smoke cannot be combined with --to-project: a smoke run runs in PROJECT.smoke")
		return usageCode(*jsonOutput)
	}
	if *matchBy != model.MatchByJobID && *matchBy != model.MatchByFingerprint && *matchBy != model.MatchByIDAndFingerprint {
		printErrorf("invalid match mode %q (choose %s, %s, or %s)", *matchBy, model.MatchByJobID, model.MatchByFingerprint, model.MatchByIDAndFingerprint)
		return usageCode(*jsonOutput)
	}
	if err := validateTotalConcurrency(fs, request.TotalConcurrency); err != nil {
		printError(err)
		return usageCode(*jsonOutput)
	}
	left := fs.Args()
	selection := filterOptions.resultSelection()
	if len(left) > 1 || (len(left) == 1 && *runIDOption != "") || request.LocalConcurrency < 0 || request.BatchMaxActive < 0 || request.Retry < -1 {
		printError("usage: " + cliUsage("run"))
		return usageCode(*jsonOutput)
	}
	if err := request.ExecutorSettings.Validate(); err != nil {
		printError(err)
		return usageCode(*jsonOutput)
	}
	if len(left) == 1 {
		*runIDOption = left[0]
	}
	if *jobNameOption != "" && len(jobIDs) > 0 {
		printError("--job-name cannot be combined with --job-id")
		return usageCode(*jsonOutput)
	}
	if err := model.ValidateReservedName("run name", request.RunName); err != nil {
		printError(err)
		return usageCode(*jsonOutput)
	}
	scope, err := filterOptions.scope()
	if err != nil {
		printError(err)
		return usageCode(*jsonOutput)
	}
	filter := filterOptions.filter()
	directJobs := *jobNameOption != "" || len(jobIDs) > 0
	if scope.Kinds() > 1 || (scope.Kinds() > 0 && directJobs) {
		printError("--stage, --matrix, and --job-id or --job-name cannot be combined")
		return usageCode(*jsonOutput)
	}
	if selection != "" && directJobs {
		printError(errJobsWithResultFilter)
		return usageCode(*jsonOutput)
	}
	if !filter.Empty() && directJobs {
		printError(errJobsWithFilter)
		return usageCode(*jsonOutput)
	}
	if selection == "" && !directJobs {
		selection = defaultSelection
	}
	if (scope.Kinds() > 0 || !filter.Empty()) && selection == "" {
		// A scope or filter alone re-executes every job it keeps, whatever its
		// result.
		selection = model.ResultSelection(true, true, true)
	}
	if *jobNameOption != "" {
		if *runIDOption != "" {
			baseDir, projectName, resolvedRunID, err := resolveCLIExistingRunID(*basedir, *queueNameOption, *runIDOption)
			if err != nil {
				printError(err)
				return 1
			}
			*runIDOption = resolvedRunID
			paths, err := state.ResolveProjectPaths(baseDir, projectName)
			if err != nil {
				printError(err)
				return 1
			}
			target, found, err := resolve.JobInRun(paths, *runIDOption, *jobNameOption, true)
			if err != nil {
				printError(err)
				return 1
			}
			if !found {
				printErrorf("job name %q not found in run %q", *jobNameOption, *runIDOption)
				return 1
			}
			jobIDs = stringSliceFlag{target.JobID}
		} else {
			// A non-empty queue is preferred to the latest run, as in show.
			targets, err := resolve.Jobs(cliScope(fs, *basedir), *queueNameOption, *jobNameOption, true, true)
			if err != nil {
				printError(err)
				return 1
			}
			if len(targets) == 0 {
				printErrorf("job name %q not found", *jobNameOption)
				return 1
			}
			if len(targets) > 1 {
				printError(resolve.AmbiguousError(fmt.Sprintf("job name %q", *jobNameOption), targets))
				return 1
			}
			*basedir, *queueNameOption = targets[0].BaseDir, targets[0].ProjectName
			if !targets[0].FromQueue {
				*runIDOption = targets[0].RunID
			}
			jobIDs = stringSliceFlag{targets[0].JobID}
		}
	}
	// Set after --job-name has been resolved to a job ID.
	if len(jobIDs) > 0 && selection == "" {
		selection = "job-id"
	}
	attemptSelection := false
	for _, jobID := range jobIDs {
		if !strings.HasPrefix(jobID, "att_") {
			continue
		}
		payload, decodeErr := state.DecodeAttemptID(jobID)
		if decodeErr != nil {
			printError(decodeErr)
			return usageCode(*jsonOutput)
		}
		if *runIDOption != "" && *runIDOption != payload.RunID {
			printErrorf("attempt %q belongs to run %q, not %q", jobID, payload.RunID, *runIDOption)
			return usageCode(*jsonOutput)
		}
		if !attemptSelection {
			*runIDOption = payload.RunID
			attemptSelection = true
		}
	}
	if *runIDOption == "" && len(jobIDs) > 0 && !attemptSelection {
		// Jobs in a non-empty queue run from it, keeping its edits; otherwise
		// the latest run that holds them is restored first.
		target, resolveErr := resolve.QueuedOrLatestJobIDs(cliScope(fs, *basedir), *queueNameOption, jobIDs)
		if resolveErr != nil {
			printError(resolveErr)
			return 1
		}
		*basedir, *queueNameOption = target.BaseDir, target.ProjectName
		if !target.FromQueue {
			*runIDOption = target.RunID
		}
	}
	baseDir, queueName, resolvedRunID, err := resolveCLIExistingRunID(*basedir, *queueNameOption, *runIDOption)
	if err != nil {
		printError(err)
		return 1
	}
	*runIDOption = resolvedRunID
	sourcePaths, err := state.ResolveProjectPaths(baseDir, queueName)
	if err != nil {
		printError(err)
		return 1
	}
	destination, sourceProject := queueName, ""
	if *toProject != "" && *toProject != queueName {
		if cliOptionSet(fs, "match-by") {
			printError("--match-by cannot be combined with --to-project, whose run has no earlier results to match")
			return usageCode(*jsonOutput)
		}
		if !resolve.ProjectExists(baseDir, *toProject) {
			if err := model.ValidateReservedName("project", *toProject); err != nil {
				printError(err)
				return usageCode(*jsonOutput)
			}
		}
		if *runIDOption == "" {
			latestRunID, err := resolve.RunID(sourcePaths, model.Latest)
			if errors.Is(err, resolve.ErrNoSettledRuns) {
				printError(project.NoSettledRunError(sourcePaths, "start a run from its results"))
				return 1
			}
			if err != nil {
				printError(err)
				return 1
			}
			*runIDOption = latestRunID
		}
		destination, sourceProject = *toProject, queueName
	}
	var trial *smoke.Request
	if *smokeOptions.enabled {
		destination = smoke.ProjectName(queueName)
		trial = &smoke.Request{Project: queueName, Settings: smokeSettings, ThenRun: *smokeOptions.thenRun}
	}
	paths, err := state.ResolveProjectPaths(baseDir, destination)
	if err != nil {
		printError(err)
		return 1
	}
	if err := ensureStartable(paths); err != nil {
		var running *project.RunningError
		if errors.As(err, &running) && defaultSelection != "" && sourceProject == "" && trial == nil {
			printError(err.Error() + "\n" + retryElsewhereHint(sourcePaths, *runIDOption))
			return 1
		}
		printError(err)
		return 1
	}
	if trial != nil && trial.ThenRun && !*guard.dryRun {
		// The real run starts only after the trial, but a project that
		// cannot start it now is better known before the trial runs.
		if err := ensureStartable(sourcePaths); err != nil {
			printError(err)
			return 1
		}
	}

	if attemptSelection {
		selection = "job-id"
	}
	sourceRunID, sourcePolicy, err := projectrun.RunSource(sourcePaths, selection, *runIDOption)
	if err != nil {
		printError(err)
		return 1
	}
	runRevision := *guard.ifRevision
	copyJobIDs := []string(nil)
	if attemptSelection {
		copyJobIDs = append(copyJobIDs, jobIDs...)
		selection = ""
		jobIDs = nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		printErrorf("failed to determine working directory: %v", err)
		return 1
	}
	fileConfig, err := cliFileConfig.Snapshot()
	if err != nil {
		printErrorf("failed to serialize file configuration: %v", err)
		return 1
	}
	planRequest := projectrun.PlanRequest{
		CWD:      cwd,
		Executor: request.Executor, ExecutorOptions: request.ExecutorOptions, Settings: request.ExecutorSettings,
		WatchDirs: request.WatchDirs, ExpectWritten: request.ExpectWritten,
		Selection: selection, JobIDs: jobIDs, Scope: scope, Filter: filter, SourceRunID: sourceRunID,
		SourcePolicy: sourcePolicy, SourceProject: sourceProject, CopyAttempts: attemptSelection, CopyJobIDs: copyJobIDs,
		UseResubmitOptions: request.UseResubmitOptions,
		PartialArray:       request.PartialArray, MatchBy: *matchBy, LocalConcurrency: request.LocalConcurrency,
		FileConfig: fileConfig,
	}
	preview := environmentReport(request.Environment, mcp)
	if *guard.dryRun {
		if trial != nil {
			return preview.previewSmokeRun(sourcePaths, paths, planRequest, *guard.ifRevision, request.RunName, note, *trial, *jsonOutput)
		}
		return preview.previewRun(paths, nil, planRequest, *guard.ifRevision, request.RunName, note, *jsonOutput)
	}
	reportInterruptedProject(paths)
	repeated := false
	if *async {
		if repeated, err = projectrun.StartAccepted(paths, *guard.ifRevision); err != nil {
			printError(err)
			return 1
		}
	}
	if sourceProject != "" && !repeated {
		// Starting the run creates the destination, so reject a plan first.
		if _, _, err := projectRunner().PreviewRun(paths, nil, planRequest, *guard.ifRevision); err != nil {
			printError(err)
			return 1
		}
		if err := createRunProject(paths); err != nil {
			printError(err)
			return 1
		}
	}
	if trial != nil && !repeated {
		// Likewise for the smoke project, which must exist before its
		// supervisor starts.
		if _, err := planSmokeTrial(sourcePaths, planRequest, *guard.ifRevision, trial.Settings); err != nil {
			printError(err)
			return 1
		}
		if err := createRunProject(paths); err != nil {
			printError(err)
			return 1
		}
	}
	var runSession *attachment.Session
	if !*async {
		sessionID, idErr := attachment.NewID()
		if idErr != nil {
			printErrorf("failed to create run attachment: %v", idErr)
			return 1
		}
		runSession, err = attachment.OpenPending(paths, sessionID, *disconnectAction)
		if err != nil {
			printErrorf("failed to reserve run attachment: %v", err)
			return 1
		}
		defer runSession.Close("")
	}
	schedulerWarnings := model.DetectSchedulerJob(os.Getenv).Warnings()
	if !*jsonOutput {
		for _, warning := range request.Environment.Warnings() {
			printWarningf("%s", warning)
		}
		if !*quiet {
			fmt.Println(preview.EnvironmentSummary)
		}
	}
	for _, warning := range schedulerWarnings {
		printWarningf("%s", warning)
	}
	client, err := startSupervisor(paths)
	if err != nil {
		printError(err)
		return 1
	}
	defer client.Close()
	request.Op, request.QueueName = serverinternal.OpRun, destination
	request.RetryOn, request.NoRetryOn = retryOn, noRetryOn
	request.Async, request.DisconnectAction, request.Quiet = *async, *disconnectAction, *quiet
	request.Note, request.CWD, request.Notify = note, cwd, *notify
	request.ConfigPath, request.FileConfig = cliConfigPath, fileConfig
	request.Selection, request.JobIDs, request.Filter = selection, jobIDs, filter
	request.ScopeStage, request.ScopeMatrix = scope.Stage, scope.Matrix
	request.SourceRunID, request.SourcePolicy, request.SourceProject = sourceRunID, string(sourcePolicy), sourceProject
	request.SourceRunExplicit = cliOptionSet(fs, "run-id") || sourceProject != ""
	request.CopyAttempts, request.CopyJobIDs = attemptSelection, copyJobIDs
	request.MatchBy, request.IfRevision, request.Smoke = *matchBy, runRevision, trial
	if runSession != nil {
		request.ClientSessionID = runSession.ID()
	}
	// wait without a selector follows the runs this command's parent started.
	origin := attachment.CurrentLaunchOrigin()
	request.LaunchOrigin = &origin
	startedBy.Actor = actor
	request.StartedBy = &startedBy
	request.HintLocation = hintLocation(paths)
	var response serverinternal.Response
	if *async {
		response, err = client.Send(request)
	} else {
		response, err = sendRunRequest(client, request, paths, runSession, *jsonOutput)
	}
	if err != nil {
		printErrorf("failed to contact server: %v", err)
		return 1
	}
	if !response.OK {
		printError(response.Message)
		return 1
	}
	var additionalWarnings []string
	for _, warning := range response.Warnings {
		isSchedulerWarning := false
		for _, schedulerWarning := range schedulerWarnings {
			if warning == schedulerWarning {
				isSchedulerWarning = true
				break
			}
		}
		if !isSchedulerWarning {
			additionalWarnings = append(additionalWarnings, warning)
			printWarningf("%s", warning)
		}
	}
	if *async {
		printInterruptedStartWarning(paths, response.InterruptedRuns)
	}
	if *jsonOutput {
		// The synchronous follower prints the completed run. An asynchronous
		// start instead returns the snapshot available at acceptance; never
		// wait for an executor to assign an attempt or a scheduler ID.
		if !*async {
			return response.ExitCode
		}
		if response.RunID == "" {
			printError("server accepted run without a run ID")
			return 1
		}
		result, err := machineRun(paths, response.RunID, true)
		result.QueueBypass = response.QueueBypass
		if err != nil {
			printErrorf("run %s was accepted, but its state could not be read: %v", response.RunID, err)
			result.State = "unknown"
			if code := printMachineJSON(struct {
				machineRunResult
				Message string `json:"message"`
			}{result, err.Error()}); code != 0 {
				return code
			}
			return 4
		}
		result.Warnings = append(result.Warnings, additionalWarnings...)
		return printMachineJSON(result)
	}
	if !*quiet {
		if response.Message != "" {
			fmt.Print(colorMessage(response.Message))
		}
		if *async {
			fmt.Print(projectrun.SavedRunNotice(response.SourceRunID, response.BypassedQueueJobs))
		}
		if response.Notice != "" {
			fmt.Print(response.Notice)
		}
	}
	return response.ExitCode
}

// followThenRun follows the real run a passed smoke run started, as `wait`
// follows a run: its progress and result, or with jsonOutput its JSON
// object after the smoke run's. It returns the real run's exit code.
func followThenRun(smokePaths state.ProjectPaths, smokeRunID string, request serverinternal.Request, signals <-chan os.Signal, detach <-chan struct{}, jsonOutput bool) (int, error) {
	record, err := readSmokeRecord(smokePaths, smokeRunID)
	if err != nil {
		return 0, err
	}
	if record == nil || record.ThenRunID == "" {
		return 0, fmt.Errorf("smoke run %s passed but names no real run", smokeRunID)
	}
	sourcePaths, err := smokeSourcePaths(smokePaths, record)
	if err != nil {
		return 0, err
	}
	// The smoke run's JSON object was a reply; whether the real run's
	// follower printed one decides whether its state must still be printed.
	if machineCLI != nil {
		machineCLI.replied = false
		defer func() { machineCLI.replied = true }()
	}
	if !jsonOutput && !request.Quiet {
		fmt.Println()
	}
	outcome := waitTargetsControlled(
		[]resolve.Run{{BaseDir: sourcePaths.BaseDir, ProjectName: sourcePaths.ProjectName, RunID: record.ThenRunID}},
		time.Time{}, false, false, jsonOutput, request.Quiet, signals, detach, nil, request.DisconnectAction, nil,
	)
	if jsonOutput && (outcome.detached || outcome.interrupted) && (machineCLI == nil || !machineCLI.replied) {
		result, err := machineRun(sourcePaths, record.ThenRunID, true)
		if err != nil {
			return outcome.exitCode, err
		}
		if code := printMachineJSON(result); code != 0 {
			return code, nil
		}
	}
	return outcome.exitCode, nil
}

// ensureStartable reports why paths' project cannot start a run now.
func ensureStartable(paths state.ProjectPaths) error {
	releaseState, err := state.AcquireStateReadLock(paths.StateLockFile)
	if err != nil {
		return err
	}
	defer releaseState()
	return project.EnsureStartable(paths)
}

func rejectRunOverwrite(args []string) bool {
	flagsWithValues := make(map[string]bool)
	for _, spec := range runCommandFlags(false) {
		if spec.ValueName != "" {
			flagsWithValues[spec.Name] = true
		}
	}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return false
		}
		if arg == "--overwrite" || arg == "-overwrite" || strings.HasPrefix(arg, "--overwrite=") || strings.HasPrefix(arg, "-overwrite=") {
			printError("run and retry no longer accept --overwrite; saved-run retries leave the next queue untouched")
			return true
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		name, _, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if flagsWithValues[name] && !hasValue && index+1 < len(args) {
			index++
		}
	}
	return false
}

// cmdRetry reruns failed and unfinished jobs, or, given a result filter or a
// job, what they select, as run does.
func cmdRetry(args []string) int {
	return runJobs(args, model.ResultSelection(true, true, false))
}

// retryElsewhereHint names the retry that runs beside a running project's
// active run, in another project.
func retryElsewhereHint(paths state.ProjectPaths, runID string) string {
	command := "rotari retry " + hintLocation(paths)
	if runID != "" {
		command += " --run-id " + executor.ShellQuote(runID)
	}
	return "To retry now in another project, which it creates if needed:\n  " + command + " --to-project NEW_PROJECT"
}

// sendRunRequest sends the startup request, then follows the accepted run
// through the same filesystem attachment path as wait.
func sendRunRequest(client *serverinternal.Client, request serverinternal.Request, paths state.ProjectPaths, session *attachment.Session, jsonOutput bool) (serverinternal.Response, error) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)
	detach := make(chan struct{}, 1)
	if isTerminal(os.Stdin) {
		go watchClientInput(os.Stdin, detach, signals, request.DisconnectAction)
	}
	response, err := client.AcceptRun(request)
	if err != nil {
		return serverinternal.Response{}, err
	}
	_ = client.Close()
	if !response.OK {
		if session != nil {
			if closeErr := session.Close("start-failed"); closeErr != nil {
				fmt.Fprintf(os.Stderr, "warning: failed to release rejected run attachment: %v\n", closeErr)
			}
		}
		return response, nil
	}
	if !response.Accepted || response.RunID == "" {
		return serverinternal.Response{}, fmt.Errorf("server accepted run without a run ID")
	}
	printInterruptedStartWarning(paths, response.InterruptedRuns)
	if !jsonOutput && !request.Quiet {
		fmt.Print(projectrun.SavedRunNotice(response.SourceRunID, response.BypassedQueueJobs))
	}
	notice := response.Notice
	outcome := waitTargetsControlled(
		[]resolve.Run{{BaseDir: paths.BaseDir, ProjectName: paths.ProjectName, RunID: response.RunID}},
		time.Time{}, false, false, jsonOutput, request.Quiet, signals, detach, &response, request.DisconnectAction, nil,
	)
	if session != nil {
		reason := "completed"
		switch {
		case outcome.interrupted:
			reason = model.RunClientReasonCtrlC
			if outcome.disconnected {
				reason = model.RunClientReasonCancel
			}
		case outcome.detached:
			reason = model.RunClientReasonCtrlD
		}
		if err := session.Close(reason); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to release run attachment: %v\n", err)
		}
	}
	// The follower already printed the detach or cancellation outcome.
	response.ExitCode = outcome.exitCode
	if jsonOutput && (outcome.detached || outcome.interrupted) && (machineCLI == nil || !machineCLI.replied) {
		result, err := machineRun(paths, response.RunID, true)
		if err != nil {
			return response, err
		}
		result.QueueBypass = response.QueueBypass
		if code := printMachineJSON(result); code != 0 {
			response.ExitCode = code
		}
	}
	if request.Smoke != nil && request.Smoke.ThenRun && !outcome.detached && !outcome.interrupted && outcome.exitCode == 0 {
		code, err := followThenRun(paths, response.RunID, request, signals, detach, jsonOutput)
		if err != nil {
			return response, err
		}
		response.ExitCode = code
	}
	response.Message = ""
	response.Notice = notice
	return response, nil
}

func printInterruptedStartWarning(paths state.ProjectPaths, runIDs []string) {
	if len(runIDs) > 0 {
		runID := "RUN_ID"
		if len(runIDs) == 1 {
			runID = runIDs[0]
		}
		target := hintLocation(paths) + " " + executor.JoinShellWords([]string{"--run-id", runID})
		printWarningf("interrupted runs remain unresolved: %s. Their jobs may still be running.\n%s",
			strings.Join(runIDs, ", "), project.RecoveryHint(target, true))
	}
}

// watchClientInput signals detach on Ctrl-D, which a canonical-mode terminal
// reports as EOF at the start of a line, or on the detach byte. Any other
// read failure means the terminal went away and follows action. Other input
// is discarded.
func watchClientInput(input io.Reader, detach chan<- struct{}, interrupt chan<- os.Signal, action string) {
	var buffer [256]byte
	for {
		n, err := input.Read(buffer[:])
		if bytes.IndexByte(buffer[:n], terminalDetachByte) >= 0 || errors.Is(err, io.EOF) {
			detach <- struct{}{}
			return
		}
		if err != nil {
			if action == serverinternal.DisconnectActionCancel && interrupt != nil {
				interrupt <- syscall.SIGHUP
			} else if detach != nil {
				detach <- struct{}{}
			}
			return
		}
	}
}

// runProgressPrinter renders live or persisted run progress. Only an attached
// synchronous client supplies a control hint that offers run cancellation.
type runProgressPrinter struct {
	quiet                                    bool
	controlHint                              string
	output                                   io.Writer
	lastCompleted, lastSucceeded, lastFailed int
}

func (printer *runProgressPrinter) print(response serverinternal.Response) {
	var message strings.Builder
	// Quiet keeps failures, the run's error, and its warnings, which say
	// that something the run recorded may be missing.
	if printer.quiet && !strings.HasPrefix(response.Message, "Job failed") && response.Level != model.ProgressLevelError && response.Level != model.ProgressLevelWarning {
		return
	}
	if response.Message == "" {
		if response.Completed == printer.lastCompleted && response.Succeeded == printer.lastSucceeded && response.Failed == printer.lastFailed {
			return
		}
		fmt.Fprintf(&message, "%s\n", colorKeyValueMessage(fmt.Sprintf("progress: %d/%d succeeded=%d failed=%d", response.Completed, response.Total, response.Succeeded, response.Failed), cyan))
		printer.lastCompleted, printer.lastSucceeded, printer.lastFailed = response.Completed, response.Succeeded, response.Failed
	} else {
		switch {
		case response.Level == model.ProgressLevelError:
			title, details, _ := strings.Cut(response.Message, "\n")
			fmt.Fprintf(&message, "%s\n%s\n", red(title), colorLabeledDetails(details, true))
		case response.Level == model.ProgressLevelWarning:
			fmt.Fprintf(&message, "%s\n", yellow(response.Message))
		case strings.HasPrefix(response.Message, "Job failed"):
			title, details, _ := strings.Cut(response.Message, "\n")
			fmt.Fprintf(&message, "%s\n%s\n", red(title), colorLabeledDetails(details, true))
		case strings.HasPrefix(response.Message, "Retrying job"):
			fmt.Fprintf(&message, "%s\n", colorKeyValueMessage(response.Message, yellow))
		case strings.HasPrefix(response.Message, "=== Run started ==="):
			fmt.Fprintf(&message, "%s\n", colorMessage(response.Message))
			if printer.controlHint != "" {
				fmt.Fprintf(&message, "%s\n", cyan(printer.controlHint))
			}
		case strings.HasPrefix(response.Message, "Job running:"):
			title, details, _ := strings.Cut(response.Message, "\n")
			fmt.Fprintf(&message, "%s\n%s\n", cyan(title), colorLabeledDetails(details, false))
		default:
			fmt.Fprintf(&message, "%s\n", yellow(response.Message))
		}
	}
	output := printer.output
	if output == nil {
		output = os.Stdout
	}
	_, _ = output.Write([]byte(message.String()))
}

type previewJob struct {
	JobID           string                  `json:"job_id"`
	JobName         *string                 `json:"job_name"`
	DependsOnRerun  *string                 `json:"depends_on_rerun"`
	Estimate        *usage.DurationEstimate `json:"estimate"`
	ResubmitOptions []string                `json:"resubmit_executor_options,omitempty"`
}

type runEnvironmentReport struct {
	Environment        *model.RunEnvironment `json:"environment,omitempty"`
	EnvironmentSummary string                `json:"environment_summary,omitempty"`
}

func environmentReport(env model.RunEnvironment, mcp bool) runEnvironmentReport {
	env = env.WithoutPath()
	return runEnvironmentReport{Environment: &env, EnvironmentSummary: env.Summary(mcp)}
}

type runPreview struct {
	runEnvironmentReport
	SchemaVersion       int                            `json:"schema_version"`
	DryRun              bool                           `json:"dry_run"`
	Project             string                         `json:"project"`
	RunName             *string                        `json:"run_name"`
	Note                *string                        `json:"note"`
	Revision            string                         `json:"revision"`
	Execute             []previewJob                   `json:"execute"`
	Jobs                int                            `json:"jobs"`
	Carried             int                            `json:"carried"`
	CarriedJobs         []projectrun.CarriedJobPreview `json:"carried_jobs"`
	SourceRunID         *string                        `json:"source_run_id"`
	BypassedQueueJobs   int                            `json:"bypassed_queue_jobs,omitempty"`
	UsedQueueWithSource bool                           `json:"used_queue_with_source"`
	OmittedSourceJobs   []string                       `json:"omitted_source_jobs"`
	Warnings            []string                       `json:"warnings,omitempty"`
	// UncommittedFiles are the files executed jobs run that the run's
	// source record would not hold.
	UncommittedFiles []projectrun.UncommittedFile    `json:"uncommitted_files"`
	TotalEstimate    *projectrun.RunDurationEstimate `json:"total_estimate"`
	Smoke            *smokePreview                   `json:"smoke,omitempty"`
}

// previewRun prints what a run of the project would execute, planned with
// projectrun.Runner.PlanRun as the run itself is, without starting it. queue,
// when set, is an explicitly supplied replacement queue; saved-run snapshots
// are prepared by the shared planner without changing queue.json.
func (preview runEnvironmentReport) previewRun(paths state.ProjectPaths, queue *model.Queue, request projectrun.PlanRequest, ifRevision, runName, note string, jsonOutput bool) int {
	request.IncludeEstimates = true
	planned, revision, err := projectRunner().PreviewRun(paths, queue, request, ifRevision)
	if err != nil {
		printError(err)
		return 1
	}
	return preview.printRunPreview(paths, planned, revision, runName, note, nil, jsonOutput)
}

// previewSmokeRun prints what a smoke run of sourcePaths' project would try
// in smokePaths' project, with the real run it tries.
func (preview runEnvironmentReport) previewSmokeRun(sourcePaths, smokePaths state.ProjectPaths, request projectrun.PlanRequest, ifRevision, runName, note string, trial smoke.Request, jsonOutput bool) int {
	request.IncludeEstimates = true
	planned, err := planSmokeTrial(sourcePaths, request, ifRevision, trial.Settings)
	if err != nil {
		printError(err)
		return 1
	}
	return preview.printRunPreview(sourcePaths, planned.Planned, planned.Revision, runName, note, &smokePreview{
		Project: smokePaths.ProjectName, Settings: trial.Settings, ThenRun: trial.ThenRun, Try: planned.JobIDs(),
	}, jsonOutput)
}

// printRunPreview prints the plan of a run of paths' project and, for a
// smoke run, the trial it runs first.
func (info runEnvironmentReport) printRunPreview(paths state.ProjectPaths, planned projectrun.PlannedRun, revision, runName, note string, trial *smokePreview, jsonOutput bool) int {
	cwd, err := os.Getwd()
	if err != nil {
		printErrorf("failed to determine working directory: %v", err)
		return 1
	}
	carriedJobs, err := projectrun.CarriedJobPreviews(planned)
	if err != nil {
		printError(err)
		return 1
	}
	jobs := model.QueueToJobs(planned.Queue.Commands)
	preview := runPreview{
		runEnvironmentReport: info,
		SchemaVersion:        machineSchemaVersion, DryRun: true, Project: paths.ProjectName, RunName: optionalString(runName), Note: optionalString(note),
		Revision: revision, Execute: []previewJob{}, Jobs: len(jobs), Carried: len(planned.Plan.CarriedResults), CarriedJobs: carriedJobs,
		SourceRunID: optionalString(planned.SourceRunID), UsedQueueWithSource: planned.UsedQueueWithSource, OmittedSourceJobs: planned.OmittedSourceJobs,
		BypassedQueueJobs: planned.BypassedQueueJobs,
		Warnings:          append(planned.Warnings, info.Environment.Warnings()...), UncommittedFiles: projectrun.UncommittedCode(planned, cwd), TotalEstimate: planned.TotalEstimate, Smoke: trial,
	}
	for _, job := range jobs {
		if planned.Plan.Execute[job.ID] {
			preview.Execute = append(preview.Execute, previewJob{
				JobID: job.ID, JobName: optionalString(job.Name), DependsOnRerun: optionalString(planned.Plan.RerunDependencies[job.ID]),
				Estimate:        planned.Estimates[job.ID],
				ResubmitOptions: planned.Plan.ResubmitOptions[job.ID],
			})
		}
	}
	if jsonOutput {
		return printMachineJSON(preview)
	}
	fmt.Println(colorKeyValueMessage(fmt.Sprintf("dry run: run project=%s%s would execute %d of %d job(s), carrying %d result(s)", paths.ProjectName, strings.Join(optionalField(" run_name", runName), ""), len(preview.Execute), preview.Jobs, preview.Carried), green))
	fmt.Print(projectrun.SavedRunNotice(planned.SourceRunID, planned.BypassedQueueJobs))
	fmt.Println(preview.EnvironmentSummary)
	printCarriedPreview(preview.CarriedJobs)
	for _, job := range preview.Execute {
		fmt.Printf("  execute job_id=%s", job.JobID)
		if job.JobName != nil {
			fmt.Printf(" job_name=%s", *job.JobName)
		}
		if job.DependsOnRerun != nil {
			fmt.Printf(" depends_on_rerun=%s", *job.DependsOnRerun)
		}
		if len(job.ResubmitOptions) > 0 {
			fmt.Printf(" resubmit_executor_options=[%s]", strings.Join(job.ResubmitOptions, " "))
		}
		if job.Estimate == nil {
			fmt.Print(" estimate=unavailable")
		} else {
			fmt.Printf(" estimate_median=%s estimate_range=%s..%s estimate_samples=%d estimate_match=%s",
				formatUsageWall(job.Estimate.MedianSeconds, false),
				formatUsageWall(job.Estimate.MinSeconds, false), formatUsageWall(job.Estimate.MaxSeconds, false),
				job.Estimate.Samples, job.Estimate.MatchLevel)
		}
		fmt.Println()
	}
	for _, warning := range preview.Warnings {
		fmt.Println(yellow(warning))
	}
	if preview.TotalEstimate == nil {
		fmt.Println("estimated run duration unavailable: one or more jobs have no successful history")
	} else {
		concurrency := "none"
		if preview.TotalEstimate.Concurrency > 0 {
			concurrency = fmt.Sprint(preview.TotalEstimate.Concurrency)
		}
		fmt.Printf("estimated run duration=%s method=%s concurrency=%s\n",
			formatUsageWall(preview.TotalEstimate.Seconds, false), preview.TotalEstimate.Method, concurrency)
	}
	if note != "" {
		fmt.Printf("  note: %s\n", note)
	}
	if trial != nil {
		then := ""
		if trial.ThenRun {
			then = ", then start this run once every job passed"
		}
		fmt.Println(colorKeyValueMessage(fmt.Sprintf("smoke: would first try %d job(s) in project=%s%s", len(trial.Try), trial.Project, then), green))
		for _, id := range trial.Try {
			fmt.Printf("  try job_id=%s\n", id)
		}
	}
	if planned.UsedQueueWithSource {
		fmt.Print(projectrun.SourceNotice(planned.SourceRunID, planned.OmittedSourceJobs, hintLocation(paths)))
	}
	fmt.Printf("revision=%s\n", revision)
	warnUncommittedCode(preview.UncommittedFiles, preview.Execute)
	return 0
}

func printCarriedPreview(jobs []projectrun.CarriedJobPreview) {
	if len(jobs) == 0 {
		return
	}
	counts := make(map[string]int)
	for _, job := range jobs {
		counts[job.Status]++
	}
	for _, status := range []string{"success", "failed", "cancelled", "unknown", "blocked", "unfinished"} {
		if counts[status] > 0 {
			fmt.Printf("  carried status=%s jobs=%d\n", status, counts[status])
		}
	}
	for _, job := range jobs {
		if job.Status == model.StatusSuccess && !job.Accepted {
			continue
		}
		exitCode := "unknown"
		if job.ExitCode != nil {
			exitCode = fmt.Sprint(*job.ExitCode)
		}
		fmt.Printf("  carried job_id=%s status=%s source_run_id=%s source_job_id=%s run_id=%s attempt_job_id=%s attempt_id=%s exit_code=%s accepted=%t\n",
			job.JobID, job.Status, job.SourceRunID, job.SourceJobID, job.RunID, job.AttemptJobID, job.AttemptID, exitCode, job.Accepted)
	}
}

// warnUncommittedCode prints a warning for each file an executed job runs
// that the run's source record would not hold, naming the jobs that run it.
func warnUncommittedCode(files []projectrun.UncommittedFile, executed []previewJob) {
	names := make(map[string]string, len(executed))
	for _, job := range executed {
		if job.JobName != nil {
			names[job.JobID] = *job.JobName
		}
	}
	for _, file := range files {
		path := previewCodePath(file.Root, file.Path)
		jobs := previewJobsText(file.JobIDs, names)
		var state string
		switch file.State {
		case sourcerev.FileUntracked:
			state = "is untracked"
		case sourcerev.FileIgnored:
			state = "is ignored"
		case sourcerev.FileModified:
			state = "has uncommitted changes"
		default:
			printWarningf("WARNING: %s runs %s, but whether the %s repository %s holds it could not be checked: %s", jobs, path, file.VCS, file.Root, file.Error)
			continue
		}
		printWarningf("WARNING: %s runs %s, which %s in the %s repository %s, so the commit the run records will not hold it; commit it to record the code the run executes", jobs, path, state, file.VCS, file.Root)
	}
}

// The repository root is resolved, but the JSON path keeps the spelling
// the job used. A symlinked working directory can put them under different
// prefixes even when the file is in that repository.
func previewCodePath(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	if target, err := filepath.EvalSymlinks(path); err == nil {
		if rel, err := filepath.Rel(root, target); err == nil && filepath.IsLocal(rel) {
			return rel
		}
	}
	return path
}

// previewJobsText names up to three jobs by name, or by ID when unnamed:
// "job train", "jobs train, eval", or "jobs a, b, c and 2 more".
func previewJobsText(ids []string, names map[string]string) string {
	const shown = 3
	var labels []string
	for _, id := range ids[:min(len(ids), shown)] {
		if name := names[id]; name != "" {
			labels = append(labels, name)
		} else {
			labels = append(labels, id)
		}
	}
	text := strings.Join(labels, ", ")
	if len(ids) > shown {
		text += fmt.Sprintf(" and %d more", len(ids)-shown)
	}
	if len(ids) == 1 {
		return "job " + text
	}
	return "jobs " + text
}
