package usage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// EstimateJobs estimates each target from all successful attempts in scopes.
// The target queue supplies the persisted fingerprints for its expanded jobs.
func EstimateJobs(store state.Store, scopes []Scope, queue model.Queue, targets []model.JobSpec) (map[string]*DurationEstimate, error) {
	samples, err := successfulDurationSamples(store, scopes)
	if err != nil {
		return nil, err
	}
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
		estimates[target.ID] = estimateJob(samples, target, fingerprint)
	}
	return estimates, nil
}

// EstimateScripts summarizes all successful attempt durations by script.
func EstimateScripts(store state.Store, scopes []Scope) (map[string]DurationEstimate, error) {
	samples, err := successfulDurationSamples(store, scopes)
	if err != nil {
		return nil, err
	}
	byScript := make(map[string][]float64)
	for _, sample := range samples {
		if sample.script != "" {
			byScript[sample.script] = append(byScript[sample.script], sample.seconds)
		}
	}
	estimates := make(map[string]DurationEstimate, len(byScript))
	for script, durations := range byScript {
		estimates[script] = summarizeDurations(durations, MatchScript)
	}
	return estimates, nil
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

func successfulDurationSamples(store state.Store, scopes []Scope) ([]durationSample, error) {
	samples := make([]durationSample, 0)
	now := time.Now()
	for _, scope := range scopes {
		for _, projectName := range scope.Projects {
			paths, err := state.ResolveProjectPaths(scope.BaseDir, projectName)
			if err != nil {
				if errors.Is(err, state.ErrBaseDirMissing) {
					continue
				}
				return nil, fmt.Errorf("resolve project %q in state directory %q: %w", projectName, scope.BaseDir, err)
			}
			runEntries, err := os.ReadDir(paths.RunsDir)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("read runs for project %q: %w", projectName, err)
			}
			for _, runEntry := range runEntries {
				if !runEntry.IsDir() || !state.IsValidPathElement(runEntry.Name()) {
					continue
				}
				runDir := filepath.Join(paths.RunsDir, runEntry.Name())
				snapshot, err := state.LoadRunSnapshot(runDir)
				if err != nil {
					return nil, fmt.Errorf("read run %q in project %q: %w", runEntry.Name(), projectName, err)
				}
				queue, err := snapshot.Queue()
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return nil, fmt.Errorf("read commands for run %q in project %q: %w", runEntry.Name(), projectName, err)
				}
				fingerprints, err := model.QueueFingerprintJobs(queue)
				if err != nil {
					return nil, fmt.Errorf("fingerprint jobs for run %q in project %q: %w", runEntry.Name(), projectName, err)
				}
				fingerprintByID := make(map[string]string, len(fingerprints))
				for _, job := range fingerprints {
					fingerprintByID[job.ID] = job.Fingerprint
				}
				for _, job := range model.QueueToJobs(queue.Commands) {
					attemptIDs, err := state.ListAttemptIDsChecked(runDir, job.ID)
					if err != nil {
						return nil, fmt.Errorf("list attempts for job %q in run %q: %w", job.ID, runEntry.Name(), err)
					}
					for _, attemptID := range attemptIDs {
						attemptDir, err := state.SpecificAttemptJobDir(runDir, job.ID, attemptID)
						if err != nil {
							return nil, fmt.Errorf("locate attempt %q for job %q in run %q: %w", attemptID, job.ID, runEntry.Name(), err)
						}
						record, include, err := readAttempt(store, attemptDir, job, now, time.Time{}, true)
						if err != nil {
							return nil, fmt.Errorf("read attempt %q for job %q in run %q: %w", attemptID, job.ID, runEntry.Name(), err)
						}
						if !include || record.running || !record.success {
							continue
						}
						samples = append(samples, durationSample{
							fingerprint: fingerprintByID[job.ID], script: jobscript.CommandScript(job.Command),
							environment: environmentValues(job.Environment), seconds: record.elapsed.Seconds(),
						})
					}
				}
			}
		}
	}
	return samples, nil
}
