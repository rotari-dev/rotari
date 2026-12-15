package main

import (
	"errors"
	"fmt"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/runregistry"
	"github.com/rotari-dev/rotari/internal/state"
)

func registerBasedir(baseDir string) error {
	registry, err := basedirregistry.Default()
	if err != nil {
		return err
	}
	return registry.Register(baseDir)
}

// registerRun records where a new run lives in the default run registry.
func registerRun(paths state.ProjectPaths, runID string) error {
	if err := registerBasedir(paths.BaseDir); err != nil {
		return err
	}
	registry, err := runregistry.Default()
	if err != nil {
		return err
	}
	if err := registry.Register(runregistry.Location{BaseDir: paths.BaseDir, ProjectName: paths.ProjectName, RunID: runID}); err != nil {
		return err
	}
	// The run is accepted: list its coordinator, which is this process.
	if err := listCoordinator(paths, runID); err != nil {
		return errors.Join(fmt.Errorf("list the run's coordinator: %w", err), registry.Unregister(runID))
	}
	return nil
}

// unregisterRun removes a deleted run from the default run registry.
func unregisterRun(runID string) error {
	registry, err := runregistry.Default()
	if err != nil {
		return err
	}
	return errors.Join(registry.Unregister(runID), unlistCoordinator(runID))
}

// resolveRunLocation looks runID up in the default run registry.
func resolveRunLocation(runID string) (runregistry.Location, bool, error) {
	registry, err := runregistry.Default()
	if err != nil {
		return runregistry.Location{}, false, err
	}
	return registry.Lookup(runID)
}
