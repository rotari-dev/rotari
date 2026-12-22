package model

import (
	"errors"
	"fmt"
	"strings"
)

// RunEnvironment describes the effective job environment, never its values.
type RunEnvironment struct {
	Mode       string   `json:"mode"`
	Source     string   `json:"source"`
	Declared   bool     `json:"declared"`
	ConfigPath string   `json:"config_path,omitempty"`
	Pass       []string `json:"pass,omitempty"`
	Set        []string `json:"set,omitempty"`
	Missing    []string `json:"missing,omitempty"`
}

func (env RunEnvironment) WithoutPath() RunEnvironment {
	env.ConfigPath = ""
	return env
}

// DefaultEnvironmentWarning is the warning of a run from MCP in a project
// that declares no [environment]. An MCP server gives it once per session
// for each project (MCP-20).
const DefaultEnvironmentWarning = `MCP defaults to NONE: jobs receive PATH=/usr/local/bin:/usr/bin:/bin, job variables and rotari metadata, but no inherited HOME. Declare [environment] with mode = "ALL" to inherit the server environment or mode = "NONE" to select variables with pass and set.`

func (env RunEnvironment) Warnings() []string {
	if env.Source == "default" && env.Mode == EnvModeNone {
		return []string{DefaultEnvironmentWarning}
	}
	if env.Mode == EnvModeAll && len(env.Pass) > 0 {
		return []string{"environment.pass is unnecessary in ALL mode"}
	}
	if len(env.Missing) > 0 {
		return []string{"environment.pass: not set in the launching process: " + strings.Join(env.Missing, ", ")}
	}
	return nil
}

func (env RunEnvironment) Summary(mcp bool) string {
	description := "inherit the launching process's environment"
	if mcp {
		description = "inherit the MCP server's environment, not the connecting shell's"
	}
	if env.Mode == EnvModeNone {
		description = "start with a standard PATH and inherit only explicitly passed variables"
	}
	if len(env.Pass) > 0 {
		source := "launching process"
		if mcp {
			source = "MCP server"
		}
		description += "; pass from " + source + ": " + strings.Join(env.Pass, ", ")
	}
	if len(env.Set) > 0 {
		description += "; set: " + strings.Join(env.Set, ", ")
	}
	return fmt.Sprintf("Job environment: %s (%s); jobs %s.", env.Mode, env.Source, description)
}

func ValidateEnvironment(environment []string) error {
	for _, entry := range environment {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || !ValidEnvironmentName(name) || strings.ContainsRune(value, '\x00') {
			return errors.New("expected KEY=VALUE")
		}
	}
	return nil
}

func ValidEnvironmentName(name string) bool {
	for index := 0; index < len(name); index++ {
		character := name[index]
		if (character >= 'A' && character <= 'Z') || (character >= 'a' && character <= 'z') || character == '_' {
			continue
		}
		if index > 0 && character >= '0' && character <= '9' {
			continue
		}
		return false
	}
	return name != ""
}
