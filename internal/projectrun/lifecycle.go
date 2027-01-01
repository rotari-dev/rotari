package projectrun

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

// Start identifies a run that Begin records.
type Start struct {
	Environment *model.RunEnvironment
	Concurrency *model.RunConcurrency
	Options     Options
	RunID       string
	RunName     string
	// Note, when not empty, is why the run is made; Begin records it as the
	// run's first note.
	Note string
	// ClientStatus records the initiating client's mode and initial state.
	ClientStatus model.RunClientStatus
	// Snapshot, when non-nil, is already built from a saved run. Begin writes
	// it to the new run and leaves queue.json untouched.
	Snapshot *model.Queue
	// Plan is what PlanRun accepted for the run; Begin keeps it in the run
	// directory (AcceptedPlanFileName) for Execute, which runs only a run
	// that has one.
	Plan *PlannedRun
	// CWD is the working directory the run was requested from.
	CWD string
	// ConfigPath is the command config file that the client loaded.
	ConfigPath string
	FileConfig *model.FileConfigSnapshot
	// LaunchOrigin is the process that ran the rotari command starting the
	// run, when a CLI client started it.
	LaunchOrigin *model.LaunchOrigin
	// StartedBy is how the run was started, recorded in its context.
	StartedBy *model.StartedBy
	// Notify is recorded in the run's context.
	Notify string
	// RequestRevision and RequestFingerprint bind a guarded async start to
	// its accepted request so a replay can return the original run.
	RequestRevision    string
	RequestFingerprint string
}

// Begin records a new run and moves the queue into it. The caller must hold
// the project's state lock. Legacy projects must be idle before migration;
// concurrent projects may already have active or interrupted runs.
//
// The run context and the queue's command snapshot are written before the
// run lock and metadata, so a project that looks running always has its
// context.json and commands.json. The queue is emptied last, keeping its
// defaults: a crash before that leaves the jobs queued beside an interrupted
// run instead of losing them. Begin takes the run lock for the current
// process; a caller that hands the run to another process rewrites the lock
// with that process's PID.
func (runner Runner) Begin(paths state.ProjectPaths, start Start) (err error) {
	if (start.RequestRevision == "") != (start.RequestFingerprint == "") {
		return errors.New("a guarded start needs both a request revision and fingerprint")
	}
	if runner.interrupted() {
		return ErrCoordinatorStopped
	}
	queue, consumeQueue, err := queueForStart(paths, start)
	if err != nil {
		return err
	}
	runDir, err := state.SafeJoin(paths.RunsDir, start.RunID)
	if err != nil {
		return err
	}
	for _, name := range []string{
		"context.json", "coordinator_owner.json", "commands.json", "summary.json", state.ResubmitOptionsFileName,
		RunOptionsFileName, EnvironmentFingerprintsFileName, environmentFingerprintKeyFileName, state.SavedEnvironmentFileName,
	} {
		if _, err := os.Lstat(filepath.Join(runDir, name)); err == nil {
			return fmt.Errorf("run %q already exists", start.RunID)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect new run directory: %w", err)
		}
	}
	_, statErr := os.Lstat(runDir)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("inspect new run directory: %w", statErr)
	}
	newDirectory := errors.Is(statErr, os.ErrNotExist)
	if err := project.MigrateRunState(paths); err != nil {
		return err
	}
	previous, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return fmt.Errorf("failed to load metadata: %w", err)
	}
	if _, exists := previous.Runs[start.RunID]; exists {
		return fmt.Errorf("run %q already has a lifecycle record", start.RunID)
	}
	if start.RequestRevision != "" && start.RequestFingerprint != "" {
		if accepted, exists := previous.AcceptedStarts[start.RequestRevision]; exists {
			return fmt.Errorf("start revision %q was already accepted as run %s", start.RequestRevision, accepted.RunID)
		}
	}
	lockPath, err := state.RunLockPath(paths, start.RunID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(lockPath), state.DirectoryMode()); err != nil {
		return fmt.Errorf("create run lock directory: %w", err)
	}
	registered, ownsLock, recorded := false, false, false
	contextWritten, ownershipWritten, commandsWritten, planWritten, resubmitOptionsWritten := false, false, false, false, false
	var recoveryFiles []string
	defer func() {
		if err == nil {
			return
		}
		retain := false
		if recorded {
			if restoreErr := state.WriteJSON(paths.MetaFile, previous); restoreErr != nil {
				err = errors.Join(err, fmt.Errorf("restore metadata after failed start: %w", restoreErr))
				retain = true
			}
		}
		if ownsLock {
			if removeErr := removeLock(lockPath); removeErr != nil {
				err = errors.Join(err, fmt.Errorf("release failed start's lock: %w", removeErr))
				retain = true
			}
		}
		if retain {
			return
		}
		if registered && runner.UnregisterRun != nil {
			if unregisterErr := runner.UnregisterRun(start.RunID); unregisterErr != nil {
				err = errors.Join(err, fmt.Errorf("unregister failed start: %w", unregisterErr))
			}
		}
		if newDirectory {
			if removeErr := os.RemoveAll(runDir); removeErr != nil {
				err = errors.Join(err, fmt.Errorf("remove failed run: %w", removeErr))
			}
			return
		}
		// Do not remove pre-existing diagnostic or optional metadata paths.
		writtenFiles := map[string]bool{
			"context.json": contextWritten, state.RunCoordinatorOwnershipFileName: ownershipWritten, "commands.json": commandsWritten,
			AcceptedPlanFileName: planWritten, state.ResubmitOptionsFileName: resubmitOptionsWritten,
		}
		for _, name := range recoveryFiles {
			writtenFiles[name] = true
		}
		for name, written := range writtenFiles {
			if written {
				if removeErr := os.Remove(filepath.Join(runDir, name)); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
					err = errors.Join(err, fmt.Errorf("remove failed run's %s: %w", name, removeErr))
				}
			}
		}
	}()
	if err := runner.WriteContext(paths, start); err != nil {
		return fmt.Errorf("failed to save run context: %w", err)
	}
	contextWritten = true
	if err := state.WriteJSON(filepath.Join(runDir, "commands.json"), queue); err != nil {
		return fmt.Errorf("failed to save run commands: %w", err)
	}
	commandsWritten = true
	if start.Plan != nil {
		if err := state.WriteJSON(filepath.Join(runDir, AcceptedPlanFileName), newAcceptedPlan(*start.Plan)); err != nil {
			return fmt.Errorf("failed to save the run's accepted plan: %w", err)
		}
		planWritten = true
		if options := start.Plan.Plan.ResubmitOptions; len(options) > 0 {
			if err := runner.Store.SaveResubmitOptions(runDir, options); err != nil {
				return fmt.Errorf("failed to save the run's resubmit options: %w", err)
			}
			resubmitOptionsWritten = true
		}
	}
	options := start.Options
	options.RunID = start.RunID
	if options.EnvMode == "" && start.Environment != nil {
		options.EnvMode = start.Environment.Mode
	}
	var recoveryErr error
	recoveryFiles, recoveryErr = writeRecoveryState(runDir, runner.Store, options)
	if recoveryErr != nil {
		return fmt.Errorf("failed to save run recovery state: %w", recoveryErr)
	}
	if start.Note != "" {
		id, err := state.NewNoteID()
		if err == nil {
			err = state.AppendNoteRecord(runDir, model.NoteRecord{ID: id, At: runner.timestamp(), Text: start.Note})
		}
		if err != nil {
			return fmt.Errorf("failed to save run note: %w", err)
		}
	}
	if start.ClientStatus.Mode != "" {
		if start.ClientStatus.UpdatedAt == "" {
			start.ClientStatus.UpdatedAt = runner.timestampNano()
		}
		if err := state.WriteRunClientStatus(runner.Store, runDir, start.ClientStatus); err != nil {
			runner.errorf("failed to save run client status: %v", err)
		}
	}
	startedAt := runner.timestamp()
	hostname, err := os.Hostname()
	if err != nil {
		return fmt.Errorf("identify coordinator host: %w", err)
	}
	owner := model.RunCoordinatorOwnership{
		Version: model.RunCoordinatorOwnershipVersion, RunID: start.RunID, Generation: runner.Generation,
		Host: hostname, PID: os.Getpid(), PIDNamespace: state.PIDNamespace(),
		ProcessStart: state.ProcessStart(os.Getpid()), UpdatedAt: runner.timestampNano(),
	}
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		return fmt.Errorf("failed to save coordinator ownership: %w", err)
	}
	ownershipWritten = true
	if err := state.AcquireRunLock(lockPath, model.LockInfo{PID: os.Getpid(), RunID: start.RunID, RunName: start.RunName, StartedAt: startedAt, Generation: runner.Generation}); err != nil {
		return fmt.Errorf("run %q cannot acquire ownership: %w", start.RunID, err)
	}
	ownsLock = true
	if runner.RegisterRun != nil {
		if err := runner.RegisterRun(paths, start.RunID); err != nil {
			return fmt.Errorf("failed to register run: %w", err)
		}
		registered = true
	}
	meta := previous
	meta.Runs = maps.Clone(previous.Runs)
	if meta.Runs == nil {
		meta.Runs = make(map[string]model.RunLifecycle)
	}
	meta.Runs[start.RunID] = model.RunLifecycle{
		Phase: "running", RunName: start.RunName, StartedAt: startedAt,
	}
	if start.RequestRevision != "" && start.RequestFingerprint != "" {
		meta.AcceptedStarts = maps.Clone(previous.AcceptedStarts)
		if meta.AcceptedStarts == nil {
			meta.AcceptedStarts = make(map[string]model.AcceptedStart)
		}
		meta.AcceptedStarts[start.RequestRevision] = model.AcceptedStart{
			RunID: start.RunID, RequestFingerprint: start.RequestFingerprint,
		}
	}
	meta.LastRunID = start.RunID
	meta.UpdatedAt = runner.timestamp()
	if err := state.WriteJSON(paths.MetaFile, meta); err != nil {
		return fmt.Errorf("failed to update metadata: %w", err)
	}
	recorded = true
	if !consumeQueue {
		return nil
	}
	queue.Commands = nil
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		return fmt.Errorf("failed to take the queue: %w", err)
	}
	return nil
}

// SetRunClientStatus records a connection transition for the active run. A
// summary or replacement lock means the run has already moved on.
func (runner Runner) SetRunClientStatus(paths state.ProjectPaths, runID string, status model.RunClientStatus) error {
	release, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		return fmt.Errorf("failed to lock run state: %w", err)
	}
	defer release()

	lockPath, err := state.RunLockPath(paths, runID)
	if err != nil {
		return err
	}
	lock, err := state.LoadLock(lockPath)
	if errors.Is(err, os.ErrNotExist) || err == nil && lock.RunID != runID {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to load run lock: %w", err)
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return err
	}
	currentStatus, statusErr := state.LoadRunClientStatus(runner.Store, runDir)
	if statusErr != nil && !errors.Is(statusErr, os.ErrNotExist) {
		runner.errorf("failed to read run client status: %v", statusErr)
	}
	if status.Mode == "" {
		status.Mode = currentStatus.Mode
		if status.Mode == "" {
			status.Mode = model.RunClientModeSync
		}
	}
	if status.Reason == "" {
		status.Reason = currentStatus.Reason
	}
	if _, err := state.LoadRunSummary(filepath.Join(paths.RunsDir, runID, "summary.json")); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to read run summary: %w", err)
	}
	status.UpdatedAt = runner.timestampNano()
	if err := state.WriteRunClientStatus(runner.Store, runDir, status); err != nil {
		return fmt.Errorf("failed to update run client status: %w", err)
	}
	return nil
}

func queueForStart(paths state.ProjectPaths, start Start) (model.Queue, bool, error) {
	if start.Snapshot != nil {
		return *start.Snapshot, false, nil
	}
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		return model.Queue{}, false, fmt.Errorf("failed to load queue: %w", err)
	}
	return queue, true, nil
}

// Run executes a run that Begin recorded and then finishes it. It samples
// load while the jobs run, and writes the run's heartbeat until the run is
// finished. A run whose execution failed after Begin accepted it is still
// finished, with exit code 1 and the failure in its summary (see Execute),
// and Run returns that failure.
func (runner Runner) Run(paths state.ProjectPaths, options Options, observer Observer) (int, error) {
	runner, stopOwnership := runner.watchOwnership(paths, options.RunID)
	defer stopOwnership()
	stopHeartbeat := runner.startHeartbeat(paths, options.RunID, state.HeartbeatInterval)
	defer stopHeartbeat()
	stopSampling := runner.startLoadSampling(paths, options.RunID)
	exitCode, executeErr := runner.Execute(paths, options, observer)
	stopSampling()
	if runner.interrupted() {
		return 1, ErrCoordinatorStopped
	}
	if errors.Is(executeErr, ErrContinuationUnsafe) {
		return 1, executeErr
	}
	if executeErr != nil {
		runner.errorf("run %s failed: %v", options.RunID, executeErr)
		exitCode = 1
		if observer.RunFailed != nil {
			observer.RunFailed(runFailureMessage(executeErr))
		}
	}
	if runner.ExecutionEnded != nil {
		runner.ExecutionEnded(paths, executeErr)
	}
	if err := runner.Finish(paths, options.RunID, exitCode); err != nil {
		return 1, errors.Join(executeErr, err)
	}
	if executeErr != nil {
		return 1, &ExecutionError{RunID: options.RunID, Err: executeErr}
	}
	return exitCode, nil
}

// ExecutionError is Run's error for a run that failed after it was accepted.
// Run has already reported it to Errorf, recorded it in the run's summary,
// and finished the run.
type ExecutionError struct {
	RunID string
	Err   error
}

func (err *ExecutionError) Error() string {
	return fmt.Sprintf("run %s failed: %v", err.RunID, err.Err)
}

func (err *ExecutionError) Unwrap() error { return err.Err }

// Finish records the run's final context, finalizes its lifecycle, and
// releases its ownership. A failed finalization leaves only this run
// interrupted, without changing its siblings or the next queue.
func (runner Runner) Finish(paths state.ProjectPaths, runID string, exitCode int) error {
	if err := runner.requireOwnership(paths, runID); err != nil {
		return err
	}
	err := runner.FinishContext(paths, runID)
	if err == nil {
		err = runner.Finalize(paths, runID, exitCode)
	}
	if errors.Is(err, ErrCoordinatorStopped) {
		return err
	}
	err = errors.Join(err, runner.removeOwnLock(paths, runID))
	if err == nil {
		err = runner.finishCoordinator(paths, runID)
	}
	return err
}

// Finalize marks the run finished with its exit code. It verifies,
// under the state lock, that the run lock still belongs to runID. It leaves
// the queue alone, since Begin already took the run's jobs from it and later
// edits belong to the next run, and it does not remove the run lock.
func (runner Runner) Finalize(paths state.ProjectPaths, runID string, exitCode int) error {
	release, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		return fmt.Errorf("failed to lock queue: %w", err)
	}
	defer release()

	if err := runner.requireOwnership(paths, runID); err != nil {
		return err
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return fmt.Errorf("failed to load metadata: %w", err)
	}
	meta, err = state.FinalizeRun(meta, runID, exitCode, runner.now())
	if err != nil {
		return err
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return err
	}
	// Before the metadata, so a process ended in between leaves no values
	// behind with a finished run.
	if err := state.RemoveSavedEnvironment(runDir); err != nil {
		runner.errorf("run %s: %v", runID, err)
	}
	if err := state.WriteJSON(paths.MetaFile, meta); err != nil {
		return fmt.Errorf("failed to finalize metadata: %w", err)
	}
	clientStatus, statusErr := state.LoadRunClientStatus(runner.Store, runDir)
	if statusErr == nil {
		clientStatus.State = model.RunClientCompleted
		clientStatus.UpdatedAt = runner.timestampNano()
		if err := state.WriteRunClientStatus(runner.Store, runDir, clientStatus); err != nil {
			runner.errorf("failed to finalize run client status: %v", err)
		}
	} else if !errors.Is(statusErr, os.ErrNotExist) {
		runner.errorf("failed to read run client status: %v", statusErr)
	}
	if runner.RunFinished != nil {
		runner.RunFinished(paths, runID, exitCode)
	}
	return nil
}

func removeLock(lockPath string) error {
	if err := os.Remove(lockPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// removeOwnLock removes the run lock unless it belongs to another run.
func (runner Runner) removeOwnLock(paths state.ProjectPaths, runID string) error {
	release, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		return fmt.Errorf("lock state before releasing run ownership: %w", err)
	}
	defer release()
	lockPath, err := state.RunLockPath(paths, runID)
	if err != nil {
		return err
	}
	lock, err := state.LoadLock(lockPath)
	if err == nil {
		if lock.RunID != runID || lock.Generation != runner.Generation || lock.PID != os.Getpid() ||
			(lock.PIDNamespace != "" && lock.PIDNamespace != state.PIDNamespace()) {
			return ErrCoordinatorStopped
		}
		if lock.Host != "" {
			host, err := os.Hostname()
			if err != nil {
				return fmt.Errorf("identify coordinator host before releasing run ownership: %w", err)
			}
			if lock.Host != host {
				return ErrCoordinatorStopped
			}
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read run ownership before releasing it: %w", err)
	}
	if err := removeLock(lockPath); err != nil {
		return err
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return err
	}
	if meta.Phase == model.ConcurrentProjectPhase && meta.RunPhase(runID) == "finished" {
		delete(meta.Runs, runID)
		return state.WriteJSON(paths.MetaFile, meta)
	}
	return nil
}
