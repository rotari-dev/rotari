package joblist

import (
	"fmt"
	"sort"

	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
)

// How a failed job has gone since: its status in the newest run of its
// project that has it, as `rotari lineage --latest` follows it.
const (
	// StillFailing is a failed job that no later run has, or that later
	// runs only carried on without running it.
	StillFailing = "still_failing"
	// FailedAgain is a failed job that a later run also failed or blocked.
	FailedAgain = "failed_again"
	// Fixed is a failed job that a later run finished successfully.
	Fixed = "fixed"
	// InProgress is a failed job that a later run has not finished.
	InProgress = "in_progress"
	// FollowupUnknown is a failed job whose newest run left it unknown.
	FollowupUnknown = "unknown"
)

// Failure says why a failed row failed and how its job has gone since.
type Failure struct {
	// Kind is runlineage.FailureKindDiagnosis or a model.FailureKind*
	// value; Cause names the diagnosis rule, and repeats Kind otherwise.
	// runlineage.Failure decides both.
	Kind  string
	Cause string
	// Followup is StillFailing, FailedAgain, Fixed, InProgress, or
	// FollowupUnknown. LatestRunID and LatestJobID locate the job in the
	// newest run that has it, which may only have carried its result on;
	// they are the row's own when no later run has it.
	Followup    string
	LatestRunID string
	LatestJobID string
}

// AnnotateFailures sets Failure on each failed, blocked, or cancelled row
// that runlineage.Failure counts as failed: its cause,
// and its job followed through the project's later runs, ordered by
// runview.RunsByStart because a retry can share its source's second. A run
// that cannot be loaded is returned as a problem and left out: its rows
// get no Failure, and the follow-ups of earlier rows do not see it.
func AnnotateFailures(store state.Store, rows []Row) []Problem {
	type projectKey struct{ baseDir, project string }
	byProject := make(map[projectKey][]int)
	var keys []projectKey
	for index, row := range rows {
		switch NormalizedState(row.State) {
		case "failed", "blocked", "cancelled":
		default:
			continue
		}
		key := projectKey{row.BaseDir, row.Project}
		if _, ok := byProject[key]; !ok {
			keys = append(keys, key)
		}
		byProject[key] = append(byProject[key], index)
	}
	var problems []Problem
	for _, key := range keys {
		problems = append(problems, annotateProject(store, key.baseDir, key.project, rows, byProject[key])...)
	}
	return problems
}

// annotateProject annotates the failed rows (indexes) of one project,
// loading each of its runs from the earliest of theirs on once.
func annotateProject(store state.Store, baseDir, project string, rows []Row, indexes []int) []Problem {
	problem := func(runID string, err error) Problem {
		return Problem{BaseDir: baseDir, Project: project, RunID: runID, Followup: runID != "", Err: err}
	}
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		return []Problem{problem("", err)}
	}
	order, err := runview.RunsByStart(paths)
	if err != nil {
		return []Problem{problem("", fmt.Errorf("order runs: %w", err))}
	}
	position := make(map[string]int, len(order))
	for index, runID := range order {
		position[runID] = index
	}
	first := len(order)
	for _, index := range indexes {
		if at, ok := position[rows[index].RunID]; ok && at < first {
			first = at
		}
	}
	// loaded holds the project's runs from first on, oldest first; at maps
	// a run ID to its place in loaded.
	var problems []Problem
	var loaded []runlineage.Run
	at := make(map[string]int)
	for _, runID := range order[min(first, len(order)):] {
		run, err := runview.LoadRun(paths, runID, store)
		if err != nil {
			problems = append(problems, problem(runID, err))
			continue
		}
		at[runID] = len(loaded)
		loaded = append(loaded, run)
	}
	sort.Ints(indexes)
	for _, index := range indexes {
		row := &rows[index]
		place, ok := at[row.RunID]
		if !ok {
			continue
		}
		run := loaded[place]
		var job runlineage.Job
		found := false
		for _, candidate := range run.Jobs {
			if candidate.Spec.ID == row.JobID {
				job, found = candidate, true
				break
			}
		}
		if !found {
			continue
		}
		failure, failed := runlineage.Failure(job)
		if !failed {
			continue
		}
		annotation := Failure{Kind: failure.Kind, Cause: failure.Cause, Followup: StillFailing, LatestRunID: row.RunID, LatestJobID: row.JobID}
		latest := runlineage.Latest(run, loaded[place+1:])
		for _, followed := range latest.Jobs {
			if followed.JobID != row.JobID || followed.LatestRunID == row.RunID {
				continue
			}
			annotation.LatestRunID, annotation.LatestJobID = followed.LatestRunID, followed.LatestJobID
			annotation.Followup = followupOf(followed.Status)
			if followed.Carried && annotation.Followup == FailedAgain && !followed.FailedLater {
				// The later runs only carried the failure on.
				annotation.Followup = StillFailing
			}
		}
		row.Failure = &annotation
	}
	return problems
}

func followupOf(status string) string {
	switch status {
	case runlineage.StatusSuccess:
		return Fixed
	case runlineage.StatusFailed, runlineage.StatusBlocked:
		return FailedAgain
	case runlineage.StatusUnfinished:
		return InProgress
	default:
		return FollowupUnknown
	}
}

// FollowupText describes a failure's follow-up for a listing: "still
// failing", "fixed in RUN", "failed again in RUN", "running again in RUN",
// or "unknown in RUN".
func (failure Failure) FollowupText() string {
	switch failure.Followup {
	case StillFailing:
		return "still failing"
	case Fixed:
		return "fixed in " + failure.LatestRunID
	case FailedAgain:
		return "failed again in " + failure.LatestRunID
	case InProgress:
		return "running again in " + failure.LatestRunID
	default:
		return "unknown in " + failure.LatestRunID
	}
}

// CauseText is the cause as listings print it: a diagnosis rule's name
// marked as a rule, or the failure kind.
func (failure Failure) CauseText() string {
	if failure.Kind == runlineage.FailureKindDiagnosis {
		return failure.Cause + " (rule)"
	}
	return failure.Cause
}
