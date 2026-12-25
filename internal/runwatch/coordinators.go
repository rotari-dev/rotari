package runwatch

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// ListDirName is the master directory's coordinator list:
// <masterdir>/coordinators/<run-id>.json for each run whose coordinator is
// active, a <run-id>.d directory beside it for the run's claims and per-host
// observations, and one check stamp per host.
const ListDirName = "coordinators"

const (
	entrySchemaVersion = 1
	entryExtension     = ".json"
	sideExtension      = ".d"
	// ClaimInterrupted is the claim of generation zero's run.interrupted event.
	ClaimInterrupted = "interrupted"
	unresponsiveName = "unresponsive-"
	responsiveName   = "responsive-"
	seenPrefix       = "seen-"
	stampPrefix      = "check-"
)

// ErrNotListed is a claim for a run that has no entry, or no longer has
// one: the run was never listed, or its entry was removed after its end.
var ErrNotListed = errors.New("run is not in the coordinator list")

// Entry is one listed coordinator: where its run is and which process
// coordinates it.
type Entry struct {
	SchemaVersion int    `json:"schema_version"`
	BaseDir       string `json:"basedir"`
	Project       string `json:"project"`
	RunID         string `json:"run_id"`
	Generation    int    `json:"generation,omitempty"`
	Host          string `json:"host"`
	PIDNamespace  string `json:"pid_namespace,omitempty"`
	PID           int    `json:"pid"`
	ProcessStart  string `json:"process_start,omitempty"`
	// Scheduler is the allocation the coordinator runs in, if any, which an
	// unresponsive notice names for checking.
	Scheduler    *model.SchedulerJob `json:"scheduler,omitempty"`
	RegisteredAt string              `json:"registered_at"`
}

// List is the coordinator list of one master directory.
type List struct {
	dir string
}

// OpenList returns masterDir's coordinator list.
func OpenList(masterDir string) List {
	return List{dir: filepath.Join(masterDir, ListDirName)}
}

// Dir is the list's directory.
func (list List) Dir() string {
	return list.dir
}

func (list List) entryPath(runID string) (string, error) {
	if !state.IsValidPathElement(runID) {
		return "", fmt.Errorf("invalid run ID %q", runID)
	}
	return filepath.Join(list.dir, runID+entryExtension), nil
}

func (list List) sideDir(runID string) (string, error) {
	if !state.IsValidPathElement(runID) {
		return "", fmt.Errorf("invalid run ID %q", runID)
	}
	return filepath.Join(list.dir, runID+sideExtension), nil
}

// CurrentEntry describes this process as the coordinator of paths' runID.
func CurrentEntry(paths state.ProjectPaths, runID string, now time.Time) (Entry, error) {
	host, err := os.Hostname()
	if err != nil {
		return Entry{}, fmt.Errorf("identify coordinator host: %w", err)
	}
	baseDir, err := filepath.Abs(paths.BaseDir)
	if err != nil {
		return Entry{}, err
	}
	generation := 0
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return Entry{}, err
	}
	context, err := state.LoadContext(state.NewStore(state.DirectoryMode(), state.FileMode()), runDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Entry{}, fmt.Errorf("read coordinator generation: %w", err)
	}
	if err == nil && context.Coordinator != nil {
		generation = context.Coordinator.Generation
	}
	return Entry{
		SchemaVersion: entrySchemaVersion, BaseDir: baseDir, Project: paths.ProjectName, RunID: runID, Generation: generation,
		Host: host, PIDNamespace: state.PIDNamespace(), PID: os.Getpid(), ProcessStart: state.ProcessStart(os.Getpid()),
		Scheduler: model.DetectSchedulerJob(os.Getenv), RegisteredAt: now.UTC().Format(time.RFC3339Nano),
	}, nil
}

func interruptedClaim(generation int) string {
	if generation <= 0 {
		return ClaimInterrupted
	}
	return ClaimInterrupted + "-" + strconv.Itoa(generation)
}

// Register lists entry. Its claim directory is made first, so a checker that
// sees the entry can always claim; a claim never makes the directory again.
func (list List) Register(entry Entry) error {
	path, err := list.entryPath(entry.RunID)
	if err != nil {
		return err
	}
	side, _ := list.sideDir(entry.RunID)
	if err := os.MkdirAll(list.dir, 0o700); err != nil {
		return fmt.Errorf("create coordinator list: %w", err)
	}
	if err := os.Mkdir(side, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create coordinator claims: %w", err)
	}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	return writeReplacing(list.dir, filepath.Base(path), append(data, '\n'))
}

// Remove takes runID off the list with its claims and observations. A run
// that is not listed is not an error.
//
// The claim directory leaves its place in one rename before anything in it
// is deleted. Deleting it in place would delete a claim while the directory
// still stood, so a checker that read the entry earlier could take the same
// claim again and report the run twice, and a file it made meanwhile would
// leave the directory not empty.
func (list List) Remove(runID string) error {
	path, err := list.entryPath(runID)
	if err != nil {
		return err
	}
	side, _ := list.sideDir(runID)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove coordinator entry: %w", err)
	}
	removed, err := os.MkdirTemp(list.dir, ".removed-")
	if errors.Is(err, fs.ErrNotExist) {
		return nil // the list itself is gone
	}
	if err != nil {
		return fmt.Errorf("remove coordinator claims: %w", err)
	}
	// MkdirTemp only chose an unused name: os.Rename does not replace a
	// directory.
	if err := os.Remove(removed); err != nil {
		return fmt.Errorf("remove coordinator claims: %w", err)
	}
	if err := os.Rename(side, removed); errors.Is(err, fs.ErrNotExist) {
		return nil // another checker removed it
	} else if err != nil {
		return fmt.Errorf("remove coordinator claims: %w", err)
	}
	// A checker that opened the directory before the rename can still write
	// a file into it, so the removal is tried again once.
	err = os.RemoveAll(removed)
	if err != nil {
		err = os.RemoveAll(removed)
	}
	if err != nil {
		return fmt.Errorf("remove coordinator claims: %w", err)
	}
	return nil
}

// Claim takes the named once-only claim of runID with an O_EXCL file beside
// its entry. It reports false when another process claimed it first, and
// ErrNotListed when the run has no claim directory, or lost it before the
// claim was confirmed. ErrNotListed therefore does not say that another
// process took the claim.
func (list List) Claim(runID, name string) (bool, error) {
	side, err := list.sideDir(runID)
	if err != nil {
		return false, err
	}
	path := filepath.Join(side, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, ErrNotListed
	}
	if err != nil {
		// A directory being removed can refuse the file in other ways, such
		// as EINVAL on macOS once it is unlinked.
		if _, statErr := os.Stat(side); errors.Is(statErr, fs.ErrNotExist) {
			return false, ErrNotListed
		}
		return false, fmt.Errorf("claim %s of run %s: %w", name, runID, err)
	}
	// The directory may have been resolved before Remove moved it away and
	// deleted the earlier claim, letting this file be made in the directory
	// being removed. A claim counts only if its file is still where the list
	// keeps it; once it is, the directory was still listed when the file was
	// made, so no earlier claim of the same name existed.
	made, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return false, fmt.Errorf("claim %s of run %s: %w", name, runID, err)
	}
	listed, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !os.SameFile(made, listed)) {
		_ = file.Close()
		return false, ErrNotListed
	}
	if err != nil {
		_ = file.Close()
		return false, fmt.Errorf("claim %s of run %s: %w", name, runID, err)
	}
	host, _ := os.Hostname()
	fmt.Fprintf(file, "%s %s pid %d\n", time.Now().UTC().Format(time.RFC3339Nano), host, os.Getpid())
	if err := file.Close(); err != nil {
		return true, fmt.Errorf("claim %s of run %s: %w", name, runID, err)
	}
	return true, nil
}

// Entries returns the listed coordinators. An entry that cannot be read or
// decoded is a problem that names it; the others are still returned.
func (list List) Entries() ([]Entry, []error, error) {
	files, err := os.ReadDir(list.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read coordinator list %s: %w", list.dir, err)
	}
	var entries []Entry
	var problems []error
	for _, file := range files {
		name := file.Name()
		runID, ok := strings.CutSuffix(name, entryExtension)
		if !ok || strings.HasPrefix(name, ".") || file.IsDir() {
			continue
		}
		path := filepath.Join(list.dir, name)
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed since it was listed
		}
		var entry Entry
		if err == nil {
			err = json.Unmarshal(data, &entry)
		}
		if err == nil && (entry.RunID != runID || entry.BaseDir == "" || !state.IsValidPathElement(entry.Project)) {
			err = errors.New("entry does not name its run")
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("unreadable coordinator entry %s: %w", path, err))
			continue
		}
		entries = append(entries, entry)
	}
	return entries, problems, nil
}

// occurrence returns how many times runID has been claimed unresponsive,
// and whether the last of them has not yet been followed by a responsive
// claim.
func (list List) occurrence(runID string) (int, bool, error) {
	side, err := list.sideDir(runID)
	if err != nil {
		return 0, false, err
	}
	files, err := os.ReadDir(side)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, ErrNotListed
	}
	if err != nil {
		return 0, false, err
	}
	unresponsive, responsive := 0, 0
	for _, file := range files {
		if n, ok := claimNumber(file.Name(), unresponsiveName); ok && n > unresponsive {
			unresponsive = n
		}
		if n, ok := claimNumber(file.Name(), responsiveName); ok && n > responsive {
			responsive = n
		}
	}
	return unresponsive, unresponsive > responsive, nil
}

func claimNumber(name, prefix string) (int, bool) {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n > 0
}

// hostObservation is the heartbeat one host last saw change, and when, by that
// host's own clock.
type hostObservation struct {
	Seq    uint64 `json:"seq"`
	SeenAt string `json:"seen_at"`
}

// hostKey names a host in file names, whatever characters its name has.
func hostKey(host string) string {
	sum := sha256.Sum256([]byte(host))
	return hex.EncodeToString(sum[:8])
}

func (list List) loadObservation(runID, host string) (hostObservation, time.Time, bool, error) {
	side, err := list.sideDir(runID)
	if err != nil {
		return hostObservation{}, time.Time{}, false, err
	}
	data, err := os.ReadFile(filepath.Join(side, seenPrefix+hostKey(host)+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return hostObservation{}, time.Time{}, false, nil
	}
	if err != nil {
		return hostObservation{}, time.Time{}, false, err
	}
	var seen hostObservation
	if err := json.Unmarshal(data, &seen); err != nil {
		// A torn or foreign record starts the wait again.
		return hostObservation{}, time.Time{}, false, nil
	}
	at, err := time.Parse(time.RFC3339Nano, seen.SeenAt)
	if err != nil {
		return hostObservation{}, time.Time{}, false, nil
	}
	return seen, at, true, nil
}

func (list List) saveObservation(runID, host string, seen hostObservation) error {
	side, err := list.sideDir(runID)
	if err != nil {
		return err
	}
	data, err := json.Marshal(seen)
	if err != nil {
		return err
	}
	err = writeReplacing(side, seenPrefix+hostKey(host)+".json", data)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // removed meanwhile; nothing to watch
	}
	return err
}

// writeReplacing replaces dir/name through a temporary file and a rename,
// without making dir: a run removed from the list stays removed.
func writeReplacing(dir, name string, data []byte) error {
	temporary, err := os.CreateTemp(dir, "."+name+".*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), filepath.Join(dir, name))
}

// createStamp makes host's check stamp at path unless another command made
// it first. Its content names the host for a person reading the list; only
// its time is read.
func createStamp(path, host string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := file.WriteString(host + "\n"); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// Due reports whether host should check the list at now: when the list
// exists and host's stamp is not from the last Interval by host's own
// clock. It then stamps the check without a lock, so parallel commands never
// wait on each other; the last writer wins. Only the stamp's time changes:
// it is made once, and after that its time is set in place, so the list
// never holds a half-written stamp or a temporary file for it. A stamp that
// cannot be written is an error, and the check is still due.
func (list List) Due(host string, now time.Time) (bool, error) {
	stamp := filepath.Join(list.dir, stampPrefix+hostKey(host))
	info, err := os.Stat(stamp)
	if err == nil {
		age := now.Sub(info.ModTime())
		if age < Interval && age > -Interval {
			return false, nil
		}
	} else if errors.Is(err, fs.ErrNotExist) {
		if _, dirErr := os.Stat(list.dir); errors.Is(dirErr, fs.ErrNotExist) {
			return false, nil // no coordinator ever listed
		}
		if err := createStamp(stamp, host); err != nil {
			return true, fmt.Errorf("stamp the coordinator check: %w", err)
		}
	}
	// The stamp's time is this host's clock, not the file server's.
	if err := os.Chtimes(stamp, now, now); err != nil {
		return true, fmt.Errorf("stamp the coordinator check: %w", err)
	}
	return true, nil
}
