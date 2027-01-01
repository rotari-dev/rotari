package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestMCPAgentNotesOnARunAndAnAttempt checks that the agent profile's notes
// tools add a note to a finished run and to one job attempt of it without a
// preview, and change, list, and remove them, as rotari notes does, that show
// and rotari_run_summary report them, and that a refused call writes nothing.
func TestMCPAgentNotesOnARunAndAnAttempt(t *testing.T) {
	covers(t, "MCP-22", "RUN-16")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "p1", "--job-name", "train", "--", "true")
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "p1"), "project": "p1"}
	var preview struct {
		Revision string `json:"revision"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" {
		t.Fatal(message)
	}
	target["if_revision"] = preview.Revision
	var started struct {
		RunID string `json:"run_id"`
	}
	if message := session.call("rotari_start_run", target, &started); message != "" {
		t.Fatal(message)
	}
	waitWithMCP(t, session, started.RunID, false)
	var shown struct {
		Summary struct {
			Results []struct {
				AttemptID string `json:"attempt_id"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "p1", "-r", started.RunID, "--json").Stdout), &shown); err != nil || len(shown.Summary.Results) != 1 {
		t.Fatalf("show --json: %v, %+v", err, shown)
	}
	attempt := shown.Summary.Results[0].AttemptID

	if message := session.call("rotari_notes_add", map[string]any{"basedir_ref": "no-such-ref", "page": started.RunID, "text": "refused"}, nil); message == "" {
		t.Fatal("a note naming a run of another state directory was accepted")
	}
	type changed struct {
		Page string `json:"page"`
		Note struct {
			ID        string `json:"id"`
			JobID     string `json:"job_id"`
			AttemptID string `json:"attempt_id"`
			Text      string `json:"text"`
			Revision  int    `json:"revision"`
		} `json:"note"`
	}
	var onRun, onAttempt, onPage, updated changed
	runPage := "project/p1/run/" + started.RunID
	if message := session.call("rotari_notes_add", map[string]any{"page": started.RunID, "text": "-lr 0.1\ndiverged?"}, &onRun); message != "" || onRun.Page != runPage || onRun.Note.ID == "" || onRun.Note.AttemptID != "" {
		t.Fatalf("note on the run: %q %+v", message, onRun)
	}
	if message := session.call("rotari_notes_update", map[string]any{"page": started.RunID, "id": onRun.Note.ID, "text": "-lr 0.1\nconverged"}, &updated); message != "" || updated.Note.Revision != 2 {
		t.Fatalf("update of the run's note: %q %+v", message, updated)
	}
	if message := session.call("rotari_notes_add", map[string]any{"page": attempt, "text": "train passed"}, &onAttempt); message != "" || onAttempt.Page != runPage || onAttempt.Note.AttemptID != attempt || onAttempt.Note.JobID == "" {
		t.Fatalf("note on the attempt: %q %+v", message, onAttempt)
	}
	ref := baseDirRef(t, session, "p1")
	var pages struct {
		changed
		Warnings []string `json:"warnings"`
	}
	document := []map[string]any{{"path": "index.md", "text": "# Sweep\n[a](a.html) ![b](b.png)"}, {"path": "a.html", "text": "<p>a"}}
	if message := session.call("rotari_notes_add", map[string]any{"basedir_ref": ref, "files": document}, &pages); message != "" || len(pages.Warnings) != 1 || !strings.Contains(pages.Warnings[0], "b.png") {
		t.Fatalf("note with files: %q %+v", message, pages)
	}
	if shown := e.MustRotari("notes", "show", pages.Note.ID).Stdout; !strings.Contains(shown, "Document: index.md (2 files") {
		t.Errorf("notes show of a document:\n%s", shown)
	}
	if message := session.call("rotari_notes_update", map[string]any{"basedir_ref": ref, "id": pages.Note.ID, "files": []map[string]any{{"path": "../index.md", "text": "x"}}}, nil); message == "" {
		t.Error("a file outside its document was accepted")
	}
	if message := session.call("rotari_notes_remove", map[string]any{"basedir_ref": ref, "id": pages.Note.ID}, nil); message != "" {
		t.Fatal(message)
	}
	if message := session.call("rotari_notes_add", map[string]any{"basedir_ref": ref, "project": "p1", "text": "overview"}, &onPage); message != "" || onPage.Page != "project/p1" {
		t.Fatalf("note on the project's page: %q %+v", message, onPage)
	}
	if listed := e.MustRotari("notes", "list", "--page", "project/p1").Stdout; !strings.Contains(listed, "overview") {
		t.Errorf("rotari notes list lacks the note:\n%s", listed)
	}
	if message := session.call("rotari_notes_remove", map[string]any{"basedir_ref": ref, "id": onPage.Note.ID}, nil); message != "" {
		t.Fatal(message)
	}
	var listed struct {
		BaseDirs []struct {
			Pages []struct {
				Page  string           `json:"page"`
				Notes []map[string]any `json:"notes"`
			} `json:"pages"`
		} `json:"basedirs"`
	}
	if message := session.call("rotari_notes_list", map[string]any{}, &listed); message != "" || len(listed.BaseDirs) != 1 ||
		len(listed.BaseDirs[0].Pages) != 1 || listed.BaseDirs[0].Pages[0].Page != runPage || len(listed.BaseDirs[0].Pages[0].Notes) != 2 {
		t.Fatalf("rotari_notes_list after the removal: %q %+v", message, listed)
	}

	shownText := e.MustRotari("show", "-p", "p1", "-r", started.RunID).Stdout
	for _, want := range []string{"-lr 0.1", "converged", "train passed"} {
		if !strings.Contains(shownText, want) {
			t.Errorf("show does not list note text %q:\n%s", want, shownText)
		}
	}
	if strings.Contains(shownText, "refused") {
		t.Errorf("show lists the refused note:\n%s", shownText)
	}
	var summary struct {
		Summary struct {
			Run struct {
				Notes []struct {
					Text      string `json:"text"`
					AttemptID string `json:"attempt_id"`
				} `json:"notes"`
			} `json:"run"`
		} `json:"summary"`
	}
	if message := session.call("rotari_run_summary", map[string]any{"run_id": started.RunID}, &summary); message != "" {
		t.Fatal(message)
	}
	notes := summary.Summary.Run.Notes
	if len(notes) != 2 || notes[0].Text != "-lr 0.1\nconverged" || notes[1].Text != "train passed" || notes[1].AttemptID != attempt {
		t.Fatalf("rotari_run_summary notes = %+v", notes)
	}
}
