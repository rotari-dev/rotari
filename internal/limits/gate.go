package limits

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// Run identifies the run a Gate counts attempts for.
type Run struct {
	BaseDir string
	Project string
	RunID   string
	RunDir  string
}

// Gate counts one run's attempts against the limits it shares with other
// runs. A run that has shared limits registers each attempt with Acquire
// before submitting it and calls Release once it ends.
type Gate struct {
	run    Run
	levels []gateLevel
	store  state.Store
	host   string
	warnf  func(string, ...any)
	now    func() time.Time

	// mu serializes Acquire within the process; the level locks serialize
	// it across processes.
	mu sync.Mutex
	// registered are the entry names of the run's counted attempts.
	registered map[string]bool
	// lastPrune is when Acquire last looked for ended entries.
	lastPrune time.Time
}

type gateLevel struct {
	limits model.SharedLimits
	record *record
}

func (level gateLevel) dir() string { return level.record.dir }

// pruneInterval bounds how often a run whose job does not fit looks for
// entries of attempts that ended.
var pruneInterval = 2 * time.Second

// flock is syscall.Flock; tests replace it to simulate a file system that
// does not enforce locks.
var flock = syscall.Flock

// Open prepares a run's gate for its shared limits, in the order of
// Levels, or returns nil when it has none. It checks that each level's
// record directory enforces flock locks, so a file system that ignores them
// fails the run rather than letting it run unlimited. warnf receives errors
// that do not affect counting, such as an entry that could not be removed.
func Open(shared []model.SharedLimits, run Run, store state.Store, warnf func(string, ...any)) (*Gate, error) {
	if len(shared) == 0 {
		return nil, nil
	}
	if err := validate(shared); err != nil {
		return nil, err
	}
	host, err := localHost()
	if err != nil {
		return nil, err
	}
	gate := &Gate{run: run, store: store, host: host, warnf: warnf, now: time.Now, registered: make(map[string]bool)}
	for _, limits := range shared {
		dir := RecordDir(limits)
		// codeql[go/path-injection]: the record directory is the fixed limits directory of a level's state directory.
		if err := os.MkdirAll(dir, store.DirectoryMode); err != nil { // NOSONAR: fixed limits directory under a state root.
			return nil, fmt.Errorf("create the %s limits record: %w", limits.Level, err)
		}
		if err := selfTest(dir); err != nil {
			return nil, fmt.Errorf("the %s limits record %s cannot be locked safely, so its limits (from %s) cannot be enforced: %w", limits.Level, dir, sourcesText(limits.Sources), err)
		}
		gate.levels = append(gate.levels, gateLevel{limits: limits, record: &record{dir: dir}})
	}
	return gate, nil
}

// CheckLocking reports an error when dir's file system does not enforce the
// flock locks that runs sharing a record in it rely on.
func CheckLocking(dir string) error { return selfTest(dir) }

// selfTest checks that dir enforces flock locks between two descriptors of
// one file, as it must between the coordinators that share it.
func selfTest(dir string) error {
	first, err := os.CreateTemp(dir, ".lock-probe-")
	if err != nil {
		return err
	}
	path := first.Name()
	defer os.Remove(path)
	defer first.Close()
	// Opened for writing: NFS emulates flock with POSIX locks, and an
	// exclusive one needs a writable descriptor.
	// codeql[go/path-injection]: path was created by os.CreateTemp in the record directory.
	second, err := os.OpenFile(path, os.O_RDWR, 0) // NOSONAR: path was created by os.CreateTemp.
	if err != nil {
		return err
	}
	defer second.Close()
	if err := flock(int(first.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("lock a probe file: %w", err)
	}
	defer flock(int(first.Fd()), syscall.LOCK_UN)
	err = flock(int(second.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		_ = flock(int(second.Fd()), syscall.LOCK_UN)
		return errors.New("a second lock of a locked probe file succeeded; the file system does not enforce flock locks")
	}
	if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
		return fmt.Errorf("lock a locked probe file: %w", err)
	}
	return nil
}

// lock takes every level's lock, in the order of Levels, and returns a
// function that releases them in reverse order.
func lock(levels []gateLevel) (func(), error) {
	releases := make([]func(), 0, len(levels))
	unlock := func() {
		for index := len(releases) - 1; index >= 0; index-- {
			releases[index]()
		}
	}
	for _, level := range levels {
		release, err := state.AcquireStateLock(filepath.Join(level.dir(), lockFileName))
		if err != nil {
			unlock()
			return nil, fmt.Errorf("lock the %s limits record %s: %w", level.limits.Level, level.dir(), err)
		}
		releases = append(releases, release)
	}
	return unlock, nil
}

// Acquire registers the first of jobs, in order, that every shared limit
// has room for, and returns its index; -1 means none of them fits now.
// executor is the jobs' executor. A record it cannot read or write is an
// error, never a reason to start a job unlimited.
func (gate *Gate) Acquire(executor string, jobs []model.JobSpec) (int, error) {
	if len(jobs) == 0 {
		return -1, nil
	}
	gate.mu.Lock()
	defer gate.mu.Unlock()
	unlock, err := lock(gate.levels)
	if err != nil {
		return -1, err
	}
	defer unlock()
	counted, err := gate.count(false)
	if err != nil {
		return -1, err
	}
	index := gate.fit(counted, executor, jobs)
	if index < 0 && gate.now().Sub(gate.lastPrune) >= pruneInterval {
		gate.lastPrune = gate.now()
		if counted, err = gate.count(true); err != nil {
			return -1, err
		}
		index = gate.fit(counted, executor, jobs)
	}
	if index < 0 {
		return -1, nil
	}
	if err := gate.register(executor, jobs[index]); err != nil {
		return -1, err
	}
	return index, nil
}

// count counts each level's record. With prune, it first removes entries
// of attempts that ended, other than the run's own, which it releases
// itself.
func (gate *Gate) count(prune bool) ([]Counts, error) {
	counted := make([]Counts, len(gate.levels))
	for index, level := range gate.levels {
		entries, err := level.record.entries()
		if err != nil {
			return nil, err
		}
		if prune {
			for name, entry := range entries {
				if gate.registered[name] || !ended(gate.store, entry, gate.host) {
					continue
				}
				path := filepath.Join(level.dir(), name)
				if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
					return nil, fmt.Errorf("remove ended limits record entry %s: %w", path, err)
				}
				delete(entries, name)
			}
		}
		counted[index] = count(entries, level.limits)
	}
	return counted, nil
}

func (gate *Gate) fit(counted []Counts, executor string, jobs []model.JobSpec) int {
	for index, job := range jobs {
		fits := true
		for level := range gate.levels {
			if _, held := counted[level].holding(gate.levels[level].limits, executor, job.Tags); held {
				fits = false
				break
			}
		}
		if fits {
			return index
		}
	}
	return -1
}

func (gate *Gate) register(executor string, job model.JobSpec) error {
	attemptDir, err := state.AttemptJobDir(gate.run.RunDir, job)
	if err != nil {
		return err
	}
	entry := Entry{
		BaseDir: gate.run.BaseDir, Project: gate.run.Project, Run: gate.run.RunID, RunDir: filepath.Clean(gate.run.RunDir),
		Job: job.ID, Attempt: job.AttemptID, AttemptDir: attemptDir, Tags: job.Tags, Executor: executor,
		Host: gate.host, PID: os.Getpid(), RecordedAt: gate.now().UTC().Format(time.RFC3339Nano),
	}
	name := entryName(gate.run.RunDir, job.ID, job.AttemptID)
	for index, level := range gate.levels {
		if err := gate.store.WriteJSON(filepath.Join(level.dir(), name), entry); err != nil {
			for _, written := range gate.levels[:index] {
				_ = os.Remove(filepath.Join(written.dir(), name))
			}
			return fmt.Errorf("record job %s in the %s limits record: %w", job.ID, level.limits.Level, err)
		}
	}
	gate.registered[name] = true
	return nil
}

// Release stops counting job's attempt, once it has ended or will never be
// submitted. Removing an entry needs no lock: it only frees a slot.
func (gate *Gate) Release(job model.JobSpec) {
	name := entryName(gate.run.RunDir, job.ID, job.AttemptID)
	gate.mu.Lock()
	registered := gate.registered[name]
	delete(gate.registered, name)
	gate.mu.Unlock()
	if registered {
		gate.remove(name)
	}
}

// ReleaseRun stops counting every attempt the run still counts. A run that
// finished calls it last; one whose coordinator stopped while its jobs run
// on does not, so their entries keep counting them.
func (gate *Gate) ReleaseRun() {
	gate.mu.Lock()
	names := make([]string, 0, len(gate.registered))
	for name := range gate.registered {
		names = append(names, name)
	}
	gate.registered = make(map[string]bool)
	gate.mu.Unlock()
	for _, name := range names {
		gate.remove(name)
	}
}

func (gate *Gate) remove(name string) {
	for _, level := range gate.levels {
		path := filepath.Join(level.dir(), name)
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) && gate.warnf != nil {
			gate.warnf("failed to remove %s limits record entry %s: %v", level.limits.Level, path, err)
		}
	}
}

// ReleaseRun removes runDir's entries from the records of shared, the
// limits the run had, so that `rotari unlock` of a run whose coordinator
// stopped frees the slots its jobs held. It returns how many it removed.
func ReleaseRun(shared []model.SharedLimits, runDir string) (int, error) {
	runDir = filepath.Clean(runDir)
	runInfo, _ := os.Stat(runDir)
	// The run may be named by another path to the same directory.
	sameRun := func(dir string) bool {
		if filepath.Clean(dir) == runDir {
			return true
		}
		if runInfo == nil {
			return false
		}
		info, err := os.Stat(dir)
		return err == nil && os.SameFile(info, runInfo)
	}
	removed := 0
	for _, limits := range shared {
		if limits.ScopeDir == "" {
			continue
		}
		dir := RecordDir(limits)
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			continue
		}
		current := &record{dir: dir}
		unlock, err := lock([]gateLevel{{limits: limits, record: current}})
		if err != nil {
			return removed, err
		}
		// An entry no run can read belongs to no run unlock can name.
		entries, err := current.read(true)
		if err == nil {
			for name, entry := range entries {
				if !sameRun(entry.RunDir) {
					continue
				}
				path := filepath.Join(dir, name)
				if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
					err = fmt.Errorf("remove limits record entry %s: %w", path, removeErr)
					break
				}
				removed++
			}
		}
		unlock()
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}
