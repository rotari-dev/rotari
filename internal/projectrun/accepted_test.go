package projectrun

import (
	"testing"

	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/model"

	"github.com/rotari-dev/rotari/internal/state"
)

// beginPlanned begins run start as the supervisor does: with the plan
// PlanRun accepts for request over the queue Begin takes.
func beginPlanned(t *testing.T, runner Runner, paths state.ProjectPaths, start Start, request PlanRequest) {
	t.Helper()
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if start.Snapshot != nil {
		queue = *start.Snapshot
	}
	if request.CWD == "" {
		request.CWD = start.CWD
	}
	planned, err := runner.PlanRun(paths, queue, request)
	if err != nil {
		t.Fatalf("plan run %s: %v", start.RunID, err)
	}
	start.Plan = &planned
	if err := runner.Begin(paths, start); err != nil {
		t.Fatal(err)
	}
}

// beginSelected begins run start with the selection PlanRun would plan
// for it, without PlanRun's checks, for a test whose executors PlanRun
// does not know.
func beginSelected(t *testing.T, runner Runner, paths state.ProjectPaths, start Start) {
	t.Helper()
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := runner.PlanSelection(paths, queue, "queue", "", nil, model.CommandSelector{}, jobfilter.Filter{}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	start.Plan = &PlannedRun{Queue: queue, Plan: plan}
	if err := runner.Begin(paths, start); err != nil {
		t.Fatal(err)
	}
}
