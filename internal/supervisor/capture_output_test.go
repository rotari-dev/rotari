package supervisor

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
)

// TestRunCapturesOutputOnceAccepted checks that an accepted run moves the
// supervisor's output to its run directory, and that a log that cannot be
// opened or a job whose ID is the log's name leaves the output discarded,
// says so in server.log, and lets the run succeed.
func TestRunCapturesOutputOnceAccepted(t *testing.T) {
	for _, test := range []struct {
		name, jobID string
		fail        error
		captured    bool
		log         string
	}{
		{name: "accepted", jobID: "job", captured: true},
		{name: "open fails", jobID: "job", fail: errors.New("disk full"), captured: true, log: "run run-1 coordinator log failed: disk full"},
		{name: "job ID collision", jobID: state.CoordinatorLogFileName, log: "coordinator log disabled: job ID " + state.CoordinatorLogFileName},
	} {
		t.Run(test.name, func(t *testing.T) {
			ops, paths := progressTestOperations(t)
			if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: test.jobID, Command: []string{"true"}}}}); err != nil {
				t.Fatal(err)
			}
			var captured []string
			ops.CaptureOutput = func(runDir string) error {
				captured = append(captured, runDir)
				return test.fail
			}
			var logs []string
			ops.Logf = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
			if _, code, err := ops.Run(server.Request{QueueName: "demo", LocalConcurrency: 1, CWD: t.TempDir()}, nil); err != nil || code != 0 {
				t.Fatalf("Run = %d, %v", code, err)
			}
			runDir := filepath.Join(paths.RunsDir, "run-1")
			if test.captured != (len(captured) == 1 && captured[0] == runDir) || (!test.captured && len(captured) != 0) {
				t.Fatalf("CaptureOutput calls = %v, want captured=%t in %s", captured, test.captured, runDir)
			}
			if test.log == "" && len(logs) != 0 || test.log != "" && (len(logs) != 1 || !strings.Contains(logs[0], test.log) || !strings.Contains(logs[0], "output is discarded")) {
				t.Fatalf("server.log events = %q, want %q", logs, test.log)
			}
		})
	}
}
