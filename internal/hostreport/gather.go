package hostreport

import (
	"fmt"
	"time"

	"github.com/rotari-dev/rotari/internal/state"
)

// Output is what `rotari host-report --json` prints and the Web UI's
// /api/hosts answers: the report, and what could not be read for it.
type Output struct {
	Report
	Problems []string `json:"problems"`
}

// Gather collects the runs of baseDirs (of project only, when it is set) for
// the window that ends at now and builds their report. Problems name what
// was left out. When no state directory could be read, the error says so:
// that is a failure, not an empty report.
func Gather(store state.Store, baseDirs []string, project string, window time.Duration, now time.Time) (Output, error) {
	start := now.Add(-window)
	runs, problems := Collect(store, baseDirs, project, start, now)
	output := Output{Report: Build(runs, start, now), Problems: make([]string, 0, len(problems))}
	for _, problem := range problems {
		output.Problems = append(output.Problems, problem.Error())
	}
	unreadable := 0
	for _, problem := range problems {
		if problem.Project == "" && problem.RunID == "" {
			unreadable++
		}
	}
	if len(baseDirs) > 0 && unreadable == len(baseDirs) {
		return output, fmt.Errorf("no state directory could be read: %w", problems[0])
	}
	return output, nil
}
