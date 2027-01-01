package model

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Note is free text in Markdown that an agent or a person left on a page of
// the Web UI: on a run, why it was made or what it showed. A note on one job
// attempt is on its run's page and names the attempt.
type Note struct {
	ID string `json:"id"`
	// Page is the page's key (internal/pagekey); empty where the reader knows
	// the run, as in a run's own record.
	Page      string `json:"page,omitempty"`
	JobID     string `json:"job_id,omitempty"`
	AttemptID string `json:"attempt_id,omitempty"`
	Title     string `json:"title,omitempty"`
	Text      string `json:"text"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	// Revision counts the note's contents so far, from 1.
	Revision int `json:"revision"`
}

// NoteRecord is one line of a notes file: a new note, a later content of the
// note with the same ID, or its removal. Lines are only ever added, so a
// finished run's record is never rewritten.
type NoteRecord struct {
	At string `json:"at"`
	// ID is empty in lines written before notes had one.
	ID        string `json:"id,omitempty"`
	Page      string `json:"page,omitempty"`
	JobID     string `json:"job_id,omitempty"`
	AttemptID string `json:"attempt_id,omitempty"`
	Title     string `json:"title,omitempty"`
	Text      string `json:"text"`
	Removed   bool   `json:"removed,omitempty"`
}

// NoteRevision is one content a note has had.
type NoteRevision struct {
	Revision int    `json:"revision"`
	At       string `json:"at"`
	Title    string `json:"title,omitempty"`
	Text     string `json:"text"`
}

const (
	// MaxNoteLength is the most characters a note's text may have.
	MaxNoteLength = 4000
	// MaxNoteTitleLength is the most characters a note's title may have.
	MaxNoteTitleLength = 200
)

// NoteText trims a note and checks that it is neither empty nor longer than
// MaxNoteLength.
func NoteText(text string) (string, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", fmt.Errorf("a note must not be empty")
	}
	if !utf8.ValidString(trimmed) {
		return "", fmt.Errorf("a note must be valid UTF-8")
	}
	if length := utf8.RuneCountInString(trimmed); length > MaxNoteLength {
		return "", fmt.Errorf("a note may have at most %d characters, not %d", MaxNoteLength, length)
	}
	return trimmed, nil
}

// NoteTitle trims a title, which may be empty, and checks that it is one line
// of at most MaxNoteTitleLength characters.
func NoteTitle(title string) (string, error) {
	trimmed := strings.TrimSpace(title)
	if strings.ContainsAny(trimmed, "\r\n") || !utf8.ValidString(trimmed) {
		return "", fmt.Errorf("a note's title must be one line of valid UTF-8")
	}
	if length := utf8.RuneCountInString(trimmed); length > MaxNoteTitleLength {
		return "", fmt.Errorf("a note's title may have at most %d characters, not %d", MaxNoteTitleLength, length)
	}
	return trimmed, nil
}

// FoldNotes returns the notes that records leave, in the order they were
// first added. Every record needs an ID. A removed note does not come back,
// whatever follows its removal.
func FoldNotes(records []NoteRecord) []Note {
	index := map[string]int{}
	removed := map[string]bool{}
	notes := make([]Note, 0, len(records))
	for _, record := range records {
		if record.Removed {
			removed[record.ID] = true
			continue
		}
		at, known := index[record.ID]
		if !known {
			index[record.ID] = len(notes)
			notes = append(notes, Note{
				ID: record.ID, Page: record.Page, JobID: record.JobID, AttemptID: record.AttemptID,
				Title: record.Title, Text: record.Text, CreatedAt: record.At, UpdatedAt: record.At, Revision: 1,
			})
			continue
		}
		note := &notes[at]
		note.Title, note.Text, note.UpdatedAt = record.Title, record.Text, record.At
		note.Revision++
	}
	kept := notes[:0]
	for _, note := range notes {
		if !removed[note.ID] {
			kept = append(kept, note)
		}
	}
	return kept
}

// NoteRevisions returns every content the note with id has had, oldest first.
func NoteRevisions(records []NoteRecord, id string) []NoteRevision {
	var revisions []NoteRevision
	for _, record := range records {
		if record.ID == id && !record.Removed {
			revisions = append(revisions, NoteRevision{Revision: len(revisions) + 1, At: record.At, Title: record.Title, Text: record.Text})
		}
	}
	return revisions
}

// RunNotesFor returns the notes on the run itself, with no job, when jobID
// is empty, and otherwise the notes on that job's attempts.
func RunNotesFor(notes []Note, jobID string) []Note {
	selected := make([]Note, 0, len(notes))
	for _, note := range notes {
		if note.JobID == jobID {
			selected = append(selected, note)
		}
	}
	return selected
}

// FullText is the note's title, if it has one, above its text.
func (note Note) FullText() string {
	if note.Title == "" {
		return note.Text
	}
	return note.Title + "\n" + note.Text
}

// FormatRunNote describes a note for display: when it was written, the job
// it is about (jobLabel, such as the job's name, for a job note), and its
// title and text, with further lines indented.
func FormatRunNote(note Note, jobLabel string) string {
	prefix := FormatDisplayTimestamp(note.CreatedAt)
	if note.JobID != "" {
		if jobLabel == "" {
			jobLabel = note.JobID
		}
		prefix += " [" + jobLabel + "]"
	}
	return prefix + " " + strings.ReplaceAll(note.FullText(), "\n", "\n  ")
}
