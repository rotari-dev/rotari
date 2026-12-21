package main

import (
	"github.com/rotari-dev/rotari/internal/runview"
)

// interruptedNoticeCommands name, in one stderr line, every interrupted run
// of the state directory they use, whichever project they act on. A run
// whose coordinator stopped is reported once as run.interrupted; after that
// only these lines keep it in view until it is continued, released, or
// deleted. MCP passes the line on as a warning.
var interruptedNoticeCommands = map[string]bool{
	"status": true, "runs": true, "jobs": true, "show": true, "lineage": true, "wait": true,
	"run": true, "retry": true, "add": true, "change": true, "usage": true,
}

// cliResolvedBaseDir is the state directory the command's configuration and
// selectors resolve to, set when the configuration is loaded. It stays empty
// for runs and jobs across every registered state directory, whose own
// output lists interrupted runs.
var cliResolvedBaseDir string

func warnInterruptedRuns(command string, args []string) {
	if !interruptedNoticeCommands[command] || cliResolvedBaseDir == "" || commandHelpRequested(command, args) {
		return
	}
	runs, err := runview.InterruptedRuns(cliResolvedBaseDir)
	if notice := runview.InterruptedRunsNotice(runs, runview.ContinuePreviewCommand(hintLocation)); notice != "" {
		printWarningf("WARNING: %s", notice)
	}
	if err != nil {
		printWarningf("WARNING: cannot check every project for interrupted runs: %v", err)
	}
}
