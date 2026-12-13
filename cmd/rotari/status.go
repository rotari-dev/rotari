package main

import (
	"flag"
	"fmt"
	"os"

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
	asJSON := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil {
		return usageCode(*asJSON)
	}
	filter, ok := projectListingFilter(fs, "status", *projectName)
	if !ok {
		return usageCode(*asJSON)
	}
	base, _, err := state.ResolveBaseDir(*basedir)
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
		ids, err := runview.RunsByStart(paths)
		if err != nil {
			printError(err)
			return 1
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
	table := textTable{columns: []tableColumn{{header: "PROJECT"}, {header: "RUN ID"}, {header: "STATE"}}}
	for _, row := range runs {
		table.rows = append(table.rows, []string{row.Project, row.RunID, row.State})
	}
	table.write(os.Stdout)
	return 0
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
