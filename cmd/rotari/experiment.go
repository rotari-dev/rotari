package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/attachment"
	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/experiment"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/supervisor"
)

func cmdExperiment(args []string) int {
	fs := flag.NewFlagSet("experiment", flag.ContinueOnError)
	base := cliString(fs, "basedir", "")
	project := cliString(fs, "project-name", "")
	approve := cliString(fs, "approve", "")
	jsonOutput := cliBool(fs, "json", false)
	guard := cliGuardFlags(fs)
	if err := cliParse(fs, args); err != nil {
		return usageCode(*jsonOutput)
	}
	if fs.NArg() != 1 || *guard.dryRun && (cliOptionSet(fs, "approve") || cliOptionSet(fs, "if-revision")) ||
		!*guard.dryRun && (*approve == "" || *guard.ifRevision == "") {
		printError("experiment needs --dry-run GOAL.json or --approve PLAN.json --if-revision REVISION GOAL.json")
		return usageCode(*jsonOutput)
	}
	baseDir, projectName, _, err := resolveCLIExistingRunID(*base, *project, "")
	if err != nil {
		printError(err)
		return 1
	}
	paths, err := state.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		printError(err)
		return 1
	}
	request, err := experimentRequest(projectName, fs.Arg(0), *approve, *guard.ifRevision)
	if err != nil {
		printError(err)
		return 1
	}
	if *guard.dryRun || !request.Experiment.Approved.NeedsRun() {
		plan, err := supervisor.PreviewExperiment(projectRunner(), paths, request)
		if err != nil {
			printError(err)
			return 1
		}
		if *jsonOutput {
			return printMachineJSON(plan)
		}
		fmt.Printf("experiment project=%s source_run_id=%s validator=%s\n", plan.Project, plan.SourceRunID, plan.Validator)
		for _, row := range plan.Rows {
			fmt.Printf("  %s %q job_id=%s executor=%s memory=%q run_id=%q attempt_id=%q: %s\n",
				row.Decision, row.Name, row.JobID, row.Executor, row.Memory, row.RunID, row.AttemptID, row.Reason)
		}
		for _, warning := range plan.Warnings {
			printWarningf("%s", warning)
		}
		fmt.Printf("revision=%s\n", plan.Revision)
		switch {
		case plan.Satisfied:
			fmt.Println("All evaluations verified; no run needed.")
		case plan.RunID != "":
			fmt.Printf("Follow the existing run: rotari wait -r %s\n", plan.RunID)
		case !plan.NeedsRun():
			fmt.Println("No new evaluations to submit.")
		}
		return 0
	}
	client, err := startSupervisor(paths)
	if err != nil {
		printError(err)
		return 1
	}
	defer client.Close()
	response, err := client.Send(request)
	if err != nil {
		printErrorf("experiment acceptance unknown; retry the same approval: %v", err)
		return 4
	}
	if !response.OK {
		printError(response.Message)
		return 1
	}
	if response.RunID == "" {
		printError("experiment acceptance did not return a run ID")
		return 4
	}
	for _, warning := range response.Warnings {
		printWarningf("%s", warning)
	}
	printInterruptedStartWarning(paths, response.InterruptedRuns)
	if *jsonOutput {
		return printMachineJSON(struct {
			SchemaVersion int    `json:"schema_version"`
			RunID         string `json:"run_id"`
			Revision      string `json:"revision"`
		}{machineSchemaVersion, response.RunID, request.IfRevision})
	}
	fmt.Print(response.Message)
	return 0
}

func experimentRequest(projectName, goal, approval, revision string) (server.Request, error) {
	defaults := optionDefaults{layers: cliConfigLayers, command: "run"}
	request, err := defaults.agentRunOptions(flag.NewFlagSet("run", flag.ContinueOnError))
	if err != nil {
		return server.Request{}, err
	}
	request.CWD, err = os.Getwd()
	if err != nil {
		return server.Request{}, err
	}
	request.Environment, request.EnvironmentSet, err = config.RunEnvironment(cliFileConfig, cliConfigLayers, false, nil)
	if err != nil {
		return server.Request{}, err
	}
	request.FileConfig, err = cliFileConfig.Snapshot()
	if err != nil {
		return server.Request{}, err
	}
	path, err := filepath.Abs(goal)
	if err != nil {
		return server.Request{}, err
	}
	request.Experiment = &experiment.Request{GoalPath: path}
	if approval != "" {
		request.Experiment.Approved, err = experiment.ReadApproval(approval)
		if err != nil {
			return server.Request{}, err
		}
	}
	request.Op, request.QueueName, request.Async = server.OpRun, projectName, true
	request.IfRevision, request.ConfigPath = revision, cliConfigPath
	request.StartedBy = &model.StartedBy{Interface: model.StartedByCLI}
	origin := attachment.CurrentLaunchOrigin()
	request.LaunchOrigin = &origin
	return request, nil
}
