package interfaces

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// failAcceptedRun adds a job to project whose accepted run fails before it
// starts the job, and returns the env to run it from. The failure is one
// that planning does not catch, so the supervisor accepts the run first.
func failAcceptedRun(t *testing.T, e *support.Env, project string) *support.Env {
	t.Helper()
	// The run's collision check globs its working directory, which a
	// directory named with a glob character breaks after acceptance.
	work := filepath.Join(e.Root, project, "w[x")
	if err := os.MkdirAll(filepath.Join(work, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	in.MustRotari("add", "-p", project, "--job-name", "never", "--expect-written", "out/x.txt", "--", "sh", "-c", "echo > out/x.txt")
	return in
}

// TestAcceptedRunFailureIsRecorded checks that a run that fails after it was
// accepted, before it starts its jobs, is a finished failed run with the
// error recorded: a synchronous run and wait report it, show, status --json,
// wait --json, MCP, and the Web API give it, its jobs are not started rather
// than pending, and a rerun of its unfinished jobs runs them.
func TestAcceptedRunFailureIsRecorded(t *testing.T) {
	covers(t, "RUN-35")
	e := support.NewEnv(t)

	syncRun := failAcceptedRun(t, e, "sync").RotariRun("run", "-p", "sync", "--watch-dir", "out")
	if syncRun.Code != 1 || !strings.Contains(syncRun.Stdout, "=== Run failed ===") || !strings.Contains(syncRun.Stdout, "Run failed:\n  Error: ") || !strings.Contains(syncRun.Stdout, "  Error: check declared output collisions") {
		t.Fatalf("synchronous run does not report its failure: %s", syncRun)
	}

	failAcceptedRun(t, e, "async").MustRotari("run", "-p", "async", "--watch-dir", "out", "--async")
	runID := e.LastRunID("async")
	waited := e.Rotari("wait", "-p", "async", "--run-id", runID)
	if waited.Code != 1 || !strings.Contains(waited.Stdout, "=== Run failed ===") || !strings.Contains(waited.Stdout, "  Error: check declared output collisions") {
		t.Fatalf("wait does not report the failure: %s", waited)
	}
	var waitJSON struct {
		Status      string `json:"status"`
		State       string `json:"state"`
		Error       string `json:"error"`
		CLIExitCode int    `json:"cli_exit_code"`
	}
	r := e.Rotari("wait", "-p", "async", "--run-id", runID, "--json")
	if err := json.Unmarshal([]byte(r.Stdout), &waitJSON); err != nil || r.Code != 1 || waitJSON.State != "failed" || waitJSON.CLIExitCode != 1 || !strings.Contains(waitJSON.Error, "check declared output collisions") {
		t.Fatalf("wait --json = %+v, %v: %s", waitJSON, err, r)
	}

	shown := e.MustRotari("show", "-p", "async", "--run-id", runID)
	if !strings.Contains(shown.Stdout, "Lifecycle: failed") || !strings.Contains(shown.Stdout, "Run error: check declared output collisions") || !strings.Contains(shown.Stdout, "not started") || strings.Contains(shown.Stdout, " pending ") {
		t.Fatalf("show does not give the failure and the not-started job: %s", shown)
	}
	var status struct {
		Runs []struct {
			RunID    string `json:"run_id"`
			State    string `json:"state"`
			Error    string `json:"error"`
			Attempts []struct {
				State   string `json:"state"`
				Message string `json:"message"`
			} `json:"attempts"`
		} `json:"runs"`
	}
	r = e.MustRotari("status", "--run-id", runID, "--json")
	if err := json.Unmarshal([]byte(r.Stdout), &status); err != nil || len(status.Runs) != 1 || len(status.Runs[0].Attempts) != 1 {
		t.Fatalf("status --json: %v: %s", err, r)
	}
	if run := status.Runs[0]; run.State != "failed" || !strings.Contains(run.Error, "check declared output collisions") || run.Attempts[0].State != "failed" || !strings.HasPrefix(run.Attempts[0].Message, "not started: check declared output collisions") {
		t.Fatalf("status --json run = %+v", run)
	}

	session := startMCP(t, e)
	var summary struct {
		State   string `json:"state"`
		Summary struct {
			Run struct {
				Error string `json:"error"`
			} `json:"run"`
			Counts struct {
				Unfinished int `json:"unfinished"`
			} `json:"counts"`
		} `json:"summary"`
	}
	if message := session.call("rotari_run_summary", map[string]any{"run_id": runID}, &summary); message != "" || !strings.Contains(summary.Summary.Run.Error, "check declared output collisions") || summary.Summary.Counts.Unfinished != 1 {
		t.Fatalf("rotari_run_summary = %+v, %q", summary, message)
	}

	web := e.StartWeb()
	response := e.HTTPGet(web + "/api/run?" + url.Values{"project_name": {"async"}, "run_id": {runID}}.Encode())
	var detail struct {
		Error string `json:"error"`
		Jobs  []struct {
			ExecutionStatus string `json:"execution_status"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &detail) != nil || !strings.Contains(detail.Error, "check declared output collisions") || len(detail.Jobs) != 1 || detail.Jobs[0].ExecutionStatus != "not started" {
		t.Fatalf("/api/run: status %d, %+v: %s", response.Status, detail, response.Body)
	}

	preview := e.MustRotari("retry", "-p", "async", "--run-id", runID, "--unfinished", "--dry-run")
	if !strings.Contains(preview.Stdout, "execute job_id=") {
		t.Fatalf("a rerun of the unfinished jobs does not run the job that never started: %s", preview)
	}
}
