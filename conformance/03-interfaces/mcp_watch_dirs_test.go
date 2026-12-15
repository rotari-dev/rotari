package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestMCPRunWatchDirsCoverRootLevelOutputs checks that a job whose
// required output has no directory prefix, which MCP add accepts, runs
// through both MCP profiles once watch_dirs covers it, and is refused the
// same way in the preview and the start without it.
func TestMCPRunWatchDirsCoverRootLevelOutputs(t *testing.T) {
	covers(t, "MCP-17", "RUN-33")
	e := support.NewEnv(t)
	e.UseShortMaster()
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	add := func(project string) {
		t.Helper()
		code, stdout, stderr := mcpCLICall(t, e, workdir, "add", map[string]any{
			"project": project, "require_written": []string{"summary.csv"},
			"command": []string{"sh", "-c", "echo " + project + " > summary.csv"},
		})
		if code != 0 {
			t.Fatalf("add to %s: exit %d stdout=%q stderr=%q", project, code, stdout, stderr)
		}
	}

	// The CLI profile.
	add("cli")
	for _, dryRun := range []bool{true, false} {
		code, stdout, stderr := mcpCLICall(t, e, workdir, "run", map[string]any{"project": "cli", "dry_run": dryRun})
		if code == 0 || !strings.Contains(stdout+stderr, "summary.csv") || !strings.Contains(stdout+stderr, "has no directory prefix") {
			t.Fatalf("run (dry_run %t) without watch_dirs: exit %d stdout=%q stderr=%q; want the root-level pattern refused", dryRun, code, stdout, stderr)
		}
	}
	code, stdout, stderr := mcpCLICall(t, e, workdir, "run", map[string]any{"project": "cli", "watch_dirs": []string{"bad\ndir"}})
	if code == 0 || !strings.Contains(stdout+stderr, "must not contain a newline") {
		t.Fatalf("run with a bad watched directory: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, stdout, stderr = mcpCLICall(t, e, workdir, "run", map[string]any{"project": "cli", "dry_run": true, "watch_dirs": []string{"."}}); code != 0 {
		t.Fatalf("run dry_run with watch_dirs: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = mcpCLICall(t, e, workdir, "run", map[string]any{"project": "cli", "watch_dirs": []string{"."}}, "--json")
	var started struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(stdout), &started); code != 0 || err != nil || started.RunID == "" {
		t.Fatalf("run with watch_dirs: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	waitForMCPRun(t, e, workdir, "cli", started.RunID)
	if code, stdout, stderr = mcpCLICall(t, e, workdir, "status", map[string]any{"project": "cli", "run_id": started.RunID}); code != 0 || !strings.Contains(stdout, "succeeded") {
		t.Fatalf("status of the watched run: exit %d stdout=%q stderr=%q; want it to have succeeded", code, stdout, stderr)
	}

	// The agent profile, from the same working directory.
	add("agent")
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "agent"), "project": "agent", "cwd": workdir}
	if message := session.call("rotari_preview_run", target, nil); !strings.Contains(message, `output pattern "summary.csv" has no directory prefix`) {
		t.Fatalf("rotari_preview_run without watch_dirs: %q", message)
	}
	target["watch_dirs"] = []string{"."}
	var preview struct {
		Revision string `json:"revision"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" {
		t.Fatalf("rotari_preview_run with watch_dirs: %q", message)
	}
	target["if_revision"] = preview.Revision
	var agentStarted struct {
		RunID string `json:"run_id"`
	}
	if message := session.call("rotari_start_run", target, &agentStarted); message != "" {
		t.Fatalf("rotari_start_run with watch_dirs: %q", message)
	}
	if summary := waitWithMCP(t, session, agentStarted.RunID, false); summary.State != "finished" || summary.Summary.Counts.Jobs != 1 || summary.Summary.Counts.Failed != 0 {
		t.Fatalf("the watched run started through the agent profile: %+v", summary)
	}
}
