package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

// LoadRunSummaryHead reads a summary's run facts without its per-job
// results, and rejects a summary from a newer rotari as LoadRunSummary does.
func TestLoadRunSummaryHead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "summary.json")
	summary := model.RunSummary{RunID: "run-1", RunName: "sweep", Status: "failed", StartedAt: "a", FinishedAt: "b", ExitCode: 3,
		Results: []model.JobResult{{ID: "job-1", ExitCode: 3}}}
	if err := WriteJSON(path, summary); err != nil {
		t.Fatal(err)
	}
	head, err := LoadRunSummaryHead(path)
	if err != nil {
		t.Fatal(err)
	}
	if head.RunID != "run-1" || head.RunName != "sweep" || head.Status != "failed" || head.StartedAt != "a" || head.FinishedAt != "b" || head.ExitCode != 3 || head.Results != nil {
		t.Fatalf("head = %+v", head)
	}
	if err := os.WriteFile(path, []byte(`{"state_version":999999,"run_id":"run-1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRunSummaryHead(path); err == nil || !strings.Contains(err.Error(), "upgrade") {
		t.Fatalf("newer summary error = %v, want one asking to upgrade", err)
	}
	// The head is read without the results after it, so a large results
	// list costs nothing; what precedes them is still checked.
	if err := os.WriteFile(path, []byte(`{"state_version":1,"run_id":"run-2","unknown":[1,{"a":2}],"finished_at":"c","results":[not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if head, err := LoadRunSummaryHead(path); err != nil || head.RunID != "run-2" || head.FinishedAt != "c" {
		t.Fatalf("head before unreadable results = %+v, %v", head, err)
	}
	for _, text := range []string{`{"run_id":"run-3","status":`, `{"run_id":3}`, `[]`} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRunSummaryHead(path); !errors.Is(err, ErrInvalidJSON) {
			t.Fatalf("head of %s: error = %v, want ErrInvalidJSON", text, err)
		}
	}
}

// LoadRunSummaryHead stops at the results, so they must be the last member
// of every summary rotari writes.
func TestRunSummaryWritesResultsLast(t *testing.T) {
	path := filepath.Join(t.TempDir(), "summary.json")
	summary := model.RunSummary{RunID: "r", RunName: "n", Status: "failed", StartedAt: "a", FinishedAt: "b", ExitCode: 1, Error: "e",
		Results: []model.JobResult{{ID: "job"}}}
	if err := WriteJSON(path, summary); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		t.Fatal(err)
	}
	results := strings.Index(string(data), `"results"`)
	for name := range members {
		if name != "results" && strings.Index(string(data), `"`+name+`"`) > results {
			t.Fatalf("summary member %q follows its results:\n%s", name, data)
		}
	}
	if len(members) != reflect.TypeOf(summary).NumField() {
		t.Fatalf("summary members = %d, want every RunSummary field:\n%s", len(members), data)
	}
}
