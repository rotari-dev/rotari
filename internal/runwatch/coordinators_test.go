package runwatch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/state"
)

// listedEntry lists paths' runID as coordinated by pid on host.
func listedEntry(t *testing.T, list List, baseDir, project, runID, host string, pid int) Entry {
	t.Helper()
	entry := Entry{SchemaVersion: entrySchemaVersion, BaseDir: baseDir, Project: project, RunID: runID, Host: host,
		PIDNamespace: state.PIDNamespace(), PID: pid, Scheduler: &model.SchedulerJob{Name: "Slurm", JobID: "812345"},
		RegisteredAt: "2026-12-15T00:00:00Z"}
	if err := list.Register(entry); err != nil {
		t.Fatal(err)
	}
	return entry
}

type deliveries struct {
	mu     sync.Mutex
	events []notification.Event
}

func (d *deliveries) deliver(_ state.ProjectPaths, event notification.Event) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.events = append(d.events, event)
	return nil
}

func (d *deliveries) kinds() []notification.EventKind {
	d.mu.Lock()
	defer d.mu.Unlock()
	kinds := make([]notification.EventKind, 0, len(d.events))
	for _, event := range d.events {
		kinds = append(kinds, event.Kind)
	}
	return kinds
}

func testChecker(t *testing.T, masterDir string, sink *deliveries, now *time.Time) Checker {
	t.Helper()
	checker, err := NewChecker(masterDir, sink.deliver)
	if err != nil {
		t.Fatal(err)
	}
	checker.Now = func() time.Time { return *now }
	return checker
}

func TestCurrentEntryDefaultsMissingContextToGenerationZero(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "legacy")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.RunsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry, err := CurrentEntry(paths, "run-legacy", time.Now())
	if err != nil || entry.Generation != 0 {
		t.Fatalf("CurrentEntry() = %+v, %v; want legacy generation 0", entry, err)
	}
}

// A listed local coordinator that is gone is reported once, by whichever of
// several checkers claims it first, and then leaves the list; a live one
// and a finished run are never reported.
func TestCheckerReportsADeadLocalCoordinatorOnce(t *testing.T) {
	baseDir, masterDir := t.TempDir(), t.TempDir()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	list := OpenList(masterDir)
	writeProject(t, baseDir, "killed", "run-killed", 1<<30)
	listedEntry(t, list, baseDir, "killed", "run-killed", host, 1<<30)
	writeProject(t, baseDir, "live", "run-live", os.Getpid())
	listedEntry(t, list, baseDir, "live", "run-live", host, os.Getpid())
	finished, err := state.ResolveProjectPaths(baseDir, "finished")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(finished.RunsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(finished.MetaFile, model.Meta{Phase: "finished", LastRunID: "run-finished"}); err != nil {
		t.Fatal(err)
	}
	listedEntry(t, list, baseDir, "finished", "run-finished", host, 1<<30)

	sink := &deliveries{}
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	var wait sync.WaitGroup
	for range 4 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := testChecker(t, masterDir, sink, &now).Check(); err != nil {
				t.Error(err)
			}
		}()
	}
	wait.Wait()
	if kinds := sink.kinds(); len(kinds) != 1 || kinds[0] != notification.RunInterrupted {
		t.Fatalf("deliveries = %v, want one run.interrupted", kinds)
	}
	records, _, err := testChecker(t, masterDir, sink, &now).Log.Records()
	if err != nil || len(records) != 1 || records[0].RunID != "run-killed" || records[0].Events[0].Interruption == nil {
		t.Fatalf("records = %#v, %v", records, err)
	}
	entries, problems, err := list.Entries()
	if err != nil || len(problems) != 0 || len(entries) != 1 || entries[0].RunID != "run-live" {
		t.Fatalf("entries left = %#v, %v, %v; want only the live run", entries, problems, err)
	}
	// A checker that starts later finds nothing more to report.
	if err := testChecker(t, masterDir, sink, &now).Check(); err != nil || len(sink.kinds()) != 1 {
		t.Fatalf("a later check delivered again: %v, %v", sink.kinds(), err)
	}
}

// A checker whose claim finds the run already off the list, because another
// checker removed the entry before the claim was confirmed, still reports the
// run unless it was recorded: no order of checkers loses or repeats it.
func TestCheckerReportsARunRemovedBeforeItsClaim(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	for _, recorded := range []bool{false, true} {
		t.Run(fmt.Sprintf("recorded=%v", recorded), func(t *testing.T) {
			baseDir, masterDir := t.TempDir(), t.TempDir()
			writeProject(t, baseDir, "killed", "run-killed", 1<<30)
			entry := listedEntry(t, OpenList(masterDir), baseDir, "killed", "run-killed", host, 1<<30)
			paths, err := state.ResolveProjectPaths(baseDir, "killed")
			if err != nil {
				t.Fatal(err)
			}
			sink := &deliveries{}
			now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
			checker := testChecker(t, masterDir, sink, &now)
			if recorded {
				if err := checker.Check(); err != nil {
					t.Fatal(err)
				}
			} else if err := checker.List.Remove(entry.RunID); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := checker.stopped(entry, paths); err != nil {
					t.Fatal(err)
				}
			}
			if kinds := sink.kinds(); len(kinds) != 1 || kinds[0] != notification.RunInterrupted {
				t.Fatalf("deliveries = %v, want one run.interrupted", kinds)
			}
			if records, _, err := checker.Log.Records(); err != nil || len(records) != 1 {
				t.Fatalf("records = %#v, %v; want one", records, err)
			}
		})
	}
}

// A coordinator on another host is judged by its heartbeat, by the checking
// host's own clock: unresponsive once it stayed unchanged for
// ListedUnresponsiveAfter, responsive when it moves, and unresponsive again
// as a new occurrence, each once across checkers.
func TestCheckerReportsAnUnresponsiveRemoteCoordinatorPerOccurrence(t *testing.T) {
	baseDir, masterDir := t.TempDir(), t.TempDir()
	list := OpenList(masterDir)
	runDir := writeRemoteRun(t, baseDir, "remote", "run-remote", 1)
	paths, err := state.ResolveProjectPaths(baseDir, "remote")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: model.ConcurrentProjectPhase, Runs: map[string]model.RunLifecycle{
		"run-remote": {Phase: "running", RunName: "nightly"}}}); err != nil {
		t.Fatal(err)
	}
	listedEntry(t, list, baseDir, "remote", "run-remote", "login2.invalid", 4242)
	sink := &deliveries{}
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	check := func() {
		t.Helper()
		for range 2 {
			if err := testChecker(t, masterDir, sink, &now).Check(); err != nil {
				t.Fatal(err)
			}
		}
	}
	check()
	now = now.Add(ListedUnresponsiveAfter - time.Second)
	check()
	if len(sink.kinds()) != 0 {
		t.Fatalf("reported before %s: %v", ListedUnresponsiveAfter, sink.kinds())
	}
	now = now.Add(time.Second)
	check()
	if kinds := sink.kinds(); len(kinds) != 1 || kinds[0] != notification.RunUnresponsive {
		t.Fatalf("deliveries = %v, want one run.unresponsive", kinds)
	}
	message := sink.events[0].Message
	for _, want := range []string{"login2.invalid", "not established", "ssh login2.invalid ps -p 4242", "squeue -j 812345", "Do not run rotari unlock"} {
		if !strings.Contains(message, want) {
			t.Errorf("unresponsive message omits %q: %s", want, message)
		}
	}
	writeBeat(t, runDir, 2)
	now = now.Add(time.Minute)
	check()
	if kinds := sink.kinds(); len(kinds) != 2 || kinds[1] != notification.RunResponsive {
		t.Fatalf("deliveries = %v, want run.responsive second", kinds)
	}
	now = now.Add(ListedUnresponsiveAfter)
	check()
	if kinds := sink.kinds(); len(kinds) != 3 || kinds[2] != notification.RunUnresponsive {
		t.Fatalf("deliveries = %v, want a second run.unresponsive", kinds)
	}
	// Another host keeps its own observation: it has seen no change yet.
	other := testChecker(t, masterDir, sink, &now)
	other.Host = "login3.invalid"
	if err := other.Check(); err != nil || len(sink.kinds()) != 3 {
		t.Fatalf("another host reported at its first look: %v, %v", sink.kinds(), err)
	}
	// The run ends: its entry leaves the list, whoever looks.
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: model.ConcurrentProjectPhase, Runs: map[string]model.RunLifecycle{
		"run-remote": {Phase: "finished"}}}); err != nil {
		t.Fatal(err)
	}
	check()
	if entries, _, err := list.Entries(); err != nil || len(entries) != 0 {
		t.Fatalf("a finished run stays listed: %#v, %v", entries, err)
	}
}

func TestCheckerIgnoresHeartbeatFromSupersededCoordinator(t *testing.T) {
	baseDir, masterDir := t.TempDir(), t.TempDir()
	list := OpenList(masterDir)
	runDir := writeRemoteRun(t, baseDir, "remote", "run-remote", 1)
	paths, err := state.ResolveProjectPaths(baseDir, "remote")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.NewStore(0o755, 0o644).SaveCoordinatorOwnership(runDir, model.RunCoordinatorOwnership{
		Version: model.RunCoordinatorOwnershipVersion, RunID: "run-remote", Generation: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: model.ConcurrentProjectPhase, Runs: map[string]model.RunLifecycle{
		"run-remote": {Phase: "running", RunName: "nightly"},
	}}); err != nil {
		t.Fatal(err)
	}
	listedEntry(t, list, baseDir, "remote", "run-remote", "login2.invalid", 4242)
	sink := &deliveries{}
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC).Add(ListedUnresponsiveAfter + time.Minute)
	if err := testChecker(t, masterDir, sink, &now).Check(); err != nil {
		t.Fatal(err)
	}
	if kinds := sink.kinds(); len(kinds) != 0 {
		t.Fatalf("stale generation heartbeat caused notifications: %v", kinds)
	}
}

// A command checks at most once per Interval on a host, by that host's
// clock, and not at all before any coordinator was listed.
func TestDueRateLimitsChecksPerHost(t *testing.T) {
	masterDir := t.TempDir()
	list := OpenList(masterDir)
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	if due, err := list.Due("h1", now); due || err != nil {
		t.Fatalf("due before any coordinator was listed: %v, %v", due, err)
	}
	if _, err := os.Stat(list.Dir()); !os.IsNotExist(err) {
		t.Fatalf("an unneeded check made the list: %v", err)
	}
	if err := os.MkdirAll(list.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		host  string
		after time.Duration
		want  bool
	}{
		{"h1", 0, true}, {"h1", 10 * time.Second, false}, {"h2", 0, true},
		{"h1", Interval, true}, {"h1", Interval + time.Second, false},
	} {
		if due, err := list.Due(step.host, now.Add(step.after)); due != step.want || err != nil {
			t.Fatalf("Due(%s, +%s) = %v, %v; want %v", step.host, step.after, due, err, step.want)
		}
	}
	// A stamp from a clock far ahead does not stop checks.
	if due, _ := list.Due("h1", now.Add(-time.Hour)); !due {
		t.Fatal("a stamp from the future stopped checks")
	}
}

// A due check changes only its stamp's time: a command that reads the list
// meanwhile, as parallel commands do, never sees a temporary file or a stamp
// with other content.
func TestDueOnlyRetimesItsStamp(t *testing.T) {
	list := OpenList(t.TempDir())
	if err := os.MkdirAll(list.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	if due, err := list.Due("h1", now); !due || err != nil {
		t.Fatalf("first check: %v, %v", due, err)
	}
	stamp := filepath.Join(list.Dir(), stampPrefix+hostKey("h1"))
	done := make(chan struct{})
	var wait sync.WaitGroup
	for worker := range 4 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for i := range 200 {
				at := now.Add(time.Duration(i*4+worker+1) * Interval)
				if due, err := list.Due("h1", at); !due || err != nil {
					t.Errorf("Due at %s = %v, %v", at, due, err)
					return
				}
			}
		}()
	}
	go func() { wait.Wait(); close(done) }()
	for finished := false; !finished; {
		select {
		case <-done:
			finished = true
		default:
		}
		files, err := os.ReadDir(list.Dir())
		if err != nil {
			t.Fatal(err)
		}
		if len(files) != 1 || files[0].Name() != filepath.Base(stamp) {
			names := []string{}
			for _, file := range files {
				names = append(names, file.Name())
			}
			t.Fatalf("the list holds %v during checks, want only the stamp", names)
		}
		if data, err := os.ReadFile(stamp); err != nil || string(data) != "h1\n" {
			t.Fatalf("stamp = %q, %v", data, err)
		}
	}
}

// Removing a run while checkers still claim it never lets a claim it held be
// taken again: the run is reported at most once, and the removal succeeds
// whatever the checkers write meanwhile.
func TestRemoveRacingClaimsNeverClaimsTwice(t *testing.T) {
	list := OpenList(t.TempDir())
	for round := range 300 {
		runID := fmt.Sprintf("run-%d", round)
		listedEntry(t, list, "/base", "p", runID, "h", 1)
		if claimed, err := list.Claim(runID, ClaimInterrupted); !claimed || err != nil {
			t.Fatalf("first claim: %v, %v", claimed, err)
		}
		start := make(chan struct{})
		var wait sync.WaitGroup
		var again atomic.Int64
		for range 4 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				<-start
				for {
					claimed, err := list.Claim(runID, ClaimInterrupted)
					if claimed {
						again.Add(1)
					}
					if errors.Is(err, ErrNotListed) {
						return
					}
					if err != nil {
						t.Error(err)
						return
					}
				}
			}()
		}
		close(start)
		if err := list.Remove(runID); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		wait.Wait()
		if n := again.Load(); n != 0 {
			t.Fatalf("round %d: the interrupted claim was taken %d more times", round, n)
		}
	}
	files, err := os.ReadDir(list.Dir())
	if err != nil || len(files) != 0 {
		t.Fatalf("left in the list: %v, %v", files, err)
	}
}

// An entry that cannot be decoded is reported by name, never skipped
// silently, and the other entries are still checked.
func TestCheckerReportsAnUnreadableEntry(t *testing.T) {
	masterDir := t.TempDir()
	list := OpenList(masterDir)
	if err := os.MkdirAll(list.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(list.Dir(), "run-bad.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	err := testChecker(t, masterDir, &deliveries{}, &now).Check()
	if err == nil || !strings.Contains(err.Error(), "run-bad.json") {
		t.Fatalf("Check() = %v, want the unreadable entry named", err)
	}
}

// A claim after the run left the list fails as not listed, and never makes
// the claim directory again.
func TestClaimAfterRemovalIsNotListed(t *testing.T) {
	list := OpenList(t.TempDir())
	listedEntry(t, list, t.TempDir(), "p", "run-1", "h", 1)
	if claimed, err := list.Claim("run-1", ClaimInterrupted); !claimed || err != nil {
		t.Fatalf("first claim = %v, %v", claimed, err)
	}
	if claimed, err := list.Claim("run-1", ClaimInterrupted); claimed || err != nil {
		t.Fatalf("second claim = %v, %v", claimed, err)
	}
	if err := list.Remove("run-1"); err != nil {
		t.Fatal(err)
	}
	if claimed, err := list.Claim("run-1", ClaimInterrupted); claimed || err != ErrNotListed {
		t.Fatalf("claim after removal = %v, %v", claimed, err)
	}
	if _, err := os.Stat(filepath.Join(list.Dir(), "run-1.d")); !os.IsNotExist(err) {
		t.Fatalf("claim made the directory again: %v", err)
	}
}
