package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/jobscript"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/state"
)

const DefaultSince = 30 * 24 * time.Hour
const DefaultSinceText = "30d"

// Window is the period whose started attempts usage counts: those started at
// or after Now minus Since. Text is Since as given, such as 30d.
type Window struct {
	Since time.Duration
	Text  string
	Now   time.Time
	RunID string
	// WholeRun includes every attempt of RunID regardless of its start time.
	WholeRun bool
}

// Options choose how a report groups and filters a window's attempts.
type Options struct {
	By          []string
	SuccessOnly bool
	// Estimate adds each script's duration estimate and requires By to be
	// exactly script.
	Estimate bool
	// Attempts lists each group's attempts in its attempt_list.
	Attempts bool
}

type Scope struct {
	BaseDir  string
	Projects []string
}

// Group sums the attempts that share By's values. Resource hours count only
// attempts with a recorded count; their pointers are nil when none has one.
type Group struct {
	By                    map[string]string `json:"by,omitempty"`
	Projects              int               `json:"projects"`
	Runs                  int               `json:"runs"`
	Jobs                  int               `json:"jobs"`
	Attempts              int               `json:"attempts"`
	Failed                int               `json:"failed"`
	WallSeconds           float64           `json:"wall_seconds"`
	SucceededWallSeconds  float64           `json:"succeeded_wall_seconds"`
	FailedWallSeconds     float64           `json:"failed_wall_seconds"`
	OtherWallSeconds      float64           `json:"other_wall_seconds"`
	CPUHours              *float64          `json:"cpu_hours"`
	SucceededCPUHours     float64           `json:"succeeded_cpu_hours"`
	FailedCPUHours        float64           `json:"failed_cpu_hours"`
	OtherCPUHours         float64           `json:"other_cpu_hours"`
	CPUUnknownJobs        int               `json:"cpu_unknown_jobs"`
	CPUUnknownWallSeconds float64           `json:"cpu_unknown_wall_seconds"`
	GPUHours              *float64          `json:"gpu_hours"`
	SucceededGPUHours     float64           `json:"succeeded_gpu_hours"`
	FailedGPUHours        float64           `json:"failed_gpu_hours"`
	OtherGPUHours         float64           `json:"other_gpu_hours"`
	GPUUnknownJobs        int               `json:"gpu_unknown_jobs"`
	GPUUnknownWallSeconds float64           `json:"gpu_unknown_wall_seconds"`
	Running               bool              `json:"running"`
	// Unmeasured counts the attempts in Attempts whose records cannot be
	// measured; their time is in no total.
	Unmeasured int `json:"unmeasured"`
	// EstimatedEnds counts the measured attempts without an end of their
	// own, measured up to the end of their run.
	EstimatedEnds int               `json:"estimated_ends"`
	Estimate      *DurationEstimate `json:"estimate,omitempty"`
	AttemptList   []Attempt         `json:"attempt_list,omitempty"`
}

// Attempt is one started attempt a group counts. A running attempt has no
// FinishedAt and its wall time is measured up to the report's ComputedAt.
// One without an end of its own is measured up to its run's end, which
// FinishedAt then gives, with EndEstimated. Unmeasured is why an attempt
// whose records cannot be measured has no wall time or resource-hours.
type Attempt struct {
	BaseDir     string   `json:"basedir"`
	Project     string   `json:"project"`
	RunID       string   `json:"run_id"`
	RunName     string   `json:"run_name,omitempty"`
	JobID       string   `json:"job_id"`
	JobName     string   `json:"job_name,omitempty"`
	AttemptID   string   `json:"attempt_id"`
	StartedAt   string   `json:"started_at"`
	FinishedAt  string   `json:"finished_at,omitempty"`
	WallSeconds float64  `json:"wall_seconds"`
	CPUs        *int     `json:"cpus"`
	CPUsSource  string   `json:"cpus_source,omitempty"`
	CPUHours    *float64 `json:"cpu_hours"`
	GPUs        *int     `json:"gpus"`
	GPUsSource  string   `json:"gpus_source,omitempty"`
	GPUHours    *float64 `json:"gpu_hours"`
	Outcome     string   `json:"outcome"`
	// EndEstimated and Unmeasured are as jobstatus.AttemptUsage gives them.
	EndEstimated bool   `json:"end_estimated,omitempty"`
	Unmeasured   string `json:"unmeasured,omitempty"`
}

// Report is a usage report. TagKeys are the tag keys of the jobs whose
// attempts it counts, which --by accepts besides the built-in keys.
type Report struct {
	By         []string `json:"by"`
	Since      string   `json:"since"`
	RunID      string   `json:"run_id,omitempty"`
	ComputedAt string   `json:"computed_at"`
	TagKeys    []string `json:"tag_keys"`
	Warnings   []string `json:"warnings,omitempty"`
	Estimate   bool     `json:"estimate,omitempty"`
	Groups     []Group  `json:"groups"`
	Total      Group    `json:"total"`
	// UnmeasuredAttempts lists the counted attempts whose records cannot be
	// measured, each with the reason.
	UnmeasuredAttempts []Attempt `json:"unmeasured_attempts,omitempty"`
	// UnreadableRuns lists the runs that could not be read, each with the
	// reason; none of their attempts is counted, nor in an estimate.
	UnreadableRuns []UnreadableRun `json:"unreadable_runs,omitempty"`
}

// UnreadableRun is a run usage could not read, such as one whose commands
// or summary do not parse. Error is why.
type UnreadableRun struct {
	BaseDir string `json:"basedir"`
	Project string `json:"project"`
	RunID   string `json:"run_id"`
	Error   string `json:"error"`
}

func newUnreadableRun(run runRef, err error) UnreadableRun {
	return UnreadableRun{BaseDir: run.baseDir, Project: run.project, RunID: run.id, Error: err.Error()}
}

// ProjectNotFoundError is a project filter that names no project in the
// listed state directories.
type ProjectNotFoundError struct {
	Project string
}

func (err *ProjectNotFoundError) Error() string {
	return fmt.Sprintf("project %q does not exist in the listed state directories", err.Project)
}

type RunNotFoundError struct {
	RunID string
}

func (err *RunNotFoundError) Error() string {
	return fmt.Sprintf("run %q does not exist in the selected project", err.RunID)
}

// Scan holds every started attempt of a window, read once, so that reports
// with different groupings and filters can be made from it. It is not
// changed after ScanAttempts returns and may be shared.
type Scan struct {
	window     Window
	attempts   []scannedAttempt
	unreadable []UnreadableRun
}

type scannedAttempt struct {
	Attempt
	job     model.JobSpec
	started time.Time
	elapsed time.Duration
}

func (attempt scannedAttempt) measured() bool {
	return attempt.Unmeasured == ""
}

type aggregate struct {
	values            map[string]string
	projects          map[[2]string]bool
	runs              map[[3]string]bool
	jobs              map[jobIdentity]*jobAggregate
	attempts          int
	failed            int
	wall              time.Duration
	wallOutcome       [3]time.Duration
	cpuSeconds        float64
	cpuOutcomeSeconds [3]float64
	hasCPUCount       bool
	unknownCPUWall    time.Duration
	gpuSeconds        float64
	outcomeSeconds    [3]float64
	hasGPUCount       bool
	unknownGPUWall    time.Duration
	running           bool
	unmeasured        int
	estimatedEnds     int
	list              []scannedAttempt
}

type jobIdentity struct {
	baseDir, project, runID, jobID string
}

type jobAggregate struct {
	hasUnknownCPU bool
	hasUnknownGPU bool
}

type runRef struct {
	baseDir, project, id, dir string
}

func ValidateBy(keys []string) error {
	if len(keys) == 0 {
		return fmt.Errorf("at least one --by key is required")
	}
	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		if !validBy(key) {
			return fmt.Errorf("invalid --by key %q: use a tag key, project, script, stage, job-name, run-id, or job-id", key)
		}
		if seen[key] {
			return fmt.Errorf("--by key %q is given more than once", key)
		}
		seen[key] = true
	}
	return nil
}

// Validate checks options before any attempt is read.
func (options Options) Validate() error {
	if err := ValidateBy(options.By); err != nil {
		return err
	}
	if options.Estimate && (len(options.By) != 1 || options.By[0] != "script") {
		return fmt.Errorf("duration estimates require exactly one --by script")
	}
	return nil
}

func validBy(key string) bool {
	return isBuiltInBy(key) || model.ValidTagKey(key)
}

// BuiltInByKeys lists the --by keys that name a recorded field rather than a
// job tag.
func BuiltInByKeys() []string {
	return []string{"project", "script", "stage", "job-name", "run-id", "job-id"}
}

// Scopes lists the projects usage reads in baseDirs: every project, or only
// project when it is set. A state directory that no longer exists is left
// out; a project in none of them is a *ProjectNotFoundError.
func Scopes(baseDirs []string, project string) ([]Scope, error) {
	if project != "" {
		found := false
		for _, baseDir := range baseDirs {
			found = found || resolve.ProjectExists(baseDir, project)
		}
		if !found {
			return nil, &ProjectNotFoundError{Project: project}
		}
	}
	scopes := make([]Scope, 0, len(baseDirs))
	for _, baseDir := range baseDirs {
		projects, err := joblist.Projects(baseDir, project)
		if errors.Is(err, state.ErrBaseDirMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		scopes = append(scopes, Scope{BaseDir: baseDir, Projects: projects})
	}
	return scopes, nil
}

// Collect reads the attempts of window in scopes and reports them as options
// choose.
func Collect(store state.Store, scopes []Scope, window Window, options Options) (Report, error) {
	if err := options.Validate(); err != nil {
		return Report{}, err
	}
	scan, err := ScanAttempts(store, scopes, window)
	if err != nil {
		return Report{}, err
	}
	var history *History
	if options.Estimate {
		history, err = LoadHistory(store, scopes)
		if err != nil {
			return Report{}, err
		}
	}
	return scan.Report(options, history)
}

// ScanAttempts reads every attempt in scopes started within window. A run
// that finished before the window starts is not opened. Running attempts are
// measured up to window.Now, which is the current time when it is zero.
func ScanAttempts(store state.Store, scopes []Scope, window Window) (*Scan, error) {
	if window.Since < 0 {
		return nil, fmt.Errorf("since duration must not be negative")
	}
	if window.RunID != "" && !state.IsValidPathElement(window.RunID) {
		return nil, fmt.Errorf("invalid run ID %q", window.RunID)
	}
	if window.Now.IsZero() {
		window.Now = time.Now()
	}
	if window.Text == "" {
		if window.WholeRun {
			window.Text = "whole run"
		} else {
			window.Text = DefaultSinceText
		}
	}
	cutoff := window.Now.Add(-window.Since)
	scan := &Scan{window: window}
	foundRun := window.RunID == ""
	err := eachRun(scopes, func(run runRef) error {
		if window.RunID != "" && run.id != window.RunID {
			return nil
		}
		foundRun = true
		attempts, err := scanRun(store, run, window, cutoff)
		if err != nil {
			// A report of the whole window leaves an unreadable run out and
			// names it; a report of that one run has nothing else to show.
			if window.RunID != "" {
				return err
			}
			scan.unreadable = append(scan.unreadable, newUnreadableRun(run, err))
			return nil
		}
		scan.attempts = append(scan.attempts, attempts...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !foundRun {
		return nil, &RunNotFoundError{RunID: window.RunID}
	}
	return scan, nil
}

// scanRun reads the attempts of run started within window, or an error when
// any part of the run cannot be read.
func scanRun(store state.Store, run runRef, window Window, cutoff time.Time) ([]scannedAttempt, error) {
	var attempts []scannedAttempt
	head, err := state.LoadRunSummaryHead(filepath.Join(run.dir, "summary.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read summary for run %q in project %q: %w", run.id, run.project, err)
	}
	if err == nil && head.FinishedAt != "" {
		finishedAt, parseErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(head.FinishedAt))
		if parseErr != nil {
			return nil, fmt.Errorf("invalid finish time for run %q in project %q: %w", run.id, run.project, parseErr)
		}
		if !window.WholeRun && finishedAt.Before(cutoff) {
			return nil, nil
		}
	}
	queue, ok, err := loadRunQueue(run)
	if err != nil || !ok {
		return nil, err
	}
	jobNames := make(map[string]string)
	measure := jobstatus.NewRunUsage(store, run.dir, window.Now)
	err = eachAttempt(run, model.QueueToJobs(queue.Commands), func(job model.JobSpec, attemptID, attemptDir string) error {
		measured, include := readAttempt(measure, attemptDir, job, cutoff, window.WholeRun)
		if !include {
			return nil
		}
		name, ok := jobNames[job.ID]
		if !ok {
			name = job.Name
			if name == "" {
				name = state.ReadJobName(filepath.Dir(filepath.Dir(attemptDir)))
			}
			jobNames[job.ID] = name
		}
		measured.Attempt.BaseDir, measured.Project, measured.RunID, measured.RunName = run.baseDir, run.project, run.id, head.RunName
		measured.JobID, measured.JobName, measured.AttemptID = job.ID, name, attemptID
		measured.job = job
		attempts = append(attempts, measured)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return attempts, nil
}

// ComputedAt is the time the scan measured running attempts up to.
func (scan *Scan) ComputedAt() time.Time {
	return scan.window.Now
}

// Report groups the scan's attempts as options choose. history supplies the
// script estimates options.Estimate asks for.
func (scan *Scan) Report(options Options, history *History) (Report, error) {
	if err := options.Validate(); err != nil {
		return Report{}, err
	}
	if options.Estimate && history == nil {
		return Report{}, fmt.Errorf("duration estimates need the successful attempt history")
	}
	groups := make(map[string]*aggregate)
	total := newAggregate(nil)
	tagKeys := make(map[string]bool)
	warningSet := make(map[string]bool)
	var unmeasured []Attempt
	for _, attempt := range scan.attempts {
		if options.SuccessOnly && attempt.Outcome != OutcomeSuccess {
			continue
		}
		for key := range attempt.job.Tags {
			// A built-in key takes precedence, so a same-named tag cannot be
			// grouped by.
			if isBuiltInBy(key) {
				warningSet[fmt.Sprintf("tag key %q is shadowed by the built-in --by key", key)] = true
			} else {
				tagKeys[key] = true
			}
		}
		if !attempt.measured() {
			unmeasured = append(unmeasured, attempt.Attempt)
		}
		values := make(map[string]string, len(options.By))
		for _, key := range options.By {
			values[key] = byValue(key, attempt)
		}
		groupKey, err := encodeGroupKey(options.By, values)
		if err != nil {
			return Report{}, err
		}
		group := groups[groupKey]
		if group == nil {
			group = newAggregate(values)
			groups[groupKey] = group
		}
		group.add(attempt, options.Attempts)
		total.add(attempt, false)
	}

	var scriptEstimates map[string]DurationEstimate
	if options.Estimate {
		scriptEstimates = history.EstimateScripts()
		for script := range scriptEstimates {
			values := map[string]string{"script": script}
			groupKey, err := encodeGroupKey(options.By, values)
			if err != nil {
				return Report{}, err
			}
			if groups[groupKey] == nil {
				groups[groupKey] = newAggregate(values)
			}
		}
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	report := Report{
		By: append([]string(nil), options.By...), Since: scan.window.Text,
		RunID: scan.window.RunID, ComputedAt: scan.window.Now.UTC().Format(time.RFC3339), TagKeys: make([]string, 0, len(tagKeys)),
		Estimate: options.Estimate, Groups: make([]Group, 0, len(keys)),
	}
	for _, key := range options.By {
		if !isBuiltInBy(key) && !tagKeys[key] {
			warningSet[fmt.Sprintf("--by key %q is not present on any counted job; it was read as a tag key (built-in keys: %s)", key, strings.Join(BuiltInByKeys(), ", "))] = true
		}
	}
	for warning := range warningSet {
		report.Warnings = append(report.Warnings, warning)
	}
	sort.Strings(report.Warnings)
	if len(unmeasured) > 0 {
		report.UnmeasuredAttempts = unmeasured
		report.Warnings = append(report.Warnings, unmeasuredWarning(unmeasured))
	}
	unreadable := append([]UnreadableRun(nil), scan.unreadable...)
	if history != nil {
		unreadable = mergeUnreadableRuns(unreadable, history.unreadable)
	}
	if len(unreadable) > 0 {
		report.UnreadableRuns = unreadable
		report.Warnings = append(report.Warnings, UnreadableWarning(unreadable))
	}
	for key := range tagKeys {
		report.TagKeys = append(report.TagKeys, key)
	}
	sort.Strings(report.TagKeys)
	for _, key := range keys {
		group := groups[key].result()
		if estimate, ok := scriptEstimates[group.By["script"]]; ok {
			copy := estimate
			group.Estimate = &copy
		}
		report.Groups = append(report.Groups, group)
	}
	report.Total = total.result()
	return report, nil
}

// mergeUnreadableRuns adds to runs those of more it does not name yet, so a
// run neither the scan nor the history could read is named once.
func mergeUnreadableRuns(runs, more []UnreadableRun) []UnreadableRun {
	seen := make(map[[3]string]bool, len(runs))
	for _, run := range runs {
		seen[[3]string{run.BaseDir, run.Project, run.RunID}] = true
	}
	for _, run := range more {
		key := [3]string{run.BaseDir, run.Project, run.RunID}
		if !seen[key] {
			seen[key] = true
			runs = append(runs, run)
		}
	}
	return runs
}

// UnreadableWarning names the first unreadable runs, with their state
// directories and reasons, and counts the rest.
func UnreadableWarning(runs []UnreadableRun) string {
	reasons := make([]string, 0, maxUnmeasuredInWarning)
	for index, run := range runs {
		if index == maxUnmeasuredInWarning {
			reasons = append(reasons, fmt.Sprintf("and %d more", len(runs)-index))
			break
		}
		reasons = append(reasons, fmt.Sprintf("run %s of project %s in state directory %s: %s", run.RunID, run.Project, run.BaseDir, run.Error))
	}
	noun := "run"
	if len(runs) != 1 {
		noun = "runs"
	}
	return fmt.Sprintf("%d %s could not be read and %s left out: %s", len(runs), noun, map[bool]string{true: "is", false: "are"}[len(runs) == 1], strings.Join(reasons, "; "))
}

// maxUnmeasuredInWarning bounds how many unmeasured attempts the warning
// names; unmeasured_attempts lists them all.
const maxUnmeasuredInWarning = 3

// unmeasuredWarning names the unmeasured attempts and why, the first few in
// full.
func unmeasuredWarning(attempts []Attempt) string {
	noun := "attempt"
	if len(attempts) != 1 {
		noun = "attempts"
	}
	reasons := make([]string, 0, maxUnmeasuredInWarning)
	for index, attempt := range attempts {
		if index == maxUnmeasuredInWarning {
			reasons = append(reasons, fmt.Sprintf("and %d more", len(attempts)-index))
			break
		}
		reasons = append(reasons, fmt.Sprintf("attempt %s of job %s in run %s of project %s: %s", attempt.AttemptID, attempt.JobID, attempt.RunID, attempt.Project, attempt.Unmeasured))
	}
	return fmt.Sprintf("%d started %s could not be measured and %s counted without wall time or resource-hours: %s",
		len(attempts), noun, map[bool]string{true: "is", false: "are"}[len(attempts) == 1], strings.Join(reasons, "; "))
}

func encodeGroupKey(by []string, values map[string]string) (string, error) {
	encoded, err := json.Marshal(valuesInOrder(by, values))
	if err != nil {
		return "", fmt.Errorf("encode usage group: %w", err)
	}
	return string(encoded), nil
}

// eachRun calls visit for each run directory of scopes' projects. A state
// directory that no longer exists and a project with no runs are skipped.
func eachRun(scopes []Scope, visit func(run runRef) error) error {
	for _, scope := range scopes {
		for _, projectName := range scope.Projects {
			paths, err := state.ResolveProjectPaths(scope.BaseDir, projectName)
			if err != nil {
				if errors.Is(err, state.ErrBaseDirMissing) {
					continue
				}
				return fmt.Errorf("resolve project %q in state directory %q: %w", projectName, scope.BaseDir, err)
			}
			runEntries, err := os.ReadDir(paths.RunsDir)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return fmt.Errorf("read runs for project %q: %w", projectName, err)
			}
			for _, runEntry := range runEntries {
				if !runEntry.IsDir() || !state.IsValidPathElement(runEntry.Name()) {
					continue
				}
				run := runRef{baseDir: paths.BaseDir, project: projectName, id: runEntry.Name(), dir: filepath.Join(paths.RunsDir, runEntry.Name())}
				if err := visit(run); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// EachRunAttempt calls visit for each recorded attempt of the run in runDir,
// in each job's attempt order, as usage reads them. A run without commands
// has none.
func EachRunAttempt(baseDir, project, runID, runDir string, visit func(job model.JobSpec, attemptID, attemptDir string) error) error {
	run := runRef{baseDir: baseDir, project: project, id: runID, dir: runDir}
	queue, ok, err := loadRunQueue(run)
	if err != nil || !ok {
		return err
	}
	return eachAttempt(run, model.QueueToJobs(queue.Commands), visit)
}

// loadRunQueue reads a run's commands; a run without them reports false.
func loadRunQueue(run runRef) (model.Queue, bool, error) {
	snapshot, err := state.LoadRunSnapshot(run.dir)
	if err != nil {
		return model.Queue{}, false, fmt.Errorf("read run %q in project %q: %w", run.id, run.project, err)
	}
	queue, err := snapshot.Queue()
	if errors.Is(err, os.ErrNotExist) {
		return model.Queue{}, false, nil
	}
	if err != nil {
		return model.Queue{}, false, fmt.Errorf("read commands for run %q in project %q: %w", run.id, run.project, err)
	}
	return queue, true, nil
}

// eachAttempt calls visit for each recorded attempt of jobs in run. A carried
// result has no attempt directory in run, so it is not visited.
func eachAttempt(run runRef, jobs []model.JobSpec, visit func(job model.JobSpec, attemptID, attemptDir string) error) error {
	for _, job := range jobs {
		attemptIDs, err := state.ListAttemptIDsChecked(run.dir, job.ID)
		if err != nil {
			return fmt.Errorf("list attempts for job %q in run %q: %w", job.ID, run.id, err)
		}
		for _, attemptID := range attemptIDs {
			attemptDir, err := state.SpecificAttemptJobDir(run.dir, job.ID, attemptID)
			if err != nil {
				return fmt.Errorf("locate attempt %q for job %q in run %q: %w", attemptID, job.ID, run.id, err)
			}
			if err := visit(job, attemptID, attemptDir); err != nil {
				return fmt.Errorf("read attempt %q for job %q in run %q: %w", attemptID, job.ID, run.id, err)
			}
		}
	}
	return nil
}

// readAttempt measures an attempt that started at or after cutoff; an
// attempt that has not started or started earlier is not included. An
// attempt whose records cannot be measured is included, with the reason,
// unless a start it records is before cutoff.
func readAttempt(measure *jobstatus.RunUsage, attemptDir string, job model.JobSpec, cutoff time.Time, wholeRun bool) (scannedAttempt, bool) {
	usage := measure.Measure(attemptDir, job)
	if !usage.Started {
		return scannedAttempt{}, false
	}
	attempt := scannedAttempt{Attempt: Attempt{StartedAt: usage.StartedText, Outcome: usage.Outcome, Unmeasured: usage.Unmeasured}}
	measurement := usage.Measurement
	if measurement == nil {
		if started, err := time.Parse(time.RFC3339Nano, usage.StartedText); err == nil {
			attempt.started = started
			if !wholeRun && started.Before(cutoff) {
				return scannedAttempt{}, false
			}
		}
		return attempt, true
	}
	if !wholeRun && measurement.StartedAt.Before(cutoff) {
		return scannedAttempt{}, false
	}
	attempt.started = measurement.StartedAt
	attempt.elapsed = time.Duration(measurement.WallSeconds * float64(time.Second))
	attempt.FinishedAt, attempt.EndEstimated = measurement.FinishedAt, measurement.EndEstimated
	attempt.WallSeconds = measurement.WallSeconds
	attempt.CPUs, attempt.CPUsSource, attempt.CPUHours = measurement.CPUs, measurement.CPUsSource, measurement.CPUHours
	attempt.GPUs, attempt.GPUsSource, attempt.GPUHours = measurement.GPUs, measurement.GPUsSource, measurement.GPUHours
	return attempt, true
}

func byValue(key string, attempt scannedAttempt) string {
	var value string
	switch key {
	case "project":
		value = attempt.Project
	case "script":
		value = jobscript.CommandScript(attempt.job.Command)
	case "stage":
		value = attempt.job.Stage
	case "job-name":
		value = attempt.JobName
	case "run-id":
		value = attempt.RunID
	case "job-id":
		value = attempt.JobID
	default:
		value = attempt.job.Tags[key]
	}

	if value == "" {
		return "(none)"
	}
	return value
}

func isBuiltInBy(key string) bool {
	return slices.Contains(BuiltInByKeys(), key)
}

func valuesInOrder(keys []string, values map[string]string) []string {
	ordered := make([]string, len(keys))
	for index, key := range keys {
		ordered[index] = values[key]
	}
	return ordered
}

func newAggregate(values map[string]string) *aggregate {
	return &aggregate{
		values: values, projects: make(map[[2]string]bool), runs: make(map[[3]string]bool),
		jobs: make(map[jobIdentity]*jobAggregate),
	}
}

func (group *aggregate) add(attempt scannedAttempt, list bool) {
	identity := jobIdentity{baseDir: attempt.BaseDir, project: attempt.Project, runID: attempt.RunID, jobID: attempt.JobID}
	job := group.jobs[identity]
	if job == nil {
		job = &jobAggregate{}
		group.jobs[identity] = job
	}
	group.projects[[2]string{attempt.BaseDir, attempt.Project}] = true
	group.runs[[3]string{attempt.BaseDir, attempt.Project, attempt.RunID}] = true
	group.attempts++
	group.running = group.running || attempt.Outcome == OutcomeRunning
	if attempt.Outcome == OutcomeFailed {
		group.failed++
	}
	if list {
		group.list = append(group.list, attempt)
	}
	if !attempt.measured() {
		group.unmeasured++
		return
	}
	if attempt.EndEstimated {
		group.estimatedEnds++
	}
	group.wall += attempt.elapsed
	switch attempt.Outcome {
	case OutcomeSuccess:
		group.wallOutcome[0] += attempt.elapsed
	case OutcomeFailed:
		group.wallOutcome[1] += attempt.elapsed
	default:
		group.wallOutcome[2] += attempt.elapsed
	}
	if attempt.GPUs == nil {
		job.hasUnknownGPU = true
		group.unknownGPUWall += attempt.elapsed
	} else {
		seconds := attempt.elapsed.Seconds() * float64(*attempt.GPUs)
		group.hasGPUCount = true
		group.gpuSeconds += seconds
		switch attempt.Outcome {
		case OutcomeSuccess:
			group.outcomeSeconds[0] += seconds
		case OutcomeFailed:
			group.outcomeSeconds[1] += seconds
		default:
			group.outcomeSeconds[2] += seconds
		}
	}
	if attempt.CPUs == nil {
		job.hasUnknownCPU = true
		group.unknownCPUWall += attempt.elapsed
	} else {
		seconds := attempt.elapsed.Seconds() * float64(*attempt.CPUs)
		group.hasCPUCount = true
		group.cpuSeconds += seconds
		switch attempt.Outcome {
		case OutcomeSuccess:
			group.cpuOutcomeSeconds[0] += seconds
		case OutcomeFailed:
			group.cpuOutcomeSeconds[1] += seconds
		default:
			group.cpuOutcomeSeconds[2] += seconds
		}
	}
}

func (group *aggregate) result() Group {
	unknown := 0
	cpuUnknown := 0
	for _, job := range group.jobs {
		if job.hasUnknownGPU {
			unknown++
		}
		if job.hasUnknownCPU {
			cpuUnknown++
		}
	}
	result := Group{
		By: group.values, Projects: len(group.projects), Runs: len(group.runs), Jobs: len(group.jobs),
		Attempts: group.attempts, Failed: group.failed, WallSeconds: group.wall.Seconds(),
		SucceededWallSeconds: group.wallOutcome[0].Seconds(), FailedWallSeconds: group.wallOutcome[1].Seconds(),
		OtherWallSeconds:  group.wallOutcome[2].Seconds(),
		SucceededCPUHours: group.cpuOutcomeSeconds[0] / 3600, FailedCPUHours: group.cpuOutcomeSeconds[1] / 3600,
		OtherCPUHours: group.cpuOutcomeSeconds[2] / 3600, CPUUnknownJobs: cpuUnknown,
		CPUUnknownWallSeconds: group.unknownCPUWall.Seconds(),
		SucceededGPUHours:     group.outcomeSeconds[0] / 3600, FailedGPUHours: group.outcomeSeconds[1] / 3600,
		OtherGPUHours: group.outcomeSeconds[2] / 3600, GPUUnknownJobs: unknown,
		GPUUnknownWallSeconds: group.unknownGPUWall.Seconds(), Running: group.running,
		Unmeasured: group.unmeasured, EstimatedEnds: group.estimatedEnds,
	}
	if group.hasCPUCount {
		hours := group.cpuSeconds / 3600
		result.CPUHours = &hours
	}
	if group.hasGPUCount {
		hours := group.gpuSeconds / 3600
		result.GPUHours = &hours
	}
	if len(group.list) > 0 {
		list := append([]scannedAttempt(nil), group.list...)
		sort.SliceStable(list, func(i, j int) bool { return list[i].started.Before(list[j].started) })
		result.AttemptList = make([]Attempt, len(list))
		for index, attempt := range list {
			result.AttemptList[index] = attempt.Attempt
		}
	}
	return result
}
