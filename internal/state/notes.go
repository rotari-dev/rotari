package state

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// NotesFileName is the file of a directory's notes, one JSON
// model.NoteRecord per line, in the order they were written: in a run
// directory the run's notes, and in the basedir every other page's. In a run
// it is the one file that changes after the run finishes, and only by
// appending.
const NotesFileName = "notes.jsonl"

// NoteDocumentsDirName is the directory beside a notes file that holds its
// documents, each in a directory named by model.NoteDocument.Digest.
const NoteDocumentsDirName = "note-documents"

// AppendNoteRecord adds record to the notes file in dir. Each is written with
// one append, so records added at the same time do not interleave.
func AppendNoteRecord(dir string, record model.NoteRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	// codeql[go/path-injection]: dir is a validated run directory or the basedir, and the file name is fixed.
	file, err := os.OpenFile(filepath.Join(dir, NotesFileName), os.O_WRONLY|os.O_APPEND|os.O_CREATE, FileMode())
	if err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// LoadNoteRecords reads the notes file in dir; a directory without one has no
// records. A record written before notes had an ID gets one from its line
// number and content, which stay the same since lines are only added.
func LoadNoteRecords(dir string) ([]model.NoteRecord, error) {
	data, err := os.ReadFile(filepath.Join(dir, NotesFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	records := make([]model.NoteRecord, 0)
	for number, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var record model.NoteRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			return nil, fmt.Errorf("failed to read %s line %d: %w", NotesFileName, number+1, err)
		}
		if record.ID == "" {
			sum := sha256.Sum256(fmt.Appendf(nil, "%d\n%s", number+1, line))
			record.ID = hex.EncodeToString(sum[:8])
		}
		records = append(records, record)
	}
	return records, nil
}

// LoadRunNotes returns the notes of the run in runDir in the order they were
// added; a run without notes has none.
func LoadRunNotes(runDir string) ([]model.Note, error) {
	records, err := LoadNoteRecords(runDir)
	if err != nil || records == nil {
		return nil, err
	}
	return model.FoldNotes(records), nil
}

// NewNoteID returns a new note's random ID.
func NewNoteID() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("make a note id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}
