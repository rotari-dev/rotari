package model

import (
	"errors"
	"fmt"
	"strings"
)

// RunEnvironment describes the effective job environment, never its values.
type RunEnvironment struct {
	Mode     string `json:"mode"`
	Source   string `json:"source"`
	Declared bool   `json:"declared"`
}

func (env RunEnvironment) Summary(mcp bool) string {
	description := "inherit the launching process's environment"
	if mcp {
		description = "inherit the MCP server's environment, not the connecting shell's"
	}
	if env.Mode == EnvModeNone {
		description = "start with PATH=/usr/local/bin:/usr/bin:/bin and no ordinary inherited variables"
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
