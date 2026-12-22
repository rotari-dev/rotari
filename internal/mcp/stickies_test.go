package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/stickies"
)

// TestAgentStickyToolsLeaveAndReadNotes checks that the agent profile can
// put a sticky note on a project's page, follow it up, and list the notes of
// the registered state directories, naming them by basedir_ref without
// their paths, with paths in the notes' text redacted as in run notes.
func TestAgentStickyToolsLeaveAndReadNotes(t *testing.T) {
	masterDir := t.TempDir()
	baseDir := t.TempDir()
	writeRunFixture(t, masterDir, baseDir, state.NewRunID(time.Now()), "log-line")
	ref := basedirregistry.Ref(baseDir)
	ctx := context.Background()
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := NewServer(masterDir, Options{}).Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func(name string, arguments map[string]any, output any) (string, string) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: name, Arguments: arguments})
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError {
			text := ""
			for _, content := range result.Content {
				if part, ok := content.(*mcpsdk.TextContent); ok {
					text += part.Text
				}
			}
			return text, string(encoded)
		}
		if output != nil {
			if err := json.Unmarshal(encoded, output); err != nil {
				t.Fatal(err)
			}
		}
		return "", string(encoded)
	}

	var added struct {
		BaseDirRef string `json:"basedir_ref"`
		Page       string `json:"page"`
		Note       struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"note"`
	}
	text := "rerun with the data in " + baseDir + "/cache"
	if message, raw := call("rotari_stickies_add", map[string]any{"basedir_ref": ref, "project": "demo", "text": text}, &added); message != "" ||
		added.BaseDirRef != ref || added.Page != "project/demo" || added.Note.ID == "" || strings.Contains(raw, baseDir) {
		t.Fatalf("add = %q %s, want a note on project/demo named by basedir_ref without the path", message, raw)
	}
	if stored, err := stickies.Load(baseDir, "project/demo"); err != nil || len(stored) != 1 || stored[0].Text != text {
		t.Fatalf("stored notes = %+v, %v; want the text as given", stored, err)
	}
	if message, _ := call("rotari_stickies_append", map[string]any{"basedir_ref": ref, "id": added.Note.ID, "text": "done: it converged"}, nil); message != "" {
		t.Fatalf("append = %q", message)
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
	message, raw := call("rotari_stickies_list", map[string]any{}, &listed)
	if message != "" || len(listed.BaseDirs) != 1 || listed.BaseDirs[0].BaseDirRef != ref || len(listed.BaseDirs[0].Pages) != 1 {
		t.Fatalf("list = %q %s, want the one state directory's page", message, raw)
	}
	note := listed.BaseDirs[0].Pages[0].Notes[0]
	if note.ID != added.Note.ID || !strings.HasSuffix(note.Text, "\ndone: it converged") || strings.Contains(raw, baseDir) {
		t.Fatalf("listed note = %+v (%s), want the appended note with its path redacted", note, raw)
	}
	for _, refused := range []struct {
		tool      string
		arguments map[string]any
		want      string
	}{
		{"rotari_stickies_add", map[string]any{"basedir_ref": "no-such-ref", "text": "x"}, "no-such-ref"},
		{"rotari_stickies_add", map[string]any{"basedir_ref": ref, "project": "../x", "text": "x"}, "invalid project name"},
		{"rotari_stickies_append", map[string]any{"basedir_ref": ref, "id": "missing", "text": "x"}, "no sticky note missing"},
	} {
		if message, _ := call(refused.tool, refused.arguments, nil); !strings.Contains(message, refused.want) || strings.Contains(message, baseDir) {
			t.Errorf("%s %v = %q, want a refusal mentioning %q without the path", refused.tool, refused.arguments, message, refused.want)
		}
	}
}
