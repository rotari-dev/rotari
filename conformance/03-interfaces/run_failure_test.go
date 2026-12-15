package interfaces

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// injectedFault is the error the fault-injection build fails each accepted
// run with.
const injectedFault = "injected execute fault"

// failAcceptedRun makes e run the fault-injection build, which fails each
// accepted run after acceptance and before it starts a job, and adds a job to
// project. No input reaches that point by design: planning refuses what it
// can before the run is accepted.
func failAcceptedRun(t *testing.T, e *support.Env, project string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rotari")
	if err := support.BuildFaultInjectionRotari(path); err != nil {
		t.Fatal(err)
	}
	e.UseBinary(path)
	e.Setenv("ROTARI_FAULT_EXECUTE", injectedFault)
	e.MustRotari("add", "-p", project, "--job-name", "never", "--", "true")
}

// TestAcceptedRunFailureIsRecorded checks that a run that fails after it was
// accepted, before it starts its jobs, is a finished failed run with the
// error recorded: a synchronous run and wait report it, show, status --json,
// wait --json, MCP, and the Web API give it, its jobs are not started rather
// than pending, and a rerun of its unfinished jobs runs them.
func TestAcceptedRunFailureIsRecorded(t *testing.T) {
	covers(t, "RUN-35")
	e := support.NewEnv(t)

	failAcceptedRun(t, e, "sync")
	e.MustRotari("add", "-p", "async", "--job-name", "never", "--", "true")
	syncRun := e.RotariRun("run", "-p", "sync")
	if syncRun.Code != 1 || !strings.Contains(syncRun.Stdout, "=== Run failed ===") || !strings.Contains(syncRun.Stdout, "Run failed:\n  Error: ") || !strings.Contains(syncRun.Stdout, "  Error: "+injectedFault) {
		t.Fatalf("synchronous run does not report its failure: %s", syncRun)
	}

	e.MustRotari("run", "-p", "async", "--async")
	runID := e.LastRunID("async")
	waited := e.Rotari("wait", "-p", "async", "--run-id", runID)
	if waited.Code != 1 || !strings.Contains(waited.Stdout, "=== Run failed ===") || !strings.Contains(waited.Stdout, "  Error: "+injectedFault) {
		t.Fatalf("wait does not report the failure: %s", waited)
	}
	var waitJSON struct {
		Status      string `json:"status"`
		State       string `json:"state"`
		Error       string `json:"error"`
		CLIExitCode int    `json:"cli_exit_code"`
	}
	r := e.Rotari("wait", "-p", "async", "--run-id", runID, "--json")
	if err := json.Unmarshal([]byte(r.Stdout), &waitJSON); err != nil || r.Code != 1 || waitJSON.State != "failed" || waitJSON.CLIExitCode != 1 || !strings.Contains(waitJSON.Error, injectedFault) {
		t.Fatalf("wait --json = %+v, %v: %s", waitJSON, err, r)
	}

	shown := e.MustRotari("show", "-p", "async", "--run-id", runID)
	if !strings.Contains(shown.Stdout, "Lifecycle: failed") || !strings.Contains(shown.Stdout, "Run error: "+injectedFault) || !strings.Contains(shown.Stdout, "not started") || strings.Contains(shown.Stdout, " pending ") {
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
	if run := status.Runs[0]; run.State != "failed" || !strings.Contains(run.Error, injectedFault) || run.Attempts[0].State != "failed" || !strings.HasPrefix(run.Attempts[0].Message, "not started: "+injectedFault) {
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
	if message := session.call("rotari_run_summary", map[string]any{"run_id": runID}, &summary); message != "" || !strings.Contains(summary.Summary.Run.Error, injectedFault) || summary.Summary.Counts.Unfinished != 1 {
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
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &detail) != nil || !strings.Contains(detail.Error, injectedFault) || len(detail.Jobs) != 1 || detail.Jobs[0].ExecutionStatus != "not started" {
		t.Fatalf("/api/run: status %d, %+v: %s", response.Status, detail, response.Body)
	}

	preview := e.MustRotari("retry", "-p", "async", "--run-id", runID, "--unfinished", "--dry-run")
	if !strings.Contains(preview.Stdout, "execute job_id=") {
		t.Fatalf("a rerun of the unfinished jobs does not run the job that never started: %s", preview)
	}
}
