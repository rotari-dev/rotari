package jobscript

import (
	"path/filepath"
	"regexp"
	"strings"
)

var pythonInterpreter = regexp.MustCompile(`^python[0-9.]*$`)

// CommandScript names the script a command runs: the program, or for an
// interpreter (python, a shell, uv run, env) the script it is given.
// "python -m MODULE" gives "-m MODULE"; "sh -c SCRIPT" gives the first
// command of SCRIPT. Paths are compared cleaned but as written.
func CommandScript(command []string) string {
	for len(command) > 0 {
		program := filepath.Base(command[0])
		switch {
		case program == "env":
			command = command[1:]
			for len(command) > 0 && (strings.HasPrefix(command[0], "-") || strings.Contains(command[0], "=")) {
				command = command[1:]
			}
			continue
		case program == "uv" && len(command) > 1 && command[1] == "run":
			command = skipOptions(command[2:])
			continue
		case pythonInterpreter.MatchString(program):
			rest := command[1:]
			for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
				if rest[0] == "-m" && len(rest) > 1 {
					return "-m " + rest[1]
				}
				if rest[0] == "-c" {
					return ""
				}
				rest = rest[1:]
			}
			return scriptPath(rest)
		case program == "sh" || program == "bash" || program == "dash" || program == "zsh" || program == "ksh":
			rest := command[1:]
			for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
				if rest[0] == "-c" {
					if len(rest) < 2 {
						return ""
					}
					return shellScriptCommand(strings.Fields(rest[1]))
				}
				rest = rest[1:]
			}
			return scriptPath(rest)
		default:
			return filepath.Clean(command[0])
		}
	}
	return ""
}

func shellScriptCommand(words []string) string {
	for len(words) > 0 && strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "=") {
		words = words[1:]
	}
	if len(words) == 0 {
		return ""
	}
	switch words[0] {
	case "cd", "set", "export", "source", ".", "exec", "eval", "if", "for", "while", "{", "(":
		return ""
	}
	return CommandScript(words)
}

func skipOptions(args []string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		args = args[1:]
	}
	return args
}

func scriptPath(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return filepath.Clean(args[0])
}
