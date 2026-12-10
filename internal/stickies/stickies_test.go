package stickies

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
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
		"long page":      {strings.Repeat("p", MaxPageKeyBytes+1), []Note{ok}},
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
