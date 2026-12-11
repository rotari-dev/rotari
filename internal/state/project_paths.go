package state

import (
	"fmt"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/model"
)

type ProjectPaths struct {
	BaseDir         string
	BaseDirExplicit bool
	ProjectName     string
	ProjectDir      string
	QueueFile       string
	MetaFile        string
	StateLockFile   string
	LockFile        string
	RunsDir         string
	SupervisorsDir  string
}

func ResolveProjectPaths(cliBaseDir, projectName string) (ProjectPaths, error) {
	if !IsValidPathElement(projectName) {
		return ProjectPaths{}, fmt.Errorf("invalid project name %q", projectName)
	}
	baseDir, explicit, err := ResolveBaseDir(cliBaseDir)
	if err != nil {
		return ProjectPaths{}, err
	}
	projectDir := filepath.Join(baseDir, "projects", projectName)
	return ProjectPaths{
		BaseDir:         baseDir,
		BaseDirExplicit: explicit,
		ProjectName:     projectName,
		ProjectDir:      projectDir,
		QueueFile:       filepath.Join(projectDir, "queue.json"),
		MetaFile:        filepath.Join(projectDir, "meta.json"),
		StateLockFile:   filepath.Join(projectDir, "state.lock"),
		LockFile:        filepath.Join(projectDir, "running.lock"),
		RunsDir:         filepath.Join(projectDir, "runs"),
		SupervisorsDir:  filepath.Join(projectDir, "supervisors"),
	}, nil
}

// SupervisorDir selects a private supervisor lease directory. Empty selects
// the legacy project-wide lease, for discovering already-running old servers.
func SupervisorDir(paths ProjectPaths, instanceID string) (string, error) {
	if instanceID == "" {
		return paths.ProjectDir, nil
	}
	return SafeJoin(paths.SupervisorsDir, instanceID)
}

// RunLockPath selects the ownership file for an exact run. Concurrent locks
// live outside run directories, whose child names belong to arbitrary job IDs.
func RunLockPath(paths ProjectPaths, runID string) (string, error) {
	if !IsValidPathElement(runID) {
		return "", fmt.Errorf("invalid run ID %q", runID)
	}
	meta, err := LoadMeta(paths.MetaFile)
	if err != nil {
		return "", fmt.Errorf("load metadata: %w", err)
	}
	if meta.Phase != model.ConcurrentProjectPhase {
		return paths.LockFile, nil
	}
	return SafeJoin(filepath.Join(paths.ProjectDir, "run-locks"), runID)
}
