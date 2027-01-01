// Package notes keeps the notes people and agents leave on Web UI pages:
// Markdown to read, where a sticky (internal/stickies) is a word at a glance.
//
// A run's notes, on the run or on one attempt of it, are in the run's
// directory and go with it. Every other page's are in the basedir. Both are
// append-only (model.NoteRecord): an update or a removal adds a line, and
// what the note said before stays readable. No job, run, or result depends on
// notes. Knows nothing of HTTP.
package notes

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/pagekey"
	"github.com/rotari-dev/rotari/internal/state"
)

const lockFileName = "notes.lock"

// maxURLLength is the most bytes a note's link may have.
const maxURLLength = 2000

// Page is a page key with its notes.
type Page struct {
	Page  string       `json:"page"`
	Notes []model.Note `json:"notes"`
}

// Draft is the content of a new note. AttemptID, for a run's page only, puts
// it on that attempt of the run. Document is copied in. A note has at most one
// of Document, URL, and App, and needs text only without them.
type Draft struct {
	AttemptID string
	Title     string
	Text      string
	Document  *Source
	URL       string
	App       *model.NoteApp
}

// Change is what an update replaces; nil keeps what the note has. A document,
// a link, or an app takes the place of whichever of them the note had.
type Change struct {
	Title    *string
	Text     *string
	Document *Source
	URL      *string
	App      *model.NoteApp
}

var errAttachments = errors.New("a note holds only one of a document, a link, and an app")

// severalSet reports whether more than one of a note's attachments is given.
func severalSet(given ...bool) bool {
	count := 0
	for _, set := range given {
		if set {
			count++
		}
	}
	return count > 1
}

// place is where a page's notes are kept.
type place struct {
	dir string
	// page is what the records of the page name; empty in a run's own file,
	// where every record is the run's.
	page  string
	runID string
}

func locate(baseDir, page string) (place, error) {
	if err := pagekey.Validate(page); err != nil {
		return place{}, err
	}
	project, runID, ok := pagekey.Run(page)
	if !ok {
		return place{dir: baseDir, page: page}, nil
	}
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		return place{}, err
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return place{}, err
	}
	if info, err := os.Stat(runDir); err != nil || !info.IsDir() {
		return place{}, fmt.Errorf("run %q not found in project %q", runID, project)
	}
	return place{dir: runDir, runID: runID}, nil
}

// records returns the records of the page kept at where.
func (where place) records() ([]model.NoteRecord, error) {
	all, err := state.LoadNoteRecords(where.dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read notes: %w", err)
	}
	records := make([]model.NoteRecord, 0, len(all))
	for _, record := range all {
		if record.Page == where.page {
			records = append(records, record)
		}
	}
	return records, nil
}

// Load returns the notes on a page, in the order they were added.
func Load(baseDir, page string) ([]model.Note, error) {
	where, err := locate(baseDir, page)
	if err != nil {
		return nil, err
	}
	records, err := where.records()
	if err != nil {
		return nil, err
	}
	return named(model.FoldNotes(records), page), nil
}

func named(notes []model.Note, page string) []model.Note {
	for index := range notes {
		notes[index].Page = page
	}
	return notes
}

// Pages returns every page of the basedir that has notes, ordered by page
// key. It reads a file of each run.
func Pages(baseDir string) ([]Page, error) {
	records, err := state.LoadNoteRecords(baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read notes: %w", err)
	}
	byPage := map[string][]model.NoteRecord{}
	for _, record := range records {
		byPage[record.Page] = append(byPage[record.Page], record)
	}
	pages := []Page{}
	for page, records := range byPage {
		if notes := model.FoldNotes(records); len(notes) > 0 {
			pages = append(pages, Page{Page: page, Notes: named(notes, page)})
		}
	}
	projects, err := state.ProjectNames(baseDir)
	if errors.Is(err, state.ErrBaseDirMissing) {
		// The default basedir is listed before anything was put in it.
		return pages, nil
	}
	if err != nil {
		return nil, err
	}
	for _, project := range projects {
		paths, err := state.ResolveProjectPaths(baseDir, project)
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(paths.RunsDir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			notes, err := state.LoadRunNotes(filepath.Join(paths.RunsDir, entry.Name()))
			if err != nil {
				return nil, fmt.Errorf("run %s of project %s: %w", entry.Name(), project, err)
			}
			if len(notes) > 0 {
				page := pagekey.OfRun(project, entry.Name())
				pages = append(pages, Page{Page: page, Notes: named(notes, page)})
			}
		}
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].Page < pages[j].Page })
	return pages, nil
}

// PagesWith returns the pages that hold a note with id. IDs are random, so
// more than one page has it only when a run was copied with its notes.
func PagesWith(baseDir, id string) ([]string, error) {
	pages, err := Pages(baseDir)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, entry := range pages {
		for _, note := range entry.Notes {
			if note.ID == id {
				found = append(found, entry.Page)
				break
			}
		}
	}
	return found, nil
}

// LatestFirst returns pages with each page's notes ordered by when they were
// last updated, newest first, and the pages by their newest note. It changes
// nothing it is given.
func LatestFirst(pages []Page) []Page {
	ordered := make([]Page, len(pages))
	newest := make(map[string]time.Time, len(pages))
	for index, entry := range pages {
		notes := append([]model.Note(nil), entry.Notes...)
		sort.SliceStable(notes, func(i, j int) bool { return updatedTime(notes[i]).After(updatedTime(notes[j])) })
		ordered[index] = Page{Page: entry.Page, Notes: notes}
		if len(notes) > 0 {
			newest[entry.Page] = updatedTime(notes[0])
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return newest[ordered[i].Page].After(newest[ordered[j].Page]) })
	return ordered
}

func updatedTime(note model.Note) time.Time {
	parsed, err := time.Parse(time.RFC3339, note.UpdatedAt)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

// Search keeps the notes whose title, text, link, document's entry name, and app
// together contain every whitespace-separated word of query, ignoring case, and the pages that still
// have notes. A query without words is an error, not "everything".
func Search(pages []Page, query string) ([]Page, error) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil, errors.New("search text must not be empty")
	}
	found := []Page{}
	for _, entry := range pages {
		var matched []model.Note
		for _, note := range entry.Notes {
			text := strings.ToLower(strings.Join([]string{note.Title, note.Text, note.URL, note.Document.Entry, note.App.String()}, "\n"))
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

// Show returns the note with id on a page and every content it has had,
// oldest first.
func Show(baseDir, page, id string) (model.Note, []model.NoteRevision, error) {
	where, err := locate(baseDir, page)
	if err != nil {
		return model.Note{}, nil, err
	}
	records, err := where.records()
	if err != nil {
		return model.Note{}, nil, err
	}
	note, err := pick(records, page, id)
	if err != nil {
		return model.Note{}, nil, err
	}
	return note, model.NoteRevisions(records, id), nil
}

func pick(records []model.NoteRecord, page, id string) (model.Note, error) {
	for _, note := range model.FoldNotes(records) {
		if note.ID == id {
			note.Page = page
			return note, nil
		}
	}
	return model.Note{}, fmt.Errorf("no note %s on page %s", id, page)
}

// Add puts a new note on a page and returns it. A run may be active or
// finished: notes change none of its results.
func Add(baseDir, page string, draft Draft, now time.Time) (model.Note, error) {
	if severalSet(draft.Document != nil, draft.URL != "", draft.App != nil) {
		return model.Note{}, errAttachments
	}
	record := model.NoteRecord{At: now.UTC().Format(time.RFC3339), Title: draft.Title, Text: draft.Text, URL: draft.URL}
	if draft.App != nil {
		app, err := newApp(*draft.App)
		if err != nil {
			return model.Note{}, err
		}
		record.App = app
	}
	if err := check(&record, draft.Document != nil); err != nil {
		return model.Note{}, err
	}
	where, err := locate(baseDir, page)
	if err != nil {
		return model.Note{}, err
	}
	record.Page = where.page
	if record.ID, err = state.NewNoteID(); err != nil {
		return model.Note{}, err
	}
	if draft.AttemptID != "" {
		if record.JobID, err = where.attemptJob(draft.AttemptID); err != nil {
			return model.Note{}, err
		}
		record.AttemptID = draft.AttemptID
	}
	if draft.Document != nil {
		if record.Document, err = where.keep(draft.Document); err != nil {
			return model.Note{}, err
		}
	}
	if err := where.append(record); err != nil {
		return model.Note{}, err
	}
	return named(model.FoldNotes([]model.NoteRecord{record}), page)[0], nil
}

// check puts a record's title, text, and link in the form they are kept in.
// Its text may be empty only beside a document, a link, or an app.
func check(record *model.NoteRecord, hasDocument bool) (err error) {
	if record.Title, err = model.NoteTitle(record.Title); err != nil {
		return err
	}
	if record.URL != "" {
		if record.URL, err = checkURL(record.URL); err != nil {
			return err
		}
	}
	if hasDocument || record.URL != "" || !record.App.IsZero() {
		record.Text, err = model.NoteSummary(record.Text)
	} else {
		record.Text, err = model.NoteText(record.Text)
	}
	return err
}

// checkURL checks that a note's link is an absolute http or https address
// without a user name or password.
func checkURL(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" ||
		!utf8.ValidString(trimmed) || strings.ContainsAny(trimmed, " \t\r\n") {
		return "", fmt.Errorf("a note's link must be an http:// or https:// address")
	}
	if parsed.User != nil {
		return "", fmt.Errorf("a note's link must not hold a user name or password")
	}
	if len(trimmed) > maxURLLength {
		return "", fmt.Errorf("a note's link may have at most %d bytes, not %d", maxURLLength, len(trimmed))
	}
	return trimmed, nil
}

// attemptJob returns the job of an attempt, which must be one of the run's.
func (where place) attemptJob(attemptID string) (string, error) {
	if where.runID == "" {
		return "", errors.New("a note on an attempt must be on the page of its run")
	}
	payload, err := state.DecodeAttemptID(attemptID)
	if err != nil {
		return "", err
	}
	if payload.RunID != where.runID {
		return "", fmt.Errorf("attempt %q belongs to run %q, not %q", attemptID, payload.RunID, where.runID)
	}
	attemptDir, err := state.SpecificAttemptJobDir(where.dir, payload.JobID, attemptID)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(attemptDir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("attempt %q not found in run %q", attemptID, where.runID)
	}
	return payload.JobID, nil
}

// Update replaces what change gives of a note, and returns it. Replacing it
// with the same adds no revision.
func Update(baseDir, page, id string, change Change, now time.Time) (model.Note, error) {
	if change.Title == nil && change.Text == nil && change.Document == nil && change.URL == nil && change.App == nil {
		return model.Note{}, errors.New("give a new title, text, document, link, or app")
	}
	if severalSet(change.Document != nil, change.URL != nil, change.App != nil) {
		return model.Note{}, errAttachments
	}
	return edit(baseDir, page, id, now, func(where place, record *model.NoteRecord) (err error) {
		if change.Title != nil {
			record.Title = *change.Title
		}
		if change.Text != nil {
			record.Text = *change.Text
		}
		if change.URL != nil {
			if record.URL, err = checkURL(*change.URL); err != nil {
				return err
			}
			record.Document, record.App = model.NoteDocument{}, model.NoteApp{}
		}
		if change.App != nil {
			if record.App, err = newApp(*change.App); err != nil {
				return err
			}
			record.Document, record.URL = model.NoteDocument{}, ""
		}
		if change.Document != nil {
			record.URL, record.App = "", model.NoteApp{}
			if err := check(record, true); err != nil {
				return err
			}
			record.Document, err = where.keep(change.Document)
		}
		return err
	})
}

// Append adds text on a new line at the end of a note's text.
func Append(baseDir, page, id, text string, now time.Time) (model.Note, error) {
	if strings.TrimSpace(text) == "" {
		return model.Note{}, errors.New("the text to append must not be empty")
	}
	return edit(baseDir, page, id, now, func(_ place, record *model.NoteRecord) error {
		record.Text += "\n" + text
		return nil
	})
}

// Remove takes a note off its page and returns what it last said. Its record
// stays in the file.
func Remove(baseDir, page, id string, now time.Time) (model.Note, error) {
	return edit(baseDir, page, id, now, func(_ place, record *model.NoteRecord) error {
		record.Title, record.Text, record.Document, record.URL, record.App = "", "", model.NoteDocument{}, "", model.NoteApp{}
		record.Removed = true
		return nil
	})
}

// edit appends what change makes of the note's current content, under the
// basedir's lock, so that no change made in between is lost.
func edit(baseDir, page, id string, now time.Time, change func(place, *model.NoteRecord) error) (model.Note, error) {
	where, err := locate(baseDir, page)
	if err != nil {
		return model.Note{}, err
	}
	release, err := lock(baseDir)
	if err != nil {
		return model.Note{}, err
	}
	defer release()
	records, err := where.records()
	if err != nil {
		return model.Note{}, err
	}
	note, err := pick(records, page, id)
	if err != nil {
		return model.Note{}, err
	}
	record := model.NoteRecord{
		ID: id, At: now.UTC().Format(time.RFC3339), Page: where.page,
		JobID: note.JobID, AttemptID: note.AttemptID, Title: note.Title, Text: note.Text,
		Document: note.Document, URL: note.URL, App: note.App,
	}
	if err := change(where, &record); err != nil {
		return model.Note{}, err
	}
	if record.Removed {
		return note, where.append(record)
	}
	if err := check(&record, record.Document.Digest != ""); err != nil {
		return model.Note{}, err
	}
	if record.Title == note.Title && record.Text == note.Text && record.Document == note.Document && record.URL == note.URL && record.App.Equal(note.App) {
		return note, nil
	}
	if err := where.append(record); err != nil {
		return model.Note{}, err
	}
	return pick(append(records, record), page, id)
}

func lock(baseDir string) (func(), error) {
	release, err := state.AcquireStateLock(filepath.Join(baseDir, lockFileName))
	if err != nil {
		return nil, fmt.Errorf("lock notes: %w", err)
	}
	return release, nil
}

func (where place) append(record model.NoteRecord) error {
	if where.runID == "" {
		if err := os.MkdirAll(where.dir, state.DirectoryMode()); err != nil {
			return err
		}
	}
	if err := state.AppendNoteRecord(where.dir, record); err != nil {
		return fmt.Errorf("failed to save note: %w", err)
	}
	return nil
}
