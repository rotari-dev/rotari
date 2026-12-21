package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestEstimateJobsUsesFingerprintSharedEnvironmentAndScriptFallbacks(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	history := []model.QueuedCommand{
		{
			ID: "exact", Command: []string{"python", "train.py", "--steps", "10"},
			WorkingDirectory: "/work", Environment: []string{"SEED=1", "DATA=x"},
		},
		{
			ID: "near", Command: []string{"python", "train.py", "--steps", "20"},
			WorkingDirectory: "/work", Environment: []string{"SEED=1", "DATA=x"},
		},
		{
			ID: "failed", Command: []string{"python", "train.py", "--steps", "30"},
			WorkingDirectory: "/work", Environment: []string{"SEED=1", "DATA=x"},
		},
	}
	runUsageFixture(t, store, base, "training", "history", history, map[string][]attemptFixture{
		"exact":  {{number: 0, start: now.Add(-time.Hour), finish: now.Add(-time.Hour + 10*time.Second)}},
		"near":   {{number: 0, start: now.Add(-50 * time.Minute), finish: now.Add(-50*time.Minute + 20*time.Second)}},
		"failed": {{number: 0, start: now.Add(-40 * time.Minute), finish: now.Add(-40*time.Minute + 100*time.Second), exitCode: 1}},
	})
	targetQueue := model.Queue{Commands: []model.QueuedCommand{
		{
			ID: "target-exact", Command: []string{"python", "train.py", "--steps", "10"},
			WorkingDirectory: "/work", Environment: []string{"SEED=1", "DATA=x"},
		},
		{
			ID: "target-environment", Command: []string{"python", "train.py", "--steps", "11"},
			WorkingDirectory: "/work", Environment: []string{"SEED=1", "DATA=x", "NEW=target-only"},
		},
		{
			ID: "target-script", Command: []string{"python", "train.py", "--steps", "99"},
			WorkingDirectory: "/work", Environment: []string{"SEED=2", "DATA=x"},
		},
	}}
	estimates, _, err := EstimateJobs(store, []Scope{{BaseDir: base, Projects: []string{"training"}}}, targetQueue, model.QueueToJobs(targetQueue.Commands))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		id          string
		match       string
		samples     int
		median, min float64
		max         float64
	}{
		{id: "target-exact", match: MatchFingerprint, samples: 1, median: 10, min: 10, max: 10},
		{id: "target-environment", match: MatchScriptEnvironment, samples: 2, median: 15, min: 10, max: 20},
		{id: "target-script", match: MatchScript, samples: 2, median: 15, min: 10, max: 20},
	} {
		estimate := estimates[test.id]
		if estimate == nil || estimate.MatchLevel != test.match || estimate.Samples != test.samples ||
			estimate.MedianSeconds != test.median || estimate.MinSeconds != test.min || estimate.MaxSeconds != test.max {
			t.Errorf("%s estimate = %+v, want match %s, %d samples, median %g, range %g..%g",
				test.id, estimate, test.match, test.samples, test.median, test.min, test.max)
		}
	}
}

func TestEstimateJobsTreatsMatrixValuesAsSharedEnvironment(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	history := []model.QueuedCommand{{
		ID: "matrix-old", Command: []string{"python", "train.py"}, WorkingDirectory: "/work",
		Matrix: &model.MatrixSpec{GroupID: "seed", Values: []model.MatrixValue{{Name: "SEED", Value: "1"}}},
	}}
	oldJobs := model.QueueToJobs(history)
	runUsageFixture(t, store, base, "training", "matrix-history", history, map[string][]attemptFixture{
		oldJobs[0].ID: {{number: 0, start: now.Add(-time.Hour), finish: now.Add(-time.Hour + 12*time.Second)}},
	})
	target := model.Queue{Commands: []model.QueuedCommand{
		{
			ID: "matrix-new", Command: []string{"python", "train.py"}, WorkingDirectory: "/work",
			Matrix: &model.MatrixSpec{GroupID: "seed", Values: []model.MatrixValue{{Name: "SEED", Value: "2"}}},
		},
		{
			ID: "matrix-matching", Command: []string{"python", "train.py", "--steps", "2"}, WorkingDirectory: "/work",
			Matrix: &model.MatrixSpec{GroupID: "seed", Values: []model.MatrixValue{{Name: "SEED", Value: "1"}}},
		},
	}}
	estimates, _, err := EstimateJobs(store, []Scope{{BaseDir: base, Projects: []string{"training"}}}, target, model.QueueToJobs(target.Commands))
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range model.QueueToJobs(target.Commands) {
		estimate := estimates[job.ID]
		wantMatch := MatchScript
		for _, value := range job.Environment {
			if value == "SEED=1" {
				wantMatch = MatchScriptEnvironment
			}
		}
		if estimate == nil || estimate.MatchLevel != wantMatch || estimate.Samples != 1 || estimate.MedianSeconds != 12 {
			t.Errorf("%s matrix estimate = %+v, want one %s sample of 12 seconds", job.ID, estimate, wantMatch)
		}
	}
}

func TestEstimateJobsMatchesArrayTaskFingerprintsIndependently(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	history := []model.QueuedCommand{{
		ID: "array-old", Command: []string{"python", "train.py"}, Array: &model.ArraySpec{First: 1, Last: 2},
	}}
	historicalJobs := model.QueueToJobs(history)
	runUsageFixture(t, store, base, "training", "array-history", history, map[string][]attemptFixture{
		historicalJobs[0].ID: {{number: 0, start: now.Add(-time.Hour), finish: now.Add(-time.Hour + 10*time.Second)}},
		historicalJobs[1].ID: {{number: 0, start: now.Add(-50 * time.Minute), finish: now.Add(-50*time.Minute + 20*time.Second)}},
	})
	target := model.Queue{Commands: []model.QueuedCommand{{
		ID: "array-new", Command: []string{"python", "train.py"}, Array: &model.ArraySpec{First: 1, Last: 2},
	}}}
	targetJobs := model.QueueToJobs(target.Commands)
	estimates, _, err := EstimateJobs(store, []Scope{{BaseDir: base, Projects: []string{"training"}}}, target, targetJobs)
	if err != nil {
		t.Fatal(err)
	}
	for index, job := range targetJobs {
		estimate := estimates[job.ID]
		if estimate == nil || estimate.MatchLevel != MatchFingerprint || estimate.Samples != 1 ||
			estimate.MedianSeconds != float64((index+1)*10) {
			t.Errorf("%s array estimate = %+v, want its own exact-fingerprint sample", job.ID, estimate)
		}
	}
}

func TestCollectAddsPerScriptEstimateFromSuccessfulHistory(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	commands := []model.QueuedCommand{{ID: "train", Command: []string{"python", "train.py"}}}
	runUsageFixture(t, store, base, "training", "history", commands, map[string][]attemptFixture{
		"train": {
			{number: 0, start: now.Add(-time.Hour), finish: now.Add(-time.Hour + 10*time.Second)},
			{number: 1, start: now.Add(-50 * time.Minute), finish: now.Add(-50*time.Minute + 20*time.Second), exitCode: 1},
		},
	})
	report, err := Collect(store, []Scope{{BaseDir: base, Projects: []string{"training"}}}, Window{Since: 30 * 24 * time.Hour, Text: "30d", Now: now}, Options{By: []string{"script"}, Estimate: true})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Estimate || len(report.Groups) != 1 || report.Groups[0].Estimate == nil {
		t.Fatalf("usage estimate report = %+v, want one script estimate", report)
	}
	estimate := report.Groups[0].Estimate
	if estimate.MatchLevel != MatchScript || estimate.Samples != 1 || estimate.MedianSeconds != 10 || estimate.MinSeconds != 10 || estimate.MaxSeconds != 10 {
		t.Errorf("script estimate = %+v, want the one successful 10-second attempt", estimate)
	}
	oldHistory, err := Collect(store, []Scope{{BaseDir: base, Projects: []string{"training"}}}, Window{Since: 0, Text: "0s", Now: now}, Options{By: []string{"script"}, Estimate: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(oldHistory.Groups) != 1 || oldHistory.Groups[0].Attempts != 0 ||
		oldHistory.Groups[0].Estimate == nil || oldHistory.Groups[0].Estimate.Samples != 1 {
		t.Errorf("estimate outside --since window = %+v, want the script estimate with zero window attempts", oldHistory)
	}
}

func TestEstimateTotalUsesLongestJobOrConcurrencyAverage(t *testing.T) {
	jobs := []model.JobSpec{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	estimates := map[string]*DurationEstimate{
		"a": {MedianSeconds: 60},
		"b": {MedianSeconds: 60},
		"c": {MedianSeconds: 60},
	}
	if got := EstimateTotal(jobs, estimates, 4); got == nil || got.Seconds != 60 || got.Method != "longest-job" || got.Concurrency != 4 {
		t.Errorf("estimate with concurrency 4 = %+v, want 60s longest-job", got)
	}
	if got := EstimateTotal(jobs, estimates, 2); got == nil || got.Seconds != 90 || got.Method != "sum-divided-by-concurrency" || got.Concurrency != 2 {
		t.Errorf("estimate with concurrency 2 = %+v, want 90s sum-divided-by-concurrency", got)
	}
	estimates["a"].MedianSeconds = 120
	if got := EstimateTotal(jobs, estimates, 2); got == nil || got.Seconds != 120 {
		t.Errorf("estimate with a longer job = %+v, want the 120s longest-job lower bound", got)
	}
	estimates["b"] = nil
	if got := EstimateTotal(jobs, estimates, 2); got != nil {
		t.Errorf("estimate with a job without history = %+v, want unavailable", got)
	}
}

// LoadHistory reads only successful attempts that started within
// HistoryWindow, does not open a run that finished before it, and keeps a
// finished run's samples until its summary changes.
func TestLoadHistoryReadsTheRecentWindowAndKeepsFinishedRuns(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	old := now.Add(-HistoryWindow - 24*time.Hour)
	commands := []model.QueuedCommand{{ID: "job", Command: []string{"python", "train.py"}}}
	runUsageFixtureEnding(t, store, base, "p", "before-window", old.Add(time.Hour).Format(time.RFC3339Nano), commands, map[string][]attemptFixture{
		"job": {{number: 0, start: old, finish: old.Add(time.Minute)}},
	})
	runUsageFixtureEnding(t, store, base, "p", "straddles", now.Add(-time.Hour).Format(time.RFC3339Nano), commands, map[string][]attemptFixture{
		"job": {
			{number: 0, start: old, finish: old.Add(2 * time.Minute)},
			{number: 1, start: now.Add(-2 * time.Hour), finish: now.Add(-2*time.Hour + 3*time.Minute)},
		},
	})
	scopes := []Scope{{BaseDir: base, Projects: []string{"p"}}}
	history, err := loadHistory(store, scopes, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(history.samples) != 1 || history.samples[0].seconds != 180 {
		t.Fatalf("samples = %+v, want only the recent 3-minute attempt", history.samples)
	}
	// A finished run is read once while its summary is unchanged.
	runDir := filepath.Join(base, "projects", "p", "runs", "straddles")
	attemptDir, err := state.SpecificAttemptJobDir(runDir, "job", state.MakeAttemptID("straddles", "job", 1))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(attemptDir, "status.json"), []byte(`{"phase":"finished","exit_code":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if history, err = loadHistory(store, scopes, now); err != nil || len(history.samples) != 1 {
		t.Fatalf("cached samples = %+v, %v; want the run's sample kept", history.samples, err)
	}
	if err := store.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{RunID: "straddles", FinishedAt: now.Add(-30 * time.Minute).Format(time.RFC3339Nano)}); err != nil {
		t.Fatal(err)
	}
	if history, err = loadHistory(store, scopes, now); err != nil || len(history.samples) != 0 {
		t.Fatalf("samples after the summary changed = %+v, %v; want the run read again", history.samples, err)
	}
}
