package projectrun

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

const (
	RunOptionsFileName                = "run_options.json"
	EnvironmentFingerprintsFileName   = "environment.json"
	environmentFingerprintKeyFileName = "environment.key"
	runOptionsVersion                 = 1
	environmentFingerprintsVersion    = 1
	environmentFingerprintKeyLength   = 32
)

type savedRunOptions struct {
	Version          int                     `json:"version"`
	RunID            string                  `json:"run_id"`
	RunName          string                  `json:"run_name,omitempty"`
	LocalConcurrency int                     `json:"local_concurrency,omitempty"`
	BatchMaxActive   int                     `json:"batch_max_active,omitempty"`
	TotalLimit       int                     `json:"total_limit,omitempty"`
	TagLimits        map[string]int          `json:"tag_limits,omitempty"`
	Retry            int                     `json:"retry,omitempty"`
	RetryOn          []string                `json:"retry_on,omitempty"`
	NoRetryOn        []string                `json:"no_retry_on,omitempty"`
	Executor         string                  `json:"executor,omitempty"`
	ExecutorOptions  []string                `json:"executor_options,omitempty"`
	EnvMode          string                  `json:"env_mode"`
	EnvPass          []string                `json:"env_pass,omitempty"`
	EnvSet           []string                `json:"env_set,omitempty"`
	SaveEnv          bool                    `json:"save_env,omitempty"`
	WatchDirs        []string                `json:"watch_dirs,omitempty"`
	ExpectWritten    []string                `json:"expect_written,omitempty"`
	WrittenIndexDir  string                  `json:"written_index_dir,omitempty"`
	Settings         executor.RunSettingsMap `json:"settings,omitempty"`
}

type environmentFingerprints struct {
	Version int               `json:"version"`
	Mode    string            `json:"mode"`
	Digests map[string]string `json:"digests"`
}

func newSavedRunOptions(options Options) savedRunOptions {
	mode := options.EnvMode
	if mode == "" {
		mode = model.EnvModeAll
	}
	settings := make(executor.RunSettingsMap, len(options.Settings))
	for name, value := range options.Settings {
		value.Options = append([]string(nil), value.Options...)
		settings[name] = value
	}
	return savedRunOptions{
		Version: runOptionsVersion, RunID: options.RunID, RunName: options.RunName,
		LocalConcurrency: options.LocalConcurrency, BatchMaxActive: options.BatchMaxActive,
		TotalLimit: options.TotalLimit, TagLimits: cloneIntMap(options.TagLimits), Retry: options.Retry,
		RetryOn: append([]string(nil), options.RetryOn...), NoRetryOn: append([]string(nil), options.NoRetryOn...),
		Executor: options.Executor, ExecutorOptions: append([]string(nil), options.ExecutorOptions...),
		EnvMode: mode, EnvPass: append([]string(nil), options.EnvPass...), EnvSet: append([]string(nil), options.EnvSet...), SaveEnv: options.SaveEnv,
		WatchDirs: append([]string(nil), options.WatchDirs...), ExpectWritten: append([]string(nil), options.ExpectWritten...),
		WrittenIndexDir: options.WrittenIndexDir, Settings: settings,
	}
}

func cloneIntMap(values map[string]int) map[string]int {
	if values == nil {
		return nil
	}
	cloned := make(map[string]int, len(values))
	for name, value := range values {
		cloned[name] = value
	}
	return cloned
}

func (saved savedRunOptions) options() Options {
	settings := make(executor.RunSettingsMap, len(saved.Settings))
	for name, value := range saved.Settings {
		value.Options = append([]string(nil), value.Options...)
		settings[name] = value
	}
	return Options{
		RunID: saved.RunID, RunName: saved.RunName, LocalConcurrency: saved.LocalConcurrency,
		BatchMaxActive: saved.BatchMaxActive, TotalLimit: saved.TotalLimit, TagLimits: cloneIntMap(saved.TagLimits),
		Retry: saved.Retry, RetryOn: append([]string(nil), saved.RetryOn...), NoRetryOn: append([]string(nil), saved.NoRetryOn...),
		Executor: saved.Executor, ExecutorOptions: append([]string(nil), saved.ExecutorOptions...),
		EnvMode: saved.EnvMode, EnvPass: append([]string(nil), saved.EnvPass...), EnvSet: append([]string(nil), saved.EnvSet...), SaveEnv: saved.SaveEnv,
		WatchDirs: append([]string(nil), saved.WatchDirs...), ExpectWritten: append([]string(nil), saved.ExpectWritten...),
		WrittenIndexDir: saved.WrittenIndexDir, Settings: settings,
	}
}

// LoadRunOptions reads the versioned options accepted for runDir.
func LoadRunOptions(runDir string) (Options, error) {
	path := filepath.Join(runDir, RunOptionsFileName)
	var saved savedRunOptions
	if err := state.NewStore(state.DirectoryMode(), state.FileMode()).ReadJSON(path, &saved); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Options{}, fmt.Errorf("the run has no saved options (%s); it was started by an older rotari; use rotari unlock and rotari retry --run-id", RunOptionsFileName)
		}
		return Options{}, fmt.Errorf("read the run's saved options: %w", err)
	}
	if saved.Version != runOptionsVersion {
		return Options{}, fmt.Errorf("the run's saved options have version %d; this rotari reads version %d", saved.Version, runOptionsVersion)
	}
	if saved.RunID == "" || filepath.Base(runDir) != saved.RunID {
		return Options{}, fmt.Errorf("the run's saved options name run %q, not %q", saved.RunID, filepath.Base(runDir))
	}
	return saved.options(), nil
}

// CompareRunEnvironment returns the environment names that differ from the
// inherited values accepted when runDir started. Values are never returned.
func CompareRunEnvironment(runDir string, options Options) ([]string, error) {
	saved, key, err := loadEnvironmentFingerprints(runDir, options)
	if err != nil {
		return nil, err
	}
	return differentNames(saved.Digests, collectEnvironmentFingerprints(saved.Mode, options.EnvPass, key)), nil
}

func loadEnvironmentFingerprints(runDir string, options Options) (environmentFingerprints, []byte, error) {
	var saved environmentFingerprints
	path := filepath.Join(runDir, EnvironmentFingerprintsFileName)
	if err := state.NewStore(state.DirectoryMode(), state.FileMode()).ReadJSON(path, &saved); err != nil {
		return saved, nil, fmt.Errorf("read the run's environment fingerprints: %w", err)
	}
	if saved.Version != environmentFingerprintsVersion {
		return saved, nil, fmt.Errorf("the run's environment fingerprints have version %d; this rotari reads version %d", saved.Version, environmentFingerprintsVersion)
	}
	mode := effectiveEnvironmentMode(options.EnvMode)
	if saved.Mode != mode {
		return saved, nil, fmt.Errorf("the run's saved environment mode %q does not match its options %q", saved.Mode, mode)
	}
	keyPath, err := state.ValidatedStateFile(runDir, environmentFingerprintKeyFileName)
	if err != nil {
		return saved, nil, err
	}
	key, err := os.ReadFile(keyPath)
	if err != nil {
		return saved, nil, fmt.Errorf("read the run's environment fingerprint key: %w", err)
	}
	if len(key) != environmentFingerprintKeyLength {
		return saved, nil, errors.New("the run's environment fingerprint key has an invalid length")
	}
	return saved, key, nil
}

// differentNames returns, sorted, the names whose digests differ or that only
// one of saved and current has.
func differentNames(saved, current map[string]string) []string {
	different := make([]string, 0)
	for name, digest := range saved {
		if current[name] != digest {
			different = append(different, name)
		}
	}
	for name := range current {
		if _, exists := saved[name]; !exists {
			different = append(different, name)
		}
	}
	sort.Strings(different)
	return different
}

func writeRecoveryState(runDir string, store state.Store, options Options) (written []string, err error) {
	saved := newSavedRunOptions(options)
	if saved.RunID == "" || filepath.Base(runDir) != saved.RunID {
		return nil, fmt.Errorf("run options name %q does not match run directory %q", saved.RunID, filepath.Base(runDir))
	}
	if err := store.WriteJSON(filepath.Join(runDir, RunOptionsFileName), saved); err != nil {
		return nil, fmt.Errorf("save run options: %w", err)
	}
	written = append(written, RunOptionsFileName)
	mode := effectiveEnvironmentMode(saved.EnvMode)
	if mode != model.EnvModeAll && mode != model.EnvModeNone {
		return written, fmt.Errorf("invalid environment mode %q", saved.EnvMode)
	}
	key := make([]byte, environmentFingerprintKeyLength)
	if _, err := rand.Read(key); err != nil {
		return written, fmt.Errorf("generate environment fingerprint key: %w", err)
	}
	if err := writePrivateFileAtomic(filepath.Join(runDir, environmentFingerprintKeyFileName), key); err != nil {
		return written, fmt.Errorf("save environment fingerprint key: %w", err)
	}
	written = append(written, environmentFingerprintKeyFileName)
	fingerprints := environmentFingerprints{
		Version: environmentFingerprintsVersion, Mode: mode,
		Digests: collectEnvironmentFingerprints(mode, saved.EnvPass, key),
	}
	if err := store.WriteJSON(filepath.Join(runDir, EnvironmentFingerprintsFileName), fingerprints); err != nil {
		return written, fmt.Errorf("save environment fingerprints: %w", err)
	}
	written = append(written, EnvironmentFingerprintsFileName)
	if saved.SaveEnv {
		if err := writeSavedEnvironment(runDir, mode, saved.EnvPass); err != nil {
			return written, fmt.Errorf("save the run's environment: %w", err)
		}
		written = append(written, state.SavedEnvironmentFileName)
	}
	return written, nil
}

func effectiveEnvironmentMode(mode string) string {
	if mode == "" {
		return model.EnvModeAll
	}
	return mode
}

func collectEnvironmentFingerprints(mode string, passed []string, key []byte) map[string]string {
	return environmentDigests(inheritedEnvironment(mode, passed), key)
}

// inheritedEnvironment returns the variables of this process that a run's
// jobs take from it: in mode ALL every one but the login session's and those of
// a surrounding array task, else the passed ones, nil for one that is not set.
func inheritedEnvironment(mode string, passed []string) map[string]*string {
	values := make(map[string]*string)
	if mode == model.EnvModeAll {
		for _, entry := range os.Environ() {
			name, value, ok := strings.Cut(entry, "=")
			if ok && model.ValidEnvironmentName(name) && !volatileEnvironmentName(name) {
				values[name] = &value
			}
		}
		return values
	}
	for _, name := range passed {
		if !model.ValidEnvironmentName(name) {
			continue
		}
		values[name] = nil
		if value, exists := os.LookupEnv(name); exists {
			values[name] = &value
		}
	}
	return values
}

func environmentDigests(values map[string]*string, key []byte) map[string]string {
	digests := make(map[string]string, len(values))
	for name, value := range values {
		mac := hmac.New(sha256.New, key)
		_, _ = mac.Write([]byte(name))
		_, _ = mac.Write([]byte{0})
		if value == nil {
			_, _ = mac.Write([]byte("missing"))
		} else {
			_, _ = mac.Write([]byte("set\x00" + *value))
		}
		digests[name] = hex.EncodeToString(mac.Sum(nil))
	}
	return digests
}

// volatileEnvironmentName reports a variable that may differ when a run is
// continued: the login session's, or a surrounding array task's.
func volatileEnvironmentName(name string) bool {
	if model.IsArrayTaskVariable(name) || name == "TERM" || name == "SHLVL" || name == "PWD" || name == "OLDPWD" ||
		name == "_" || name == "DISPLAY" {
		return true
	}
	return strings.HasPrefix(name, "SSH_") || strings.HasPrefix(name, "TMUX") ||
		strings.HasPrefix(name, "XDG_SESSION_")
}

func writePrivateFileAtomic(path string, contents []byte) error {
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, ".rotari-private-")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(contents); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}
