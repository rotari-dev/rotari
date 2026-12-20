package supervisor

import (
	"errors"
	"fmt"

	"github.com/rotari-dev/rotari/internal/experiment"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
)

// PreviewExperiment also handles an approved no-op without starting a
// supervisor. A plan that needs execution always goes through prepareRun.
func PreviewExperiment(runner projectrun.Runner, paths state.ProjectPaths, request server.Request) (*experiment.Plan, error) {
	if request.Experiment == nil {
		return nil, errors.New("missing experiment goal")
	}
	evidence, err := experiment.Inspect(request.Experiment.GoalPath)
	if err != nil {
		return nil, err
	}
	release, err := state.AcquireStateReadLock(paths.StateLockFile)
	if err != nil {
		return nil, fmt.Errorf("lock experiment: %w", err)
	}
	defer release()
	if err := project.EnsureStartable(paths); err != nil {
		return nil, err
	}
	planned, err := planExperiment(runner, paths, request, evidence)
	if err != nil {
		return nil, err
	}
	return planned.Experiment, nil
}

func planExperiment(runner projectrun.Runner, paths state.ProjectPaths, request server.Request, evidence experiment.Evidence) (projectrun.PlannedRun, error) {
	if request.Experiment == nil || !request.Async || request.Smoke != nil || request.Retry != 0 ||
		request.SourceRunID != "" || request.SourcePolicy != "" || request.Selection != "" ||
		len(request.JobIDs) != 0 || !request.Filter.Empty() || requestScope(request).Kinds() != 0 {
		return projectrun.PlannedRun{}, errors.New("experiment needs an independent async evaluation without run selectors, smoke or automatic retries")
	}
	goalPath, approved, revision := request.Experiment.GoalPath, request.Experiment.Approved, request.IfRevision
	request.Experiment, request.IfRevision = nil, ""
	options, err := startRequestFingerprint(request)
	if err != nil {
		return projectrun.PlannedRun{}, err
	}
	input := planRequest(request)
	input.OptionsRevision = options
	planned, err := runner.PlanExperiment(paths, goalPath, evidence, input)
	if err != nil {
		return projectrun.PlannedRun{}, err
	}
	if approved != nil {
		if err := planned.Experiment.Check(*approved, revision); err != nil {
			return projectrun.PlannedRun{}, err
		}
	}
	return planned, nil
}
