package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestMCPCLINoteAddsNotesToARunAndAnAttempt checks that the resident
// listener's note tool adds a note to a run and to one job attempt as
// rotari note does, keeping text that starts with "-" and spans lines, and
// refuses a call that names no target before anything is written.
func TestMCPCLINoteAddsNotesToARunAndAnAttempt(t *testing.T) {
	covers(t, "MCP-18", "RUN-16")
	e := support.NewEnv(t)
	e.UseShortMaster()
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	if code, stdout, stderr := mcpCLICall(t, e, workdir, "add", map[string]any{"project": "notes", "job_name": "train", "command": []string{"true"}}); code != 0 {
		t.Fatalf("add: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr := mcpCLICall(t, e, workdir, "run", map[string]any{"project": "notes"}, "--json")
	var started struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(stdout), &started); code != 0 || err != nil || started.RunID == "" {
		t.Fatalf("run: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	waitForMCPRun(t, e, workdir, "notes", started.RunID)
	var shown struct {
		Summary struct {
			Results []struct {
				AttemptID string `json:"attempt_id"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-r", started.RunID, "--json").Stdout), &shown); err != nil || len(shown.Summary.Results) != 1 {
		t.Fatalf("show --json: %v, %+v", err, shown)
	}
	attempt := shown.Summary.Results[0].AttemptID

	if code, stdout, stderr := mcpCLICall(t, e, workdir, "note", map[string]any{"run_id": started.RunID, "text": "-not an option\nsecond line"}); code != 0 || !strings.Contains(stdout, "Added a note to run "+started.RunID) {
		t.Fatalf("note on the run: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = mcpCLICall(t, e, workdir, "note", map[string]any{"attempt_id": attempt, "text": "train passed", "format": "json"}, "--json")
	var added struct {
		ExitCode int `json:"exit_code"`
		Result   struct {
			Added     bool   `json:"added"`
			AttemptID string `json:"attempt_id"`
			Message   string `json:"message"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(stdout), &added); code != 0 || err != nil || !added.Result.Added || added.Result.AttemptID != attempt || !strings.Contains(added.Result.Message, "Added a note to attempt "+attempt) {
		t.Fatalf("note on the attempt: exit %d (%v) stdout=%q stderr=%q", code, err, stdout, stderr)
	}
	if code, stdout, stderr := mcpCLICall(t, e, workdir, "note", map[string]any{"text": "nowhere"}); code == 0 || !strings.Contains(stdout+stderr, "run_id or attempt_id is required") {
		t.Fatalf("note without a target: exit %d stdout=%q stderr=%q; want it refused", code, stdout, stderr)
	}

	runView := e.MustRotari("show", "-r", started.RunID, "--no-pager").Stdout
	for _, want := range []string{" -not an option\n", "second line\n", " [train] train passed\n"} {
		if !strings.Contains(runView, want) {
			t.Errorf("show for the run lacks %q:\n%s", want, runView)
		}
	}
	if strings.Contains(runView, "nowhere") {
		t.Errorf("a refused note was written:\n%s", runView)
	}
}
