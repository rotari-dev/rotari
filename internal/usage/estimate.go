package usage

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/jobscript"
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
}

// History holds the durations of every successful attempt in some scopes,
// read once, for estimating jobs and scripts. It is not changed after
// LoadHistory returns and may be shared.
type History struct {
	samples []durationSample
}

// RunDurationEstimate is a run's estimated duration from its jobs' medians
// when Concurrency jobs run at once.
type RunDurationEstimate struct {
	Seconds     float64 `json:"seconds"`
	Method      string  `json:"method"`
	Concurrency int     `json:"concurrency"`
}

// DefaultEstimateConcurrency is the local concurrency a run uses by default.
const DefaultEstimateConcurrency = 8

// EstimateJobs estimates each target from all successful attempts in scopes.
// The target queue supplies the persisted fingerprints for its expanded jobs.
func EstimateJobs(store state.Store, scopes []Scope, queue model.Queue, targets []model.JobSpec) (map[string]*DurationEstimate, error) {
	history, err := LoadHistory(store, scopes)
	if err != nil {
		return nil, err
	}
	return history.EstimateJobs(queue, targets)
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
// when every job runs at once, otherwise the sum divided by concurrency but
// never less than the longest job. It is nil when any job has no estimate.
func EstimateTotal(jobs []model.JobSpec, estimates map[string]*DurationEstimate, concurrency int) *RunDurationEstimate {
	if len(jobs) == 0 {
		return nil
	}
	if concurrency < 1 {
		concurrency = DefaultEstimateConcurrency
	}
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
	method := "sum-divided-by-concurrency"
	seconds := sum / float64(concurrency)
	if seconds < longest {
		seconds = longest
	}
	if len(jobs) <= concurrency {
		method = "longest-job"
		seconds = longest
	}
	return &RunDurationEstimate{Seconds: seconds, Method: method, Concurrency: concurrency}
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

// LoadHistory reads the durations of every successful attempt in scopes.
func LoadHistory(store state.Store, scopes []Scope) (*History, error) {
	history := &History{samples: make([]durationSample, 0)}
	now := time.Now()
	err := eachRun(scopes, func(run runRef) error {
		queue, ok, err := loadRunQueue(run)
		if err != nil || !ok {
			return err
		}
		fingerprints, err := model.QueueFingerprintJobs(queue)
		if err != nil {
			return fmt.Errorf("fingerprint jobs for run %q in project %q: %w", run.id, run.project, err)
		}
		fingerprintByID := make(map[string]string, len(fingerprints))
		for _, job := range fingerprints {
			fingerprintByID[job.ID] = job.Fingerprint
		}
		return eachAttempt(run, model.QueueToJobs(queue.Commands), func(job model.JobSpec, _, attemptDir string) error {
			record, include, err := readAttempt(store, attemptDir, job, now, time.Time{}, false)
			if err != nil || !include || record.outcome != OutcomeSuccess {
				return err
			}
			history.samples = append(history.samples, durationSample{
				fingerprint: fingerprintByID[job.ID], script: jobscript.CommandScript(job.Command),
				environment: environmentValues(job.Environment), seconds: record.elapsed.Seconds(),
			})
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return history, nil
}
