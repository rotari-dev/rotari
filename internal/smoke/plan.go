package smoke

import (
	"errors"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/state"
)

// Trial is a planned smoke run.
type Trial struct {
	// Planned is the real run's plan in the source project, made at
	// Revision.
	Planned  projectrun.PlannedRun
	Revision string
	// Queue is the trial: copies of the jobs the real run executes, with
	// the settings applied.
	Queue model.Queue
}

// Plan plans the real run of sourcePaths' project as request would start it,
// at ifRevision when set, and returns its trial. The source project's shared
// state lock is held only while planning, so a caller holding no lock never
// nests it with the trial project's.
func Plan(runner projectrun.Runner, sourcePaths state.ProjectPaths, request projectrun.PlanRequest, ifRevision string, settings Settings) (Trial, error) {
	if request.UseResubmitOptions {
		return Trial{}, errors.New("--use-resubmit-options cannot be combined with --smoke")
	}
	if runner.NewJobID == nil {
		return Trial{}, errors.New("planning a smoke run needs a job ID source")
	}
	planned, revision, err := runner.PreviewRun(sourcePaths, nil, request, ifRevision)
	if err != nil {
		return Trial{}, err
	}
	queue, err := BuildQueue(sourcePaths.ProjectName, planned.Queue, planned.Plan, settings, projectrun.DefaultExecutor(planned.Queue, request.Executor), runner.NewJobID)
	if err != nil {
		return Trial{}, err
	}
	return Trial{Planned: planned, Revision: revision, Queue: queue}, nil
}

// JobIDs returns the IDs of the jobs the trial runs, with each array task's
// own ID.
func (trial Trial) JobIDs() []string {
	jobs := model.QueueToJobs(trial.Queue.Commands)
	ids := make([]string, len(jobs))
	for index, job := range jobs {
		ids[index] = job.ID
	}
	return ids
}
