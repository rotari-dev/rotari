package projectrun

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/experiment"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// PlanExperiment runs under the project lock, shared for preview and
// exclusive through Begin for apply. Only the missing evaluations enter
// the snapshot: a verified artifact is not a carried job result.
func (runner Runner) PlanExperiment(paths state.ProjectPaths, goalPath string, evidence experiment.Evidence, request PlanRequest) (PlannedRun, error) {
	goal, err := experiment.ReadGoal(goalPath)
	if err != nil {
		return PlannedRun{}, err
	}
	inspection, err := project.InspectWithoutCleanup(paths)
	if err != nil {
		return PlannedRun{}, err
	}
	dir, err := state.SafeJoin(paths.RunsDir, goal.SourceRunID)
	if err != nil {
		return PlannedRun{}, err
	}
	source, err := state.LoadRunSnapshot(dir)
	if err != nil {
		return PlannedRun{}, err
	}
	if source.CommandsErr != nil {
		return PlannedRun{}, fmt.Errorf("read evaluation jobs: %w", source.CommandsErr)
	}
	if source.SummaryErr != nil {
		return PlannedRun{}, fmt.Errorf("read finished experiment source %s: %w", goal.SourceRunID, source.SummaryErr)
	}
	if project.PhaseFrom(inspection, goal.SourceRunID, true) != project.RunPhaseFinished {
		return PlannedRun{}, fmt.Errorf("experiment source %s must be a finished run with a summary", goal.SourceRunID)
	}
	active, err := runner.experimentWriters(paths, inspection, goal)
	if err != nil {
		return PlannedRun{}, err
	}
	commands := make(map[string]model.QueuedCommand)
	for _, command := range source.Commands.Commands {
		commands[command.ID] = command
	}
	queue := source.Commands
	queue.Commands = nil
	plan := &experiment.Plan{SchemaVersion: 1, Project: paths.ProjectName, Validator: "evaluation-v1", SourceRunID: goal.SourceRunID}
	for _, target := range goal.Targets {
		command, ok := commands[target.JobID]
		if !ok {
			return PlannedRun{}, fmt.Errorf("target %q: no job %q in source %s", target.Name, target.JobID, goal.SourceRunID)
		}
		if command.Stage != "evaluate" || command.Array != nil || command.Matrix != nil ||
			len(command.AllDependencies())+len(command.AllTaskDependencies()) != 0 ||
			len(command.ExpectWritten) != 0 || len(command.RequireWritten) != 1 || command.RequireWritten[0] != target.Summary {
			return PlannedRun{}, fmt.Errorf("target %q needs an independent plain --stage evaluate job with --require-written naming its summary", target.Name)
		}
		row, err := target.Decide(active, evidence)
		if err != nil {
			return PlannedRun{}, fmt.Errorf("target %q: %w", target.Name, err)
		}
		row.Executor = command.Executor
		if row.Executor == "" {
			row.Executor = DefaultExecutor(queue, request.Executor)
		}
		if row.Decision == experiment.Evaluate {
			if row.Executor != "local" && row.Executor != "slurm" || command.Retry != nil && *command.Retry != 0 {
				return PlannedRun{}, fmt.Errorf("target %q needs local or Slurm execution without automatic retries", target.Name)
			}
			if row.Executor == "slurm" {
				options := request.Settings.JobOptions(row.Executor, command.ExecutorOptions, request.ExecutorOptions, queue.DefaultExecutorOptions)
				row.Memory, err = evaluationMemory(options)
				if err != nil {
					return PlannedRun{}, fmt.Errorf("target %q: %w", target.Name, err)
				}
			}
			command.MarkedStatus, command.Origin = "", nil
			queue.Commands = append(queue.Commands, command)
		}
		plan.Rows = append(plan.Rows, row)
	}
	plan.Summarize()
	var planned PlannedRun
	if len(queue.Commands) != 0 {
		planned, err = runner.PlanRun(paths, queue, request)
		if err != nil {
			return PlannedRun{}, err
		}
		plan.Warnings = planned.Warnings
		planned.SourceRunID, planned.SnapshotFromSource = goal.SourceRunID, true
	}
	revision, err := project.Revision(paths)
	if err != nil {
		return PlannedRun{}, err
	}
	hash := sha256.New()
	if err := json.NewEncoder(hash).Encode(struct {
		Directory, Revision, Options string
		Plan                         *experiment.Plan
		Queue                        model.Queue
		Limits                       []model.SharedLimits
	}{paths.ProjectDir, revision, request.OptionsRevision, plan, queue, planned.SharedLimits}); err != nil {
		return PlannedRun{}, fmt.Errorf("fingerprint experiment: %w", err)
	}
	plan.Revision = fmt.Sprintf("experiment-%x", hash.Sum(nil))
	planned.Experiment = plan
	return planned, nil
}

func evaluationMemory(options []string) (string, error) {
	words, err := executor.ExpandShellOptions(options)
	if err != nil {
		return "", err
	}
	var memory string
	for i, word := range words {
		switch {
		case word == "--array", strings.HasPrefix(word, "--array="), strings.HasPrefix(word, "-a"):
			return "", fmt.Errorf("cannot submit a Slurm array for a single evaluation")
		case strings.HasPrefix(word, "--mem="):
			memory = strings.TrimPrefix(word, "--mem=")
		case word == "--mem" && i+1 < len(words):
			memory = words[i+1]
		}
	}
	return memory, nil
}

// Open accepted plans are the reservations. They survive loss of the
// coordinator and disappear from consideration only at lifecycle settlement.
func (runner Runner) experimentWriters(paths state.ProjectPaths, inspection project.Inspection, goal experiment.Goal) ([]experiment.Reservation, error) {
	var writers []experiment.Reservation
	for _, run := range inspection.OpenRuns() {
		dir, err := state.SafeJoin(paths.RunsDir, run.RunID)
		if err != nil {
			return nil, err
		}
		accepted, err := readAcceptedPlan(dir)
		if err != nil {
			return nil, fmt.Errorf("check active writers in run %s: %w", run.RunID, err)
		}
		writer := experiment.Reservation{RunID: run.RunID, Interrupted: run.State == project.Interrupted}
		if accepted.Experiment != nil {
			for _, row := range accepted.Experiment.Rows {
				if row.Decision == experiment.Evaluate {
					writer.Target = row.Target
					writers = append(writers, writer)
				}
			}
			continue
		}
		context, err := state.LoadContext(runner.Store, dir)
		if err != nil {
			return nil, fmt.Errorf("read active run %s: %w", run.RunID, err)
		}
		execute := accepted.plan().Execute
		for _, job := range model.QueueToJobs(accepted.Queue.Commands) {
			if !execute[job.ID] {
				continue
			}
			jobDir, err := state.SafeJoin(dir, job.ID)
			if err != nil {
				return nil, err
			}
			declared, err := written.ExpandDeclarations(job, jobDir)
			if err != nil {
				return nil, err
			}
			for _, target := range goal.Targets {
				if job.ID == target.JobID || declared.MatchesOutput(resolveWorkingDirectory(context.CWD, job.WorkingDirectory), target.Summary) {
					writer.Target = experiment.Target{JobID: target.JobID, Summary: target.Summary}
					writers = append(writers, writer)
				}
			}
		}
	}
	return writers, nil
}
