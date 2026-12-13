package queueops

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// envDriftWindow bounds how far back add looks in other projects for an
// earlier job of the same script: only queues changed this recently are read.
const envDriftWindow = 30 * 24 * time.Hour

// envDriftJob is an earlier job of the same script that an added job is
// compared with.
type envDriftJob struct {
	project string
	command model.QueuedCommand
}

// envDriftCheck compares added jobs with the latest earlier job of the same
// script, so a variable given with --env last time and forgotten this time
// is noticed. Values are not compared: they are meant to vary.
type envDriftCheck struct {
	project  string
	added    []model.QueuedCommand
	previous map[string]*envDriftJob // by script; nil when none was found
}

func newEnvDriftCheck(projectName string, added []model.QueuedCommand) *envDriftCheck {
	check := &envDriftCheck{project: projectName, added: added, previous: make(map[string]*envDriftJob)}
	for _, command := range added {
		if script := commandScript(command.Command); script != "" {
			check.previous[script] = nil
		}
	}
	return check
}

// findIn records, for each script still unmatched, its latest job in
// commands: the last one, since a queue lists jobs in the order they were
// added.
func (check *envDriftCheck) findIn(projectName string, commands []model.QueuedCommand) {
	for index := len(commands) - 1; index >= 0; index-- {
		script := commandScript(commands[index].Command)
		if found, wanted := check.previous[script]; wanted && found == nil {
			check.previous[script] = &envDriftJob{project: projectName, command: commands[index]}
		}
	}
}

func (check *envDriftCheck) unmatched() bool {
	for _, found := range check.previous {
		if found == nil {
			return true
		}
	}
	return false
}

// findInOtherProjects reads the queues of the basedir's other projects
// changed within envDriftWindow, most recently changed first, until every
// script has an earlier job. A queue that cannot be read is named in a
// warning rather than skipped silently, and does not stop the add.
func (check *envDriftCheck) findInOtherProjects(baseDir string, now time.Time) []string {
	if !check.unmatched() {
		return nil
	}
	names, err := state.ProjectNamesOrNone(baseDir)
	if err != nil {
		return []string{fmt.Sprintf("warning: could not compare --env with earlier jobs of other projects: %v", err)}
	}
	type candidate struct {
		name, queueFile string
		changed         time.Time
	}
	var candidates []candidate
	for _, name := range names {
		if name == check.project {
			continue
		}
		paths, err := state.ResolveProjectPaths(baseDir, name)
		if err != nil {
			continue // ProjectNames lists only valid names.
		}
		info, err := os.Stat(paths.QueueFile)
		if err != nil || now.Sub(info.ModTime()) > envDriftWindow {
			continue // No queue, or one too old to be "last time".
		}
		candidates = append(candidates, candidate{name, paths.QueueFile, info.ModTime()})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].changed.After(candidates[j].changed) })
	var warnings []string
	for _, candidate := range candidates {
		queue, err := state.ReadQueueFile(candidate.queueFile)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("warning: could not compare --env with project %q: %v", candidate.name, err))
			continue
		}
		check.findIn(candidate.name, queue.Commands)
		if !check.unmatched() {
			break
		}
	}
	return warnings
}

// warnings reports each added job that lacks a variable its script's
// earlier job set, grouping added jobs (such as matrix members) that lack
// the same variables of the same earlier job.
func (check *envDriftCheck) warnings() []string {
	type group struct {
		jobs    []string
		missing []string
		extra   []string
		earlier *envDriftJob
		script  string
	}
	var order []string
	groups := make(map[string]*group)
	for _, command := range check.added {
		script := commandScript(command.Command)
		earlier := check.previous[script]
		if script == "" || earlier == nil {
			continue
		}
		missing, extra := envKeyDifference(givenEnvironment(earlier.command), givenEnvironment(command))
		if len(missing) == 0 {
			continue
		}
		key := earlier.project + "\x00" + earlier.command.ID + "\x00" + strings.Join(missing, ",") + "\x00" + strings.Join(extra, ",")
		if groups[key] == nil {
			groups[key] = &group{missing: missing, extra: extra, earlier: earlier, script: script}
			order = append(order, key)
		}
		groups[key].jobs = append(groups[key].jobs, jobLabel(command))
	}
	var warnings []string
	for _, key := range order {
		group := groups[key]
		subject := "job " + group.jobs[0]
		if len(group.jobs) > 1 {
			subject = fmt.Sprintf("%d jobs (%s)", len(group.jobs), strings.Join(group.jobs, ", "))
		}
		where := ""
		if group.earlier.project != check.project {
			where = fmt.Sprintf(" in project %q", group.earlier.project)
		}
		verb := "does"
		if len(group.jobs) > 1 {
			verb = "do"
		}
		message := fmt.Sprintf("warning: %s %s not set %s, which the earlier job %s%s of the same script %s set with --env.",
			subject, verb, strings.Join(group.missing, ", "), jobLabel(group.earlier.command), where, group.script)
		if len(group.extra) > 0 {
			message += " Only the new job sets " + strings.Join(group.extra, ", ") + "."
		}
		options := make([]string, len(group.missing))
		for index, key := range group.missing {
			options[index] = "--env " + key + "=VALUE"
		}
		queued := "it on the queued job"
		if len(group.jobs) > 1 {
			queued = "it on the queued jobs"
		}
		message += " If that was a mistake, add " + strings.Join(options, " ") + ", or set " + queued + " with rotari change --env, repeating every variable to keep."
		warnings = append(warnings, message)
	}
	return warnings
}

// changedEnvWarnings reports variables that change --env drops from a job:
// --env replaces a job's whole environment, so a variable not repeated is
// no longer set.
func changedEnvWarnings(before, after map[string][]string, order []string) []string {
	var warnings []string
	for _, label := range order {
		missing, _ := envKeyDifference(before[label], after[label])
		if len(missing) > 0 {
			warnings = append(warnings, fmt.Sprintf("warning: job %s no longer sets %s: --env replaces a job's whole environment, so repeat every variable it should keep.", label, strings.Join(missing, ", ")))
		}
	}
	return warnings
}

// givenEnvironment is a job's environment without its matrix values, which
// --matrix sets on each member rather than --env.
func givenEnvironment(command model.QueuedCommand) []string {
	if command.Matrix == nil {
		return command.Environment
	}
	dimensions := make(map[string]bool, len(command.Matrix.Dimensions))
	for _, dimension := range command.Matrix.Dimensions {
		dimensions[dimension.Name] = true
	}
	given := make([]string, 0, len(command.Environment))
	for _, entry := range command.Environment {
		if key, _, _ := strings.Cut(entry, "="); !dimensions[key] {
			given = append(given, entry)
		}
	}
	return given
}

// envKeyDifference returns the variable names set in earlier but not in
// current, and those set in current but not in earlier, sorted. rotari's own
// ROTARI_ variables are not compared.
func envKeyDifference(earlier, current []string) (missing, extra []string) {
	earlierKeys, currentKeys := envKeys(earlier), envKeys(current)
	for key := range earlierKeys {
		if !currentKeys[key] {
			missing = append(missing, key)
		}
	}
	for key := range currentKeys {
		if !earlierKeys[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	return missing, extra
}

func envKeys(environment []string) map[string]bool {
	keys := make(map[string]bool, len(environment))
	for _, entry := range environment {
		key, _, _ := strings.Cut(entry, "=")
		if key != "" && !strings.HasPrefix(key, "ROTARI_") {
			keys[key] = true
		}
	}
	return keys
}

func jobLabel(command model.QueuedCommand) string {
	if command.Name != "" {
		return fmt.Sprintf("%q", command.Name)
	}
	return command.ID
}

var pythonInterpreter = regexp.MustCompile(`^python[0-9.]*$`)

// commandScript names the script a command runs, so jobs of the same script
// can be compared: the program, or for an interpreter (python, a shell, uv
// run, env) the script it is given. "python -m MODULE" gives "-m MODULE";
// "sh -c SCRIPT" gives the first word of SCRIPT. A path is compared cleaned
// but as written, relative or not. A command with no script gives "".
func commandScript(command []string) string {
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

// shellScriptCommand is commandScript of the first command of a shell
// script, after any VAR=value assignments. A script that starts with a
// builtin such as cd gives "": its first word says nothing about the job.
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
	return commandScript(words)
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
