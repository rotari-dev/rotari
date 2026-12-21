package supervisor

import (
	"github.com/rotari-dev/rotari/internal/jobcontrol"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/server"
)

// Operations performs the requests of the supervisor of Project in BaseDir.
type Operations struct {
	BaseDir string
	// Project is the only project this supervisor runs; empty accepts any,
	// for tests that drive Operations directly.
	Project    string
	Controller jobcontrol.Controller
	Runner     projectrun.Runner
	// NewRunID returns a fresh run ID.
	NewRunID func() string
	// StartThenRun starts, in its own supervisor, the real run a passed
	// smoke run asks for, and returns its acceptance. Nil refuses it.
	StartThenRun func(request server.Request) (server.Response, error)
	// Logf receives events, such as an async run that failed, that have no
	// client to report them to. Nil drops them.
	Logf func(format string, args ...any)
	// CaptureOutput, if set, sends the process's own standard output and
	// standard error to the coordinator log in an accepted run's directory,
	// so that a crash leaves its report with the run. Only a supervisor
	// process, which serves one run, sets it.
	CaptureOutput func(runDir string) error
}

var _ server.Operations = Operations{}

func (ops Operations) logf(format string, args ...any) {
	if ops.Logf != nil {
		ops.Logf(format, args...)
	}
}
