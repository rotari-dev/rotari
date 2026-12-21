package resolve

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// --run-id and --job-id take only IDs: run and job names need not be
// unique, and one job's name can be another job's ID, so a value they do
// not find is not looked up as a name and used. Instead their not-found
// errors name what the value does match, and the option that takes it.

// maxHintRuns is how many runs a not-found hint lists.
const maxHintRuns = 5

// runNotFound reports that requested is not a run of paths's project. When
// requested is the run name (--run-name) of runs there, it names them.
func runNotFound(paths state.ProjectPaths, requested string) error {
	message := fmt.Sprintf("run %q not found in project %q", requested, paths.ProjectName)
	runs, err := runsByName(paths.BaseDir, []string{paths.ProjectName}, requested, false)
	if err != nil {
		return fmt.Errorf("%s (looking for runs named %q failed: %v)", message, requested, err)
	}
	if len(runs) == 0 {
		return errors.New(message)
	}
	order, err := state.RunsNewestFirst(paths)
	if err != nil {
		return fmt.Errorf("%s (ordering the runs named %q failed: %v)", message, requested, err)
	}
	rank := make(map[string]int, len(order))
	for index, runID := range order {
		rank[runID] = index
	}
	sort.SliceStable(runs, func(i, j int) bool { return rank[runs[i].RunID] < rank[runs[j].RunID] })
	return fmt.Errorf("%s; %q is the name of %s", message, requested, runIDHint(runs, false))
}

// JobIDNotFound reports that jobID was not found where Jobs(scope,
// cliProjectName, jobID, false, includeQueue) looked, which where
// describes. It names the jobs there whose name is jobID, and the saved runs
// of the same projects that hold a job with ID jobID; failing both, the
// saved runs that hold a job named jobID.
func JobIDNotFound(scope Scope, cliProjectName, jobID, where string, includeQueue bool) error {
	message := fmt.Sprintf("job ID %q not found in %s", jobID, where)
	named, err := Jobs(scope, cliProjectName, jobID, true, includeQueue)
	if err != nil {
		return fmt.Errorf("%s (looking for jobs named %q failed: %v)", message, jobID, err)
	}
	if len(named) > 0 {
		message += "; " + model.JobNameHint([]string{jobID})
	}
	var byID, byName []Run
	for _, wantName := range []bool{false, true} {
		runs, err := searchProjects(scope, cliProjectName, func(baseDir string, projects []string) ([]Run, error) {
			return runsWithJob(baseDir, projects, jobID, wantName)
		})
		if err != nil {
			return fmt.Errorf("%s (looking for runs with job %q failed: %v)", message, jobID, err)
		}
		if wantName {
			byName = runs
		} else {
			byID = runs
		}
		if len(runs) > 0 || len(named) > 0 {
			break
		}
	}
	switch {
	case len(byID) > 0:
		message += fmt.Sprintf("; job %q is in %s", jobID, runIDHint(byID, false))
	case len(byName) > 0:
		message += fmt.Sprintf("; %q is a job name, and --job-id takes only job IDs: a job of that name is in %s", jobID, runIDHint(byName, true))
	}
	return errors.New(message)
}

// runsWithJob lists the saved runs of projects whose command snapshot holds
// a job, or array task, with ID jobID, or with that name when byName; each
// project's newest first.
func runsWithJob(baseDir string, projects []string, jobID string, byName bool) ([]Run, error) {
	var found []Run
	for _, projectName := range projects {
		paths, err := state.ResolveProjectPaths(baseDir, projectName)
		if err != nil {
			return nil, err
		}
		runIDs, err := state.RunsNewestFirst(paths)
		if err != nil {
			return nil, err
		}
		for _, runID := range runIDs {
			queue, err := state.LoadQueue(filepath.Join(paths.RunsDir, runID, "commands.json"))
			if err != nil {
				return nil, fmt.Errorf("run %s: %w", runID, err)
			}
			if _, ok := JobInQueue(queue, jobID, byName); ok {
				found = append(found, Run{BaseDir: baseDir, ProjectName: projectName, RunID: runID})
			}
		}
	}
	return found, nil
}

// runIDHint names runs, which are given newest first, and says to pass one
// to --run-id, and with withJobName the job's name to --job-name.
func runIDHint(runs []Run, withJobName bool) string {
	ids := make([]string, 0, len(runs))
	seen := make(map[string]bool, len(runs))
	for _, run := range runs {
		if !seen[run.RunID] {
			seen[run.RunID] = true
			ids = append(ids, run.RunID)
		}
	}
	options, mcp := "", "MCP run_id"
	if withJobName {
		options, mcp = " with --job-name", "MCP run_id and job_name"
	}
	if len(ids) == 1 {
		return fmt.Sprintf("run %s: use --run-id %s%s (%s)", ids[0], ids[0], options, mcp)
	}
	listed := ids
	more := ""
	if len(ids) > maxHintRuns {
		listed = ids[:maxHintRuns]
		more = fmt.Sprintf(" and %d older", len(ids)-maxHintRuns)
	}
	return fmt.Sprintf("runs %s%s (newest first): pass one to --run-id%s (%s)", strings.Join(listed, ", "), more, options, mcp)
}
