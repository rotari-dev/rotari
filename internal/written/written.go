// Package written records the files each attempt wrote in its run's watched
// directories and finds the other jobs' attempts that wrote the same files.
//
// A job's wrapper lists the files it changed in the attempt's
// state.WrittenFileName. When the attempt ends, the coordinator adds that
// listing to its basedir's index, so later attempts of any project in the
// basedir are compared with it without reading run directories. The index
// keeps the attempts of the last Retention.
package written

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// Retention is how long the index keeps an attempt after it finished.
const Retention = 30 * 24 * time.Hour

const (
	indexFileName = "index.jsonl"
	lockFileName  = "index.lock"
)

// Attempt is one attempt's entry in the index.
type Attempt struct {
	Project   string `json:"project"`
	RunID     string `json:"run_id"`
	JobID     string `json:"job_id"`
	JobName   string `json:"job_name,omitempty"`
	AttemptID string `json:"attempt_id"`
	// Fingerprint identifies the job's definition: an attempt with the
	// same one, such as a retry or a rerun of the same work, is expected to
	// write the same files and is not reported.
	Fingerprint string    `json:"fingerprint,omitempty"`
	StartedAt   time.Time `json:"started_at"`
	FinishedAt  time.Time `json:"finished_at"`
	Paths       []string  `json:"paths"`
}

// ReadListing reads an attempt's listing at path. ok is false when there is
// none: the run watched no directories or the attempt never started. When
// the listing has more than state.WrittenLimit lines, the wrapper stopped
// there, and limitReached is true.
func ReadListing(path string) (paths []string, limitReached, ok bool, err error) {
	if err := state.ValidateStatePath(path); err != nil {
		return nil, false, false, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	seen := map[string]bool{}
	lines := 0
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		lines++
		if lines > state.WrittenLimit {
			limitReached = true
			break
		}
		clean := filepath.Clean(line)
		if !seen[clean] {
			seen[clean] = true
			paths = append(paths, clean)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, false, false, err
	}
	sort.Strings(paths)
	return paths, limitReached, true, nil
}

// Record adds attempt to the index in dir, normally the basedir's
// state.WrittenIndexDirName, and returns the other jobs' attempts in it that
// wrote any of attempt's paths, as Overlaps bounds them, with the number
// left out. Entries older than Retention at now are dropped.
func Record(dir string, attempt Attempt, now time.Time) ([]model.WrittenOverlap, int, error) {
	if err := os.MkdirAll(dir, state.DirectoryMode()); err != nil {
		return nil, 0, err
	}
	release, err := state.AcquireStateLock(filepath.Join(dir, lockFileName))
	if err != nil {
		return nil, 0, fmt.Errorf("lock the written-files index: %w", err)
	}
	defer release()
	indexPath := filepath.Join(dir, indexFileName)
	earlier, expired, err := readIndex(indexPath, now)
	if err != nil {
		return nil, 0, err
	}
	overlaps, omitted := Overlaps(earlier, attempt)
	line, err := json.Marshal(attempt)
	if err != nil {
		return nil, 0, err
	}
	if expired {
		err = rewriteIndex(indexPath, earlier, line)
	} else {
		err = appendIndex(indexPath, line)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("update the written-files index: %w", err)
	}
	return overlaps, omitted, nil
}

// readIndex returns the index's attempts that finished within Retention of
// now, and whether any were older.
func readIndex(path string, now time.Time) ([]Attempt, bool, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	var attempts []Attempt
	expired := false
	reader := bufio.NewReader(file)
	for number := 1; ; number++ {
		line, readErr := reader.ReadBytes('\n')
		if text := strings.TrimSpace(string(line)); text != "" {
			var attempt Attempt
			if err := json.Unmarshal([]byte(text), &attempt); err != nil {
				// A line cut short by a crash while it was appended is
				// dropped at the next rewrite rather than blocking every
				// later attempt.
				if readErr == nil {
					return nil, false, fmt.Errorf("%s line %d: %w", path, number, err)
				}
				expired = true
			} else if now.Sub(attempt.FinishedAt) > Retention {
				expired = true
			} else {
				attempts = append(attempts, attempt)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return nil, false, readErr
		}
	}
	return attempts, expired, nil
}

func appendIndex(path string, line []byte) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, state.FileMode())
	if err != nil {
		return err
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func rewriteIndex(path string, kept []Attempt, line []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".rotari-tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	writer := bufio.NewWriter(temporary)
	for _, attempt := range kept {
		data, err := json.Marshal(attempt)
		if err != nil {
			_ = temporary.Close()
			return err
		}
		_, _ = writer.Write(append(data, '\n'))
	}
	_, _ = writer.Write(append(line, '\n'))
	if err := writer.Flush(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Chmod(state.FileMode()); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

// Overlaps returns the attempts in earlier that wrote any of attempt's
// paths, newest first, at most model.WrittenOverlapLimit of them, and how
// many more there were. An attempt with attempt's ID or fingerprint is not
// one. An attempt whose run time overlaps attempt's is reported as
// model.WrittenConcurrent, since both listings then hold the other's files;
// one that had finished before attempt started was overwritten by it.
func Overlaps(earlier []Attempt, attempt Attempt) ([]model.WrittenOverlap, int) {
	mine := make(map[string]bool, len(attempt.Paths))
	for _, path := range attempt.Paths {
		mine[path] = true
	}
	var overlaps []model.WrittenOverlap
	var finished []time.Time
	for _, other := range earlier {
		if other.AttemptID == attempt.AttemptID || other.Fingerprint != "" && other.Fingerprint == attempt.Fingerprint {
			continue
		}
		kind := model.WrittenOverwrote
		switch {
		case !other.FinishedAt.After(attempt.StartedAt):
		case other.StartedAt.Before(attempt.FinishedAt):
			kind = model.WrittenConcurrent
		default:
			// It started after attempt finished, so it reported attempt
			// when it was recorded.
			continue
		}
		overlap := model.WrittenOverlap{Kind: kind, Project: other.Project, RunID: other.RunID, JobID: other.JobID, JobName: other.JobName,
			AttemptID: other.AttemptID, FinishedAt: other.FinishedAt.UTC().Format(time.RFC3339)}
		for _, path := range other.Paths {
			if !mine[path] {
				continue
			}
			overlap.PathCount++
			if len(overlap.Paths) < model.WrittenOverlapPathLimit {
				overlap.Paths = append(overlap.Paths, path)
			}
		}
		if overlap.PathCount > 0 {
			overlaps = append(overlaps, overlap)
			finished = append(finished, other.FinishedAt)
		}
	}
	order := make([]int, len(overlaps))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(i, j int) bool { return finished[order[i]].After(finished[order[j]]) })
	omitted := 0
	if len(order) > model.WrittenOverlapLimit {
		order, omitted = order[:model.WrittenOverlapLimit], len(order)-model.WrittenOverlapLimit
	}
	sorted := make([]model.WrittenOverlap, len(order))
	for index, from := range order {
		sorted[index] = overlaps[from]
	}
	return sorted, omitted
}
