package projectrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/limits"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/sourcerev"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// Options selects and configures the work of one run.
type Options struct {
	RunID            string
	RunName          string
	LocalConcurrency int
	BatchMaxActive   int
	// TotalLimit and TagLimits are the run's limits of all its running
	// jobs and of those of each value of a tag key; see run.DispatchOptions.
	TotalLimit int
	TagLimits  map[string]int
	Retry      int
	// RetryOn and NoRetryOn are the run's retry conditions for jobs without
	// their own.
	RetryOn   []string
	NoRetryOn []string
	// Executor overrides the queue's default executor for jobs without one.
	Executor        string
	ExecutorOptions []string
	EnvMode         string
	EnvPass         []string
	// SaveEnv keeps the inherited environment's values until the run is
	// finished, for continuing it.
	SaveEnv bool
	EnvSet  []string
	// WatchDirs are the directories, absolute or under each job's working
	// directory, whose files an attempt changed are listed in the attempt's
	// executor.WrittenFileName.
	WatchDirs []string
	// ExpectWritten warns when a successful final attempt wrote no match.
	ExpectWritten []string
	// WrittenIndexDir is the basedir directory whose index compares the
	// files attempts wrote; empty means state.WrittenIndexDirName.
	WrittenIndexDir string
	Settings        executor.RunSettingsMap
	// Selection, JobIDs, Scope, Filter, SourceRunID, and PartialArray choose
	// which jobs execute and which carry a result forward; see run.PlanRerun.
	Selection    string
	JobIDs       []string
	Scope        model.CommandSelector
	Filter       jobfilter.Filter
	SourceRunID  string
	PartialArray bool
	MatchBy      string
	// Continue restores attempts from a run whose coordinator was replaced.
	// It is transient and never stored with ordinary run options.
	Continue bool
}

// Observer receives run progress. All fields are optional.
type Observer struct {
	// Progress is called for every job result, including retries.
	Progress func(result model.JobResult, completed, total, succeeded, failed int)
	// Started is called when a job attempt starts.
	Started func(job model.JobSpec)
	// Finished is called once when a job reaches its final result.
	Finished func(job model.JobSpec, result model.JobResult)
	// RunFailed is called by Run, before it finishes the run, when the run
	// failed after it was accepted, with the error its summary records.
	RunFailed func(message string)
}

// Execute reads the command snapshot Begin took from the queue, plans the
// selected work, runs local and batch jobs through the shared run engine,
// and writes the run summary. It returns the run's exit code. An error means
// the run could not be prepared or recorded; its exit code is then 1, and
// Execute records the error in the run's summary (see recordFailure) unless
// the coordinator was stopped, which leaves the run interrupted.
func (runner Runner) Execute(paths state.ProjectPaths, options Options, observer Observer) (int, error) {
	if runner.ownership == nil {
		var stopOwnership func()
		runner, stopOwnership = runner.watchOwnership(paths, options.RunID)
		defer stopOwnership()
	}
	var progress executionProgress
	exitCode, err := runner.execute(paths, options, observer, &progress)
	if err == nil || errors.Is(err, ErrCoordinatorStopped) || errors.Is(err, ErrContinuationUnsafe) {
		return exitCode, err
	}
	if recordErr := runner.recordFailure(paths, options, progress, err); recordErr != nil {
		if errors.Is(recordErr, ErrCoordinatorStopped) {
			return 1, recordErr
		}
		err = errors.Join(err, fmt.Errorf("record the run's failure: %w", recordErr))
	}
	return 1, err
}

// executionProgress is what execute had established when it failed, which
// recordFailure records.
type executionProgress struct {
	// runDir is the run's directory, once its ID is known valid.
	runDir    string
	startedAt string
	// jobs are the run's jobs, once their IDs are known valid.
	jobs []model.JobSpec
	// results are the jobs' final results so far: the carried ones before
	// dispatch, and every job's after it.
	results map[string]model.JobResult
	// execute, once planned, says which jobs the run executes; before it
	// every job without a result would have been.
	execute map[string]bool
	// dispatched is set once jobs may have been submitted. A failure after
	// it comes only once every dispatched job has its final result.
	dispatched bool
}

// recordFailure writes the summary of a run that execute failed after Begin
// accepted it: exit code 1, the error, and the results the run has. Each job
// without a result, which the run never started, gets a final result in its
// directory that says why (model.JobResult.NotStarted), so readers show it
// not started rather than pending, and reruns treat it as unfinished. A run
// that already has a summary, or whose directory is unknown, is left alone.
func (runner Runner) recordFailure(paths state.ProjectPaths, options Options, progress executionProgress, cause error) error {
	if progress.runDir == "" {
		return nil
	}
	if err := runner.requireOwnership(paths, options.RunID); err != nil {
		return err
	}
	summaryPath := filepath.Join(progress.runDir, "summary.json")
	if _, err := os.Lstat(summaryPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	message := runFailureMessage(cause)
	var errs []error
	if progress.jobs == nil {
		// The run failed before it read its accepted plan: none of the jobs
		// Begin took started.
		if queue, err := state.ReadQueueFile(filepath.Join(progress.runDir, "commands.json")); err == nil {
			progress.jobs = model.QueueToJobs(queue.Commands)
		} else if !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("read the run's jobs: %w", err))
		}
	}
	for _, job := range progress.jobs {
		if err := runner.requireOwnership(paths, options.RunID); err != nil {
			return err
		}
		if !state.IsValidPathElement(job.ID) {
			continue
		}
		if _, ok := progress.results[job.ID]; ok {
			continue
		}
		if progress.execute != nil && !progress.execute[job.ID] {
			continue
		}
		if progress.dispatched {
			// Every dispatched job has a final result before a failure
			// after dispatch; one without is not known to be unstarted.
			continue
		}
		jobDir, err := state.SafeJoin(progress.runDir, job.ID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		result := model.JobResult{ID: job.ID, Name: job.Name, Command: job.Command, ExitCode: 1, NotStarted: true, Error: model.NotStartedPrefix + message}
		err = runner.withOwnership(paths, options.RunID, func() error {
			if err := os.MkdirAll(jobDir, state.DirectoryMode()); err != nil {
				return err
			}
			return state.WriteJSON(filepath.Join(jobDir, state.FinalResultFileName), result)
		})
		if errors.Is(err, ErrCoordinatorStopped) {
			return err
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("record job %s not started: %w", job.ID, err))
		}
	}
	startedAt := progress.startedAt
	if startedAt == "" {
		startedAt = runner.timestamp()
	}
	summary := run.BuildRunSummary(options.RunID, options.RunName, startedAt, progress.jobs, progress.results, false, nil)
	summary.ExitCode, summary.Status, summary.Error = 1, model.StatusFailed, message
	err := runner.withOwnership(paths, options.RunID, func() error {
		return state.WriteJSON(summaryPath, summary)
	})
	if err != nil {
		errs = append(errs, fmt.Errorf("write the run summary: %w", err))
	}
	return errors.Join(errs...)
}

// runFailureMessage is the run-level error recorded for cause: one line,
// without control characters, and bounded, since it can quote a file or a
// scheduler.
func runFailureMessage(cause error) string {
	return jobstatus.SanitizeText(cause.Error(), runFailureLimit)
}

const runFailureLimit = 4096

func (runner Runner) execute(paths state.ProjectPaths, options Options, observer Observer, progress *executionProgress) (int, error) {
	if options.EnvMode == "" {
		options.EnvMode = model.EnvModeAll
	}
	if options.EnvMode != model.EnvModeAll && options.EnvMode != model.EnvModeNone {
		return 1, fmt.Errorf("invalid environment mode %q (choose ALL or NONE)", options.EnvMode)
	}
	if err := model.ValidateWatchDirs(options.WatchDirs); err != nil {
		return 1, err
	}
	if err := written.ValidateExpected(options.ExpectWritten, len(options.WatchDirs) > 0); err != nil {
		return 1, fmt.Errorf("--expect-written: %w", err)
	}
	runID := options.RunID
	if !state.IsValidPathElement(runID) {
		return 1, fmt.Errorf("invalid run ID %q", runID)
	}
	if err := runner.requireOwnership(paths, runID); err != nil {
		return 1, err
	}
	startedAt := runner.timestamp()
	lockPath, err := state.RunLockPath(paths, runID)
	if err != nil {
		return 1, err
	}
	if lock, err := state.LoadLock(lockPath); err == nil && lock.RunID == runID && lock.StartedAt != "" {
		startedAt = lock.StartedAt
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 1, fmt.Errorf("read run start: %w", err)
	}
	runDir := filepath.Join(paths.RunsDir, runID)
	progress.runDir, progress.startedAt = runDir, startedAt
	// PlanRun accepted the run's queue, with fingerprint matches applied,
	// and its selection; Begin kept them for this, so nothing is planned
	// again after acceptance.
	accepted, err := readAcceptedPlan(runDir)
	if err != nil {
		return 1, err
	}
	queue := accepted.Queue
	jobs := model.QueueToJobs(queue.Commands)
	if len(jobs) == 0 {
		return 1, fmt.Errorf("queue '%s' has no valid commands", paths.ProjectName)
	}
	for _, job := range jobs {
		if !state.IsValidPathElement(job.ID) {
			return 1, fmt.Errorf("invalid job ID %q", job.ID)
		}
	}
	progress.jobs = jobs
	if err := model.ValidateQueueDependencies(queue.Commands); err != nil {
		return 1, fmt.Errorf("invalid dependencies: %w", err)
	}
	defaultExecutor := DefaultExecutor(queue, options.Executor)
	for index := range jobs {
		if jobs[index].Executor == "" {
			jobs[index].Executor = defaultExecutor
		}
		jobs[index].EnvMode = options.EnvMode
	}
	plan := accepted.plan()
	progress.execute = plan.Execute
	progress.results = plan.CarriedResults
	// Taken before the run adds its variables to each job's environment.
	artifacts := newArtifactRecorder(runDir, jobs, []string{runner.Environment.ArrayTaskID, runner.Environment.JobDir}, runner.Store, runner.warnf)
	if err := runner.ResolveJobWorkingDirectories(paths, options, jobs); err != nil {
		return 1, err
	}
	// PlanRun checked the declarations of the jobs the run executes; this
	// adds the directories they need to each one's watched directories.
	for index := range jobs {
		if plan.Execute[jobs[index].ID] {
			if err := prepareOutputWatches(runDir, &jobs[index], options.WatchDirs); err != nil {
				return 1, err
			}
		}
	}
	if err := runner.PrepareJobEnvironments(paths, options, jobs); err != nil {
		return 1, err
	}
	var writtenFiles *writtenRecorder
	if len(options.WatchDirs) > 0 || hasOutputDeclarations(jobs) {
		writtenFiles, err = newWrittenRecorder(paths, runID, queue, runner.Store, options.WrittenIndexDir, options.ExpectWritten)
		if err != nil {
			return 1, fmt.Errorf("prepare the written-files record: %w", err)
		}
	}

	if err := os.MkdirAll(runDir, state.DirectoryMode()); err != nil {
		return 1, fmt.Errorf("failed to create run directory: %w", err)
	}
	if err := runner.withOwnership(paths, runID, func() error {
		return state.WriteJSON(filepath.Join(runDir, "commands.json"), queue)
	}); err != nil {
		return 1, fmt.Errorf("failed to save run commands: %w", err)
	}

	if injectExecuteFault != nil {
		warning, err := injectExecuteFault()
		if warning != "" {
			runner.warnf("%s", warning)
		}
		if err != nil {
			return 1, err
		}
	}
	run.ApplyCarriedOrigins(queue.Commands, plan.CarriedOrigins)
	// The first snapshot keeps a failed plan inspectable; this one records origins.
	if err := runner.withOwnership(paths, runID, func() error {
		return state.WriteJSON(filepath.Join(runDir, "commands.json"), queue)
	}); err != nil {
		return 1, fmt.Errorf("failed to save run commands: %w", err)
	}
	// Readers tell carried jobs from pending ones by these results until the
	// run writes its summary; see jobstatus.RecordedResults.
	carried := model.RunSummary{RunID: runID, Results: make([]model.JobResult, 0, len(plan.CarriedResults))}
	for _, result := range plan.CarriedResults {
		carried.Results = append(carried.Results, result)
	}
	sort.Slice(carried.Results, func(i, j int) bool { return carried.Results[i].ID < carried.Results[j].ID })
	if err := runner.withOwnership(paths, runID, func() error {
		return state.WriteJSON(filepath.Join(runDir, state.CarriedResultsFileName), carried)
	}); err != nil {
		return 1, fmt.Errorf("failed to save carried results: %w", err)
	}
	// Recorded before any job starts, so the commit IDs name the code the
	// executed jobs start with; carried jobs ran in their origin run. Each
	// attempt reads its own as it is submitted, reusing these reads at
	// first, and the run warns when it differs.
	executedDirs := make([]string, 0, len(jobs))
	for _, job := range jobs {
		if plan.Execute[job.ID] {
			executedDirs = append(executedDirs, job.WorkingDirectory)
		}
	}
	recentSources := sourcerev.NewRecent(sourcerev.RecentWindow)
	sources := recentSources.ReadAll(executedDirs)
	if err := runner.withOwnership(paths, runID, func() error {
		return state.SaveRunSources(runDir, sources)
	}); err != nil {
		return 1, fmt.Errorf("failed to save run sources: %w", err)
	}
	attemptSources := newAttemptSources(recentSources, sources)

	finalResults := make(map[string]model.JobResult, len(jobs))
	for id, result := range plan.CarriedResults {
		finalResults[id] = result
	}
	pending := make([]model.JobSpec, 0, len(jobs))
	for _, job := range jobs {
		if plan.Execute[job.ID] {
			pending = append(pending, job)
		}
	}
	// Run cancel marks only this run cancelling; stop retrying and starting
	// jobs then, since jobs not yet started have no attempt to cancel.
	cancellationErrors := make(chan error, 1)
	cancelling := func() bool {
		meta, err := state.LoadMeta(paths.MetaFile)
		if err != nil {
			select {
			case cancellationErrors <- err:
				runner.errorf("failed to read cancellation state for run %s: %v", runID, err)
			default:
			}
			return true
		}
		return meta.RunPhase(runID) == "cancelling"
	}
	// Resubmit requests reach the engine through the service; the job's
	// executor decides whether extra executor options can apply.
	jobsByID := make(map[string]model.JobSpec, len(jobs))
	for _, job := range jobs {
		job.ExecutorOptions = options.Settings.JobOptions(job.Executor, job.ExecutorOptions, options.ExecutorOptions, queue.DefaultExecutorOptions)
		jobsByID[job.ID] = job
	}
	resubmits, err := runner.startResubmits(runDir, jobsByID)
	if err != nil {
		return 1, err
	}
	// The run counts its attempts at each level above it whose limits it
	// had when it started. A run whose coordinator stops keeps counting
	// those still submitted, whose scheduler jobs run on.
	sharedLimits, err := limits.Open(accepted.SharedLimits, limits.Run{BaseDir: paths.BaseDir, Project: paths.ProjectName, RunID: runID, RunDir: runDir}, runner.Store, runner.warnf)
	if err != nil {
		resubmits.close(runID)
		return 1, err
	}
	if sharedLimits != nil {
		defer func() {
			if !runner.interrupted() {
				sharedLimits.ReleaseRun()
			}
		}()
	}
	budgets := newBudgetWatch(runner, paths, runID, runDir, accepted.RunBudget)
	defer budgets.close()
	progress.results, progress.dispatched = finalResults, true
	dispatchOptions := run.DispatchOptions{
		Interrupt:            runner.Interrupt,
		ExtraExecutorOptions: resubmits.extraOptions,
		LocalConcurrency:     options.LocalConcurrency, BatchMaxActive: options.BatchMaxActive,
		TotalLimit: options.TotalLimit, TagLimits: options.TagLimits,
		RequestedExecutor: options.Executor, ExecutorOptions: options.ExecutorOptions,
		Settings: options.Settings, ResolveExecutor: runner.Executors.Lookup,
		Admit: budgets.admit,
		Callbacks: run.BatchLaneCallbacks{
			Panicked:        runner.Panicked,
			ValidatedJobDir: state.SafeJoin,
			RecordSubmissionIntent: func(job model.JobSpec) error {
				source, hasSource := attemptSources.read(job)
				var sourceErr error
				err := runner.withOwnership(paths, runID, func() error {
					attemptDir, err := state.AttemptJobDir(runDir, job)
					if err != nil {
						return err
					}
					if err := os.MkdirAll(attemptDir, state.DirectoryMode()); err != nil {
						return fmt.Errorf("create attempt directory: %w", err)
					}
					intent := model.SubmissionIntent{
						Version: model.SubmissionIntentVersion, AttemptID: job.AttemptID,
						Origin: job.AttemptOrigin, IntendedAt: runner.timestampNano(),
					}
					if err := runner.Store.WriteJSON(filepath.Join(attemptDir, "submission_intent.json"), intent); err != nil {
						return err
					}
					if hasSource {
						sourceErr = runner.Store.WriteJSON(filepath.Join(attemptDir, state.AttemptSourceFileName), source)
					}
					return nil
				})
				if err != nil {
					return err
				}
				// The attempt can run without the record; the run says so.
				if sourceErr != nil {
					runner.warnf("failed to record the source revision of job %s attempt %s: %v", job.ID, job.AttemptID, sourceErr)
				}
				if !hasSource {
					return nil
				}
				if warning := attemptSources.warning(job, source); warning != "" {
					runner.warnf("%s", warning)
				}
				return nil
			},
			JobCancelled: cancellationRequested,
			RecordCancelled: func(jobDir string, job model.JobSpec) model.JobResult {
				return executor.RecordCancelledJob(jobDir, job, runner.Store)
			},
			// A cancel writes its request before it looks for submitted jobs,
			// and the job was submitted before this looks for the request, so
			// one of them sees the other.
			CancelSubmitted: func(job model.JobSpec, canceller executor.Canceller) {
				jobDir, err := state.SafeJoin(runDir, job.ID)
				if err != nil {
					return
				}
				attemptDir, err := state.AttemptJobDir(runDir, job)
				if err != nil || !cancelling() && !cancellationRequested(jobDir) && !cancellationRequested(attemptDir) {
					return
				}
				// A job that ended before it started has nothing to cancel.
				if _, err := runner.Executors.Owner(runner.Store, attemptDir); err != nil {
					return
				}
				if err := executor.CancelJob(attemptDir, canceller); err != nil {
					runner.warnf("failed to cancel job %s, cancelled while it was submitted: %v", job.ID, err)
				}
			},
			// A native array task has started once its wrapper wrote a
			// status; until then the scheduler still holds it.
			TaskStarted: func(job model.JobSpec) bool {
				attemptDir, err := state.AttemptJobDir(runDir, job)
				if err != nil {
					return true
				}
				_, started := executor.LoadWrapperStatus(runner.Store, filepath.Join(attemptDir, "status.json"))
				return started
			},
			Logf:  runner.logf,
			Warnf: runner.Warnf,
		},
	}
	if sharedLimits != nil {
		dispatchOptions.SharedLimits = sharedLimits
	}
	dispatcher := run.NewDispatcher(runDir, queue, dispatchOptions, func(job model.JobSpec) {
		artifacts.started(job)
		if observer.Started != nil {
			observer.Started(job)
		}
	})
	restored := resumePlan{}
	if options.Continue {
		assessment, err := project.AssessExecutions(paths, runID)
		if err != nil {
			return 1, fmt.Errorf("%w: assess executions: %v", ErrContinuationUnsafe, err)
		}
		restored, err = buildResumePlan(runner.Store, runDir, pending, assessment.Executions, assessment.NeverSubmitted)
		if err != nil {
			return 1, fmt.Errorf("%w: rebuild execution state: %v", ErrContinuationUnsafe, err)
		}
	}
	pending = run.ExecuteJobs(pending, finalResults, run.EngineOptions{
		Interrupt:        runner.Interrupt,
		RetryCancelled:   dispatcher.CancelRequested,
		RunRetry:         options.Retry,
		AttemptCounts:    restored.AttemptCounts,
		ResumeAttempts:   restored.Attempts,
		CompletedResults: restored.CompletedResult,
		Reattach: func(attempt run.ResumeAttempt, done func(model.JobResult)) {
			unknown := func(reason string) {
				done(model.JobResult{
					ID: attempt.Job.ID, Name: attempt.Job.Name, AttemptID: attempt.Job.AttemptID,
					Command: attempt.Job.Command, ExitCode: 1, OutcomeUnknown: true, Error: reason,
				})
			}
			jobExecutor, ok := runner.Executors.Lookup(attempt.Job.Executor)
			if !ok {
				go unknown(fmt.Sprintf("cannot reattach: unsupported executor %q", attempt.Job.Executor))
				return
			}
			jobExecutor = run.ConfiguredExecutor(jobExecutor, options.Settings[attempt.Job.Executor], runner.Warnf)
			reattacher, ok := jobExecutor.(executor.JobReattacher)
			if !ok {
				go unknown(fmt.Sprintf("executor %q cannot reattach to this attempt", attempt.Job.Executor))
				return
			}
			handle, err := reattacher.Reattach(runDir, attempt.Job)
			if err != nil {
				go unknown(fmt.Sprintf("cannot reattach to attempt: %v", err))
				return
			}
			wait := func() model.JobResult {
				return jobExecutor.Wait(runDir, handle)
			}
			budgets.track(attempt.Job)
			if !dispatcher.Reattach(attempt.Job, wait, func(result model.JobResult) {
				recentSources.Invalidate()
				budgets.ended(attempt.Job)
				result = runner.classifyOutputCheck(paths, runID, runDir, attempt.Job, result)
				done(result)
			}) {
				go unknown(fmt.Sprintf("cannot reattach: unsupported executor %q", attempt.Job.Executor))
			}
		},
		Start: func(jobs []model.JobSpec, done func(model.JobResult)) {
			jobByID := make(map[string]model.JobSpec, len(jobs))
			for _, job := range jobs {
				jobByID[job.ID] = job
			}
			dispatcher.Start(jobs, func(result model.JobResult) {
				// The attempt that ended may have changed the code later
				// attempts start from.
				recentSources.Invalidate()
				if job, ok := jobByID[result.ID]; ok {
					budgets.ended(job)
					result = runner.classifyOutputCheck(paths, runID, runDir, job, result)
				}
				done(result)
			})
		},
		AssignAttemptID: func(job *model.JobSpec, attempt int) {
			attempts := []model.JobSpec{*job}
			runner.AssignAttemptIDs(attempts, runID, attempt)
			*job = attempts[0]
			artifacts.prepare(*job)
		},
		ShouldRetry: func(job model.JobSpec, result model.JobResult) (model.JobResult, bool) {
			if model.IsBudgetError(result.Error) || runner.WasExplicitlyCancelled(runDir, job.ID, result) {
				return result, false
			}
			return runner.decideRetry(runDir, job, result, jobfilter.RetryRuleFor(job, options.RetryOn, options.NoRetryOn))
		},
		Stopped:      cancelling,
		Resubmits:    resubmits.requests,
		Resubmitting: resubmits.resubmitting,
		// A job queued behind its executor's limit takes a request's
		// options, decided under the lock its submission takes.
		UpdateUnsubmitted: dispatcher.UpdateUnsubmitted,
		Reopened:          resubmits.reopened,
		StopEnded:         resubmits.stopEnded,
		Progress: func(result model.JobResult, completed, total, succeeded, failed int) {
			if observer.Progress != nil {
				observer.Progress(result, completed, total, succeeded, failed)
			}
		},
		FinalResult: func(job model.JobSpec, result model.JobResult) model.JobResult {
			if result.ExitCode != 0 && !result.OutcomeUnknown && runner.WasExplicitlyCancelled(runDir, job.ID, result) {
				result.Error = model.CancelledError(result.Error)
			}
			if runner.Diagnose != nil && !result.OutcomeUnknown {
				result = runner.Diagnose(runDir, result)
			}
			err := runner.withOwnership(paths, runID, func() error {
				writtenFiles.finished(runDir, job, &result)
				jobDir, err := state.LatestAttemptJobDir(runDir, job.ID)
				if err != nil {
					return err
				}
				if err := os.MkdirAll(jobDir, state.DirectoryMode()); err != nil {
					return err
				}
				if err := state.WriteJSON(filepath.Join(jobDir, state.FinalResultFileName), result); err != nil {
					return err
				}
				// A resubmitted job that ends without another attempt, such
				// as one cancelled while it waited, is final again.
				if err := os.Remove(filepath.Join(jobDir, jobstatus.ReopenedMarkerName)); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				return nil
			})
			if errors.Is(err, ErrCoordinatorStopped) {
				return result
			}
			if err != nil {
				runner.warnf("failed to record final result for job %s: %v", job.ID, err)
			}
			if runner.JobFinished != nil {
				runner.JobFinished(paths, runID, options.RunName, job, result)
			}
			if observer.Finished != nil {
				observer.Finished(job, result)
			}
			return result
		},
	})
	resubmits.close(runID)
	if runner.interrupted() {
		return 1, ErrCoordinatorStopped
	}
	run.FinalizePendingResults(pending, finalResults)
	select {
	case err := <-cancellationErrors:
		return 1, fmt.Errorf("read cancellation state for run %s: %w", runID, err)
	default:
	}

	// A cancellation of the whole run marks that run cancelling; one of
	// selected jobs does not.
	meta, metaErr := state.LoadMeta(paths.MetaFile)
	if metaErr != nil {
		return 1, fmt.Errorf("read final cancellation state: %w", metaErr)
	}
	cancelled := meta.RunPhase(runID) == "cancelling"
	summary := run.BuildRunSummary(runID, options.RunName, startedAt, jobs, finalResults, cancelled, nil)
	err = runner.withOwnership(paths, runID, func() error {
		return state.WriteJSON(filepath.Join(runDir, "summary.json"), summary)
	})
	if err != nil {
		return 1, fmt.Errorf("failed to save run summary: %w", err)
	}
	return summary.ExitCode, nil
}

// ClassifyDefinitions sets filter's changed and new job IDs by comparing
// queue with the command snapshot of referenceRunID, matched by mode (the
// --match-by modes; empty means id-and-fingerprint). Without a reference run
// every job is new. It returns filter unchanged when neither --filter-changed
// nor --filter-new is set. Callers resolve referenceRunID before Begin makes
// the new run the project's last run.
func ClassifyDefinitions(paths state.ProjectPaths, queue model.Queue, filter jobfilter.Filter, referenceRunID, mode string) (jobfilter.Filter, error) {
	if !filter.Changed && !filter.New {
		return filter, nil
	}
	currentJobs, err := model.QueueFingerprintJobs(queue)
	if err != nil {
		return filter, err
	}
	var sourceJobs []model.FingerprintJob
	if referenceRunID != "" {
		runDir, err := state.SafeJoin(paths.RunsDir, referenceRunID)
		if err != nil {
			return filter, err
		}
		sourceQueue, err := state.LoadQueue(filepath.Join(runDir, "commands.json"))
		if err != nil {
			return filter, fmt.Errorf("failed to load reference run %q: %w", referenceRunID, err)
		}
		if sourceJobs, err = model.QueueFingerprintJobs(sourceQueue); err != nil {
			return filter, err
		}
	}
	if mode == "" {
		mode = model.MatchByIDAndFingerprint
	}
	filter.ChangedIDs, filter.NewIDs = model.ClassifyFingerprintJobs(currentJobs, sourceJobs, mode)
	return filter, nil
}

// decideRetry applies a job's retry rule to a failed result. A rule that
// reads a kind or cause needs the attempt's diagnosis, so the result is
// diagnosed first; FinalResult keeps that diagnosis rather than computing
// another. A retry the rule stops is recorded in RetrySkipped; a condition
// that could not be checked because the log could not be read is said in
// the run log when the rule still allows the retry.
func (runner Runner) decideRetry(runDir string, job model.JobSpec, result model.JobResult, rule jobfilter.RetryRule) (model.JobResult, bool) {
	if rule.Empty() {
		return result, true
	}
	if rule.NeedsDiagnosis() && runner.Diagnose != nil {
		result = runner.Diagnose(runDir, result)
	}
	decision := rule.Decide(result)
	if !decision.Allowed {
		result.RetrySkipped = decision.Skipped
		return result, false
	}
	if len(decision.Undecided) > 0 {
		runner.warnf("job %s: %s could not be checked: the job's log could not be read; retrying", job.ID, strings.Join(decision.Undecided, ", "))
	}
	return result, true
}

// WasExplicitlyCancelled reports whether a job's latest attempt was cancelled
// on purpose, which ends its retries for this run.
func (runner Runner) WasExplicitlyCancelled(runDir, jobID string, result model.JobResult) bool {
	jobDir, err := state.LatestAttemptJobDir(runDir, jobID)
	if err != nil {
		return false
	}
	return run.WasExplicitlyCancelled(result.Error,
		func() bool { return cancellationRequested(jobDir) },
		func() string {
			if status, ok := executor.LoadWrapperStatus(runner.Store, filepath.Join(jobDir, "status.json")); ok {
				return status.Phase
			}
			return ""
		},
	)
}

func cancellationRequested(jobDir string) bool {
	_, err := os.Stat(filepath.Join(jobDir, "cancelled"))
	return err == nil
}

// PrepareJobEnvironments sets the rotari variables every job of the run sees.
// The run's working directory comes from its context.json, which Begin
// wrote; a context that cannot be read is an error, not an empty directory.
func (runner Runner) PrepareJobEnvironments(paths state.ProjectPaths, options Options, jobs []model.JobSpec) error {
	runDir := filepath.Join(paths.RunsDir, options.RunID)
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		return fmt.Errorf("read the run's context: %w", err)
	}
	if err := dropSurroundingArrayTask(options); err != nil {
		return err
	}
	cwd := context.CWD
	bin, _ := os.Executable()
	inherited := make(map[string]string)
	for _, name := range runner.PropagatedVariables {
		if value, exists := os.LookupEnv(name); exists {
			inherited[name] = value
		}
	}
	callerEnvironment := make(map[string]string)
	var defaults []string
	if options.EnvMode == model.EnvModeNone {
		for _, name := range options.EnvPass {
			if value, ok := os.LookupEnv(name); ok {
				defaults = append(defaults, name+"="+value)
			}
		}
	}
	if options.EnvMode == model.EnvModeAll {
		for _, entry := range os.Environ() {
			name, value, ok := strings.Cut(entry, "=")
			if ok && model.ValidEnvironmentName(name) {
				callerEnvironment[name] = value
			}
		}
	}
	run.PrepareJobEnvironments(jobs, run.EnvironmentConfig{
		Names: runner.Environment, BaseDir: paths.BaseDir, ProjectName: paths.ProjectName,
		RunID: options.RunID, RunDir: runDir, RunName: options.RunName, Bin: bin, CWD: cwd,
		LocalConcurrency: options.LocalConcurrency, BatchConcurrency: options.BatchMaxActive,
		Retry: options.Retry, ExecutorOptions: options.ExecutorOptions, WatchDirs: options.WatchDirs, Inherited: inherited,
		CallerEnvironment: callerEnvironment, Defaults: append(defaults, options.EnvSet...),
		JobDir: func(runDir string, job model.JobSpec) (string, error) {
			return state.SafeJoin(runDir, job.ID)
		},
	})
	return nil
}

// dropSurroundingArrayTask removes, from this process and so from what local
// jobs and submit commands inherit, the variables of an array task that the
// run was started from. A variable that the declared environment passes stays.
func dropSurroundingArrayTask(options Options) error {
	if effectiveEnvironmentMode(options.EnvMode) != model.EnvModeAll {
		return nil
	}
	for _, name := range []string{model.EnvArrayTaskID, model.EnvArrayFirst, model.EnvArrayLast, model.EnvArraySize} {
		if slices.Contains(options.EnvPass, name) {
			continue
		}
		if err := os.Unsetenv(name); err != nil {
			return fmt.Errorf("unset the surrounding array task's %s: %w", name, err)
		}
	}
	return nil
}

// ResolveJobWorkingDirectories resolves each job's working directory
// against the run's, from its context.json, as PlanRun did against the
// request's; a context that cannot be read is an error.
func (runner Runner) ResolveJobWorkingDirectories(paths state.ProjectPaths, options Options, jobs []model.JobSpec) error {
	runDir := filepath.Join(paths.RunsDir, options.RunID)
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		return fmt.Errorf("read the run's context: %w", err)
	}
	for index := range jobs {
		jobs[index].WorkingDirectory = resolveWorkingDirectory(context.CWD, jobs[index].WorkingDirectory)
	}
	return nil
}

// resolveWorkingDirectory returns the directory a job runs in: the run's
// working directory cwd when the job names none, the job's directory joined
// to cwd when it is relative, and the job's own otherwise.
func resolveWorkingDirectory(cwd, directory string) string {
	switch {
	case directory == "":
		return cwd
	case !filepath.IsAbs(directory):
		return filepath.Join(cwd, directory)
	}
	return filepath.Clean(directory)
}

// AssignAttemptIDs gives each job a new attempt ID for the given attempt
// number and points its environment at the attempt directory.
func (runner Runner) AssignAttemptIDs(jobs []model.JobSpec, runID string, attempt int) {
	run.AssignAttemptIDs(jobs, runID, attempt, run.AttemptIDCallbacks{
		MakeAttemptID: state.MakeAttemptID, AttemptJobDir: state.AttemptJobDir,
		AttemptIDName: runner.AttemptIDName, RunDirName: runner.Environment.RunDir, JobDirName: runner.Environment.JobDir,
		LabelFileName: model.EnvLabelFile,
		LabelFile:     func(jobDir string) string { return filepath.Join(jobDir, model.AttemptLabelFileName) },
	})
}
