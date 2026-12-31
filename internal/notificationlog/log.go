// Package notificationlog keeps the notifications that runs produced, so the
// Web inbox can show those that happened while no page was open.
//
// The master directory holds one file per run, <masterdir>/notifications/
// <run-id>.jsonl, with one record per notification batch. Only the run's own
// process appends to a file while it runs, so concurrent runs never write the
// same file, even on NFS; a signal handler, CLI reader, or Web watcher may
// claim one run.interrupted record per coordinator generation through
// AppendOnce. Records are kept
// for Retention; inbox-state.json holds the shared read and cleared cursors
// of each basedir, and muted.json the notification bells that are off.
package notificationlog

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/state"
)

// Retention is how long records are kept after their run's last record.
const Retention = 10 * 24 * time.Hour

const (
	recordSchemaVersion = 1
	recordExtension     = ".jsonl"
	stateFileName       = "inbox-state.json"
	stateLockFileName   = "inbox-state.lock"
	onceLockFileName    = "append-once.lock"
	// timeLayout has a fixed width, so record times order as strings.
	timeLayout = "2006-01-02T15:04:05.000000000Z"
)

// Record is one notification batch of one run, with every event the run
// produced in it before any channel's selection.
type Record struct {
	SchemaVersion int                  `json:"schema_version"`
	ID            string               `json:"id"`
	CreatedAt     string               `json:"created_at"`
	BaseDir       string               `json:"base_dir"`
	Project       string               `json:"project"`
	RunID         string               `json:"run_id"`
	RunName       string               `json:"run_name,omitempty"`
	Events        []notification.Event `json:"events"`
	StickyMessage *StickyMessage       `json:"sticky_message,omitempty"`
}

// StickyMessage is an explicit inbox notification accompanying a sticky note.
type StickyMessage struct {
	Page string `json:"page"`
	Text string `json:"text"`
}

// Cursor is a position in the record order: by creation time, then ID.
type Cursor struct {
	CreatedAt string `json:"created_at"`
	ID        string `json:"id"`
}

// Cursor returns the record's position.
func (record Record) Cursor() Cursor {
	return Cursor{CreatedAt: record.CreatedAt, ID: record.ID}
}

// After reports whether cursor comes after other. The zero cursor comes
// before every record.
func (cursor Cursor) After(other Cursor) bool {
	if cursor.CreatedAt != other.CreatedAt {
		return cursor.CreatedAt > other.CreatedAt
	}
	return cursor.ID > other.ID
}

// Valid reports whether cursor is the zero cursor or a record position.
func (cursor Cursor) Valid() bool {
	if cursor == (Cursor{}) {
		return true
	}
	_, err := time.Parse(timeLayout, cursor.CreatedAt)
	return err == nil && cursor.ID != ""
}

// Cursors is one basedir's inbox state: its records up to Read are read,
// and its records up to Cleared are no longer shown.
type Cursors struct {
	Read    Cursor `json:"read"`
	Cleared Cursor `json:"cleared"`
}

// Valid reports whether both cursors are valid.
func (cursors Cursors) Valid() bool {
	return cursors.Read.Valid() && cursors.Cleared.Valid()
}

// advance moves each cursor forward to next's, never back, so concurrent
// pages cannot undo each other. Clearing a record also reads it.
func (cursors Cursors) advance(next Cursors) Cursors {
	if next.Cleared.After(cursors.Cleared) {
		cursors.Cleared = next.Cleared
	}
	for _, cursor := range []Cursor{next.Read, cursors.Cleared} {
		if cursor.After(cursors.Read) {
			cursors.Read = cursor
		}
	}
	return cursors
}

// InboxState is the inbox's shared state, kept per basedir so that reading or
// clearing the records of the basedirs a page shows leaves the others alone.
type InboxState struct {
	// BaseDirs maps an absolute basedir to its cursors.
	BaseDirs map[string]Cursors `json:"basedirs"`
}

// For returns baseDir's cursors; a basedir never read has zero cursors.
func (inbox InboxState) For(baseDir string) Cursors {
	return inbox.BaseDirs[baseDir]
}

// Log is the record store under one master directory.
type Log struct {
	dir   string
	now   func() time.Time
	cache *fileCache
}

// fileCache keeps parsed run files, so repeated polls read only the files
// that changed.
type fileCache struct {
	mu    sync.Mutex
	files map[string]cachedFile
}

type cachedFile struct {
	size     int64
	modified time.Time
	records  []Record
	problems []string
}

// Open returns the log under masterDir.
func Open(masterDir string) Log {
	return Log{dir: filepath.Join(masterDir, "notifications"), now: time.Now, cache: &fileCache{files: map[string]cachedFile{}}}
}

// Default returns the log under the resolved master directory; see
// state.ResolveMasterDir.
func Default() (Log, error) {
	masterDir, err := state.ResolveMasterDir("")
	if err != nil {
		return Log{}, err
	}
	return Open(masterDir), nil
}

// Append records events, all of one run under baseDir, as one record, then
// removes run files past Retention. The record is written with a single
// write, so a reader sees it whole or not at all.
func (log Log) Append(baseDir string, events []notification.Event) error {
	if len(events) == 0 {
		return nil
	}
	if !filepath.IsAbs(baseDir) {
		return fmt.Errorf("notification basedir %q is not absolute", baseDir)
	}
	first := events[0]
	path, err := log.runFile(first.RunID)
	if err != nil {
		return err
	}
	created := log.now().UTC()
	record := Record{SchemaVersion: recordSchemaVersion, ID: fmt.Sprintf("%s-%d", first.RunID, created.UnixNano()), CreatedAt: created.Format(timeLayout),
		BaseDir: filepath.Clean(baseDir), Project: first.Project, RunID: first.RunID, RunName: first.RunName}
	notify := state.RunNotify(state.NewStore(state.DirectoryMode(), state.FileMode()), record.BaseDir, first.Project, first.RunID)
	for _, event := range events {
		event.Notify = notify
		if event.RunID != first.RunID || event.Project != first.Project {
			return fmt.Errorf("notification record mixes runs %q and %q", first.Project+"/"+first.RunID, event.Project+"/"+event.RunID)
		}
		record.Events = append(record.Events, event.Recordable())
	}
	line, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(log.dir, state.DirectoryMode()); err != nil {
		return err
	}
	// codeql[go/path-injection]: path is the validated run file path.
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, state.FileMode()) // NOSONAR: path is validated by runFile.
	if err != nil {
		return err
	}
	// A record left incomplete by a killed writer must not swallow this one.
	if info, statErr := file.Stat(); statErr == nil && info.Size() > 0 && !endsWithNewline(path, info.Size()) {
		line = append([]byte("\n"), line...)
	}
	_, writeErr := file.Write(append(line, '\n'))
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if err := log.prune(); err != nil {
		return fmt.Errorf("remove expired notification records: %w", err)
	}
	return nil
}

// AppendStickyMessage records a user-directed sticky note message independently
// of run notifications.
func (log Log) AppendStickyMessage(baseDir, project, page, text string) error {
	if !filepath.IsAbs(baseDir) {
		return fmt.Errorf("notification basedir %q is not absolute", baseDir)
	}
	if project != "" && !state.IsValidPathElement(project) {
		return fmt.Errorf("invalid notification project %q", project)
	}
	if page == "" || len(page) > 1024 || !utf8.ValidString(page) {
		return errors.New("sticky message page must be valid UTF-8 of 1 to 1024 bytes")
	}
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 4000 {
		return errors.New("sticky message text must be valid UTF-8 of 1 to 4000 characters")
	}
	var rawID [12]byte
	if _, err := rand.Read(rawID[:]); err != nil {
		return fmt.Errorf("make sticky message ID: %w", err)
	}
	id := "message-" + hex.EncodeToString(rawID[:])
	record := Record{
		SchemaVersion: recordSchemaVersion,
		ID:            id,
		CreatedAt:     log.now().UTC().Format(timeLayout),
		BaseDir:       filepath.Clean(baseDir),
		Project:       project,
		StickyMessage: &StickyMessage{Page: page, Text: text},
	}
	line, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(log.dir, state.DirectoryMode()); err != nil {
		return err
	}
	if err := log.prune(); err != nil {
		return fmt.Errorf("remove expired notification records: %w", err)
	}
	messageDir := filepath.Join(log.dir, "messages")
	if err := os.MkdirAll(messageDir, state.DirectoryMode()); err != nil {
		return err
	}
	path := filepath.Join(messageDir, id+recordExtension)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, state.FileMode())
	if err != nil {
		return err
	}
	line = append(line, '\n')
	written, writeErr := file.Write(line)
	if writeErr == nil && written != len(line) {
		writeErr = io.ErrShortWrite
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return errors.Join(err, fmt.Errorf("remove incomplete sticky inbox message: %w", removeErr))
		}
		return err
	}
	return nil
}

// AppendOnce appends event, of one run under baseDir, unless the run's file
// already records an event of its kind. Interrupted and continued events are
// unique per generation; other events are unique per run and kind. Callers
// of AppendOnce, in this and other processes, take turns, so the event is
// recorded once. It reports whether it appended.
func (log Log) AppendOnce(baseDir string, event notification.Event) (bool, error) {
	return log.AppendOnceContext(context.Background(), baseDir, event)
}

func (log Log) AppendOnceContext(ctx context.Context, baseDir string, event notification.Event) (bool, error) {
	path, err := log.runFile(event.RunID)
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(log.dir, state.DirectoryMode()); err != nil {
		return false, err
	}
	release, err := state.AcquireStateLockContext(ctx, filepath.Join(log.dir, onceLockFileName))
	if err != nil {
		return false, fmt.Errorf("lock notification records: %w", err)
	}
	defer release()
	// codeql[go/path-injection]: path is the validated run file path.
	data, err := os.ReadFile(path) // NOSONAR: path is validated by runFile.
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	for _, line := range bytes.Split(data, []byte("\n")) {
		var record Record
		// Records reports an unreadable line; here it only cannot show that
		// the event was recorded.
		if json.Unmarshal(line, &record) != nil {
			continue
		}
		for _, recorded := range record.Events {
			if recorded.Kind == event.Kind &&
				(event.Kind != notification.RunInterrupted && event.Kind != notification.RunContinued ||
					recorded.Generation == event.Generation) {
				return false, nil
			}
		}
	}
	return true, log.Append(baseDir, []notification.Event{event})
}

func endsWithNewline(path string, size int64) bool {
	// codeql[go/path-injection]: path is the validated run file path.
	file, err := os.Open(path) // NOSONAR: path is validated by runFile.
	if err != nil {
		return false
	}
	defer file.Close()
	last := make([]byte, 1)
	_, err = file.ReadAt(last, size-1)
	return err == nil && last[0] == '\n'
}

func (log Log) runFile(runID string) (string, error) {
	if !state.IsValidPathElement(runID) || !state.IsValidPathElement(runID+recordExtension) {
		return "", fmt.Errorf("invalid run id %q", runID)
	}
	return state.SafeJoin(log.dir, runID+recordExtension)
}

// expired reports whether a run file last written at modified is past
// Retention.
func (log Log) expired(modified time.Time) bool {
	return log.now().Sub(modified) > Retention
}

// prune removes run files past Retention.
func (log Log) prune() error {
	var errs []error
	for _, directory := range []string{log.dir, filepath.Join(log.dir, "messages")} {
		entries, err := os.ReadDir(directory)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != recordExtension {
				continue
			}
			info, err := entry.Info()
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if !log.expired(info.ModTime()) {
				continue
			}
			if err := os.Remove(filepath.Join(directory, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// Records returns the kept records, newest first. A record that cannot be
// read is left out and described in problems; an incomplete last line, a
// record still being written, is not a problem.
func (log Log) Records() (records []Record, problems []string, err error) {
	seen := make(map[string]bool)
	for _, directory := range []string{log.dir, filepath.Join(log.dir, "messages")} {
		entries, err := os.ReadDir(directory)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != recordExtension {
				continue
			}
			info, err := entry.Info()
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			if log.expired(info.ModTime()) {
				continue
			}
			name, err := filepath.Rel(log.dir, filepath.Join(directory, entry.Name()))
			if err != nil {
				return nil, nil, err
			}
			seen[name] = true
			file, err := log.readFile(name, info)
			if err != nil {
				return nil, nil, err
			}
			records = append(records, file.records...)
			problems = append(problems, file.problems...)
		}
	}
	log.cache.mu.Lock()
	for name := range log.cache.files {
		if !seen[name] {
			delete(log.cache.files, name)
		}
	}
	log.cache.mu.Unlock()
	cutoff := log.now().Add(-Retention).UTC().Format(timeLayout)
	kept := records[:0]
	for _, record := range records {
		if record.CreatedAt >= cutoff {
			kept = append(kept, record)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].Cursor().After(kept[j].Cursor()) })
	return kept, problems, nil
}

func (log Log) readFile(name string, info os.FileInfo) (cachedFile, error) {
	log.cache.mu.Lock()
	cached, ok := log.cache.files[name]
	log.cache.mu.Unlock()
	if ok && cached.size == info.Size() && cached.modified.Equal(info.ModTime()) {
		return cached, nil
	}
	data, err := os.ReadFile(filepath.Join(log.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return cachedFile{}, nil
	}
	if err != nil {
		return cachedFile{}, err
	}
	parsed := cachedFile{size: info.Size(), modified: info.ModTime()}
	runID := strings.TrimSuffix(filepath.Base(name), recordExtension)
	lines := bytes.Split(data, []byte("\n"))
	// The last element follows the last newline: empty, or a record still
	// being written.
	for number, line := range lines[:len(lines)-1] {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var record Record
		if err := json.Unmarshal(line, &record); err != nil {
			parsed.problems = append(parsed.problems, fmt.Sprintf("%s line %d: %v", name, number+1, err))
			continue
		}
		if problem := record.problem(runID); problem != "" {
			parsed.problems = append(parsed.problems, fmt.Sprintf("%s line %d: %s", name, number+1, problem))
			continue
		}
		parsed.records = append(parsed.records, record)
	}
	log.cache.mu.Lock()
	log.cache.files[name] = parsed
	log.cache.mu.Unlock()
	return parsed, nil
}

func (record Record) problem(fileID string) string {
	switch {
	case record.SchemaVersion != recordSchemaVersion:
		return fmt.Sprintf("unsupported schema version %d", record.SchemaVersion)
	case !record.Cursor().Valid() || record.Cursor() == (Cursor{}):
		return "invalid record position"
	case !filepath.IsAbs(record.BaseDir):
		return "invalid record location"
	case record.StickyMessage != nil:
		if record.ID != fileID || record.RunID != "" || len(record.Events) != 0 {
			return "invalid sticky message record"
		}
		if record.Project != "" && !state.IsValidPathElement(record.Project) {
			return "invalid sticky message project"
		}
		if record.StickyMessage.Page == "" || len(record.StickyMessage.Page) > 1024 || !utf8.ValidString(record.StickyMessage.Page) {
			return "invalid sticky message page"
		}
		if strings.TrimSpace(record.StickyMessage.Text) == "" || !utf8.ValidString(record.StickyMessage.Text) || utf8.RuneCountInString(record.StickyMessage.Text) > 4000 {
			return "invalid sticky message text"
		}
	case record.RunID != fileID:
		return fmt.Sprintf("record of run %q in the file of run %q", record.RunID, fileID)
	case !state.IsValidPathElement(record.Project):
		return "invalid record project"
	}
	return ""
}

// State returns the shared inbox state.
func (log Log) State() (InboxState, error) {
	var inbox InboxState
	err := state.NewStore(state.DirectoryMode(), state.FileMode()).ReadJSON(filepath.Join(log.dir, stateFileName), &inbox)
	if errors.Is(err, os.ErrNotExist) {
		return InboxState{}, nil
	}
	if err != nil {
		return InboxState{}, fmt.Errorf("read inbox state: %w", err)
	}
	return inbox, nil
}

// Advance moves the cursors of each basedir in changes forward; other
// basedirs keep theirs.
func (log Log) Advance(changes map[string]Cursors) (InboxState, error) {
	for baseDir, cursors := range changes {
		if !filepath.IsAbs(baseDir) || !cursors.Valid() {
			return InboxState{}, fmt.Errorf("invalid inbox cursors for basedir %q", baseDir)
		}
	}
	if err := os.MkdirAll(log.dir, state.DirectoryMode()); err != nil {
		return InboxState{}, err
	}
	release, err := state.AcquireStateLock(filepath.Join(log.dir, stateLockFileName))
	if err != nil {
		return InboxState{}, fmt.Errorf("lock inbox state: %w", err)
	}
	defer release()
	inbox, err := log.State()
	if err != nil {
		return InboxState{}, err
	}
	if inbox.BaseDirs == nil {
		inbox.BaseDirs = map[string]Cursors{}
	}
	for baseDir, cursors := range changes {
		inbox.BaseDirs[filepath.Clean(baseDir)] = inbox.For(filepath.Clean(baseDir)).advance(cursors)
	}
	if err := state.WriteJSON(filepath.Join(log.dir, stateFileName), inbox); err != nil {
		return InboxState{}, fmt.Errorf("write inbox state: %w", err)
	}
	return inbox, nil
}
