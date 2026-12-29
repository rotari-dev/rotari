package projectrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

type TakeoverOptions struct {
	RunID              string
	ExpectedGeneration int
	ExpectedRevision   string
	AssumeStopped      bool
	Executions         []model.RecoveryExecution
	EnvironmentChanged []string
}

// Takeover increments the run's owner generation after rechecking the
// coordinator gate under the project state lock.
func (runner Runner) Takeover(paths state.ProjectPaths, options TakeoverOptions) (Runner, error) {
	runID := options.RunID
	release, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		return runner, fmt.Errorf("lock project state for continuation: %w", err)
	}
	defer release()

	if options.ExpectedRevision != "" {
		revision, err := project.RecoveryRevision(paths, runID)
		if err != nil {
			return runner, fmt.Errorf("recheck continuation preview: %w", err)
		}
		if revision != options.ExpectedRevision {
			return runner, fmt.Errorf("run %s changed since its continuation preview; preview it again", runID)
		}
	}

	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return runner, fmt.Errorf("load project state for continuation: %w", err)
	}
	if phase := meta.RunPhase(runID); phase != "running" && phase != "cancelling" {
		return runner, fmt.Errorf("run %s is %s, not interrupted", runID, phase)
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return runner, err
	}
	if _, err := os.Lstat(filepath.Join(runDir, "summary.json")); err == nil {
		return runner, fmt.Errorf("run %s already has a summary", runID)
	} else if !errors.Is(err, os.ErrNotExist) {
		return runner, fmt.Errorf("inspect run summary: %w", err)
	}
	coordinator, err := project.AssessCoordinator(runner.Store, runDir)
	if err != nil {
		return runner, err
	}
	if coordinator.State == project.CoordinatorLive {
		return runner, fmt.Errorf("run %s coordinator is live: %s", runID, coordinator.Reason)
	}
	if coordinator.State != project.CoordinatorStopped && !options.AssumeStopped {
		return runner, fmt.Errorf("run %s coordinator state is %s: %s; use --assume-stopped only after independently confirming it stopped", runID, coordinator.State, coordinator.Reason)
	}
	if coordinator.Identity == nil {
		return runner, errors.New("run has no recorded coordinator identity")
	}
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		return runner, fmt.Errorf("read coordinator ownership: %w", err)
	}
	if owner.RunID != runID || owner.Generation != options.ExpectedGeneration {
		return runner, fmt.Errorf("run ownership changed: expected generation %d, found generation %d for run %q", options.ExpectedGeneration, owner.Generation, owner.RunID)
	}
	if coordinator.Identity.Generation != options.ExpectedGeneration {
		return runner, fmt.Errorf("run context changed: expected generation %d, found generation %d", options.ExpectedGeneration, coordinator.Identity.Generation)
	}

	lockPath, err := state.RunLockPath(paths, runID)
	if err != nil {
		return runner, err
	}
	var previousLock model.LockInfo
	hadPreviousLock := false
	lock, err := state.LoadLock(lockPath)
	if err == nil {
		previousLock = lock
		hadPreviousLock = true
		if lock.RunID != runID || lock.Generation != options.ExpectedGeneration {
			return runner, fmt.Errorf("run lock changed: expected %s generation %d, found %s generation %d", runID, options.ExpectedGeneration, lock.RunID, lock.Generation)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return runner, fmt.Errorf("read run lock: %w", err)
	}

	generation := options.ExpectedGeneration + 1
	if generation <= options.ExpectedGeneration {
		return runner, errors.New("coordinator generation overflow")
	}
	host, err := os.Hostname()
	if err != nil {
		return runner, fmt.Errorf("identify new coordinator host: %w", err)
	}
	now := runner.timestampNano()
	newCoordinator := &model.RunCoordinator{
		Host: host, PID: os.Getpid(), Generation: generation, PIDNamespace: state.PIDNamespace(),
		ProcessStart: state.ProcessStart(os.Getpid()), RecordedAt: now, Binary: runner.Binary,
		Scheduler: model.DetectSchedulerJob(os.Getenv), Listed: runner.ListsCoordinator && runner.RegisterRun != nil,
	}
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		return runner, fmt.Errorf("read run context: %w", err)
	}
	previousContext := context
	continuedAt := append(continuationTimes(context), now)
	continuedAt = continuedAt[max(0, len(continuedAt)-model.RunRecoveryTimesKept):]
	context.Recovery = &model.RunRecovery{
		At: now, AssumeStopped: options.AssumeStopped,
		CoordinatorState: string(coordinator.State), CoordinatorReason: coordinator.Reason,
		Coordinator: coordinator.Identity, Action: model.RunRecoveryActionContinue,
		Executions:         append([]model.RecoveryExecution(nil), options.Executions...),
		EnvironmentChanged: append([]string(nil), options.EnvironmentChanged...),
		ContinuedAt:        continuedAt,
	}
	context.Coordinator = newCoordinator
	newOwner := model.RunCoordinatorOwnership{
		Version: model.RunCoordinatorOwnershipVersion, RunID: runID, Generation: generation,
		Host: host, PID: os.Getpid(), PIDNamespace: state.PIDNamespace(),
		ProcessStart: state.ProcessStart(os.Getpid()), UpdatedAt: now,
	}
	if err := runner.Store.SaveCoordinatorOwnership(runDir, newOwner); err != nil {
		return runner, fmt.Errorf("publish coordinator generation: %w", err)
	}
	rollback := func(cause error) error {
		var rollbackErrs []error
		contextErr := state.SaveContext(runner.Store, runDir, previousContext)
		if contextErr != nil {
			rollbackErrs = append(rollbackErrs, fmt.Errorf("restore run context: %w", contextErr))
		}
		var lockErr error
		if hadPreviousLock {
			lockErr = state.WriteJSON(lockPath, previousLock)
		} else {
			lockErr = os.Remove(lockPath)
			if errors.Is(lockErr, os.ErrNotExist) {
				lockErr = nil
			}
		}
		if lockErr != nil {
			rollbackErrs = append(rollbackErrs, fmt.Errorf("restore run lock: %w", lockErr))
		}
		if contextErr == nil && lockErr == nil {
			if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
				rollbackErrs = append(rollbackErrs, fmt.Errorf("restore coordinator ownership: %w", err))
			}
		} else {
			rollbackErrs = append(rollbackErrs, errors.New("kept the new coordinator generation to keep the previous coordinator fenced"))
		}
		if len(rollbackErrs) == 0 {
			return cause
		}
		return errors.Join(cause, fmt.Errorf("roll back coordinator takeover: %w", errors.Join(rollbackErrs...)))
	}
	startedAt := meta.Runs[runID].StartedAt
	runName := meta.Runs[runID].RunName
	if lock.RunID == runID && lock.StartedAt != "" {
		startedAt = lock.StartedAt
	}
	if err := state.AcquireRunLock(lockPath, model.LockInfo{
		PID: os.Getpid(), RunID: runID, RunName: runName, StartedAt: startedAt,
		Generation: generation, Host: host, PIDNamespace: state.PIDNamespace(),
	}); err != nil {
		return runner, rollback(fmt.Errorf("acquire run ownership: %w", err))
	}
	if err := state.SaveContext(runner.Store, runDir, context); err != nil {
		return runner, rollback(fmt.Errorf("record coordinator takeover: %w", err))
	}
	if runner.RegisterRun != nil {
		if err := runner.RegisterRun(paths, runID); err != nil {
			return runner, rollback(fmt.Errorf("register continued run: %w", err))
		}
	}
	runner.Generation = generation
	if runner.RunContinued != nil {
		runner.RunContinued(paths, runID, generation, options.AssumeStopped)
	}
	return runner, nil
}
