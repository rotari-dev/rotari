package projectrun

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
)

var ErrCoordinatorStopped = errors.New("coordinator is stopping without cancelling its jobs")
var ErrContinuationUnsafe = errors.New("continuation cannot safely resume this run")

// Runner runs project queues. The zero value is not usable; every field
// except the optional hooks must be set.
type Runner struct {
	// Interrupt stops coordination without cancelling independently running
	// jobs or finalizing the run. Nil leaves coordination uninterrupted.
	Interrupt <-chan struct{}
	// Generation identifies this coordinator's ownership of a run.
	Generation int
	Store      state.Store
	Executors  executor.Registry
	// NewJobID supplies IDs for matrix groups and jobs copied into run snapshots.
	NewJobID func() string
	// Logf receives job submission, completion, and failure lines.
	Logf func(string, ...any)
	// Warnf receives the run's warnings, such as a result it failed to
	// record, without a "WARNING: " prefix; the supervisor journals them in
	// the run's progress. Optional: nil sends them to Logf with the prefix.
	Warnf func(string, ...any)
	// Errorf reports a run that failed to prepare or record its jobs; the run
	// still finishes with a failing exit code. Optional.
	Errorf func(string, ...any)
	// Panicked receives a panic in one of the run's dispatcher goroutines
	// with its stack, before the panic goes on and ends the process; the
	// supervisor logs it with the run's ID. Optional.
	Panicked func(recovered any, stack []byte)

	// Environment names the variables exported to every job.
	Environment run.EnvironmentNames
	// AttemptIDName names the variable that carries a job's attempt ID.
	AttemptIDName string
	// PropagatedVariables are copied from the runner's environment into jobs.
	PropagatedVariables []string

	// ConfigPaths lists the loaded config and notification files for a run;
	// Begin snapshots them into the run directory. Optional.
	ConfigPaths func(paths state.ProjectPaths, configPath string) []string
	// RegisterRun records where runID lives so other commands can find it.
	// Optional.
	RegisterRun func(paths state.ProjectPaths, runID string) error
	// ListsCoordinator says that RegisterRun also lists the run's coordinator
	// for notification checks; WriteContext records it in the run context.
	ListsCoordinator bool
	// UnregisterRun rolls back a successful registration when Begin fails.
	// Optional for runners whose registration has no persistent side effect.
	UnregisterRun func(runID string) error
	// Diagnose attaches failure diagnoses to a result before the summary is
	// written. Optional.
	Diagnose func(runDir string, result model.JobResult) model.JobResult
	// JobFinished is called once for each job's diagnosis-enriched final result.
	// Optional.
	JobFinished func(paths state.ProjectPaths, runID, runName string, job model.JobSpec, result model.JobResult)
	// RunFinished is called after the project is finalized. Optional.
	RunFinished func(paths state.ProjectPaths, runID string, exitCode int)
	// RunContinued records an explicit coordinator handover after takeover.
	RunContinued func(paths state.ProjectPaths, runID string, generation int, assumedStopped bool)
	// ExecutionEnded is called by Run once the jobs have ended, before
	// Finish finalizes the project and removes the run lock, with Execute's
	// error: nil when the run ran its jobs and wrote its summary. Optional.
	ExecutionEnded func(paths state.ProjectPaths, executeErr error)

	// Now returns the current time; nil means time.Now.
	Now func() time.Time
	// Binary is the rotari binary the coordinator runs, recorded in the run context so
	// that a later command can say when it is another one. Optional.
	Binary *model.RunBinary

	ownership *ownershipWatch
}

type ownershipWatch struct {
	lost chan struct{}
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

func (runner Runner) interrupted() bool {
	select {
	case <-runner.Interrupt:
		return true
	default:
		return false
	}
}

func (runner Runner) watchOwnership(paths state.ProjectPaths, runID string) (Runner, func()) {
	watch := &ownershipWatch{lost: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
	runner.ownership = watch
	originalInterrupt := runner.Interrupt
	combinedInterrupt := make(chan struct{})
	bridgeStop, bridgeDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(bridgeDone)
		select {
		case <-originalInterrupt:
			close(combinedInterrupt)
		case <-watch.lost:
			close(combinedInterrupt)
		case <-bridgeStop:
		}
	}()
	runner.Interrupt = combinedInterrupt
	go func() {
		defer close(watch.done)
		check := func() bool {
			if err := runner.runLockOwnershipError(paths, runID); err != nil {
				runner.markSuperseded(runID, err)
				return false
			}
			return true
		}
		if !check() {
			return
		}
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if !check() {
					return
				}
			case <-watch.stop:
				return
			}
		}
	}()
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			close(watch.stop)
			<-watch.done
			close(bridgeStop)
			<-bridgeDone
		})
	}
	return runner, stop
}

func (runner Runner) markSuperseded(runID string, cause error) {
	if runner.ownership == nil {
		return
	}
	runner.ownership.once.Do(func() {
		runner.errorf("run %s coordinator ownership lost: %v", runID, cause)
		close(runner.ownership.lost)
	})
}

func (runner Runner) requireOwnership(paths state.ProjectPaths, runID string) error {
	if runner.interrupted() {
		return ErrCoordinatorStopped
	}
	if err := runner.runLockOwnershipError(paths, runID); err != nil {
		runner.markSuperseded(runID, err)
		return fmt.Errorf("%w: %v", ErrCoordinatorStopped, err)
	}
	return nil
}

func (runner Runner) withOwnership(paths state.ProjectPaths, runID string, write func() error) error {
	release, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		return err
	}
	defer release()
	if err := runner.requireOwnership(paths, runID); err != nil {
		return err
	}
	return write()
}

// runLockOwnershipError fences this coordinator by generation (ADOPT-4): a
// takeover publishes a later generation in the ownership record before it
// rewrites the run lock. The lock's host, PID, and namespace describe the
// owner to readers; they are not compared here, so editing them or a host
// rename cannot stop a live coordinator.
func (runner Runner) runLockOwnershipError(paths state.ProjectPaths, runID string) error {
	lockPath, err := state.RunLockPath(paths, runID)
	if err != nil {
		return err
	}
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		return fmt.Errorf("read run ownership: %w", err)
	}
	if lock.RunID != runID {
		return fmt.Errorf("run lock belongs to %q, not %q", lock.RunID, runID)
	}
	if lock.Generation != runner.Generation {
		return fmt.Errorf("run lock is generation %d, not generation %d", lock.Generation, runner.Generation)
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return err
	}
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		return fmt.Errorf("read coordinator ownership: %w", err)
	}
	if owner.RunID != runID || owner.Generation != runner.Generation {
		return fmt.Errorf("coordinator ownership is generation %d for run %q, not generation %d for run %q", owner.Generation, owner.RunID, runner.Generation, runID)
	}
	if owner.PID != os.Getpid() || owner.ProcessStart != state.ProcessStart(os.Getpid()) {
		return fmt.Errorf("coordinator ownership belongs to process %d (start %q), not process %d (start %q)", owner.PID, owner.ProcessStart, os.Getpid(), state.ProcessStart(os.Getpid()))
	}
	if owner.PIDNamespace != state.PIDNamespace() {
		return fmt.Errorf("coordinator ownership belongs to PID namespace %q, not %q", owner.PIDNamespace, state.PIDNamespace())
	}
	return nil
}

func (runner Runner) now() time.Time {
	if runner.Now != nil {
		return runner.Now()
	}
	return time.Now()
}

func (runner Runner) timestamp() string {
	return runner.now().UTC().Format(time.RFC3339)
}

func (runner Runner) timestampNano() string {
	return runner.now().UTC().Format(time.RFC3339Nano)
}

func (runner Runner) logf(format string, args ...any) {
	if runner.Logf != nil {
		runner.Logf(format, args...)
	}
}

func (runner Runner) warnf(format string, args ...any) {
	if runner.Warnf != nil {
		runner.Warnf(format, args...)
		return
	}
	runner.logf("WARNING: "+format, args...)
}

func (runner Runner) errorf(format string, args ...any) {
	if runner.Errorf != nil {
		runner.Errorf(format, args...)
	}
}
