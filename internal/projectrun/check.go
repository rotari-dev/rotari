package projectrun

import (
	"fmt"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// Check is what `rotari check` reports about a project.
type Check struct {
	// State is ready or empty for concurrent projects. Legacy projects can
	// also be running, locked (remote ownership), or interrupted.
	State    string
	Runnable bool
	// RunID is populated only when exactly one active or interrupted run exists.
	RunID           string
	ActiveRuns      []string
	InterruptedRuns []string
	// Queued counts the queued jobs when QueuedKnown is set: the queue of an
	// active or interrupted project may be unreadable.
	Queued      int
	QueuedKnown bool
	Lock        string
	// Revision is the project's revision, for an edit's --if-revision.
	Revision string
	// QueueRevision is RunRevision.QueueOnly, for a run's --if-revision.
	QueueRevision string
	Warnings      []string
}

// Check reports whether the project's queued run can start, without changing
// state. A ready queue must pass ValidateQueue; deep, when set, adds checks
// that need the current host, such as finding the jobs' executables.
func (runner Runner) Check(paths state.ProjectPaths, deep func(model.Queue) error) (Check, error) {
	release, err := state.AcquireStateReadLock(paths.StateLockFile)
	if err != nil {
		return Check{}, fmt.Errorf("lock project state: %w", err)
	}
	defer release()

	inspection, err := project.InspectConsistent(paths)
	if err != nil {
		return Check{}, fmt.Errorf("inspect project state: %w", err)
	}
	revision, err := project.Revision(paths)
	if err != nil {
		return Check{}, err
	}
	runRevision, err := LoadRunRevision(paths)
	if err != nil {
		return Check{}, err
	}
	result := Check{
		Lock: string(inspection.Lock), RunID: inspection.RunID, Revision: revision, QueueRevision: runRevision.QueueOnly(),
		ActiveRuns: []string{}, InterruptedRuns: []string{},
	}
	for _, current := range inspection.OpenRuns() {
		if current.State == project.Running {
			result.ActiveRuns = append(result.ActiveRuns, current.RunID)
		} else {
			result.InterruptedRuns = append(result.InterruptedRuns, current.RunID)
		}
	}
	blocking := inspection.State
	if inspection.Runs != nil {
		blocking = project.Idle
	}
	switch blocking {
	case project.Running:
		if inspection.Lock == state.LockRemote {
			result.State = "locked"
		} else {
			result.State = "running"
		}
		if queue, err := state.LoadQueue(paths.QueueFile); err == nil {
			result.Queued = len(queue.Commands)
			result.QueuedKnown = true
		}
		return result, nil
	case project.Interrupted:
		result.State = "interrupted"
		if queue, err := state.LoadQueue(paths.QueueFile); err == nil {
			result.Queued = len(queue.Commands)
			result.QueuedKnown = true
		}
		return result, nil
	}

	queue, err := runner.LoadQueue(paths, "", nil, nil)
	if err != nil {
		return Check{}, fmt.Errorf("validate queue: %w", err)
	}
	result.Queued = len(queue.Commands)
	result.QueuedKnown = true
	result.Warnings, err = written.QueueDeclaredCollisions(queue, paths.ProjectName, paths.BaseDir, time.Now())
	if err != nil {
		return Check{}, fmt.Errorf("check declared output collisions: %w", err)
	}
	if result.Queued == 0 {
		result.State = "empty"
		return result, nil
	}
	if deep != nil {
		if err := deep(queue); err != nil {
			return Check{}, fmt.Errorf("validate execution environment: %w", err)
		}
	}
	result.State = "ready"
	result.Runnable = true
	return result, nil
}
