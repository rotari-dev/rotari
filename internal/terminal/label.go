package terminal

import (
	"path/filepath"
	"regexp"
	"strings"
)

// interpreterForm is the name of a program that runs another, which its
// arguments name.
var interpreterForm = regexp.MustCompile(`^(python|pypy|node|nodejs|deno|bun|ruby|perl|php|Rscript|bash|sh|zsh|dash)[0-9.]*$`)

// ProgramLabel is what to call the process with the given ID: its program's
// name, and for an interpreter what it runs, such as "tensorboard" for a
// script installed under that name, "python app.py", or "python -m
// http.server". The rest of the command line, which may hold a secret, is left
// out.
func ProgramLabel(pid int) (string, error) {
	args, err := processArgs(pid)
	if err != nil {
		return "", err
	}
	return programLabel(args), nil
}

func programLabel(args []string) string {
	name := programName(args)
	if !interpreterForm.MatchString(name) {
		return name
	}
	for index := 1; index < len(args); index++ {
		switch arg := args[index]; {
		case arg == "-m" && index+1 < len(args) && strings.HasPrefix(name, "py"):
			return name + " -m " + programName(args[index+1:])
		case strings.HasPrefix(arg, "-"):
			// What follows an option may be its value, so only a script that
			// comes first, or after options that take none, is named.
			if !valuelessOption.MatchString(arg) {
				return name
			}
		default:
			script := programName(args[index:])
			if script == "" || filepath.Ext(script) != "" {
				return strings.TrimSpace(name + " " + script)
			}
			return script
		}
	}
	return name
}

// valuelessOption is an option of an interpreter known to take no value, or
// one that holds it.
var valuelessOption = regexp.MustCompile(`^(-[uBEIOsS]+|--[A-Za-z0-9-]+=.*|--enable-source-maps)$`)
