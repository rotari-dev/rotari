package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/projectrun"
	runcontract "github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestContinueDryRunPreviewsUndispatchedWorkWithoutMutation(t *testing.T) {
	t.Setenv("ROTARI_MASTERDIR", t.TempDir())
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ProjectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "job", Command: []string{"true"}}}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	runner := projectRunner()
	if err := runner.Begin(paths, projectrun.Start{
		RunID: "run-1", Options: projectrun.Options{EnvMode: model.EnvModeNone},
		Environment: &model.RunEnvironment{Mode: model.EnvModeNone},
		Plan:        &projectrun.PlannedRun{Queue: queue, Plan: runcontract.Plan{Execute: map[string]bool{"job": true}}},
	}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.ProcessStart = "not-the-current-process"
	if err := state.SaveContext(runner.Store, runDir, context); err != nil {
		t.Fatal(err)
	}
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	owner.ProcessStart = "not-the-current-process"
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}
	lockPath, err := state.RunLockPath(paths, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock.PID = -1
	if err := state.WriteJSON(lockPath, lock); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	if code := captureShowStdout(t, &output, func() int {
		return cmdContinue([]string{"--basedir", baseDir, "--project-name", "demo", "--run-id", "run-1", "--dry-run", "--json"})
	}); code != 0 {
		t.Fatalf("cmdContinue exit = %d, output = %q", code, output.String())
	}
	var preview continuationPreview
	if err := json.Unmarshal(output.Bytes(), &preview); err != nil {
		t.Fatalf("decode continuation preview %q: %v", output.String(), err)
	}
	if !preview.Allowed || preview.Actions.Dispatch != 1 || preview.Actions.Uncertain != 0 {
		t.Fatalf("continuation preview = %+v", preview)
	}
	owner, err = runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil || owner.Generation != 0 {
		t.Fatalf("dry run changed ownership to %+v: %v", owner, err)
	}
	context, err = state.LoadContext(runner.Store, runDir)
	if err != nil || context.Recovery != nil {
		t.Fatalf("dry run changed recovery context to %+v: %v", context.Recovery, err)
	}
}
