package state

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestRunNotesAppendInOrder(t *testing.T) {
	runDir := t.TempDir()
	if notes, err := LoadRunNotes(runDir); err != nil || len(notes) != 0 {
		t.Fatalf("LoadRunNotes of a run without notes = %+v, %v", notes, err)
	}
	written := []model.NoteRecord{{At: "t1", Text: "why"}, {At: "t2", JobID: "j", AttemptID: "att_x", Text: "line one\nline two"}}
	for _, note := range written {
		if err := AppendNoteRecord(runDir, note); err != nil {
			t.Fatal(err)
		}
	}
	notes, err := LoadRunNotes(runDir)
	if err != nil || len(notes) != 2 || notes[0].ID == "" || notes[1].ID == "" || notes[0].ID == notes[1].ID {
		t.Fatalf("LoadRunNotes = %+v, %v; want two notes with IDs of their own", notes, err)
	}
	for index, record := range written {
		want := model.Note{
			ID: notes[index].ID, JobID: record.JobID, AttemptID: record.AttemptID, Text: record.Text,
			CreatedAt: record.At, UpdatedAt: record.At, Revision: 1,
		}
		if !reflect.DeepEqual(notes[index], want) {
			t.Errorf("note %d = %+v, want %+v", index, notes[index], want)
		}
	}
}

func TestLoadRunNotesReportsAMalformedLine(t *testing.T) {
	runDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(runDir, NotesFileName), []byte("{\"text\":\"ok\"}\nnot json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRunNotes(runDir); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("LoadRunNotes error = %v, want one naming line 2", err)
	}
}

// TestNotesWithoutAnIDKeepTheOneTheyAreGiven checks that a note written before
// notes had IDs can be changed by the ID it is listed with, which later lines
// do not alter, even when two such notes say the same.
func TestNotesWithoutAnIDKeepTheOneTheyAreGiven(t *testing.T) {
	runDir := t.TempDir()
	same := `{"at":"2026-10-10T09:00:00Z","text":"again"}` + "\n"
	if err := os.WriteFile(filepath.Join(runDir, NotesFileName), []byte(same+same), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := LoadRunNotes(runDir)
	if err != nil || len(before) != 2 || before[0].ID == before[1].ID {
		t.Fatalf("LoadRunNotes = %+v, %v; want two notes with different IDs", before, err)
	}
	if err := AppendNoteRecord(runDir, model.NoteRecord{ID: before[1].ID, At: "2026-10-11T09:00:00Z", Text: "changed"}); err != nil {
		t.Fatal(err)
	}
	after, err := LoadRunNotes(runDir)
	if err != nil || len(after) != 2 || !reflect.DeepEqual(after[0], before[0]) || after[1].ID != before[1].ID || after[1].Text != "changed" || after[1].Revision != 2 {
		t.Fatalf("notes after the change = %+v, %v; want only the second changed", after, err)
	}
}
