package supervisor

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
)

// TestRunWarningsAreJournaledAndCounted checks that the runner's warnings
// go into the run's progress journal and to an attached client, that a
// warning another writer journals (state.AppendRunWarning) counts too, and
// that server.log gets only the run's warning count.
func TestRunWarningsAreJournaledAndCounted(t *testing.T) {
	ops, paths := progressTestOperations(t)
	var logs []string
	ops.Logf = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var forwarded []server.Response
	stream := ops.progressStream(server.Request{QueueName: "demo"}, startedRun{paths: paths, runID: "run-1"}, func(response server.Response) {
		forwarded = append(forwarded, response)
	})
	stream.warnf("failed to record final result for job %s: %v", "j1", "disk full\x1b[2J")
	if err := state.AppendRunWarning(paths, "run-1", "webhook delivery failed"); err != nil {
		t.Fatal(err)
	}
	if len(forwarded) != 2 || forwarded[1].Level != model.ProgressLevelWarning || forwarded[1].Message != "WARNING: failed to record final result for job j1: disk full[2J" {
		t.Fatalf("forwarded = %+v; want the start, then the warning", forwarded)
	}
	warnings, err := state.ReadRunWarnings(runDir, 5)
	if err != nil || warnings.Count != 2 || warnings.Recent[1] != "webhook delivery failed" {
		t.Fatalf("journal warnings = %+v, %v", warnings, err)
	}
	if len(logs) != 0 {
		t.Fatalf("server.log got the warnings themselves: %q", logs)
	}
	ops.logRunEnd("run-1", stream)
	if len(logs) != 1 || !strings.Contains(logs[0], "run run-1 ended with 2 warning(s)") {
		t.Fatalf("server.log = %q; want one line with the warning count", logs)
	}
}

// TestRunWarningsGoToServerLogWithoutAJournal checks that with its journal
// disabled, a run's warnings go to server.log with the run ID instead.
func TestRunWarningsGoToServerLogWithoutAJournal(t *testing.T) {
	ops, paths := progressTestOperations(t)
	var logs []string
	ops.Logf = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
	stream := ops.progressStream(server.Request{QueueName: "demo"}, startedRun{paths: paths, runID: "run-1", progressJobIDCollision: true}, nil)
	stream.warnf("failed to cancel job %s", "j1")
	ops.logRunEnd("run-1", stream)
	want := []string{"progress journal disabled", "run run-1 WARNING: failed to cancel job j1", "run run-1 ended with 1 warning(s)"}
	if len(logs) != len(want) {
		t.Fatalf("server.log = %q", logs)
	}
	for index, text := range want {
		if !strings.Contains(logs[index], text) {
			t.Fatalf("server.log line %d = %q, want %q", index, logs[index], text)
		}
	}
}

// TestSupervisorPanicIsLoggedWithItsRun checks that a panic while a run
// executes is written to server.log with the run ID, then still ends the
// supervisor.
func TestSupervisorPanicIsLoggedWithItsRun(t *testing.T) {
	ops, paths := progressTestOperations(t)
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"true"}}}}); err != nil {
		t.Fatal(err)
	}
	var logs []string
	ops.Logf = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
	started, err := ops.beginRun(server.Request{QueueName: "demo", LocalConcurrency: 1, CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	started.runner.ExecutionEnded = func(state.ProjectPaths, error) { panic("boom") }
	recovered := func() (recovered any) {
		defer func() { recovered = recover() }()
		_, _ = ops.runWithAttachmentMonitor(started.runner, started.paths, started.runID, started.options, projectrun.Observer{})
		return nil
	}()
	if recovered != "boom" {
		t.Fatalf("recovered %v; want the panic to continue", recovered)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "run run-1: supervisor panic: boom") || !strings.Contains(logs[0], "goroutine") {
		t.Fatalf("server.log = %q; want the panic with the run and its stack", logs)
	}
}

// panickingExecutor panics in the dispatcher goroutine that submits a job.
type panickingExecutor struct{ executor.JobExecutor }

func (panickingExecutor) Submit(string, model.JobSpec, []string) (executor.JobHandle, error) {
	panic("submit exploded")
}

// TestDispatcherPanicIsLoggedWhicheverWayTheRunBegan checks that a panic in
// a dispatcher goroutine is written to server.log with the run ID by the step
// new and continued runs share, given a runner that has no handler of its
// own, as a continuation's. Logf ends the goroutine here, so that the panic
// does not end the test.
func TestDispatcherPanicIsLoggedWhicheverWayTheRunBegan(t *testing.T) {
	ops, paths := progressTestOperations(t)
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"true"}}}}); err != nil {
		t.Fatal(err)
	}
	logs := make(chan string, 1)
	ops.Logf = func(format string, args ...any) {
		logs <- fmt.Sprintf(format, args...)
		runtime.Goexit()
	}
	started, err := ops.beginRun(server.Request{QueueName: "demo", LocalConcurrency: 1, CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	runner := started.runner
	runner.Panicked = nil
	runner.Executors = executor.Registry{"local": panickingExecutor{runner.Executors["local"]}}
	go func() {
		_, _ = ops.runWithAttachmentMonitor(runner, started.paths, started.runID, started.options, projectrun.Observer{})
	}()
	select {
	case line := <-logs:
		if !strings.Contains(line, "run run-1: supervisor panic in a dispatcher goroutine: submit exploded") || !strings.Contains(line, "goroutine") {
			t.Fatalf("server.log = %q; want the panic with the run and its stack", line)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the panic was not logged")
	}
}

// beginAndRun records and runs runID of paths' queue directly, with the plan
// PlanRun accepts for it, as a source run for a test.
func beginAndRun(t *testing.T, runner projectrun.Runner, paths state.ProjectPaths, runID string) int {
	t.Helper()
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	planned, err := runner.PlanRun(paths, queue, projectrun.PlanRequest{CWD: cwd})
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Begin(paths, projectrun.Start{RunID: runID, CWD: cwd, Plan: &planned}); err != nil {
		t.Fatal(err)
	}
	code, err := runner.Run(paths, projectrun.Options{RunID: runID, LocalConcurrency: 1, EnvMode: model.EnvModeNone}, projectrun.Observer{})
	if err != nil {
		t.Fatalf("run %s: %v", runID, err)
	}
	return code
}
