// Package smoke runs a project's selected jobs once as a trial, shortened
// and on a test target, in the sibling project <project>.smoke, and decides
// whether each passed. The trial copies the jobs; the real project's queue,
// definitions, and history are never changed. With ThenRun, the trial's
// supervisor starts the real run once every job passed.
package smoke

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// EnvName is set to 1 in every trial job's environment, so a script can
// tell it is a trial.
const EnvName = "ROTARI_SMOKE"

// ProjectSuffix names a project's trial project: <project>.smoke.
const ProjectSuffix = state.SmokeProjectSuffix

// ConfigSection is the config table that holds the trial's settings.
const ConfigSection = "smoke"

// WrittenIndexDir is the basedir-relative index of the files trial attempts
// wrote, kept apart from the real runs' index so neither warns about the
// other's files.
const WrittenIndexDir = "written/smoke"

// Values of Settings.PerMatrix.
const (
	PerMatrixAll   = "all"
	PerMatrixFirst = "first"
)

// ProjectName returns the trial project of project.
func ProjectName(project string) string {
	return project + ProjectSuffix
}

// Settings are what a trial changes in each job it copies.
type Settings struct {
	// Env holds KEY=VALUE overrides of each job's environment, by key.
	Env []string `json:"env,omitempty"`
	// ExecutorOptions replace a job's executor options when
	// ExecutorOptionsByExecutor has none for its executor.
	ExecutorOptions []string `json:"executor_options,omitempty"`
	// ExecutorOptionsByExecutor replace the executor options of the jobs
	// that use each executor, as slurm_options does for Slurm jobs.
	ExecutorOptionsByExecutor map[string][]string `json:"executor_options_by_executor,omitempty"`
	// Timeout replaces each job's timeout.
	Timeout string `json:"timeout,omitempty"`
	// ExpectWritten are the patterns each job must have written a file
	// matching, in the run's watched directories.
	ExpectWritten []string `json:"expect_written,omitempty"`
	// PerMatrix is PerMatrixFirst to try only the first executed member of
	// each matrix and task of each array; empty means PerMatrixAll.
	PerMatrix string `json:"per_matrix,omitempty"`
}

// Request asks a supervisor for a trial of Project's planned run in its
// trial project.
type Request struct {
	// Project is the real project whose run is tried.
	Project  string   `json:"project"`
	Settings Settings `json:"settings"`
	// ThenRun starts the real run once every trial job passed.
	ThenRun bool `json:"then_run,omitempty"`
}

// Overrides are settings given for one run, such as by command-line flags,
// that take precedence over the config's.
type Overrides struct {
	// Env entries are KEY=VALUE, merged by key over the config's env.
	Env []string
	// ExecutorOptions, when set, replace all of the config's executor
	// options, for every executor.
	ExecutorOptions []string
	Timeout         string
}

// LoadConfig reads the [smoke] section merged from layers, the config files
// lowest scope first. Each file's own section is checked first, so an
// invalid setting is reported with the file it is in.
func LoadConfig(layers []config.Loaded, merged any) (Settings, error) {
	for _, layer := range layers {
		value := layer.Values[ConfigSection]
		if value == nil {
			continue
		}
		if _, err := ParseConfig(value); err != nil {
			if len(layer.Sources) == 0 {
				return Settings{}, err
			}
			return Settings{}, fmt.Errorf("%s config %s: %w", layer.Sources[0].Scope, layer.Sources[0].Path, err)
		}
	}
	return ParseConfig(merged)
}

// ParseConfig reads the [smoke] config table. A nil value is no table.
func ParseConfig(value any) (Settings, error) {
	var settings Settings
	if value == nil {
		return settings, nil
	}
	table, ok := value.(map[string]any)
	if !ok {
		return settings, fmt.Errorf("config %s must be a table", ConfigSection)
	}
	keys := make([]string, 0, len(table))
	for key := range table {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		item := table[key]
		if item == nil {
			continue
		}
		name := ConfigSection + "." + key
		var err error
		switch {
		case key == "env":
			settings.Env, err = parseEnvTable(name, item)
		case key == "executor_options":
			settings.ExecutorOptions, err = config.Strings(name, item)
		case strings.HasSuffix(key, "_options") && slices.Contains(executor.RunSettingNames, strings.TrimSuffix(key, "_options")):
			var options []string
			if options, err = config.Strings(name, item); err == nil {
				if settings.ExecutorOptionsByExecutor == nil {
					settings.ExecutorOptionsByExecutor = make(map[string][]string)
				}
				settings.ExecutorOptionsByExecutor[strings.TrimSuffix(key, "_options")] = options
			}
		case key == "timeout":
			settings.Timeout, err = parseString(name, item)
		case key == "expect_written":
			settings.ExpectWritten, err = config.Strings(name, item)
		case key == "per_matrix":
			settings.PerMatrix, err = parseString(name, item)
		default:
			err = fmt.Errorf("unknown config key %s; %s takes env, executor_options, %s, timeout, expect_written, and per_matrix", name, ConfigSection, executorOptionKeys())
		}
		if err != nil {
			return Settings{}, err
		}
	}
	return settings, nil
}

func executorOptionKeys() string {
	keys := make([]string, 0, len(executor.RunSettingNames))
	for _, name := range executor.RunSettingNames {
		keys = append(keys, name+"_options")
	}
	return strings.Join(keys, ", ")
}

func parseEnvTable(name string, value any) ([]string, error) {
	table, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("config %s must be a table of NAME = VALUE", name)
	}
	keys := make([]string, 0, len(table))
	for key := range table {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	env := make([]string, 0, len(keys))
	for _, key := range keys {
		switch value := table[key].(type) {
		case string:
			env = append(env, key+"="+value)
		case bool, int, int64, float64:
			env = append(env, fmt.Sprint(key, "=", value))
		default:
			return nil, fmt.Errorf("config %s.%s must be a string or a number", name, key)
		}
	}
	return env, nil
}

func parseString(name string, value any) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("config %s must be a string", name)
	}
	return text, nil
}

// Apply returns settings with overrides applied.
func (settings Settings) Apply(overrides Overrides) Settings {
	settings.Env = MergeEnv(settings.Env, overrides.Env)
	if len(overrides.ExecutorOptions) > 0 {
		settings.ExecutorOptions = slices.Clone(overrides.ExecutorOptions)
		settings.ExecutorOptionsByExecutor = nil
	}
	if overrides.Timeout != "" {
		settings.Timeout = overrides.Timeout
	}
	return settings
}

// MergeEnv returns base with each KEY=VALUE of overrides replacing base's
// entry for KEY, or appended when base has none. Base keeps its order.
func MergeEnv(base, overrides []string) []string {
	merged := slices.Clone(base)
	for _, entry := range overrides {
		name, _, _ := strings.Cut(entry, "=")
		index := slices.IndexFunc(merged, func(existing string) bool {
			existingName, _, _ := strings.Cut(existing, "=")
			return existingName == name
		})
		if index >= 0 {
			merged[index] = entry
		} else {
			merged = append(merged, entry)
		}
	}
	return merged
}

// Validate checks settings before a trial starts. watching reports whether
// the run watches directories, which expect_written needs.
func (settings Settings) Validate(watching bool) error {
	for _, entry := range settings.Env {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || !model.ValidEnvironmentName(name) {
			return fmt.Errorf("invalid smoke environment entry %q: want NAME=VALUE", entry)
		}
		if name == EnvName {
			return fmt.Errorf("%s is set to 1 in every smoke run and cannot be overridden", EnvName)
		}
	}
	for name, options := range settings.ExecutorOptionsByExecutor {
		if !slices.Contains(executor.RunSettingNames, name) {
			return fmt.Errorf("smoke executor options for unknown executor %q", name)
		}
		if err := validateOptions(options); err != nil {
			return err
		}
	}
	if err := validateOptions(settings.ExecutorOptions); err != nil {
		return err
	}
	if settings.Timeout != "" {
		if _, err := model.ParseTimeout(settings.Timeout); err != nil {
			return fmt.Errorf("smoke %w", err)
		}
	}
	switch settings.PerMatrix {
	case "", PerMatrixAll, PerMatrixFirst:
	default:
		return fmt.Errorf("invalid smoke per_matrix %q (choose %s or %s)", settings.PerMatrix, PerMatrixAll, PerMatrixFirst)
	}
	if err := written.ValidateExpected(settings.ExpectWritten, watching); err != nil {
		return fmt.Errorf("smoke expect_written: %w", err)
	}
	return nil
}

func validateOptions(options []string) error {
	for _, option := range options {
		if strings.TrimSpace(option) == "" {
			return errors.New("a smoke executor option must not be empty")
		}
	}
	return nil
}
