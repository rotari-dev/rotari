package main

import (
	"os"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notifydelivery"
	"github.com/rotari-dev/rotari/internal/runwatch"
	"github.com/rotari-dev/rotari/internal/state"
)

// startNotify delivers an event a reader found apart from it, without
// waiting (notifydelivery.StartDetached). Tests replace it, since their
// executable is not rotari.
var startNotify = func(masterDir string, paths state.ProjectPaths, event notification.Event) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	return notifydelivery.StartDetached(executable, masterDir, paths, event)
}

// listCoordinator lists this process as the coordinator of paths' runID in
// the default master directory's coordinator list, so that commands notice
// when it stops (runwatch.Checker).
func listCoordinator(paths state.ProjectPaths, runID string) error {
	masterDir, err := state.ResolveMasterDir("")
	if err != nil {
		return err
	}
	entry, err := runwatch.CurrentEntry(paths, runID, time.Now())
	if err != nil {
		return err
	}
	return runwatch.OpenList(masterDir).Register(entry)
}

// unlistCoordinator takes runID off the default coordinator list.
func unlistCoordinator(runID string) error {
	masterDir, err := state.ResolveMasterDir("")
	if err != nil {
		return err
	}
	return runwatch.OpenList(masterDir).Remove(runID)
}

// checksCoordinators reports whether command, run with args, checks the
// coordinator list at its start. Internal commands, shell completion, help,
// version, and probe, which reads no rotari state, do not, nor does any
// command inside a rotari job, such as one an array task runs. rotari web
// and the MCP server check on a timer instead.
func checksCoordinators(command string, args []string) bool {
	if strings.HasPrefix(command, "__") {
		return false
	}
	switch command {
	case "completion", "version", "--version", "help", "web", "mcp", "probe":
		return false
	}
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if isHelpArgument(arg) {
			return false
		}
	}
	return os.Getenv(envRunDir) == "" && os.Getenv(envJobID) == ""
}

// checkCoordinatorsAtStart checks the default master directory's coordinator
// list when this host has not checked it within runwatch.Interval. Problems
// are warnings on stderr, never on stdout.
func checkCoordinatorsAtStart(command string, args []string) {
	if !checksCoordinators(command, args) {
		return
	}
	masterDir, err := state.ResolveMasterDir("")
	if err != nil {
		printWarningf("cannot check for stopped run coordinators: %v", err)
		return
	}
	if err := checkCoordinatorList(masterDir, true); err != nil {
		printWarningf("cannot check for stopped run coordinators: %v", err)
	}
}

// checkCoordinatorList checks masterDir's coordinator list once; when
// rateLimited, only if this host has not checked it within
// runwatch.Interval, so a problem is reported at most once per interval.
func checkCoordinatorList(masterDir string, rateLimited bool) error {
	checker, err := runwatch.NewChecker(masterDir, notifyObservedInterruption(masterDir))
	if err != nil {
		return err
	}
	if rateLimited {
		due, err := checker.List.Due(checker.Host, checker.Now())
		if !due {
			return err
		}
		if err != nil {
			printWarningf("%v", err)
		}
	}
	return checker.Check()
}

// watchCoordinatorList checks masterDir's coordinator list now and every
// runwatch.Interval, for rotari web and the MCP server, which check every
// listed run whoever started it. A problem is warned about when it first
// appears or changes.
func watchCoordinatorList(masterDir string) {
	lastProblem := ""
	for {
		problem := ""
		if err := checkCoordinatorList(masterDir, false); err != nil {
			problem = err.Error()
		}
		if problem != "" && problem != lastProblem {
			printWarningf("cannot check for stopped run coordinators in %s: %s", masterDir, problem)
		}
		lastProblem = problem
		time.Sleep(runwatch.Interval)
	}
}
