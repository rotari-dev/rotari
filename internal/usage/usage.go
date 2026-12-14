package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/jobscript"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

const DefaultSince = 30 * 24 * time.Hour
const DefaultSinceText = "30d"

type Options struct {
	By          []string
	Since       time.Duration
	SinceText   string
	SuccessOnly bool
	Estimate    bool
	Now         time.Time
}

type Scope struct {
	BaseDir  string
	Projects []string
}

type Group struct {
	By             map[string]string `json:"by,omitempty"`
	Jobs           int               `json:"jobs"`
	Attempts       int               `json:"attempts"`
	Failed         int               `json:"failed"`
	WallSeconds    float64           `json:"wall_seconds"`
	GPUHours       *float64          `json:"gpu_hours"`
	GPUUnknownJobs int               `json:"gpu_unknown_jobs"`
	Running        bool              `json:"running"`
	Estimate       *DurationEstimate `json:"estimate,omitempty"`
}

type Report struct {
	By       []string `json:"by"`
	Since    string   `json:"since"`
	Estimate bool     `json:"estimate,omitempty"`
	Groups   []Group  `json:"groups"`
	Total    Group    `json:"total"`
}

type aggregate struct {
	values         map[string]string
	jobs           map[jobIdentity]*jobAggregate
	attempts       int
	failed         int
	wall           time.Duration
	gpuSeconds     float64
	hasGPUCount    bool
	unknownGPUJobs int
	running        bool
}

type jobIdentity struct {
	baseDir, project, runID, jobID string
}

type jobAggregate struct {
	hasUnknownGPU bool
}

type attemptUsage struct {
	started time.Time
	elapsed time.Duration
	gpus    *int
	running bool
	success bool
	failed  bool
}

func ValidateBy(keys []string) error {
	if len(keys) == 0 {
		return fmt.Errorf("at least one --by key is required")
	}
	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		if !validBy(key) {
			return fmt.Errorf("invalid --by key %q: use a tag key, project, script, stage, or job-name", key)
		}
		if seen[key] {
			return fmt.Errorf("--by key %q is given more than once", key)
		}
		seen[key] = true
	}
	return nil
}

func validBy(key string) bool {
	switch key {
	case "project", "script", "stage", "job-name":
		return true
	default:
		return model.ValidTagKey(key)
	}
}

func Collect(store state.Store, scopes []Scope, options Options) (Report, error) {
	if err := ValidateBy(options.By); err != nil {
		return Report{}, err
	}
	if options.Estimate && (len(options.By) != 1 || options.By[0] != "script") {
		return Report{}, fmt.Errorf("duration estimates require exactly one --by script")
	}
	if options.Since < 0 {
		return Report{}, fmt.Errorf("since duration must not be negative")
	}
	now := options.Now
	if now.IsZero() {
		now = time.Now()
	}
	if options.SinceText == "" {
		options.SinceText = DefaultSinceText
	}
	cutoff := now.Add(-options.Since)
	groups := make(map[string]*aggregate)
	total := newAggregate(nil)
	for _, scope := range scopes {
		for _, projectName := range scope.Projects {
			paths, err := state.ResolveProjectPaths(scope.BaseDir, projectName)
			if err != nil {
				if errors.Is(err, state.ErrBaseDirMissing) {
					continue
				}
				return Report{}, fmt.Errorf("resolve project %q in state directory %q: %w", projectName, scope.BaseDir, err)
			}
			runEntries, err := os.ReadDir(paths.RunsDir)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return Report{}, fmt.Errorf("read runs for project %q: %w", projectName, err)
			}
			for _, runEntry := range runEntries {
				if !runEntry.IsDir() || !state.IsValidPathElement(runEntry.Name()) {
					continue
				}
				runDir := filepath.Join(paths.RunsDir, runEntry.Name())
				head, err := state.LoadRunSummaryHead(filepath.Join(runDir, "summary.json"))
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return Report{}, fmt.Errorf("read summary for run %q in project %q: %w", runEntry.Name(), projectName, err)
				}
				if err == nil && head.FinishedAt != "" {
					finishedAt, parseErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(head.FinishedAt))
					if parseErr != nil {
						return Report{}, fmt.Errorf("invalid finish time for run %q in project %q: %w", runEntry.Name(), projectName, parseErr)
					}
					if finishedAt.Before(cutoff) {
						continue
					}
				}
				if err := collectRun(store, paths.BaseDir, projectName, runEntry.Name(), runDir, now, cutoff, options, groups, total); err != nil {
					return Report{}, err
				}
			}
		}
	}

	var scriptEstimates map[string]DurationEstimate
	if options.Estimate {
		var estimateErr error
		scriptEstimates, estimateErr = EstimateScripts(store, scopes)
		if estimateErr != nil {
			return Report{}, estimateErr
		}
		for script := range scriptEstimates {
			values := map[string]string{"script": script}
			encoded, err := json.Marshal(valuesInOrder(options.By, values))
			if err != nil {
				return Report{}, fmt.Errorf("encode script estimate group: %w", err)
			}
			if groups[string(encoded)] == nil {
				groups[string(encoded)] = newAggregate(values)
			}
		}
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	report := Report{By: append([]string(nil), options.By...), Since: options.SinceText, Estimate: options.Estimate}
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

func collectRun(store state.Store, baseDir, projectName, runID, runDir string, now, cutoff time.Time, options Options, groups map[string]*aggregate, total *aggregate) error {
	snapshot, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return fmt.Errorf("read run %q in project %q: %w", runID, projectName, err)
	}
	queue, err := snapshot.Queue()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read commands for run %q in project %q: %w", runID, projectName, err)
	}
	for _, job := range model.QueueToJobs(queue.Commands) {
		attemptIDs, err := state.ListAttemptIDsChecked(runDir, job.ID)
		if err != nil {
			return fmt.Errorf("list attempts for job %q in run %q: %w", job.ID, runID, err)
		}
		for _, attemptID := range attemptIDs {
			attemptDir, err := state.SpecificAttemptJobDir(runDir, job.ID, attemptID)
			if err != nil {
				return fmt.Errorf("locate attempt %q for job %q in run %q: %w", attemptID, job.ID, runID, err)
			}
			record, include, err := readAttempt(store, attemptDir, job, now, cutoff, options.SuccessOnly)
			if err != nil {
				return fmt.Errorf("read attempt %q for job %q in run %q: %w", attemptID, job.ID, runID, err)
			}
			if !include {
				continue
			}
			identity := jobIdentity{baseDir: baseDir, project: projectName, runID: runID, jobID: job.ID}
			values := make(map[string]string, len(options.By))
			for _, key := range options.By {
				values[key] = byValue(key, projectName, job, attemptDir)
			}
			encoded, err := json.Marshal(valuesInOrder(options.By, values))
			if err != nil {
				return fmt.Errorf("encode usage group: %w", err)
			}
			groupKey := string(encoded)
			group := groups[groupKey]
			if group == nil {
				group = newAggregate(values)
				groups[groupKey] = group
			}
			group.add(identity, record)
			total.add(identity, record)
		}
	}
	return nil
}

func readAttempt(store state.Store, attemptDir string, job model.JobSpec, now, cutoff time.Time, successOnly bool) (attemptUsage, bool, error) {
	startText, _, err := state.LoadAttemptTimestamp(attemptDir, "started_at")
	if err != nil {
		return attemptUsage{}, false, err
	}
	if startText == "" {
		return attemptUsage{}, false, nil
	}
	started, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(startText))
	if err != nil {
		return attemptUsage{}, false, fmt.Errorf("invalid start time %q: %w", startText, err)
	}
	if started.Before(cutoff) {
		return attemptUsage{}, false, nil
	}
	attempt := jobstatus.ReadAttempt(store, attemptDir)
	finishedText, _, err := state.LoadAttemptTimestamp(attemptDir, "finished_at")
	if err != nil {
		return attemptUsage{}, false, err
	}
	record := attemptUsage{started: started, gpus: attempt.Wrapper.GPUs}
	end := now
	if attempt.Finished() {
		if finishedText == "" {
			return attemptUsage{}, false, fmt.Errorf("finished attempt has no finished_at timestamp")
		}
		end, err = time.Parse(time.RFC3339Nano, strings.TrimSpace(finishedText))
		if err != nil {
			return attemptUsage{}, false, fmt.Errorf("invalid finish time %q: %w", finishedText, err)
		}
		result, ok := attempt.Result(job)
		if ok {
			status := model.ResultStatus(result, true)
			record.success = status == model.StatusSuccess
			record.failed = status == model.StatusFailed
		}
	} else {
		record.running = true
	}
	if end.Before(started) {
		return attemptUsage{}, false, fmt.Errorf("finish time %s is before start time %s", end.Format(time.RFC3339Nano), started.Format(time.RFC3339Nano))
	}
	record.elapsed = end.Sub(started)
	if successOnly && !record.success {
		return attemptUsage{}, false, nil
	}
	return record, true, nil
}

func byValue(key, projectName string, job model.JobSpec, attemptDir string) string {
	var value string
	switch key {
	case "project":
		value = projectName
	case "script":
		value = jobscript.CommandScript(job.Command)
	case "stage":
		value = job.Stage
	case "job-name":
		value = job.Name
		if value == "" {
			value = state.ReadJobName(filepath.Dir(filepath.Dir(attemptDir)))
		}
	default:
		value = job.Tags[key]
	}
	if value == "" {
		return "(none)"
	}
	return value
}

func valuesInOrder(keys []string, values map[string]string) []string {
	ordered := make([]string, len(keys))
	for index, key := range keys {
		ordered[index] = values[key]
	}
	return ordered
}

func newAggregate(values map[string]string) *aggregate {
	return &aggregate{values: values, jobs: make(map[jobIdentity]*jobAggregate)}
}

func (group *aggregate) add(identity jobIdentity, attempt attemptUsage) {
	job := group.jobs[identity]
	if job == nil {
		job = &jobAggregate{}
		group.jobs[identity] = job
	}
	group.attempts++
	group.wall += attempt.elapsed
	group.running = group.running || attempt.running
	if attempt.failed {
		group.failed++
	}
	if attempt.gpus == nil {
		job.hasUnknownGPU = true
	} else {
		group.hasGPUCount = true
		group.gpuSeconds += attempt.elapsed.Seconds() * float64(*attempt.gpus)
	}
}

func (group *aggregate) result() Group {
	unknown := 0
	for _, job := range group.jobs {
		if job.hasUnknownGPU {
			unknown++
		}
	}
	result := Group{
		By: group.values, Jobs: len(group.jobs), Attempts: group.attempts, Failed: group.failed,
		WallSeconds: group.wall.Seconds(), GPUUnknownJobs: unknown, Running: group.running,
	}
	if group.hasGPUCount {
		hours := group.gpuSeconds / 3600
		result.GPUHours = &hours
	}
	return result
}
