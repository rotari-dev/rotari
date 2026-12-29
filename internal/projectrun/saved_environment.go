package projectrun

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

const savedEnvironmentVersion = 1

// SavedEnvironment holds the environment a run --save-env was started in:
// the names CompareRunEnvironment compares, with their values.
type SavedEnvironment struct {
	Version int    `json:"version"`
	Mode    string `json:"mode"`
	// Values are bytes, base64 in the file, since a value need not be UTF-8.
	Values map[string][]byte `json:"values"`
	passed []string
}

// locationEnvironmentName reports a variable that decides which master
// directory this process registers the run in. A process that has begun with
// one keeps it, so its value is compared, saved environment or not, and never
// restored.
func locationEnvironmentName(name string) bool {
	return name == state.MasterDirEnv || name == "XDG_STATE_HOME" || name == "HOME"
}

func writeSavedEnvironment(runDir, mode string, passed []string) error {
	values := make(map[string][]byte)
	for name, value := range inheritedEnvironment(mode, passed) {
		if value != nil {
			values[name] = []byte(*value)
		}
	}
	data, err := json.Marshal(SavedEnvironment{Version: savedEnvironmentVersion, Mode: mode, Values: values})
	if err != nil {
		return err
	}
	return writePrivateFileAtomic(filepath.Join(runDir, state.SavedEnvironmentFileName), append(data, '\n'))
}

// ContinuationEnvironment returns the environment saved with runDir's run,
// nil when none was, and the names that would differ from the run's when it
// is continued from this process: every changed name without a saved
// environment, and with one only those it does not restore.
func ContinuationEnvironment(runDir string, options Options) (*SavedEnvironment, []string, error) {
	different, err := CompareRunEnvironment(runDir, options)
	if err != nil {
		return nil, nil, err
	}
	saved, err := loadSavedEnvironment(runDir, options)
	if err != nil || saved == nil {
		return nil, different, err
	}
	return saved, slices.DeleteFunc(different, func(name string) bool { return !locationEnvironmentName(name) }), nil
}

// loadSavedEnvironment reads runDir's saved environment, nil when there is
// none, and checks it against the run's fingerprints.
func loadSavedEnvironment(runDir string, options Options) (*SavedEnvironment, error) {
	path, err := state.ValidatedStateFile(runDir, state.SavedEnvironmentFileName)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the run's saved environment: %w", err)
	}
	var saved SavedEnvironment
	// The decoder's error can quote the file, so it is not passed on.
	if json.Unmarshal(data, &saved) != nil {
		return nil, fmt.Errorf("the run's saved environment %s is not valid JSON", path)
	}
	if saved.Version != savedEnvironmentVersion {
		return nil, fmt.Errorf("the run's saved environment has version %d; this rotari reads version %d", saved.Version, savedEnvironmentVersion)
	}
	fingerprints, key, err := loadEnvironmentFingerprints(runDir, options)
	if err != nil {
		return nil, err
	}
	saved.passed = options.EnvPass
	inherited := make(map[string]*string, len(saved.Values))
	if saved.Mode != model.EnvModeAll {
		for _, name := range saved.passed {
			if model.ValidEnvironmentName(name) {
				inherited[name] = nil
			}
		}
	}
	for name, value := range saved.Values {
		text := string(value)
		inherited[name] = &text
	}
	if saved.Mode != fingerprints.Mode || len(differentNames(fingerprints.Digests, environmentDigests(inherited, key))) > 0 {
		return nil, fmt.Errorf("the run's saved environment %s does not match the environment the run started in", path)
	}
	return &saved, nil
}

// Environ is this process's environment with the saved one in its place. The
// variables of the login session and of the master directory stay this
// process's own.
func (saved *SavedEnvironment) Environ() []string {
	if saved == nil {
		return nil
	}
	var environ []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !saved.restores(name) {
			environ = append(environ, entry)
		}
	}
	names := make([]string, 0, len(saved.Values))
	for name := range saved.Values {
		if saved.restores(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		environ = append(environ, name+"="+string(saved.Values[name]))
	}
	return environ
}

// Restore makes Environ this process's environment. Only a supervisor, which
// has one run, may call it.
func (saved *SavedEnvironment) Restore() error {
	if saved == nil {
		return nil
	}
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if _, kept := saved.Values[name]; !kept && saved.restores(name) {
			if err := os.Unsetenv(name); err != nil {
				return fmt.Errorf("restore the run's environment: unset %s: %w", name, err)
			}
		}
	}
	for name, value := range saved.Values {
		if saved.restores(name) {
			if err := os.Setenv(name, string(value)); err != nil {
				return fmt.Errorf("restore the run's environment: set %s: %w", name, err)
			}
		}
	}
	return nil
}

func (saved *SavedEnvironment) restores(name string) bool {
	if !model.ValidEnvironmentName(name) || locationEnvironmentName(name) {
		return false
	}
	if saved.Mode == model.EnvModeAll {
		return !volatileEnvironmentName(name)
	}
	return slices.Contains(saved.passed, name)
}
