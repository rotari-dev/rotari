package model

import (
	"fmt"
	"strings"
)

func RunStatus(exitCode int) string {
	if exitCode == 0 {
		return "finished"
	}
	return "failed"
}

func CountRunResults(results []JobResult) (successCount, failedCount int) {
	for _, result := range results {
		if result.OutcomeUnknown {
			continue
		}
		if result.ExitCode == 0 {
			successCount++
		} else {
			failedCount++
		}
	}
	return successCount, failedCount
}

// SummaryStatus distinguishes a run that lost tracking from one with a
// confirmed failure. Jobs blocked by another job supply no independent
// evidence of failure.
func SummaryStatus(results []JobResult, exitCode int) string {
	unknown := false
	for _, result := range results {
		if result.OutcomeUnknown {
			unknown = true
		} else if result.ExitCode != 0 && !IsBlockedResult(result) {
			return StatusFailed
		}
	}
	if unknown {
		return StatusUnknown
	}
	return RunStatus(exitCode)
}

func ResultSelection(failed, unfinished, success bool) string {
	selections := make([]string, 0, 3)
	if failed {
		selections = append(selections, "failed")
	}
	if unfinished {
		selections = append(selections, "unfinished")
	}
	if success {
		selections = append(selections, "success")
	}
	return strings.Join(selections, ",")
}

func ResultSelectionMatches(selection string, result JobResult, finished bool) bool {
	for _, filter := range strings.Split(selection, ",") {
		switch filter {
		case "failed":
			if finished && !result.OutcomeUnknown && result.ExitCode != 0 {
				return true
			}
		case "unfinished":
			if !finished {
				return true
			}
		case "success":
			if finished && !result.OutcomeUnknown && result.ExitCode == 0 {
				return true
			}
		case "unknown":
			if finished && result.OutcomeUnknown {
				return true
			}
		}
	}
	return false
}

func ResultsByID(results []JobResult) map[string]JobResult {
	byID := make(map[string]JobResult, len(results))
	for _, result := range results {
		byID[result.ID] = result
	}
	return byID
}

// QueueOriginsByJobID is OriginOf for every job of queue that has an origin:
// each command ID, and each task of an array.
func QueueOriginsByJobID(queue Queue) map[string]*JobOrigin {
	origins := make(map[string]*JobOrigin)
	for _, command := range queue.Commands {
		if command.Origin != nil {
			origins[command.ID] = command.Origin
		}
		for taskID, origin := range command.TaskOrigins {
			if origin != nil {
				origins[taskID] = origin
			}
		}
		for _, task := range ArrayTaskIDs(command.Array) {
			if origin := TaskOrigin(command, task); origin != nil {
				origins[fmt.Sprintf("%s-%d", command.ID, task)] = origin
			}
		}
	}
	return origins
}

func AggregatedJobResult(id string, array *ArraySpec, results map[string]JobResult) (JobResult, bool) {
	if array == nil {
		result, finished := results[id]
		return result, finished
	}
	aggregate := JobResult{ID: id}
	for _, task := range ArrayTaskIDs(array) {
		result, ok := results[fmt.Sprintf("%s-%d", id, task)]
		if !ok {
			return JobResult{}, false
		}
		aggregate.IncludeTaskOutcome(result)
	}
	return aggregate, true
}

// IncludeTaskOutcome folds a finished task into an array result. The first
// known failure outweighs unknown tracking; tracking loss alone makes the
// array unknown, with a nonzero exit code, rather than failed.
func (aggregate *JobResult) IncludeTaskOutcome(task JobResult) {
	switch {
	case aggregate.ExitCode != 0 && !aggregate.OutcomeUnknown:
	case task.OutcomeUnknown:
		if !aggregate.OutcomeUnknown {
			aggregate.ExitCode, aggregate.Error = task.ExitCode, task.Error
			aggregate.OutcomeUnknown, aggregate.SubmissionFailure = true, task.SubmissionFailure
			if aggregate.ExitCode == 0 {
				aggregate.ExitCode = 1
			}
		}
	case task.ExitCode != 0:
		aggregate.ExitCode, aggregate.Error = task.ExitCode, task.Error
		aggregate.OutcomeUnknown, aggregate.SubmissionFailure = false, task.SubmissionFailure
	}
}
