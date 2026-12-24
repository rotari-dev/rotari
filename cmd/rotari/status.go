package main

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/budget"
	"github.com/rotari-dev/rotari/internal/limits"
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
	usages, err := limits.Current(base, projects, state.NewStore(state.DirectoryMode(), state.FileMode()))
	if err != nil {
		printErrorf("reading the shared concurrency limits: %v", err)
		return 1
	}
	budgets := budget.Current(jsonStore(), base, projects)
	if *asJSON {
		return printMachineJSON(struct {
			SchemaVersion int            `json:"schema_version"`
			BaseDir       string         `json:"base_dir"`
			Runs          []statusRun    `json:"runs"`
			Limits        statusLimits   `json:"limits"`
			Budgets       []statusBudget `json:"budgets"`
		}{machineSchemaVersion, base, runs, newStatusLimits(usages), newStatusBudgets(budgets)})
	}
	if len(runs) == 0 {
		fmt.Fprintln(os.Stdout, "No runs found.")
		printStatusLimits(usages)
		printStatusBudgets(budgets)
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
	printStatusLimits(usages)
	printStatusBudgets(budgets)
	return 0
}

// statusLimits is each level of the concurrency limits runs share, as the
// config files set them now: the global and basedir levels, null without
// limits, and the project level of each listed project that has limits.
type statusLimits struct {
	Global   *statusLimitLevel            `json:"global"`
	BaseDir  *statusLimitLevel            `json:"basedir"`
	Projects map[string]*statusLimitLevel `json:"projects"`
}

// statusLimitLevel is one level's limits, the config files that set them,
// and the attempts its record counts that have not ended.
type statusLimitLevel struct {
	Sources []string          `json:"sources"`
	Record  string            `json:"record,omitempty"`
	Limits  statusLimitValues `json:"limits"`
	Running statusLimitCounts `json:"running"`
	Error   string            `json:"error,omitempty"`
}

// statusLimitValues are a level's limits by key; see model.SharedLimits.
type statusLimitValues struct {
	Total     int            `json:"total,omitempty"`
	Executors map[string]int `json:"executors,omitempty"`
	Tags      map[string]int `json:"tags,omitempty"`
}

// statusLimitCounts are a level's counted attempts: in all, of each
// executor kind, and of each value of each limited tag key.
type statusLimitCounts struct {
	Total     int                       `json:"total"`
	Executors map[string]int            `json:"executors"`
	Tags      map[string]map[string]int `json:"tags"`
}

func newStatusLimits(usages []limits.Usage) statusLimits {
	result := statusLimits{Projects: map[string]*statusLimitLevel{}}
	for _, usage := range usages {
		level := &statusLimitLevel{
			Sources: usage.Limits.Sources,
			Limits:  statusLimitValues{Total: usage.Limits.Total, Executors: usage.Limits.Executors, Tags: usage.Limits.Tags},
			Running: statusLimitCounts{Total: usage.Running.Total, Executors: map[string]int{}, Tags: map[string]map[string]int{}},
		}
		if level.Sources == nil {
			level.Sources = []string{}
		}
		if usage.Limits.ScopeDir != "" {
			level.Record = limits.RecordDir(usage.Limits)
		}
		maps.Copy(level.Running.Executors, usage.Running.Executors)
		for key := range usage.Limits.Tags {
			level.Running.Tags[key] = map[string]int{}
			maps.Copy(level.Running.Tags[key], usage.Running.Tags[key])
		}
		if usage.Err != nil {
			level.Error = usage.Err.Error()
		}
		switch usage.Limits.Level {
		case model.LimitLevelGlobal:
			result.Global = level
		case model.LimitLevelBaseDir:
			result.BaseDir = level
		case model.LimitLevelProject:
			result.Projects[usage.Project] = level
		}
	}
	return result
}

// printStatusLimits prints each level with limits, such as "global: total
// 3/50; tag idea 10 each: bar 1, foo 2 (from PATH)".
func printStatusLimits(usages []limits.Usage) {
	if len(usages) == 0 {
		return
	}
	fmt.Fprintln(os.Stdout, "Limits:")
	for _, usage := range usages {
		name := usage.Limits.Level
		if usage.Project != "" {
			name += " " + usage.Project
		}
		text := limitUsageText(usage)
		if len(usage.Limits.Sources) > 0 {
			text += " (from " + strings.Join(usage.Limits.Sources, ", ") + ")"
		}
		fmt.Fprintf(os.Stdout, "  %s: %s\n", name, text)
	}
}

func limitUsageText(usage limits.Usage) string {
	if usage.Err != nil {
		return red("error: ") + usage.Err.Error()
	}
	set, running := usage.Limits, usage.Running
	var parts []string
	if set.Total > 0 {
		parts = append(parts, fmt.Sprintf("%s %d/%d", limits.TotalKey, running.Total, set.Total))
	}
	for _, key := range slices.Sorted(maps.Keys(set.Executors)) {
		if key != limits.BatchKey {
			parts = append(parts, fmt.Sprintf("%s %d/%d", key, running.Executors[key], set.Executors[key]))
		}
	}
	if limit, ok := set.Executors[limits.BatchKey]; ok {
		var kinds []string
		for _, kind := range slices.Sorted(maps.Keys(running.Executors)) {
			if _, own := set.Executors[kind]; !own && kind != "local" && running.Executors[kind] > 0 {
				kinds = append(kinds, fmt.Sprintf("%s %d", kind, running.Executors[kind]))
			}
		}
		parts = append(parts, fmt.Sprintf("%s %d each: %s", limits.BatchKey, limit, runningText(kinds)))
	}
	for _, key := range slices.Sorted(maps.Keys(set.Tags)) {
		var values []string
		for _, value := range slices.Sorted(maps.Keys(running.Tags[key])) {
			if n := running.Tags[key][value]; n > 0 {
				values = append(values, fmt.Sprintf("%s %d", value, n))
			}
		}
		parts = append(parts, fmt.Sprintf("%s %s %d each: %s", limits.TagKey, key, set.Tags[key], runningText(values)))
	}
	return strings.Join(parts, "; ")
}

func runningText(counts []string) string {
	if len(counts) == 0 {
		return "none running"
	}
	return strings.Join(counts, ", ")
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
	if limit := limits.Total; limit != nil {
		parts = append(parts, fmt.Sprintf("total=%d (%s --%s)", limit.Limit, concurrencySourceText(limit.Source), limit.Option))
	}
	for _, key := range slices.Sorted(maps.Keys(limits.Tags)) {
		limit := limits.Tags[key]
		parts = append(parts, fmt.Sprintf("tag %s=%d (%s --%s)", key, limit.Limit, concurrencySourceText(limit.Source), limit.Option))
	}
	for _, id := range slices.Sorted(maps.Keys(limits.Arrays)) {
		parts = append(parts, fmt.Sprintf("array %s=%d (job --array-concurrency)", id, limits.Arrays[id]))
	}
	return strings.Join(parts, "; ")
}

// executorConcurrencyText describes one executor's limit and where it came
// from. A limit of 0 is no limit, which is also the default.
func executorConcurrencyText(name string, limit model.ConcurrencyLimit) string {
	source := concurrencySourceText(limit.Source)
	if limit.Limit <= 0 {
		if source == "default" {
			return name + "=no limit"
		}
		return fmt.Sprintf("%s=no limit (%s --%s)", name, source, limit.Option)
	}
	return fmt.Sprintf("%s=%d (%s --%s)", name, limit.Limit, source, limit.Option)
}

func concurrencySourceText(source string) string {
	switch source {
	case "cli":
		return "CLI"
	case "global":
		return "user config"
	case "project", "workspace", "basedir", "explicit":
		return source + " config"
	}
	return source
}

func readStatusRun(paths state.ProjectPaths, id string) (statusRun, error) {
	run, err := machineRun(paths, id, false)
	if err != nil {
		return statusRun{}, err
	}
	// status queries no scheduler, so it says why the run stopped without
	// assessing what its jobs left running.
	if run.State == machineStateInterrupted {
		if run.Interruption, err = runview.LoadInterruptionNotice(paths, id); err != nil {
			return statusRun{}, err
		}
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
