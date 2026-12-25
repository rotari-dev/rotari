package runwatch

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

// ListedUnresponsiveAfter is how long a listed run's heartbeat must stay
// unchanged, by the checking host's own clock, before the run is reported
// unresponsive: NOT-7's heartbeat age, which allows a minute for clocks.
const ListedUnresponsiveAfter = state.HeartbeatStaleAfter + state.HeartbeatClockMargin

// Checker looks at every coordinator of one master directory's list. A
// coordinator on this host and in this PID namespace is checked by its PID
// and start time; once it is dead, its project is inspected and an
// interrupted run gets run.interrupted. One on another host is judged by its
// heartbeat, which proves nothing: run.unresponsive once it has not changed
// for ListedUnresponsiveAfter, and run.responsive when it moves again. Each
// event is claimed once per occurrence beside the run's entry, recorded for
// the Web inbox, and handed to Deliver.
type Checker struct {
	List List
	Log  notificationlog.Log
	// Host and PIDNamespace identify this process's host.
	Host, PIDNamespace string
	Now                func() time.Time
	// Deliver starts delivery of a claimed and recorded event to the run's
	// notification command without waiting for it. Optional.
	Deliver func(state.ProjectPaths, notification.Event) error
}

// NewChecker returns a Checker of masterDir's list for this host.
func NewChecker(masterDir string, deliver func(state.ProjectPaths, notification.Event) error) (Checker, error) {
	host, err := os.Hostname()
	if err != nil {
		return Checker{}, fmt.Errorf("identify this host: %w", err)
	}
	return Checker{List: OpenList(masterDir), Log: notificationlog.Open(masterDir), Host: host, PIDNamespace: state.PIDNamespace(),
		Now: time.Now, Deliver: deliver}, nil
}

// Check looks at every listed coordinator once. A list or entry that cannot
// be read, and a run that cannot be judged, is an error that does not stop
// the others.
func (checker Checker) Check() error {
	entries, problems, err := checker.List.Entries()
	if err != nil {
		return err
	}
	errs := problems
	for _, entry := range entries {
		if err := checker.checkEntry(entry); err != nil {
			errs = append(errs, fmt.Errorf("run %s of project %s in %s: %w", entry.RunID, entry.Project, entry.BaseDir, err))
		}
	}
	return errors.Join(errs...)
}

func (checker Checker) checkEntry(entry Entry) error {
	paths, err := state.ResolveProjectPaths(entry.BaseDir, entry.Project)
	if err != nil {
		return err
	}
	if entry.Host == checker.Host && entry.PIDNamespace == checker.PIDNamespace {
		if coordinatorAlive(entry) {
			return nil
		}
		return checker.stopped(entry, paths)
	}
	return checker.remote(entry, paths)
}

// coordinatorAlive reports whether entry's process still runs. A process
// whose start time cannot be read is taken to be it.
func coordinatorAlive(entry Entry) bool {
	if entry.PID <= 0 || !state.ProcessAlive(entry.PID) {
		return false
	}
	start := state.ProcessStart(entry.PID)
	return entry.ProcessStart == "" || start == "" || start == entry.ProcessStart
}

// stopped handles a local coordinator that is gone. Its project says what
// became of the run (SAFE-1): an interrupted run is reported once; a run
// that finished or was removed only leaves the list. A busy project is
// looked at again by the next check.
func (checker Checker) stopped(entry Entry, paths state.ProjectPaths) error {
	found, open, busy, err := inspectRun(paths, entry.RunID)
	if err != nil || busy {
		return err
	}
	if !open {
		return checker.List.Remove(entry.RunID)
	}
	if !found.interrupted {
		return nil
	}
	event, err := interruptedEvent(paths, found.run, checker.Now())
	if err != nil {
		return err
	}
	if event.Generation != entry.Generation {
		return nil
	}
	claimed, err := checker.List.Claim(entry.RunID, interruptedClaim(event.Generation))
	if errors.Is(err, ErrNotListed) {
		// Another checker removed the entry, having reported the run or
		// having found this checker's claim before it was confirmed. The
		// notification log tells which.
		return checker.recordInterrupted(paths, event, false)
	}
	if err != nil {
		return err
	}
	var errs []error
	if claimed {
		errs = append(errs, checker.recordInterrupted(paths, event, true))
	}
	errs = append(errs, checker.List.Remove(entry.RunID))
	return errors.Join(errs...)
}

// remote judges a coordinator this host cannot check by its heartbeat.
func (checker Checker) remote(entry Entry, paths state.ProjectPaths) error {
	meta, err := state.LoadMeta(paths.MetaFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	switch meta.RunPhase(entry.RunID) {
	case "running", "cancelling":
	case "":
		// Not yet recorded, or removed: the coordinator's own host decides.
		return nil
	default:
		// Finished, or recovered with unlock; nothing is left to watch.
		return checker.List.Remove(entry.RunID)
	}
	runDir, err := state.SafeJoin(paths.RunsDir, entry.RunID)
	if err != nil {
		return err
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	beat, ok, err := store.LoadHeartbeat(runDir)
	if err != nil || !ok {
		return err
	}
	owner, ownerErr := store.LoadCoordinatorOwnership(runDir)
	if ownerErr != nil && !errors.Is(ownerErr, fs.ErrNotExist) {
		return ownerErr
	}
	generation := 0
	if ownerErr == nil {
		if owner.RunID != entry.RunID {
			return fmt.Errorf("coordinator ownership names run %q, not %q", owner.RunID, entry.RunID)
		}
		generation = owner.Generation
	}
	if beat.Generation != generation {
		return nil
	}
	now := checker.Now()
	count, open, err := checker.List.occurrence(entry.RunID)
	if errors.Is(err, ErrNotListed) {
		return nil
	}
	if err != nil {
		return err
	}
	seen, seenAt, ok, err := checker.List.loadObservation(entry.RunID, checker.Host)
	if err != nil {
		return err
	}
	lifecycle := meta.Runs[entry.RunID]
	run := model.RunSummary{RunID: entry.RunID, RunName: lifecycle.RunName, StartedAt: lifecycle.StartedAt}
	if !ok || seen.Seq != beat.Seq {
		if err := checker.List.saveObservation(entry.RunID, checker.Host, hostObservation{Seq: beat.Seq, SeenAt: now.UTC().Format(time.RFC3339Nano)}); err != nil {
			return err
		}
		if !ok || !open {
			return nil
		}
		claimed, err := checker.List.Claim(entry.RunID, fmt.Sprintf("%s%d", responsiveName, count))
		if err != nil || !claimed {
			return ignoreNotListed(err)
		}
		return checker.record(paths, notification.NewResponsiveRunEvent(paths.ProjectName, run, beat.Host, beat.At, now))
	}
	silent := now.Sub(seenAt)
	if open || silent < ListedUnresponsiveAfter {
		return nil
	}
	claimed, err := checker.List.Claim(entry.RunID, fmt.Sprintf("%s%d", unresponsiveName, count+1))
	if err != nil || !claimed {
		return ignoreNotListed(err)
	}
	host := beat.Host
	if host == "" {
		host = entry.Host
	}
	event := notification.NewUnresponsiveRunEvent(paths.ProjectName, run, host, beat.At, silent, now)
	event.Message = notification.UnresponsiveCheckExplanation(event, entry.PID, entry.Scheduler)
	return checker.record(paths, event)
}

func ignoreNotListed(err error) error {
	if errors.Is(err, ErrNotListed) {
		return nil
	}
	return err
}

// recordInterrupted records event unless the log already has it for its
// generation, and starts its delivery if this call recorded it. The claim
// alone cannot decide this: the entry may be removed between a claim and its
// confirmation, or before the claimant has recorded the event. A claimant
// delivers even when the log cannot be written.
func (checker Checker) recordInterrupted(paths state.ProjectPaths, event notification.Event, claimed bool) error {
	baseDir, err := filepath.Abs(paths.BaseDir)
	if err != nil {
		return err
	}
	var errs []error
	added, err := checker.Log.AppendOnce(baseDir, event)
	if err != nil {
		errs = append(errs, fmt.Errorf("record %s: %w", event.Kind, err))
	}
	if added || (claimed && err != nil) {
		errs = append(errs, checker.deliver(paths, event))
	}
	return errors.Join(errs...)
}

// record keeps a claimed event for the Web inbox and starts its delivery.
func (checker Checker) record(paths state.ProjectPaths, event notification.Event) error {
	baseDir, err := filepath.Abs(paths.BaseDir)
	if err != nil {
		return err
	}
	var errs []error
	if err := checker.Log.Append(baseDir, []notification.Event{event}); err != nil {
		errs = append(errs, fmt.Errorf("record %s: %w", event.Kind, err))
	}
	errs = append(errs, checker.deliver(paths, event))
	return errors.Join(errs...)
}

func (checker Checker) deliver(paths state.ProjectPaths, event notification.Event) error {
	if checker.Deliver == nil {
		return nil
	}
	if err := checker.Deliver(paths, event); err != nil {
		return fmt.Errorf("deliver %s: %w", event.Kind, err)
	}
	return nil
}

// inspectRun classifies runID of paths' project under the shared state
// lock. open is false for a run that is neither active nor interrupted,
// including one whose project is gone; busy is a project whose lock is held,
// to be looked at again later.
func inspectRun(paths state.ProjectPaths, runID string) (found foundRun, open, busy bool, err error) {
	release, ok, err := state.TryAcquireStateReadLock(paths.StateLockFile)
	if errors.Is(err, fs.ErrNotExist) {
		if _, statErr := os.Stat(paths.ProjectDir); errors.Is(statErr, fs.ErrNotExist) {
			return foundRun{}, false, false, nil
		}
	}
	if err != nil {
		return foundRun{}, false, false, err
	}
	if !ok {
		return foundRun{}, false, true, nil
	}
	defer release()
	inspection, err := project.Inspect(paths)
	if err != nil {
		return foundRun{}, false, false, err
	}
	for _, current := range inspection.OpenRuns() {
		if current.RunID != runID {
			continue
		}
		found := foundRun{run: model.RunSummary{RunID: runID, RunName: current.Info.RunName, StartedAt: current.Info.StartedAt}}
		found.interrupted = current.State == project.Interrupted
		if current.Info.RunID == "" {
			if runDir, err := state.SafeJoin(paths.RunsDir, runID); err == nil {
				if summary, err := state.LoadRunSummaryHead(filepath.Join(runDir, "summary.json")); err == nil {
					found.run.RunName, found.run.StartedAt = summary.RunName, summary.StartedAt
				}
			}
		}
		return found, true, false, nil
	}
	return foundRun{}, false, false, nil
}
