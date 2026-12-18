package queueops

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/jobcontrol"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// executorChange is a queued job whose executor settings a change edited.
type executorChange struct {
	commandID string
	// executor is set when the job's executor changed.
	executor bool
	// options holds the job's new executor options when they changed.
	options        []string
	optionsChanged bool
}

// changedExecutorSettings reports how a change edited command's executor
// settings, from its definition before. When the change set single options
// (settings, as --set-executor-option gives them), those alone are what an
// active run's jobs need appended.
func changedExecutorSettings(before model.JobSpec, command model.QueuedCommand, settings []string) (executorChange, bool) {
	change := executorChange{
		commandID:      command.ID,
		executor:       before.Executor != command.Executor,
		options:        command.ExecutorOptions,
		optionsChanged: !slices.Equal(before.ExecutorOptions, command.ExecutorOptions),
	}
	if len(settings) > 0 {
		change.options = settings
	}
	return change, change.executor || change.optionsChanged
}

// activeRunExecutorWarnings explains, for each active run that has
// unfinished jobs among changes, that the run keeps the executor settings
// it started with, and gives the resubmit command that appends new
// executor options to those of its jobs not submitted yet. Without a
// filter on their state, the command also covers jobs waiting out a retry
// delay; resubmit skips the ones already submitted.
func activeRunExecutorWarnings(paths state.ProjectPaths, changes []executorChange) ([]string, error) {
	if len(changes) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(changes))
	for _, change := range changes {
		ids = append(ids, change.commandID)
	}
	runs, err := jobcontrol.UnfinishedJobs(paths, ids)
	if err != nil {
		return nil, err
	}
	var warnings []string
	for _, run := range runs {
		// Jobs given the same new options share one command.
		var groups []executorChange
		groupJobs := map[string][]string{}
		var kept []string
		for _, change := range changes {
			jobIDs := run.Jobs[change.commandID]
			if len(jobIDs) == 0 {
				continue
			}
			if change.executor || (change.optionsChanged && len(change.options) == 0) {
				kept = append(kept, jobIDs...)
			}
			if !change.optionsChanged || len(change.options) == 0 {
				continue
			}
			key := strings.Join(change.options, "\x00")
			if _, ok := groupJobs[key]; !ok {
				groups = append(groups, change)
			}
			groupJobs[key] = append(groupJobs[key], jobIDs...)
		}
		if len(groups) > 0 {
			var commands []string
			for _, group := range groups {
				jobIDs := groupJobs[strings.Join(group.options, "\x00")]
				commands = append(commands, "  "+jobcontrol.ResubmitCommand(paths, run.RunID, jobIDs, group.options))
			}
			warnings = append(warnings, fmt.Sprintf("warning: active run %s keeps the executor options its jobs started with; change edits the queue for the next run. To give the new options to the run's jobs that have not been submitted yet, including those waiting out a retry delay, run:\n%s\n"+
				"resubmit appends them to each job's options, so for a repeated option such as Slurm's --partition the new value wins; the jobs' later retries in that run use them too. It skips jobs already submitted (add --cancel to stop and run them again) and exits 1 only when none took the options; a listed job that has failed for good since then runs again.",
				run.RunID, strings.Join(commands, "\n")))
		}
		if len(kept) > 0 {
			warnings = append(warnings, fmt.Sprintf("warning: active run %s keeps the executor settings %s started with; change edits the queue for the next run, and resubmit can only append executor options to an active run's jobs, not change their executor or remove options.",
				run.RunID, strings.Join(kept, ", ")))
		}
	}
	return warnings, nil
}
