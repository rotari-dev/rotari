package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/hostreport"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/runlineage"
)

// hostReportTextLimit is how many hosts the text lists without --all.
const hostReportTextLimit = 20

// hostReportJSON is `host-report --json`: the report, and what could not be
// read for it.
type hostReportJSON struct {
	hostreport.Report
	Problems []string `json:"problems"`
}

// cmdHostReport gathers, per host, how the attempts of jobs in the known
// state directories ended there within a window.
func cmdHostReport(args []string) int {
	fs := flag.NewFlagSet("host-report", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	projectName := cliString(fs, "project-name", "")
	masterdir := cliString(fs, "masterdir", "")
	since := cliString(fs, "since", hostreport.DefaultSinceText)
	all := cliBool(fs, "all", false)
	jsonOutput := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	if len(fs.Args()) > 1 || (len(fs.Args()) == 1 && cliOptionSet(fs, "project-name")) {
		printError("usage: " + cliUsage("host-report"))
		return 1
	}
	if *all && *jsonOutput {
		printError("--all is for the text listing; --json always lists every host")
		return 1
	}
	projectFilter := ""
	if cliOptionSet(fs, "project-name") {
		projectFilter = *projectName
	}
	if len(fs.Args()) == 1 {
		projectFilter = fs.Args()[0]
	}
	window, err := joblist.ParseSince(*since)
	if err != nil {
		printErrorf("invalid --since duration %q", *since)
		return 1
	}
	baseDirs, missingBaseDirs, err := jobsBaseDirs(valueIfSet(fs, "basedir", *basedir), *masterdir)
	if err != nil {
		printError(err)
		return 1
	}
	warnMissingBaseDirs(missingBaseDirs)
	if err := requireProjectInBaseDirs(baseDirs, projectFilter); err != nil {
		printError(err)
		return 1
	}
	now := time.Now()
	start := now.Add(-window)
	runs, problems := hostreport.Collect(jsonStore(), baseDirs, projectFilter, start, now)
	for _, problem := range problems {
		printWarningf("WARNING: host report left out %s", problem.Error())
	}
	if len(baseDirs) > 0 && unreadableBaseDirs(problems) == len(baseDirs) {
		// No state directory could be read: an error, not an empty report.
		return 1
	}
	report := hostreport.Build(runs, start, now)
	if *jsonOutput {
		messages := make([]string, 0, len(problems))
		for _, problem := range problems {
			messages = append(messages, problem.Error())
		}
		return printMachineJSON(hostReportJSON{Report: report, Problems: messages})
	}
	scope := fmt.Sprintf("%d state directories", len(baseDirs))
	if len(baseDirs) == 1 {
		scope = "state directory " + baseDirs[0]
	}
	if projectFilter != "" {
		scope = fmt.Sprintf("project %q in %s", projectFilter, scope)
	}
	if len(report.Hosts) == 0 {
		fmt.Printf("No job attempt on a recorded host was seen within %s in %s.\n", *since, scope)
		return 0
	}
	fmt.Printf("Hosts where jobs ran within %s (%d %s in %s).\n", *since, report.Runs, pluralWord(report.Runs, "run", "runs"), scope)
	fmt.Println("This is what the jobs saw on each host when they ran there, not the host's current state.")
	hosts := report.Hosts
	if !*all && len(hosts) > hostReportTextLimit {
		hosts = hosts[:hostReportTextLimit]
	}
	for _, host := range hosts {
		fmt.Println()
		writeHostReportHost(host)
	}
	if hidden := len(report.Hosts) - len(hosts); hidden > 0 {
		fmt.Printf("\n... %d more %s; --all lists them.\n", hidden, pluralWord(hidden, "host", "hosts"))
	}
	return 0
}

// writeHostReportHost prints one host of the text report.
func writeHostReportHost(host hostreport.Host) {
	counts := []string{fmt.Sprintf("%d failed (%d within %ds)", host.Failed, host.QuickFailed, int(runlineage.QuickFailure.Seconds())), fmt.Sprintf("%d succeeded", host.Succeeded)}
	if host.Running > 0 {
		counts = append(counts, fmt.Sprintf("%d running", host.Running))
	}
	fmt.Printf("%s: %s; last seen %s\n", host.Host, strings.Join(counts, ", "), hostReportTime(host.LastSeen))
	if len(host.Causes) > 0 {
		causes := make([]string, 0, len(host.Causes))
		for _, cause := range host.Causes {
			causes = append(causes, fmt.Sprintf("%s ×%d", cause.Cause, cause.Count))
		}
		fmt.Printf("  causes: %s\n", strings.Join(causes, ", "))
	}
	if len(host.Flags) > 0 {
		newest := host.Flags[0]
		line := fmt.Sprintf("  possible node issue in %d %s, newest %s run %s", len(host.Flags), pluralWord(len(host.Flags), "run", "runs"), newest.Project, newest.RunID)
		if host.SucceededAfterFlag {
			// The node may have recovered: no exclusion is suggested.
			line += "; a job succeeded here since, last " + hostReportTime(host.LastSucceeded)
		} else {
			line += "; no job succeeded here since"
		}
		fmt.Println(line)
		if host.ExcludeOption != "" && !host.SucceededAfterFlag {
			fmt.Printf("  exclude on Slurm: %s\n", host.ExcludeOption)
		}
	}
	if probe := host.Probe; probe != nil {
		parts := make([]string, 0, 4)
		if facts := probe.Latest; facts != nil {
			if facts.DriverVersion != "" {
				parts = append(parts, "driver "+facts.DriverVersion)
			}
			if facts.DriverCUDAVersion != "" {
				parts = append(parts, "CUDA "+facts.DriverCUDAVersion)
			}
			if facts.MemoryTotalBytes != nil {
				parts = append(parts, "memory "+hostprobe.FormatBytes(*facts.MemoryTotalBytes))
			}
			for _, disk := range facts.LocalDisks {
				if disk.FreeBytes != nil {
					parts = append(parts, fmt.Sprintf("%s %s free", disk.Path, hostprobe.FormatBytes(*disk.FreeBytes)))
				}
			}
		}
		line := fmt.Sprintf("  probe in %d %s", probe.Attempts, pluralWord(probe.Attempts, "attempt", "attempts"))
		if probe.Latest != nil {
			line += ", newest " + hostReportTime(probe.Latest.ProbedAt)
		}
		if len(parts) > 0 {
			line += ": " + strings.Join(parts, ", ")
		}
		if probe.FewerGPUs > 0 {
			line += fmt.Sprintf("; fewer GPUs usable than allocated in %d", probe.FewerGPUs)
		}
		fmt.Println(line)
	}
}

// hostReportTime is a report time in local time to the minute.
func hostReportTime(value string) string {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return parsed.In(time.Local).Format("2006-01-02 15:04")
}
