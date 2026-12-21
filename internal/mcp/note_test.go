package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rotari-dev/rotari/internal/state"
)

// TestNoteToolAddsANoteToARunOrAnAttempt adds, through the agent profile,
// a note to a run and one to an attempt of it, and refuses unclear targets without writing anything.
func TestNoteToolAddsANoteToARunOrAnAttempt(t *testing.T) {
	masterDir := t.TempDir()
	baseDir := t.TempDir()
	runID := state.NewRunID(time.Now())
	writeRunFixture(t, masterDir, baseDir, runID, "log-line")
	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, runID)
	attemptID := state.MakeAttemptID(runID, "job-1", 1)
	if err := os.MkdirAll(filepath.Join(runDir, "job-1", "attempts", attemptID), 0o755); err != nil {
		t.Fatal(err)
	}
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

	call := func(arguments map[string]any) (*mcpsdk.CallToolResult, NoteOutput) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: "rotari_note", Arguments: arguments})
		if err != nil {
			t.Fatal(err)
		}
		var output NoteOutput
		if !result.IsError {
			encoded, err := json.Marshal(result.StructuredContent)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(encoded, &output); err != nil {
				t.Fatal(err)
			}
		}
		return result, output
	}
	for _, refused := range []struct {
		name      string
		arguments map[string]any
		want      string
	}{
		{"no target", map[string]any{"text": "x"}, "run_id or attempt_id is required"},
		{"both targets", map[string]any{"run_id": runID, "attempt_id": attemptID, "text": "x"}, "not both"},
		{"empty text", map[string]any{"run_id": runID, "text": "  "}, "empty"},
		{"attempt as run", map[string]any{"run_id": attemptID, "text": "x"}, "attempt_id"},
		{"unregistered run", map[string]any{"run_id": "run-2", "text": "x"}, `run "run-2" is not registered`},
		{"unknown attempt", map[string]any{"attempt_id": state.MakeAttemptID(runID, "job-1", 2), "text": "x"}, "not found"},
	} {
		result, _ := call(refused.arguments)
		if !result.IsError || len(result.Content) == 0 {
			t.Fatalf("%s: result = %#v, want an error", refused.name, result)
		}
		text := result.Content[0].(*mcpsdk.TextContent).Text
		if !strings.Contains(text, refused.want) || strings.Contains(text, baseDir) {
			t.Errorf("%s: error = %q, want %q without the state directory", refused.name, text, refused.want)
		}
	}
	if notes, err := state.LoadRunNotes(runDir); err != nil || len(notes) != 0 {
		t.Fatalf("notes after refused calls = %#v, %v", notes, err)
	}

	result, output := call(map[string]any{"run_id": runID, "text": "lr 0.1 diverged"})
	if result.IsError || output.Project != "demo" || output.RunID != runID || output.AttemptID != "" || output.At == "" {
		t.Fatalf("run note: result = %#v, output = %#v", result, output)
	}
	result, output = call(map[string]any{"attempt_id": attemptID, "text": "OOM at step 3"})
	if result.IsError || output.RunID != runID || output.AttemptID != attemptID || output.JobID != "job-1" {
		t.Fatalf("attempt note: result = %#v, output = %#v", result, output)
	}
	notes, err := state.LoadRunNotes(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 || notes[0].Text != "lr 0.1 diverged" || notes[0].AttemptID != "" ||
		notes[1].Text != "OOM at step 3" || notes[1].AttemptID != attemptID || notes[1].JobID != "job-1" {
		t.Fatalf("notes = %#v", notes)
	}
}
