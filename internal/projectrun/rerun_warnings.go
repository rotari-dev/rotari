package projectrun

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

// The source snapshot, not the attempt that produced its result, identifies
// the work being retried. A copy may also have changed the local job ID.
type rerunSource struct {
	runID, jobID string
}

func (runner Runner) rerunWarnings(paths state.ProjectPaths, queue model.Queue, selected []string) []string {
	origins := model.QueueOriginsByJobID(queue)
	wanted := make(map[rerunSource]bool)
	for _, id := range selected {
		if origin := origins[id]; origin != nil && origin.RunID != "" && origin.JobID != "" {
			wanted[rerunSource{origin.RunID, origin.JobID}] = true
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	inspection, err := project.InspectWithoutCleanup(paths)
	if err != nil {
		return []string{fmt.Sprintf("warning: cannot check for overlapping reruns: %v", err)}
	}
	var warnings []string
	for _, active := range inspection.OpenRuns() {
		if active.State != project.Running {
			continue
		}
		overlaps, err := runner.activeReruns(paths, active.RunID, wanted)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("warning: cannot check for overlapping reruns in run %s: %v", active.RunID, err))
		}
		for _, source := range slices.Sorted(maps.Keys(overlaps)) {
			ids := overlaps[source]
			slices.Sort(ids)
			ids = slices.Compact(ids)
			jobs, list := "job "+ids[0], ""
			if len(ids) > 1 {
				jobs = fmt.Sprintf("%d jobs", len(ids))
				list = ": " + strings.Join(ids, ", ")
			}
			warnings = append(warnings, fmt.Sprintf("warning: run %s is already rerunning %s from run %s (rotari show -r %s)%s", active.RunID, jobs, source, active.RunID, list))
		}
	}
	return warnings
}

func (runner Runner) activeReruns(paths state.ProjectPaths, runID string, wanted map[rerunSource]bool) (map[string][]string, error) {
	dir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return nil, err
	}
	accepted, err := readAcceptedPlan(dir)
	if err != nil {
		return nil, err
	}
	origins := model.QueueOriginsByJobID(accepted.Queue)
	var matches []string
	for _, id := range accepted.Execute {
		if origin := origins[id]; origin != nil && wanted[rerunSource{origin.RunID, origin.JobID}] {
			matches = append(matches, id)
		}
	}
	if len(matches) == 0 {
		return nil, nil
	}
	summary, err := state.LoadRunSummary(filepath.Join(dir, "summary.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	results := model.ResultsByID(summary.Results)
	final := make([]bool, len(matches))
	errs := make([]error, len(matches))
	state.ReadEach(len(matches), func(i int) {
		id := matches[i]
		jobDir, err := state.LatestAttemptJobDir(dir, id)
		if err != nil {
			errs[i] = err
			return
		}
		result, recorded := results[id]
		// A failed attempt may still be waiting for an automatic retry.
		final[i], errs[i] = jobstatus.ReadJob(runner.Store, jobDir, result, recorded).Final()
	})
	overlaps := make(map[string][]string)
	for i, id := range matches {
		if errs[i] != nil {
			errs[i] = fmt.Errorf("job %s: %w", id, errs[i])
			continue
		}
		if !final[i] {
			origin := origins[id]
			overlaps[origin.RunID] = append(overlaps[origin.RunID], origin.JobID)
		}
	}
	return overlaps, errors.Join(errs...)
}
