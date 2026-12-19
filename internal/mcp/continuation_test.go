package mcp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestContinueToolsPreviewAndStartAtRevision(t *testing.T) {
	masterDir, baseDir := t.TempDir(), t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ProjectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	runner := projectrun.Runner{Store: store, Executors: executor.NewRegistry(store, nil)}
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "job", Command: []string{"true"}}}}
	if err := runner.Begin(paths, projectrun.Start{
		RunID: "run-1", Options: projectrun.Options{EnvMode: model.EnvModeNone},
		Environment: &model.RunEnvironment{Mode: model.EnvModeNone},
		Plan:        &projectrun.PlannedRun{Queue: queue, Plan: run.Plan{Execute: map[string]bool{"job": true}}},
	}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := state.WriteJSON(filepath.Join(runDir, "commands.json"), queue); err != nil {
		t.Fatal(err)
	}
	context, err := state.LoadContext(store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.ProcessStart = "not-the-current-process"
	if err := state.SaveContext(store, runDir, context); err != nil {
		t.Fatal(err)
	}
	owner, err := store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	owner.ProcessStart = "not-the-current-process"
	if err := store.SaveCoordinatorOwnership(runDir, owner); err != nil {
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
	if err := basedirregistry.Open(masterDir).Register(baseDir); err != nil {
		t.Fatal(err)
	}

	var requests []server.Request
	tools := writeTools{masterDir: masterDir, options: Options{
		StartRun: func(_ state.ProjectPaths, request server.Request) (server.Response, error) {
			requests = append(requests, request)
			return server.Response{OK: true, RunID: request.ContinueRunID}, nil
		},
	}}
	input := ContinueInput{
		BaseDirRef: basedirregistry.Ref(baseDir), Project: "demo", RunID: "run-1",
	}
	preview, err := tools.previewContinue(input)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Allowed || preview.Actions.Dispatch != 1 || preview.Revision == "" {
		t.Fatalf("continue preview = %+v", preview)
	}
	output, err := tools.continueRun(ApplyContinueInput{ContinueInput: input, IfRevision: preview.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if output.RunID != "run-1" || len(requests) != 1 {
		t.Fatalf("continue = %+v, requests = %+v", output, requests)
	}
	request := requests[0]
	if !request.Async || request.ContinueRunID != "run-1" || request.ExpectedRecoveryRevision != preview.Revision {
		t.Fatalf("continuation request = %+v", request)
	}
}
