package web

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

type pageNote struct {
	ID        string `json:"id"`
	Page      string `json:"page"`
	AttemptID string `json:"attempt_id"`
	Title     string `json:"title"`
	Text      string `json:"text"`
	Revision  int    `json:"revision"`
}

type pageNoteChange struct {
	Page      string   `json:"page"`
	Note      pageNote `json:"note"`
	Revisions []struct {
		Revision int    `json:"revision"`
		Title    string `json:"title"`
		Text     string `json:"text"`
	} `json:"revisions"`
}

func decodeNote(t *testing.T, what, body string) pageNoteChange {
	t.Helper()
	var change pageNoteChange
	if err := json.Unmarshal([]byte(body), &change); err != nil || change.Note.ID == "" {
		t.Fatalf("%s = %v: %s", what, err, body)
	}
	return change
}

func sendNote(t *testing.T, e *support.Env, method, base string, body map[string]any) support.HTTPResult {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return e.HTTPDo(method, base+"/api/notes", map[string]string{"Content-Type": "application/json"}, string(encoded))
}

// TestNotesOnEveryPage adds a note on each kind of page from the command line
// or the Web API, changes it through the other, and checks that both show it,
// with what it said before, until it is removed.
func TestNotesOnEveryPage(t *testing.T) {
	covers(t, "WEB-114")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "評価", "--job-name", "train", "--", "true")
	e.MustRotari("run", "-p", "評価", "--quiet")
	var shown struct {
		RunID   string `json:"run_id"`
		Summary struct {
			Results []struct {
				AttemptID string `json:"attempt_id"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "評価", "--json").Stdout), &shown); err != nil || len(shown.Summary.Results) != 1 {
		t.Fatalf("show --json: %v, %+v", err, shown)
	}
	runPage, attempt := "project/評価/run/"+shown.RunID, shown.Summary.Results[0].AttemptID
	base := e.StartWeb()

	for _, test := range []struct {
		args          []string
		page, attempt string
	}{
		{nil, "/", ""},
		{[]string{"-p", "評価"}, "project/評価", ""},
		{[]string{"--page", "home"}, "home", ""},
		{[]string{"--page", runPage}, runPage, ""},
		{[]string{"--page", shown.RunID}, runPage, ""},
		{[]string{"--page", attempt}, runPage, attempt},
	} {
		args := append([]string{"notes", "add", "--json", "--title", "First"}, test.args...)
		added := decodeNote(t, "rotari notes add", e.MustRotari(append(args, "**one**")...).Stdout)
		if added.Page != test.page || added.Note.AttemptID != test.attempt || added.Note.Revision != 1 {
			t.Fatalf("rotari %v = %+v, want page %s", args, added, test.page)
		}
		id := added.Note.ID
		changed := sendNote(t, e, "PUT", base, map[string]any{"page": test.page, "id": id, "text": "two"})
		if changed.Status != 200 || decodeNote(t, "PUT", changed.Body).Note.Title != "First" {
			t.Fatalf("PUT on %s = %d: %s", test.page, changed.Status, changed.Body)
		}
		// Without --page, the note is found by its ID.
		e.MustRotari("notes", "append", id, "three")
		revisions := e.HTTPGet(base + "/api/notes?page=" + url.QueryEscape(test.page) + "&id=" + id)
		history := decodeNote(t, "GET with id", revisions.Body)
		if history.Note.Text != "two\nthree" || len(history.Revisions) != 3 || history.Revisions[0].Text != "**one**" {
			t.Fatalf("revisions on %s = %+v", test.page, history)
		}
		if first := e.MustRotari("notes", "show", "--revision", "1", id).Stdout; !strings.Contains(first, "**one**") || strings.Contains(first, "three") {
			t.Errorf("notes show --revision 1:\n%s", first)
		}
		if listed := e.HTTPGet(base + "/api/notes?q=THREE"); listed.Status != 200 || !strings.Contains(listed.Body, id) {
			t.Errorf("GET /api/notes?q= = %d: %s", listed.Status, listed.Body)
		}
		if removed := sendNote(t, e, "DELETE", base, map[string]any{"page": test.page, "id": id}); removed.Status != 200 {
			t.Fatalf("DELETE on %s = %d: %s", test.page, removed.Status, removed.Body)
		}
		if listed := e.MustRotari("notes", "list").Stdout; !strings.Contains(listed, "No notes found.") {
			t.Fatalf("notes after the removal:\n%s", listed)
		}
		if again := e.Rotari("notes", "append", id, "x"); again.Code == 0 {
			t.Errorf("a removed note was changed: %s", again)
		}
	}

	posted := sendNote(t, e, "POST", base, map[string]any{"page": "project/評価", "title": "From the browser", "text": "- a\n- b"})
	note := decodeNote(t, "POST", posted.Body).Note
	if posted.Status != 200 || !strings.Contains(e.MustRotari("notes", "list", "--page", "project/評価").Stdout, note.ID) {
		t.Fatalf("POST = %d: %s", posted.Status, posted.Body)
	}
	for name, body := range map[string]map[string]any{
		"blank text":    {"page": "/", "text": " "},
		"no page":       {"text": "x"},
		"unknown run":   {"page": "project/評価/run/20990101-000000-ffffffff", "text": "x"},
		"path as a run": {"page": "project/評価/run/..", "text": "x"},
		"long title":    {"page": "/", "title": strings.Repeat("x", 201), "text": "x"},
	} {
		if refused := sendNote(t, e, "POST", base, body); refused.Status != 400 {
			t.Errorf("%s: POST = %d: %s", name, refused.Status, refused.Body)
		}
	}
	for _, args := range [][]string{
		{"notes"}, {"notes", "add"}, {"notes", "add", shown.RunID, "--page", "x"}, {"notes", "add", "--page", "", "x"}, {"notes", "add", "-p", "../x", "x"},
		{"notes", "update", note.ID}, {"notes", "update", "--page", "/", note.ID, "x"}, {"notes", "show", "--revision", "2", note.ID},
		{"notes", "remove", "nosuch"}, {"notes", "remove", note.ID, "x"}, {"notes", "list", "--search", " "}, {"notes", "list", "-p", "評価"},
	} {
		if args[len(args)-1] == "x" && len(args) == 5 && args[2] == shown.RunID {
			continue // options are read before the text, so this is text
		}
		if refused := e.Rotari(args...); refused.Code == 0 {
			t.Errorf("rotari %v succeeded: %s", args, refused.Stdout)
		}
	}
	if pages := e.MustRotari("notes", "list", "--json").Stdout; strings.Count(pages, `"id"`) != 1 {
		t.Errorf("notes after the refused changes:\n%s", pages)
	}
}

// TestNotesAPIReadOnly checks that a read-only server shows notes and refuses
// every change, and that an unknown method is refused.
func TestNotesAPIReadOnly(t *testing.T) {
	covers(t, "WEB-114")
	e := support.NewEnv(t)
	id := decodeNote(t, "rotari notes add", e.MustRotari("notes", "add", "--json", "kept").Stdout).Note.ID
	base := e.StartWeb("--allow-control=false")
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		if response := sendNote(t, e, method, base, map[string]any{"page": "/", "id": id, "text": "x"}); response.Status != 403 {
			t.Errorf("read-only %s = %d: %s", method, response.Status, response.Body)
		}
	}
	if response := sendNote(t, e, "PATCH", base, map[string]any{}); response.Status != 405 {
		t.Errorf("PATCH = %d: %s", response.Status, response.Body)
	}
	if response := e.HTTPGet(base + "/api/notes?page=" + url.QueryEscape("/")); response.Status != 200 || !strings.Contains(response.Body, `"text":"kept"`) {
		t.Errorf("read-only GET = %d: %s", response.Status, response.Body)
	}
}
