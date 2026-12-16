package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestMCPRunWatchDirsReachTheRun checks that a job whose required output has
// no directory prefix runs through both MCP profiles without watch_dirs, that
// watch_dirs reaches the run, and that a bad watched directory is refused.
func TestMCPRunWatchDirsReachTheRun(t *testing.T) {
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

	var started struct {
		RunID string `json:"run_id"`
	}
	// startCLI starts the queued run of project through the CLI profile and
	// checks that it succeeds.
	startCLI := func(project string, input map[string]any) {
		t.Helper()
		input["project"] = project
		code, stdout, stderr := mcpCLICall(t, e, workdir, "run", input, "--json")
		if err := json.Unmarshal([]byte(stdout), &started); code != 0 || err != nil || started.RunID == "" {
			t.Fatalf("run %v: exit %d stdout=%q stderr=%q", input, code, stdout, stderr)
		}
		waitForMCPRun(t, e, workdir, project, started.RunID)
		if code, stdout, stderr = mcpCLICall(t, e, workdir, "status", map[string]any{"project": project, "run_id": started.RunID}); code != 0 || !strings.Contains(stdout, "succeeded") {
			t.Fatalf("status of run %v: exit %d stdout=%q stderr=%q; want it to have succeeded", input, code, stdout, stderr)
		}
	}

	// The CLI profile.
	add("unwatched")
	if code, stdout, stderr := mcpCLICall(t, e, workdir, "run", map[string]any{"project": "unwatched", "dry_run": true}); code != 0 {
		t.Fatalf("run dry_run without watch_dirs: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	startCLI("unwatched", map[string]any{})
	add("cli")
	code, stdout, stderr := mcpCLICall(t, e, workdir, "run", map[string]any{"project": "cli", "watch_dirs": []string{"bad\ndir"}})
	if code == 0 || !strings.Contains(stdout+stderr, "must not contain a newline") {
		t.Fatalf("run with a bad watched directory: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, stdout, stderr = mcpCLICall(t, e, workdir, "run", map[string]any{"project": "cli", "dry_run": true, "watch_dirs": []string{"."}}); code != 0 {
		t.Fatalf("run dry_run with watch_dirs: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	startCLI("cli", map[string]any{"watch_dirs": []string{"."}})

	// The agent profile, from the same working directory.
	add("agent")
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "agent"), "project": "agent", "cwd": workdir}
	if message := session.call("rotari_preview_run", target, nil); message != "" {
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
