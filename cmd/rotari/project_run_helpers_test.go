package main

import (
	"errors"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"os"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/state"
)

// Test shorthands for the projectrun lifecycle with this command's wiring.

var errNoPreviousRun = projectrun.ErrNoPreviousRun

// executeMixedRun executes the project's queue as run runID without the
// surrounding Begin and Finish steps, resolving the reference run as the
// supervisor does. It writes the command snapshot Begin would take, and
// leaves the queue in place.
func executeMixedRun(paths state.ProjectPaths, runID, runName string, localConcurrency, batchMaxActive, retry int, requestedExecutor string, executorOptions []string, selection string, jobIDs []string, referenceRunID string, partialArray bool, progress func(model.JobResult, int, int, int, int), onStart func(model.JobSpec), settings ...executor.RunSettingsMap) int {
	referenceRunID, err := projectrun.ReferenceRun(paths, selection, referenceRunID)
	if err != nil {
		printError(err)
		return 1
	}
	queue, err := state.LoadQueue(paths.QueueFile)
	if err == nil {
		err = state.WriteJSON(filepath.Join(paths.RunsDir, runID, "commands.json"), queue)
	}
	if err != nil {
		printError(err)
		return 1
	}
	// Begin would have written the run's context; a test that wrote none
	// runs from no particular directory.
	if _, statErr := os.Stat(filepath.Join(paths.RunsDir, runID, "context.json")); errors.Is(statErr, os.ErrNotExist) {
		if err := writeRunContext(paths, runID, ""); err != nil {
			printError(err)
			return 1
		}
	}
	if err := ensureTestRunOwnership(paths, runID); err != nil {
		printError(err)
		return 1
	}
	// The plan Begin would keep for the run. Its selection is planned as
	// PlanRun plans it, without PlanRun's refusals, so these tests reach
	// Execute with any selection.
	plan, err := projectRunner().PlanSelection(paths, queue, "queue", selection, jobIDs, model.CommandSelector{}, jobfilter.Filter{}, referenceRunID, partialArray)
	if err == nil {
		err = projectrun.WriteAcceptedPlan(filepath.Join(paths.RunsDir, runID), projectrun.PlannedRun{Queue: queue, Plan: plan})
	}
	if err != nil {
		printError(err)
		return 1
	}
	options := projectrun.Options{
		RunID: runID, RunName: runName, LocalConcurrency: localConcurrency, BatchMaxActive: batchMaxActive, Retry: retry,
		Executor: requestedExecutor, ExecutorOptions: executorOptions,
		Selection: selection, JobIDs: jobIDs, SourceRunID: referenceRunID, PartialArray: partialArray,
	}
	if len(settings) > 0 {
		options.Settings = settings[0]
	}
	runner := projectRunner()
	exitCode, err := runner.Execute(paths, options, projectrun.Observer{Progress: progress, Started: onStart})
	lockPath, lockErr := state.RunLockPath(paths, runID)
	if lockErr == nil {
		lock, readErr := state.LoadLock(lockPath)
		if readErr == nil && lock.RunID == runID && lock.PID == os.Getpid() {
			lockErr = os.Remove(lockPath)
		} else if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			lockErr = readErr
		}
	}
	if lockErr != nil {
		printError(lockErr)
		return 1
	}
	if err != nil {
		printError(err)
	}
	return exitCode
}

func writeRunContext(paths state.ProjectPaths, runID, cwd string) error {
	if err := projectRunner().WriteContext(paths, projectrun.Start{RunID: runID, CWD: cwd, ConfigPath: config.EffectivePath(paths.BaseDir, paths.ProjectName)}); err != nil {
		return err
	}
	return ensureTestRunOwnership(paths, runID)
}

func ensureTestRunOwnership(paths state.ProjectPaths, runID string) error {
	runner := projectRunner()
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(runDir, state.RunCoordinatorOwnershipFileName)); errors.Is(err, os.ErrNotExist) {
		host, err := os.Hostname()
		if err != nil {
			return err
		}
		if err := runner.Store.SaveCoordinatorOwnership(runDir, model.RunCoordinatorOwnership{
			Version: model.RunCoordinatorOwnershipVersion, RunID: runID, Generation: runner.Generation,
			Host: host, PID: os.Getpid(), PIDNamespace: state.PIDNamespace(),
			ProcessStart: state.ProcessStart(os.Getpid()), UpdatedAt: nowRFC3339Nano(),
		}); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	lockPath, err := state.RunLockPath(paths, runID)
	if err != nil {
		return err
	}
	if _, err := os.Stat(lockPath); errors.Is(err, os.ErrNotExist) {
		host, err := os.Hostname()
		if err != nil {
			return err
		}
		return state.AcquireRunLock(lockPath, model.LockInfo{
			PID: os.Getpid(), RunID: runID, StartedAt: nowRFC3339Nano(),
			Generation: runner.Generation, Host: host, PIDNamespace: state.PIDNamespace(),
		})
	} else if err != nil {
		return err
	}
	return nil
}

func finishRunContext(paths state.ProjectPaths, runID string) error {
	return projectRunner().FinishContext(paths, runID)
}

func prepareJobEnvironments(paths state.ProjectPaths, runID string, jobs []model.JobSpec, runName string, localConcurrency, batchConcurrency, retry int, executorOptions []string) {
	projectRunner().PrepareJobEnvironments(paths, projectrun.Options{
		RunID: runID, RunName: runName, LocalConcurrency: localConcurrency, BatchMaxActive: batchConcurrency,
		Retry: retry, ExecutorOptions: executorOptions,
	}, jobs)
}

func assignAttemptIDs(jobs []model.JobSpec, runID string, attempt int) {
	projectRunner().AssignAttemptIDs(jobs, runID, attempt)
}

func jobWasExplicitlyCancelled(runDir, jobID string, result model.JobResult) bool {
	return projectRunner().WasExplicitlyCancelled(runDir, jobID, result)
}
