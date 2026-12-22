package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// A run that finishes while machineRun reads it reads as running or as
// finished, never as unknown: the lock must be read before the summary.
func TestMachineRunReadsARunFinishingBetweenItsReads(t *testing.T) {
	const runID = "20261222-120000-12345678"
	paths := writeListsDetachedRun(t, runID, model.RunClientModeAsync, model.RunClientReasonAsync)
	runDir := filepath.Join(paths.RunsDir, runID)
	if err := writeJSON(filepath.Join(runDir, "commands.json"), model.Queue{}); err != nil {
		t.Fatal(err)
	}
	finish := func() {
		now := time.Now()
		if err := writeJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{
			RunID: runID, Status: "finished", ExitCode: 0,
			StartedAt: now.Add(-time.Second).Format(time.RFC3339Nano), FinishedAt: now.Format(time.RFC3339Nano),
		}); err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(paths.MetaFile, model.Meta{Phase: "finished", LastRunID: runID}); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(paths.LockFile); err != nil {
			t.Fatal(err)
		}
	}
	old := machineRunBetweenReads
	machineRunBetweenReads = finish
	t.Cleanup(func() { machineRunBetweenReads = old })
	run, err := machineRun(paths, runID, true)
	if err != nil {
		t.Fatal(err)
	}
	if run.State != "running" && run.State != "succeeded" {
		t.Fatalf("state = %q; want running or succeeded", run.State)
	}
}
