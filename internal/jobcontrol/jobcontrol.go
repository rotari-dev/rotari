// Package jobcontrol cancels, suspends, and resumes a project's running jobs.
//
// It finds the running run through the project's run lock, resolves job and
// attempt selections against it, and signals each job through the executor
// that owns it. It refuses to signal local processes from a host other than
// the one that started them. It should not decide run
// planning or finalization; a cancelled run finalizes through the normal run
// path.
package jobcontrol

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/state"
)

// Controller signals jobs through a registry of executors.
type Controller struct {
	Store     state.Store
	Executors executor.Registry
}

type controlTarget struct {
	jobID     string
	jobDir    string
	suspender executor.Suspender
}

// Control suspends or resumes, as named by operation, the selected running
// jobs of project in baseDir, or every running job when jobIDs is empty. A
// non-empty runID must be the project's active run. Attempt IDs must name the
// latest attempt of a running job, and an array job's ID selects its running
// tasks.
func (controller Controller) Control(baseDir, project, runID string, jobIDs []string, operation string) (string, error) {
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		return "", err
	}
	if operation != "suspend" && operation != "resume" {
		return "", fmt.Errorf("unsupported job operation: %s", operation)
	}
	lock, err := activeLock(paths, project, runID)
	if err != nil {
		return "", err
	}
	runDir, err := runDirectory(paths, lock)
	if err != nil {
		return "", err
	}
	jobIDs, err = controller.normalizeRunningAttemptIDs(runDir, lock.RunID, jobIDs)
	if err != nil {
		return "", err
	}
	jobIDs, err = controller.expandArrays(runDir, jobIDs, false)
	if err != nil {
		return "", err
	}
	prepared, err := controller.prepareControlTargets(runDir, jobIDs, operation)
	if err != nil {
		return "", err
	}
	controlled, err := controller.applyControlTargets(prepared, operation)
	if err != nil {
		return "", err
	}
	if len(controlled) == 0 {
		return "", fmt.Errorf("no running jobs found in queue %q", project)
	}
	return fmt.Sprintf("%s requested\n  Project: %s\n  Run: %s\n  Jobs: %d", strings.ToUpper(operation[:1])+operation[1:], project, lock.RunID, len(controlled)), nil
}

func (controller Controller) prepareControlTargets(runDir string, jobIDs []string, operation string) ([]controlTarget, error) {
	allJobs := len(jobIDs) == 0
	targetIDs := append([]string(nil), jobIDs...)
	if allJobs {
		// codeql[go/path-injection]: runDir is produced by the validated run path helper.
		entries, err := os.ReadDir(runDir)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if state.IsJobDirEntry(entry) {
				targetIDs = append(targetIDs, entry.Name())
			}
		}
	}
	prepared := make([]controlTarget, 0, len(targetIDs))
	for _, jobID := range targetIDs {
		target, include, err := controller.prepareControlTarget(runDir, jobID, operation, allJobs)
		if err != nil {
			return nil, err
		}
		if include {
			prepared = append(prepared, target)
		}
	}
	return prepared, nil
}

func (controller Controller) prepareControlTarget(runDir, jobID, operation string, allJobs bool) (controlTarget, bool, error) {
	jobDir, err := state.LatestAttemptJobDir(runDir, jobID)
	if err != nil {
		return controlTarget{}, false, err
	}
	if controller.jobFinished(jobDir) {
		if allJobs {
			return controlTarget{}, false, nil
		}
		return controlTarget{}, false, fmt.Errorf("job %q is not running", jobID)
	}
	owner, err := controller.Executors.Owner(controller.Store, jobDir)
	if err != nil {
		if allJobs {
			return controlTarget{}, false, nil
		}
		return controlTarget{}, false, fmt.Errorf("job %q is not running", jobID)
	}
	if err := executor.LocalElsewhere(controller.Store, owner, runDir, jobDir); err != nil {
		return controlTarget{}, false, elsewhereError(jobID, operation, err)
	}
	suspender, ok := owner.(executor.Suspender)
	if !ok {
		return controlTarget{}, false, fmt.Errorf("executor %q does not support %s", owner.Name(), operation)
	}
	return controlTarget{jobID: jobID, jobDir: jobDir, suspender: suspender}, true, nil
}

func (controller Controller) applyControlTargets(prepared []controlTarget, operation string) ([]string, error) {
	controlled := make([]string, 0, len(prepared))
	for _, target := range prepared {
		schedulerState := "suspended"
		var err error
		if operation == "resume" {
			err = target.suspender.Resume(target.jobDir)
			schedulerState = "running"
		} else {
			err = target.suspender.Suspend(target.jobDir)
		}
		if err != nil {
			if len(controlled) == 0 {
				return nil, fmt.Errorf("%s job %s: %w", operation, target.jobID, err)
			}
			completedAction := "suspended"
			if operation == "resume" {
				completedAction = "resumed"
			}
			return nil, fmt.Errorf("%s job %s: %w; already %s jobs: %s", operation, target.jobID, err, completedAction, strings.Join(controlled, ", "))
		}
		executor.WriteSchedulerStatus(controller.Store, target.jobDir, schedulerState, time.Now())
		controlled = append(controlled, target.jobID)
	}
	return controlled, nil
}

// CancelSource names who asked for a cancel, as a run's cancels.jsonl
// records it.
type CancelSource string

// Cancel sources.
const (
	// CancelFromCLI is rotari cancel.
	CancelFromCLI CancelSource = "cli"
	// CancelFromWait is Ctrl-C in wait or in an attached run.
	CancelFromWait CancelSource = "wait"
	// CancelFromDisconnect is a supervisor acting on a client that
	// disconnected with the cancel disconnect action.
	CancelFromDisconnect CancelSource = "disconnect"
	// CancelFromWeb is the Web UI's Cancel job or Cancel run.
	CancelFromWeb CancelSource = "web"
	// CancelFromMCP is the MCP control_jobs tool.
	CancelFromMCP CancelSource = "mcp"
)

// cancelRecorder collects one cancel request's model.CancelRecord and writes
// it to the run's cancels.jsonl once: before waiting for the jobs to stop,
// so a wait that hangs still leaves it, or when the request ends. A request
// refused before its run is known has no run directory and no record.
type cancelRecorder struct {
	record  model.CancelRecord
	runDir  string
	written bool
	// failed is why the record could not be written.
	failed error
}

func (recorder *cancelRecorder) write(requestErr error) {
	if recorder.written || recorder.runDir == "" {
		return
	}
	recorder.written = true
	recorder.record.At = time.Now().UTC().Format(time.RFC3339Nano)
	recorder.record.PID = os.Getpid()
	recorder.record.Host, _ = os.Hostname()
	recorder.record.PIDNamespace = state.PIDNamespace()
	if requestErr != nil {
		recorder.record.Error = requestErr.Error()
	}
	recorder.failed = state.AppendCancelRecord(recorder.runDir, recorder.record)
}

// Cancel cancels the selected running jobs of project in baseDir, or its
// whole run when jobIDs is empty. A non-empty runID must be the project's active run, and an
// array job's ID selects its unfinished tasks. A whole-run cancel marks the
// queue as cancelling and cancels each unfinished job directly, whichever
// process calls it. With wait, it returns once the run lock is released.
//
// Each request, refused or not, is recorded in the run's cancels.jsonl with
// source, what it targeted, what it did to each job, and its error. A record
// that cannot be written is reported: as a warning in the message of a
// request that succeeded, and in the error of one that failed.
func (controller Controller) Cancel(baseDir, project, runID string, jobIDs []string, wait bool, source CancelSource) (string, error) {
	recorder := &cancelRecorder{record: model.CancelRecord{Source: string(source), RunWide: len(jobIDs) == 0, Requested: append([]string(nil), jobIDs...)}}
	message, err := controller.cancel(baseDir, project, runID, jobIDs, wait, recorder)
	recorder.write(err)
	if recorder.failed != nil {
		if err != nil {
			return message, fmt.Errorf("%w; the cancel request was not recorded: %v", err, recorder.failed)
		}
		message += fmt.Sprintf("\n  Warning: the cancel request was not recorded: %v", recorder.failed)
	}
	return message, err
}

func (controller Controller) cancel(baseDir, project, runID string, jobIDs []string, wait bool, recorder *cancelRecorder) (string, error) {
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		return "", err
	}
	lock, err := activeLock(paths, project, runID)
	if err != nil {
		return "", err
	}
	runDir, err := runDirectory(paths, lock)
	if err != nil {
		return "", err
	}
	recorder.runDir = runDir
	jobIDs, err = controller.normalizeRunningAttemptIDs(runDir, lock.RunID, jobIDs)
	if err != nil {
		return "", err
	}
	jobIDs, err = controller.expandArrays(runDir, jobIDs, true)
	if err != nil {
		return "", err
	}
	if len(jobIDs) > 0 {
		message, err := controller.cancelJobs(runDir, project, lock.RunID, jobIDs, recorder)
		if err != nil || !wait {
			return message, err
		}
		recorder.write(nil)
		return controller.finishJobCancelMessage(message, paths, runDir, lock.RunID, jobIDs)
	}
	if host, mismatch := runnerHostMismatch(lock); mismatch {
		return "", fmt.Errorf("run %q is owned by host %q; run cancel from that host", lock.RunID, host)
	}
	if state.OtherPIDNamespace(lock) {
		return "", fmt.Errorf("run %q is owned by a process in PID namespace %s, not %s; run cancel outside this sandbox or container", lock.RunID, lock.PIDNamespace, state.PIDNamespace())
	}
	if err := markCancelling(paths, lock.RunID); err != nil {
		return "", err
	}
	// Cancel every still-running job directly through its owning executor
	// (job.json for schedulers, the pid file for local jobs), instead of
	// signalling the runner. The runner, a supervisor or an async worker,
	// then sees each job end with that run cancelling, starts nothing
	// more, and finishes the run; a signal would stop it before it could.
	// Doing the same from every caller also reaches scheduler jobs that an
	// aggregate metadata file would only list once the whole run finishes.
	snapshot, err := loadCommandSnapshot(runDir)
	if err != nil {
		return "", err
	}
	targets := make([]string, 0, len(snapshot.Commands))
	carried := carriedJobs(runDir)
	for _, job := range model.QueueToJobs(snapshot.Commands) {
		if _, ok := carried[job.ID]; ok {
			continue
		}
		jobState, _, err := controller.jobState(runDir, job.ID)
		if err != nil {
			return "", err
		}
		if jobState == StateFinished {
			continue
		}
		targets = append(targets, job.ID)
	}
	message, err := controller.cancelJobs(runDir, project, lock.RunID, targets, recorder)
	if err != nil {
		return "", err
	}
	if wait {
		recorder.write(nil)
	}
	return finishCancelMessage(message, paths, lock.RunID, wait)
}

// CancelJobs cancels jobIDs in runDir, as Cancel does for those jobs, and
// records the request in runDir's cancels.jsonl with source. It does not
// check that runDir holds the project's active run; Cancel does.
func (controller Controller) CancelJobs(runDir, project, runID string, jobIDs []string, source CancelSource) (string, error) {
	recorder := &cancelRecorder{runDir: runDir, record: model.CancelRecord{Source: string(source), Requested: append([]string(nil), jobIDs...)}}
	message, err := controller.cancelJobs(runDir, project, runID, jobIDs, recorder)
	recorder.write(err)
	if recorder.failed != nil {
		if err != nil {
			return message, fmt.Errorf("%w; the cancel request was not recorded: %v", err, recorder.failed)
		}
		message += fmt.Sprintf("\n  Warning: the cancel request was not recorded: %v", recorder.failed)
	}
	return message, err
}

// cancelJobs cancels jobIDs in runDir through their owning executors. A job
// that was never submitted is marked cancelled so the run skips it. A job it
// cannot cancel does not keep it from the others; the error then has every
// such job's, up to maxCancelErrors. What it does to each job is added to
// recorder's targets, with the job's error.
func (controller Controller) cancelJobs(runDir, project, runID string, jobIDs []string, recorder *cancelRecorder) (string, error) {
	requested := make(map[string]bool, len(jobIDs))
	for _, jobID := range jobIDs {
		requested[jobID] = true
	}
	snapshot, err := loadCommandSnapshot(runDir)
	if err != nil {
		return "", err
	}
	knownJobs := make(map[string]bool)
	for _, job := range model.QueueToJobs(snapshot.Commands) {
		knownJobs[job.ID] = true
	}
	carried := carriedJobs(runDir)
	cancelled := 0
	var failures []error
	silent := silentExecutors{}
	for _, jobID := range sortedKeys(requested) {
		target, err := controller.cancelJob(runDir, runID, jobID, knownJobs, carried, silent)
		if err != nil {
			target.Error = err.Error()
			failures = append(failures, err)
		} else {
			cancelled++
		}
		recorder.record.Targets = append(recorder.record.Targets, target)
	}
	if len(failures) > 0 {
		return "", joinCancelErrors(failures)
	}
	return fmt.Sprintf("Cancel requested\n  Project: %s\n  Run: %s\n  Jobs: %d", project, runID, cancelled), nil
}

// maxCancelErrors is how many jobs' errors the error of a cancel lists; the
// run's cancels.jsonl has each.
const maxCancelErrors = 10

func joinCancelErrors(failures []error) error {
	if omitted := len(failures) - maxCancelErrors; omitted > 0 {
		failures = append(failures[:maxCancelErrors:maxCancelErrors], fmt.Errorf("%d more job(s) were not cancelled", omitted))
	}
	return errors.Join(failures...)
}

// silentExecutors are the executors whose command timed out during one
// cancel request, by name. Each of their other jobs would wait as long
// again, so those are only marked cancelled and reported.
type silentExecutors map[string]bool

// cancelJob cancels one job and returns what it did: a model.CancelBy*
// action, along with the latest attempt it observed and the action it had
// taken when it failed.
func (controller Controller) cancelJob(runDir, runID, jobID string, knownJobs map[string]bool, carried map[string]model.JobResult, silent silentExecutors) (model.CancelTarget, error) {
	target := model.CancelTarget{JobID: jobID}
	if !state.IsValidPathElement(jobID) {
		return target, fmt.Errorf("invalid job ID %q", jobID)
	}
	if result, ok := carried[jobID]; ok {
		return target, fmt.Errorf("job %q does not run in run %s; it carries its result from attempt %s", jobID, runID, result.AttemptID)
	}
	attemptID, jobDir, err := state.LatestAttempt(runDir, jobID)
	if err != nil {
		return target, err
	}
	target.LatestAttemptID = attemptID
	target.LatestAttemptState = model.CancelAttemptNone
	if attemptID != "" {
		target.LatestAttemptState = model.CancelAttemptUnfinished
	}
	finished := attemptID != "" && controller.jobFinished(jobDir)
	if !finished {
		submitted, err := controller.cancelSubmitted(runDir, jobDir, jobID, silent)
		// A scheduler may refuse to cancel an attempt that has just ended.
		finished = err != nil && attemptID != "" && controller.jobFinished(jobDir)
		if err != nil && !finished {
			return target, err
		}
		if submitted {
			target.Action = model.CancelByExecutor
			return target, nil
		}
	}
	if finished {
		target.LatestAttemptState = model.CancelAttemptFinished
		// A retry may be waiting in the run engine after its previous
		// attempt finished. Mark the job directory so the next attempt's
		// pre-submit check sees the cancel, rather than cancelling the old
		// attempt and letting the retry start.
		jobDir, err = state.SafeJoin(runDir, jobID)
		if err != nil {
			return target, err
		}
	}
	// No executor has the job now, as Submit was never called or its latest
	// attempt has ended: record the cancellation so the scheduler skips it
	// once it would be submitted.
	if !knownJobs[jobID] {
		return target, fmt.Errorf("job %q is not found", jobID)
	}
	// codeql[go/path-injection]: jobDir comes from validated job path helpers.
	if err := os.MkdirAll(jobDir, state.DirectoryMode()); err != nil { // NOSONAR: jobDir comes from validated job path helpers.
		return target, fmt.Errorf("prepare cancellation for job %s: %w", jobID, err)
	}
	if err := executor.RecordCancellation(jobDir); err != nil {
		return target, fmt.Errorf("record cancellation for job %s: %w", jobID, err)
	}
	// The run checks for this record once it has submitted a job, so
	// a job it submitted before the record was written is cancelled here.
	// An attempt that has ended is only marked, so its result reads as
	// cancelled: the scheduler may have forgotten it and fail its cancel.
	target.Action = model.CancelByMarker
	if jobDir, err = state.LatestAttemptJobDir(runDir, jobID); err != nil {
		return target, err
	}
	if controller.jobFinished(jobDir) {
		if err := executor.RecordCancellation(jobDir); err != nil {
			return target, fmt.Errorf("record cancellation for job %s: %w", jobID, err)
		}
		return target, nil
	}
	submitted, err := controller.cancelSubmitted(runDir, jobDir, jobID, silent)
	if err != nil {
		if controller.jobFinished(jobDir) {
			return target, nil
		}
		return target, err
	}
	if submitted {
		target.Action = model.CancelByMarkerAndExecutor
	}
	return target, nil
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// cancelSubmitted cancels jobID through the executor that owns jobDir. It
// reports false when no executor owns it yet. An executor in silent is not
// asked, and one whose command times out is added to it.
func (controller Controller) cancelSubmitted(runDir, jobDir, jobID string, silent silentExecutors) (bool, error) {
	owner, err := controller.Executors.Owner(controller.Store, jobDir)
	if err != nil {
		return false, nil
	}
	if err := executor.LocalElsewhere(controller.Store, owner, runDir, jobDir); err != nil {
		return false, elsewhereError(jobID, "cancel", err)
	}
	canceller, ok := owner.(executor.Canceller)
	if !ok {
		return false, fmt.Errorf("executor %q does not support cancel", owner.Name())
	}
	if silent[owner.Name()] {
		if err := executor.RecordCancellation(jobDir); err != nil {
			return false, fmt.Errorf("record cancellation for job %s: %w", jobID, err)
		}
		return false, fmt.Errorf("cancel job %s: not asked of %s, which did not answer for an earlier job", jobID, owner.Name())
	}
	if err := executor.CancelJob(jobDir, canceller); err != nil {
		if errors.Is(err, executor.ErrCommandTimeout) {
			silent[owner.Name()] = true
		}
		return false, fmt.Errorf("cancel job %s: %w", jobID, err)
	}
	return true, nil
}

// Job states that Selection.States names.
const (
	StateRunning = "running"
	StatePending = "pending"
	// StateFinished is a job whose final result the run has recorded (see
	// jobState); only resubmit selects such jobs.
	StateFinished = "finished"
)

// States are the job states each operation acts on: cancel reaches pending
// jobs too, and suspend and resume only running ones.
var States = map[string][]string{
	"cancel":  {StateRunning, StatePending},
	"suspend": {StateRunning},
	"resume":  {StateRunning},
	// resubmit reaches finished jobs too: cancelled and failed ones run
	// again, and running or pending ones only with --cancel.
	"resubmit": {StateRunning, StatePending, StateFinished},
}

// Selection chooses unfinished jobs of a run by job name or by filters. Names
// select jobs whose name, or whose command's name, is one of them. Scope,
// Filter, and States narrow further; a job is running once its executor owns
// it and pending before, and empty States allow both.
type Selection struct {
	Names  []string
	Scope  model.CommandSelector
	Filter jobfilter.Filter
	States []string
}

// Select resolves project's active run, which must be runID when runID is not
// empty, and returns its ID and the sorted IDs of its unfinished jobs, array
// tasks one by one, that selection chooses. Durations of running jobs end at
// now. It fails when a name matches no job of the run or no job matches.
func (controller Controller) Select(baseDir, project, runID string, selection Selection, now time.Time) (string, []string, error) {
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		return "", nil, err
	}
	lock, err := activeLock(paths, project, runID)
	if err != nil {
		return "", nil, err
	}
	runDir, err := runDirectory(paths, lock)
	if err != nil {
		return "", nil, err
	}
	jobIDs, err := controller.selectJobs(runDir, selection, now)
	if err != nil {
		return "", nil, fmt.Errorf("run %s: %w", lock.RunID, err)
	}
	return lock.RunID, jobIDs, nil
}

func (controller Controller) selectJobs(runDir string, selection Selection, now time.Time) ([]string, error) {
	// model.CommandSelector matches one kind; a second scope would be ignored.
	if selection.Scope.Kinds() > 1 {
		return nil, errors.New("--stage cannot be combined with --matrix")
	}
	snapshot, err := loadCommandSnapshot(runDir)
	if err != nil {
		return nil, err
	}
	commands := snapshot.Commands
	inScope := make(map[int]bool, len(commands))
	if selection.Scope.Kinds() > 0 {
		indexes, err := model.SelectCommands(commands, selection.Scope)
		if err != nil {
			return nil, err
		}
		for _, index := range indexes {
			inScope[index] = true
		}
	}
	nameIDs, missingNames := resolve.JobIDsByName(commands, selection.Names)
	if len(missingNames) > 0 {
		return nil, fmt.Errorf("job name %q not found", missingNames[0])
	}
	carried := carriedJobs(runDir)
	var jobIDs []string
	for index, command := range commands {
		if selection.Scope.Kinds() > 0 && !inScope[index] {
			continue
		}
		if !selection.Filter.MatchesCommand(command) {
			continue
		}
		for _, job := range model.QueueToJobs(commands[index : index+1]) {
			if len(selection.Names) > 0 && !nameIDs[job.ID] {
				continue
			}
			if _, ok := carried[job.ID]; ok {
				continue
			}
			jobState, jobDir, err := controller.jobState(runDir, job.ID)
			if err != nil {
				return nil, err
			}
			if jobState == StateFinished && !slices.Contains(selection.States, StateFinished) {
				continue
			}
			if len(selection.States) > 0 && !slices.Contains(selection.States, jobState) {
				continue
			}
			// Job control takes no result conditions: Selects reads the
			// attempt's hosts and times only for a host or time condition.
			selected, err := selection.Filter.Selects("", jobfilter.Job{ID: job.ID, LoadAttributes: func() (jobfilter.Attributes, error) {
				attributes, err := jobstatus.AttemptAttributes(controller.Store, jobDir, now)
				if err != nil {
					return attributes, fmt.Errorf("job %s of run %s: %w", job.ID, filepath.Base(runDir), err)
				}
				return attributes, nil
			}})
			if err != nil {
				return nil, err
			}
			if !selected {
				continue
			}
			jobIDs = append(jobIDs, job.ID)
		}
	}
	if len(jobIDs) == 0 {
		if slices.Contains(selection.States, StateFinished) {
			return nil, errors.New("no jobs match the selection")
		}
		return nil, errors.New("no unfinished jobs match the selection")
	}
	sort.Strings(jobIDs)
	return jobIDs, nil
}

// activeLock loads the lock of project's active run, which must be runID
// when runID is not empty.
func activeLock(paths state.ProjectPaths, projectName, runID string) (model.LockInfo, error) {
	explicit := runID != ""
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return model.LockInfo{}, err
	}
	lockPath := paths.LockFile
	if meta.Phase == model.ConcurrentProjectPhase {
		if !explicit {
			inspection, err := project.Inspect(paths)
			if err != nil {
				return model.LockInfo{}, fmt.Errorf("invalid running lock: %w", err)
			}
			for _, candidate := range inspection.OpenRuns() {
				if candidate.State != project.Running {
					continue
				}
				if runID != "" {
					return model.LockInfo{}, fmt.Errorf("project %q has multiple active runs; specify a run ID", projectName)
				}
				runID = candidate.RunID
			}
			if runID == "" {
				return model.LockInfo{}, fmt.Errorf("project %q is not running", projectName)
			}
		}
		lockPath, err = state.RunLockPath(paths, runID)
		if err != nil {
			return model.LockInfo{}, err
		}
	}
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return model.LockInfo{}, fmt.Errorf("invalid running lock: %w", err)
		}
		if explicit {
			if lockPath == paths.LockFile {
				return model.LockInfo{}, fmt.Errorf("run %q is not running; project %q has no active run", runID, projectName)
			}
			return model.LockInfo{}, fmt.Errorf("run %q is not running in project %q", runID, projectName)
		}
		return model.LockInfo{}, fmt.Errorf("project %q is not running", projectName)
	}
	if runID != "" && lock.RunID != runID {
		if lockPath == paths.LockFile {
			return model.LockInfo{}, fmt.Errorf("run %q is not running; the active run of project %q is %q", runID, projectName, lock.RunID)
		}
		return model.LockInfo{}, fmt.Errorf("run %q is not running; the ownership record in project %q names %q", runID, projectName, lock.RunID)
	}
	return lock, nil
}

// expandArrays replaces each array job's ID with its tasks that can be
// signalled: unfinished tasks when pending is set, as cancel marks tasks that
// were never submitted, and otherwise only submitted, unfinished ones. An
// array job with no such task is not running. Other IDs are kept.
func (controller Controller) expandArrays(runDir string, jobIDs []string, pending bool) ([]string, error) {
	if len(jobIDs) == 0 {
		return jobIDs, nil
	}
	snapshot, err := loadCommandSnapshot(runDir)
	if err != nil {
		return jobIDs, nil
	}
	arrays := make(map[string]model.QueuedCommand)
	for _, command := range snapshot.Commands {
		if command.Array != nil {
			arrays[command.ID] = command
		}
	}
	carried := carriedJobs(runDir)
	expanded := make([]string, 0, len(jobIDs))
	for _, jobID := range jobIDs {
		command, ok := arrays[jobID]
		if !ok {
			expanded = append(expanded, jobID)
			continue
		}
		tasks := 0
		for _, task := range model.QueueToJobs([]model.QueuedCommand{command}) {
			if _, ok := carried[task.ID]; ok {
				continue
			}
			taskState, _, err := controller.jobState(runDir, task.ID)
			if err != nil {
				return nil, err
			}
			if taskState == StateFinished || (taskState == StatePending && !pending) {
				continue
			}
			expanded = append(expanded, task.ID)
			tasks++
		}
		if tasks == 0 {
			return nil, fmt.Errorf("job %q is not running", jobID)
		}
	}
	return expanded, nil
}

func runDirectory(paths state.ProjectPaths, lock model.LockInfo) (string, error) {
	if !state.IsValidPathElement(lock.RunID) {
		return "", fmt.Errorf("invalid run ID %q", lock.RunID)
	}
	return state.SafeJoin(paths.RunsDir, lock.RunID)
}

// jobState classifies a job of an active run for selection: finished once
// the run has recorded its final result (jobstatus.Job.Final), which a job
// blocked before any attempt has too; pending while the run has yet to take
// an ended attempt's result, such as during a retry delay, since it may run
// the job again; running while an executor owns its latest attempt; and
// pending otherwise. It returns the directory holding the job's latest state.
func (controller Controller) jobState(runDir, jobID string) (string, string, error) {
	attemptID, jobDir, err := state.LatestAttempt(runDir, jobID)
	if err != nil {
		return "", "", err
	}
	exited := controller.jobFinished(jobDir)
	if exited || attemptID == "" {
		final, err := jobstatus.ReadJob(controller.Store, jobDir, model.JobResult{}, false).Final()
		if err != nil {
			return "", "", fmt.Errorf("job %s of run %s: %w", jobID, filepath.Base(runDir), err)
		}
		if final {
			return StateFinished, jobDir, nil
		}
	}
	if !exited {
		if _, err := controller.Executors.Owner(controller.Store, jobDir); err == nil {
			return StateRunning, jobDir, nil
		}
	}
	return StatePending, jobDir, nil
}

// jobFinished reports whether the attempt in jobDir has ended; the run may
// still retry its job (see jobState).
func (controller Controller) jobFinished(jobDir string) bool {
	if path, err := state.ValidatedStateFile(jobDir, "finished_at"); err == nil {
		// codeql[go/path-injection]: path is returned by ValidatedStateFile for a fixed state file.
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	// NOSONAR: jobDir is produced by validated run/job path helpers before reading the status file.
	path, err := state.ValidatedStateFile(jobDir, "status.json")
	if err != nil {
		return false
	}
	var status executor.WrapperStatus
	if err := controller.Store.ReadJSON(path, &status); err != nil {
		return false
	}
	return status.Phase != "" && status.Phase != "running"
}

// normalizeRunningAttemptIDs replaces attempt IDs with their job IDs after
// checking that each names the latest, running attempt of its job.
func (controller Controller) normalizeRunningAttemptIDs(runDir, runID string, jobIDs []string) ([]string, error) {
	normalized := make([]string, 0, len(jobIDs))
	for _, jobID := range jobIDs {
		if !strings.HasPrefix(jobID, "att_") {
			normalized = append(normalized, jobID)
			continue
		}
		payload, err := state.DecodeAttemptID(jobID)
		if err != nil {
			return nil, err
		}
		if payload.RunID != runID {
			return nil, fmt.Errorf("attempt %q belongs to run %q, not %q", jobID, payload.RunID, runID)
		}
		attemptDir, err := state.SpecificAttemptJobDir(runDir, payload.JobID, jobID)
		if err != nil {
			return nil, err
		}
		latestDir, err := state.LatestAttemptJobDir(runDir, payload.JobID)
		if err != nil || filepath.Clean(attemptDir) != filepath.Clean(latestDir) {
			latestAttemptID, _ := state.LatestAttemptID(runDir, payload.JobID)
			if latestAttemptID != "" {
				return nil, fmt.Errorf("attempt %q is not the latest attempt for job %q\nLatest attempt: %q (%s)", jobID, payload.JobID, latestAttemptID, controller.attemptState(latestDir))
			}
			return nil, fmt.Errorf("attempt %q is not the latest attempt for job %q", jobID, payload.JobID)
		}
		if controller.jobFinished(attemptDir) {
			return nil, fmt.Errorf("attempt %q is finished", jobID)
		}
		if _, err := controller.Executors.Owner(controller.Store, attemptDir); err != nil {
			return nil, fmt.Errorf("attempt %q is pending", jobID)
		}
		normalized = append(normalized, payload.JobID)
	}
	return normalized, nil
}

func (controller Controller) attemptState(jobDir string) string {
	if schedulerState := strings.ToLower(strings.TrimSpace(executor.LoadSchedulerStatus(controller.Store, jobDir))); schedulerState != "" {
		return schedulerState
	}
	if path, err := state.ValidatedStateFile(jobDir, "status.json"); err == nil { // NOSONAR: jobDir is validated run/job path
		var status executor.WrapperStatus
		if err := controller.Store.ReadJSON(path, &status); err == nil && status.Phase != "" {
			return strings.ToLower(status.Phase)
		}
	}
	if controller.jobFinished(jobDir) {
		return "finished"
	}
	if _, err := controller.Executors.Owner(controller.Store, jobDir); err == nil {
		return "running"
	}
	return "pending"
}

func loadCommandSnapshot(runDir string) (model.Queue, error) {
	snapshot, err := state.LoadQueue(filepath.Join(runDir, "commands.json"))
	if err != nil {
		return model.Queue{}, fmt.Errorf("invalid command snapshot: %w", err)
	}
	return snapshot, nil
}

func markCancelling(paths state.ProjectPaths, runID string) error {
	release, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		return fmt.Errorf("failed to lock queue: %w", err)
	}
	defer release()
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return fmt.Errorf("failed to load metadata: %w", err)
	}
	if phase := meta.RunPhase(runID); phase != "running" && phase != "cancelling" {
		if meta.Phase != "collecting" || meta.LastRunID != "" {
			return fmt.Errorf("run %q no longer has an active lifecycle record", runID)
		}
		lockState, _, err := project.InspectRunLockFor(paths, runID)
		if err != nil {
			return err
		}
		if lockState != state.LockActive && lockState != state.LockRemote {
			return fmt.Errorf("run %q no longer has active ownership", runID)
		}
	}
	if meta.Phase == model.ConcurrentProjectPhase {
		run := meta.Runs[runID]
		run.Phase = "cancelling"
		meta.Runs[runID] = run
	} else {
		meta.Phase = "cancelling"
		meta.LastRunID = runID
	}
	meta.UpdatedAt = now()
	if err := state.WriteJSON(paths.MetaFile, meta); err != nil {
		return fmt.Errorf("failed to mark run as cancelling: %w", err)
	}
	return nil
}

// finishCancelMessage adds an inspection hint to a cancel message and, with
// wait, waits up to five minutes for the run lock to be released.
// finishJobCancelMessage waits up to five minutes until every cancelled job
// has stopped: its latest attempt has ended, and for a local job no process
// of it is left; or it was never dispatched and the cancel keeps it from
// starting; or the run has finished. It does not wait for the rest of the run.
func (controller Controller) finishJobCancelMessage(message string, paths state.ProjectPaths, runDir, runID string, jobIDs []string) (string, error) {
	deadline := time.Now().Add(5 * time.Minute)
	for !controller.jobsStopped(paths, runDir, runID, jobIDs) {
		if time.Now().After(deadline) {
			return "", errors.New("timed out waiting for the cancelled jobs to stop")
		}
		time.Sleep(500 * time.Millisecond)
	}
	return finishCancelMessage(message+"\n\nCancellation complete", paths, runID, false)
}

func (controller Controller) jobsStopped(paths state.ProjectPaths, runDir, runID string, jobIDs []string) bool {
	if lockState, _, err := project.InspectRunLockFor(paths, runID); err == nil && lockState != state.LockActive && lockState != state.LockRemote {
		return true
	}
	for _, jobID := range jobIDs {
		jobDir, err := state.LatestAttemptJobDir(runDir, jobID)
		if err != nil {
			return false
		}
		job := jobstatus.ReadJob(controller.Store, jobDir, model.JobResult{}, false)
		if job.Attempt.Undispatched {
			continue
		}
		// Stopped means no process of the attempt is left: a job waiting out
		// its retry delay has stopped, though the run has yet to take its
		// result, which it does only when the delay ends.
		if !job.Attempt.Finished() {
			return false
		}
		// A local job's wrapper records the cancel before the command's
		// process group exits; wait until no process of it is left.
		if state.ReadAttemptExecutor(jobDir) == "local" {
			if alive, known := executor.LocalProcessGroupAlive(jobDir); known && alive {
				return false
			}
		}
	}
	return true
}

func finishCancelMessage(message string, paths state.ProjectPaths, runID string, wait bool) (string, error) {
	if wait {
		deadline := time.Now().Add(5 * time.Minute)
		for {
			lockState, _, err := project.InspectRunLockFor(paths, runID)
			if err != nil {
				return "", err
			}
			if lockState != state.LockActive && lockState != state.LockRemote {
				message += "\n\nCancellation complete"
				break
			}
			if time.Now().After(deadline) {
				return "", errors.New("timed out waiting for cancellation")
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	message += fmt.Sprintf("\n\nInspect status:\n  rotari show --run-id %s", runID)
	return message, nil
}

// elsewhereError refuses operation on a local job that runs on another host
// or in another PID namespace (COORD-1), naming where it runs.
func elsewhereError(jobID, operation string, err error) error {
	var elsewhere *state.ElsewhereError
	if !errors.As(err, &elsewhere) {
		return err
	}
	if elsewhere.Observation.Verdict == state.ProcessOtherHost {
		return fmt.Errorf("job %q runs on host %q; run %s from that host", jobID, elsewhere.Identity.Host, operation)
	}
	return fmt.Errorf("job %q runs in PID namespace %s, not %s; run %s outside this sandbox or container", jobID, elsewhere.Identity.PIDNamespace, elsewhere.Observation.PIDNamespace, operation)
}

// runnerHostMismatch reports the recorded host when a run's lock belongs to a
// different host than this process. Whole-run cancel signals local jobs by
// the PIDs recorded on the runner's host; on another host those PIDs belong
// to nothing or to unrelated processes, so the cancel would report success
// without stopping the run.
func runnerHostMismatch(lock model.LockInfo) (recordedHost string, mismatch bool) {
	if state.LocateProcess(state.ProcessIdentity{Host: lock.Host}).Verdict != state.ProcessOtherHost {
		return "", false
	}
	return lock.Host, true
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// carriedJobs returns the jobs of the active run in runDir whose results it
// carries from earlier runs. They never run in it, so job control does not
// reach them.
func carriedJobs(runDir string) map[string]model.JobResult {
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return map[string]model.JobResult{}
	}
	return jobstatus.RecordedResults(files)
}
