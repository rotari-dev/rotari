package limits

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// lockFileName is the file in a record directory whose flock lock guards
// checking and registering.
const lockFileName = "lock"

const entrySuffix = ".json"

// Entry is one attempt a level counts. Its file name is a hash of the run
// directory, job, and attempt, never the IDs as path elements. It is
// written once, when the attempt is about to be submitted, and removed when
// the attempt ends.
type Entry struct {
	BaseDir    string            `json:"basedir"`
	Project    string            `json:"project"`
	Run        string            `json:"run"`
	RunDir     string            `json:"run_dir"`
	Job        string            `json:"job"`
	Attempt    string            `json:"attempt,omitempty"`
	AttemptDir string            `json:"attempt_dir"`
	Tags       map[string]string `json:"tags,omitempty"`
	Executor   string            `json:"executor"`
	Host       string            `json:"host"`
	PID        int               `json:"pid"`
	RecordedAt string            `json:"recorded_at"`
}

func entryName(runDir, jobID, attemptID string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(runDir) + "\x00" + jobID + "\x00" + attemptID))
	return hex.EncodeToString(sum[:16]) + entrySuffix
}

func isEntryName(name string) bool {
	digits, ok := strings.CutSuffix(name, entrySuffix)
	if !ok || len(digits) != 32 {
		return false
	}
	_, err := hex.DecodeString(digits)
	return err == nil && strings.ToLower(digits) == digits
}

// record reads one level's entries. Entries never change once written, so
// it keeps those it has read by file name.
type record struct {
	dir   string
	cache map[string]Entry
}

// entries lists the record's entries. A missing directory has none. An
// entry removed while it is read is skipped; any other entry that cannot
// be read is an error, since skipping it would undercount.
func (current *record) entries() (map[string]Entry, error) {
	return current.read(false)
}

// read lists the record's entries as entries does; with skipUnreadable, it
// leaves out an entry it cannot read instead of failing.
func (current *record) read(skipUnreadable bool) (map[string]Entry, error) {
	files, err := os.ReadDir(current.dir)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]Entry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read limits record %s: %w", current.dir, err)
	}
	entries := make(map[string]Entry, len(files))
	cache := make(map[string]Entry, len(files))
	for _, file := range files {
		name := file.Name()
		if !isEntryName(name) {
			continue
		}
		if entry, ok := current.cache[name]; ok {
			entries[name], cache[name] = entry, entry
			continue
		}
		path := filepath.Join(current.dir, name)
		// codeql[go/path-injection]: name is a hash checked by isEntryName in the record directory.
		data, err := os.ReadFile(path) // NOSONAR: name is a hash checked by isEntryName.
		if errors.Is(err, os.ErrNotExist) || err != nil && skipUnreadable {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read limits record entry %s: %w", path, err)
		}
		var entry Entry
		if err := json.Unmarshal(data, &entry); err != nil || entry.RunDir == "" {
			if skipUnreadable {
				continue
			}
			if err == nil {
				err = errors.New("no run directory")
			}
			return nil, fmt.Errorf("limits record entry %s is unreadable: %v; remove it once its job has ended", path, err)
		}
		entries[name], cache[name] = entry, entry
	}
	current.cache = cache
	return entries, nil
}

// localHost names this host as the entries its coordinators register do.
func localHost() (string, error) {
	host, err := os.Hostname()
	if err != nil {
		return "", fmt.Errorf("determine local host: %w", err)
	}
	return host, nil
}

// ended reports whether entry's attempt can no longer be running: it
// recorded a terminal status or, for an entry registered on localHost, its
// run has a summary or its run directory is gone. Another host may see a
// run directory at another path or not at all, so only the attempt's own
// status ends that host's entries. An attempt that ended without any of
// them, such as one whose coordinator was killed before it submitted it,
// stays counted until its run releases it or `rotari unlock` recovers its
// run.
func ended(store state.Store, entry Entry, localHost string) bool {
	if localHost != "" && entry.Host == localHost {
		if _, err := os.Stat(entry.RunDir); errors.Is(err, os.ErrNotExist) {
			return true
		}
		if _, err := os.Stat(filepath.Join(entry.RunDir, "summary.json")); err == nil {
			return true
		}
	}
	if entry.AttemptDir == "" {
		return false
	}
	return jobstatus.ReadAttempt(store, entry.AttemptDir).Finished()
}

// Counts are a level's counted attempts: all of them, those of each
// executor kind, and, for each tag key the level limits, those of each
// value.
type Counts struct {
	Total     int
	Executors map[string]int
	Tags      map[string]map[string]int
}

func count(entries map[string]Entry, limits model.SharedLimits) Counts {
	counted := Counts{Executors: map[string]int{}, Tags: make(map[string]map[string]int, len(limits.Tags))}
	for key := range limits.Tags {
		counted.Tags[key] = map[string]int{}
	}
	for _, entry := range entries {
		counted.Total++
		counted.Executors[entry.Executor]++
		for key, values := range counted.Tags {
			if value, ok := entry.Tags[key]; ok {
				values[value]++
			}
		}
	}
	return counted
}

// Holding is the limit that holds a job back: a level's limit of all
// jobs, with Executor set its limit for the job's executor kind, or, with
// Key set, its limit for the job's value of tag Key.
type Holding struct {
	Level    string
	Executor string
	Key      string
	Value    string
	Count    int
	Limit    int
}

// String is the wait reason views show, LEVEL KEY limit (n/N), such as
// "global total limit (50/50)", "basedir slurm limit (20/20)", or "project
// tag limit idea=foo (10/10)".
func (holding Holding) String() string {
	switch {
	case holding.Key != "":
		return fmt.Sprintf("%s %s limit %s=%s (%d/%d)", holding.Level, TagKey, holding.Key, holding.Value, holding.Count, holding.Limit)
	case holding.Executor != "":
		return fmt.Sprintf("%s %s limit (%d/%d)", holding.Level, holding.Executor, holding.Count, holding.Limit)
	}
	return fmt.Sprintf("%s %s limit (%d/%d)", holding.Level, TotalKey, holding.Count, holding.Limit)
}

// holding returns the first of the level's limits that has no room for a
// job of executor kind with tags: its limit of all jobs, its limit for the
// executor kind, then its tag limits by key.
func (counted Counts) holding(limits model.SharedLimits, executor string, tags map[string]string) (Holding, bool) {
	if limits.Total > 0 && counted.Total >= limits.Total {
		return Holding{Level: limits.Level, Count: counted.Total, Limit: limits.Total}, true
	}
	if limit := ExecutorLimit(limits.Executors, executor); limit > 0 && counted.Executors[executor] >= limit {
		return Holding{Level: limits.Level, Executor: executor, Count: counted.Executors[executor], Limit: limit}, true
	}
	return TagHolding(limits.Level, limits.Tags, counted.Tags, tags)
}

// TagHolding returns the first tag limit, by key, that has no room for a
// job with tags, given the running jobs of each value of each limited key.
func TagHolding(level string, limits map[string]int, running map[string]map[string]int, tags map[string]string) (Holding, bool) {
	for _, key := range sortedKeys(limits) {
		value, ok := tags[key]
		if !ok {
			continue
		}
		if n := running[key][value]; n >= limits[key] {
			return Holding{Level: level, Key: key, Value: value, Count: n, Limit: limits[key]}, true
		}
	}
	return Holding{}, false
}

// full reports whether any of the level's limits has no room left for some
// job: its limit of all jobs, an executor kind's, or a tag limit for some
// value.
func (counted Counts) full(limits model.SharedLimits) bool {
	if limits.Total > 0 && counted.Total >= limits.Total {
		return true
	}
	for kind, n := range counted.Executors {
		if limit := ExecutorLimit(limits.Executors, kind); limit > 0 && n >= limit {
			return true
		}
	}
	for key, values := range counted.Tags {
		for _, n := range values {
			if n >= limits.Tags[key] {
				return true
			}
		}
	}
	return false
}
