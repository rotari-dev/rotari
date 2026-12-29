package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
)

type continuationPreview = projectrun.ContinuationAssessment

func cmdContinue(args []string) int {
	fs := flag.NewFlagSet("continue", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	projectOption := cliString(fs, "project-name", "")
	runIDOption := cliString(fs, "run-id", "")
	assumeStopped := cliBool(fs, "assume-stopped", false)
	acceptEnvironmentChange := cliBool(fs, "accept-environment-change", false)
	dryRun := cliBool(fs, "dry-run", false)
	jsonOutput := cliBool(fs, "json", false)
	async := cliBool(fs, "async", false)
	all := cliBool(fs, "all", false)
	if err := cliParse(fs, args); err != nil {
		return usageCode(*jsonOutput)
	}
	if *all {
		if *async && *dryRun {
			printError("--async cannot be combined with --dry-run")
			return usageCode(*jsonOutput)
		}
		return continueAll(fs, *basedir, *dryRun, *jsonOutput)
	}
	if len(fs.Args()) > 1 || len(fs.Args()) == 1 && *runIDOption != "" {
		printError("usage: " + cliUsage("continue"))
		return usageCode(*jsonOutput)
	}
	if len(fs.Args()) == 1 {
		*runIDOption = fs.Args()[0]
	}
	if *async && *dryRun {
		printError("--async cannot be combined with --dry-run")
		return usageCode(*jsonOutput)
	}
	baseDir, projectName, runID, err := resolveCLIExistingRunID(*basedir, *projectOption, *runIDOption)
	if err != nil {
		printError(err)
		return 1
	}
	paths, err := state.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		printError(err)
		return 1
	}
	if runID == "" {
		runID, err = selectInterruptedRun(paths)
		if err != nil {
			printError(err)
			return 1
		}
	}
	preview, err := projectrun.AssessContinuation(paths, runID, *assumeStopped, *acceptEnvironmentChange)
	if err != nil {
		printError(err)
		return 1
	}
	if *dryRun {
		if *jsonOutput {
			if err := json.NewEncoder(os.Stdout).Encode(preview); err != nil {
				printError(err)
				return 1
			}
			return 0
		}
		fmt.Printf("dry run: project=%s run_id=%s allowed=%t coordinator=%s reason=%q\n",
			projectName, runID, preview.Allowed, preview.Coordinator.State, preview.Coordinator.Reason)
		fmt.Printf("keep %d; import %d; monitor %d; dispatch %d; uncertain %d\n",
			preview.Actions.Keep, preview.Actions.Import, preview.Actions.Monitor,
			preview.Actions.Dispatch, preview.Actions.Uncertain)
		if preview.EnvironmentSaved {
			fmt.Println("environment: restored from the values --save-env saved")
		}
		if len(preview.EnvironmentChanged) > 0 {
			fmt.Printf("environment differs for: %s\n", strings.Join(preview.EnvironmentChanged, ", "))
		}
		printExecutionEvidence(preview.Executions.Executions)
		if !preview.Allowed {
			fmt.Println("Refused: " + projectrun.ContinuationRefusal(preview))
		}
		return 0
	}
	if !preview.Allowed {
		printExecutionEvidence(preview.Executions.Executions)
		printError(projectrun.ContinuationRefusal(preview))
		return 1
	}
	client, err := startSupervisor(paths)
	if err != nil {
		printError(err)
		return 1
	}
	defer client.Close()
	request := serverinternal.Request{
		Op:                       serverinternal.OpRun,
		QueueName:                projectName,
		ContinueRunID:            runID,
		ExpectedRecoveryRevision: preview.Revision,
		Async:                    *async,
		AssumeStopped:            *assumeStopped,
		AcceptEnvironmentChange:  *acceptEnvironmentChange,
		DisconnectAction:         serverinternal.DisconnectActionDetach,
	}
	var response serverinternal.Response
	if *async {
		response, err = client.Send(request)
	} else {
		response, err = sendRunRequest(client, request, paths, nil, *jsonOutput)
	}
	if err != nil {
		printErrorf("failed to contact supervisor: %v", err)
		return 1
	}
	if !response.OK {
		printError(response.Message)
		return 1
	}
	if *jsonOutput {
		if !*async {
			return response.ExitCode
		}
		result, err := machineRun(paths, response.RunID, true)
		if err != nil {
			printErrorf("run %s was accepted, but its state could not be read: %v", response.RunID, err)
			return 4
		}
		return printMachineJSON(result)
	}
	for _, warning := range response.Warnings {
		printWarningf("%s", warning)
	}
	if *async && response.Message != "" {
		fmt.Print(response.Message)
	}
	return response.ExitCode
}

func selectInterruptedRun(paths state.ProjectPaths) (string, error) {
	inspection, err := project.InspectWithoutCleanup(paths)
	if err != nil {
		return "", err
	}
	var candidates []string
	for _, run := range inspection.OpenRuns() {
		if run.State == project.Interrupted {
			candidates = append(candidates, run.RunID)
		}
	}
	switch len(candidates) {
	case 0:
		return "", fmt.Errorf("project %q has no interrupted run to continue; select one with --run-id", paths.ProjectName)
	case 1:
		return candidates[0], nil
	default:
		return "", fmt.Errorf("project %q has multiple interrupted runs; select one with --run-id: %s", paths.ProjectName, strings.Join(candidates, ", "))
	}
}
