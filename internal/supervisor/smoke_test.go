package supervisor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/server"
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
