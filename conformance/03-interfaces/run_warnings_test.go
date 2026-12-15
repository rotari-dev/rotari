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

// TestRunWarningsReachEveryInterface checks that a warning of the run itself
// (here injected; in practice such as a result the supervisor failed to
// record) is kept in the run's progress, not lost with the supervisor's
// discarded output: a synchronous run prints it, run and wait completions
// count it, show lists it, wait --json, MCP, and the Web API give it,
// bug-report counts it, and server.log gets only the count.
func TestRunWarningsReachEveryInterface(t *testing.T) {
	covers(t, "RUN-36")
	e := support.NewEnv(t)
	path := filepath.Join(t.TempDir(), "rotari")
	if err := support.BuildFaultInjectionRotari(path); err != nil {
		t.Fatal(err)
	}
	e.UseBinary(path)
	const warning = "injected run warning"
	e.Setenv("ROTARI_FAULT_WARNING", warning)
	e.MustRotari("add", "-p", "p", "--job-name", "ok", "--", "true")

	syncRun := e.RotariRun("run", "-p", "p")
	if syncRun.Code != 0 || !strings.Contains(syncRun.Stdout, "WARNING: "+warning) || !strings.Contains(syncRun.Stdout, "  Warnings: 1 (rotari show") {
		t.Fatalf("a synchronous run does not print its warning and count it: %s", syncRun)
	}
	e.MustRotari("add", "-p", "p", "--job-name", "ok", "--", "true")
	if quiet := e.RotariRun("run", "-p", "p", "--quiet"); quiet.Code != 0 || !strings.Contains(quiet.Stdout, "WARNING: "+warning) {
		t.Fatalf("a quiet run hides its warning: %s", quiet)
	}

	e.MustRotari("add", "-p", "p", "--job-name", "ok", "--", "true")
	e.MustRotari("run", "-p", "p", "--async")
	runID := e.LastRunID("p")
	if waited := e.MustRotari("wait", "-p", "p", "--run-id", runID); !strings.Contains(waited.Stdout, "  Warnings: 1 (rotari show") {
		t.Fatalf("wait does not count the warning: %s", waited)
	}
	var waitJSON struct {
		RunWarnings struct {
			Count  int      `json:"count"`
			Recent []string `json:"recent"`
		} `json:"run_warnings"`
	}
	r := e.MustRotari("wait", "-p", "p", "--run-id", runID, "--json")
	if err := json.Unmarshal([]byte(r.Stdout), &waitJSON); err != nil || waitJSON.RunWarnings.Count != 1 || len(waitJSON.RunWarnings.Recent) != 1 || waitJSON.RunWarnings.Recent[0] != warning {
		t.Fatalf("wait --json run_warnings = %+v, %v: %s", waitJSON.RunWarnings, err, r)
	}
	if shown := e.MustRotari("show", "-p", "p", "--run-id", runID); !strings.Contains(shown.Stdout, "Warnings: 1\n  "+warning+"\n") {
		t.Fatalf("show does not list the warning: %s", shown)
	}

	session := startMCP(t, e)
	var summary struct {
		Warnings struct {
			Count  int      `json:"count"`
			Recent []string `json:"recent"`
		} `json:"warnings"`
	}
	if message := session.call("rotari_run_summary", map[string]any{"run_id": runID}, &summary); message != "" || summary.Warnings.Count != 1 || len(summary.Warnings.Recent) != 1 || summary.Warnings.Recent[0] != warning {
		t.Fatalf("rotari_run_summary warnings = %+v, %q", summary.Warnings, message)
	}

	web := e.StartWeb()
	response := e.HTTPGet(web + "/api/run?" + url.Values{"project_name": {"p"}, "run_id": {runID}}.Encode())
	var detail struct {
		Warnings struct {
			Count  int      `json:"count"`
			Recent []string `json:"recent"`
		} `json:"warnings"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &detail) != nil || detail.Warnings.Count != 1 || len(detail.Warnings.Recent) != 1 || detail.Warnings.Recent[0] != warning {
		t.Fatalf("/api/run: status %d, %+v: %s", response.Status, detail.Warnings, response.Body)
	}

	if report := e.MustRotari("bug-report", "-p", "p", "--run-id", runID).Stdout; !strings.Contains(report, "- Warnings: 1, in the run's progress.jsonl") {
		t.Fatalf("bug-report does not count the warning:\n%s", report)
	}

	data, err := os.ReadFile(filepath.Join(e.Base, "server.log"))
	if err != nil {
		t.Fatal(err)
	}
	if log := string(data); strings.Count(log, "ended with 1 warning(s)") != 3 || !strings.Contains(log, "run "+runID+" ended with 1 warning(s)") || strings.Contains(log, warning) {
		t.Fatalf("server.log does not give only the run's warning count:\n%s", log)
	}
}
