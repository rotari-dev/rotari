package supervisor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/smoke"
)

func TestStartThenRunExplainsAProjectChangedDuringTheTrial(t *testing.T) {
	refusal := fmt.Sprintf("%v: planned on a, now b; preview the change again", project.ErrRevisionChanged)
	ops := Operations{StartThenRun: func(server.Request) (server.Response, error) {
		return server.Response{OK: false, Message: refusal}, nil
	}}
	runID, message := ops.startThenRun(server.Request{QueueName: "exp"})
	if runID != "" || !strings.Contains(message, `project "exp" changed while the smoke run ran`) || !strings.Contains(message, "rotari run --smoke --then-run again") || strings.Contains(message, "preview") {
		t.Fatalf("startThenRun = %q, %q", runID, message)
	}

	ops.StartThenRun = func(server.Request) (server.Response, error) {
		return server.Response{OK: false, Message: "queue is empty"}, nil
	}
	if _, message := ops.startThenRun(server.Request{QueueName: "exp"}); message != "queue is empty" {
		t.Fatalf("another refusal is reported as given: %q", message)
	}
}

// TestSmokeTrialWhoseRunFailedIsNotJudged checks that a smoke run whose
// execution failed after acceptance fails its trial without judging its
// jobs, so then_run starts no real run.
func TestSmokeTrialWhoseRunFailedIsNotJudged(t *testing.T) {
	ops, paths := progressTestOperations(t)
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	started := false
	ops.StartThenRun = func(server.Request) (server.Response, error) {
		started = true
		return server.Response{OK: true, RunID: "real"}, nil
	}
	trial := &smokeTrial{request: smoke.Request{Project: "demo", ThenRun: true}}
	ops.judgeSmoke(paths, projectrun.Options{RunID: "run-1"}, trial, errors.New("source run vanished"))
	record, err := smoke.ReadRecord(runDir)
	if err != nil || record == nil {
		t.Fatalf("record = %+v, %v", record, err)
	}
	if record.Passed || !strings.Contains(record.Error, "source run vanished") || record.ThenRunID != "" || started {
		t.Fatalf("record = %+v, then-run started %v; want a failed trial without a real run", record, started)
	}
}
