// Package executorprofile reads executor profiles: [profiles.NAME] config
// tables that name an executor, its options, and optionally the
// requirements rotari probe checks before the command starts, so that add
// and change can give a job all of them by the profile's name. A job records
// the values a profile resolved to, never the profile's name.
package executorprofile

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
)

// Section is the config table that holds the profiles, one [profiles.NAME]
// table each.
const Section = "profiles"

// The keys a profile table may set.
const (
	KeyExecutor       = "executor"
	KeyExecutorOption = "executor-option"
	KeyRequireGPUs    = "require-gpus"
	KeyRequireFree    = "require-free"
)

const maxNameLength = 64

// Profile is an executor and its options under one name, with the
// requirements of add --require-gpus and --require-free it gives a job: nil
// and empty when it sets none.
type Profile struct {
	Name            string
	Executor        string
	ExecutorOptions []string
	RequireGPUs     *int
	RequireFree     []string
}

// Set holds the profiles of an invocation's config files.
type Set struct {
	profiles map[string]Profile
}

// definition is a profile as merged so far, with the files that define it.
type definition struct {
	Profile
	files []string
}

// Load reads the [profiles] tables of layers, lowest scope first, and merges
// them key by key, as config files merge: a higher scope's value of a key
// replaces a lower scope's, and a null value is unspecified. Every key of
// every profile is checked, so a mistake is reported whichever profile is
// used: a profile sets only executor, one of executors; executor-option, a
// string or list of strings that split into words by shell quoting rules;
// require-gpus, a count; and require-free, a DIR=SIZE string or list of
// them (model.ValidateProbeRequirements). Each merged profile must set an
// executor.
func Load(layers []config.Loaded, executors []string) (Set, error) {
	merged := map[string]*definition{}
	for _, layer := range layers {
		raw := layer.Values[Section]
		if raw == nil {
			continue
		}
		file := describe(layer)
		table, ok := raw.(map[string]any)
		if !ok {
			return Set{}, fmt.Errorf("%s in %s must be a table of [%s.NAME] tables", Section, file, Section)
		}
		for _, name := range sortedKeys(table) {
			value := table[name]
			if value == nil {
				continue
			}
			label := fmt.Sprintf("[%s.%s] in %s", Section, name, file)
			if err := ValidateName(name); err != nil {
				return Set{}, fmt.Errorf("%s: %w", label, err)
			}
			keys, ok := value.(map[string]any)
			if !ok {
				return Set{}, fmt.Errorf("%s must be a table that sets %s, %s, %s, or %s", label, KeyExecutor, KeyExecutorOption, KeyRequireGPUs, KeyRequireFree)
			}
			profile := merged[name]
			if profile == nil {
				profile = &definition{Profile: Profile{Name: name}}
				merged[name] = profile
			}
			profile.files = append(profile.files, file)
			for _, key := range sortedKeys(keys) {
				if err := profile.set(key, keys[key], executors); err != nil {
					return Set{}, fmt.Errorf("%s: %w", label, err)
				}
			}
		}
	}
	set := Set{profiles: make(map[string]Profile, len(merged))}
	for _, name := range sortedKeys(merged) {
		profile := merged[name]
		if profile.Executor == "" {
			return Set{}, fmt.Errorf("profile %q sets no %s; set %s = \"EXECUTOR\" in [%s.%s] (defined in %s)", name, KeyExecutor, KeyExecutor, Section, name, strings.Join(profile.files, ", "))
		}
		set.profiles[name] = profile.Profile
	}
	return set, nil
}

func (profile *definition) set(key string, value any, executors []string) error {
	if value == nil {
		return nil
	}
	switch key {
	case KeyExecutor:
		name, ok := value.(string)
		if !ok || !slices.Contains(executors, name) {
			return fmt.Errorf("invalid %s %s: choose from %s", KeyExecutor, valueText(value), strings.Join(executors, ", "))
		}
		profile.Executor = name
	case KeyExecutorOption:
		options, err := optionTexts(value)
		if err != nil {
			return fmt.Errorf("invalid %s %s: %w", KeyExecutorOption, valueText(value), err)
		}
		if _, err := executor.ExpandShellOptions(options); err != nil {
			return err
		}
		profile.ExecutorOptions = options
	case KeyRequireGPUs:
		count, ok := countValue(value)
		if !ok {
			return fmt.Errorf("invalid %s %s: want a whole number from 0 to %d", KeyRequireGPUs, valueText(value), model.MaxRequireCount)
		}
		profile.RequireGPUs = &count
	case KeyRequireFree:
		entries, err := optionTexts(value)
		if err == nil {
			err = model.ValidateProbeRequirements(nil, entries)
		}
		if err != nil {
			return fmt.Errorf("invalid %s %s: %w", KeyRequireFree, valueText(value), err)
		}
		profile.RequireFree = entries
	default:
		return fmt.Errorf("unknown key %q; a profile sets only %s, %s, %s, and %s", key, KeyExecutor, KeyExecutorOption, KeyRequireGPUs, KeyRequireFree)
	}
	return nil
}

// ValidateName checks a profile name: 1 to 64 letters, digits, '_', '-', or
// '.'.
func ValidateName(name string) error {
	if name == "" {
		return errors.New("a profile name cannot be empty")
	}
	if len(name) > maxNameLength {
		return fmt.Errorf("profile name %q is longer than %d characters", name, maxNameLength)
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.') {
			return fmt.Errorf("invalid profile name %q: use letters, digits, '_', '-', and '.'", name)
		}
	}
	return nil
}

// Names returns the defined profiles' names, sorted.
func (set Set) Names() []string {
	return sortedKeys(set.profiles)
}

// Lookup returns the profile name. An unknown name is an error that lists
// the defined profiles, or says where to define one.
func (set Set) Lookup(name string) (Profile, error) {
	if err := ValidateName(name); err != nil {
		return Profile{}, err
	}
	profile, ok := set.profiles[name]
	if !ok {
		if len(set.profiles) == 0 {
			return Profile{}, fmt.Errorf("unknown profile %q: no profiles are defined; define one as a [%s.%s] table that sets %s and %s in a config file (see rotari config)", name, Section, name, KeyExecutor, KeyExecutorOption)
		}
		return Profile{}, fmt.Errorf("unknown profile %q; defined profiles: %s", name, strings.Join(set.Names(), ", "))
	}
	profile.ExecutorOptions = slices.Clone(profile.ExecutorOptions)
	profile.RequireGPUs = model.CloneGPUs(profile.RequireGPUs)
	profile.RequireFree = slices.Clone(profile.RequireFree)
	return profile, nil
}

func describe(layer config.Loaded) string {
	if len(layer.Sources) == 0 {
		return "config"
	}
	source := layer.Sources[0]
	return fmt.Sprintf("%s config %s", source.Scope, source.Path)
}

func optionTexts(value any) ([]string, error) {
	switch value := value.(type) {
	case string:
		return []string{value}, nil
	case []any:
		options := make([]string, 0, len(value))
		for _, item := range value {
			text, ok := item.(string)
			if !ok {
				return nil, errors.New("want a string or a list of strings")
			}
			options = append(options, text)
		}
		return options, nil
	}
	return nil, errors.New("want a string or a list of strings")
}

// countValue reads a count from a config value, which TOML, JSON, and YAML
// decode as an integer or a float; out of 0 to model.MaxRequireCount, or not
// whole, it is not one.
func countValue(value any) (int, bool) {
	var number float64
	switch value := value.(type) {
	case int:
		number = float64(value)
	case int64:
		number = float64(value)
	case float64:
		number = value
	default:
		return 0, false
	}
	if number < 0 || number > model.MaxRequireCount || number != math.Trunc(number) {
		return 0, false
	}
	return int(number), true
}

func valueText(value any) string {
	if text, ok := value.(string); ok {
		return fmt.Sprintf("%q", text)
	}
	return fmt.Sprint(value)
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
