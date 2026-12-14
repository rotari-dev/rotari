package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestShowExplainsEmptySlurmLogs(t *testing.T) {
	covers(t, "CLI-36")
	e := support.NewEnv(t)
	const project = "empty-logs"
	job := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--log-mode", "separate", "--", "false"))
	e.RotariRun("run", "-p", project, "--quiet")
	dir := filepath.Join(e.Base, "projects", project, "runs", e.LastRunID(project), job, "attempts", lastAttemptID(t, e, project, job))
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("scheduler_status.json", `{"state":"timeout","slurm":{"job_id":"314","sacct":{"state":"timeout"}}}`)
	for _, args := range [][]string{{"-j", job}, {"--failed-logs"}, {"--logs", "--tail", "1"}} {
		out := e.MustRotari(append([]string{"show", "-p", project}, args...)...).Stdout
		for _, want := range []string{"Slurm job 314", "sacct=timeout", "scontrol show job 314", "StdOut", "StdErr", "sacct -j 314"} {
			if !strings.Contains(out, want) {
				t.Fatalf("%v lacks %q:\n%s", args, want, out)
			}
		}
	}
	if out := e.MustRotari("show", "-p", project, "-j", job, "--no-logs").Stdout; strings.Contains(out, "scontrol show job") {
		t.Errorf("--no-logs printed a log hint:\n%s", out)
	}
	write("stderr", "real error\n")
	for _, args := range [][]string{{"-j", job}, {"--failed-logs"}} {
		if out := e.MustRotari(append([]string{"show", "-p", project}, args...)...).Stdout; strings.Contains(out, "scontrol show job") {
			t.Errorf("%v: unexpected log hint:\n%s", args, out)
		}
	}
	write("output", "")
	write("scheduler_status.json", `{"state":"failed","slurm":{"job_id":"315_7"}}`)
	out := e.MustRotari("show", "-p", project, "-j", job).Stdout
	if !strings.Contains(out, "Slurm job 315_7") || !strings.Contains(out, "/dev/null") {
		t.Errorf("missing native array log explanation:\n%s", out)
	}
	write("scheduler_status.json", `{"state":"failed","slurm":{"job_id":"315; echo invalid"}}`)
	if out := e.MustRotari("show", "-p", project, "-j", job).Stdout; strings.Contains(out, "scontrol show job") || !strings.Contains(out, "Invalid recorded Slurm job ID") {
		t.Errorf("invalid ID must not produce a command:\n%s", out)
	}
}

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
