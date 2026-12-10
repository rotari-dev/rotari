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
	hasKnownFailure, hasUnknownOutcome := false, false
	for _, task := range ArrayTaskIDs(array) {
		result, ok := results[fmt.Sprintf("%s-%d", id, task)]
		if !ok {
			return JobResult{}, false
		}
		if !result.OutcomeUnknown && result.ExitCode != 0 && !hasKnownFailure {
			aggregate.ExitCode = result.ExitCode
			aggregate.Error = result.Error
			hasKnownFailure = true
		} else if result.OutcomeUnknown {
			hasUnknownOutcome = true
		}
	}
	aggregate.OutcomeUnknown = !hasKnownFailure && hasUnknownOutcome
	if aggregate.OutcomeUnknown {
		aggregate.ExitCode = 1
	}
	return aggregate, true
}
