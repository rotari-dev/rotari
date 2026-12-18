package config

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// RunEnvironment resolves the merged declaration before any flag override.
// Keep literal assignments separate from the name-only record. Passed
// values are read by the supervisor, never serialized into the request.
func RunEnvironment(loaded Loaded, layers []Loaded, mcp bool, override *string) (model.RunEnvironment, []string, error) {
	env := model.RunEnvironment{Mode: model.EnvModeAll, Source: "default"}
	if mcp {
		env.Mode = model.EnvModeNone
	}
	var assignments []string
	if value := loaded.Values["environment"]; value != nil {
		table, ok := value.(map[string]any)
		if !ok {
			return env, nil, fmt.Errorf("config environment must be a table with environment.mode")
		}
		mode, ok := table["mode"].(string)
		if !ok || mode != model.EnvModeAll && mode != model.EnvModeNone {
			return env, nil, fmt.Errorf("config environment.mode is required and must be ALL or NONE")
		}
		env.Mode, env.Source, env.Declared = mode, "config", true
		for _, layer := range layers {
			section, _ := layer.Values["environment"].(map[string]any)
			if section["mode"] != nil && len(layer.Sources) > 0 {
				env.ConfigPath = layer.Sources[0].Path
			}
		}
		for _, key := range slices.Sorted(maps.Keys(table)) {
			switch key {
			case "mode":
			case "pass":
				names, err := Strings("environment.pass", table[key])
				if err != nil {
					return env, nil, err
				}
				for _, name := range names {
					if !model.ValidEnvironmentName(name) {
						return env, nil, fmt.Errorf("invalid variable name %q in environment.pass", name)
					}
				}
				env.Pass = names
			case "set":
				values, ok := table[key].(map[string]any)
				if !ok {
					return env, nil, fmt.Errorf("config environment.set must be a table of literal strings")
				}
				for _, name := range slices.Sorted(maps.Keys(values)) {
					if !model.ValidEnvironmentName(name) {
						return env, nil, fmt.Errorf("invalid variable name %q in environment.set", name)
					}
					value, ok := values[name].(string)
					if !ok || strings.ContainsRune(value, 0) {
						return env, nil, fmt.Errorf("config environment.set.%s must be a string without NUL", name)
					}
					env.Set = append(env.Set, name)
					assignments = append(assignments, name+"="+value)
				}
			default:
				return env, nil, fmt.Errorf("unknown config key environment.%s; use mode, pass or set", key)
			}
		}
	}
	if override != nil {
		if *override != model.EnvModeAll && *override != model.EnvModeNone {
			return env, nil, fmt.Errorf("invalid environment mode %q (choose ALL or NONE)", *override)
		}
		env.Mode, env.Source = *override, "flag"
	}
	if env.Mode == model.EnvModeNone {
		for _, name := range env.Pass {
			if _, present := os.LookupEnv(name); !present {
				env.Missing = append(env.Missing, name)
			}
		}
	}
	return env, assignments, nil
}

func Strings(name string, value any) ([]string, error) {
	switch value := value.(type) {
	case []string:
		return slices.Clone(value), nil
	case []any:
		values := make([]string, 0, len(value))
		for _, item := range value {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("config %s must be a list of strings", name)
			}
			values = append(values, text)
		}
		return values, nil
	default:
		return nil, fmt.Errorf("config %s must be a list of strings", name)
	}
}
