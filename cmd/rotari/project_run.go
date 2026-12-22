package main

import (
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notifydelivery"
	"github.com/rotari-dev/rotari/internal/projectrun"
	runcontract "github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
)

// runNotifications batches and delivers the notifications of the runs this
// process coordinates.
var runNotifications = notifydelivery.NewManager("", printErrorf)

// projectRunner connects the shared run lifecycle to this command's executor
// registry, environment names, config discovery, run registry, webhooks, and
// diagnosis.
func projectRunner() projectrun.Runner {
	return projectrun.Runner{
		Store:     jsonStore(),
		Executors: executorRegistry,
		Binary:    recordedBinary(),
		NewJobID:  makeJobID,
		// jobLogf is replaced in tests, so it is looked up on every call.
		Logf:   func(format string, args ...any) { jobLogf(format, args...) },
		Errorf: printErrorf,
		Environment: runcontract.EnvironmentNames{
			BaseDir: envBaseDir, ProjectName: envProjectName, RunID: envRunID, JobID: envJobID,
			Executor: envExecutor, Bin: envBin, RunDir: envRunDir, JobDir: envJobDir, CWD: envCWD,
			JobName: envJobName, ArrayTaskID: envArrayTaskID, ArrayFirst: envArrayFirst, ArrayLast: envArrayLast,
			ArraySize: envArraySize, RunName: envRunName, LocalConcurrency: envRunLocalConc,
			BatchConcurrency: envRunBatchConc, Retry: envRunRetry, ExecutorOptions: envExecutorOpts,
			WatchedDirs: executor.WatchedDirsVariable, OutputSearches: executor.OutputSearchesVariable, GPUs: executor.GPUsVariable,
			AssumedGPUs: executor.AssumedGPUsVariable, CPUs: executor.CPUsVariable,
			AssumedCPUs: executor.AssumedCPUsVariable,
		},
		AttemptIDName:       envAttemptID,
		PropagatedVariables: propagatedEnvironmentVariables,
		ConfigPaths: func(paths state.ProjectPaths, configPath string) []string {
			var pathsForRun []string
			if configPath != "" {
				pathsForRun = append(pathsForRun, configPath)
			}
			if loaded, err := notification.Load(paths.BaseDir, paths.ProjectName); err == nil && loaded.Path != "" {
				pathsForRun = append(pathsForRun, loaded.Path)
			}
			return pathsForRun
		},
		RegisterRun:      registerRun,
		UnregisterRun:    unregisterRun,
		ListsCoordinator: true,
		Diagnose:         diagnoseJobResult,
		JobFinished:      runNotifications.JobFinished,
		RunContinued:     runNotifications.RunContinued,
		RunFinished: func(paths state.ProjectPaths, runID string, exitCode int) {
			// The run is final: no checker needs to watch its coordinator.
			if err := unlistCoordinator(runID); err != nil {
				notifydelivery.Warn("", runNotifications.Warnf, "cannot take run %s off the coordinator list: %v", runID, err)
			}
			runNotifications.RunFinished(paths, runID, exitCode)
		},
	}
}

// planRerunSelection decides which of the queue's jobs a run executes, as a
// run request planned before its run is recorded would; see
// projectrun.ReferenceRun and projectrun.Runner.PlanSelection.
func planRerunSelection(paths state.ProjectPaths, queue model.Queue, selection string, jobIDs []string, referenceRunID string, partialArray bool) (runcontract.Plan, error) {
	referenceRunID, err := projectrun.ReferenceRun(paths, selection, referenceRunID)
	if err != nil {
		return runcontract.Plan{}, err
	}
	return projectRunner().PlanSelection(paths, queue, "queue", selection, jobIDs, model.CommandSelector{}, jobfilter.Filter{}, referenceRunID, partialArray)
}

// finishRun finalizes a run whose jobs have ended; see
// projectrun.Runner.Finalize.
func finishRun(paths state.ProjectPaths, runID string, exitCode int) error {
	return projectRunner().Finalize(paths, runID, exitCode)
}

func loadSamplesPath(paths state.ProjectPaths, runID string) string {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return ""
	}
	return filepath.Join(runDir, state.LoadSamplesFileName)
}
