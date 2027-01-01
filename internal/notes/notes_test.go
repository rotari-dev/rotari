package notes

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/pagekey"
	"github.com/rotari-dev/rotari/internal/state"
)

const (
	testRunID  = "20261010-090000-aaaaaaaa"
	otherRunID = "20261010-090000-bbbbbbbb"
)

var testNow = time.Date(2026, 10, 10, 9, 30, 0, 0, time.UTC)

// newRun makes a basedir with one run of project demo that has one attempt.
func newRun(t *testing.T) (baseDir, runDir, attemptID string) {
	t.Helper()
	baseDir = t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	runDir = filepath.Join(paths.RunsDir, testRunID)
	attemptID = state.MakeAttemptID(testRunID, "job1", 0)
	attemptDir, err := state.SpecificAttemptJobDir(runDir, "job1", attemptID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(attemptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return baseDir, runDir, attemptID
}

// TestNotesOnEveryPage adds, changes, and removes a note on each kind of page,
// and checks that its history stays and that the other pages keep theirs.
func TestNotesOnEveryPage(t *testing.T) {
	baseDir, runDir, _ := newRun(t)
	pages := []string{pagekey.Root, "home", "project/demo", "project/日本語", "compare?a=1&b=../2", pagekey.OfRun("demo", testRunID)}
	added := map[string]model.Note{}
	for _, page := range pages {
		note, err := Add(baseDir, page, Draft{Title: " On it ", Text: "  about " + page + "\n"}, testNow)
		want := model.Note{
			ID: note.ID, Page: page, Title: "On it", Text: "about " + page,
			CreatedAt: "2026-10-10T09:30:00Z", UpdatedAt: "2026-10-10T09:30:00Z", Revision: 1,
		}
		if err != nil || note.ID == "" || !reflect.DeepEqual(note, want) {
			t.Fatalf("Add(%s) = %+v, %v; want %+v", page, note, err, want)
		}
		added[page] = note
	}
	for index, page := range pages {
		id := added[page].ID
		later := testNow.Add(time.Duration(index+1) * time.Minute)
		text, title := "anew", ""
		if note, err := Update(baseDir, page, id, Change{Text: &text}, later); err != nil || note.Text != "anew" || note.Title != "On it" || note.Revision != 2 {
			t.Fatalf("%s: Update(text) = %+v, %v", page, note, err)
		}
		if note, err := Update(baseDir, page, id, Change{Title: &title}, later); err != nil || note.Text != "anew" || note.Title != "" || note.Revision != 3 {
			t.Fatalf("%s: Update(title) = %+v, %v", page, note, err)
		}
		note, err := Append(baseDir, page, id, "more", later)
		if err != nil || note.Text != "anew\nmore" || note.Revision != 4 || note.CreatedAt != added[page].CreatedAt || note.UpdatedAt == note.CreatedAt {
			t.Fatalf("%s: Append() = %+v, %v", page, note, err)
		}
		shown, revisions, err := Show(baseDir, page, id)
		if err != nil || !reflect.DeepEqual(shown, note) || len(revisions) != 4 || revisions[0].Text != "about "+page || revisions[0].Title != "On it" {
			t.Fatalf("%s: Show() = %+v, %+v, %v", page, shown, revisions, err)
		}
		if found, err := PagesWith(baseDir, id); err != nil || len(found) != 1 || found[0] != page {
			t.Fatalf("PagesWith(the note of %s) = %q, %v", page, found, err)
		}
	}
	if listed, err := Pages(baseDir); err != nil || len(listed) != len(pages) {
		t.Fatalf("Pages() = %+v, %v; want %d pages", listed, err, len(pages))
	}
	if records, err := state.LoadNoteRecords(runDir); err != nil || len(records) != 4 || records[0].Page != "" {
		t.Fatalf("the run's own file = %+v, %v; want its 4 records without a page", records, err)
	}
	for index, page := range pages {
		if removed, err := Remove(baseDir, page, added[page].ID, testNow); err != nil || removed.Text != "anew\nmore" {
			t.Fatalf("Remove() from %s = %+v, %v; want the note as it was", page, removed, err)
		}
		if loaded, err := Load(baseDir, page); err != nil || len(loaded) != 0 {
			t.Fatalf("notes of %s after the removal = %+v, %v", page, loaded, err)
		}
		if _, err := Append(baseDir, page, added[page].ID, "x", testNow); err == nil {
			t.Errorf("Append() to a note removed from %s succeeded", page)
		}
		if left, err := Pages(baseDir); err != nil || len(left) != len(pages)-index-1 {
			t.Fatalf("pages after removing %s's note = %+v, %v", page, left, err)
		}
	}
}

func TestAddToAnAttemptNamesItsJob(t *testing.T) {
	baseDir, _, attemptID := newRun(t)
	page := pagekey.OfRun("demo", testRunID)
	note, err := Add(baseDir, page, Draft{AttemptID: attemptID, Text: "NaN is expected"}, testNow)
	if err != nil || note.JobID != "job1" || note.AttemptID != attemptID {
		t.Fatalf("Add() = %+v, %v", note, err)
	}
	if changed, err := Append(baseDir, page, note.ID, "still", testNow); err != nil || changed.JobID != "job1" || changed.AttemptID != attemptID {
		t.Fatalf("Append() = %+v, %v; want it still on the attempt", changed, err)
	}
}

func TestRefusedChangesWriteNothing(t *testing.T) {
	baseDir, _, attemptID := newRun(t)
	page := pagekey.OfRun("demo", testRunID)
	note, err := Add(baseDir, page, Draft{Text: "kept"}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, page string
		draft      Draft
		want       string
	}{
		{"empty text", page, Draft{Text: " "}, "must not be empty"},
		{"long title", page, Draft{Title: strings.Repeat("x", model.MaxNoteTitleLength+1), Text: "x"}, "title"},
		{"no page", "", Draft{Text: "x"}, "page"},
		{"unknown run", pagekey.OfRun("demo", otherRunID), Draft{Text: "x"}, "not found"},
		{"path as the run", "project/demo/run/..", Draft{Text: "x"}, ""},
		{"backslash path as the run", `project/demo/run/..\x`, Draft{Text: "x"}, ""},
		{"path as the project", "project/../run/" + testRunID, Draft{Text: "x"}, ""},
		{"attempt of another run", page, Draft{AttemptID: state.MakeAttemptID(otherRunID, "job1", 0), Text: "x"}, "belongs to run"},
		{"unknown attempt", page, Draft{AttemptID: state.MakeAttemptID(testRunID, "job1", 1), Text: "x"}, "not found"},
		{"attempt beside a page that is no run's", "project/demo", Draft{AttemptID: attemptID, Text: "x"}, "page of its run"},
	} {
		if added, err := Add(baseDir, test.page, test.draft, testNow); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: Add() = %+v, %v; want an error with %q", test.name, added, err, test.want)
		}
	}
	blank, long, same := " ", strings.Repeat("x", model.MaxNoteLength), "kept"
	for name, change := range map[string]func() (model.Note, error){
		"nothing to change": func() (model.Note, error) { return Update(baseDir, page, note.ID, Change{}, testNow) },
		"blank text":        func() (model.Note, error) { return Update(baseDir, page, note.ID, Change{Text: &blank}, testNow) },
		"blank append":      func() (model.Note, error) { return Append(baseDir, page, note.ID, blank, testNow) },
		"append too long":   func() (model.Note, error) { return Append(baseDir, page, note.ID, long, testNow) },
		"unknown note":      func() (model.Note, error) { return Update(baseDir, page, "none", Change{Text: &same}, testNow) },
		"note of another page": func() (model.Note, error) {
			return Remove(baseDir, "project/demo", note.ID, testNow)
		},
	} {
		if got, err := change(); err == nil {
			t.Errorf("%s: got %+v, want an error", name, got)
		}
	}
	if got, err := Update(baseDir, page, note.ID, Change{Text: &same}, testNow.Add(time.Hour)); err != nil || !reflect.DeepEqual(got, note) {
		t.Errorf("Update() with the same text = %+v, %v; want no new revision", got, err)
	}
	if pages, err := Pages(baseDir); err != nil || len(pages) != 1 || len(pages[0].Notes) != 1 || !reflect.DeepEqual(pages[0].Notes[0], note) {
		t.Fatalf("notes after the refused changes = %+v, %v; want only %+v", pages, err, note)
	}
}

func TestAppendsAtTheSameTimeAreAllKept(t *testing.T) {
	baseDir := t.TempDir()
	note, err := Add(baseDir, pagekey.Root, Draft{Text: "start"}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	const writers = 8
	errs := make([]error, writers)
	var group sync.WaitGroup
	for index := range writers {
		group.Go(func() {
			_, errs[index] = Append(baseDir, pagekey.Root, note.ID, fmt.Sprintf("line-%d", index), testNow)
		})
	}
	group.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := Load(baseDir, pagekey.Root)
	if err != nil || len(loaded) != 1 || loaded[0].Revision != writers+1 {
		t.Fatalf("Load() = %+v, %v; want revision %d", loaded, err, writers+1)
	}
	for index := range writers {
		if !strings.Contains(loaded[0].Text, fmt.Sprintf("line-%d", index)) {
			t.Errorf("line-%d was lost: %q", index, loaded[0].Text)
		}
	}
}

func TestSearchAndLatestFirst(t *testing.T) {
	pages := []Page{
		{Page: "a", Notes: []model.Note{{ID: "a1", Title: "LR sweep", Text: "seed 4", UpdatedAt: "2026-01-01T00:00:00Z"}, {ID: "a2", Text: "seed", UpdatedAt: "2026-01-03T00:00:00Z"}}},
		{Page: "b", Notes: []model.Note{{ID: "b1", Text: "other", UpdatedAt: "2026-01-04T00:00:00Z"}}},
	}
	// Words may be in the title and the text.
	if got, err := Search(pages, " SEED sweep "); err != nil || len(got) != 1 || len(got[0].Notes) != 1 || got[0].Notes[0].ID != "a1" {
		t.Errorf("Search() = %+v, %v", got, err)
	}
	if got, err := Search(pages, "absent"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("Search(absent) = %+v, %v", got, err)
	}
	if _, err := Search(pages, " \t"); err == nil {
		t.Error("a query without words was accepted")
	}
	got := LatestFirst(pages)
	if got[0].Page != "b" || got[1].Notes[0].ID != "a2" || pages[0].Notes[0].ID != "a1" {
		t.Errorf("LatestFirst() = %+v, argument now %+v", got, pages)
	}
}

func TestPagesOfAMissingBaseDirIsEmpty(t *testing.T) {
	if pages, err := Pages(filepath.Join(t.TempDir(), "none")); err != nil || pages == nil || len(pages) != 0 {
		t.Fatalf("Pages() = %+v, %v", pages, err)
	}
}
