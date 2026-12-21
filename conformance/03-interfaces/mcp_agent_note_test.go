package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestMCPAgentNoteAddsNotesToARunAndAnAttempt checks that the agent
// profile's rotari_note adds a note to a finished run and to one job
// attempt of it without a preview, as rotari note does, that show and
// rotari_run_summary report them, and that a call naming both targets is
// refused before anything is written.
func TestMCPAgentNoteAddsNotesToARunAndAnAttempt(t *testing.T) {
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

	if message := session.call("rotari_note", map[string]any{"run_id": started.RunID, "attempt_id": attempt, "text": "both"}, nil); !strings.Contains(message, "not both") {
		t.Fatalf("note naming both targets: %q, want a refusal", message)
	}
	var added struct {
		Project   string `json:"project"`
		RunID     string `json:"run_id"`
		JobID     string `json:"job_id"`
		AttemptID string `json:"attempt_id"`
	}
	if message := session.call("rotari_note", map[string]any{"run_id": started.RunID, "text": "-lr 0.1\nconverged"}, &added); message != "" || added.Project != "p1" || added.RunID != started.RunID || added.AttemptID != "" {
		t.Fatalf("note on the run: %q %+v", message, added)
	}
	added.AttemptID = ""
	if message := session.call("rotari_note", map[string]any{"attempt_id": attempt, "text": "train passed"}, &added); message != "" || added.RunID != started.RunID || added.AttemptID != attempt || added.JobID == "" {
		t.Fatalf("note on the attempt: %q %+v", message, added)
	}

	shownText := e.MustRotari("show", "-p", "p1", "-r", started.RunID).Stdout
	for _, want := range []string{"-lr 0.1", "converged", "train passed"} {
		if !strings.Contains(shownText, want) {
			t.Errorf("show does not list note text %q:\n%s", want, shownText)
		}
	}
	if strings.Contains(shownText, "both") {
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
