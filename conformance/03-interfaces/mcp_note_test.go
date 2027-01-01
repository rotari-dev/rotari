package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestMCPCLINotesOnARunAnAttemptAndAPage checks that the resident listener's
// notes tools add, change, list, and remove notes as rotari notes does, on a
// run, one job attempt, and a project's page, keeping text that starts with
// "-" and spans lines, and refuse a blank note.
func TestMCPCLINotesOnARunAnAttemptAndAPage(t *testing.T) {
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

	type changed struct {
		Result struct {
			Page string `json:"page"`
			Note struct {
				ID        string `json:"id"`
				AttemptID string `json:"attempt_id"`
				Text      string `json:"text"`
				Revision  int    `json:"revision"`
			} `json:"note"`
		} `json:"result"`
	}
	call := func(tool string, arguments map[string]any) changed {
		t.Helper()
		code, stdout, stderr := mcpCLICall(t, e, workdir, tool, arguments, "--json")
		var output changed
		if err := json.Unmarshal([]byte(stdout), &output); code != 0 || err != nil || output.Result.Note.ID == "" {
			t.Fatalf("%s %v: exit %d (%v) stdout=%q stderr=%q", tool, arguments, code, err, stdout, stderr)
		}
		return output
	}
	runPage := "project/notes/run/" + started.RunID
	onRun := call("notes_add", map[string]any{"page": started.RunID, "text": "-not an option\nsecond line"})
	onAttempt := call("notes_add", map[string]any{"page": attempt, "text": "train passed"})
	onProject := call("notes_add", map[string]any{"project": "notes", "title": "Overview", "text": "one run"})
	if onRun.Result.Page != runPage || onRun.Result.Note.AttemptID != "" || onAttempt.Result.Page != runPage ||
		onAttempt.Result.Note.AttemptID != attempt || onProject.Result.Page != "project/notes" {
		t.Fatalf("added notes = %+v, %+v, %+v", onRun, onAttempt, onProject)
	}
	if got := call("notes_append", map[string]any{"id": onAttempt.Result.Note.ID, "text": "in 2 s"}); got.Result.Note.Text != "train passed\nin 2 s" {
		t.Errorf("notes_append = %+v", got)
	}
	if got := call("notes_update", map[string]any{"id": onProject.Result.Note.ID, "text": "two runs"}); got.Result.Note.Text != "two runs" || got.Result.Note.Revision != 2 {
		t.Errorf("notes_update = %+v", got)
	}
	if err := os.WriteFile(filepath.Join(workdir, "report.html"), []byte("<p>report"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := call("notes_update", map[string]any{"id": onProject.Result.Note.ID, "from": "report.html"}); got.Result.Note.Revision != 3 || got.Result.Note.Text != "two runs" {
		t.Errorf("notes_update with from = %+v", got)
	}
	linked := call("notes_add", map[string]any{"url": "https://example.com/run"})
	if shown := e.MustRotari("notes", "show", linked.Result.Note.ID).Stdout; !strings.Contains(shown, "https://example.com/run") {
		t.Errorf("notes show of a link:\n%s", shown)
	}
	call("notes_update", map[string]any{"id": linked.Result.Note.ID, "text": "--title=x", "app": workdir, "command": []string{"sh", "-c", "serve -- $ROTARI_LAUNCHER_PORT"}})
	if shown := e.MustRotari("notes", "show", linked.Result.Note.ID).Stdout; !strings.Contains(shown, "App: sh -c 'serve -- $ROTARI_LAUNCHER_PORT' (in ") || !strings.Contains(shown, "\n--title=x\n") || strings.Contains(shown, "https://example.com/run") {
		t.Errorf("notes show of an app:\n%s", shown)
	}
	call("notes_remove", map[string]any{"id": linked.Result.Note.ID})
	code, stdout, stderr = mcpCLICall(t, e, workdir, "notes_list", map[string]any{"search": "TWO runs"}, "--json")
	if code != 0 || !strings.Contains(stdout, onProject.Result.Note.ID) || strings.Contains(stdout, onRun.Result.Note.ID) {
		t.Errorf("notes_list: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	call("notes_remove", map[string]any{"id": onProject.Result.Note.ID})
	if left := e.MustRotari("notes", "list", "--page", "project/notes").Stdout; !strings.Contains(left, "No notes found.") {
		t.Errorf("the project's page after notes_remove:\n%s", left)
	}
	if code, stdout, stderr := mcpCLICall(t, e, workdir, "notes_add", map[string]any{"page": started.RunID, "text": " "}); code == 0 || !strings.Contains(stdout+stderr, "text must not be empty") {
		t.Fatalf("a blank note: exit %d stdout=%q stderr=%q; want it refused", code, stdout, stderr)
	}

	runView := e.MustRotari("show", "-r", started.RunID, "--no-pager").Stdout
	for _, want := range []string{" -not an option\n", "second line\n", " [train] train passed\n"} {
		if !strings.Contains(runView, want) {
			t.Errorf("show for the run lacks %q:\n%s", want, runView)
		}
	}
}
