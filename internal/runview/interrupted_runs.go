package runview

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
)

// InterruptedRun is a run whose coordinator stopped and that nobody has
// continued, released (unlock), or deleted. Until then its unfinished jobs
// wait, whichever project a reader is working in.
type InterruptedRun struct {
	Project string            `json:"project"`
	RunID   string            `json:"run_id"`
	Counts  runlineage.Counts `json:"counts"`
	// Stop is what the run recorded about its coordinator stopping, without
	// probing executions.
	Stop  string             `json:"stop"`
	Paths state.ProjectPaths `json:"-"`
}

// InterruptedRuns returns the interrupted runs of every project in baseDir,
// oldest first. It changes nothing: a stale lock is left for the reader of
// that project to remove (SAFE-11), and job counts come from the shared status
// chain, without probing executors. A project that
// cannot be read is reported in the error, and the others are still returned.
func InterruptedRuns(baseDir string) ([]InterruptedRun, error) {
	names, err := state.ProjectNamesOrNone(baseDir)
	if err != nil {
		return nil, err
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	var runs []InterruptedRun
	var errs []error
	for _, name := range names {
		paths, err := state.ResolveProjectPaths(baseDir, name)
		if err != nil {
			errs = append(errs, fmt.Errorf("project %s: %w", name, err))
			continue
		}
		inspection, err := project.InspectWithoutCleanup(paths)
		if err != nil {
			errs = append(errs, fmt.Errorf("project %s: %w", name, err))
			continue
		}
		for _, open := range inspection.OpenRuns() {
			if open.State != project.Interrupted {
				continue
			}
			run := InterruptedRun{Project: name, RunID: open.RunID, Paths: paths}
			loaded, err := LoadRun(paths, open.RunID, store)
			if err != nil {
				errs = append(errs, fmt.Errorf("project %s run %s: %w", name, open.RunID, err))
			} else {
				run.Counts = runlineage.Summarize(loaded)
			}
			if notice, err := loadInterruption(paths, open.RunID); err == nil {
				run.Stop = notice.Message
			} else {
				run.Stop = "coordinator stop evidence could not be read: " + err.Error()
			}
			runs = append(runs, run)
		}
	}
	sort.Slice(runs, func(i, j int) bool {
		if runs[i].RunID != runs[j].RunID {
			return runs[i].RunID < runs[j].RunID
		}
		return runs[i].Project < runs[j].Project
	})
	return runs, errors.Join(errs...)
}

// InterruptedRunsShown is how many interrupted runs a notice names; it gives
// the count of the rest.
const InterruptedRunsShown = 5

// InterruptedRunsNotice is the one line that tells a reader about runs, for
// CLI stderr and so MCP warnings. recovery says how to preview continuing a
// run, such as the CLI command for it; the notice gives it for the oldest
// run. It is "" without runs.
func InterruptedRunsNotice(runs []InterruptedRun, recovery func(InterruptedRun) string) string {
	if len(runs) == 0 {
		return ""
	}
	subject := "1 run in this state directory was interrupted"
	if len(runs) > 1 {
		subject = fmt.Sprintf("%d runs in this state directory were interrupted", len(runs))
	}
	text := subject + " and waits to be continued or released:"
	for index, run := range runs {
		if index == InterruptedRunsShown {
			text += fmt.Sprintf(" and %d more (rotari runs --interrupted lists them);", len(runs)-index)
			break
		}
		text += fmt.Sprintf(" project %s run %s (%s);", noticeName(run.Project), run.RunID, interruptedCounts(run.Counts))
	}
	first, which := runs[0], ""
	if len(runs) > 1 {
		which = " for the oldest"
	}
	return text + " preview a new coordinator" + which + " with: " + recovery(first)
}

// ContinuePreviewCommand is the CLI command that previews continuing run;
// location renders its project's --basedir and --project-name.
func ContinuePreviewCommand(location func(state.ProjectPaths) string) func(InterruptedRun) string {
	return func(run InterruptedRun) string {
		return "rotari continue " + location(run.Paths) + " --run-id " + run.RunID + " --dry-run"
	}
}

// noticeName keeps a project name on the notice's one line: a name with
// spaces, quotes, or control characters is quoted.
func noticeName(name string) string {
	if quoted := strconv.Quote(name); quoted[1:len(quoted)-1] != name || strings.ContainsAny(name, " ;") {
		return quoted
	}
	return name
}

func interruptedCounts(counts runlineage.Counts) string {
	if counts.Jobs == 0 {
		return "no jobs recorded"
	}
	text := fmt.Sprintf("%d of %d jobs unfinished", counts.Unfinished, counts.Jobs)
	if counts.Failed > 0 {
		text += fmt.Sprintf(", %d failed", counts.Failed)
	}
	if counts.Unknown > 0 {
		text += fmt.Sprintf(", %d unknown", counts.Unknown)
	}
	return text
}
