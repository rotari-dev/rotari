package joblist

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/textwidth"
)

const (
	// DefaultSince is the listing window when none is given.
	DefaultSince = 24 * time.Hour
	// DefaultSinceText is DefaultSince as users write it.
	DefaultSinceText = "1d"
)

// Interval is a span of finish times from Start up to, but not including,
// End. A zero End leaves the span open.
type Interval struct {
	Start time.Time
	End   time.Time
}

func (interval Interval) contains(value time.Time) bool {
	return !value.Before(interval.Start) && (interval.End.IsZero() || value.Before(interval.End))
}

// intervals is the set of spans a finished job must fall in to be listed.
type intervals []Interval

func (spans intervals) contains(value time.Time) bool {
	for _, span := range spans {
		if span.contains(value) {
			return true
		}
	}
	return false
}

// latestEnd is where the last span ends, or zero when a span is open.
func (spans intervals) latestEnd() time.Time {
	var latest time.Time
	for _, span := range spans {
		if span.End.IsZero() {
			return time.Time{}
		}
		if span.End.After(latest) {
			latest = span.End
		}
	}
	return latest
}

// earliest is the first moment any span covers; with no spans nothing
// finished is listed, so it is now.
func (spans intervals) earliest(now time.Time) time.Time {
	earliest := now
	for index, span := range spans {
		if index == 0 || span.Start.Before(earliest) {
			earliest = span.Start
		}
	}
	return earliest
}

// Row is one job in the listing: an unfinished attempt of an active or
// interrupted run, a job of such a run that has not started (with no
// AttemptID), or a job that finished inside the window.
type Row struct {
	State       string
	BaseDir     string
	Project     string
	RunID       string
	JobID       string
	AttemptID   string
	JobName     string
	Command     string
	FullCommand string
	// SubmittedAt is when the attempt was submitted, zero when that was not
	// recorded.
	SubmittedAt time.Time
	// StartedAt is SubmittedAt or, when that is unknown, the attempt's or the
	// run's recorded start. RunTime runs from the attempt's own start instead.
	StartedAt  time.Time
	FinishedAt time.Time
	// Hosts are the hosts of the attempt the row shows, or of the attempt
	// that produced a carried result.
	Hosts []string
	jobstatus.RunTime
	// Failure is why a failed row failed and how its job has gone since,
	// set by AnnotateFailures; nil for other rows and before it runs.
	Failure *Failure
	// labelSource locates the attempt whose label Label reads.
	labelSource labelSource
}

// labelSource is what Row.Label needs to find the attempt the row shows.
type labelSource struct {
	runsDir, jobDir string
	origin          *model.JobOrigin
	carried         bool
}

// Label reads the label of the attempt the row shows, or of the attempt
// that produced a carried result; see jobstatus.ShownLabel. It reads the
// label file only when called.
func (row Row) Label() (string, error) {
	source := row.labelSource
	if source.jobDir == "" {
		return "", nil
	}
	return jobstatus.ShownLabel(source.runsDir, source.jobDir, source.origin, source.carried)
}

// ParseSince parses a listing window: a Go duration such as "24h" or "90m",
// or a whole number of days such as "7d", which Go durations lack. Empty
// means DefaultSince.
func ParseSince(value string) (time.Duration, error) {
	if value == "" {
		return DefaultSince, nil
	}
	if days, ok := strings.CutSuffix(value, "d"); ok {
		count, err := strconv.Atoi(days)
		if err != nil || count < 0 {
			return 0, fmt.Errorf("invalid duration")
		}
		return time.Duration(count) * 24 * time.Hour, nil
	}
	window, err := time.ParseDuration(value)
	if err != nil || window < 0 {
		return 0, fmt.Errorf("invalid duration")
	}
	return window, nil
}

func sortTime(row Row) time.Time {
	if !row.FinishedAt.IsZero() {
		return row.FinishedAt
	}
	return row.StartedAt
}

// Sort orders rows by finish time, or start time for unfinished jobs,
// newest first. A row without either, such as a pending job, is listed right
// after the newest row of its run, so a run's jobs stay together.
func Sort(rows []Row) {
	runKey := func(row Row) string { return row.BaseDir + "\x00" + row.Project + "\x00" + row.RunID }
	newest := make(map[string]time.Time)
	for _, row := range rows {
		if at := sortTime(row); at.After(newest[runKey(row)]) {
			newest[runKey(row)] = at
		}
	}
	sort.SliceStable(rows, func(left, right int) bool {
		leftAt, rightAt := sortTime(rows[left]), sortTime(rows[right])
		leftOwn, rightOwn := !leftAt.IsZero(), !rightAt.IsZero()
		if !leftOwn {
			leftAt = newest[runKey(rows[left])]
		}
		if !rightOwn {
			rightAt = newest[runKey(rows[right])]
		}
		if !leftAt.Equal(rightAt) {
			return leftAt.After(rightAt)
		}
		return leftOwn && !rightOwn
	})
}

// Projects returns requested, or every project in baseDir sorted by name, or
// the default project when baseDir has none.
func Projects(baseDir, requested string) ([]string, error) {
	if requested != "" {
		if !state.IsValidPathElement(requested) {
			return nil, fmt.Errorf("invalid project name %q", requested)
		}
		return []string{requested}, nil
	}
	projects, err := state.ProjectNames(baseDir)
	if err != nil {
		return nil, err
	}
	if projects == nil {
		// A basedir in which nothing has run yet has only its default project.
		return []string{state.DefaultProjectName}, nil
	}
	return projects, nil
}

// Collect lists unfinished attempts and jobs of projects in baseDir that
// finished within window before now. Each job's status follows the
// internal/jobstatus fallback chain.
func Collect(store state.Store, baseDir string, projects []string, now time.Time, window time.Duration) ([]Row, []Problem, error) {
	return CollectFinishedIn(store, baseDir, projects, now, []Interval{{Start: now.Add(-window)}})
}

// CollectFinishedIn is Collect for jobs that finished inside any of spans
// rather than one window before now. Unfinished jobs are listed regardless.
// A run whose jobs, or some of them, cannot be read is returned as a problem
// and the rest is listed; one written by a newer rotari fails the listing.
func CollectFinishedIn(store state.Store, baseDir string, projects []string, now time.Time, spans []Interval) ([]Row, []Problem, error) {
	finished := intervals(spans)
	rows := make([]Row, 0)
	var problems []Problem
	for _, projectName := range projects {
		paths, err := state.ResolveProjectPaths(baseDir, projectName)
		if err != nil {
			return nil, nil, err
		}
		runEntries, err := os.ReadDir(paths.RunsDir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, nil, fmt.Errorf("failed to read runs for project %q: %w", projectName, err)
		}
		runs := make([]os.DirEntry, 0, len(runEntries))
		for _, entry := range runEntries {
			if entry.IsDir() && state.IsValidPathElement(entry.Name()) {
				runs = append(runs, entry)
			}
		}
		sort.SliceStable(runs, func(left, right int) bool { return runs[left].Name() > runs[right].Name() })
		inspection, err := project.Inspect(paths)
		if err != nil {
			return nil, nil, fmt.Errorf("inspect project %q: %w", projectName, err)
		}
		type runRows struct {
			rows    []Row
			include bool
			err     error
		}
		collected := make([]runRows, len(runs))
		state.ReadEach(len(runs), func(index int) {
			name := runs[index].Name()
			current, known := inspection.Run(name)
			rows, include, _, err := collectRun(store, paths, name, known && current.State == project.Running, now, finished)
			collected[index] = runRows{rows: rows, include: include, err: err}
		})
		// An older interrupted run can retain an unfinished attempt even
		// after recovery and a later completed run, so every run is read.
		for index, run := range collected {
			if errors.Is(run.err, state.ErrNewerStateVersion) {
				return nil, nil, run.err
			}
			if run.err != nil {
				problems = append(problems, Problem{BaseDir: baseDir, Project: projectName, RunID: runs[index].Name(), Err: run.err})
			}
			if run.include {
				rows = append(rows, run.rows...)
			}
		}
	}
	return rows, problems, nil
}

// collectRun lists one run's jobs, reporting whether to include them and
// whether the run finished before every span. An error beside rows names the
// jobs they leave out.
func collectRun(store state.Store, paths state.ProjectPaths, runID string, active bool, now time.Time, finished intervals) ([]Row, bool, bool, error) {
	runDir := filepath.Join(paths.RunsDir, runID)
	cutoff := finished.earliest(now)
	// startedAfterSpans is set for a finished run that started after every
	// span ended. A job it ran and recorded a result for finished later
	// still and is skipped unread; jobs carried from an earlier run keep
	// their origin's times, and jobs without a result may be unfinished,
	// so those are still read.
	startedAfterSpans := false
	if !active {
		// A run that finished before every span is decided from its
		// summary's head, before its other files are read.
		head, err := state.LoadRunSummaryHead(filepath.Join(runDir, "summary.json"))
		if errors.Is(err, state.ErrNewerStateVersion) {
			return nil, false, false, err
		}
		if finishedAt, parseErr := parseTimestamp(head.FinishedAt); err == nil && parseErr == nil {
			if finishedAt.Before(cutoff) {
				return nil, false, true, nil
			}
			end := finished.latestEnd()
			if startedAt, startErr := parseTimestamp(head.StartedAt); startErr == nil && !end.IsZero() && !startedAt.Before(end) {
				startedAfterSpans = true
			}
		}
	}
	run, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return nil, false, false, err
	}
	summary := run.Summary
	runQueue, err := run.Queue()
	if err != nil {
		return nil, false, false, fmt.Errorf("read its job list: %w", err)
	}
	resultByID := jobstatus.RecordedResults(run)
	rows := make([]Row, 0)
	var jobErrs []error
	for _, job := range model.QueueToJobs(runQueue.Commands) {
		origin := runQueue.OriginOf(job.ID)
		summaryResult, hasSummary := resultByID[job.ID]
		if startedAfterSpans && origin == nil && hasSummary {
			continue
		}
		latestAttemptID, jobDir, err := state.LatestAttempt(runDir, job.ID)
		if err != nil {
			jobErrs = append(jobErrs, fmt.Errorf("job %q: %w", job.ID, err))
			continue
		}
		resolved := jobstatus.ReadJob(store, jobDir, summaryResult, hasSummary)
		statusOK := resolved.Finished()
		displayStatus := resolved.DisplayStatus(model.JobSpec{ID: job.ID, Command: job.Command})
		carried := runlineage.IsCarried(origin, latestAttemptID, resolved.Blocked(), hasSummary)
		jobState := jobstatus.DisplayLabel(displayStatus, resolved.Accepted(), carried)
		pending := displayStatus == jobstatus.StatusPending
		submittedText, finishedText := jobstatus.Timestamps(runDir, jobDir, origin, carried)
		submittedAt, err := parseTimestamp(submittedText)
		if err != nil {
			submittedAt = time.Time{}
		}
		startedAt := submittedAt
		if err != nil && resolved.Attempt.HasWrapper && resolved.Attempt.Wrapper.StartedAt != "" {
			startedAt, err = parseTimestamp(resolved.Attempt.Wrapper.StartedAt)
		}
		if err != nil && summary.StartedAt != "" && !pending {
			startedAt, err = parseTimestamp(summary.StartedAt)
		}
		if err != nil && statusOK {
			continue
		}
		finishedAt, finishedErr := parseTimestamp(finishedText)
		if finishedErr != nil && summary.FinishedAt != "" && statusOK {
			finishedAt, finishedErr = parseTimestamp(summary.FinishedAt)
		}
		if !statusOK {
			finishedAt = time.Time{}
		}
		if statusOK {
			if finishedErr == nil {
				if !finished.contains(finishedAt) {
					continue
				}
			} else if !finished.contains(startedAt) {
				continue
			}
		}
		attemptID := jobstatus.AttemptID(latestAttemptID, summaryResult, hasSummary)
		if attemptID == "" && !pending {
			continue
		}
		jobName := state.ReadJobName(jobDir)
		if jobName == "" {
			jobName = job.Name
		}
		if jobName == "" {
			jobName = "-"
		}
		fullCommand := strings.Join(job.Command, " ")
		command := ShortenText(fullCommand, 40)
		finished := finishedAt
		if finishedErr != nil {
			finished = time.Time{}
		}
		// The SUBMITTED column gives the submission; the run time starts
		// when the job did.
		runStart := startedAt
		if recorded, err := parseTimestamp(jobstatus.StartedAt(runDir, resolved.Attempt, origin, carried)); err == nil {
			runStart = recorded
		}
		runTime := jobstatus.MeasureRunTime(runDir, jobDir, runStart, finished, statusOK, now)
		rows = append(rows, Row{State: jobState, BaseDir: paths.BaseDir, Project: paths.ProjectName, RunID: runID, JobID: job.ID, AttemptID: attemptID, JobName: jobName, Command: command, FullCommand: fullCommand, SubmittedAt: submittedAt, StartedAt: startedAt, FinishedAt: finishedAt, Hosts: resolved.Hosts(), RunTime: runTime,
			labelSource: labelSource{runsDir: paths.RunsDir, jobDir: jobDir, origin: origin, carried: carried}})
	}
	return rows, true, false, errors.Join(jobErrs...)
}

// ShortenText cuts value to at most maxLength terminal columns, between
// characters, ending with "..." when maxLength leaves room for it.
func ShortenText(value string, maxLength int) string {
	if textwidth.Width(value) <= maxLength {
		return value
	}
	if maxLength <= 3 {
		return textwidth.Prefix(value, maxLength)
	}
	return textwidth.Prefix(value, maxLength-3) + "..."
}

func parseTimestamp(value string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
}

// FormatTimestamp formats a listing time in time.Local with the zone name,
// matching the other web pages.
func FormatTimestamp(value time.Time) string {
	return value.In(time.Local).Format("2006-01-02 15:04:05 MST")
}

// FormatLocalTimestamp is FormatTimestamp without the time zone.
func FormatLocalTimestamp(value time.Time) string {
	return value.In(time.Local).Format("2006-01-02 15:04:05")
}

// FormatRunTime formats a job's elapsed time and, while it runs, how long
// ago it last wrote output: "12m 03s, quiet 11m 58s", or "12m 03s, no
// output" when it has written none.
func FormatRunTime(runTime jobstatus.RunTime) string {
	elapsed := FormatElapsed(runTime.Elapsed)
	if !runTime.Running {
		return elapsed
	}
	if runTime.Quiet < 0 {
		return elapsed + ", no output"
	}
	return elapsed + ", quiet " + FormatElapsed(runTime.Quiet)
}

// FormatElapsed formats a duration as "42s", "3m 05s", or "2h 07m", and a
// negative one as "-".
func FormatElapsed(value time.Duration) string {
	if value < 0 {
		return "-"
	}
	seconds := int64(value / time.Second)
	if seconds < 60 {
		return strconv.FormatInt(seconds, 10) + "s"
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%dm %02ds", minutes, seconds%60)
	}
	hours := minutes / 60
	return fmt.Sprintf("%dh %02dm", hours, minutes%60)
}
