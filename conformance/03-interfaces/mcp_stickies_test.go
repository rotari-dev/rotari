package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestMCPCLIStickiesToolsShareNotesWithTheCLI checks that the resident
// listener's sticky-note tools put a note on a page (with an inbox entry),
// add a line to it by the ID they returned, and list it, as the matching
// rotari stickies subcommands do, and that the CLI sees the same note.
func TestMCPCLIStickiesToolsShareNotesWithTheCLI(t *testing.T) {
	covers(t, "MCP-19", "WEB-69")
	e := support.NewEnv(t)
	e.UseShortMaster()
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	type changed struct {
		ExitCode int `json:"exit_code"`
		Result   struct {
			Page string `json:"page"`
			Note struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"note"`
			Notified *bool `json:"notified"`
		} `json:"result"`
	}

	code, stdout, stderr := mcpCLICall(t, e, workdir, "stickies_add", map[string]any{"project": "demo", "notify": true, "text": "-look at\nthe loss curve"}, "--json")
	var added changed
	if err := json.Unmarshal([]byte(stdout), &added); code != 0 || err != nil || added.Result.Note.ID == "" ||
		added.Result.Page != "project/demo" || added.Result.Note.Text != "-look at\nthe loss curve" ||
		added.Result.Notified == nil || !*added.Result.Notified {
		t.Fatalf("stickies_add: exit %d (%v) stdout=%q stderr=%q", code, err, stdout, stderr)
	}
	id := added.Result.Note.ID
	code, stdout, stderr = mcpCLICall(t, e, workdir, "stickies_append", map[string]any{"id": id, "text": "-it diverged at step 900"}, "--json")
	var appended changed
	if err := json.Unmarshal([]byte(stdout), &appended); code != 0 || err != nil || appended.Result.Note.ID != id ||
		appended.Result.Note.Text != "-look at\nthe loss curve\n-it diverged at step 900" {
		t.Fatalf("stickies_append: exit %d (%v) stdout=%q stderr=%q", code, err, stdout, stderr)
	}
	if code, stdout, stderr := mcpCLICall(t, e, workdir, "stickies_append", map[string]any{"id": "nosuch", "text": "x"}); code == 0 || !strings.Contains(stdout+stderr, "no sticky note nosuch") {
		t.Fatalf("stickies_append to an unknown ID: exit %d stdout=%q stderr=%q; want the CLI's refusal", code, stdout, stderr)
	}

	code, stdout, stderr = mcpCLICall(t, e, workdir, "stickies_list", map[string]any{"page": "project/demo", "search": "DIVERGED"}, "--json")
	var listed struct {
		Result struct {
			Pages []struct {
				Page  string `json:"page"`
				Notes []struct {
					ID string `json:"id"`
				} `json:"notes"`
			} `json:"pages"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(stdout), &listed); code != 0 || err != nil || len(listed.Result.Pages) != 1 ||
		len(listed.Result.Pages[0].Notes) != 1 || listed.Result.Pages[0].Notes[0].ID != id {
		t.Fatalf("stickies_list: exit %d (%v) stdout=%q stderr=%q", code, err, stdout, stderr)
	}
	if code, stdout, stderr := mcpCLICall(t, e, workdir, "stickies_list", map[string]any{"page": "project/demo", "search": "nothing-like-this"}, "--json"); code != 0 || strings.Contains(stdout, id) {
		t.Fatalf("stickies_list with a search that matches nothing: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	if cli := e.MustRotari("stickies", "list", "--page", "project/demo").Stdout; !strings.Contains(cli, id) || !strings.Contains(cli, "-it diverged at step 900") {
		t.Fatalf("rotari stickies list does not show the note:\n%s", cli)
	}
	inbox := e.MustRotari("notifications", "--basedir", e.Base, "--json", "--unread").Stdout
	if !strings.Contains(inbox, "the loss curve") {
		t.Fatalf("rotari notifications lacks the sticky message: %s", inbox)
	}

	code, stdout, stderr = mcpCLICall(t, e, workdir, "stickies_update", map[string]any{"id": id, "text": "settled"}, "--json")
	var updated changed
	if err := json.Unmarshal([]byte(stdout), &updated); code != 0 || err != nil || updated.Result.Note.Text != "settled" {
		t.Fatalf("stickies_update: exit %d (%v) stdout=%q stderr=%q", code, err, stdout, stderr)
	}
	if code, stdout, stderr := mcpCLICall(t, e, workdir, "stickies_remove", map[string]any{"id": id}); code != 0 {
		t.Fatalf("stickies_remove: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if left := e.MustRotari("stickies", "list").Stdout; strings.Contains(left, id) {
		t.Errorf("the note is still listed after stickies_remove:\n%s", left)
	}
}
