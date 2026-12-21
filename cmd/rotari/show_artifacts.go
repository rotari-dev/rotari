package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// shownArtifacts is how many artifact candidates `show` of one job lists
// before pointing to --artifacts.
const shownArtifacts = 20

// showJobArtifacts prints every artifact candidate of one job attempt and
// the discovery diagnostics, for `show -j JOB --artifacts`. A carried job's
// candidates are those of the attempt that produced its result.
func showJobArtifacts(writer io.Writer, paths state.ProjectPaths, runID, jobID, attemptID string) int {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		printError(err)
		return 1
	}
	queue, err := state.LoadQueue(filepath.Join(runDir, "commands.json"))
	if err != nil {
		printErrorf("failed to read commands: %v", err)
		return 1
	}
	found := false
	for _, job := range model.QueueToJobs(queue.Commands) {
		found = found || job.ID == jobID
	}
	if !found {
		printErrorf(jobNotFoundMessage, jobID, runID)
		return 1
	}
	writeShowTargetHeaderWithMode(writer, paths, "run job")
	fmt.Fprintf(writer, "%s %s\n%s %s\n", cyan("Run:"), runID, cyan("Job:"), jobID)
	if attemptID != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Attempt ID:"), attemptID)
	}
	listing := jobstatus.ListArtifacts(jsonStore(), paths.RunsDir, model.JobOrigin{RunID: runID, JobID: jobID, AttemptID: attemptID})
	writeArtifactListing(writer, listing, 0, "")
	return 0
}

// writeArtifactListing prints a listing: one line per candidate with what
// is at its path now, the path, and where it was found. With a limit, the
// rest are counted and more names the command that lists them; without
// one, the discovery diagnostics follow.
func writeArtifactListing(writer io.Writer, listing jobstatus.ArtifactListing, limit int, more string) {
	writeArtifactCandidates(writer, listing, limit, more)
	writeWrittenListing(writer, listing.Written, limit, more)
}

func writeArtifactCandidates(writer io.Writer, listing jobstatus.ArtifactListing, limit int, more string) {
	switch {
	case listing.Error != "":
		fmt.Fprintf(writer, "%s unreadable (%s)\n", cyan("Artifacts:"), listing.Error)
		return
	case !listing.Recorded:
		fmt.Fprintf(writer, "%s (not recorded)\n", cyan("Artifacts:"))
		return
	case len(listing.Entries) == 0:
		fmt.Fprintf(writer, "%s none found\n", cyan("Artifacts:"))
	default:
		if listing.WorkingDirectory != "" {
			fmt.Fprintf(writer, "%s relative to %s\n", cyan("Artifacts:"), listing.WorkingDirectory)
		} else {
			fmt.Fprintln(writer, cyan("Artifacts:"))
		}
		shown := listing.Entries
		if limit > 0 && len(shown) > limit {
			shown = shown[:limit]
		}
		for _, entry := range shown {
			fmt.Fprintf(writer, "  %-9s  %s  (%s)\n", entry.Type, entry.DisplayPath, entry.Origin)
		}
		if hidden := len(listing.Entries) - len(shown); hidden > 0 {
			fmt.Fprintf(writer, "  ... and %d more: %s\n", hidden, more)
		}
	}
	if limit == 0 && len(listing.Diagnostics) > 0 {
		fmt.Fprintln(writer, cyan("Discovery notes:"))
		for _, diagnostic := range listing.Diagnostics {
			if diagnostic.Source != "" {
				fmt.Fprintf(writer, "  %s: %s\n", diagnostic.Source, diagnostic.Message)
			} else {
				fmt.Fprintf(writer, "  %s\n", diagnostic.Message)
			}
		}
	}
}

// writeWrittenListing prints the files the attempt wrote in its run's
// watched directories, marking with ! those another job also wrote, then the
// other jobs. With a limit, the rest are counted as in writeArtifactListing
// and the other jobs are left to the job's own lines.
func writeWrittenListing(writer io.Writer, listing *jobstatus.WrittenListing, limit int, more string) {
	if listing == nil {
		return
	}
	fmt.Fprintf(writer, "%s %d\n", cyan("Written by this attempt:"), len(listing.Entries))
	shown := listing.Entries
	if limit > 0 && len(shown) > limit {
		shown = shown[:limit]
	}
	for _, entry := range shown {
		mark := " "
		if len(entry.Overlaps) > 0 {
			mark = yellow("!")
		}
		fmt.Fprintf(writer, "%s %-9s  %s\n", mark, entry.Type, entry.DisplayPath)
	}
	if hidden := len(listing.Entries) - len(shown); hidden > 0 {
		fmt.Fprintf(writer, "  ... and %d more: %s\n", hidden, more)
	}
	if listing.LimitReached {
		fmt.Fprintf(writer, "  %s\n", yellow(fmt.Sprintf("listing stopped at %d files", state.WrittenLimit)))
	}
	if limit > 0 {
		// The job's own lines above already name the other jobs.
		return
	}
	for _, overlap := range listing.Overlaps {
		fmt.Fprintf(writer, "%s %s\n", yellow("!"), written.Describe(overlap))
	}
	if listing.OverlapsOmitted > 0 {
		fmt.Fprintf(writer, "%s %s\n", yellow("!"), written.DescribeOmitted(listing.OverlapsOmitted))
	}
	if len(listing.MissingWritten) > 0 {
		fmt.Fprintf(writer, "%s %s\n", yellow("!"), written.DescribeMissing(listing.MissingWritten))
	}
	if len(listing.RequiredWrittenMissing) > 0 {
		fmt.Fprintf(writer, "%s required output missing: %s\n", yellow("!"), strings.Join(listing.RequiredWrittenMissing, ", "))
	}
	if listing.Error != "" {
		fmt.Fprintf(writer, "%s %s\n", yellow("!"), listing.Error)
	}
}
