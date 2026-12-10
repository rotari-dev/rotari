// Package stickies keeps the sticky notes users put on Web UI pages.
//
// A basedir holds one file, <basedir>/stickies.json, mapping a page key (the
// page's route inside the Web UI, an arbitrary string rather than a path) to
// the notes on that page. Notes are free-form reminders: no job, run, or
// result depends on them. Knows nothing of HTTP.
package stickies

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/state"
)

const (
	fileName     = "stickies.json"
	lockFileName = "stickies.lock"

	MaxNotesPerPage = 100
	MaxPages        = 1000
	MaxTextRunes    = 4000
	MaxIDLength     = 64
	MaxPageKeyBytes = 1024
	MaxCoordinate   = 1e6

	// Sizes are in pixels; a note of size 0 has the default size.
	MinWidth  = 120
	MinHeight = 80
	MaxSize   = 2000
)

// Colors are the colours a note may have; the first is the default.
var Colors = []string{"yellow", "pink", "green", "blue", "orange"}

// Note is one sticky note. X and Y are pixels from the page's top-left
// corner.
type Note struct {
	ID    string  `json:"id"`
	Text  string  `json:"text"`
	Color string  `json:"color"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	// Width and Height are the note's size in pixels, 0 for the default.
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// CreatedAt is when the note was made, RFC 3339; Save fills it in for a
	// note that has none.
	CreatedAt string `json:"created_at"`
	// UpdatedAt is when the note's text or colour last changed, RFC 3339.
	// Saves set it, whatever a caller puts in it: a note new to its page gets
	// its CreatedAt, and moving or resizing a note keeps it. A note stored
	// without one reads as its CreatedAt.
	UpdatedAt string `json:"updated_at"`
}

type file struct {
	Pages map[string][]Note `json:"pages"`
}

// Validate reports why notes cannot be saved for a page.
func Validate(page string, notes []Note) error {
	if page == "" {
		return errors.New("page is required")
	}
	if len(page) > MaxPageKeyBytes || !utf8.ValidString(page) {
		return fmt.Errorf("page must be valid UTF-8 of at most %d bytes", MaxPageKeyBytes)
	}
	if len(notes) > MaxNotesPerPage {
		return fmt.Errorf("a page holds at most %d sticky notes", MaxNotesPerPage)
	}
	seen := map[string]bool{}
	for _, note := range notes {
		if note.ID == "" || len(note.ID) > MaxIDLength {
			return fmt.Errorf("sticky note id must be 1 to %d bytes", MaxIDLength)
		}
		if seen[note.ID] {
			return fmt.Errorf("duplicate sticky note id %q", note.ID)
		}
		seen[note.ID] = true
		if utf8.RuneCountInString(note.Text) > MaxTextRunes || !utf8.ValidString(note.Text) {
			return fmt.Errorf("sticky note text must be valid UTF-8 of at most %d characters", MaxTextRunes)
		}
		if note.CreatedAt != "" {
			if _, err := time.Parse(time.RFC3339, note.CreatedAt); err != nil {
				return fmt.Errorf("sticky note created_at must be RFC 3339: %w", err)
			}
		}
		known := false
		for _, color := range Colors {
			known = known || color == note.Color
		}
		if !known {
			return fmt.Errorf("unknown sticky note color %q", note.Color)
		}
		for _, size := range []struct{ value, min float64 }{{note.Width, MinWidth}, {note.Height, MinHeight}} {
			if math.IsNaN(size.value) || size.value != 0 && (size.value < size.min || size.value > MaxSize) {
				return fmt.Errorf("sticky note size must be 0 or between %g and %d pixels", size.min, MaxSize)
			}
		}
		for _, value := range []float64{note.X, note.Y} {
			if math.IsNaN(value) || value < 0 || value > MaxCoordinate {
				return fmt.Errorf("sticky note position must be between 0 and %g", MaxCoordinate)
			}
		}
	}
	return nil
}

func path(baseDir string) string { return filepath.Join(baseDir, fileName) }

func read(baseDir string) (file, error) {
	var stored file
	err := state.NewStore(state.DirectoryMode(), state.FileMode()).ReadJSON(path(baseDir), &stored)
	if errors.Is(err, os.ErrNotExist) {
		return file{}, nil
	}
	if err != nil {
		return file{}, fmt.Errorf("failed to read sticky notes: %w", err)
	}
	for _, notes := range stored.Pages {
		for index := range notes {
			if notes[index].UpdatedAt == "" {
				notes[index].UpdatedAt = notes[index].CreatedAt
			}
		}
	}
	return stored, nil
}

// Load returns the notes on a page; a page without notes has none.
func Load(baseDir, page string) ([]Note, error) {
	if page == "" {
		return nil, errors.New("page is required")
	}
	stored, err := read(baseDir)
	if err != nil {
		return nil, err
	}
	notes := stored.Pages[page]
	if notes == nil {
		notes = []Note{}
	}
	return notes, nil
}

// Page is a page key with its notes.
type Page struct {
	Page  string `json:"page"`
	Notes []Note `json:"notes"`
}

// Pages returns every page that has notes, ordered by page key.
func Pages(baseDir string) ([]Page, error) {
	stored, err := read(baseDir)
	if err != nil {
		return nil, err
	}
	pages := make([]Page, 0, len(stored.Pages))
	for page, notes := range stored.Pages {
		if len(notes) > 0 {
			pages = append(pages, Page{Page: page, Notes: notes})
		}
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].Page < pages[j].Page })
	return pages, nil
}

// LatestFirst returns pages with each page's notes ordered by when they were
// last updated, newest first, and the pages by their newest note; notes and
// pages updated at the same time keep their order. It changes nothing it is
// given.
func LatestFirst(pages []Page) []Page {
	ordered := make([]Page, len(pages))
	newest := make(map[string]time.Time, len(pages))
	for index, entry := range pages {
		notes := append([]Note(nil), entry.Notes...)
		sort.SliceStable(notes, func(i, j int) bool { return updatedTime(notes[i]).After(updatedTime(notes[j])) })
		ordered[index] = Page{Page: entry.Page, Notes: notes}
		if len(notes) > 0 {
			newest[entry.Page] = updatedTime(notes[0])
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return newest[ordered[i].Page].After(newest[ordered[j].Page]) })
	return ordered
}

// updatedTime is when a note was last updated, or the zero time when that is
// not known.
func updatedTime(note Note) time.Time {
	for _, value := range []string{note.UpdatedAt, note.CreatedAt} {
		if parsed, err := time.Parse(time.RFC3339, value); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

// Search keeps the notes whose text contains every whitespace-separated word of
// query, ignoring case, and the pages that still have notes. Pages keep their
// order, notes theirs. A query without words is an error, not "everything".
func Search(pages []Page, query string) ([]Page, error) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil, errors.New("search text must not be empty")
	}
	found := []Page{}
	for _, entry := range pages {
		var matched []Note
		for _, note := range entry.Notes {
			text := strings.ToLower(note.Text)
			all := true
			for _, word := range words {
				all = all && strings.Contains(text, word)
			}
			if all {
				matched = append(matched, note)
			}
		}
		if len(matched) > 0 {
			found = append(found, Page{Page: entry.Page, Notes: matched})
		}
	}
	return found, nil
}

// Save replaces the notes on a page; no notes removes the page. It returns the
// page's notes as saved.
func Save(baseDir, page string, notes []Note) ([]Note, error) {
	if err := Validate(page, notes); err != nil {
		return nil, err
	}
	return update(baseDir, page, func([]Note) ([]Note, error) { return notes, nil })
}

// SaveSeen saves notes for a page as a client that has seen the notes whose
// IDs are in seen: it replaces those, and keeps after them every stored note
// whose ID is neither in seen nor among notes, so a note put on the page
// since the client loaded it (by `rotari stickies add` or another browser) is not
// lost. It returns the page's notes as saved.
func SaveSeen(baseDir, page string, notes []Note, seen []string) ([]Note, error) {
	if err := Validate(page, notes); err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, id := range seen {
		known[id] = true
	}
	for _, note := range notes {
		known[note.ID] = true
	}
	return update(baseDir, page, func(stored []Note) ([]Note, error) {
		merged := append([]Note(nil), notes...)
		for _, note := range stored {
			if !known[note.ID] {
				merged = append(merged, note)
			}
		}
		return merged, nil
	})
}

// Add puts a new note with text on a page, next to the notes already there,
// and returns it. It picks the note's ID, colour, position, and creation time,
// which is also its update time.
func Add(baseDir, page, text string) (Note, error) {
	if strings.TrimSpace(text) == "" {
		return Note{}, errors.New("sticky note text must not be empty")
	}
	var added Note
	_, err := update(baseDir, page, func(stored []Note) ([]Note, error) {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		// Like a note made in the browser: the next colour, and a little
		// lower and to the right of the previous note.
		offset := float64(len(stored)%8) * 24
		now := time.Now().Format(time.RFC3339)
		added = Note{
			ID:        id,
			Text:      text,
			Color:     Colors[len(stored)%len(Colors)],
			X:         addedX + offset,
			Y:         addedY + offset,
			CreatedAt: now,
			UpdatedAt: now,
		}
		return append(append([]Note(nil), stored...), added), nil
	})
	return added, err
}

// The position of a note added by Add, before its offset; clear of the Web
// UI's sidebar and top bar.
const (
	addedX = 320
	addedY = 80
)

func newID() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("make a sticky note id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// update replaces a page's notes with what change makes of the stored ones,
// under the lock, after checking the result; no notes removes the page. It
// sets each note's update time from the stored note with the same ID.
func update(baseDir, page string, change func(stored []Note) ([]Note, error)) ([]Note, error) {
	if err := Validate(page, nil); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(baseDir, state.DirectoryMode()); err != nil {
		return nil, err
	}
	release, err := state.AcquireStateLock(filepath.Join(baseDir, lockFileName))
	if err != nil {
		return nil, fmt.Errorf("lock sticky notes: %w", err)
	}
	defer release()
	stored, err := read(baseDir)
	if err != nil {
		return nil, err
	}
	if stored.Pages == nil {
		stored.Pages = map[string][]Note{}
	}
	previous := map[string]Note{}
	for _, note := range stored.Pages[page] {
		previous[note.ID] = note
	}
	notes, err := change(stored.Pages[page])
	if err != nil {
		return nil, err
	}
	if err := Validate(page, notes); err != nil {
		return nil, err
	}
	notes = append([]Note{}, notes...)
	now := time.Now().Format(time.RFC3339)
	for index := range notes {
		note := &notes[index]
		if note.CreatedAt == "" {
			note.CreatedAt = now
		}
		old, known := previous[note.ID]
		switch {
		case !known:
			note.UpdatedAt = note.CreatedAt
		case old.Text != note.Text || old.Color != note.Color:
			note.UpdatedAt = now
		default:
			note.UpdatedAt = old.UpdatedAt
		}
		if note.UpdatedAt == "" {
			note.UpdatedAt = note.CreatedAt
		}
	}
	if len(notes) == 0 {
		delete(stored.Pages, page)
	} else {
		if _, exists := stored.Pages[page]; !exists && len(stored.Pages) >= MaxPages {
			return nil, fmt.Errorf("sticky notes are kept for at most %d pages", MaxPages)
		}
		stored.Pages[page] = notes
	}
	if err := state.NewStore(state.DirectoryMode(), state.FileMode()).WriteJSON(path(baseDir), stored); err != nil {
		return nil, err
	}
	return notes, nil
}
