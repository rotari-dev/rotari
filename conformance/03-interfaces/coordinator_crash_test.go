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

// TestCoordinatorCrashIsKeptWithTheRun checks that a coordinator that
// crashes after accepting a run leaves the Go runtime's report in the run's
// coordinator.log instead of losing it with discarded output: the
// synchronous run's ending, show and its JSON, MCP, and the Web API name the
// crash, bug-report includes the log, and a continued run's coordinator
// appends a section of its own, after which the crash no longer describes
// the run.
func TestCoordinatorCrashIsKeptWithTheRun(t *testing.T) {
	covers(t, "RUN-53")
	e := support.NewEnv(t)
	path := filepath.Join(t.TempDir(), "rotari")
	if err := support.BuildFaultInjectionRotari(path); err != nil {
		t.Fatal(err)
	}
	e.UseBinary(path)
	const message = "injected coordinator crash"
	const headline = "panic: " + message
	e.Setenv("ROTARI_FAULT_CRASH", message)
	e.MustRotari("add", "-p", "p", "--job-name", "ok", "--", "true")

	syncRun := e.RotariRun("run", "-p", "p")
	if syncRun.Code == 0 || !strings.Contains(syncRun.Stderr+syncRun.Stdout, "interrupted before it wrote a summary; it crashed: "+headline+" (coordinator.log in the run directory has the report)") {
		t.Fatalf("a synchronous run does not name the crash: %s", syncRun)
	}
	runID := e.LastRunID("p")
	logPath := filepath.Join(e.Base, "projects", "p", "runs", runID, "coordinator.log")
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if log := string(data); !strings.HasPrefix(log, "=== rotari coordinator started ") || !strings.Contains(log, "\n"+headline+"\n") || !strings.Contains(log, "goroutine ") {
		t.Fatalf("coordinator.log lacks its header or the crash report:\n%s", log)
	}

	if shown := e.MustRotari("show", "-p", "p", "--run-id", runID); !strings.Contains(shown.Stdout, "Lifecycle: interrupted") || !strings.Contains(shown.Stdout, "it crashed: "+headline) {
		t.Fatalf("show does not name the crash: %s", shown)
	}
	var shownJSON struct {
		Interruption struct {
			Crash   string `json:"crash"`
			Message string `json:"message"`
		} `json:"interruption"`
	}
	r := e.MustRotari("show", "-p", "p", "--run-id", runID, "--json")
	if err := json.Unmarshal([]byte(r.Stdout), &shownJSON); err != nil || shownJSON.Interruption.Crash != headline || !strings.Contains(shownJSON.Interruption.Message, "it crashed: "+headline) {
		t.Fatalf("show --json interruption = %+v, %v: %s", shownJSON.Interruption, err, r)
	}

	session := startMCP(t, e)
	var summary struct {
		Interruption struct {
			Crash   string `json:"crash"`
			Message string `json:"message"`
		} `json:"interruption"`
	}
	if reply := session.call("rotari_run_summary", map[string]any{"run_id": runID}, &summary); reply != "" || summary.Interruption.Crash != headline || strings.Contains(summary.Interruption.Message, e.Base) {
		t.Fatalf("rotari_run_summary interruption = %+v, %q", summary.Interruption, reply)
	}

	web := e.StartWeb()
	response := e.HTTPGet(web + "/api/run?" + url.Values{"project_name": {"p"}, "run_id": {runID}}.Encode())
	var detail struct {
		Interruption struct {
			Crash string `json:"crash"`
		} `json:"interruption"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &detail) != nil || detail.Interruption.Crash != headline {
		t.Fatalf("/api/run: status %d, %+v: %s", response.Status, detail.Interruption, response.Body)
	}

	if summary := e.MustRotari("bug-report", "-p", "p", "--run-id", runID).Stdout; !strings.Contains(summary, "- Coordinator crash: "+headline+", in the run's coordinator.log") {
		t.Fatalf("bug-report does not name the crash:\n%s", summary)
	}

	e.Setenv("ROTARI_FAULT_CRASH", "")
	if continued := e.Rotari("continue", "-p", "p", "--run-id", runID, "--accept-environment-change"); continued.Code != 0 {
		t.Fatalf("continue failed: %s", continued)
	}
	data, err = os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if log := string(data); strings.Count(log, "=== rotari coordinator started ") != 2 || !strings.Contains(log, headline) {
		t.Fatalf("the continued run's coordinator did not append its own section:\n%s", log)
	}
	if shown := e.MustRotari("show", "-p", "p", "--run-id", runID); strings.Contains(shown.Stdout, "it crashed") || strings.Contains(shown.Stdout, "Lifecycle: interrupted") {
		t.Fatalf("the continued run is still described by the earlier crash: %s", shown)
	}
}
