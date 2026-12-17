package main

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
)

type statusRun struct {
	machineRunResult
	Notes   []model.RunNote        `json:"notes"`
	Sources []model.SourceRevision `json:"sources"`
}

func cmdStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	basedir := cliString(fs, "basedir", "")
	projectName := cliString(fs, "project-name", "")
	requested := cliString(fs, "run-id", "")
	asJSON := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil {
		return usageCode(*asJSON)
	}
	filter, ok := projectListingFilter(fs, "status", *projectName)
	if !ok {
		return usageCode(*asJSON)
	}
	var base, runID string
	var err error
	if cliOptionSet(fs, "run-id") {
		if *requested == "" {
			printError("--run-id must not be empty")
			return usageCode(*asJSON)
		}
		base, filter, runID, err = resolveCLIExistingRunID(*basedir, filter, *requested)
	} else {
		base, _, err = state.ResolveBaseDir(*basedir)
	}
	if err != nil {
		printError(err)
		return 1
	}
	projects, err := state.ProjectNamesOrNone(base)
	if err != nil {
		printError(err)
		return 1
	}
	if filter != "" {
		if err := resolve.RequireProject(base, filter); err != nil {
			printError(err)
			return 1
		}
		projects = []string{filter}
	}
	runs := []statusRun{}
	for _, name := range projects {
		paths, err := state.ResolveProjectPaths(base, name)
		if err != nil {
			printError(err)
			return 1
		}
		ids := []string{runID}
		if runID == "" {
			ids, err = runview.RunsByStart(paths)
			if err != nil {
				printError(err)
				return 1
			}
		}
		for _, id := range ids {
			row, err := readStatusRun(paths, id)
			if err != nil {
				printErrorf("reading run %s: %v", id, err)
				return 1
			}
			runs = append(runs, row)
		}
	}
	if *asJSON {
		return printMachineJSON(struct {
			SchemaVersion int         `json:"schema_version"`
			BaseDir       string      `json:"base_dir"`
			Runs          []statusRun `json:"runs"`
		}{machineSchemaVersion, base, runs})
	}
	if len(runs) == 0 {
		fmt.Fprintln(os.Stdout, "No runs found.")
		return 0
	}
	table := textTable{columns: []tableColumn{{header: "PROJECT"}, {header: "RUN ID"}, {header: "STATE"}, {header: "CONCURRENCY"}, {header: "WAITING"}}}
	for _, row := range runs {
		table.rows = append(table.rows, []string{row.Project, row.RunID, row.State, concurrencyText(row.Concurrency), waitingText(row.Attempts)})
	}

	table.write(os.Stdout)
	for _, row := range runs {
		if row.Error != "" {
			fmt.Fprintf(os.Stdout, "%s %s %s\n", red("Run error:"), row.RunID, row.Error)
		}
	}
	return 0
}

// waitingText counts a run's waits by reason. Jobs in one scheduler queue
// are one group, with the scheduler's reasons inside it:
// "29 Slurm queue (recorded): 20 Resources, 9 QOSMaxJobsPerUserLimit".
func waitingText(attempts []machineAttempt) string {
	counts := make(map[string]int)
	inside := make(map[string]map[string]int)
	for _, attempt := range attempts {
		reason := attempt.WaitReason
		if reason == "" {
			continue
		}
		if attempt.Wait != nil && attempt.Wait.SchedulerReason != "" {
			reason = strings.TrimSuffix(reason, ": "+attempt.Wait.SchedulerReason+" (recorded)") + " (recorded)"
			if inside[reason] == nil {
				inside[reason] = make(map[string]int)
			}
			inside[reason][attempt.Wait.SchedulerReason]++
		}
		counts[reason]++
	}
	var reasons []string
	for _, reason := range slices.Sorted(maps.Keys(counts)) {
		text := fmt.Sprintf("%d %s", counts[reason], reason)
		if given := inside[reason]; given != nil {
			var parts []string
			total := 0
			for _, scheduler := range slices.Sorted(maps.Keys(given)) {
				parts = append(parts, fmt.Sprintf("%d %s", given[scheduler], scheduler))
				total += given[scheduler]
			}
			if missing := counts[reason] - total; missing > 0 {
				parts = append(parts, fmt.Sprintf("%d no reason recorded", missing))
			}
			text += ": " + strings.Join(parts, ", ")
		}
		reasons = append(reasons, text)
	}
	return strings.Join(reasons, "; ")
}

func concurrencyText(limits *model.RunConcurrency) string {
	if limits == nil {
		return "not recorded"
	}
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(limits.Executors)) {
		limit := limits.Executors[name]
		parts = append(parts, executorConcurrencyText(name, limit))
	}
	for _, id := range slices.Sorted(maps.Keys(limits.Arrays)) {
		parts = append(parts, fmt.Sprintf("array %s=%d (job --array-concurrency)", id, limits.Arrays[id]))
	}
	return strings.Join(parts, "; ")
}

// executorConcurrencyText describes one executor's limit and where it came
// from. A limit of 0 is no limit, which is also the default.
func executorConcurrencyText(name string, limit model.ConcurrencyLimit) string {
	source := limit.Source
	switch source {
	case "cli":
		source = "CLI"
	case "global":
		source = "user config"
	case "project", "workspace", "basedir", "explicit":
		source += " config"
	}
	if limit.Limit <= 0 {
		if source == "default" {
			return name + "=no limit"
		}
		return fmt.Sprintf("%s=no limit (%s --%s)", name, source, limit.Option)
	}
	return fmt.Sprintf("%s=%d (%s --%s)", name, limit.Limit, source, limit.Option)
}

func readStatusRun(paths state.ProjectPaths, id string) (statusRun, error) {
	run, err := machineRun(paths, id, false)
	if err != nil {
		return statusRun{}, err
	}
	dir, err := state.SafeJoin(paths.RunsDir, id)
	if err != nil {
		return statusRun{}, err
	}
	notes, err := state.LoadRunNotes(dir)
	if err != nil {
		return statusRun{}, err
	}
	sources, _, err := state.LoadRunSources(dir)
	return statusRun{run, notes, sources.Sources}, err
}
