package projectrun

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

// TestRunRecordsAFailureAfterAcceptance checks that a run whose execution
// fails after Begin accepted it, here because its source run disappeared,
// is finished with a summary that records the error, that the jobs it was
// to execute read as not started (unfinished) with that cause, and that Run
// returns the error and tells the observer and ExecutionEnded.
func TestRunRecordsAFailureAfterAcceptance(t *testing.T) {
	runner, paths := testRunner(t)
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"true"}}}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	if err := runner.Begin(paths, Start{RunID: "run-1", CWD: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	var ended error
	endedCalled := false
	runner.ExecutionEnded = func(_ state.ProjectPaths, err error) { ended, endedCalled = err, true }
	var observed string
	code, err := runner.Run(paths, Options{RunID: "run-1", Selection: "failed", SourceRunID: "missing-run"}, Observer{
		RunFailed: func(message string) { observed = message },
	})
	var failure *ExecutionError
	if code != 1 || !errors.As(err, &failure) || !strings.Contains(err.Error(), "missing-run") {
		t.Fatalf("Run = %d, %v; want exit 1 and the run's failure", code, err)
	}
	if !endedCalled || ended == nil || !strings.Contains(observed, "missing-run") {
		t.Fatalf("ExecutionEnded error = %v (called %v), observer = %q; want the failure", ended, endedCalled, observed)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	summary, err := state.LoadRunSummary(filepath.Join(runDir, "summary.json"))
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if summary.ExitCode != 1 || summary.Status != model.StatusFailed || !strings.Contains(summary.Error, `origin run "missing-run"`) || len(summary.Results) != 0 {
		t.Fatalf("summary = %+v; want a failed run with the error and no results", summary)
	}
	if phase, err := project.RunPhaseOf(paths, "run-1"); err != nil || phase == project.RunPhaseRunning || phase == project.RunPhaseInterrupted {
		t.Fatalf("run phase = %v, %v; want finished", phase, err)
	}
	jobDir, err := state.LatestAttemptJobDir(runDir, "job-1")
	if err != nil {
		t.Fatal(err)
	}
	job := jobstatus.ReadJob(runner.Store, jobDir, model.JobResult{}, false)
	if job.Finished() || job.DisplayStatus(model.JobSpec{ID: "job-1"}) != jobstatus.StatusNotStarted || !strings.Contains(job.NotStarted, "missing-run") {
		t.Fatalf("job = finished %v, status %q, cause %q; want not started with the run's error", job.Finished(), job.DisplayStatus(model.JobSpec{ID: "job-1"}), job.NotStarted)
	}
}

// TestRunFailureMessageIsOneBoundedLine checks the recorded run-level error
// drops control characters and newlines and is bounded.
func TestRunFailureMessageIsOneBoundedLine(t *testing.T) {
	message := runFailureMessage(errors.New("bad\x1b[31m\nline\t" + strings.Repeat("é", 5000)))
	if strings.ContainsAny(message, "\x1b\n\t") || !strings.HasPrefix(message, "bad line ") || len(message) > runFailureLimit || !strings.HasSuffix(message, "…") {
		t.Fatalf("message = %q", message[:40])
	}
}
