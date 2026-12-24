package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/probehosts"
	"github.com/rotari-dev/rotari/internal/state"
)

// cmdProbeHosts submits one round of `rotari probe` jobs, one pinned to each
// usable host of a partition or list, as a run of the state directory's
// probe-hosts project, and prints the run ID.
func cmdProbeHosts(args []string) int {
	fs := flag.NewFlagSet("probe-hosts", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	var hosts, executorOptions, requireFree, requireWritable, paths stringSliceFlag
	cliValue(fs, &hosts, "hosts")
	partition := cliString(fs, "partition", "")
	cliValue(fs, &executorOptions, "executor-option")
	requireGPUs := cliString(fs, "require-gpus", "")
	requireCUDA := cliString(fs, "require-cuda", "")
	cliValue(fs, &requireFree, "require-free")
	cliValue(fs, &requireWritable, "require-writable")
	cliValue(fs, &paths, "path")
	concurrency := cliInt(fs, "probe-concurrency", probehosts.DefaultConcurrency)
	pendingLimit := cliDuration(fs, "pending-limit", probehosts.DefaultPendingLimit)
	dryRun := cliBool(fs, "dry-run", false)
	jsonOutput := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	if fs.NArg() > 0 {
		printError("usage: " + cliUsage("probe-hosts"))
		return 1
	}
	baseDir, _, err := state.ResolveBaseDir(*basedir)
	if err != nil {
		printErrorf("failed to resolve state directory: %v", err)
		return 1
	}
	var hostList []string
	for _, value := range hosts {
		for _, host := range strings.Split(value, ",") {
			if host = strings.TrimSpace(host); host != "" {
				hostList = append(hostList, host)
			}
		}
	}
	request := probehosts.Request{
		BaseDir: baseDir, Hosts: hostList, Partition: *partition, ExecutorOptions: executorOptions,
		Checks: probehosts.Checks{
			RequireGPUs: *requireGPUs, RequireCUDA: *requireCUDA,
			RequireFree: requireFree, RequireWritable: requireWritable, Paths: paths,
		},
		Concurrency: *concurrency, PendingLimit: *pendingLimit,
	}
	// The probe jobs run this binary, by its absolute path, as a job's
	// --require-gpus check does: rotari must be at that path on the hosts.
	rotariPath, err := os.Executable()
	if err == nil {
		rotariPath, err = filepath.EvalSymlinks(rotariPath)
	}
	if err != nil {
		printErrorf("cannot find the rotari binary the probe jobs run: %v", err)
		return 1
	}
	plan, err := probehosts.Prepare(request, rotariPath, executor.SlurmNodes)
	if err != nil {
		printError(err)
		return 1
	}
	if *dryRun {
		if *jsonOutput {
			return printMachineJSON(plan)
		}
		writeProbeHostsPlan(plan, true)
		return 0
	}
	round, err := probehosts.Start(plan, rotariPath)
	for _, warning := range round.Warnings {
		fmt.Fprintln(os.Stderr, warning)
	}
	if err != nil {
		printError(err)
		return 1
	}
	if *jsonOutput {
		return printMachineJSON(round)
	}
	writeProbeHostsPlan(round.Plan, false)
	fmt.Printf("Started run %s of project %s in %s; follow it with rotari wait %s, and read the facts with rotari host-report.\n", round.RunID, round.Project, round.BaseDir, round.RunID)
	return 0
}

// writeProbeHostsPlan prints what a round probes and skips.
func writeProbeHostsPlan(plan probehosts.Plan, dryRun bool) {
	verb := "Probing"
	if dryRun {
		verb = "Would probe"
	}
	hosts := make([]string, 0, len(plan.Jobs))
	for _, job := range plan.Jobs {
		hosts = append(hosts, job.Host)
	}
	fmt.Printf("%s %d %s: %s\n", verb, len(hosts), pluralWord(len(hosts), "host", "hosts"), strings.Join(hosts, ", "))
	if len(plan.Skipped) > 0 {
		skipped := make([]string, 0, len(plan.Skipped))
		for _, host := range plan.Skipped {
			skipped = append(skipped, host.Host+" ("+host.State+")")
		}
		fmt.Printf("Skipped %d: %s\n", len(skipped), strings.Join(skipped, ", "))
	}
	fmt.Printf("At most %d at once, each removed by Slurm if not started within %s.\n", plan.Concurrency, plan.PendingLimit)
	if dryRun {
		fmt.Printf("Command: %s\n", strings.Join(plan.Command, " "))
		for _, job := range plan.Jobs {
			fmt.Printf("  %s: %s\n", job.Host, strings.Join(job.ExecutorOptions, " "))
		}
	}
}
