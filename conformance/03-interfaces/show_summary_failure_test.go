package interfaces

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/state"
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

// TestShowJobStatusFollowsTheResolvedOutcome checks that `show -j` prints
// the outcome the shared status chain resolved, not the wrapper's process
// exit, for a job whose required output is missing: a plain job (its latest
// and an older attempt), an array task, and a matrix member, while the run
// is active and after it ends. Its "Written files" line comes from the same
// result before the run has a summary.
func TestShowJobStatusFollowsTheResolvedOutcome(t *testing.T) {
	covers(t, "CLI-36", "RUN-33", "DUR-5")
	e := support.NewEnv(t)
	const project = "outcome-text"
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(filepath.Join(work, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	plain := support.AddedJobID(t, in.MustRotari("add", "-p", project, "--job-name", "plain", "--retry", "1", "--require-written", "out/plain.txt", "--", "true"))
	array := support.AddedJobID(t, in.MustRotari("add", "-p", project, "--job-name", "arr", "--array", "1-2", "--require-written", "out/a$ROTARI_ARRAY_TASK_ID.txt", "--", "true"))
	in.MustRotari("add", "-p", project, "--job-name", "mat", "--matrix", "SEED=1,2", "--require-written", "out/m$SEED.txt", "--", "true")
	run := in.StartRun(project, 1, true, "--watch-dir", "out")
	var shown struct {
		Jobs []struct {
			Job struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"job"`
			Finished bool `json:"finished"`
		} `json:"jobs"`
	}
	matrix := ""
	support.WaitUntil(t, 30*time.Second, func() (bool, string) {
		out := e.MustRotari("show", "-p", project, "-r", run.RunID, "--json").Stdout
		if err := json.Unmarshal([]byte(out), &shown); err != nil {
			return false, err.Error()
		}
		finished := 0
		for _, job := range shown.Jobs {
			if job.Finished {
				finished++
			}
			if strings.HasPrefix(job.Job.Name, "mat") && matrix == "" {
				matrix = job.Job.ID
			}
		}
		// Every job but the one holding the run open has its final result.
		if finished < len(shown.Jobs)-1 {
			return false, out
		}
		_, dir, err := state.LatestAttempt(filepath.Join(e.Base, "projects", project, "runs", run.RunID), plain)
		if err == nil {
			_, err = os.Stat(filepath.Join(dir, state.FinalResultFileName))
		}
		return err == nil, fmt.Sprintf("waiting for the final result of %s: %v", plain, err)
	})
	attempts, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", run.RunID, plain, "attempts", "*"))
	if err != nil || len(attempts) != 2 {
		t.Fatalf("attempts of %s: %v, %v", plain, attempts, err)
	}
	cases := []struct{ name, selector, missing string }{
		{"plain", plain, "out/plain.txt"},
		{"older attempt", filepath.Base(attempts[0]), "out/plain.txt"},
		{"array task", array + "-2", "out/a$ROTARI_ARRAY_TASK_ID.txt"},
		{"matrix member", matrix, "out/m$SEED.txt"},
	}
	check := func(phase string, written bool) {
		t.Helper()
		for _, test := range cases {
			out := e.MustRotari("show", "-p", project, "-r", run.RunID, "-j", test.selector, "--no-logs", "--no-pager").Stdout
			if !strings.Contains(out, "Execution state: failed") || !strings.Contains(out, "Status: 1 (required output missing: "+test.missing) || strings.Contains(out, "finished (exit code 0)") {
				t.Errorf("%s, %s: show -j does not print the resolved failure:\n%s", phase, test.name, out)
			}
			if written && !strings.Contains(out, "Written files: required output missing: "+test.missing) {
				t.Errorf("%s, %s: show -j lacks the missing required output:\n%s", phase, test.name, out)
			}
		}
	}
	check("active run", true)
	e.MustRotari("cancel", "-p", project, "-r", run.RunID, "--wait")
	check("finished run", true)
}

// TestShowExplainsASchedulerSubmissionFailure checks that `show -j` of a
// Slurm job whose sbatch failed prints the submission failure as its status
// and as the reason its logs are missing, as the attempt's final result
// records it, and `--failed-logs` explains its missing logs the same way.
func TestShowExplainsASchedulerSubmissionFailure(t *testing.T) {
	covers(t, "CLI-36")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "sbatch"), []byte("#!/bin/sh\necho 'sbatch: error: invalid partition specified: nowhere' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := support.NewEnv(t)
	cluster := e.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "submission-failure"
	job := support.AddedJobID(t, cluster.MustRotari("add", "-p", project, "-e", "slurm", "--log-mode", "separate", "--", "true"))
	if result := cluster.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("run with a failed submission should fail: %s", result)
	}
	out := e.MustRotari("show", "-p", project, "-j", job, "--no-pager").Stdout
	for _, want := range []string{
		"Status: 1 (",
		"invalid partition specified: nowhere",
		"(No stdout log: ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("show -j lacks %q:\n%s", want, out)
		}
	}
	if attempts := out[strings.Index(out, "Attempts:"):strings.Index(out, "Executor:")]; !strings.Contains(attempts, "failed") {
		t.Errorf("Attempts table does not show the failure:\n%s", attempts)
	}
	if logs := e.MustRotari("show", "-p", project, "--failed-logs", "--no-pager").Stdout; !strings.Contains(logs, "[Status: 1 (failed)]") ||
		!strings.Contains(logs, "(No stdout log: ") || !strings.Contains(logs, "invalid partition specified: nowhere") {
		t.Errorf("--failed-logs does not explain the missing logs:\n%s", logs)
	}
}
