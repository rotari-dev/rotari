package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestMCPAgentStickiesLeaveAndReadNotes checks that the agent profile's
// sticky tools put a note on a project's page, follow it up, and list it, as
// rotari stickies does, naming the state directory by basedir_ref and
// returning no path; the CLI sees the same note.
func TestMCPAgentStickiesLeaveAndReadNotes(t *testing.T) {
	covers(t, "MCP-23")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "p1", "--job-name", "train", "--", "true")
	session := startMCP(t, e)
	ref := baseDirRef(t, session, "p1")
	var added struct {
		BaseDirRef string `json:"basedir_ref"`
		Page       string `json:"page"`
		Note       struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	if message := session.call("rotari_stickies_add", map[string]any{"basedir_ref": ref, "project": "p1", "text": "check train's loss first"}, &added); message != "" ||
		added.BaseDirRef != ref || added.Page != "project/p1" || added.Note.ID == "" {
		t.Fatalf("rotari_stickies_add = %q %+v", message, added)
	}
	if message := session.call("rotari_stickies_append", map[string]any{"basedir_ref": ref, "id": added.Note.ID, "text": "it diverged at step 900"}, nil); message != "" {
		t.Fatalf("rotari_stickies_append = %q", message)
	}
	var listed struct {
		BaseDirs []struct {
			BaseDirRef string `json:"basedir_ref"`
			Pages      []struct {
				Page  string `json:"page"`
				Notes []struct {
					ID   string `json:"id"`
					Text string `json:"text"`
				} `json:"notes"`
			} `json:"pages"`
		} `json:"basedirs"`
	}
	if message := session.call("rotari_stickies_list", map[string]any{"page": "project/p1"}, &listed); message != "" || len(listed.BaseDirs) != 1 ||
		len(listed.BaseDirs[0].Pages) != 1 || listed.BaseDirs[0].Pages[0].Notes[0].Text != "check train's loss first\nit diverged at step 900" {
		t.Fatalf("rotari_stickies_list = %q %+v", message, listed)
	}
	encoded, _ := json.Marshal(listed)
	if strings.Contains(string(encoded), e.Base) {
		t.Fatalf("rotari_stickies_list returned the state directory's path: %s", encoded)
	}
	var cli struct {
		Pages []struct {
			Page  string `json:"page"`
			Notes []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"notes"`
		} `json:"pages"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("stickies", "list", "--json").Stdout), &cli); err != nil ||
		len(cli.Pages) != 1 || cli.Pages[0].Notes[0].ID != added.Note.ID || !strings.HasSuffix(cli.Pages[0].Notes[0].Text, "step 900") {
		t.Fatalf("rotari stickies list --json = %+v, %v; want the agent's note", cli, err)
	}
	if message := session.call("rotari_stickies_append", map[string]any{"basedir_ref": ref, "id": "missing", "text": "x"}, nil); !strings.Contains(message, "no sticky note missing") {
		t.Fatalf("append to a missing note = %q, want a refusal", message)
	}

	if message := session.call("rotari_stickies_update", map[string]any{"basedir_ref": ref, "id": added.Note.ID, "text": "settled"}, nil); message != "" {
		t.Fatal(message)
	}
	if list := e.MustRotari("stickies", "list").Stdout; !strings.Contains(list, "settled") || strings.Contains(list, "diverged") {
		t.Errorf("rotari stickies list after the update:\n%s", list)
	}
	if message := session.call("rotari_stickies_remove", map[string]any{"basedir_ref": ref, "id": added.Note.ID}, nil); message != "" {
		t.Fatal(message)
	}
	if list := e.MustRotari("stickies", "list").Stdout; !strings.Contains(list, "No sticky notes found.") {
		t.Errorf("rotari stickies list after the removal:\n%s", list)
	}
}
