package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// RunState classifies run ownership from metadata and run locks, not job outcomes.
type RunState int

const (
	// Idle means no run is active or interrupted; the queue may be edited.
	Idle RunState = iota
	// Running means a live coordinator holds the run lock.
	Running
	// Interrupted means metadata still records an active run but no live
	// coordinator holds the lock.
	Interrupted
)

// Inspection is what Inspect found.
type Inspection struct {
	State RunState
	// RunID is the sole active or interrupted run; empty when idle or
	// ambiguous. OpenRuns enumerates all candidates.
	RunID     string
	Lock      state.LockState
	LockRunID string
	// Runs is non-nil for the concurrent format, including an idle project.
	Runs map[string]RunInspection
	info model.LockInfo
}

// Inspect classifies a project from its lock and metadata, and removes a
// stale local lock as removeStaleLock does. The inspection describes the lock
// as found.
func Inspect(paths state.ProjectPaths) (Inspection, error) {
	inspection, err := inspect(paths)
	if err == nil && inspection.hasStaleLock() {
		removeStaleLock(paths)
	}
	return inspection, err
}

// InspectWithoutCleanup classifies a project as Inspect does but changes
// nothing: a stale local lock is reported (Lock is LockStale), not removed.
// It is for readers that collect evidence, such as bug-report, where the
// stale lock is itself evidence.
func InspectWithoutCleanup(paths state.ProjectPaths) (Inspection, error) {
	return inspect(paths)
}

// afterInspectReadsMeta runs between an inspection's metadata read and its
// lock reads; tests use it to change the project in that window.
var afterInspectReadsMeta = func() {}

// inspectAttempts bounds how often inspect rereads a project whose
// metadata keeps changing while it reads the locks.
const inspectAttempts = 10

// inspect reads the metadata before the locks, so a run that ends between the
// two reads, which a coordinator does by recording the run as finished and
// then releasing its lock, looks interrupted: still running in the metadata,
// with no lock. An interrupted run is therefore reported only when the
// metadata, read again after the locks, has not changed. A run starts by
// taking its lock before recording itself, so a running run is never missed.
func inspect(paths state.ProjectPaths) (Inspection, error) {
	for attempt := 1; ; attempt++ {
		meta, err := state.LoadMeta(paths.MetaFile)
		if err != nil {
			return Inspection{}, err
		}
		afterInspectReadsMeta()
		inspection, err := inspectMeta(paths, meta)
		if err != nil || !inspection.hasInterruptedRun() {
			return inspection, err
		}
		again, err := state.LoadMeta(paths.MetaFile)
		if err != nil {
			return Inspection{}, err
		}
		if reflect.DeepEqual(meta, again) {
			return inspection, nil
		}
		if attempt == inspectAttempts {
			return Inspection{}, fmt.Errorf("project %q metadata changed during each of %d reads of its run locks", paths.ProjectName, inspectAttempts)
		}
	}
}

func (inspection Inspection) hasInterruptedRun() bool {
	if inspection.State == Interrupted {
		return true
	}
	for _, run := range inspection.Runs {
		if run.State == Interrupted {
			return true
		}
	}
	return false
}

func inspectMeta(paths state.ProjectPaths, meta model.Meta) (Inspection, error) {
	if meta.Phase == model.ConcurrentProjectPhase {
		return inspectConcurrent(paths, meta)
	}
	if len(meta.Runs) != 0 {
		return Inspection{}, errors.New("project metadata mixes legacy phase and concurrent run state")
	}
	lockState, lock, err := state.InspectLock(paths.LockFile)
	if err != nil {
		return Inspection{}, err
	}
	if lockState == state.LockActive || lockState == state.LockRemote {
		return Inspection{State: Running, RunID: lock.RunID, Lock: lockState, LockRunID: lock.RunID, info: lock}, nil
	}
	switch meta.Phase {
	case "collecting", "running", "cancelling", "finished":
	default:
		return Inspection{}, fmt.Errorf("unknown project phase %q", meta.Phase)
	}
	if (meta.Phase == "running" || meta.Phase == "cancelling") && meta.LastRunID != "" {
		return Inspection{State: Interrupted, RunID: meta.LastRunID, Lock: lockState, LockRunID: lock.RunID, info: lock}, nil
	}
	return Inspection{State: Idle, Lock: lockState, LockRunID: lock.RunID, info: lock}, nil
}

// InspectRunLock classifies the project's run lock as found, and removes a
// stale local lock as removeStaleLock does.
func InspectRunLock(paths state.ProjectPaths) (state.LockState, model.LockInfo, error) {
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return state.LockNone, model.LockInfo{}, err
	}
	if meta.Phase == model.ConcurrentProjectPhase {
		inspection, err := Inspect(paths)
		if err != nil {
			return state.LockNone, model.LockInfo{}, err
		}
		runs := inspection.OpenRuns()
		switch len(runs) {
		case 0:
			return state.LockNone, model.LockInfo{}, nil
		case 1:
			return runs[0].Lock, runs[0].Info, nil
		default:
			return state.LockNone, model.LockInfo{}, fmt.Errorf("project %q has multiple active or interrupted runs; specify a run ID", paths.ProjectName)
		}
	}
	lockState, lock, err := state.InspectLock(paths.LockFile)
	if err == nil && lockState == state.LockStale {
		removeStaleLock(paths)
	}
	return lockState, lock, err
}

// InspectRunLockFor reads only runID's ownership, with legacy lock fallback.
// A legacy lock belonging to another run is not this run's lock.
func InspectRunLockFor(paths state.ProjectPaths, runID string) (state.LockState, model.LockInfo, error) {
	lockPath, err := state.RunLockPath(paths, runID)
	if err != nil {
		return state.LockNone, model.LockInfo{}, err
	}
	lockState, lock, err := state.InspectLock(lockPath)
	if err != nil {
		return state.LockNone, model.LockInfo{}, err
	}
	if lockState != state.LockNone && lock.RunID != runID {
		if lockPath == paths.LockFile {
			return state.LockNone, model.LockInfo{}, nil
		}
		return state.LockNone, model.LockInfo{}, fmt.Errorf("run %q lock belongs to %q", runID, lock.RunID)
	}
	if lockState == state.LockStale {
		removeStaleLock(paths)
	}
	return lockState, lock, nil
}

// RunActive reports whether runID holds the project's run lock. A stale local
// lock is removed as removeStaleLock does.
func RunActive(paths state.ProjectPaths, runID string) bool {
	inspection, err := Inspect(paths)
	if err != nil {
		return false
	}
	run, ok := inspection.Run(runID)
	return ok && run.State == Running
}

// removeStaleLock removes the project's stale local run lock when the project
// passes ValidateConsistency. It holds the state lock shared meanwhile, so it
// cannot remove a lock that a starting run has just written; while the state
// lock is held exclusively, by another process or by the caller, the lock is
// left for a later inspection. A failure leaves the lock in place.
func removeStaleLock(paths state.ProjectPaths) {
	release, ok, err := state.TryAcquireStateReadLock(paths.StateLockFile)
	if err != nil || !ok {
		return
	}
	defer release()
	inspection, err := inspect(paths)
	if err != nil || !inspection.hasStaleLock() || ValidateConsistency(paths, inspection) != nil {
		return
	}
	_ = removeStaleLocks(paths, inspection)
}

func (inspection Inspection) hasStaleLock() bool {
	if inspection.Runs == nil {
		return inspection.Lock == state.LockStale
	}
	for _, run := range inspection.Runs {
		if run.Lock == state.LockStale {
			return true
		}
	}
	return false
}

func removeStaleLocks(paths state.ProjectPaths, inspection Inspection) error {
	if inspection.Runs == nil {
		return removeLockFile(paths)
	}
	for _, run := range inspection.Runs {
		if run.Lock != state.LockStale {
			continue
		}
		lockPath, err := state.RunLockPath(paths, run.RunID)
		if err != nil {
			return err
		}
		if err := removeRunLockFile(paths, lockPath); err != nil {
			return err
		}
	}
	return nil
}

// removeLockFile removes the stale run lock and records the removal in the
// lock's run directory.
func removeLockFile(paths state.ProjectPaths) error {
	return removeRunLockFile(paths, paths.LockFile)
}

func removeRunLockFile(paths state.ProjectPaths, lockPath string) error {
	lock, loadErr := state.LoadLock(lockPath)
	// codeql[go/path-injection]: lockPath is rooted in the resolved project directory.
	if err := os.Remove(lockPath); err != nil { // NOSONAR: lockPath is rooted in the resolved project directory.
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if loadErr == nil {
		recordStaleLockRemoval(paths, lock)
	}
	return nil
}

func recordStaleLockRemoval(paths state.ProjectPaths, lock model.LockInfo) {
	runDir, err := state.SafeJoin(paths.RunsDir, lock.RunID)
	if err != nil {
		return
	}
	host, _ := os.Hostname()
	record := model.StaleLockRemoval{
		RemovedAt:          time.Now().UTC().Format(time.RFC3339Nano),
		Lock:               lock,
		ReaderPID:          os.Getpid(),
		ReaderHost:         host,
		ReaderPIDNamespace: state.PIDNamespace(),
	}
	if len(os.Args) > 1 {
		record.ReaderCommand = os.Args[1]
	}
	_ = state.WriteJSON(filepath.Join(runDir, state.StaleLockRemovalFileName), record)
}

// InspectConsistent inspects a project and rejects lock, metadata, and run
// directory combinations that disagree. The caller holds the state lock; a
// stale lock is removed only after the check passes.
func InspectConsistent(paths state.ProjectPaths) (Inspection, error) {
	inspection, err := inspect(paths)
	if err != nil {
		return Inspection{}, err
	}
	if err := ValidateConsistency(paths, inspection); err != nil {
		return Inspection{}, err
	}
	if inspection.hasStaleLock() {
		if err := removeStaleLocks(paths, inspection); err != nil {
			return Inspection{}, err
		}
	}
	return inspection, nil
}

// ValidateConsistency checks that the run lock, metadata, and run directory
// describe the same run.
func ValidateConsistency(paths state.ProjectPaths, inspection Inspection) error {
	if inspection.Runs != nil {
		meta, err := state.LoadMeta(paths.MetaFile)
		if err != nil {
			return fmt.Errorf("load metadata: %w", err)
		}
		if meta.Phase != model.ConcurrentProjectPhase || len(meta.Runs) != len(inspection.Runs) {
			return errors.New("run inspection and project lifecycle metadata disagree")
		}
		for runID := range meta.Runs {
			run, ok := inspection.Runs[runID]
			if !ok || run.RunID != runID || run.Lock != state.LockNone && run.LockRunID != runID {
				return fmt.Errorf("run %q inspection and lifecycle metadata disagree", runID)
			}
			if _, err := state.ValidateRunDirectory(paths.RunsDir, run.RunID, run.State == Interrupted); err != nil {
				return err
			}
		}
		return nil
	}
	if inspection.Lock != state.LockNone && !state.IsValidPathElement(inspection.LockRunID) {
		return fmt.Errorf("invalid run ID %q in run lock", inspection.LockRunID)
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return fmt.Errorf("load metadata: %w", err)
	}
	if inspection.State == Idle {
		if meta.Phase == "running" || meta.Phase == "cancelling" {
			return fmt.Errorf("metadata phase is %q but last_run_id is empty", meta.Phase)
		}
		return nil
	}
	if !state.IsValidPathElement(inspection.RunID) {
		return fmt.Errorf("invalid run ID %q", inspection.RunID)
	}
	if meta.LastRunID != inspection.RunID {
		return fmt.Errorf("run lock/state identifies %q but metadata identifies %q", inspection.RunID, meta.LastRunID)
	}
	if meta.Phase != "running" && meta.Phase != "cancelling" && !(inspection.State == Running && meta.Phase == "finished") {
		return fmt.Errorf("run %q is active or interrupted but metadata phase is %q", inspection.RunID, meta.Phase)
	}
	if inspection.Lock == state.LockStale && inspection.LockRunID != "" && inspection.LockRunID != inspection.RunID {
		return fmt.Errorf("run lock identifies %q but metadata identifies %q", inspection.LockRunID, inspection.RunID)
	}
	if _, err := state.ValidateRunDirectory(paths.RunsDir, inspection.RunID, inspection.State == Interrupted); err != nil {
		return err
	}
	return nil
}

// RunningError rejects an operation because the project's run is active.
type RunningError struct {
	Project, Operation string
}

func (err *RunningError) Error() string {
	return fmt.Sprintf("project %q is running; %s is not allowed (queue edits for the next run are)", err.Project, err.Operation)
}

// EnsureIdle rejects operation unless the project is idle. The error for an
// interrupted run tells the user how to inspect and recover it.
func EnsureIdle(paths state.ProjectPaths, operation string) error {
	inspection, err := InspectConsistent(paths)
	if err != nil {
		return fmt.Errorf("failed to check project state: %w", err)
	}
	return ensureIdleInspection(paths, operation, inspection)
}

func ensureIdleInspection(paths state.ProjectPaths, operation string, inspection Inspection) error {
	runID := inspection.RunID
	if runID == "" && len(inspection.OpenRuns()) > 1 {
		return fmt.Errorf("project %q has multiple active or interrupted runs; %s is not allowed", paths.ProjectName, operation)
	}
	switch inspection.State {
	case Running:
		return &RunningError{Project: paths.ProjectName, Operation: operation}
	case Interrupted:
		detail, stillRunning := InterruptedRunDetail(paths, runID)
		target := commandLocation(paths) + " --run-id " + executor.ShellQuote(runID)
		message := fmt.Sprintf("project %q has interrupted run %q%s; %s is not allowed.\nInspect it:\n  rotari show %s\n",
			paths.ProjectName, runID, detail, operation, target)
		message += RecoveryHint(target, stillRunning) + "\n"
		message += "Then rerun its failed and unfinished jobs:\n  " + RerunCommand(paths, runID)
		return errors.New(message)
	default:
		return nil
	}
}

// EnsureRunSettled refuses the project's active or interrupted run: runID, or
// any when runID is empty. Its results are not final and its jobs may still
// run, so operation, such as copy or export, would act on results that may
// yet change.
func EnsureRunSettled(paths state.ProjectPaths, runID, operation string) error {
	inspection, err := Inspect(paths)
	if err != nil {
		return fmt.Errorf("failed to check project state: %w", err)
	}
	if runID != "" {
		run, ok := inspection.Run(runID)
		if !ok {
			return nil
		}
		inspection.State, inspection.RunID = run.State, run.RunID
	} else if len(inspection.OpenRuns()) > 1 {
		return fmt.Errorf("project %q has multiple active or interrupted runs; specify a run ID for %s", paths.ProjectName, operation)
	}
	switch inspection.State {
	case Running:
		return fmt.Errorf("run %s of project %s is still running; wait for it with 'rotari wait %s --run-id %s', then %s", inspection.RunID, paths.ProjectName, commandLocation(paths), executor.ShellQuote(inspection.RunID), operation)
	case Interrupted:
		target := commandLocation(paths) + " --run-id " + executor.ShellQuote(inspection.RunID)
		return fmt.Errorf("run %s of project %s was interrupted; cannot %s yet.\n%s",
			inspection.RunID, paths.ProjectName, operation, RecoveryHint(target, false))
	default:
		return nil
	}
}

// NoSettledRunError explains why a command that falls back to the project's
// newest settled run found none: its newest run is still active or was
// interrupted, which EnsureRunSettled describes with the command that waits
// for or recovers it, or the project has no runs at all.
func NoSettledRunError(paths state.ProjectPaths, operation string) error {
	runID, err := state.NewestRunID(paths)
	if err != nil {
		return err
	}
	if runID != "" {
		if err := EnsureRunSettled(paths, runID, operation); err != nil {
			return err
		}
	}
	return fmt.Errorf("project %q has no previous run", paths.ProjectName)
}

// RerunCommand returns the command that reruns an interrupted run's failed
// and unfinished jobs once it is recovered. The run took its jobs from the
// queue when it started, so recovery does not bring them back into the queue.
func RerunCommand(paths state.ProjectPaths, runID string) string {
	return fmt.Sprintf("rotari retry %s --run-id %s", commandLocation(paths), executor.ShellQuote(runID))
}

// commandLocation renders the options that make a printed command target
// paths' project. It names --basedir unless a CLI process has installed its
// own rendering with SetCommandLocation, which can tell whether the state
// directory is the one a command started there would use.
var commandLocation = ExplicitCommandLocation

// ExplicitCommandLocation names both --basedir and --project-name, for
// readers whose environment rotari cannot know, such as the Web UI or MCP.
func ExplicitCommandLocation(paths state.ProjectPaths) string {
	return "--basedir " + executor.ShellQuote(paths.BaseDir) + " --project-name " + executor.ShellQuote(paths.ProjectName)
}

// SetCommandLocation installs how a CLI process renders the location part
// of the commands this package prints (CLI-22).
func SetCommandLocation(render func(state.ProjectPaths) string) {
	commandLocation = render
}

// interruptedRunJobs summarizes what a run's own job directories report
// (command.json/status/status.json), independent of running.lock/meta.json.
type interruptedRunJobs struct {
	Total        int
	StillRunning int
}

// scanInterruptedRunJobs counts jobs whose own status/status.json is missing
// or non-terminal as "still running" -- this also covers a job directory that
// was cut off mid-write by the same crash, since there is no way to tell that
// apart from a job that is genuinely still executing, and treating "unknown"
// as "running" is the safer default here.
func scanInterruptedRunJobs(runDir string) (interruptedRunJobs, error) {
	jobDirs, err := state.LatestAttemptDirs(runDir)
	if err != nil {
		return interruptedRunJobs{}, err
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	var jobs interruptedRunJobs
	for _, jobDir := range jobDirs {
		jobs.Total++
		if _, ok := jobstatus.ReadStatusFile(jobDir); ok {
			continue
		}
		if status, ok := executor.LoadWrapperStatus(store, filepath.Join(jobDir, "status.json")); ok && jobstatus.WrapperTerminal(status) {
			continue
		}
		jobs.StillRunning++
	}
	return jobs, nil
}

// UnconfirmedStopWarning precedes a recovery command for an interrupted run
// whose jobs InterruptedRunDetail reports as possibly still running.
const UnconfirmedStopWarning = "Do not unlock until you have independently confirmed those jobs have actually stopped."

// AssumeStoppedHint stays separate from the copyable unlock command.
const AssumeStoppedHint = "If termination is unknown, use 'unlock --assume-stopped' with the same target only after you independently confirm the coordinator and all job attempts have stopped. It cannot override live work."

// ContinueHint offers continuing an interrupted run under a new coordinator,
// which keeps its running jobs, before any unlock commands. target is the
// command location followed by --run-id.
func ContinueHint(target string) string {
	command := "rotari continue " + target
	return "Preview a new coordinator taking over the same run:\n  " + command + " --dry-run\nIf allowed, continue it:\n  " + command
}

// RecoveryHint keeps the stop warning with unlock, not with continuation.
func RecoveryHint(target string, jobsMayBeRunning bool) string {
	release := "Or, after checking the remaining jobs, release the run:"
	if jobsMayBeRunning {
		release = "Or release the run. " + UnconfirmedStopWarning
	}
	return ContinueHint(target) + "\n" + release + "\n  rotari unlock " + target + "\n" + AssumeStoppedHint
}

// InterruptedRunDetail renders the job-count and phase/timestamp clause shared
// by EnsureIdle and reset's interrupted-run messages. The returned string is
// empty when the run has no recorded job directories yet. stillRunning
// reports whether any job appears non-terminal, so callers can add a stronger
// warning before offering to recover.
func InterruptedRunDetail(paths state.ProjectPaths, runID string) (detail string, stillRunning bool) {
	jobs, err := scanInterruptedRunJobs(filepath.Join(paths.RunsDir, runID))
	if err != nil || jobs.Total == 0 {
		return "", false
	}
	var jobsClause string
	if jobs.StillRunning > 0 {
		jobsClause = fmt.Sprintf("%d of %d job(s) appear to still be running", jobs.StillRunning, jobs.Total)
	} else {
		jobsClause = fmt.Sprintf("all %d job(s) report having finished", jobs.Total)
	}
	meta, metaErr := state.LoadMeta(paths.MetaFile)
	if metaErr != nil || meta.UpdatedAt == "" {
		return ": " + jobsClause, jobs.StillRunning > 0
	}
	var phaseClause string
	if meta.RunPhase(runID) == "cancelling" {
		phaseClause = fmt.Sprintf("a cancellation had already been requested for this run, but had not finished, as of its last recorded update at %s", meta.UpdatedAt)
	} else {
		phaseClause = fmt.Sprintf("this run was still executing, with no cancellation requested, as of its last recorded update at %s", meta.UpdatedAt)
	}
	return fmt.Sprintf(": %s (%s)", jobsClause, phaseClause), jobs.StillRunning > 0
}
