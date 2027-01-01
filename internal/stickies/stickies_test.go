package stickies

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/pagekey"
)

func TestSaveLoadRoundTripAndRemoval(t *testing.T) {
	dir := t.TempDir()
	notes := []Note{{ID: "a", Text: "check this", Color: "pink", X: 10, Y: 20.5, Width: 300, Height: 200, CreatedAt: "2026-11-18T14:00:00+09:00"}}
	if _, err := Save(dir, "projects/demo", notes); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, "projects/demo")
	// A note new to its page was last updated when it was made.
	want := notes[0]
	want.UpdatedAt = want.CreatedAt
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("Load() = %#v, %v", got, err)
	}
	other, err := Load(dir, "projects/other")
	if err != nil || other == nil || len(other) != 0 {
		t.Fatalf("Load(other) = %#v, %v", other, err)
	}
	if _, err := Save(dir, "projects/demo", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := Load(dir, "projects/demo"); len(got) != 0 {
		t.Fatalf("notes after removal = %#v", got)
	}
}

func TestSaveRejectsInvalidNotes(t *testing.T) {
	ok := Note{ID: "a", Color: "yellow"}
	for name, test := range map[string]struct {
		page  string
		notes []Note
	}{
		"empty page":     {"", []Note{ok}},
		"empty id":       {"p", []Note{{Color: "yellow"}}},
		"duplicate id":   {"p", []Note{ok, ok}},
		"unknown color":  {"p", []Note{{ID: "a", Color: "red"}}},
		"narrow note":    {"p", []Note{{ID: "a", Color: "yellow", Width: 50}}},
		"huge note":      {"p", []Note{{ID: "a", Color: "yellow", Height: MaxSize + 1}}},
		"negative x":     {"p", []Note{{ID: "a", Color: "yellow", X: -1}}},
		"long text":      {"p", []Note{{ID: "a", Color: "yellow", Text: strings.Repeat("x", MaxTextRunes+1)}}},
		"too many notes": {"p", make([]Note, MaxNotesPerPage+1)},
		"long page":      {strings.Repeat("p", pagekey.MaxBytes+1), []Note{ok}},
	} {
		if _, err := Save(t.TempDir(), test.page, test.notes); err == nil {
			t.Errorf("%s: Save() succeeded", name)
		}
	}
}

func TestPagesListsPagesWithNotesInOrder(t *testing.T) {
	dir := t.TempDir()
	if pages, err := Pages(dir); err != nil || len(pages) != 0 {
		t.Fatalf("Pages() of an empty basedir = %#v, %v", pages, err)
	}
	for _, page := range []string{"projects/b", "/", "projects/a"} {
		if _, err := Save(dir, page, []Note{{ID: "n", Color: "yellow", Text: page}}); err != nil {
			t.Fatal(err)
		}
	}
	pages, err := Pages(dir)
	if err != nil || len(pages) != 3 || pages[0].Page != "/" || pages[1].Page != "projects/a" || pages[2].Page != "projects/b" {
		t.Fatalf("Pages() = %#v, %v", pages, err)
	}
}

func TestSaveFillsAndChecksCreationTime(t *testing.T) {
	dir := t.TempDir()
	if _, err := Save(dir, "p", []Note{{ID: "a", Color: "yellow"}}); err != nil {
		t.Fatal(err)
	}
	got, _ := Load(dir, "p")
	if _, err := time.Parse(time.RFC3339, got[0].CreatedAt); err != nil {
		t.Fatalf("created_at = %q", got[0].CreatedAt)
	}
	if _, err := Save(dir, "p", []Note{{ID: "a", Color: "yellow", CreatedAt: "yesterday"}}); err == nil {
		t.Fatal("Save() accepted a created_at that is not RFC 3339")
	}
}

func TestSaveSeenDoesNotRestoreADeletedNote(t *testing.T) {
	dir := t.TempDir()
	initial := []Note{{ID: "a", Color: "yellow"}, {ID: "b", Color: "pink"}}
	if _, err := Save(dir, "p", initial); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveSeen(dir, "p", initial[:1], []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}

	// A browser that still has its original copy must not restore b.
	got, err := SaveSeen(dir, "p", initial, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("stale save restored the deleted note: %#v", got)
	}
}

func TestFullReplacementDeletionBlocksStaleSaveAndCanBeRestored(t *testing.T) {
	dir := t.TempDir()
	initial := []Note{{ID: "a", Color: "yellow"}, {ID: "b", Color: "pink"}}
	if _, err := Save(dir, "p", initial); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(dir, "p", initial[:1]); err != nil {
		t.Fatal(err)
	}
	got, err := SaveSeen(dir, "p", initial, []string{"a", "b"})
	if err != nil || len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("a stale save after a full replacement = %#v, %v", got, err)
	}
	got, err = Save(dir, "p", initial)
	if err != nil || len(got) != 2 || got[1].ID != "b" {
		t.Fatalf("an explicit full replacement did not restore b: %#v, %v", got, err)
	}
}

func TestSaveWithoutCreatedAtKeepsStoredCreationTime(t *testing.T) {
	dir := t.TempDir()
	const createdAt = "2021-06-15T12:00:00Z"
	initial := Note{ID: "a", Text: "original", Color: "yellow", CreatedAt: createdAt}
	if _, err := Save(dir, "p", []Note{initial}); err != nil {
		t.Fatal(err)
	}

	got, err := SaveSeen(dir, "p", []Note{{ID: "a", Text: "original", Color: "yellow"}}, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].CreatedAt != createdAt {
		t.Fatalf("save without created_at changed the creation time: %#v", got)
	}
}

// A save sets a note's update time when its text or colour changes and keeps
// it when the note is only moved or resized, whatever the caller sends; a
// note new to the page gets its creation time, and a note stored without an
// update time reads as its creation time.
func TestSaveSetsUpdateTimeWhenTextOrColorChanges(t *testing.T) {
	dir := t.TempDir()
	const old = "2020-06-15T12:00:00Z"
	stored := `{"pages":{"p":[` +
		`{"id":"moved","text":"m","color":"yellow","created_at":"` + old + `"},` +
		`{"id":"edited","text":"e","color":"yellow","created_at":"` + old + `"},` +
		`{"id":"recolored","text":"r","color":"yellow","created_at":"` + old + `"}]}}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(stored), 0o600); err != nil {
		t.Fatal(err)
	}
	notes, err := Load(dir, "p")
	if err != nil || len(notes) != 3 || notes[0].UpdatedAt != old {
		t.Fatalf("Load() of notes without an update time = %#v, %v", notes, err)
	}
	notes[0].X, notes[0].Width, notes[0].UpdatedAt = 50, 300, "2030-01-01T00:00:00Z"
	notes[1].Text = "e, edited"
	notes[2].Color = "pink"
	notes = append(notes, Note{ID: "new", Color: "blue", CreatedAt: "2021-06-15T12:00:00Z"})
	before := time.Now().Add(-time.Second)
	saved, err := SaveSeen(dir, "p", notes, nil)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, _ := Load(dir, "p")
	for _, got := range [][]Note{saved, reloaded} {
		if got[0].UpdatedAt != old || got[3].UpdatedAt != "2021-06-15T12:00:00Z" {
			t.Errorf("moved = %q, new = %q", got[0].UpdatedAt, got[3].UpdatedAt)
		}
		for _, changed := range got[1:3] {
			if updated, err := time.Parse(time.RFC3339, changed.UpdatedAt); err != nil || updated.Before(before) {
				t.Errorf("%s updated_at = %q, want the time of the save", changed.ID, changed.UpdatedAt)
			}
		}
	}
	added, err := Add(dir, "p", "from an agent")
	if err != nil || added.UpdatedAt == "" || added.UpdatedAt != added.CreatedAt {
		t.Fatalf("Add() = %#v, %v", added, err)
	}
}

// LatestFirst orders notes, and pages by their newest note, by when they were
// last updated, comparing times rather than their text, and leaves the pages
// it is given as they were.
func TestLatestFirstOrdersByUpdateTime(t *testing.T) {
	pages := []Page{
		// a2 is 2020-01-01T15:00Z, after a1 but before b1, though its text
		// sorts after b1's.
		{Page: "a", Notes: []Note{{ID: "a1", UpdatedAt: "2020-01-01T00:00:00Z"}, {ID: "a2", UpdatedAt: "2020-01-02T00:00:00+09:00"}}},
		{Page: "b", Notes: []Note{{ID: "b1", CreatedAt: "2020-01-01T20:00:00Z"}}},
	}
	got := LatestFirst(pages)
	var order []string
	for _, entry := range got {
		for _, note := range entry.Notes {
			order = append(order, entry.Page+":"+note.ID)
		}
	}
	if strings.Join(order, " ") != "b:b1 a:a2 a:a1" {
		t.Fatalf("LatestFirst() order = %v", order)
	}
	if pages[0].Page != "a" || pages[0].Notes[0].ID != "a1" {
		t.Fatalf("LatestFirst() changed its argument: %#v", pages)
	}
}

func TestSearchMatchesEveryWordIgnoringCase(t *testing.T) {
	pages := []Page{
		{Page: "/", Notes: []Note{{ID: "a", Text: "Re-run SEED 2"}, {ID: "b", Text: "seed only"}}},
		{Page: "projects/x", Notes: []Note{{ID: "c", Text: "other"}}},
	}
	got, err := Search(pages, "  seed RE-run ")
	if err != nil || len(got) != 1 || got[0].Page != "/" || len(got[0].Notes) != 1 || got[0].Notes[0].ID != "a" {
		t.Fatalf("Search() = %#v, %v", got, err)
	}
	if got, err := Search(pages, "absent"); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Search(absent) = %#v, %v", got, err)
	}
	if _, err := Search(pages, " \t"); err == nil {
		t.Fatal("a query without words was accepted")
	}
}

// Add puts a note after the page's notes, each with its own ID and the next
// colour, and refuses a note without text or beyond a page's limit.
func TestAddKeepsThePageNotesAndRefusesEmptyText(t *testing.T) {
	dir := t.TempDir()
	if _, err := Save(dir, "p", []Note{{ID: "mine", Text: "kept", Color: "blue", X: 5, Y: 6}}); err != nil {
		t.Fatal(err)
	}
	first, err := Add(dir, "p", "from an agent")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Add(dir, "p", "and another")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, "p")
	if err != nil || len(got) != 3 || got[0].ID != "mine" || got[1] != first || got[2] != second {
		t.Fatalf("Load() = %#v, %v", got, err)
	}
	if first.ID == second.ID || first.Color != Colors[1] || second.Color != Colors[2] || first.CreatedAt == "" {
		t.Errorf("added notes = %#v, %#v", first, second)
	}
	for _, text := range []string{"", " \n "} {
		if _, err := Add(dir, "p", text); err == nil {
			t.Errorf("Add(%q) succeeded", text)
		}
	}
	if _, err := Add(dir, "", "x"); err == nil {
		t.Error("Add() without a page succeeded")
	}
	full := make([]Note, MaxNotesPerPage)
	for index := range full {
		full[index] = Note{ID: strconv.Itoa(index), Color: "yellow"}
	}
	if _, err := Save(dir, "full", full); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(dir, "full", "one too many"); err == nil {
		t.Error("Add() beyond a page's limit succeeded")
	}
}

// SaveSeen replaces the notes a client has seen, including removing those it
// left out, and keeps after them the notes it has not seen.
func TestSaveSeenKeepsNotesTheClientHasNotSeen(t *testing.T) {
	dir := t.TempDir()
	if _, err := Save(dir, "p", []Note{{ID: "a", Color: "yellow"}, {ID: "b", Color: "yellow"}}); err != nil {
		t.Fatal(err)
	}
	added, err := Add(dir, "p", "put since the browser loaded the page")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := SaveSeen(dir, "p", []Note{{ID: "a", Text: "moved", Color: "pink", X: 40}, {ID: "c", Color: "green"}}, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := Load(dir, "p")
	ids := []string{}
	for _, note := range got {
		ids = append(ids, note.ID)
	}
	if strings.Join(ids, ",") != "a,c,"+added.ID || got[0].Text != "moved" || len(saved) != 3 || saved[2] != added {
		t.Fatalf("notes after SaveSeen = %#v, returned %#v", got, saved)
	}
	if _, err := SaveSeen(dir, "p", nil, []string{"a", "c", added.ID}); err != nil {
		t.Fatal(err)
	}
	if pages, _ := Pages(dir); len(pages) != 0 {
		t.Fatalf("a page whose seen notes were all removed is kept: %#v", pages)
	}
}

func TestSaveSeenKeepsTextChangedSinceTheClientReadIt(t *testing.T) {
	dir := t.TempDir()
	if _, err := Save(dir, "p", []Note{{ID: "a", Text: "first", Color: "yellow"}, {ID: "b", Text: "other", Color: "yellow"}}); err != nil {
		t.Fatal(err)
	}
	read, err := Load(dir, "p")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Append(dir, "p", "a", "appended"); err != nil {
		t.Fatal(err)
	}
	// The client changes both notes from what it read before the append.
	read[0].X, read[0].Text, read[0].Color = 300, "first, edited", "pink"
	read[1].Text = "other, edited"
	saved, err := SaveSeen(dir, "p", read, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	reloaded, _ := Load(dir, "p")
	for _, got := range [][]Note{saved, reloaded} {
		if got[0].Text != "first\nappended" || got[0].Color != "yellow" || got[0].X != 300 || got[1].Text != "other, edited" {
			t.Fatalf("notes after a save from before the append = %#v", got)
		}
	}
	// A note sent without an update time, as an older client sends it,
	// replaces the stored one.
	saved, err = SaveSeen(dir, "p", []Note{{ID: "a", Text: "replaced", Color: "yellow"}}, []string{"a"})
	if err != nil || saved[0].Text != "replaced" {
		t.Fatalf("SaveSeen() without updated_at = %#v, %v", saved, err)
	}
}

func TestAppendAddsALineToTheNote(t *testing.T) {
	dir := t.TempDir()
	const old = "2020-06-15T12:00:00Z"
	notes := []Note{
		{ID: "empty", Color: "yellow", CreatedAt: old},
		{ID: "ended", Text: "ends with a newline\n", Color: "yellow", CreatedAt: old},
		{ID: "full", Text: strings.Repeat("x", MaxTextRunes-1), Color: "yellow", CreatedAt: old},
	}
	if _, err := Save(dir, "p", notes); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(dir, "q", []Note{{ID: "empty", Text: "same id", Color: "pink"}}); err != nil {
		t.Fatal(err)
	}
	if pages, err := PagesWith(dir, "empty"); err != nil || strings.Join(pages, ",") != "p,q" {
		t.Fatalf("PagesWith(empty) = %q, %v", pages, err)
	}
	if pages, err := PagesWith(dir, "none"); err != nil || len(pages) != 0 {
		t.Fatalf("PagesWith(none) = %q, %v", pages, err)
	}
	before := time.Now().Add(-time.Second)
	for id, want := range map[string]string{"empty": "added", "ended": "ends with a newline\nadded"} {
		note, err := Append(dir, "p", id, "added")
		if err != nil || note.Text != want {
			t.Fatalf("Append(%s) = %#v, %v, want text %q", id, note, err, want)
		}
		if updated, err := time.Parse(time.RFC3339, note.UpdatedAt); err != nil || updated.Before(before) || note.CreatedAt != old {
			t.Errorf("Append(%s) times = created %q, updated %q", id, note.CreatedAt, note.UpdatedAt)
		}
	}
	if note, err := Append(dir, "p", "empty", "again"); err != nil || note.Text != "added\nagain" {
		t.Fatalf("second Append() = %#v, %v", note, err)
	}
	for name, test := range map[string]struct{ page, id, text string }{
		"blank text":   {"p", "empty", " \n"},
		"unknown id":   {"p", "none", "x"},
		"unknown page": {"r", "empty", "x"},
		"too long":     {"p", "full", "xy"},
	} {
		if note, err := Append(dir, test.page, test.id, test.text); err == nil {
			t.Errorf("%s: Append() = %#v, want an error", name, note)
		}
	}
	got, _ := Load(dir, "p")
	if got[2].Text != notes[2].Text || got[2].UpdatedAt != old {
		t.Fatalf("a refused Append() changed the note: %#v", got[2])
	}
	other, _ := Load(dir, "q")
	if other[0].Text != "same id" {
		t.Fatalf("Append() on p changed the note with the same id on q: %#v", other)
	}
}

func TestUpdateReplacesOnlyTheText(t *testing.T) {
	dir := t.TempDir()
	const old = "2020-06-15T12:00:00Z"
	stored := Note{ID: "a", Text: "first", Color: "pink", X: 5, Y: 6, Width: 300, Height: 200, CreatedAt: old}
	if _, err := Save(dir, "p", []Note{stored}); err != nil {
		t.Fatal(err)
	}
	got, err := Update(dir, "p", "a", "second")
	if err != nil || got.UpdatedAt == old {
		t.Fatalf("Update() = %#v, %v; want a new update time", got, err)
	}
	want := stored
	want.Text, want.UpdatedAt = "second", got.UpdatedAt
	if found, err := Find(dir, "p", "a"); err != nil || got != want || found != want {
		t.Fatalf("Update() = %#v, Find() = %#v, %v; want %#v", got, found, err, want)
	}
	for name, test := range map[string]struct{ page, id, text string }{
		"blank text":   {"p", "a", " \n"},
		"unknown id":   {"p", "none", "x"},
		"unknown page": {"q", "a", "x"},
		"too long":     {"p", "a", strings.Repeat("x", MaxTextRunes+1)},
	} {
		if note, err := Update(dir, test.page, test.id, test.text); err == nil {
			t.Errorf("%s: Update() = %#v, want an error", name, note)
		}
	}
	if found, err := Find(dir, "p", "a"); err != nil || found != want {
		t.Fatalf("a refused Update() changed the note: %#v, %v", found, err)
	}
}

// Remove takes only the named note, and a browser that still shows it does
// not bring it back.
func TestRemoveIsNotUndoneByAStaleSave(t *testing.T) {
	dir := t.TempDir()
	initial, err := Save(dir, "p", []Note{{ID: "a", Text: "keep", Color: "yellow"}, {ID: "b", Text: "gone", Color: "pink"}})
	if err != nil {
		t.Fatal(err)
	}
	if removed, err := Remove(dir, "p", "b"); err != nil || removed != initial[1] {
		t.Fatalf("Remove() = %#v, %v; want the note as it was", removed, err)
	}
	if _, err := Remove(dir, "p", "b"); err == nil {
		t.Error("Remove() of a note already removed succeeded")
	}
	if _, err := Find(dir, "p", "b"); err == nil {
		t.Error("Find() returned a removed note")
	}
	got, err := SaveSeen(dir, "p", initial, []string{"a", "b"})
	if err != nil || len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("a stale save after Remove() = %#v, %v", got, err)
	}
}
