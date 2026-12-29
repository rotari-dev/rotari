package supervisor

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/attachment"
	"github.com/rotari-dev/rotari/internal/budget"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobcontrol"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// StartRun starts an async run inside the supervisor and returns at once.
// onDone, if not nil, releases this request's server run slot when execution
// finishes or the request replays an already accepted start.
func (ops Operations) StartRun(request server.Request, onDone func()) (server.Response, error) {
	if request.ContinueRunID != "" {
		started, err := ops.prepareContinuation(request)
		if err != nil {
			return server.Response{}, err
		}
		stream := ops.progressStream(request, started, nil)
		started.runner.Warnf = stream.warnf
		go func() {
			if onDone != nil {
				defer onDone()
			}
			var failed *projectrun.ExecutionError
			if _, err := ops.runWithAttachmentMonitor(started.runner, started.paths, started.runID, started.options, stream.observer); err != nil && !errors.As(err, &failed) {
				ops.logf("continued run %s failed: %v", started.runID, err)
			}
			ops.logRunEnd(started.runID, stream)
		}()
		runDir, err := state.SafeJoin(started.paths.RunsDir, started.runID)
		if err != nil {
			return server.Response{}, err
		}
		return server.Response{
			RunID: started.runID,
			Message: fmt.Sprintf("=== Run continued ===\n  Project: %s\n  Run: %s\n  Directory: %s\n\nWait for it:\n  rotari wait -r %s\n",
				ops.Project, started.runID, runDir, started.runID),
		}, nil
	}
	started, err := ops.beginRun(request)
	if err != nil {
		return server.Response{}, err
	}
	if started.duplicate {
		if onDone != nil {
			onDone()
		}
		return server.Response{
			RunID: started.runID,
			Message: fmt.Sprintf("=== Run already accepted ===\n  Project: %s\n  Run: %s\n\nWait for it:\n  rotari wait -r %s\n\nCheck status:\n  rotari show -r %s\n",
				request.QueueName, started.runID, started.runID, started.runID),
		}, nil
	}
	runDir, err := state.SafeJoin(started.paths.RunsDir, started.runID)
	if err != nil {
		return server.Response{}, err
	}
	stream := ops.progressStream(request, started, nil)
	started.runner.Warnf = stream.warnf
	go func() {
		if onDone != nil {
			defer onDone()
		}
		var failed *projectrun.ExecutionError
		if _, err := ops.runWithAttachmentMonitor(started.runner, started.paths, started.runID, started.options, stream.observer); err != nil && !errors.As(err, &failed) {
			// Run logged a failure of the run itself already.
			ops.logf("async run %s failed: %v", started.runID, err)
		}
		ops.logRunEnd(started.runID, stream)
	}()
	message := fmt.Sprintf("=== Run started ===\n  Project: %s\n%s  Run: %s\n  Directory: %s\n\nWait for it:\n  rotari wait -r %s\n\nCheck status:\n  rotari show -r %s\n\nCancel run:\n  rotari cancel %s\n",
		request.QueueName, smokeStartDetails(started.smoke), model.RunLabel(started.runID, request.RunName), runDir, started.runID, started.runID, started.runID)
	warnings := append(append([]string(nil), started.warnings...), model.DetectSchedulerJob(os.Getenv).Warnings()...)
	return server.Response{RunID: started.runID, Message: message, Notice: sourceNotice(started), QueueBypass: started.queueBypass, InterruptedRuns: started.interruptedRunIDs, Warnings: warnings}, nil
}

// runWithAttachmentMonitor keeps cancellation-on-disconnect enforceable even
// when a client is killed without running cleanup. Session locks remain held
// across suspension; an unverifiable remote session is conservatively live.
func (ops Operations) runWithAttachmentMonitor(runner projectrun.Runner, paths state.ProjectPaths, runID string, options projectrun.Options, observer projectrun.Observer) (int, error) {
	// A panic ends the supervisor: log it with the run first, then let it
	// end the supervisor, whose crash report goes to the run's coordinator
	// log (CaptureOutput) and which leaves the run interrupted for the next
	// command to find.
	defer func() {
		if recovered := recover(); recovered != nil {
			ops.logf("run %s: supervisor panic: %v\n%s", runID, recovered, debug.Stack())
			panic(recovered)
		}
	}()
	// One in a dispatcher goroutine, which this cannot recover, ends it too.
	runner.Panicked = func(recovered any, stack []byte) {
		ops.logf("run %s: supervisor panic in a dispatcher goroutine: %v\n%s", runID, recovered, stack)
	}
	stop := make(chan struct{})
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				live, stale, err := attachment.Scan(paths, runID)
				_ = live // Unknown liveness remains attached; only proved-stale sessions act.
				if err != nil {
					ops.logf("run %s attachment scan failed: %v", runID, err)
					continue
				}
				for _, client := range stale {
					status := model.RunClientStatus{State: model.RunClientDetached, Reason: model.RunClientReasonEOF}
					handled := true
					if client.Disconnect == server.DisconnectActionCancel {
						status.State, status.Reason = model.RunClientCancelling, model.RunClientReasonCancel
						if _, cancelErr := ops.Controller.Cancel(paths.BaseDir, paths.ProjectName, runID, nil, false, jobcontrol.CancelFromDisconnect); cancelErr != nil {
							phase, phaseErr := project.RunPhaseOf(paths, runID)
							handled = phaseErr == nil && phase != project.RunPhaseRunning
							if !handled {
								ops.logf("run %s cancellation after client %s disconnect failed: %v", runID, client.ID, cancelErr)
							}
						}
					}
					if client.Initiator {
						if err := ops.Runner.SetRunClientStatus(paths, runID, status); err != nil {
							ops.logf("run %s client status after disconnect failed: %v", runID, err)
						}
					}
					if handled {
						if err := attachment.Forget(paths, client.ID); err != nil {
							ops.logf("run %s failed to acknowledge disconnected client %s: %v", runID, client.ID, err)
						}
					}
				}
			}
		}
	}()
	exitCode, err := runner.Run(paths, options, observer)
	close(stop)
	<-monitorDone
	return exitCode, err
}

// Run executes a run inside the supervisor, reporting progress to the
// attached client, and returns once it has finished.
func (ops Operations) Run(request server.Request, progress func(server.Response)) (string, int, error) {
	if request.ContinueRunID != "" {
		started, err := ops.prepareContinuation(request)
		if err != nil {
			return "", 1, err
		}
		stream := ops.progressStream(request, started, progress)
		started.runner.Warnf = stream.warnf
		for _, warning := range started.warnings {
			stream.warnf("%s", warning)
		}
		progress(server.Response{RunID: started.runID})
		exitCode, err := ops.runWithAttachmentMonitor(started.runner, started.paths, started.runID, started.options, stream.observer)
		ops.logRunEnd(started.runID, stream)
		if err != nil {
			return "", 1, err
		}
		return fmt.Sprintf("=== Run continued ===\n  Project: %s\n  Run: %s\n  Exit code: %d", ops.Project, started.runID, exitCode), exitCode, nil
	}
	started, err := ops.beginRun(request)
	if err != nil {
		return "", 1, err
	}

	paths, runID := started.paths, started.runID
	stream := ops.progressStream(request, started, progress)
	started.runner.Warnf = stream.warnf
	// Unlike an async start, the attached client reads warnings from the
	// journal, not the startup response.
	for _, warning := range started.warnings {
		stream.warnf("%s", strings.TrimPrefix(warning, "warning: "))
	}
	exitCode, err := ops.runWithAttachmentMonitor(started.runner, paths, runID, started.options, stream.observer)
	ops.logRunEnd(runID, stream)
	if err != nil {
		return "", 1, err
	}
	// The client reads the completion from the run's files, as wait does
	// (cmd/rotari run_completion.go), so this message only closes the request.
	return fmt.Sprintf("=== Run finished ===\n  Project: %s\n  Run: %s\n  Exit code: %d", request.QueueName, runID, exitCode), exitCode, nil
}

func (ops Operations) prepareContinuation(request server.Request) (startedRun, error) {
	runID := request.ContinueRunID
	if !state.IsValidPathElement(runID) {
		return startedRun{}, fmt.Errorf("invalid run ID %q", runID)
	}
	paths, err := state.ResolveProjectPaths(ops.BaseDir, ops.Project)
	if err != nil {
		return startedRun{}, err
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return startedRun{}, err
	}
	options, err := projectrun.LoadRunOptions(runDir)
	if err != nil {
		return startedRun{}, err
	}
	savedEnvironment, environmentChanged, err := projectrun.ContinuationEnvironment(runDir, options)
	if err != nil {
		return startedRun{}, err
	}
	if len(environmentChanged) > 0 && !request.AcceptEnvironmentChange {
		return startedRun{}, errors.New(projectrun.EnvironmentChangedRefusal(environmentChanged, savedEnvironment != nil))
	}
	assessment, err := project.AssessExecutionsIn(paths, runID, savedEnvironment.Environ())
	if err != nil {
		return startedRun{}, fmt.Errorf("assess executions before continuation: %w", err)
	}
	var uncertain []string
	for _, execution := range assessment.Executions {
		if execution.State == "unknown" || execution.State == "active" && execution.Backend == "ssh" {
			unit := execution.JobID
			if execution.AttemptID != "" {
				unit += "/" + execution.AttemptID
			}
			if execution.Reason != "" {
				unit += ": " + execution.Reason
			}
			uncertain = append(uncertain, unit)
		}
	}
	if len(uncertain) > 0 {
		return startedRun{}, fmt.Errorf("cannot safely continue run %s while executions are uncertain or cannot be reattached: %s", runID, strings.Join(uncertain, "; "))
	}
	owner, err := ops.Runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		return startedRun{}, fmt.Errorf("read coordinator generation: %w", err)
	}
	runner, err := ops.Runner.Takeover(paths, projectrun.TakeoverOptions{
		RunID: runID, ExpectedGeneration: owner.Generation,
		ExpectedRevision: request.ExpectedRecoveryRevision,
		AssumeStopped:    request.AssumeStopped, Executions: assessment.Executions,
		EnvironmentChanged: environmentChanged,
	})
	if err != nil {
		return startedRun{}, err
	}
	// After the takeover, which records the allocation this process really
	// runs in.
	if err := savedEnvironment.Restore(); err != nil {
		return startedRun{}, err
	}
	options.Continue = true
	clientStatus := model.RunClientStatus{Mode: model.RunClientModeSync, State: model.RunClientAttached}
	if request.Async {
		clientStatus = model.RunClientStatus{Mode: model.RunClientModeAsync, State: model.RunClientDetached, Reason: model.RunClientReasonAsync}
	}
	if err := runner.SetRunClientStatus(paths, runID, clientStatus); err != nil {
		return startedRun{}, fmt.Errorf("record continuation client status: %w", err)
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return startedRun{}, fmt.Errorf("read continued run snapshot: %w", err)
	}
	if files.CommandsErr != nil {
		return startedRun{}, fmt.Errorf("read continued run commands: %w", files.CommandsErr)
	}
	jobs := model.QueueToJobs(files.Commands.Commands)
	ops.captureOutput(paths, runID, jobs)
	warnings := make([]string, 0, 1)
	if len(environmentChanged) > 0 {
		warnings = append(warnings, "coordinator environment differs for: "+strings.Join(environmentChanged, ", "))
	}
	return startedRun{
		paths: paths, runID: runID, options: options, runner: runner,
		submitted: len(jobs), total: len(jobs), warnings: warnings,
	}, nil
}

// startedRun is a run that Begin has recorded and that is ready to execute.
type startedRun struct {
	paths     state.ProjectPaths
	runID     string
	duplicate bool
	options   projectrun.Options
	// runner runs it: ops.Runner, or for a smoke run one that judges it.
	runner projectrun.Runner
	// submitted and total count the jobs the run executes and the queue's
	// jobs.
	submitted, total    int
	sourceRunID         string
	queueBypass         server.QueueBypass
	usedQueueWithSource bool
	omittedSourceJobs   []string
	interruptedRunIDs   []string
	warnings            []string
	// hintLocation renders the location options of printed commands as the
	// requesting CLI would; empty names --basedir.
	hintLocation string
	// A valid job ID may occupy the optional journal's path.
	progressJobIDCollision bool
	// smoke is the trial a smoke run tries, nil for any other run.
	smoke *smokeTrial
}

// captureOutput sends the supervisor's own output to the coordinator log of
// the run it has accepted (Operations.CaptureOutput). A job whose ID is the
// log's name keeps its path, and a log that cannot be opened is reported in
// server.log; either way the run goes on with its output discarded.
func (ops Operations) captureOutput(paths state.ProjectPaths, runID string, jobs []model.JobSpec) {
	if ops.CaptureOutput == nil {
		return
	}
	for _, job := range jobs {
		if job.ID == state.CoordinatorLogFileName {
			ops.logf("run %s coordinator log disabled: job ID %s uses its path; the coordinator's output is discarded", runID, state.CoordinatorLogFileName)
			return
		}
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err == nil {
		err = ops.CaptureOutput(runDir)
	}
	if err != nil {
		ops.logf("run %s coordinator log failed: %v; the coordinator's output is discarded", runID, err)
	}
}

// beginRun validates a run request and records the new run with Begin, under
// the project's state lock.
func (ops Operations) beginRun(request server.Request) (startedRun, error) {
	prepared, err := ops.prepareRun(request)
	if err != nil {
		return startedRun{}, err
	}
	defer prepared.release()
	if prepared.existingRunID != "" {
		return startedRun{paths: prepared.paths, runID: prepared.existingRunID, duplicate: true}, nil
	}
	if prepared.smoke != nil {
		request = smokeRunRequest(request)
	}
	request = withPlannedSelection(request, prepared.planned)
	request.SourceRunID = prepared.sourceRunID
	runID := ops.NewRunID()
	clientStatus := model.RunClientStatus{Mode: model.RunClientModeSync, State: model.RunClientAttached}
	if request.Async {
		clientStatus = model.RunClientStatus{Mode: model.RunClientModeAsync, State: model.RunClientDetached, Reason: model.RunClientReasonAsync}
	}
	options := runRequestOptions(request, runID)
	options.Executor = prepared.executor
	if prepared.smoke != nil {
		options.WrittenIndexDir = smoke.WrittenIndexDir
	}
	if err := attachment.EnableRun(prepared.paths, runID); err != nil {
		return startedRun{}, fmt.Errorf("failed to initialize run attachments: %w", err)
	}
	if !request.Async && request.ClientSessionID != "" {
		if err := attachment.Bind(prepared.paths, request.ClientSessionID, runID); err != nil {
			return startedRun{}, fmt.Errorf("failed to accept client attachment: %w", err)
		}
	}
	start := projectrun.Start{
		RunID: runID, RunName: request.RunName, Note: request.Note, ClientStatus: clientStatus,
		CWD: request.CWD, ConfigPath: request.ConfigPath, FileConfig: request.FileConfig,
		LaunchOrigin: request.LaunchOrigin, StartedBy: request.StartedBy, Notify: request.Notify, Options: options,
	}
	if prepared.requestFingerprint != "" {
		start.RequestRevision = request.IfRevision
		start.RequestFingerprint = prepared.requestFingerprint
	}
	start.Concurrency = prepared.concurrency(request)
	start.Environment = &request.Environment
	if prepared.snapshotFromSource {
		start.Snapshot = &prepared.queue
	}
	// Execute runs what was planned here, under this lock.
	start.Plan = &projectrun.PlannedRun{Queue: prepared.queue, Plan: prepared.plan, SharedLimits: prepared.sharedLimits, RunBudget: prepared.runBudget}
	if err := ops.Runner.Begin(prepared.paths, start); err != nil {
		return startedRun{}, err
	}
	jobs := model.QueueToJobs(prepared.queue.Commands)
	ops.captureOutput(prepared.paths, runID, jobs)
	runner := ops.Runner
	if prepared.smoke != nil {
		// The run is recorded; a record it cannot write leaves it a plain
		// run whose jobs still run, as the log says.
		if err := ops.writeSmokeRecord(prepared.paths, runID, prepared.smoke); err != nil {
			ops.logf("smoke run %s: write its record: %v", runID, err)
		}
		runner = ops.smokeRunner(runner, options, prepared.smoke)
	}
	progressJobIDCollision := false
	for _, job := range jobs {
		if job.ID == state.ProgressFileName {
			progressJobIDCollision = true
			break
		}
	}
	return startedRun{
		paths: prepared.paths, runID: runID, options: options, runner: runner,
		submitted: len(prepared.plan.Execute), total: len(jobs),
		sourceRunID: prepared.sourceRunID, usedQueueWithSource: prepared.usedQueueWithSource,
		queueBypass:            prepared.queueBypass,
		omittedSourceJobs:      prepared.omittedSourceJobs,
		interruptedRunIDs:      prepared.interruptedRunIDs,
		warnings:               prepared.warnings,
		hintLocation:           request.HintLocation,
		progressJobIDCollision: progressJobIDCollision,
		smoke:                  prepared.smoke,
	}, nil
}

// preparedRun is a run request that passed validation while its caller holds
// the project's state lock.
type preparedRun struct {
	paths               state.ProjectPaths
	existingRunID       string
	requestFingerprint  string
	queue               model.Queue
	plan                run.Plan
	executor            string
	snapshotFromSource  bool
	queueBypass         server.QueueBypass
	usedQueueWithSource bool
	omittedSourceJobs   []string
	interruptedRunIDs   []string
	warnings            []string
	// sourceRunID is the request's reference run, resolved before the new
	// run is recorded; see projectrun.ReferenceRun.
	sourceRunID string
	// planned is the request as planned; see projectrun.PlannedRun.Request.
	planned projectrun.PlanRequest
	// sharedLimits are the limits the run shares with other runs; see
	// projectrun.PlannedRun.SharedLimits.
	sharedLimits []model.SharedLimits
	// runBudget is the run's own usage budget; see
	// projectrun.PlannedRun.RunBudget.
	runBudget *budget.Table
	// smoke is the trial a smoke run tries, nil for any other run.
	smoke   *smokeTrial
	release func()
}

func (prepared preparedRun) concurrency(request server.Request) *model.RunConcurrency {
	limits := &model.RunConcurrency{
		DefaultExecutor: prepared.executor,
		Executors:       make(map[string]model.ConcurrencyLimit),
		Arrays:          make(map[string]int),
		Shared:          prepared.sharedLimits,
	}
	for _, command := range prepared.queue.Commands {
		name := command.Executor
		if name == "" {
			name = prepared.executor
		}
		if command.ArrayConcurrency > 0 {
			limits.Arrays[command.ID] = command.ArrayConcurrency
		}
		if _, ok := limits.Executors[name]; ok {
			continue
		}
		limit, option := request.ExecutorSettings.LaneLimit(name, request.LocalConcurrency, request.BatchMaxActive)
		source := request.ConcurrencySources[option]
		if source == "" {
			source = "default"
		}
		limits.Executors[name] = model.ConcurrencyLimit{Limit: limit, Option: option, Source: source}
	}
	if request.TotalConcurrency > 0 {
		limits.Total = &model.ConcurrencyLimit{Limit: request.TotalConcurrency, Option: "total-concurrency", Source: request.ConcurrencySources["total-concurrency"]}
	}
	for key, limit := range request.TagConcurrency {
		if limits.Tags == nil {
			limits.Tags = make(map[string]model.ConcurrencyLimit, len(request.TagConcurrency))
		}
		limits.Tags[key] = model.ConcurrencyLimit{Limit: limit, Option: "tag-concurrency", Source: request.ConcurrencySources[TagConcurrencySource(key)]}
	}
	return limits
}

// TagConcurrencySource is the key of Request.ConcurrencySources that says
// where the run's limit of tag key came from.
func TagConcurrencySource(key string) string {
	return "tag-concurrency:" + key
}

// prepareRun validates a run request and takes the project's state lock. On
// success the caller must call release.
func (ops Operations) prepareRun(request server.Request) (preparedRun, error) {
	if mode := request.Environment.Mode; mode != "" && mode != model.EnvModeAll && mode != model.EnvModeNone {
		return preparedRun{}, fmt.Errorf("invalid environment mode %q (choose ALL or NONE)", mode)
	}
	if ops.Project != "" && request.QueueName != ops.Project {
		return preparedRun{}, fmt.Errorf("this supervisor runs project %q, not %q", ops.Project, request.QueueName)
	}
	if request.LocalConcurrency < 0 || request.BatchMaxActive < 0 {
		return preparedRun{}, errors.New("concurrency must not be negative (0 means no limit)")
	}
	if err := request.ExecutorSettings.Validate(); err != nil {
		return preparedRun{}, err
	}
	if request.TotalConcurrency < 0 {
		return preparedRun{}, errors.New("total concurrency must not be negative (0 means no limit)")
	}
	for key, limit := range request.TagConcurrency {
		if !model.ValidTagKey(key) || limit < 1 {
			return preparedRun{}, fmt.Errorf("invalid tag concurrency %s=%d: want a tag key and a positive integer", key, limit)
		}
	}
	if err := jobfilter.ValidateRetryConditions(request.RetryOn, request.NoRetryOn); err != nil {
		return preparedRun{}, err
	}
	// A guarded start is recorded as accepted with its revision, so the same
	// preview starts one run; only an asynchronous start replays it.
	var requestFingerprint string
	if request.IfRevision != "" {
		fingerprint, err := startRequestFingerprint(request)
		if err != nil {
			return preparedRun{}, err
		}
		requestFingerprint = fingerprint
	}
	var trial *smokeTrial
	var smokePlanErr error
	if request.Smoke != nil {
		trial, smokePlanErr = ops.planSmoke(request)
		if smokePlanErr != nil && !errors.Is(smokePlanErr, project.ErrRevisionChanged) {
			// A repeated start is answered below with its accepted run,
			// whatever became of the project it was planned from.
			if repeated, err := ops.repeatedStart(request); err != nil || !repeated {
				return preparedRun{}, errors.Join(smokePlanErr, err)
			}
		}
	}
	paths, err := state.ResolveProjectPaths(ops.BaseDir, request.QueueName)
	if err != nil {
		return preparedRun{}, err
	}
	if ops.Project == "" {
		if err := os.MkdirAll(paths.ProjectDir, state.DirectoryMode()); err != nil {
			return preparedRun{}, err
		}
	} else if info, err := os.Stat(paths.ProjectDir); err != nil {
		return preparedRun{}, fmt.Errorf("project disappeared before run acceptance: %w", err)
	} else if !info.IsDir() {
		return preparedRun{}, fmt.Errorf("project %q is no longer a directory", paths.ProjectName)
	}
	release, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		return preparedRun{}, err
	}
	if request.Async && requestFingerprint != "" {
		runID, err := findAcceptedStart(paths, request, requestFingerprint)
		if err != nil {
			release()
			return preparedRun{}, err
		}
		if runID != "" {
			return preparedRun{
				paths: paths, existingRunID: runID, requestFingerprint: requestFingerprint, release: release,
			}, nil
		}
	}
	if smokePlanErr != nil {
		release()
		return preparedRun{}, smokePlanErr
	}
	if err := project.EnsureStartable(paths); err != nil {
		release()
		return preparedRun{}, err
	}
	planned, err := ops.planProjectRun(paths, request, trial)
	if err != nil {
		release()
		return preparedRun{}, err
	}
	queue, plan, sourceRunID := planned.Queue, planned.Plan, planned.SourceRunID
	resolvedExecutor, err := resolveQueueExecutor(ops.Runner.Executors, queue, request.Executor)
	if err != nil {
		release()
		return preparedRun{}, err
	}
	inspection, err := project.InspectWithoutCleanup(paths)
	if err != nil {
		release()
		return preparedRun{}, err
	}
	var interrupted []string
	for _, current := range inspection.OpenRuns() {
		if current.State == project.Interrupted {
			interrupted = append(interrupted, current.RunID)
		}
	}
	bypass := queueBypass(planned)
	if trial != nil {
		bypass = trial.queueBypass
	}
	return preparedRun{
		paths: paths, queue: queue, plan: plan, executor: resolvedExecutor,
		requestFingerprint: requestFingerprint,
		queueBypass:        bypass,
		snapshotFromSource: planned.SnapshotFromSource, usedQueueWithSource: planned.UsedQueueWithSource,
		omittedSourceJobs: planned.OmittedSourceJobs, sourceRunID: sourceRunID, planned: planned.Request, sharedLimits: planned.SharedLimits, runBudget: planned.RunBudget, release: release,
		interruptedRunIDs: interrupted, warnings: planned.Warnings, smoke: trial,
	}, nil
}

func queueBypass(planned projectrun.PlannedRun) server.QueueBypass {
	if planned.BypassedQueueJobs == 0 {
		return server.QueueBypass{}
	}
	return server.QueueBypass{SourceRunID: planned.SourceRunID, BypassedQueueJobs: planned.BypassedQueueJobs}
}

// planProjectRun plans request's run of paths' project, whose state lock the
// caller holds: a smoke run's trial queue, or else the project's queue at the
// revision request requires. Planning happens before Begin changes the
// project's last run, so a planning error creates no incomplete run.
func (ops Operations) planProjectRun(paths state.ProjectPaths, request server.Request, trial *smokeTrial) (projectrun.PlannedRun, error) {
	if trial != nil {
		planned, err := ops.Runner.PlanRun(paths, trial.queue, projectrun.PlanRequest{
			CWD:      request.CWD,
			Executor: request.Executor, ExecutorOptions: request.ExecutorOptions, Settings: request.ExecutorSettings,
			WatchDirs: request.WatchDirs, ExpectWritten: request.ExpectWritten,
			FileConfig: request.FileConfig,
		})
		// The trial queue is the run's snapshot; the smoke project's own
		// queue is left alone.
		planned.SnapshotFromSource = true
		return planned, err
	}
	revision, err := projectrun.CheckRunQueueRevision(paths, request.IfRevision)
	if err != nil {
		return projectrun.PlannedRun{}, err
	}
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		return projectrun.PlannedRun{}, err
	}
	planned, err := ops.Runner.PlanRun(paths, queue, planRequest(request))
	if err != nil {
		return projectrun.PlannedRun{}, err
	}
	if err := projectrun.CheckRunPlanRevision(request.IfRevision, revision, planned); err != nil {
		return projectrun.PlannedRun{}, err
	}
	return planned, nil
}

// withPlannedSelection returns request with the selection its run executes,
// which planning applies already for a source run in another project.
func withPlannedSelection(request server.Request, planned projectrun.PlanRequest) server.Request {
	request.Selection, request.JobIDs, request.Filter, request.MatchBy = planned.Selection, planned.JobIDs, planned.Filter, planned.MatchBy
	request.ScopeStage, request.ScopeMatrix = planned.Scope.Stage, planned.Scope.Matrix
	return request
}

func sourceNotice(started startedRun) string {
	location := started.hintLocation
	if location == "" {
		location = project.ExplicitCommandLocation(started.paths)
	}
	var notice string
	if started.usedQueueWithSource {
		notice = "\n" + projectrun.SourceNotice(started.sourceRunID, started.omittedSourceJobs, location)
	}
	return notice
}

// resolveQueueExecutor returns the run's default executor, requested or the
// planned snapshot's, and checks that it and every job's executor are known.
func resolveQueueExecutor(executors executor.Registry, queue model.Queue, requested string) (string, error) {
	requested = projectrun.DefaultExecutor(queue, requested)
	if !executors.Known(requested) {
		return "", fmt.Errorf("unsupported executor: %s", requested)
	}
	for _, queued := range queue.Commands {
		executor := queued.Executor
		if executor == "" {
			executor = requested
		}
		if !executors.Known(executor) {
			return "", fmt.Errorf("unsupported executor: %s", executor)
		}
	}
	return requested, nil
}

// planRequest returns what planning request's run needs.
func planRequest(request server.Request) projectrun.PlanRequest {
	return projectrun.PlanRequest{
		OptionsRevision: request.OptionsRevision,
		CWD:             request.CWD,
		Executor:        request.Executor, ExecutorOptions: request.ExecutorOptions, Settings: request.ExecutorSettings,
		WatchDirs: request.WatchDirs, ExpectWritten: request.ExpectWritten,
		Selection: request.Selection, JobIDs: request.JobIDs, Scope: requestScope(request), Filter: request.Filter,
		SourceRunID: request.SourceRunID, SourcePolicy: projectrun.SourcePolicy(request.SourcePolicy), SourceProject: request.SourceProject,
		CopyAttempts: request.CopyAttempts, CopyJobIDs: request.CopyJobIDs,
		UseResubmitOptions: request.UseResubmitOptions,
		PartialArray:       request.PartialArray, MatchBy: request.MatchBy,
		FileConfig: request.FileConfig,
	}
}

// requestScope returns the stage or matrix that narrows a run request's
// selection.
func requestScope(request server.Request) model.CommandSelector {
	return model.CommandSelector{Stage: request.ScopeStage, Matrix: request.ScopeMatrix}
}

// runRequestOptions converts a run request into the options of run runID.
func runRequestOptions(request server.Request, runID string) projectrun.Options {
	envMode := request.Environment.Mode
	if envMode == "" {
		envMode = model.EnvModeAll
	}
	return projectrun.Options{
		RunID: runID, RunName: request.RunName,
		LocalConcurrency: request.LocalConcurrency, BatchMaxActive: request.BatchMaxActive,
		TotalLimit: request.TotalConcurrency, TagLimits: request.TagConcurrency, Retry: request.Retry, RetryOn: request.RetryOn, NoRetryOn: request.NoRetryOn,
		Executor: request.Executor, ExecutorOptions: request.ExecutorOptions, Settings: request.ExecutorSettings,
		EnvMode: envMode, EnvPass: request.Environment.Pass, EnvSet: request.EnvironmentSet, SaveEnv: request.SaveEnvironment,
		WatchDirs: request.WatchDirs, ExpectWritten: request.ExpectWritten,
		Selection: request.Selection, JobIDs: request.JobIDs, Scope: requestScope(request), Filter: request.Filter,
		SourceRunID: request.SourceRunID, PartialArray: request.PartialArray,
		MatchBy: request.MatchBy,
	}
}

// progressObserver journals the same stream for sync and async runs, regardless
// of Quiet, and optionally forwards it to the attached client. A journal error
// disables further writes (a failed write may have left a partial line), logs
// once, and never prevents execution or forwarding.
func (ops Operations) progressObserver(request server.Request, started startedRun, progress func(server.Response)) projectrun.Observer {
	return ops.progressStream(request, started, progress).observer
}

// runProgress is one run's progress stream: the observer of its jobs, and
// warnf, which journals the runner's warnings beside them.
type runProgress struct {
	observer projectrun.Observer
	warnf    func(format string, args ...any)
	// warningCount counts the warnings of the run: those in its journal, read
	// back so that warnings others journaled (state.AppendRunWarning) count
	// too, or, once the journal is gone, those that went to server.log.
	warningCount func() int
}

// progressStream starts run's progress journal and returns its stream; see
// progressObserver. Without a journal (disabled, or after a write failed),
// warnings go to server.log with the run ID instead.
func (ops Operations) progressStream(request server.Request, started startedRun, progress func(server.Response)) runProgress {
	var journal *state.ProgressJournal
	runDir, runDirErr := state.SafeJoin(started.paths.RunsDir, started.runID)
	if started.progressJobIDCollision {
		ops.logf("run %s progress journal disabled: job ID %s uses the journal path; its warnings go to this log", started.runID, state.ProgressFileName)
	} else {
		err := runDirErr
		if err == nil {
			journal, err = state.NewProgressJournal(runDir)
		}
		if err != nil {
			ops.logf("run %s progress journal failed: %v; its warnings go to this log", started.runID, err)
		}
	}
	var mu sync.Mutex
	loggedWarnings := 0
	record := func(response server.Response) {
		if journal == nil {
			return
		}
		event := model.ProgressEvent{
			OK: response.OK, Level: response.Level, Progress: response.Progress, Message: response.Message,
			RunID: response.RunID, Notice: response.Notice, InterruptedRuns: response.InterruptedRuns,
			JobID: response.JobID, Completed: response.Completed, Total: response.Total,
			Succeeded: response.Succeeded, Failed: response.Failed,
		}
		if err := journal.Append(event); err != nil {
			ops.logf("run %s progress journal failed: %v; its warnings go to this log", started.runID, err)
			journal = nil
		}
	}
	emit := func(response server.Response) {
		mu.Lock()
		defer mu.Unlock()
		record(response)
		if progress != nil {
			progress(response)
		}
	}
	warnf := func(format string, args ...any) {
		event := state.WarningEvent(started.runID, fmt.Sprintf(format, args...))
		response := server.Response{Progress: true, Level: event.Level, RunID: event.RunID, Message: event.Message}
		mu.Lock()
		defer mu.Unlock()
		record(response)
		if journal == nil {
			loggedWarnings++
			ops.logf("run %s %s", started.runID, event.Message)
		}
		if progress != nil {
			progress(response)
		}
	}
	warningCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		count := loggedWarnings
		if journal != nil {
			warnings, err := state.ReadRunWarnings(runDir, 0)
			if err != nil {
				ops.logf("run %s: read its warnings: %v", started.runID, err)
			}
			count += warnings.Count
		}
		return count
	}
	emit(server.Response{Progress: true, RunID: started.runID, Notice: sourceNotice(started), QueueBypass: started.queueBypass, InterruptedRuns: started.interruptedRunIDs, Total: started.submitted, Message: fmt.Sprintf("=== Run started ===\n  Project: %s\n%s  Run ID: %s\n  Submitted: %d\n  Excluded: %d\n  Total: %d", request.QueueName, smokeStartDetails(started.smoke), started.runID, started.submitted, started.total-started.submitted, started.total)})
	return runProgress{observer: runObserver(request, started.runID, emit), warnf: warnf, warningCount: warningCount}
}

// logRunEnd writes the run's warning count to server.log, so a look at the
// basedir's log still points at the run whose progress holds them.
func (ops Operations) logRunEnd(runID string, stream runProgress) {
	if count := stream.warningCount(); count > 0 {
		ops.logf("run %s ended with %d warning(s); rotari show --run-id %s lists them", runID, count, runID)
	}
}

// progressJobName shows a job's name in a progress block, or "-" when it
// has none.
func progressJobName(name string) string {
	if name == "" {
		return "-"
	}
	return name
}

// progressError is the line of a progress block that gives a failed job's
// error, or "" when it has none, as when its command just exited non-zero.
// The text may quote a scheduler's output, so it is folded onto one line and
// cleaned and cut like a label; show gives it whole.
func progressError(text string) string {
	text = jobstatus.SanitizeLabel([]byte(strings.Join(strings.Fields(text), " ")))
	if text == "" {
		return ""
	}
	return "\n  Error: " + text
}

// runObserver turns job starts and results into progress responses.
func runObserver(request server.Request, runID string, progress func(server.Response)) projectrun.Observer {
	if progress == nil {
		return projectrun.Observer{}
	}
	return projectrun.Observer{
		Progress: func(result model.JobResult, completed, total, succeeded, failed int) {
			message := ""
			if failure, final := strings.CutPrefix(result.Error, run.FinalFailurePrefix); final && result.ExitCode != 0 {
				failureTitle := "Job failed:"
				if request.Retry > 0 {
					failureTitle = "Job failed after retry:"
				}
				// An attempt ID locates its run, as in the "Job running" hint;
				// a bare job ID needs the run.
				attemptID, show := result.AttemptID, "rotari show -j "+result.AttemptID
				if attemptID == "" {
					attemptID, show = result.ID, fmt.Sprintf("rotari show --run-id %s --job-id %s", runID, result.ID)
				}
				message = fmt.Sprintf("%s\n  ID: %s\n  Attempt ID: %s\n  Name: %s\n  Command: %s%s\n  Show output:\n    %s",
					failureTitle,
					result.ID, attemptID, progressJobName(result.Name), strings.Join(result.Command, " "), progressError(failure), show)
			} else if strings.HasPrefix(result.Error, "retry:") {
				message = fmt.Sprintf("Retrying job: attempt=%s job=%s command=%v", strings.TrimPrefix(result.Error, "retry:"), result.ID, result.Command)
			}
			if warning := writtenWarning(result); warning != "" {
				message = strings.TrimPrefix(message+"\n"+warning, "\n")
			}
			progress(server.Response{OK: true, Progress: true, Message: message, JobID: result.ID, Completed: completed, Total: total, Succeeded: succeeded, Failed: failed})
		},
		RunFailed: func(message string) {
			progress(server.Response{Progress: true, Level: model.ProgressLevelError, RunID: runID, Message: "Run failed:\n  Error: " + message})
		},
		Started: func(job model.JobSpec) {
			message := fmt.Sprintf("Job running:\n  ID: %s\n  Attempt ID: %s\n  Name: %s\n  Command: %s\n  Show:\n    rotari show -j %s",
				job.ID, job.AttemptID, progressJobName(job.Name), strings.Join(job.Command, " "), job.AttemptID)
			progress(server.Response{OK: true, Progress: true, Message: message, JobID: job.ID})
		},
	}
}

// writtenWarning describes overlaps, unmet expectations, and inspection errors.
func writtenWarning(result model.JobResult) string {
	if len(result.WrittenOverlaps) == 0 && len(result.MissingWritten) == 0 &&
		len(result.RequiredWrittenMissing) == 0 && result.WrittenError == "" {
		return ""
	}
	job := result.Name
	if job == "" {
		job = result.ID
	}
	lines := []string{fmt.Sprintf("WARNING: files written by job %s (rotari show -j %s --artifacts):", job, result.AttemptID)}
	for _, overlap := range result.WrittenOverlaps {
		lines = append(lines, "  "+written.Describe(overlap))
	}
	if result.WrittenOverlapsOmitted > 0 {
		lines = append(lines, "  "+written.DescribeOmitted(result.WrittenOverlapsOmitted))
	}
	if len(result.MissingWritten) > 0 {
		lines = append(lines, "  "+written.DescribeMissing(result.MissingWritten))
	}
	if len(result.RequiredWrittenMissing) > 0 {
		lines = append(lines, "  required output missing: "+strings.Join(result.RequiredWrittenMissing, ", "))
	}
	if result.WrittenError != "" {
		lines = append(lines, "  "+result.WrittenError)
	}
	return strings.Join(lines, "\n")
}
