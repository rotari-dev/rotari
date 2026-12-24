package budget

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/limits"
	"github.com/rotari-dev/rotari/internal/state"
)

// RecordDirName is the directory, in a level's state directory, of the
// files budgets keep there.
const RecordDirName = "budget"

const (
	lockFileName = "lock"
	// deletedFileName, in a basedir, holds the attempts of its deleted runs,
	// so that deleting a run does not give back what it used.
	deletedFileName = "deleted.jsonl"
	// journalFileName, in a level with an attempts budget, holds each
	// attempt as it is allowed to start, before it leaves any other trace,
	// so two runs cannot both take the last one.
	journalFileName = "attempts.jsonl"
)

type deletedRecord struct {
	version  string
	attempts []attempt
}

// lockRecord makes scopeDir's budget directory and takes its lock.
func lockRecord(scopeDir string) (dir string, unlock func(), err error) {
	dir = filepath.Join(scopeDir, RecordDirName)
	// codeql[go/path-injection]: the fixed budget directory of a state directory.
	if err := os.MkdirAll(dir, state.DirectoryMode()); err != nil { // NOSONAR: fixed directory under a state root.
		return "", nil, fmt.Errorf("create the budget record: %w", err)
	}
	unlock, err = state.AcquireStateLock(filepath.Join(dir, lockFileName))
	if err != nil {
		return "", nil, fmt.Errorf("lock the budget record %s: %w", dir, err)
	}
	return dir, unlock, nil
}

// readLines reads a record's attempts. Every line but an unfinished last one,
// which an interrupted write leaves before what it records happened, must be
// readable.
func readLines(path string) ([]attempt, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the budget record: %w", err)
	}
	data = data[:bytes.LastIndexByte(data, '\n')+1]
	var attempts []attempt
	for number, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var item attempt
		if err := json.Unmarshal(line, &item); err != nil || item.Run == "" {
			return nil, fmt.Errorf("budget record %s line %d is unreadable; correct or remove the line", path, number+1)
		}
		attempts = append(attempts, item)
	}
	return attempts, nil
}

// appendLines adds attempts to the record at path, first cutting off an
// unfinished last line. The caller holds the record's lock.
func appendLines(path string, attempts []attempt) (err error) {
	if len(attempts) == 0 {
		return nil
	}
	var lines bytes.Buffer
	encoder := json.NewEncoder(&lines)
	for _, item := range attempts {
		if err := encoder.Encode(item); err != nil {
			return err
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, state.FileMode())
	if err != nil {
		return fmt.Errorf("write the budget record: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("write the budget record: %w", closeErr)
		}
	}()
	end, err := completeLength(file)
	if err != nil {
		return fmt.Errorf("read the budget record: %w", err)
	}
	if err := file.Truncate(end); err != nil {
		return fmt.Errorf("write the budget record: %w", err)
	}
	if _, err := file.WriteAt(lines.Bytes(), end); err != nil {
		return fmt.Errorf("write the budget record: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("write the budget record: %w", err)
	}
	return nil
}

// completeLength is the length of file up to the end of its last whole line.
func completeLength(file *os.File) (int64, error) {
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	buffer := make([]byte, 4096)
	for end := info.Size(); end > 0; {
		size := min(end, int64(len(buffer)))
		if _, err := file.ReadAt(buffer[:size], end-size); err != nil {
			return 0, err
		}
		if index := bytes.LastIndexByte(buffer[:size], '\n'); index >= 0 {
			return end - size + int64(index) + 1, nil
		}
		end -= size
	}
	return 0, nil
}

func (meter *meter) readDeleted(baseDir string) ([]attempt, error) {
	path := filepath.Join(baseDir, RecordDirName, deletedFileName)
	version, err := fileVersion(path)
	if err != nil || version == "" {
		return nil, err
	}
	if kept, ok := meter.deleted[path]; ok && kept.version == version {
		return kept.attempts, nil
	}
	attempts, err := readLines(path)
	if err != nil {
		return nil, err
	}
	for index := range attempts {
		attempts[index].baseDir = baseDir
	}
	meter.deleted[path] = deletedRecord{version: version, attempts: attempts}
	return attempts, nil
}

// KeepDeleted records what runs of the project at paths used, before they
// are deleted, when a budget counts the project's runs. An error means they
// must not be deleted, since that would give back what they used.
func KeepDeleted(store state.Store, paths state.ProjectPaths, runIDs []string) error {
	if len(runIDs) == 0 {
		return nil
	}
	tables, err := Load(paths.BaseDir, paths.ProjectName, nil)
	if err != nil {
		return fmt.Errorf("cannot tell whether a usage budget counts the run: %w", err)
	}
	if len(tables) == 0 {
		return nil
	}
	now := time.Now()
	meter := newMeter(store)
	var used []attempt
	for _, runID := range runIDs {
		runDir, err := state.SafeJoin(paths.RunsDir, runID)
		if err != nil {
			return err
		}
		for _, item := range meter.run(paths.BaseDir, paths.ProjectName, runID, runDir, now) {
			if item.NeverRan || item.Pending {
				// Kept too, or the journal alone would say that it was let
				// start and count it.
				item.Pending, item.NeverRan = false, true
				used = append(used, item)
				continue
			}
			if item.Unmeasured != "" && item.Started.IsZero() {
				// A budget with a later since no longer counts it.
				item.Started = now
			}
			if item.Unmeasured == "" && item.Ended.IsZero() {
				item.Ended = now
			}
			used = append(used, item)
		}
	}
	dir, unlock, err := lockRecord(paths.BaseDir)
	if err != nil {
		return err
	}
	defer unlock()
	return appendLines(filepath.Join(dir, deletedFileName), used)
}

// checkLocks reports an error when the record in scopeDir cannot be locked
// safely between runs.
func checkLocks(scopeDir string) error {
	dir := filepath.Join(scopeDir, RecordDirName)
	// codeql[go/path-injection]: the fixed budget directory of a state directory.
	if err := os.MkdirAll(dir, state.DirectoryMode()); err != nil { // NOSONAR: fixed directory under a state root.
		return fmt.Errorf("create the budget record: %w", err)
	}
	if err := limits.CheckLocking(dir); err != nil {
		return fmt.Errorf("the budget record %s cannot be locked safely: %w", dir, err)
	}
	return nil
}
