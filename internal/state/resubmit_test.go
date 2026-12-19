package state

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestResubmitRequestsAreAnsweredOnce(t *testing.T) {
	store := NewStore(0o700, 0o600)
	runDir := t.TempDir()
	if requests, errs, err := store.PendingResubmitRequests(runDir); err != nil || len(requests) != 0 || len(errs) != 0 {
		t.Fatalf("run without requests: %v, %v, %v", requests, errs, err)
	}
	first := model.ResubmitRequest{ID: "20260101-000000.000000001-1", JobIDs: []string{"a"}}
	second := model.ResubmitRequest{ID: "20260101-000000.000000002-1", JobIDs: []string{"b"}, Cancel: true}
	for _, request := range []model.ResubmitRequest{second, first} {
		if err := store.WriteResubmitRequest(runDir, request); err != nil {
			t.Fatal(err)
		}
	}
	requests, errs, err := store.PendingResubmitRequests(runDir)
	if err != nil || len(requests) != 2 || requests[0].ID != first.ID || requests[1].ID != second.ID || errs[0] != nil || errs[1] != nil {
		t.Fatalf("pending = %v, %v, %v", requests, errs, err)
	}
	response := model.ResubmitResponse{ID: first.ID, Targets: []model.ResubmitTarget{{JobID: "a", Action: model.ResubmitReopened}}}
	if err := store.WriteResubmitResponse(runDir, response); err != nil {
		t.Fatal(err)
	}
	if loaded, ok, err := store.LoadResubmitResponse(runDir, first.ID); err != nil || !ok || !reflect.DeepEqual(loaded, response) {
		t.Fatalf("LoadResubmitResponse = %v, %v, %v", loaded, ok, err)
	}
	if _, ok, err := store.LoadResubmitResponse(runDir, second.ID); err != nil || ok {
		t.Fatalf("unanswered request has a response: %v, %v", ok, err)
	}
	requests, _, err = store.PendingResubmitRequests(runDir)
	if err != nil || len(requests) != 1 || requests[0].ID != second.ID || !requests[0].Cancel {
		t.Fatalf("pending after an answer = %v, %v", requests, err)
	}
}

// A request file that does not decode, or names another ID, is returned
// with its error so the run can answer it.
func TestResubmitRequestThatCannotBeReadIsReturnedWithItsError(t *testing.T) {
	store := NewStore(0o700, 0o600)
	runDir := t.TempDir()
	dir := filepath.Join(runDir, ResubmitDirName, "requests")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(filepath.Join(dir, "renamed.json"), model.ResubmitRequest{ID: "other"}); err != nil {
		t.Fatal(err)
	}
	requests, errs, err := store.PendingResubmitRequests(runDir)
	if err != nil || len(requests) != 2 || errs[0] == nil || errs[1] == nil || requests[0].ID != "broken" || requests[1].ID != "renamed" {
		t.Fatalf("pending = %v, %v, %v", requests, errs, err)
	}
	for _, id := range []string{"", "../x", `a\b`} {
		if err := store.WriteResubmitRequest(runDir, model.ResubmitRequest{ID: id}); err == nil {
			t.Fatalf("WriteResubmitRequest accepted ID %q", id)
		}
	}
}

func TestResubmitPreviewIsInvisibleToOlderCoordinators(t *testing.T) {
	store := NewStore(0o700, 0o600)
	dir := t.TempDir()
	preview := model.ResubmitRequest{ID: "preview", JobIDs: []string{"a"}, Cancel: true, DryRun: true}
	if err := store.WriteResubmitRequest(dir, preview); err != nil {
		t.Fatal(err)
	}
	if files, err := filepath.Glob(filepath.Join(dir, ResubmitDirName, "requests", "*.json")); err != nil || len(files) > 0 {
		t.Fatalf("legacy coordinator would execute the preview: %v, %v", files, err)
	}
	requests, errs, err := store.PendingResubmitRequests(dir)
	if err != nil || !reflect.DeepEqual(requests, []model.ResubmitRequest{preview}) || errs[0] != nil {
		t.Fatalf("pending previews = %v, %v, %v", requests, errs, err)
	}
	if err := store.WriteResubmitResponse(dir, model.ResubmitResponse{ID: preview.ID}); err != nil {
		t.Fatal(err)
	}
	if err := RemoveResubmitPreview(dir, preview.ID); err != nil {
		t.Fatal(err)
	}
	if files, err := filepath.Glob(filepath.Join(dir, ResubmitDirName, "*", "*")); err != nil || len(files) > 0 {
		t.Fatalf("preview exchange not removed: %v, %v", files, err)
	}
}

func TestResubmitOptionsRoundTrip(t *testing.T) {
	store := NewStore(0o700, 0o600)
	runDir := t.TempDir()
	if options, err := store.LoadResubmitOptions(runDir); err != nil || len(options) != 0 {
		t.Fatalf("run without options: %v, %v", options, err)
	}
	want := map[string][]string{"train": {"--exclude=node12", "--mem=8G"}}
	if err := store.SaveResubmitOptions(runDir, want); err != nil {
		t.Fatal(err)
	}
	if options, err := store.LoadResubmitOptions(runDir); err != nil || !reflect.DeepEqual(options, want) {
		t.Fatalf("LoadResubmitOptions = %v, %v", options, err)
	}
	if err := os.WriteFile(filepath.Join(runDir, ResubmitOptionsFileName), []byte("["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadResubmitOptions(runDir); err == nil {
		t.Fatal("LoadResubmitOptions accepted a damaged file")
	}
}
