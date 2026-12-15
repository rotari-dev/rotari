package smoke

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/queueedit"
	"github.com/rotari-dev/rotari/internal/run"
)

// BuildQueue returns the trial queue of a planned run of project: a copy of
// the jobs plan executes, narrowed by settings.PerMatrix, each with the
// settings applied, ROTARI_SMOKE=1, and no retries. defaultExecutor is the
// run's executor for jobs without their own; newID names copied matrix
// groups. source is not changed.
func BuildQueue(project string, source model.Queue, plan run.Plan, settings Settings, defaultExecutor string, newID func() string) (model.Queue, error) {
	kept := make(map[string]bool)
	keptGroups := make(map[string]bool)
	var jobIDs []string
	for _, command := range source.Commands {
		if command.Array == nil {
			if !plan.Execute[command.ID] {
				continue
			}
			if settings.PerMatrix == PerMatrixFirst && command.Matrix != nil {
				if keptGroups[command.Matrix.GroupID] {
					continue
				}
				keptGroups[command.Matrix.GroupID] = true
			}
			kept[command.ID] = true
			jobIDs = append(jobIDs, command.ID)
			continue
		}
		tasks := model.ArrayTaskIDs(command.Array)
		var executed []string
		for _, task := range tasks {
			if id := fmt.Sprintf("%s-%d", command.ID, task); plan.Execute[id] {
				executed = append(executed, id)
			}
		}
		if len(executed) == 0 {
			continue
		}
		if settings.PerMatrix == PerMatrixFirst {
			if command.Matrix != nil {
				if keptGroups[command.Matrix.GroupID] {
					continue
				}
				keptGroups[command.Matrix.GroupID] = true
			}
			executed = executed[:1]
		}
		for _, id := range executed {
			kept[id] = true
		}
		// The array's own ID copies it whole; task IDs narrow it.
		if len(executed) == len(tasks) {
			jobIDs = append(jobIDs, command.ID)
		} else {
			jobIDs = append(jobIDs, executed...)
		}
	}
	if len(jobIDs) == 0 {
		return model.Queue{}, fmt.Errorf("the run of project %q executes no job to try", project)
	}
	if err := checkMatrixDimensions(source, kept, settings); err != nil {
		return model.Queue{}, err
	}
	// The trial does not run the jobs the plan carries or leaves out. A kept
	// job's dependency on one of them is met as it would be in the real run:
	// by its carried result, or, for a member per_matrix left out, by the
	// success the trial assumes for it.
	results := make(map[string]model.JobResult)
	for _, job := range model.QueueToJobs(source.Commands) {
		if kept[job.ID] {
			continue
		}
		if result, carried := plan.CarriedResults[job.ID]; carried {
			results[job.ID] = result
		} else if plan.Execute[job.ID] {
			results[job.ID] = model.JobResult{ID: job.ID}
		}
	}
	destination := model.Queue{DefaultExecutor: source.DefaultExecutor, DefaultExecutorOptions: slices.Clone(source.DefaultExecutorOptions)}
	trial, _, err := queueedit.Copy(destination, ProjectName(project), queueedit.Run{
		ID: "being planned", Snapshot: source, Results: results, Foreign: true,
	}, queueedit.CopyRequest{Selection: "job-id", JobIDs: jobIDs, Overwrite: true}, newID)
	if err != nil {
		return model.Queue{}, fmt.Errorf("cannot build the smoke trial of project %q: %w", project, err)
	}
	overrides := append(slices.Clone(settings.Env), EnvName+"=1")
	noRetry := 0
	for index := range trial.Commands {
		command := &trial.Commands[index]
		if command.Matrix != nil {
			matrix := *command.Matrix
			matrix.BaseEnvironment = MergeEnv(matrix.BaseEnvironment, overrides)
			command.Matrix = &matrix
			command.Environment = model.MatrixEnvironment(matrix.BaseEnvironment, matrix.Values)
		} else {
			command.Environment = MergeEnv(command.Environment, overrides)
		}
		executorName := command.Executor
		if executorName == "" {
			executorName = defaultExecutor
		}
		options := settings.ExecutorOptionsByExecutor[executorName]
		if len(options) == 0 {
			options = settings.ExecutorOptions
		}
		if len(options) > 0 {
			command.ExecutorOptions = slices.Clone(options)
		}
		if settings.Timeout != "" {
			command.Timeout = settings.Timeout
		}
		command.Retry = &noRetry
		command.RetryOn, command.NoRetryOn = nil, nil
		// The trial's expect_written become each job's own declarations,
		// so the run plans, watches, and checks them as it does a job's,
		// and Evaluate reads the run's verdict.
		command.ExpectWritten = withDeclarations(command.ExpectWritten, command.RequireWritten, settings.ExpectWritten)
	}
	return trial, nil
}

// checkMatrixDimensions refuses an override of a variable that a kept
// matrix member takes from its matrix, which would change which member it
// is.
func checkMatrixDimensions(source model.Queue, kept map[string]bool, settings Settings) error {
	overridden := map[string]bool{EnvName: true}
	for _, entry := range settings.Env {
		name, _, _ := strings.Cut(entry, "=")
		overridden[name] = true
	}
	for _, command := range source.Commands {
		if command.Matrix == nil || !keptCommand(command, kept) {
			continue
		}
		for _, value := range command.Matrix.Values {
			if overridden[value.Name] {
				return fmt.Errorf("smoke env cannot set %s: it is a dimension of matrix %q, whose members take their own values", value.Name, command.Matrix.BaseName)
			}
		}
	}
	return nil
}

func keptCommand(command model.QueuedCommand, kept map[string]bool) bool {
	if command.Array == nil {
		return kept[command.ID]
	}
	for _, task := range model.ArrayTaskIDs(command.Array) {
		if kept[fmt.Sprintf("%s-%d", command.ID, task)] {
			return true
		}
	}
	return false
}

// withDeclarations returns expected with each of added that the job does not
// declare already, compared as cleaned paths.
func withDeclarations(expected, required, added []string) []string {
	seen := make(map[string]bool, len(expected)+len(required))
	for _, pattern := range append(append([]string(nil), expected...), required...) {
		seen[path.Clean(pattern)] = true
	}
	result := slices.Clone(expected)
	for _, pattern := range added {
		if !seen[path.Clean(pattern)] {
			seen[path.Clean(pattern)] = true
			result = append(result, pattern)
		}
	}
	return result
}
