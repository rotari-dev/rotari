package usage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/jobscript"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

const (
	MatchFingerprint       = "fingerprint"
	MatchScriptEnvironment = "script+shared-environment"
	MatchScript            = "script"
)

type DurationEstimate struct {
	MedianSeconds float64 `json:"median_seconds"`
	MinSeconds    float64 `json:"min_seconds"`
	MaxSeconds    float64 `json:"max_seconds"`
	Samples       int     `json:"samples"`
	MatchLevel    string  `json:"match_level"`
}

type durationSample struct {
	fingerprint string
	script      string
	environment map[string]string
	seconds     float64
	started     time.Time
}

// History holds the durations of the recent successful attempts in some
// scopes (HistoryWindow), read once, for estimating jobs and scripts. It is not changed after
// LoadHistory returns and may be shared.
type History struct {
	samples    []durationSample
	unreadable []UnreadableRun
}

// UnreadableRuns lists the runs the history could not read; their attempts
// are in no estimate.
func (history *History) UnreadableRuns() []UnreadableRun {
	return append([]UnreadableRun(nil), history.unreadable...)
}

// RunDurationEstimate is a run's estimated duration from its jobs' medians
// when Concurrency jobs run at once.
type RunDurationEstimate struct {
	Seconds float64 `json:"seconds"`
	Method  string  `json:"method"`
	// Concurrency is the local concurrency assumed, 0 for no limit.
	Concurrency int `json:"concurrency"`
}

// EstimateJobs estimates each target from the successful attempts in scopes
// that LoadHistory reads, and lists the runs it could not read.
// The target queue supplies the persisted fingerprints for its expanded jobs.
func EstimateJobs(store state.Store, scopes []Scope, queue model.Queue, targets []model.JobSpec) (map[string]*DurationEstimate, []UnreadableRun, error) {
	history, err := LoadHistory(store, scopes)
	if err != nil {
		return nil, nil, err
	}
	estimates, err := history.EstimateJobs(queue, targets)
	return estimates, history.UnreadableRuns(), err
}

// EstimateJobs estimates each target from the history. The target queue
// supplies the persisted fingerprints for its expanded jobs. A target with
// no successful attempt of its script has a nil estimate.
func (history *History) EstimateJobs(queue model.Queue, targets []model.JobSpec) (map[string]*DurationEstimate, error) {
	fingerprints, err := model.QueueFingerprintJobs(queue)
	if err != nil {
		return nil, fmt.Errorf("fingerprint jobs for duration estimates: %w", err)
	}
	fingerprintByID := make(map[string]string, len(fingerprints))
	for _, job := range fingerprints {
		fingerprintByID[job.ID] = job.Fingerprint
	}
	estimates := make(map[string]*DurationEstimate, len(targets))
	for _, target := range targets {
		fingerprint, ok := fingerprintByID[target.ID]
		if !ok {
			return nil, fmt.Errorf("job %q has no fingerprint in the duration estimate queue", target.ID)
		}
		estimates[target.ID] = estimateJob(history.samples, target, fingerprint)
	}
	return estimates, nil
}

// EstimateScripts summarizes the history's durations by script.
func (history *History) EstimateScripts() map[string]DurationEstimate {
	byScript := make(map[string][]float64)
	for _, sample := range history.samples {
		if sample.script != "" {
			byScript[sample.script] = append(byScript[sample.script], sample.seconds)
		}
	}
	estimates := make(map[string]DurationEstimate, len(byScript))
	for script, durations := range byScript {
		estimates[script] = summarizeDurations(durations, MatchScript)
	}
	return estimates
}

// EstimateTotal estimates a run of jobs from their medians: the longest job
// when every job runs at once, as it does without a limit (concurrency 0),
// otherwise the sum divided by concurrency but never less than the longest
// job. It is nil when any job has no estimate.
func EstimateTotal(jobs []model.JobSpec, estimates map[string]*DurationEstimate, concurrency int) *RunDurationEstimate {
	if len(jobs) == 0 {
		return nil
	}
	concurrency = max(0, concurrency)
	var sum, longest float64
	for _, job := range jobs {
		estimate := estimates[job.ID]
		if estimate == nil {
			return nil
		}
		sum += estimate.MedianSeconds
		if estimate.MedianSeconds > longest {
			longest = estimate.MedianSeconds
		}
	}
	if concurrency == 0 || len(jobs) <= concurrency {
		return &RunDurationEstimate{Seconds: longest, Method: "longest-job", Concurrency: concurrency}
	}
	return &RunDurationEstimate{Seconds: max(longest, sum/float64(concurrency)), Method: "sum-divided-by-concurrency", Concurrency: concurrency}
}

func estimateJob(samples []durationSample, target model.JobSpec, fingerprint string) *DurationEstimate {
	script := jobscript.CommandScript(target.Command)
	if script == "" {
		return nil
	}
	targetEnvironment := environmentValues(target.Environment)
	var exact, sameEnvironment, sameScript []float64
	for _, sample := range samples {
		if sample.script != script {
			continue
		}
		sameScript = append(sameScript, sample.seconds)
		if fingerprint != "" && sample.fingerprint == fingerprint {
			exact = append(exact, sample.seconds)
		}
		if sharesMatchingEnvironment(sample.environment, targetEnvironment) {
			sameEnvironment = append(sameEnvironment, sample.seconds)
		}
	}
	switch {
	case len(exact) > 0:
		estimate := summarizeDurations(exact, MatchFingerprint)
		return &estimate
	case len(sameEnvironment) > 0:
		estimate := summarizeDurations(sameEnvironment, MatchScriptEnvironment)
		return &estimate
	case len(sameScript) > 0:
		estimate := summarizeDurations(sameScript, MatchScript)
		return &estimate
	default:
		return nil
	}
}

func sharesMatchingEnvironment(sample, target map[string]string) bool {
	shared := false
	for name, targetValue := range target {
		sampleValue, ok := sample[name]
		if !ok {
			continue
		}
		shared = true
		if sampleValue != targetValue {
			return false
		}
	}
	return shared
}

func environmentValues(values []string) map[string]string {
	environment := make(map[string]string, len(values))
	for _, value := range values {
		name, setting, ok := strings.Cut(value, "=")
		if ok {
			environment[name] = setting
		}
	}
	return environment
}

func summarizeDurations(values []float64, matchLevel string) DurationEstimate {
	sort.Float64s(values)
	middle := len(values) / 2
	median := values[middle]
	if len(values)%2 == 0 {
		median = (values[middle-1] + values[middle]) / 2
	}
	return DurationEstimate{
		MedianSeconds: median, MinSeconds: values[0], MaxSeconds: values[len(values)-1],
		Samples: len(values), MatchLevel: matchLevel,
	}
}

// HistoryWindow is how far back LoadHistory reads successful attempts, by
// their start, so that a duration estimate does not read every run ever
// recorded.
const HistoryWindow = 90 * 24 * time.Hour

// HistoryWindowText is HistoryWindow as usage and the docs give it.
const HistoryWindowText = "90d"

// LoadHistory reads the durations of the successful attempts in scopes that
// started within HistoryWindow. A run that finished before the window is not
// opened, and the samples of a finished run are kept for later calls while
// its summary is unchanged. An attempt that cannot be measured is no sample.
func LoadHistory(store state.Store, scopes []Scope) (*History, error) {
	return loadHistory(store, scopes, time.Now())
}

func loadHistory(store state.Store, scopes []Scope, now time.Time) (*History, error) {
	history := &History{samples: make([]durationSample, 0)}
	cutoff := now.Add(-HistoryWindow)
	err := eachRun(scopes, func(run runRef) error {
		samples, err := historyRun(store, run, cutoff, now)
		if err != nil {
			history.unreadable = append(history.unreadable, newUnreadableRun(run, err))
			return nil
		}
		for _, sample := range samples {
			if !sample.started.Before(cutoff) {
				history.samples = append(history.samples, sample)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return history, nil
}

// historyRun reads the successful attempts of run unless it finished before
// cutoff, or an error when any part of the run cannot be read.
func historyRun(store state.Store, run runRef, cutoff, now time.Time) ([]durationSample, error) {
	summaryPath := filepath.Join(run.dir, "summary.json")
	head, err := state.LoadRunSummaryHead(summaryPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read summary for run %q in project %q: %w", run.id, run.project, err)
	}
	finished := err == nil && strings.TrimSpace(head.FinishedAt) != ""
	var version string
	if finished {
		finishedAt, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(head.FinishedAt))
		if err != nil {
			return nil, fmt.Errorf("invalid finish time for run %q in project %q: %w", run.id, run.project, err)
		}
		if finishedAt.Before(cutoff) {
			return nil, nil
		}
		if info, err := os.Stat(summaryPath); err == nil {
			version = head.FinishedAt + "\x00" + info.ModTime().UTC().Format(time.RFC3339Nano) + "\x00" + fmt.Sprint(info.Size())
		}
	}
	samples, cached := runHistoryCache.get(run.dir, version)
	if !cached {
		samples, err = runSamples(store, run, now)
		if err != nil {
			return nil, err
		}
		if version != "" {
			runHistoryCache.put(run.dir, version, samples)
		}
	}
	return samples, nil
}

// runSamples reads the duration of each successful attempt of run.
func runSamples(store state.Store, run runRef, now time.Time) ([]durationSample, error) {
	queue, ok, err := loadRunQueue(run)
	if err != nil || !ok {
		return nil, err
	}
	fingerprints, err := model.QueueFingerprintJobs(queue)
	if err != nil {
		return nil, fmt.Errorf("fingerprint jobs for run %q in project %q: %w", run.id, run.project, err)
	}
	fingerprintByID := make(map[string]string, len(fingerprints))
	for _, job := range fingerprints {
		fingerprintByID[job.ID] = job.Fingerprint
	}
	measure := jobstatus.NewRunUsage(store, run.dir, now)
	var samples []durationSample
	err = eachAttempt(run, model.QueueToJobs(queue.Commands), func(job model.JobSpec, _, attemptDir string) error {
		usage := measure.Measure(attemptDir, job)
		if usage.Measurement == nil || usage.Outcome != OutcomeSuccess {
			return nil
		}
		samples = append(samples, durationSample{
			fingerprint: fingerprintByID[job.ID], script: jobscript.CommandScript(job.Command),
			environment: environmentValues(job.Environment), seconds: usage.Measurement.WallSeconds,
			started: usage.Measurement.StartedAt,
		})
		return nil
	})
	return samples, err
}

// maxCachedHistoryRuns bounds the runs whose samples are kept; past it the
// cache starts again.
const maxCachedHistoryRuns = 20000

// historyCache keeps the samples of finished runs, by run directory, for
// as long as the run's summary is unchanged.
type historyCache struct {
	mu   sync.Mutex
	runs map[string]cachedRunSamples
}

type cachedRunSamples struct {
	version string
	samples []durationSample
}

var runHistoryCache = &historyCache{}

func (cache *historyCache) get(runDir, version string) ([]durationSample, bool) {
	if version == "" {
		return nil, false
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cached, ok := cache.runs[runDir]
	if !ok || cached.version != version {
		return nil, false
	}
	return cached.samples, true
}

func (cache *historyCache) put(runDir, version string, samples []durationSample) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.runs == nil || len(cache.runs) >= maxCachedHistoryRuns {
		cache.runs = make(map[string]cachedRunSamples)
	}
	cache.runs[runDir] = cachedRunSamples{version: version, samples: samples}
}
