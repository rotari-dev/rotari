package usage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestCollectCountsAttemptsByGroupAndLeavesCarriedJobsOut(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	tags := map[string]string{"idea": "I-14"}
	runUsageFixture(t, store, base, "alpha", "20261214", []model.QueuedCommand{
		{ID: "retry", Command: []string{"python", "train.py"}, Name: "retry", Stage: "train", Tags: tags},
		{ID: "failed", Command: []string{"python", "train.py"}, Name: "failed", Stage: "train", Tags: tags},
		{ID: "old", Command: []string{"python", "train.py"}, Tags: map[string]string{"idea": "I-15"}},
		{ID: "carried", Command: []string{"python", "train.py"}, Tags: tags},
	}, map[string][]attemptFixture{
		"retry": {
			{number: 0, start: now.Add(-4 * time.Hour), finish: now.Add(-3 * time.Hour), exitCode: 1, cpus: intPointer(4), gpus: intPointer(2)},
			{number: 1, start: now.Add(-3 * time.Hour), finish: now.Add(-2 * time.Hour), exitCode: 0, cpus: intPointer(4), gpus: intPointer(2)},
		},
		"failed": {{number: 0, start: now.Add(-90 * time.Minute), finish: now.Add(-time.Hour), exitCode: 1}},
		"old":    {{number: 0, start: now.Add(-31 * 24 * time.Hour), finish: now.Add(-31*24*time.Hour + time.Hour), exitCode: 0, gpus: intPointer(4)}},
	})
	runUsageFixture(t, store, base, "beta", "20261214", []model.QueuedCommand{
		{ID: "known-zero", Command: []string{"python", "train.py"}},
		{ID: "known", Command: []string{"python", "train.py"}, Tags: tags},
	}, map[string][]attemptFixture{
		"known-zero": {{number: 0, start: now.Add(-time.Hour), finish: now.Add(-45 * time.Minute), exitCode: 0, cpus: intPointer(2), gpus: intPointer(0)}},
		"known":      {{number: 0, start: now.Add(-45 * time.Minute), finish: now.Add(-15 * time.Minute), exitCode: 0, cpus: intPointer(6), gpus: intPointer(1)}},
	})

	report, err := Collect(store, []Scope{
		{BaseDir: base, Projects: []string{"alpha", "beta"}},
	}, Window{Since: 30 * 24 * time.Hour, Text: "30d", Now: now}, Options{By: []string{"idea", "script"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Groups) != 2 {
		t.Fatalf("groups = %#v, want tagged and untagged groups", report.Groups)
	}
	tagged := groupWithValue(report.Groups, "idea", "I-14")
	if tagged.By["idea"] != "I-14" || tagged.By["script"] != "train.py" || tagged.Jobs != 3 || tagged.Attempts != 4 || tagged.Failed != 2 || tagged.WallSeconds != 3*60*60 || tagged.CPUHours == nil || *tagged.CPUHours != 11 || tagged.SucceededCPUHours != 7 || tagged.FailedCPUHours != 4 || tagged.CPUUnknownJobs != 1 || tagged.CPUUnknownWallSeconds != 1800 || tagged.GPUHours == nil || *tagged.GPUHours != 4.5 || tagged.GPUUnknownJobs != 1 {
		t.Errorf("tagged usage = %+v, want 3 jobs, 4 attempts, 11 CPU hours, and 4.5 GPU hours", tagged)
	}
	untagged := groupWithValue(report.Groups, "idea", "(none)")
	if untagged.By["idea"] != "(none)" || untagged.Jobs != 1 || untagged.Attempts != 1 || untagged.CPUHours == nil || *untagged.CPUHours != 0.5 || untagged.GPUHours == nil || *untagged.GPUHours != 0 {
		t.Errorf("untagged usage = %+v, want one 0.5 CPU-hour and zero-GPU attempt", untagged)
	}
	if report.Total.Jobs != 4 || report.Total.Attempts != 5 || report.Total.Failed != 2 || report.Total.CPUHours == nil || *report.Total.CPUHours != 11.5 || report.Total.CPUUnknownJobs != 1 || report.Total.CPUUnknownWallSeconds != 1800 || report.Total.GPUHours == nil || *report.Total.GPUHours != 4.5 || report.Total.GPUUnknownJobs != 1 {
		t.Errorf("total = %+v, want 4 jobs, 5 attempts, 11.5 CPU hours, and 4.5 GPU hours", report.Total)
	}

	successes, err := Collect(store, []Scope{{BaseDir: base, Projects: []string{"alpha", "beta"}}}, Window{Since: 30 * 24 * time.Hour, Text: "30d", Now: now}, Options{By: []string{"idea", "script"}, SuccessOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(successes.Groups) != 2 || successes.Total.Jobs != 3 || successes.Total.Attempts != 3 || successes.Total.Failed != 0 || successes.Total.CPUHours == nil || *successes.Total.CPUHours != 7.5 || successes.Total.CPUUnknownJobs != 0 || successes.Total.GPUHours == nil || *successes.Total.GPUHours != 2.5 || successes.Total.GPUUnknownJobs != 0 {
		t.Errorf("success-only usage = %+v, want only three successful attempts and 2.5 GPU hours", successes)
	}
}

func groupWithValue(groups []Group, key, value string) Group {
	for _, group := range groups {
		if group.By[key] == value {
			return group
		}
	}
	return Group{}
}

func TestCollectMarksRunningAttemptAndUsesCurrentTime(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	runUsageFixtureEnding(t, store, base, "live", "20261214", "", []model.QueuedCommand{
		{ID: "job", Command: []string{"python", "train.py"}, Tags: map[string]string{"idea": "I-14"}},
	}, map[string][]attemptFixture{
		"job": {{number: 0, start: now.Add(-15 * time.Minute), running: true}},
	})
	report, err := Collect(store, []Scope{{BaseDir: base, Projects: []string{"live"}}}, Window{Since: time.Hour, Text: "1h", Now: now}, Options{By: []string{"idea"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Groups) != 1 || report.Groups[0].WallSeconds != 15*60 || !report.Groups[0].Running || report.Groups[0].GPUHours != nil || report.Groups[0].GPUUnknownJobs != 1 {
		t.Fatalf("running usage = %+v, want 15 minutes, marked running, GPU hours unknown", report.Groups)
	}
}

func TestCollectCountsArrayTasksAndMatrixMembers(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	commands := []model.QueuedCommand{
		{ID: "array", Name: "array", Command: []string{"python", "train.py"}, Tags: map[string]string{"idea": "I-14"}, Array: &model.ArraySpec{First: 1, Last: 2}},
		{ID: "matrix-1", Name: "matrix-1", Command: []string{"python", "train.py"}, Tags: map[string]string{"idea": "I-15"}, Matrix: &model.MatrixSpec{GroupID: "matrix", Values: []model.MatrixValue{{Name: "SEED", Value: "1"}}}},
		{ID: "matrix-2", Name: "matrix-2", Command: []string{"python", "train.py"}, Tags: map[string]string{"idea": "I-16"}, Matrix: &model.MatrixSpec{GroupID: "matrix", Values: []model.MatrixValue{{Name: "SEED", Value: "2"}}}},
	}
	attempts := make(map[string][]attemptFixture)
	for _, job := range model.QueueToJobs(commands) {
		attempts[job.ID] = []attemptFixture{{number: 0, start: now.Add(-time.Minute), finish: now, exitCode: 0, gpus: intPointer(1)}}
	}
	runUsageFixture(t, store, base, "expanded", "20261214", commands, attempts)

	report, err := Collect(store, []Scope{{BaseDir: base, Projects: []string{"expanded"}}}, Window{Since: time.Hour, Text: "1h", Now: now}, Options{By: []string{"idea"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Groups) != 3 || report.Total.Jobs != 4 || report.Total.Attempts != 4 {
		t.Fatalf("expanded usage = %+v, want four jobs across three tag groups", report)
	}
	if got := groupWithValue(report.Groups, "idea", "I-14"); got.Jobs != 2 || got.Attempts != 2 {
		t.Errorf("array usage = %+v, want both tasks", got)
	}
	for _, tag := range []string{"I-15", "I-16"} {
		if got := groupWithValue(report.Groups, "idea", tag); got.Jobs != 1 || got.Attempts != 1 {
			t.Errorf("matrix member %s usage = %+v, want one attempt", tag, got)
		}
	}
}

func TestScanReportsOutcomeGPUHoursAndAttemptList(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	runUsageFixture(t, store, base, "alpha", "run-a", []model.QueuedCommand{
		{ID: "retry", Name: "retry", Command: []string{"python", "train.py"}, Tags: map[string]string{"idea": "I-14"}},
		{ID: "stopped", Command: []string{"python", "train.py"}, Tags: map[string]string{"idea": "I-14", "seed": "1"}},
	}, map[string][]attemptFixture{
		"retry": {
			{number: 0, start: now.Add(-4 * time.Hour), finish: now.Add(-3 * time.Hour), exitCode: 1, cpus: intPointer(4), gpus: intPointer(2)},
			{number: 1, start: now.Add(-3 * time.Hour), finish: now.Add(-2 * time.Hour), exitCode: 0, cpus: intPointer(4), gpus: intPointer(2)},
		},
		"stopped": {{number: 0, start: now.Add(-2 * time.Hour), finish: now.Add(-90 * time.Minute), exitCode: 130, errorText: "cancelled", cpus: intPointer(1), gpus: intPointer(1)}},
	})
	runUsageFixtureEnding(t, store, base, "beta", "run-b", "", []model.QueuedCommand{
		{ID: "live", Command: []string{"python", "eval.py"}, Tags: map[string]string{"idea": "I-14"}},
	}, map[string][]attemptFixture{
		"live": {{number: 0, start: now.Add(-30 * time.Minute), running: true}},
	})
	scan, err := ScanAttempts(store, []Scope{{BaseDir: base, Projects: []string{"alpha", "beta"}}}, Window{Since: 24 * time.Hour, Text: "1d", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	report, err := scan.Report(Options{By: []string{"idea"}, Attempts: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.ComputedAt != "2026-12-14T12:00:00Z" || len(report.TagKeys) != 2 || report.TagKeys[0] != "idea" || report.TagKeys[1] != "seed" || len(report.Groups) != 1 {
		t.Fatalf("report = %+v, want one group, computed at now, with tag keys idea and seed", report)
	}
	group := report.Groups[0]
	if group.Projects != 2 || group.Runs != 2 || group.Jobs != 3 || group.Attempts != 4 || group.Failed != 1 || !group.Running {
		t.Errorf("group counts = %+v, want 2 projects, 2 runs, 3 jobs, 4 attempts, 1 failed, running", group)
	}
	if group.GPUHours == nil || *group.GPUHours != 4.5 || group.SucceededGPUHours != 2 || group.FailedGPUHours != 2 || group.OtherGPUHours != 0.5 || group.GPUUnknownWallSeconds != 1800 || group.GPUUnknownJobs != 1 {
		t.Errorf("group GPU time = %+v, want 4.5 GPU hours split 2/2/0.5 and 30 unknown-GPU minutes", group)
	}
	if group.CPUHours == nil || *group.CPUHours != 8.5 || group.SucceededCPUHours != 4 || group.FailedCPUHours != 4 || group.OtherCPUHours != 0.5 || group.CPUUnknownWallSeconds != 1800 || group.CPUUnknownJobs != 1 {
		t.Errorf("group CPU time = %+v, want 8.5 CPU hours split 4/4/0.5 and 30 unknown-CPU minutes", group)
	}
	wantOutcomes := []string{OutcomeFailed, OutcomeSuccess, OutcomeCancelled, OutcomeRunning}
	if len(group.AttemptList) != len(wantOutcomes) {
		t.Fatalf("attempt list = %+v, want four attempts", group.AttemptList)
	}
	for index, want := range wantOutcomes {
		if got := group.AttemptList[index].Outcome; got != want {
			t.Errorf("attempt %d outcome = %q, want %q", index, got, want)
		}
	}
	first, live := group.AttemptList[0], group.AttemptList[3]
	if first.BaseDir != base || first.Project != "alpha" || first.RunID != "run-a" || first.RunName != "name-run-a" || first.JobID != "retry" || first.JobName != "retry" ||
		first.AttemptID != state.MakeAttemptID("run-a", "retry", 0) || first.FinishedAt == "" || first.WallSeconds != 3600 || first.CPUs == nil || *first.CPUs != 4 || first.CPUHours == nil || *first.CPUHours != 4 || first.GPUs == nil || *first.GPUs != 2 || first.GPUHours == nil || *first.GPUHours != 2 {
		t.Errorf("first attempt = %+v, want the failed 2-GPU hour of alpha's retry", first)
	}
	if live.Project != "beta" || live.FinishedAt != "" || live.WallSeconds != 1800 || live.CPUs != nil || live.CPUHours != nil || live.GPUs != nil || live.GPUHours != nil {
		t.Errorf("running attempt = %+v, want 30 minutes up to now with no GPU count", live)
	}
	if report.Total.AttemptList != nil {
		t.Errorf("total attempt list = %+v, want none", report.Total.AttemptList)
	}

	successes, err := scan.Report(Options{By: []string{"project"}, SuccessOnly: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(successes.Groups) != 1 || successes.Groups[0].By["project"] != "alpha" || successes.Total.Attempts != 1 || successes.Total.AttemptList != nil || len(successes.TagKeys) != 1 {
		t.Errorf("success-only report from the same scan = %+v, want alpha's one successful attempt and tag key idea", successes)
	}
	if successes.Total.Running {
		t.Errorf("success-only report = %+v, want no running attempt", successes.Total)
	}
	if _, err := scan.Report(Options{By: []string{"script"}, Estimate: true}, nil); err == nil {
		t.Error("estimate report without history succeeded")
	}
}

func TestValidateByRequiresDistinctTagOrBuiltInKeys(t *testing.T) {
	for _, test := range []struct {
		keys []string
		ok   bool
	}{
		{nil, false},
		{[]string{"idea"}, true},
		{[]string{"project", "script"}, true},
		{[]string{"run-id", "job-id"}, true},
		{[]string{"bad/key"}, false},
		{[]string{"idea", "idea"}, false},
	} {
		err := ValidateBy(test.keys)
		if (err == nil) != test.ok {
			t.Errorf("ValidateBy(%q) error = %v, want success %t", test.keys, err, test.ok)
		}
	}
}

func TestScanRunUsageIncludesWholeRunAndGroupsByStableJobID(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	commands := []model.QueuedCommand{{ID: "stable", Name: "train", Command: []string{"python", "train.py"}}}
	runUsageFixture(t, store, base, "alpha", "old-run", commands, map[string][]attemptFixture{
		"stable": {{number: 0, start: now.Add(-31 * 24 * time.Hour), finish: now.Add(-31*24*time.Hour + time.Hour), exitCode: 0, cpus: intPointer(2)}},
	})
	runUsageFixture(t, store, base, "alpha", "new-run", commands, map[string][]attemptFixture{
		"stable": {{number: 0, start: now.Add(-time.Hour), finish: now, exitCode: 0, cpus: intPointer(2)}},
	})
	scopes := []Scope{{BaseDir: base, Projects: []string{"alpha"}}}
	scan, err := ScanAttempts(store, scopes, Window{Now: now, RunID: "old-run", WholeRun: true})
	if err != nil {
		t.Fatal(err)
	}
	report, err := scan.Report(Options{By: []string{"run-id", "job-id"}, Attempts: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Groups) != 1 || report.RunID != "old-run" || report.Since != "whole run" ||
		report.Groups[0].By["run-id"] != "old-run" || report.Groups[0].By["job-id"] != "stable" ||
		report.Groups[0].Attempts != 1 || report.Groups[0].AttemptList[0].RunID != "old-run" {
		t.Fatalf("run-filtered report = %+v", report)
	}
	scan, err = ScanAttempts(store, scopes, Window{Since: 40 * 24 * time.Hour, Text: "40d", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	merged, err := scan.Report(Options{By: []string{"job-id"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Groups) != 1 || merged.Groups[0].Jobs != 2 || merged.Groups[0].Runs != 2 || merged.Groups[0].Attempts != 2 {
		t.Fatalf("job-id report = %+v, want two runs merged for stable", merged)
	}
	if _, err := ScanAttempts(store, scopes, Window{Now: now, RunID: "missing", WholeRun: true}); err == nil {
		t.Fatal("missing run succeeded")
	}
}

type attemptFixture struct {
	number    int
	start     time.Time
	finish    time.Time
	exitCode  int
	errorText string
	gpus      *int
	cpus      *int
	running   bool
	// schedulerState is a scheduler_status.json state recorded beside a
	// wrapper status.json that may still say running.
	schedulerState string
}

// runUsageFixture writes a run that finished at 2026-12-14T12:00:00Z, or
// when its last attempt finished if that is later.
func runUsageFixture(t *testing.T, store state.Store, baseDir, projectName, runID string, commands []model.QueuedCommand, attempts map[string][]attemptFixture) {
	t.Helper()
	finished := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	for _, jobAttempts := range attempts {
		for _, fixture := range jobAttempts {
			if fixture.finish.After(finished) {
				finished = fixture.finish
			}
		}
	}
	runUsageFixtureEnding(t, store, baseDir, projectName, runID, finished.Format(time.RFC3339Nano), commands, attempts)
}

// runUsageFixtureEnding writes a run that finished at finishedAt, or one
// without a summary, still running or interrupted, when it is "".
func runUsageFixtureEnding(t *testing.T, store state.Store, baseDir, projectName, runID, finishedAt string, commands []model.QueuedCommand, attempts map[string][]attemptFixture) {
	t.Helper()
	runDir := filepath.Join(baseDir, "projects", projectName, "runs", runID)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: commands}); err != nil {
		t.Fatal(err)
	}
	if finishedAt != "" {
		if err := store.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{
			RunID: runID, RunName: "name-" + runID, StartedAt: "2026-12-14T00:00:00Z", FinishedAt: finishedAt, Status: model.StatusSuccess,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for jobID, jobAttempts := range attempts {
		for _, fixture := range jobAttempts {
			attemptID := state.MakeAttemptID(runID, jobID, fixture.number)
			attemptDir, err := state.SpecificAttemptJobDir(runDir, jobID, attemptID)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(attemptDir, 0o700); err != nil {
				t.Fatal(err)
			}
			status := executor.WrapperStatus{
				Phase: "finished", StartedAt: fixture.start.Format(time.RFC3339Nano),
				GPUs: fixture.gpus, CPUs: fixture.cpus, ExitCode: fixture.exitCode, Error: fixture.errorText,
			}
			if fixture.running {
				status.Phase = "running"
				status.ExitCode, status.Error = 0, ""
			} else {
				status.FinishedAt = fixture.finish.Format(time.RFC3339Nano)
			}
			if err := store.WriteJSON(filepath.Join(attemptDir, "status.json"), status); err != nil {
				t.Fatal(err)
			}
			if fixture.schedulerState != "" {
				if err := store.WriteJSON(filepath.Join(attemptDir, "scheduler_status.json"), executor.SchedulerStatus{State: fixture.schedulerState}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func intPointer(value int) *int {
	return &value
}

// An attempt the shared chain finishes without a finish time, such as one
// the scheduler recorded as out of memory while its wrapper still says
// running, ends when its run ended; a running attempt whose node clock is
// ahead of the reader's has run for no time; and an attempt of a run that
// unlock released ends at the release. None of them fails the report.
func TestScanMeasuresAttemptsWithoutARecordedFinish(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	commands := func(ids ...string) []model.QueuedCommand {
		var queued []model.QueuedCommand
		for _, id := range ids {
			queued = append(queued, model.QueuedCommand{ID: id, Command: []string{"python", "train.py"}})
		}
		return queued
	}
	runUsageFixtureEnding(t, store, base, "alpha", "ended", "2026-12-14T11:00:00Z", commands("oom", "interrupted"), map[string][]attemptFixture{
		"oom":         {{number: 0, start: now.Add(-3 * time.Hour), running: true, schedulerState: "out_of_memory", gpus: intPointer(2)}},
		"interrupted": {{number: 0, start: now.Add(-2 * time.Hour), running: true, gpus: intPointer(1)}},
	})
	runUsageFixtureEnding(t, store, base, "alpha", "live", "", commands("ahead", "oom-live"), map[string][]attemptFixture{
		"ahead":    {{number: 0, start: now.Add(5 * time.Minute), running: true, gpus: intPointer(1)}},
		"oom-live": {{number: 0, start: now.Add(-time.Hour), running: true, schedulerState: "out_of_memory"}},
	})
	runUsageFixtureEnding(t, store, base, "alpha", "released", "", commands("orphan"), map[string][]attemptFixture{
		"orphan": {{number: 0, start: now.Add(-2 * time.Hour), running: true, gpus: intPointer(1)}},
	})
	releasedDir := filepath.Join(base, "projects", "alpha", "runs", "released")
	if err := state.SaveContext(store, releasedDir, model.RunContext{Recovery: &model.RunRecovery{At: now.Add(-90 * time.Minute).Format(time.RFC3339Nano), Action: "release"}}); err != nil {
		t.Fatal(err)
	}
	scopes := []Scope{{BaseDir: base, Projects: []string{"alpha"}}}
	report, err := Collect(store, scopes, Window{Since: 24 * time.Hour, Text: "1d", Now: now}, Options{By: []string{"job-id"}, Attempts: true})
	if err != nil {
		t.Fatalf("usage with attempts lacking a finish time failed: %v", err)
	}
	want := map[string]struct {
		wall    float64
		outcome string
	}{
		"oom":         {2 * 3600, OutcomeFailed},
		"interrupted": {3600, OutcomeUnknown},
		"ahead":       {0, OutcomeRunning},
		"orphan":      {1800, OutcomeUnknown},
	}
	for id, expected := range want {
		group := groupWithValue(report.Groups, "job-id", id)
		if group.Attempts != 1 || len(group.AttemptList) != 1 {
			t.Errorf("%s group = %+v, want one attempt", id, group)
			continue
		}
		attempt := group.AttemptList[0]
		if attempt.WallSeconds != expected.wall || attempt.Outcome != expected.outcome {
			t.Errorf("%s attempt = %+v, want %v wall seconds and outcome %s", id, attempt, expected.wall, expected.outcome)
		}
		if group.Running != (expected.outcome == OutcomeRunning) {
			t.Errorf("%s running = %t, want %t", id, group.Running, expected.outcome == OutcomeRunning)
		}
	}
	for id, estimated := range map[string]bool{"oom": true, "interrupted": true, "ahead": false, "orphan": true} {
		if attempt := groupWithValue(report.Groups, "job-id", id).AttemptList[0]; attempt.EndEstimated != estimated || attempt.Unmeasured != "" {
			t.Errorf("%s attempt = %+v, want end estimated %t and measured", id, attempt, estimated)
		}
	}
	live := groupWithValue(report.Groups, "job-id", "oom-live")
	if live.Attempts != 1 || live.Unmeasured != 1 || live.Failed != 1 || live.WallSeconds != 0 || live.Running ||
		len(live.AttemptList) != 1 || !strings.Contains(live.AttemptList[0].Unmeasured, "run has not ended") {
		t.Errorf("finished attempt without a finish time in a live run = %+v, want it counted unmeasured, with the reason", live)
	}
	if report.Total.Attempts != 5 || report.Total.Unmeasured != 1 || report.Total.EstimatedEnds != 3 || !report.Total.Running ||
		len(report.UnmeasuredAttempts) != 1 || report.UnmeasuredAttempts[0].JobID != "oom-live" {
		t.Errorf("total = %+v, unmeasured %+v; want five attempts, one unmeasured, three ends estimated", report.Total, report.UnmeasuredAttempts)
	}
	if warnings := strings.Join(report.Warnings, "\n"); !strings.Contains(warnings, "1 started attempt could not be measured") || !strings.Contains(warnings, "oom-live") {
		t.Errorf("warnings = %q, want the unmeasured attempt named", report.Warnings)
	}
	if _, err := LoadHistory(store, scopes); err != nil {
		t.Errorf("history with attempts lacking a finish time failed: %v", err)
	}
}

// Every built-in --by key takes precedence over a same-named tag: each
// shadowed tag warns, and tag_keys does not offer it as a grouping.
func TestReportWarnsForEveryShadowedTagKey(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	tags := map[string]string{"idea": "I-1"}
	for _, key := range BuiltInByKeys() {
		tags[key] = "tagged-" + key
	}
	runUsageFixture(t, store, base, "alpha", "run", []model.QueuedCommand{
		{ID: "job", Command: []string{"python", "train.py"}, Tags: tags},
	}, map[string][]attemptFixture{
		"job": {{number: 0, start: now.Add(-time.Hour), finish: now, exitCode: 0}},
	})
	report, err := Collect(store, []Scope{{BaseDir: base, Projects: []string{"alpha"}}}, Window{Since: 24 * time.Hour, Text: "1d", Now: now}, Options{By: []string{"project"}})
	if err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(report.Warnings, "\n")
	for _, key := range BuiltInByKeys() {
		if !strings.Contains(warnings, fmt.Sprintf("tag key %q is shadowed", key)) {
			t.Errorf("warnings = %q, want one for shadowed tag %q", report.Warnings, key)
		}
	}
	if len(report.TagKeys) != 1 || report.TagKeys[0] != "idea" {
		t.Errorf("tag keys = %q, want only the groupable idea", report.TagKeys)
	}
	if len(report.Groups) != 1 || report.Groups[0].By["project"] != "alpha" {
		t.Errorf("groups = %+v, want the built-in project value", report.Groups)
	}
}

// TestOneUnreadableRunDoesNotFailUsage checks that a run whose commands
// cannot be read, here one an unreleased build wrote with tags as a list, is
// left out and named with its reason, while every other run is counted; a
// --run-id report of that run still fails.
func TestOneUnreadableRunDoesNotFailUsage(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	runUsageFixture(t, store, base, "good", "20261214-good", []model.QueuedCommand{
		{ID: "a", Command: []string{"python", "train.py"}},
	}, map[string][]attemptFixture{
		"a": {{number: 0, start: now.Add(-2 * time.Hour), finish: now.Add(-time.Hour), exitCode: 0}},
	})
	runUsageFixture(t, store, base, "bad", "20261214-bad", []model.QueuedCommand{
		{ID: "b", Command: []string{"python", "train.py"}},
	}, map[string][]attemptFixture{
		"b": {{number: 0, start: now.Add(-2 * time.Hour), finish: now.Add(-time.Hour), exitCode: 0}},
	})
	badCommands := filepath.Join(base, "projects", "bad", "runs", "20261214-bad", "commands.json")
	if err := os.WriteFile(badCommands, []byte(`{"commands":[{"id":"b","command":["python","train.py"],"tags":["idea=I-16"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	scopes := []Scope{{BaseDir: base, Projects: []string{"bad", "good"}}}

	report, err := Collect(store, scopes, Window{Since: 30 * 24 * time.Hour, Text: "30d", Now: now}, Options{By: []string{"script"}, Estimate: true, Attempts: true})
	if err != nil {
		t.Fatalf("one unreadable run failed the report: %v", err)
	}
	if report.Total.Attempts != 1 || len(report.Groups) != 1 || len(report.Groups[0].AttemptList) != 1 || report.Groups[0].AttemptList[0].Project != "good" {
		t.Errorf("report = %+v, want the good run's one attempt", report)
	}
	if report.Groups[0].Estimate == nil || report.Groups[0].Estimate.Samples != 1 {
		t.Errorf("estimate = %+v, want one sample from the good run", report.Groups[0].Estimate)
	}
	if len(report.UnreadableRuns) != 1 {
		t.Fatalf("unreadable runs = %+v, want the bad run once", report.UnreadableRuns)
	}
	unreadable := report.UnreadableRuns[0]
	if unreadable.BaseDir != base || unreadable.Project != "bad" || unreadable.RunID != "20261214-bad" || !strings.Contains(unreadable.Error, "tags") {
		t.Errorf("unreadable run = %+v, want the bad run with the tags error", unreadable)
	}
	warned := false
	for _, warning := range report.Warnings {
		warned = warned || (strings.Contains(warning, "left out") && strings.Contains(warning, "20261214-bad") && strings.Contains(warning, base))
	}
	if !warned {
		t.Errorf("warnings = %q, want one naming the bad run and its state directory", report.Warnings)
	}

	if _, err := Collect(store, scopes, Window{Now: now, RunID: "20261214-bad", WholeRun: true}, Options{By: []string{"job-id"}}); err == nil || !strings.Contains(err.Error(), "tags") {
		t.Errorf("a report of the unreadable run alone = %v, want its read error", err)
	}

	history, err := LoadHistory(store, scopes)
	if err != nil {
		t.Fatalf("one unreadable run failed the history: %v", err)
	}
	if runs := history.UnreadableRuns(); len(runs) != 1 || runs[0].RunID != "20261214-bad" {
		t.Errorf("history unreadable runs = %+v, want the bad run", runs)
	}
}
