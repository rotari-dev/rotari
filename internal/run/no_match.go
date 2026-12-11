package run

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
)

// NoMatchingJobsError is the error for a selection that matches none of
// subject's jobs, such as `run R` or `queue "P"`. It counts the jobs by
// result and lists the failures by cause, as --filter-failure-cause selects
// them, so a selection with a mistyped cause or the wrong result shows what
// the jobs have. results holds a result for each finished job, keyed as
// jobIDs are, with array tasks by their task IDs.
func NoMatchingJobsError(subject string, jobIDs []string, results map[string]model.JobResult) error {
	var message strings.Builder
	message.WriteString(subject + " has no jobs matching selection")
	if len(jobIDs) == 0 {
		return errors.New(message.String())
	}
	statuses := make(map[string]int)
	causes := make(map[string]int)
	for _, id := range jobIDs {
		result, finished := results[id]
		statuses[model.ResultStatus(result, finished)]++
		if _, cause := model.FailureCause(result); finished && cause != "" {
			causes[cause]++
		}
	}
	counts := make([]string, 0, len(statuses))
	for _, status := range []struct{ status, text string }{
		{model.StatusSuccess, "succeeded"}, {model.StatusFailed, "failed"}, {model.StatusCancelled, "cancelled"},
		{model.StatusUnknown, "with an unknown outcome"}, {model.StatusUnfinished, "unfinished"},
	} {
		if n := statuses[status.status]; n > 0 {
			counts = append(counts, fmt.Sprintf("%d %s", n, status.text))
		}
	}
	noun := "jobs"
	if len(jobIDs) == 1 {
		noun = "job"
	}
	fmt.Fprintf(&message, "\nits %d %s: %s", len(jobIDs), noun, strings.Join(counts, ", "))
	if len(causes) > 0 {
		names := make([]string, 0, len(causes))
		for name := range causes {
			names = append(names, name)
		}
		slices.SortFunc(names, func(a, b string) int {
			return cmp.Or(cmp.Compare(causes[b], causes[a]), cmp.Compare(a, b))
		})
		message.WriteString("\nfailures by --filter-failure-cause:")
		for _, name := range names {
			fmt.Fprintf(&message, "\n  %d %s", causes[name], executor.ShellQuote(name))
		}
	}
	return errors.New(message.String())
}
