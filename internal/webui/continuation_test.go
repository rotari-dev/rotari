package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/projectrun"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
)

func continuableProject(t *testing.T) (string, stateinternal.ProjectPaths, stateinternal.Store) {
	t.Helper()
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ProjectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	store := stateinternal.NewStore(0o755, 0o644)
	runner := projectrun.Runner{Store: store, Executors: executor.NewRegistry(store, nil)}
	snapshot := model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"true"}}}}
	if err := runner.Begin(paths, projectrun.Start{RunID: "run-1", Snapshot: &snapshot}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	context, err := stateinternal.LoadContext(store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.PID = 2147483647
	context.Coordinator.ProcessStart = "not-the-current-process"
	if err := stateinternal.SaveContext(store, runDir, context); err != nil {
		t.Fatal(err)
	}
	return baseDir, paths, store
}

func continueRequest(t *testing.T, handler http.Handler, method, target string, body any) (int, webContinueResult, string) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(method, target, reader))
	var result webContinueResult
	_ = json.Unmarshal(recorder.Body.Bytes(), &result)
	return recorder.Code, result, recorder.Body.String()
}

func TestWebContinuePreviewAndApplyUseSharedAssessment(t *testing.T) {
	baseDir, _, _ := continuableProject(t)
	var received serverinternal.Request
	options := testOptions(baseDir, true)
	options.ContinueRun = func(_ stateinternal.ProjectPaths, request serverinternal.Request) (serverinternal.Response, error) {
		received = request
		return serverinternal.Response{OK: true, RunID: request.ContinueRunID}, nil
	}
	handler := Handler(options)

	code, preview, body := continueRequest(t, handler, http.MethodGet, "/api/continue?project_name=demo&run_id=run-1", nil)
	if code != http.StatusOK || !preview.Allowed || preview.RunID != "run-1" || preview.Revision == "" {
		t.Fatalf("preview = %d %s", code, body)
	}

	readOnly := testOptions(baseDir, false)
	if code, _, body := continueRequest(t, Handler(readOnly), http.MethodPost, "/api/continue", map[string]any{
		"project_name": "demo", "run_id": "run-1", "if_revision": preview.Revision,
	}); code != http.StatusForbidden {
		t.Fatalf("read-only apply = %d %s", code, body)
	}
	if code, result, body := continueRequest(t, handler, http.MethodPost, "/api/continue", map[string]any{
		"project_name": "demo", "run_id": "run-1", "if_revision": "stale",
	}); code != http.StatusConflict || result.Applied {
		t.Fatalf("stale apply = %d %s", code, body)
	}
	if received.ContinueRunID != "" {
		t.Fatalf("stale apply called supervisor: %+v", received)
	}

	code, applied, body := continueRequest(t, handler, http.MethodPost, "/api/continue", map[string]any{
		"project_name": "demo", "run_id": "run-1", "if_revision": preview.Revision,
		"accept_environment_change": true,
	})
	if code != http.StatusOK || !applied.Applied || received.ContinueRunID != "run-1" ||
		received.ExpectedRecoveryRevision != preview.Revision || !received.Async ||
		received.DisconnectAction != serverinternal.DisconnectActionDetach || !received.AcceptEnvironmentChange {
		t.Fatalf("apply = %d %s; request = %+v", code, body, received)
	}
}

func TestWebContinueReportsRefusalAndRequiresPreviewRevision(t *testing.T) {
	baseDir, _ := interruptedProject(t)
	handler := Handler(testOptions(baseDir, true))
	if code, _, body := continueRequest(t, handler, http.MethodPost, "/api/continue", map[string]any{
		"project_name": "demo", "run_id": "run-1",
	}); code != http.StatusBadRequest {
		t.Fatalf("apply without revision = %d %s", code, body)
	}

	baseDir, paths, store := continuableProject(t)
	runDir := filepath.Join(paths.RunsDir, "run-1")
	context, err := stateinternal.LoadContext(store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.PID = os.Getpid()
	context.Coordinator.ProcessStart = stateinternal.ProcessStart(os.Getpid())
	if err := stateinternal.SaveContext(store, runDir, context); err != nil {
		t.Fatal(err)
	}
	handler = Handler(testOptions(baseDir, true))
	if code, preview, body := continueRequest(t, handler, http.MethodGet, "/api/continue?project_name=demo&run_id=run-1", nil); code != http.StatusOK || preview.Allowed || preview.RefusalCode != "coordinator_live" {
		t.Fatalf("live coordinator preview = %d %s", code, body)
	}
}
