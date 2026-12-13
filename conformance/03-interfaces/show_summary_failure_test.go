package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestShowExplainsLatestAttemptFailureRecordedOnlyInSummary(t *testing.T) {
	covers(t, "CLI-36")
	e := support.NewEnv(t)
	const project = "summary-failure"
	job := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--log-mode", "separate", "--", "true"))
	e.MustRotari("run", "-p", project, "--quiet")
	runID := e.LastRunID(project)

	runDir := filepath.Join(e.Base, "projects", project, "runs", runID)
	attempts, err := filepath.Glob(filepath.Join(runDir, job, "attempts", "*"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("attempts of %s: %v, %v", job, attempts, err)
	}
	summaryPath := filepath.Join(runDir, "summary.json")
	data, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	var summary map[string]json.RawMessage
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	var results []map[string]any
	if err := json.Unmarshal(summary["results"], &results); err != nil || len(results) != 1 {
		t.Fatalf("summary results: %v, %v", err, results)
	}
	results[0]["exit_code"] = 1
	results[0]["error"] = "scheduler submission failed"
	if summary["results"], err = json.Marshal(results); err != nil {
		t.Fatal(err)
	}
	if data, err = json.Marshal(summary); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(summaryPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"status", "status.json"} {
		if err := os.Remove(filepath.Join(attempts[0], name)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}

	output := e.MustRotari("show", "-p", project, "--run-id", runID, "-j", job, "--no-pager").Stdout
	attemptsStart := strings.Index(output, "Attempts:\n")
	executorStart := strings.Index(output, "Executor:")
	if attemptsStart < 0 || executorStart <= attemptsStart {
		t.Fatalf("show -j output has no Attempts table:\n%s", output)
	}
	attemptsTable := output[attemptsStart:executorStart]
	if !strings.Contains(attemptsTable, "failed") || strings.Contains(attemptsTable, "unknown") {
		t.Fatalf("Attempts table does not show the summary failure:\n%s", attemptsTable)
	}
	for _, want := range []string{
		"Status: 1 (scheduler submission failed)",
		"(No stdout log: scheduler submission failed)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("show -j output does not contain %q:\n%s", want, output)
		}
	}
}
