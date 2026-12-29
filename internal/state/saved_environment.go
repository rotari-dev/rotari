package state

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// SavedEnvironmentFileName, in a run's directory, holds the values of the
// environment a run --save-env was started in, for continuing it. Only its
// owner can read it, no interface serves it, and it is removed once the run
// can no longer be continued.
const SavedEnvironmentFileName = "saved_environment.json"

// IsSavedEnvironmentFile reports whether path names a run's saved
// environment, whose values are never served.
func IsSavedEnvironmentFile(path string) bool {
	return filepath.Base(path) == SavedEnvironmentFileName
}

// RemoveSavedEnvironment removes a run's saved environment, if it has one.
func RemoveSavedEnvironment(runDir string) error {
	path, err := ValidatedStateFile(runDir, SavedEnvironmentFileName)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the run's saved environment: %w", err)
	}
	return nil
}
