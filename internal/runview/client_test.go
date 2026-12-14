package runview

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/attachment"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestClientStatusSeparatesModeReasonAndLiveness(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	runID := "20261009-120000-12345678"
	runDir := filepath.Join(paths.RunsDir, runID)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "running", LastRunID: runID}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.LockFile, model.LockInfo{PID: os.Getpid(), RunID: runID, Host: host, ClientAttached: true}); err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(0o700, 0o600)
	if err := state.WriteRunClientStatus(store, runDir, model.RunClientStatus{Mode: model.RunClientModeSync, State: model.RunClientAttached}); err != nil {
		t.Fatal(err)
	}
	status, err := ClientStatus(paths, runID)
	if err != nil || ClientStatusLabel(status) != "attached" {
		t.Fatalf("active status = %+v, %v; want attached", status, err)
	}
	if err := state.WriteRunClientStatus(store, runDir, model.RunClientStatus{Mode: model.RunClientModeSync, State: model.RunClientDetached, Reason: model.RunClientReasonCtrlD}); err != nil {
		t.Fatal(err)
	}
	status, err = ClientStatus(paths, runID)
	if err != nil || ClientStatusLabel(status) != "detached (Ctrl-D)" {
		t.Fatalf("detached status = %+v, %v; want Ctrl-D reason", status, err)
	}
	if err := state.WriteJSON(paths.LockFile, model.LockInfo{PID: -1, RunID: runID, Host: host}); err != nil {
		t.Fatal(err)
	}
	status, err = ClientStatus(paths, runID)
	if err != nil || ClientStatusLabel(status) != "unknown (last detached by Ctrl-D)" {
		t.Fatalf("interrupted status = %+v, %v; want unknown with last transition", status, err)
	}
}

func TestClientStatusIncludesAttachedWaitersForAsyncRun(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	runID := "20261009-120000-12345678"
	runDir := filepath.Join(paths.RunsDir, runID)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "running", LastRunID: runID}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.LockFile, model.LockInfo{PID: os.Getpid(), RunID: runID, Host: host}); err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(0o700, 0o600)
	if err := state.WriteRunClientStatus(store, runDir, model.RunClientStatus{Mode: model.RunClientModeAsync, State: model.RunClientDetached, Reason: model.RunClientReasonAsync}); err != nil {
		t.Fatal(err)
	}
	if err := attachment.EnableRun(paths, runID); err != nil {
		t.Fatal(err)
	}
	session, err := attachment.Open(paths, runID, "waiter", "detach")
	if err != nil {
		t.Fatal(err)
	}
	status, err := ClientStatus(paths, runID)
	if err != nil || ClientStatusLabel(status) != "attached" {
		t.Fatalf("status with waiter = %+v, %v; want attached", status, err)
	}
	if err := session.Close(""); err != nil {
		t.Fatal(err)
	}
	status, err = ClientStatus(paths, runID)
	if err != nil || ClientStatusLabel(status) != "detached (async)" {
		t.Fatalf("status after waiter leaves = %+v, %v; want async launch history", status, err)
	}
}

func TestClientStatusLabelsAsyncSeparatelyFromCtrlD(t *testing.T) {
	async := model.RunClientStatus{Mode: model.RunClientModeAsync, State: model.RunClientDetached, Reason: model.RunClientReasonAsync}
	ctrlD := model.RunClientStatus{Mode: model.RunClientModeSync, State: model.RunClientDetached, Reason: model.RunClientReasonCtrlD}
	if got := ClientStatusLabel(async); got != "detached (async)" {
		t.Fatalf("async label = %q", got)
	}
	if got := ClientStatusLabel(ctrlD); got != "detached (Ctrl-D)" {
		t.Fatalf("Ctrl-D label = %q", got)
	}
}

func TestRunLifecycleLabelReportsCancelledRuns(t *testing.T) {
	paths, err := state.ResolveProjectPaths(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	for runID, status := range map[string]string{"run-cancelled": model.StatusCancelled, "run-failed": "failed", "run-finished": "finished"} {
		exitCode := 1
		if status == "finished" {
			exitCode = 0
		}
		if err := state.WriteJSON(filepath.Join(paths.RunsDir, runID, "summary.json"), model.RunSummary{RunID: runID, Status: status, ExitCode: exitCode}); err != nil {
			t.Fatal(err)
		}
		got, err := RunLifecycleLabel(paths, runID)
		if err != nil || got != status {
			t.Errorf("RunLifecycleLabel(%s) = %q, %v; want %q", runID, got, err, status)
		}
	}
}

func TestUnknownClientLabelHandlesEdgeCases(t *testing.T) {
	// Test unknownClientLabel with various RunClientStatus inputs
	cases := []struct {
		name   string
		status model.RunClientStatus
	}{
		{"attached", model.RunClientStatus{State: model.RunClientAttached}},
		{"detached", model.RunClientStatus{State: model.RunClientDetached, Reason: model.RunClientReasonCtrlD}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := unknownClientLabel(tc.status)
			// Just verify this doesn't panic
			_ = result
		})
	}
}

func TestDetachedClientLabelHandlesEdgeCases(t *testing.T) {
	// Test detachedClientLabel behavior with different statuses
	cases := []struct {
		name   string
		status model.RunClientStatus
	}{
		{"async", model.RunClientStatus{Mode: model.RunClientModeAsync, Reason: model.RunClientReasonAsync}},
		{"ctrlD", model.RunClientStatus{Mode: model.RunClientModeSync, Reason: model.RunClientReasonCtrlD}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := detachedClientLabel(tc.status)
			if result == "" {
				t.Fatal("detachedClientLabel returned empty string")
			}
		})
	}
}

func TestActiveClientStatusHandlesErrors(t *testing.T) {
	// Test activeClientStatus with status that should remain unchanged
	paths, err := state.ResolveProjectPaths(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}

	// Create a status that won't trigger attachment checks
	status := model.RunClientStatus{State: model.RunClientDetached, Reason: model.RunClientReasonCtrlD}
	result, resultErr := activeClientStatus(paths, "nonexistent-run", status, nil)
	
	// Just verify this doesn't panic and returns something
	if resultErr != nil {
		t.Fatalf("activeClientStatus failed: %v", resultErr)
	}
	if result.Reason != model.RunClientReasonCtrlD {
		t.Fatalf("activeClientStatus changed reason: %v", result.Reason)
	}
}
