package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/usage"
)

type usageByFlag []string

func (values *usageByFlag) Set(value string) error {
	*values = append(*values, value)
	return nil
}

func (values *usageByFlag) String() string {
	return strings.Join(*values, ",")
}

func (values *usageByFlag) Reset() {
	*values = nil
}

func cmdUsage(args []string) int {
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	projectName := cliString(fs, "project-name", "")
	masterdir := cliString(fs, "masterdir", "")
	since := cliString(fs, "since", usage.DefaultSinceText)
	runID := cliString(fs, "run-id", "")
	successOnly := cliBool(fs, "success", false)
	estimate := cliBool(fs, "estimate", false)
	attempts := cliBool(fs, "attempts", false)
	jsonOutput := cliBool(fs, "json", false)
	var by usageByFlag
	cliValue(fs, &by, "by")
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	if err := usage.ValidateBy(by); err != nil {
		printError(err)
		return 1
	}
	if *estimate && (len(by) != 1 || by[0] != "script") {
		printError("--estimate requires exactly one --by script")
		return 1
	}
	projectFilter := ""
	if cliOptionSet(fs, "project-name") {
		projectFilter = *projectName
	}
	if len(fs.Args()) > 1 || (len(fs.Args()) == 1 && cliOptionSet(fs, "project-name")) {
		printError("usage: " + cliUsage("usage"))
		return 1
	}
	if len(fs.Args()) == 1 {
		projectFilter = fs.Args()[0]
	}
	if cliOptionSet(fs, "run-id") && *runID == "" {
		printError("--run-id must not be empty")
		return 1
	}
	if *runID != "" && projectFilter == "" {
		printError("--run-id requires a project argument or --project-name")
		return 1
	}
	wholeRun := *runID != "" && !cliOptionSet(fs, "since")
	sinceText := *since
	var window time.Duration
	if wholeRun {
		sinceText = "whole run"
	} else {
		parsedWindow, parseErr := joblist.ParseSince(*since)
		if parseErr != nil {
			printErrorf("invalid --since duration %q", *since)
			return 1
		}
		window = parsedWindow
	}
	requestedBaseDir := valueIfSet(fs, "basedir", *basedir)
	baseDirs, missingBaseDirs, err := jobsBaseDirs(requestedBaseDir, *masterdir)
	if err != nil {
		printError(err)
		return 1
	}
	warnMissingBaseDirs(missingBaseDirs)
	scopes, err := usage.Scopes(baseDirs, projectFilter)
	var notFound *usage.ProjectNotFoundError
	if errors.As(err, &notFound) {
		message := err.Error()
		if elsewhere := resolve.RegisteredProjectBaseDirs(projectFilter, ""); len(elsewhere) > 0 {
			verb := "have"
			if len(elsewhere) == 1 {
				verb = "has"
			}
			message += fmt.Sprintf("; %d registered state director%s %s it (select one with --basedir, or inspect the registry with rotari basedirs)", len(elsewhere), pluralSuffix(len(elsewhere)), verb)
		}
		printError(message)
		return 1
	}
	if err != nil {
		printError(err)
		return 1
	}
	report, err := usage.Collect(jsonStore(), scopes, usage.Window{Since: window, Text: sinceText, Now: time.Now(), RunID: *runID, WholeRun: wholeRun}, usage.Options{
		By: []string(by), SuccessOnly: *successOnly, Estimate: *estimate, Attempts: *attempts,
	})
	if err != nil {
		printError(err)
		return 1
	}
	if *jsonOutput {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			printError(err)
			return 1
		}
		return 0
	}
	for _, warning := range report.Warnings {
		printWarningf("WARNING: %s", warning)
	}
	if len(report.Groups) == 0 {
		fmt.Printf("No started attempts matched in the selected projects (started within %s).\n", report.Since)
		return 0
	}
	printUsageTable(report)
	printUsageAttempts(report)
	return 0
}

func printUsageTable(report usage.Report) {
	table := textTable{rowNoun: "usage groups"}
	for _, key := range report.By {
		table.columns = append(table.columns, tableColumn{header: strings.ToUpper(strings.ReplaceAll(key, "-", "_"))})
	}
	table.columns = append(table.columns,
		tableColumn{header: "JOBS"},
		tableColumn{header: "ATTEMPTS"},
		tableColumn{header: "FAILED"},
		tableColumn{header: "WALL"},
		tableColumn{header: "CPU CORE-HOURS"},
		tableColumn{header: "CPU UNKNOWN"},
		tableColumn{header: "GPU HOURS"},
		tableColumn{header: "GPU UNKNOWN"},
	)
	if report.Estimate {
		table.columns = append(table.columns,
			tableColumn{header: "MEDIAN"},
			tableColumn{header: "RANGE"},
			tableColumn{header: "SAMPLES"},
			tableColumn{header: "MATCH"},
		)
	}
	for _, group := range report.Groups {
		row := make([]string, 0, len(report.By)+10)
		for _, key := range report.By {
			row = append(row, group.By[key])
		}
		row = append(row, fmt.Sprint(group.Jobs), formatUsageAttempts(group), fmt.Sprint(group.Failed), formatUsageWall(group.WallSeconds, group.Running), formatUsageGPUHours(group.CPUHours), formatUnknownJobs(group.CPUUnknownJobs), formatUsageGPUHours(group.GPUHours), formatUnknownJobs(group.GPUUnknownJobs))
		if report.Estimate {
			row = append(row, formatDurationEstimate(group.Estimate)...)
		}
		table.rows = append(table.rows, row)
	}
	total := make([]string, len(report.By))
	total[0] = "total"
	total = append(total, fmt.Sprint(report.Total.Jobs), formatUsageAttempts(report.Total), fmt.Sprint(report.Total.Failed), formatUsageWall(report.Total.WallSeconds, report.Total.Running), formatUsageGPUHours(report.Total.CPUHours), formatUnknownJobs(report.Total.CPUUnknownJobs), formatUsageGPUHours(report.Total.GPUHours), formatUnknownJobs(report.Total.GPUUnknownJobs))
	if report.Estimate {
		total = append(total, "-", "-", "-", "-")
	}
	table.rows = append(table.rows, total)
	table.write(os.Stdout)
	if report.Total.Running {
		fmt.Println("* includes running attempts measured up to now")
	}
	if report.Total.EstimatedEnds > 0 {
		fmt.Printf("%s measured up to the end of %s run: no end of %s own was recorded\n", usageCount(report.Total.EstimatedEnds, "attempt"), pluralWord(report.Total.EstimatedEnds, "its", "their"), pluralWord(report.Total.EstimatedEnds, "its", "their"))
	}
	if report.Total.Unmeasured > 0 {
		fmt.Printf("%s could not be measured and %s in no wall time or resource-hours (see the warning)\n", usageCount(report.Total.Unmeasured, "attempt"), pluralWord(report.Total.Unmeasured, "is", "are"))
	}
	if report.Estimate {
		fmt.Printf("Estimates use successful attempts of the last %s in the selected projects; --since filters usage totals only.\n", usage.HistoryWindowText)
	}
}

// printUsageAttempts lists each group's attempts, oldest first, under the
// group's values, as --attempts asks.
func printUsageAttempts(report usage.Report) {
	table := textTable{rowNoun: "attempts"}
	for _, key := range report.By {
		table.columns = append(table.columns, tableColumn{header: strings.ToUpper(strings.ReplaceAll(key, "-", "_"))})
	}
	table.columns = append(table.columns,
		tableColumn{header: "PROJECT"},
		tableColumn{header: "RUN"},
		tableColumn{header: "JOB"},
		tableColumn{header: "ATTEMPT"},
		tableColumn{header: "STARTED"},
		tableColumn{header: "WALL"},
		tableColumn{header: "CPUS"},
		tableColumn{header: "CPU CORE-HOURS"},
		tableColumn{header: "GPUS"},
		tableColumn{header: "GPU HOURS"},
		tableColumn{header: "OUTCOME"},
	)
	for _, group := range report.Groups {
		for _, attempt := range group.AttemptList {
			row := make([]string, 0, len(report.By)+9)
			for _, key := range report.By {
				row = append(row, group.By[key])
			}
			job := attempt.JobID
			if attempt.JobName != "" && attempt.JobName != attempt.JobID {
				job += " (" + attempt.JobName + ")"
			}
			wall := formatUsageWall(attempt.WallSeconds, attempt.Outcome == usage.OutcomeRunning)
			if attempt.Unmeasured != "" {
				wall = "unmeasured"
			} else if attempt.EndEstimated {
				wall += " (to run end)"
			}
			row = append(row, attempt.Project, attempt.RunID, job, attempt.AttemptID,
				model.FormatDisplayTimestamp(attempt.StartedAt), wall,
				cpusCell(attempt.CPUs, attempt.CPUsSource), formatUsageGPUHours(attempt.CPUHours),
				gpusCell(attempt.GPUs, attempt.GPUsSource), formatUsageGPUHours(attempt.GPUHours), attempt.Outcome)
			table.rows = append(table.rows, row)
		}
	}
	if len(table.rows) == 0 {
		return
	}
	fmt.Println()
	table.write(os.Stdout)
}

func formatDurationEstimate(estimate *usage.DurationEstimate) []string {
	if estimate == nil {
		return []string{"-", "-", "-", "-"}
	}
	return []string{
		formatUsageWall(estimate.MedianSeconds, false),
		formatUsageWall(estimate.MinSeconds, false) + ".." + formatUsageWall(estimate.MaxSeconds, false),
		fmt.Sprint(estimate.Samples),
		estimate.MatchLevel,
	}
}

func formatUsageWall(seconds float64, running bool) string {
	duration := time.Duration(seconds * float64(time.Second))
	hours := int64(duration / time.Hour)
	minutes := int64(duration % time.Hour / time.Minute)
	var value string
	switch {
	case hours > 0:
		value = fmt.Sprintf("%dh%02dm", hours, minutes)
	case minutes > 0:
		value = fmt.Sprintf("%dm%02ds", minutes, int64(duration%time.Minute/time.Second))
	default:
		value = fmt.Sprintf("%ds", int64(duration/time.Second))
	}
	if running {
		value += "*"
	}
	return value
}

// formatUsageAttempts is a group's attempt count, noting those that could
// not be measured.
func formatUsageAttempts(group usage.Group) string {
	if group.Unmeasured == 0 {
		return fmt.Sprint(group.Attempts)
	}
	return fmt.Sprintf("%d (%d unmeasured)", group.Attempts, group.Unmeasured)
}

func usageCount(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

func pluralWord(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}

func formatUsageGPUHours(hours *float64) string {
	if hours == nil {
		return "-"
	}
	return fmt.Sprintf("%.1f", *hours)
}

func formatUnknownJobs(count int) string {
	if count == 1 {
		return "1 job"
	}
	return fmt.Sprintf("%d jobs", count)
}

func cpusCell(cpus *int, source string) string {
	if cpus == nil {
		return "-"
	}
	if source == "" {
		return fmt.Sprint(*cpus)
	}
	return fmt.Sprintf("%d (%s)", *cpus, source)
}
