package project

import (
	"fmt"
	"sort"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// RunInspection describes the ownership and lifecycle of one unsettled run.
type RunInspection struct {
	State     RunState
	RunID     string
	Lock      state.LockState
	LockRunID string
	Info      model.LockInfo
}

// OpenRuns returns active and interrupted runs in deterministic ID order.
// It also handles the legacy single-run inspection.
func (inspection Inspection) OpenRuns() []RunInspection {
	if inspection.Runs == nil {
		if inspection.RunID == "" || inspection.State == Idle {
			return nil
		}
		return []RunInspection{{
			State: inspection.State, RunID: inspection.RunID,
			Lock: inspection.Lock, LockRunID: inspection.LockRunID, Info: inspection.info,
		}}
	}
	runs := make([]RunInspection, 0, len(inspection.Runs))
	for _, run := range inspection.Runs {
		if run.State != Idle {
			runs = append(runs, run)
		}
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].RunID > runs[j].RunID })
	return runs
}

// Run returns the facts for one lifecycle entry, including legacy ownership.
func (inspection Inspection) Run(runID string) (RunInspection, bool) {
	if inspection.Runs != nil {
		run, ok := inspection.Runs[runID]
		return run, ok
	}
	if inspection.RunID != runID || runID == "" {
		return RunInspection{}, false
	}
	return RunInspection{
		State: inspection.State, RunID: inspection.RunID,
		Lock: inspection.Lock, LockRunID: inspection.LockRunID, Info: inspection.info,
	}, true
}

// RunLocks includes stale ownership evidence, even for an idle legacy project.
func (inspection Inspection) RunLocks() []RunInspection {
	if inspection.Runs == nil {
		if inspection.Lock == state.LockNone {
			return nil
		}
		return []RunInspection{{
			State: inspection.State, RunID: inspection.LockRunID,
			Lock: inspection.Lock, LockRunID: inspection.LockRunID, Info: inspection.info,
		}}
	}
	var locks []RunInspection
	for _, current := range inspection.Runs {
		if current.Lock != state.LockNone {
			locks = append(locks, current)
		}
	}
	sort.Slice(locks, func(i, j int) bool { return locks[i].RunID > locks[j].RunID })
	return locks
}

func inspectConcurrent(paths state.ProjectPaths, meta model.Meta) (Inspection, error) {
	legacyState, _, err := state.InspectLock(paths.LockFile)
	if err != nil {
		return Inspection{}, err
	}
	if legacyState != state.LockNone {
		return Inspection{}, fmt.Errorf("concurrent project %q still has a legacy run lock", paths.ProjectName)
	}
	inspection := Inspection{Lock: state.LockNone, Runs: make(map[string]RunInspection, len(meta.Runs))}
	for runID, lifecycle := range meta.Runs {
		if lifecycle.Phase != "running" && lifecycle.Phase != "cancelling" && lifecycle.Phase != "finished" {
			return Inspection{}, fmt.Errorf("run %q has unknown phase %q", runID, lifecycle.Phase)
		}
		lockPath, err := state.RunLockPath(paths, runID)
		if err != nil {
			return Inspection{}, err
		}
		lockState, lock, err := state.InspectLock(lockPath)
		if err != nil {
			return Inspection{}, fmt.Errorf("inspect run %q: %w", runID, err)
		}
		if lockState != state.LockNone && lock.RunID != runID {
			return Inspection{}, fmt.Errorf("run %q lock belongs to %q", runID, lock.RunID)
		}
		run := RunInspection{RunID: runID, Lock: lockState, LockRunID: lock.RunID, Info: lock}
		if lockState == state.LockNone {
			run.Info = model.LockInfo{RunID: runID, RunName: lifecycle.RunName, StartedAt: lifecycle.StartedAt}
		}
		switch {
		case lockState == state.LockActive || lockState == state.LockRemote:
			run.State = Running
		case lifecycle.Phase == "running" || lifecycle.Phase == "cancelling":
			run.State = Interrupted
		}
		inspection.Runs[runID] = run
	}
	open := inspection.OpenRuns()
	for _, run := range open {
		if run.State == Running {
			inspection.State = Running
		} else if inspection.State == Idle {
			inspection.State = Interrupted
		}
	}
	if len(open) == 1 {
		run := open[0]
		inspection.RunID, inspection.Lock, inspection.LockRunID = run.RunID, run.Lock, run.LockRunID
	}
	return inspection, nil
}

// EnsureStartable preserves the legacy upgrade boundary, but an already
// migrated project's active or interrupted runs do not prevent a new run.
// The caller holds the project state lock, shared for a read-only preview.
func EnsureStartable(paths state.ProjectPaths) error {
	inspection, err := InspectWithoutCleanup(paths)
	if err != nil {
		return err
	}
	if err := ValidateConsistency(paths, inspection); err != nil {
		return err
	}
	if inspection.Runs == nil {
		return ensureIdleInspection(paths, "run", inspection)
	}
	return nil
}

// MigrateRunState upgrades only an idle legacy project. Callers hold the
// project state lock, preventing an older writer from passing its idle check
// while the format changes. Future starts do not need an idle project.
func MigrateRunState(paths state.ProjectPaths) error {
	if err := EnsureStartable(paths); err != nil {
		return err
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return err
	}
	if meta.Phase == model.ConcurrentProjectPhase {
		return nil
	}
	if _, err := InspectConsistent(paths); err != nil {
		return err
	}
	meta.Phase = model.ConcurrentProjectPhase
	meta.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return state.WriteJSON(paths.MetaFile, meta)
}
