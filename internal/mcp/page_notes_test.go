package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notes"
	"github.com/rotari-dev/rotari/internal/pagekey"
	"github.com/rotari-dev/rotari/internal/state"
)

// TestAgentNoteToolsOnARunAnAttemptAndAPage adds, changes, lists, and removes
// notes through the agent profile on a run, an attempt of it, and a project's
// page, with paths hidden in every answer, and refuses unclear targets
// without writing anything.
func TestAgentNoteToolsOnARunAnAttemptAndAPage(t *testing.T) {
	masterDir := t.TempDir()
	baseDir := t.TempDir()
	runID := state.NewRunID(time.Now())
	writeRunFixture(t, masterDir, baseDir, runID, "log-line")
	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	attemptID := state.MakeAttemptID(runID, "job-1", 1)
	if err := os.MkdirAll(filepath.Join(paths.RunsDir, runID, "job-1", "attempts", attemptID), 0o755); err != nil {
		t.Fatal(err)
	}
	ref := basedirregistry.Ref(baseDir)
	runPage := pagekey.OfRun("demo", runID)
	call := connectAgent(t, masterDir)
	absentRun := state.NewRunID(time.Now().Add(time.Hour))

	for _, refused := range []struct {
		name, tool string
		arguments  map[string]any
		want       string
	}{
		{"no target", "rotari_notes_add", map[string]any{"text": "x"}, "basedir_ref is required"},
		{"unknown state directory", "rotari_notes_add", map[string]any{"basedir_ref": "no-such-ref", "text": "x"}, "no-such-ref"},
		{"another state directory's run", "rotari_notes_add", map[string]any{"basedir_ref": "no-such-ref", "page": runID, "text": "x"}, "basedir_ref"},
		{"empty text", "rotari_notes_add", map[string]any{"page": runID, "text": "  "}, "empty"},
		{"unregistered run", "rotari_notes_add", map[string]any{"page": absentRun, "text": "x"}, "is not registered"},
		{"unknown run page", "rotari_notes_add", map[string]any{"basedir_ref": ref, "page": pagekey.OfRun("demo", absentRun), "text": "x"}, "not found"},
		{"malformed attempt", "rotari_notes_add", map[string]any{"page": "att_x", "text": "x"}, "attempt ID"},
		{"unknown attempt", "rotari_notes_add", map[string]any{"page": state.MakeAttemptID(runID, "job-1", 2), "text": "x"}, "not found"},
		{"invalid project", "rotari_notes_add", map[string]any{"basedir_ref": ref, "project": "../x", "text": "x"}, "invalid project name"},
		{"unknown note", "rotari_notes_append", map[string]any{"basedir_ref": ref, "id": "missing", "text": "x"}, "no note missing"},
		{"no note named", "rotari_notes_remove", map[string]any{"basedir_ref": ref, "id": ""}, "id is required"},
		{"blank search", "rotari_notes_list", map[string]any{"search": " "}, "search"},
	} {
		if message, _ := call(refused.tool, refused.arguments, nil); !strings.Contains(message, refused.want) || strings.Contains(message, baseDir) {
			t.Errorf("%s: error = %q, want %q without the state directory", refused.name, message, refused.want)
		}
	}
	if pages, err := notes.Pages(baseDir); err != nil || len(pages) != 0 {
		t.Fatalf("notes after the refused calls = %+v, %v", pages, err)
	}

	type result struct {
		BaseDirRef string     `json:"basedir_ref"`
		Page       string     `json:"page"`
		Note       model.Note `json:"note"`
	}
	add := func(arguments map[string]any) result {
		t.Helper()
		var added result
		if message, raw := call("rotari_notes_add", arguments, &added); message != "" || added.BaseDirRef != ref || added.Note.ID == "" || strings.Contains(raw, baseDir) {
			t.Fatalf("add %v = %q %s", arguments, message, raw)
		}
		return added
	}
	onRun := add(map[string]any{"page": runID, "title": "LR sweep", "text": "see " + baseDir + "/out"})
	onAttempt := add(map[string]any{"page": attemptID, "text": "OOM at step 3"})
	onProject := add(map[string]any{"basedir_ref": ref, "project": "demo", "text": "overview"})
	if onRun.Page != runPage || onRun.Note.AttemptID != "" || onRun.Note.Title != "LR sweep" ||
		onAttempt.Page != runPage || onAttempt.Note.AttemptID != attemptID || onAttempt.Note.JobID != "job-1" || onProject.Page != "project/demo" {
		t.Fatalf("added = %+v, %+v, %+v", onRun, onAttempt, onProject)
	}

	var changed result
	if message, _ := call("rotari_notes_update", map[string]any{"page": runID, "id": onRun.Note.ID, "title": ""}, &changed); message != "" || changed.Note.Title != "" || changed.Note.Revision != 2 {
		t.Fatalf("update = %q %+v", message, changed)
	}
	if message, _ := call("rotari_notes_append", map[string]any{"basedir_ref": ref, "id": onRun.Note.ID, "text": "done"}, &changed); message != "" || changed.Page != runPage || changed.Note.Revision != 3 {
		t.Fatalf("append without a page = %q %+v", message, changed)
	}
	// What is stored has the path as given; only the answers hide it.
	if stored, _, err := notes.Show(baseDir, runPage, onRun.Note.ID); err != nil || stored.Text != "see "+baseDir+"/out\ndone" {
		t.Fatalf("stored note = %+v, %v", stored, err)
	}

	list := func(arguments map[string]any) []string {
		t.Helper()
		var listed struct {
			BaseDirs []struct {
				Pages []struct {
					Notes []model.Note `json:"notes"`
				} `json:"pages"`
			} `json:"basedirs"`
		}
		message, raw := call("rotari_notes_list", arguments, &listed)
		if message != "" || strings.Contains(raw, baseDir) {
			t.Fatalf("list %v = %q %s", arguments, message, raw)
		}
		var ids []string
		for _, entry := range listed.BaseDirs {
			for _, page := range entry.Pages {
				for _, note := range page.Notes {
					ids = append(ids, note.ID)
				}
			}
		}
		return ids
	}
	for _, test := range []struct {
		arguments map[string]any
		want      int
	}{
		{map[string]any{}, 3},
		{map[string]any{"page": runID}, 2},
		{map[string]any{"page": runPage}, 2},
		{map[string]any{"page": attemptID}, 1},
		{map[string]any{"page": "project/demo"}, 1},
		{map[string]any{"basedir_ref": ref, "search": "STEP oom"}, 1},
	} {
		if ids := list(test.arguments); len(ids) != test.want {
			t.Errorf("list %v = %q, want %d notes", test.arguments, ids, test.want)
		}
	}
	if message, _ := call("rotari_notes_remove", map[string]any{"basedir_ref": ref, "id": onProject.Note.ID}, &changed); message != "" || changed.Note.Text != "overview" {
		t.Fatalf("remove = %q %+v; want the note as it was", message, changed)
	}
	if ids := list(map[string]any{}); len(ids) != 2 {
		t.Errorf("notes after the removal = %q", ids)
	}
}
