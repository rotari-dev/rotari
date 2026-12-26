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
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/runlineage"
)

// hostReportTextLimit is how many hosts the text lists without --all.
const hostReportTextLimit = 20

// hostReportTextFailures is how many of a host's newest failures the text
// lists; --json lists hostreport.RecentFailures.
const hostReportTextFailures = 3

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
	output, err := hostreport.Gather(jsonStore(), baseDirs, projectFilter, window, time.Now())
	for _, problem := range output.Problems {
		printWarningf("WARNING: host report left out %s", problem)
	}
	if err != nil {
		// No state directory could be read: an error, not an empty report.
		return 1
	}
	report := output.Report
	if *jsonOutput {
		return printMachineJSON(output)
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
	seen := "last seen " + hostReportTime(host.LastSeen)
	if host.LastFailed != "" {
		seen += ", last failed " + hostReportTime(host.LastFailed)
	}
	// A host flagged as a possible node issue where nothing succeeded since
	// is red on a terminal, as the Web UI marks it.
	// A Slurm node goes by its Slurm name, which --exclude takes; its own
	// name follows when it differs.
	name := jobstatus.SanitizeText(host.Host, 255)
	if host.FlaggedNow() {
		name = red(name)
	}
	if len(host.Hostnames) > 0 {
		own := make([]string, 0, len(host.Hostnames))
		for _, hostname := range host.Hostnames {
			own = append(own, jobstatus.SanitizeText(hostname, 255))
		}
		name += " (" + strings.Join(own, ", ") + ")"
	}
	fmt.Printf("%s: %s; %s\n", name, strings.Join(counts, ", "), seen)
	if len(host.Causes) > 0 {
		causes := make([]string, 0, len(host.Causes))
		for _, cause := range host.Causes {
			causes = append(causes, fmt.Sprintf("%s ×%d (last %s)", cause.Cause, cause.Count, hostReportTime(cause.Last.At)))
		}
		fmt.Printf("  causes: %s\n", strings.Join(causes, ", "))
	}
	for index, failure := range host.RecentFailures {
		if index == hostReportTextFailures {
			break
		}
		if index == 0 {
			fmt.Println("  newest failures:")
		}
		// A job name and a cause can quote text from outside rotari: one line
		// each, without control characters.
		job := failure.JobID
		if name := jobstatus.SanitizeText(failure.JobName, 120); name != "" && name != failure.JobID {
			job = name + " (" + failure.JobID + ")"
		}
		line := fmt.Sprintf("    %s %s run %s job %s: %s", hostReportTime(failure.At), failure.Project, failure.RunID, job, jobstatus.SanitizeText(failure.Cause, 200))
		if node := failure.NodeAtFinish; node != nil && node.String() != "" {
			line += "; at failure: " + node.String()
		}
		if failure.NodeIssue {
			// Its run flagged this host, as the possible node issue line says.
			line = red(line + "; possible node issue")
		}
		fmt.Println(line)
	}
	if len(host.Flags) > 0 {
		newest := host.Flags[0]
		line := fmt.Sprintf("  possible node issue in %d %s, newest %s run %s", len(host.Flags), pluralWord(len(host.Flags), "run", "runs"), newest.Project, newest.RunID)
		passed := host.ProbePassedAfterFlag
		switch {
		// The node may have recovered: no exclusion is suggested.
		case host.SucceededAfterFlag && passed != "":
			line += "; a probe has since met what the jobs failed on, last " + hostReportTime(passed)
		case host.SucceededAfterFlag:
			line += "; a job succeeded here since, last " + hostReportTime(host.LastSucceeded)
		case passed != "":
			line += "; no job succeeded here since, and the probe that passed " + hostReportTime(passed) + " did not check all they failed on"
		default:
			line += "; no job succeeded here since"
		}
		if host.FlaggedNow() {
			line = red(line)
		}
		fmt.Println(line)
		writeGPUFault(os.Stdout, "  ", newest.GPUFault)
		if host.ExcludeOption != "" && !host.SucceededAfterFlag {
			fmt.Printf("  exclude on Slurm: %s\n", host.ExcludeOption)
		}
		if host.ProbeTarget != nil && !host.ProbeTarget.HostUnconfirmed && !host.SucceededAfterFlag {
			fmt.Printf("  probe: %s\n", probeTargetHint(host.ProbeTarget.BaseDir, host.ProbeTarget.ProbeTarget))
			writeProbeNotChecked(os.Stdout, "  ", host.ProbeTarget.ProbeTarget)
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
		if probe.Checked != nil {
			fmt.Println("  " + probeChecksText(*probe.Checked))
		}
	}
}

// probeChecksText says which requirements a probe found not met, with what it
// found, and then which were met.
func probeChecksText(checks hostreport.ProbeChecks) string {
	var unmet, met []string
	for _, verdict := range checks.Requirements {
		if verdict.Met {
			met = append(met, verdict.Requirement())
		} else {
			unmet = append(unmet, verdict.String())
		}
	}
	var parts []string
	if len(unmet) > 0 {
		parts = append(parts, "NOT MET "+strings.Join(unmet, ", "))
	}
	if len(met) > 0 {
		parts = append(parts, "met "+strings.Join(met, ", "))
	}
	return "probe checks " + hostReportTime(checks.ProbedAt) + ": " + strings.Join(parts, "; ")
}

// hostReportTime is a report time in local time to the minute.
func hostReportTime(value string) string {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return parsed.In(time.Local).Format("2006-01-02 15:04")
}
