// Package runwatch finds runs that stopped without finishing, such as runs
// whose coordinator was killed, and records them once for the Web inbox and
// a configured notification command. A run whose coordinator is on another
// host is judged by its heartbeat, which only suggests that it stopped.
//
// A coordinator lists itself in its master directory's coordinator list
// (List) while its run is active, and every command checks the list at most
// once per Interval (Checker). Runs that older coordinators started are not
// listed; the per-project passes (Watcher, ReportInterrupted) serve them
// until they end.
package runwatch

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
)

// Interval is how often rotari web and the MCP server check for stopped
// runs, and how long a command skips the coordinator list after a check on
// its host: the heartbeat interval.
const Interval = 30 * time.Second

// UnresponsiveAfter is how long a remote run's heartbeat must stay unchanged,
// by the watcher's own clock, before the run is reported unresponsive.
const UnresponsiveAfter = state.HeartbeatStaleAfter

// Watcher finds runs that stopped without finishing and records them for
// the Web inbox. A local run whose coordinator is dead is interrupted. An
// active run whose coordinator is on another host or in another PID
// namespace, which this host cannot check, is unresponsive once its
// heartbeat has not changed for UnresponsiveAfter. A Watcher remembers the
// heartbeats it saw between calls of Report, so one watcher must be kept for
// the life of the process; it is not safe for concurrent use.
type Watcher struct {
	seen map[runKey]observation
	// Interrupted is called outside the state lock, only by the process
	// that first records run.interrupted. Unresponsive runs never call it.
	Interrupted func(state.ProjectPaths, notification.Event) error
}

type runKey struct {
	baseDir, project, runID string
}

// observation is the heartbeat a watcher last saw change, and when it saw
// it, by its own clock.
type observation struct {
	seq    uint64
	seenAt time.Time
}

// NewWatcher returns a Watcher that has seen no heartbeat yet, so it calls
// no run unresponsive before UnresponsiveAfter has passed.
func NewWatcher() *Watcher {
	return &Watcher{seen: map[runKey]observation{}}
}

// Report records a run.interrupted notification for each run in baseDirs
// that project.Inspect finds interrupted, and a run.unresponsive one for
// each remote run whose heartbeat has stopped, unless the run already has
// one. A project whose state lock is held is looked at again on the next
// call. It returns how many notifications it recorded; a project it cannot
// inspect or record is an error that does not stop the others.
func (watcher *Watcher) Report(log notificationlog.Log, baseDirs []string, now time.Time) (int, error) {
	recorded := 0
	var errs []error
	active := map[runKey]bool{}
	for _, baseDir := range baseDirs {
		projects, err := joblist.Projects(baseDir, "")
		if errors.Is(err, state.ErrBaseDirMissing) {
			// A basedir that is gone has no runs to report, and the Web UI
			// marks it missing; one that has not run yet has none either.
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("list projects in %s: %w", baseDir, err))
			continue
		}
		for _, name := range projects {
			paths, err := state.ResolveProjectPaths(baseDir, name)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			runs, err := inspectRuns(paths)
			if err != nil {
				errs = append(errs, fmt.Errorf("inspect project %s in %s: %w", name, baseDir, err))
			}
			for _, found := range runs {
				var event *notification.Event
				switch {
				case found.interrupted:
					added, reportErr := RecordInterrupted(context.Background(), log, paths, found.run, now, watcher.Interrupted)
					if added {
						recorded++
					}
					if reportErr != nil {
						errs = append(errs, reportErr)
					}
					continue
				case found.remote:
					key := runKey{baseDir, name, found.run.RunID}
					active[key] = true
					if silent, stale := watcher.observe(key, found.beat, now); stale {
						unresponsive := notification.NewUnresponsiveRunEvent(name, found.run, found.beat.Host, found.beat.At, silent, now)
						event = &unresponsive
					}
				}
				if event == nil {
					continue
				}
				added, err := log.AppendOnce(baseDir, *event)
				if err != nil {
					errs = append(errs, fmt.Errorf("record %s run %s: %w", event.RunStatus, event.RunID, err))
					continue
				}
				if added {
					recorded++
				}
			}
		}
	}
	// Forget runs that are no longer active remote runs, so the map does not
	// grow without bound. A run whose project could not be inspected this
	// time is forgotten too, and waits UnresponsiveAfter again.
	for key := range watcher.seen {
		if !active[key] {
			delete(watcher.seen, key)
		}
	}
	return recorded, errors.Join(errs...)
}

// ReportInterrupted is a reader's scoped pass: it neither scans unrelated
// projects nor treats a stale heartbeat as evidence of a dead coordinator.
func ReportInterrupted(log notificationlog.Log, paths state.ProjectPaths, now time.Time, notify func(state.ProjectPaths, notification.Event) error) (int, error) {
	runs, err := inspectRuns(paths)
	errs := []error{err}
	count := 0
	for _, found := range runs {
		if !found.interrupted {
			continue
		}
		added, err := RecordInterrupted(context.Background(), log, paths, found.run, now, notify)
		if added {
			count++
		}
		errs = append(errs, err)
	}
	return count, errors.Join(errs...)
}

// RecordInterrupted shares the once-only claim with a coordinator handling a
// stop signal. Notification delivery is best effort after the durable claim:
// a killed sender is not retried, which would risk running the command twice.
func RecordInterrupted(ctx context.Context, log notificationlog.Log, paths state.ProjectPaths, run model.RunSummary, now time.Time, notify func(state.ProjectPaths, notification.Event) error) (bool, error) {
	event, err := interruptedEvent(paths, run, now)
	if err != nil {
		return false, err
	}
	added, err := log.AppendOnceContext(ctx, paths.BaseDir, event)
	if err != nil {
		return false, fmt.Errorf("record interrupted run %s: %w", run.RunID, err)
	}
	if added && notify != nil {
		return true, notify(paths, event)
	}
	return added, nil
}

// interruptedEvent is run's run.interrupted event with the explanation and
// recovery hint its project records (DUR-13).
func interruptedEvent(paths state.ProjectPaths, run model.RunSummary, now time.Time) (notification.Event, error) {
	details, err := runview.LoadInterruptionNotice(paths, run.RunID)
	if err != nil {
		return notification.Event{}, err
	}
	event := notification.NewInterruptedRunEvent(paths.ProjectName, run, now)
	event.Interruption = details
	runDir, err := state.SafeJoin(paths.RunsDir, run.RunID)
	if err != nil {
		return notification.Event{}, err
	}
	record, err := state.LoadContext(state.NewStore(state.DirectoryMode(), state.FileMode()), runDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return notification.Event{}, fmt.Errorf("read coordinator generation: %w", err)
	}
	if record.Coordinator != nil {
		event.Generation = record.Coordinator.Generation
	}
	if details.Stop != nil {
		event.OccurredAt = details.Stop.At
	}
	return event, nil
}

// StopInterrupted is a stopping coordinator's report of its own run: it
// takes the run's interrupted claim beside its coordinator entry, records
// the event for the Web inbox, delivers it through notify, and takes the run
// off the list. A run that was never listed, as when its registration
// failed, shares the notification log's claim instead. It reports whether
// this process recorded the event.
func StopInterrupted(ctx context.Context, list List, log notificationlog.Log, paths state.ProjectPaths, run model.RunSummary, now time.Time, notify func(state.ProjectPaths, notification.Event) error) (bool, error) {
	event, err := interruptedEvent(paths, run, now)
	if err != nil {
		return false, err
	}
	claimed, err := list.Claim(run.RunID, interruptedClaim(event.Generation))
	if errors.Is(err, ErrNotListed) {
		return RecordInterrupted(ctx, log, paths, run, now, notify)
	}
	if err != nil {
		return false, err
	}
	var errs []error
	if claimed {
		added, err := log.AppendOnceContext(ctx, paths.BaseDir, event)
		if err == nil {
			if added && notify != nil {
				err = errors.Join(err, notify(paths, event))
			}
		}
		errs = append(errs, err)
	}
	errs = append(errs, list.Remove(run.RunID))
	return claimed, errors.Join(errs...)
}

// observe notes beat for key at now, and reports how long the beat has been
// unchanged and whether that reaches UnresponsiveAfter. A beat that changed,
// in either direction, since the last call starts the wait again.
func (watcher *Watcher) observe(key runKey, beat state.Heartbeat, now time.Time) (time.Duration, bool) {
	last, ok := watcher.seen[key]
	if !ok || last.seq != beat.Seq {
		watcher.seen[key] = observation{seq: beat.Seq, seenAt: now}
		return 0, false
	}
	silent := now.Sub(last.seenAt)
	return silent, silent >= UnresponsiveAfter
}

// foundRun is what inspectRuns found about one run.
type foundRun struct {
	run model.RunSummary
	// interrupted is a run whose local coordinator is gone.
	interrupted bool
	// remote is an active run whose coordinator this host cannot check and
	// that writes a heartbeat, beat.
	remote bool
	beat   state.Heartbeat
}

// inspectRuns reports the project's interrupted runs and active remote runs
// with the heartbeat it last wrote, with the run's name and start time when
// its lock or partial summary recorded them. It inspects the project under
// the shared state lock, so a run that is starting or finishing is never
// mistaken for an interrupted one. A project without a directory, such as
// the default project of a basedir that has no state yet or one deleted
// meanwhile, has no run. A remote run without a heartbeat, started by a
// rotari that wrote none, is not reported, since nothing can be told about
// it; one whose heartbeat cannot be read is an error.
func inspectRuns(paths state.ProjectPaths) ([]foundRun, error) {
	release, ok, err := state.TryAcquireStateReadLock(paths.StateLockFile)
	if errors.Is(err, fs.ErrNotExist) {
		if _, statErr := os.Stat(paths.ProjectDir); errors.Is(statErr, fs.ErrNotExist) {
			return nil, nil
		}
	}
	if err != nil || !ok {
		return nil, err
	}
	defer release()
	inspection, err := project.Inspect(paths)
	if err != nil {
		return nil, err
	}
	var runs []foundRun
	var errs []error
	for _, current := range inspection.OpenRuns() {
		runDir, err := state.SafeJoin(paths.RunsDir, current.RunID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		found := foundRun{run: model.RunSummary{
			RunID: current.RunID, RunName: current.Info.RunName, StartedAt: current.Info.StartedAt,
		}}
		if listed(runDir) {
			// The coordinator list's checkers watch it (Checker).
			continue
		}
		switch {
		case current.State == project.Interrupted:
			found.interrupted = true
		case current.State == project.Running && current.Lock == state.LockRemote:
			beat, ok, err := state.NewStore(state.DirectoryMode(), state.FileMode()).LoadHeartbeat(runDir)
			if err != nil {
				errs = append(errs, fmt.Errorf("run %s: %w", current.RunID, err))
				continue
			}
			if !ok {
				continue
			}
			found.remote, found.beat = true, beat
		default:
			continue
		}
		if current.Info.RunID == "" {
			if summary, err := state.LoadRunSummaryHead(filepath.Join(runDir, "summary.json")); err == nil {
				found.run.RunName, found.run.StartedAt = summary.RunName, summary.StartedAt
			}
		}
		runs = append(runs, found)
	}
	return runs, errors.Join(errs...)
}

// listed reports whether the run in runDir has a coordinator that listed
// itself in a coordinator list. Such runs are left to the list's checkers;
// the passes here serve only runs that older coordinators started. A context
// that cannot be read is not listed, as before the list existed.
func listed(runDir string) bool {
	context, err := state.LoadContext(state.NewStore(state.DirectoryMode(), state.FileMode()), runDir)
	return err == nil && context.Coordinator != nil && context.Coordinator.Listed
}
