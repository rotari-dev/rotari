package main

import (
	"bytes"
	"fmt"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
)

// formatRunCompletion describes a finished run for `run` and `wait`: a title
// line, labeled details with the run's counts, and for a failed run its
// failures grouped by cause as `lineage` prints them, each with the commands
// to show and rerun it. It stays short however many jobs fail. A smoke run,
// whose record is smoke, lists each job's verdict instead of the groups: a
// retry of its project would run the trial again without judging it.
func formatRunCompletion(paths state.ProjectPaths, runID string, summary model.RunSummary, smoke *smoke.Record) string {
	title := "=== Run finished ==="
	switch {
	case summary.Status == model.StatusCancelled:
		title = "=== Run cancelled ==="
	case summary.ExitCode != 0:
		title = "=== Run failed ==="
	}
	var header bytes.Buffer
	fmt.Fprintf(&header, "%s\n  Project: %s\n  Run: %s\n  Status: %s\n  Exit code: %d\n  Directory: %s\n",
		title, paths.ProjectName, model.RunLabel(runID, summary.RunName), summary.Status, summary.ExitCode, filepath.Join(paths.RunsDir, runID))
	if runError := runview.RunError(summary); runError != "" {
		fmt.Fprintf(&header, "  Error: %s\n", runError)
	}
	// The warnings themselves are in the run's progress, which a sync run
	// printed as they came; show lists them for a later look.
	if warnings, err := runview.RunWarnings(filepath.Join(paths.RunsDir, runID)); err != nil {
		fmt.Fprintf(&header, "  Warnings: unreadable (%v)\n", err)
	} else if warnings.Count > 0 {
		fmt.Fprintf(&header, "  Warnings: %d (rotari show %s--run-id %s lists them)\n", warnings.Count, runHintLocation(paths), executor.ShellQuote(runID))
	}
	inspect := fmt.Sprintf("\n%s\n  rotari show %s--run-id %s\n", cyan("Inspect run:"), runHintLocation(paths), executor.ShellQuote(runID))
	run, err := runview.LoadRun(paths, runID, jsonStore())
	if err != nil {
		if smoke != nil {
			return colorMessage(header.String()) + formatSmokeResult(paths, smoke) + inspect
		}
		return colorMessage(header.String())
	}
	counts := runlineage.Summarize(run)
	fmt.Fprintf(&header, "  Summary: jobs %d, succeeded %d, failed %d, blocked %d, unfinished %d",
		counts.Jobs, counts.Succeeded, counts.Failed, counts.Blocked, counts.Unfinished)
	if counts.Unknown > 0 {
		fmt.Fprintf(&header, ", unknown %d", counts.Unknown)
	}
	fmt.Fprintln(&header)
	carried := 0
	for _, job := range run.Jobs {
		if job.Carried {
			carried++
		}
	}
	if carried > 0 {
		fmt.Fprintf(&header, "  Carried: %d\n", carried)
	}
	for _, origin := range runlineage.SummarizeOrigins(run) {
		label := origin.RunID
		if label == "" {
			label = "new"
		}
		fmt.Fprintf(&header, "  Origin: %s %d\n", label, origin.Count)
	}
	message := colorMessage(header.String())
	if smoke != nil {
		return message + formatSmokeResult(paths, smoke) + inspect
	}
	groups := runlineage.FailureGroups(run)
	if len(groups) == 0 {
		return message
	}
	var failures bytes.Buffer
	failures.WriteString("\n")
	writeFailureGroups(&failures, groups, failureRetryHints(paths, runID))
	failures.WriteString(inspect)
	return message + failures.String()
}
