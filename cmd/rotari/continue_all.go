package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/autocontinue"
	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/runview"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
)

// continueAll is rotari continue --all: it continues in the background every
// interrupted run that needs no attestation, of the state directory given or
// of every registered one, and says why it left the others. rotari web runs
// it on clusters over ssh (internal/autocontinue).
func continueAll(fs *flag.FlagSet, basedir string, dryRun, jsonOutput bool) int {
	if len(fs.Args()) != 0 {
		printError("--all cannot be combined with a run ID")
		return usageCode(jsonOutput)
	}
	for _, name := range []string{"run-id", "project-name", "assume-stopped", "accept-environment-change"} {
		if cliOptionSet(fs, name) {
			printErrorf("--all cannot be combined with --%s", name)
			return usageCode(jsonOutput)
		}
	}
	baseDirs, err := continueAllBaseDirs(basedir, cliOptionSet(fs, "basedir"))
	if err != nil {
		printError(err)
		return 1
	}
	report, err := autocontinue.Pass{
		BaseDirs: baseDirs, DryRun: dryRun, Continue: continueInBackground, Now: time.Now,
		Command: func(paths state.ProjectPaths, runID string) string {
			return runview.ContinuePreviewCommand(hintLocation)(runview.InterruptedRun{RunID: runID, Paths: paths})
		},
	}.Run()
	if err != nil {
		printError(err)
		return 1
	}
	if jsonOutput {
		if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
			printError(err)
			return 1
		}
	} else {
		printContinueReport(report)
	}
	if !report.Settled() {
		return 1
	}
	return 0
}

func continueAllBaseDirs(basedir string, only bool) ([]string, error) {
	baseDir, _, err := state.ResolveBaseDir(basedir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve state directory: %w", err)
	}
	if only {
		absolute, err := filepath.Abs(baseDir)
		return []string{absolute}, err
	}
	registry, err := basedirregistry.Default()
	if err != nil {
		return nil, err
	}
	registered, err := registry.BaseDirs()
	if err != nil {
		return nil, fmt.Errorf("list the registered state directories: %w", err)
	}
	return appendBaseDirs(nil, baseDir, registered), nil
}

func continueInBackground(paths state.ProjectPaths, assessment projectrun.ContinuationAssessment) error {
	client, err := startSupervisor(paths)
	if err != nil {
		return err
	}
	defer client.Close()
	response, err := client.Send(serverinternal.Request{
		Op: serverinternal.OpRun, QueueName: paths.ProjectName, ContinueRunID: assessment.RunID,
		ExpectedRecoveryRevision: assessment.Revision, Async: true,
		DisconnectAction: serverinternal.DisconnectActionDetach,
	})
	if err != nil {
		return fmt.Errorf("failed to contact supervisor: %w", err)
	}
	if !response.OK {
		return errors.New(response.Message)
	}
	return nil
}

func printContinueReport(report autocontinue.Report) {
	if len(report.Runs) == 0 {
		fmt.Println("No interrupted runs.")
	}
	for _, run := range report.Runs {
		where := fmt.Sprintf("run %s of project %s in %s", run.RunID, run.Project, run.BaseDir)
		switch run.Status {
		case autocontinue.StatusContinued:
			fmt.Printf("Continued %s\n", where)
		case autocontinue.StatusWouldContinue:
			fmt.Printf("Would continue %s\n", where)
		case autocontinue.StatusRefused:
			fmt.Printf("Left %s: %s\n  look into it with: %s\n", where, run.Reason, run.Command)
		default:
			fmt.Printf("Could not continue %s: %s\n", where, run.Reason)
		}
	}
	for _, problem := range report.Problems {
		printErrorf("cannot look for interrupted runs: %s", problem)
	}
}
