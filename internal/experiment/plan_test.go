package experiment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvaluationEvidence(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	file := func(name string) File {
		path := filepath.Join(dir, name)
		write(path, name)
		return File{path, fmt.Sprintf("%x", sha256.Sum256([]byte(name)))}
	}
	target := Target{"eval", "b39c148f6", file("input"), file("checkpoint"), file("eval"), filepath.Join(dir, "summary.json")}
	goal := filepath.Join(dir, "goal.json")
	const runID = "20261220-092854-4294b2c6"
	data, err := json.Marshal(Goal{runID, []Target{target}})
	if err != nil {
		t.Fatal(err)
	}
	write(goal, string(data))
	evidence, err := Inspect(goal)
	if err != nil {
		t.Fatal(err)
	}
	summary := fmt.Sprintf(`{"target":"eval","input_sha256":%q,"checkpoint_sha256":%q,"evaluation_sha256":%q,"complete":true,"score":0,"attempt_id":"att_%s-b39c148f6-0"}`,
		target.Input.SHA256, target.Checkpoint.SHA256, target.Evaluation.SHA256, runID)
	for _, invalid := range []string{
		summary[:len(summary)-1],
		strings.Replace(summary, `"score":0`, `"score":null`, 1),
		strings.Replace(summary, `"complete":true`, `"complete":false`, 1),
		strings.Replace(summary, target.Evaluation.SHA256, target.Input.SHA256, 1),
		strings.Replace(summary, "att_", "invalid_", 1),
	} {
		write(target.Summary, invalid)
		if row, err := target.Decide(nil, evidence); err != nil || row.Decision != Hold || row.SummarySHA256 == "" {
			t.Fatalf("invalid evidence %q: %+v, %v", invalid, row, err)
		}
	}
	write(target.Summary, summary)
	if row, err := target.Decide(nil, evidence); err != nil || row.Decision != Reuse || row.RunID != runID || row.AttemptID == "" {
		t.Fatalf("valid zero score and provenance: %+v, %v", row, err)
	}
	write(target.Checkpoint.Path, "replacement")
	if _, err := target.Decide(nil, evidence); err == nil || !strings.Contains(err.Error(), "changed during inspection") {
		t.Fatalf("used stale checkpoint inspection: %v", err)
	}
	if err := os.Remove(target.Checkpoint.Path); err != nil {
		t.Fatal(err)
	}
	evidence, err = Inspect(goal)
	if err != nil {
		t.Fatal(err)
	}
	if row, err := target.Decide(nil, evidence); err != nil || row.Decision != Hold || row.Reason != "checkpoint missing" {
		t.Fatalf("trusted a summary without its checkpoint: %+v, %v", row, err)
	}
}
