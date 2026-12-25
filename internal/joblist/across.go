package joblist

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// The state groups `rotari jobs --show` and the Web UI's Recent jobs page
// choose rows by. StateGroup decides a row's group.
const (
	GroupRunning   = "running"
	GroupFailed    = "failed"
	GroupSucceeded = "succeeded"
	GroupOther     = "other"
)

// Groups are the state groups in the order they are offered.
var Groups = []string{GroupRunning, GroupFailed, GroupSucceeded, GroupOther}

// Problem is a state directory, or one run of it, that a listing could not
// read. The rest of the listing stands; the caller names each problem.
type Problem struct {
	BaseDir string
	Project string
	RunID   string
	// Followup marks a run that only follow-ups leave out (AnnotateFailures),
	// rather than one whose own jobs are missing from the listing.
	Followup bool
	Err      error
}

func (problem Problem) Error() string {
	switch {
	case problem.RunID != "":
		return fmt.Sprintf("run %s of project %s in state directory %s: %v", problem.RunID, problem.Project, problem.BaseDir, problem.Err)
	case problem.Project != "":
		return fmt.Sprintf("project %s in state directory %s: %v", problem.Project, problem.BaseDir, problem.Err)
	default:
		return fmt.Sprintf("state directory %s: %v", problem.BaseDir, problem.Err)
	}
}

// CollectAcross is CollectFinishedIn for each of baseDirs, for project or
// every project when it is empty. A state directory that does not exist yet
// (the default before its first run) adds nothing; one whose jobs cannot be
// read is returned in problems and the others are still listed, as is a run
// whose jobs cannot be. Callers
// report registered state directories that are gone themselves.
//
// The state directories are read concurrently, since each may be on a
// network file system; rows and problems keep the order of baseDirs.
func CollectAcross(store state.Store, baseDirs []string, project string, now time.Time, spans []Interval) (rows []Row, problems []Problem) {
	type collected struct {
		rows     []Row
		problems []Problem
		err      error
	}
	results := make([]collected, len(baseDirs))
	state.ReadEach(len(baseDirs), func(index int) {
		projects, err := Projects(baseDirs[index], project)
		if errors.Is(err, state.ErrBaseDirMissing) {
			return
		}
		if err == nil {
			results[index].rows, results[index].problems, err = CollectFinishedIn(store, baseDirs[index], projects, now, spans)
		}
		results[index].err = err
	})
	rows = make([]Row, 0)
	for index, result := range results {
		if result.err != nil {
			problems = append(problems, Problem{BaseDir: baseDirs[index], Err: result.err})
			continue
		}
		rows = append(rows, result.rows...)
		problems = append(problems, result.problems...)
	}
	return rows, problems
}

// NormalizedState is a row's state without the marks the listing adds to
// it: "(recorded)", "(carried)", and "(accepted)".
func NormalizedState(value string) string {
	for _, annotation := range []string{" (recorded)", " (carried)", " (accepted)"} {
		value = strings.TrimSuffix(value, annotation)
	}
	return value
}

// StateGroup is the group of a row's state: running for jobs running or
// waiting their turn (running, waiting, pending, suspended), failed for
// failed, blocked, and cancelled jobs, succeeded, and other for the rest
// (unknown, interrupted, incomplete).
func StateGroup(value string) string {
	switch NormalizedState(value) {
	case "running", "waiting", "pending", "suspended":
		return GroupRunning
	case model.StatusFailed, model.StatusCancelled, "blocked":
		return GroupFailed
	case model.StatusSuccess:
		return GroupSucceeded
	default:
		return GroupOther
	}
}

// ParseGroups reads a comma-separated list of state groups. An unknown or
// repeated group, or an empty list, is an error.
func ParseGroups(text string) ([]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("name at least one state group: running, failed, succeeded, or other")
	}
	var groups []string
	for _, item := range strings.Split(text, ",") {
		item = strings.TrimSpace(item)
		if !slices.Contains(Groups, item) {
			return nil, fmt.Errorf("unknown state group %q: want running, failed, succeeded, or other", item)
		}
		if slices.Contains(groups, item) {
			return nil, fmt.Errorf("state group %q is given more than once", item)
		}
		groups = append(groups, item)
	}
	return groups, nil
}

// Selection chooses rows. Result is a model.ResultSelection (`--failed`,
// `--success`, `--unfinished`) decided by jobfilter.Filter.Selects; States
// are exact states (`--running`, `--waiting`, ...); Groups are state groups
// (`--show`). A row is listed when it meets every part that is set.
type Selection struct {
	Result string
	States []string
	Groups []string
}

// Select returns the rows selection chooses, in their order.
func Select(rows []Row, selection Selection) []Row {
	filtered := make([]Row, 0, len(rows))
	filter := jobfilter.Filter{}
	for _, row := range rows {
		normalized := NormalizedState(row.State)
		if len(selection.States) > 0 && !slices.Contains(selection.States, normalized) {
			continue
		}
		if len(selection.Groups) > 0 && !slices.Contains(selection.Groups, StateGroup(row.State)) {
			continue
		}
		if selection.Result != "" {
			result := model.JobResult{}
			finished := false
			switch normalized {
			case model.StatusSuccess:
				finished = true
			case model.StatusFailed, model.StatusCancelled, "blocked":
				finished, result.ExitCode = true, 1
			}
			// An empty filter on a job with no attributes or log to read
			// has no error.
			if selected, _ := filter.Selects(selection.Result, jobfilter.Job{Result: result, Finished: finished}); !selected {
				continue
			}
		}
		filtered = append(filtered, row)
	}
	return filtered
}

// OnlyFailed reports whether selection lists failed jobs alone: `--failed`,
// or the failed group by itself.
func (selection Selection) OnlyFailed() bool {
	return selection.Result == model.ResultSelection(true, false, false) ||
		len(selection.Groups) == 1 && selection.Groups[0] == GroupFailed
}
