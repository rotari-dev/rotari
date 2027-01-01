package model

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNoteText(t *testing.T) {
	if text, err := NoteText("  retry after the fix \n"); err != nil || text != "retry after the fix" {
		t.Fatalf("NoteText trims to %q, %v", text, err)
	}
	for _, bad := range []string{"", " \n\t", strings.Repeat("x", MaxNoteLength+1)} {
		if _, err := NoteText(bad); err == nil {
			t.Errorf("NoteText(%d characters) accepted an invalid note", len(bad))
		}
	}
	if _, err := NoteText(strings.Repeat("あ", MaxNoteLength)); err != nil {
		t.Errorf("NoteText counted bytes instead of characters: %v", err)
	}
}

func TestRunNotesForSeparatesRunAndJobNotes(t *testing.T) {
	notes := []Note{{Text: "run"}, {JobID: "a", Text: "a1"}, {JobID: "b", Text: "b"}, {JobID: "a", Text: "a2"}}
	if got := RunNotesFor(notes, ""); len(got) != 1 || got[0].Text != "run" {
		t.Errorf("run notes = %+v", got)
	}
	if got := RunNotesFor(notes, "a"); len(got) != 2 || got[0].Text != "a1" || got[1].Text != "a2" {
		t.Errorf("job a notes = %+v", got)
	}
}

func TestFormatRunNote(t *testing.T) {
	at := "2026-10-10T09:00:00Z"
	stamp := FormatDisplayTimestampIn(at, time.Local)
	for _, test := range []struct {
		note  Note
		label string
		want  string
	}{
		{Note{CreatedAt: at, Text: "first sweep"}, "", stamp + " first sweep"},
		{Note{CreatedAt: at, JobID: "j1", Text: "NaN is expected"}, "train[3]", stamp + " [train[3]] NaN is expected"},
		{Note{CreatedAt: at, JobID: "j1", Text: "no name"}, "", stamp + " [j1] no name"},
		{Note{CreatedAt: at, Text: "two\nlines"}, "", stamp + " two\n  lines"},
		{Note{CreatedAt: at, Title: "Sweep", Text: "two\nlines"}, "", stamp + " Sweep\n  two\n  lines"},
	} {
		if got := FormatRunNote(test.note, test.label); got != test.want {
			t.Errorf("FormatRunNote(%+v, %q) = %q, want %q", test.note, test.label, got, test.want)
		}
	}
}

func TestNoteTitle(t *testing.T) {
	if title, err := NoteTitle("  LR sweep \n"); err != nil || title != "LR sweep" {
		t.Fatalf("NoteTitle trims to %q, %v", title, err)
	}
	if title, err := NoteTitle(strings.Repeat("あ", MaxNoteTitleLength)); err != nil || title == "" {
		t.Errorf("NoteTitle counted bytes instead of characters: %v", err)
	}
	for _, bad := range []string{"two\nlines", "two\rlines", "\xff", strings.Repeat("x", MaxNoteTitleLength+1)} {
		if _, err := NoteTitle(bad); err == nil {
			t.Errorf("NoteTitle(%q) accepted an invalid title", bad)
		}
	}
}

func TestFoldNotesKeepsTheLastContentAndDropsRemovedNotes(t *testing.T) {
	records := []NoteRecord{
		{At: "t1", ID: "a", Title: "first", Text: "a1"},
		{At: "t2", ID: "b", JobID: "j", AttemptID: "att_x", Text: "b1"},
		{At: "t3", ID: "a", Text: "a2"},
		{At: "t4", ID: "b", Removed: true},
		{At: "t5", ID: "b", Text: "written after the removal"},
		{At: "t6", ID: "c", Text: "c1"},
	}
	want := []Note{
		{ID: "a", Text: "a2", CreatedAt: "t1", UpdatedAt: "t3", Revision: 2},
		{ID: "c", Text: "c1", CreatedAt: "t6", UpdatedAt: "t6", Revision: 1},
	}
	if got := FoldNotes(records); !reflect.DeepEqual(got, want) {
		t.Errorf("FoldNotes = %+v, want %+v", got, want)
	}
	revisions := []NoteRevision{{Revision: 1, At: "t1", Title: "first", Text: "a1"}, {Revision: 2, At: "t3", Text: "a2"}}
	if got := NoteRevisions(records, "a"); !reflect.DeepEqual(got, revisions) {
		t.Errorf("NoteRevisions = %+v, want %+v", got, revisions)
	}
}
