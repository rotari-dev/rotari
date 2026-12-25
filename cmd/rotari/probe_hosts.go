package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/probehosts"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/webui"
)

// cmdProbeHosts submits one round of `rotari probe` jobs, one pinned to each
// usable host of a partition or list, as a run of the state directory's
// probe-hosts project, and prints the run ID.
func cmdProbeHosts(args []string) int {
	fs := flag.NewFlagSet("probe-hosts", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	executorName := cliString(fs, "executor", "")
	var hosts, excludeHosts, executorOptions, requireFree, requireWritable, requireReadable, paths stringSliceFlag
	cliValue(fs, &hosts, "hosts")
	partition := cliString(fs, "partition", "")
	queue := cliString(fs, "queue", "")
	cliValue(fs, &excludeHosts, "exclude-hosts")
	cliValue(fs, &executorOptions, "executor-option")
	requireGPUs := cliString(fs, "require-gpus", "")
	requireCUDA := cliString(fs, "require-cuda", "")
	requireCUDAInit := cliBool(fs, "require-cuda-init", false)
	cliValue(fs, &requireFree, "require-free")
	cliValue(fs, &requireWritable, "require-writable")
	cliValue(fs, &requireReadable, "require-readable")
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
	// The configured executor, as for add; local without one.
	if *executorName == "" {
		*executorName = "local"
	}
	limit := *pendingLimit
	if !probehosts.TakesPendingLimit(*executorName) && !cliOptionSet(fs, "pending-limit") {
		limit = 0
	}
	request := probehosts.Request{
		BaseDir: baseDir, Executor: *executorName, Hosts: splitHostList(hosts), Partition: *partition, Queue: *queue, ExcludeHosts: splitHostList(excludeHosts), ExecutorOptions: executorOptions,
		Checks: probehosts.Checks{
			RequireGPUs: *requireGPUs, RequireCUDA: *requireCUDA, RequireCUDAInit: *requireCUDAInit,
			RequireFree: requireFree, RequireWritable: requireWritable, RequireReadable: requireReadable, Paths: paths,
		},
		Concurrency: *concurrency, PendingLimit: limit,
	}
	rotariPath, err := probeHostsBinary()
	if err != nil {
		printErrorf("cannot find the rotari binary the probe jobs run: %v", err)
		return 1
	}
	plan, err := probehosts.Prepare(request, rotariPath, executor.ListNodes)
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

// splitHostList is the hosts of repeated comma-separated values.
func splitHostList(values []string) []string {
	var hosts []string
	for _, value := range values {
		for _, host := range strings.Split(value, ",") {
			if host = strings.TrimSpace(host); host != "" {
				hosts = append(hosts, host)
			}
		}
	}
	return hosts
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
	switch {
	case plan.Executor == "slurm":
		fmt.Printf("At most %d at once, each removed by Slurm if not started within %s.\n", plan.Concurrency, plan.PendingLimit)
	case plan.PendingLimit != "":
		fmt.Printf("At most %d at once, each cancelled by rotari if the scheduler has not started it within %s.\n", plan.Concurrency, plan.PendingLimit)
	default:
		fmt.Printf("At most %d at once on %s, each stopped after %s.\n", plan.Concurrency, plan.Executor, plan.Timeout)
	}
	if dryRun {
		fmt.Printf("Command: %s\n", strings.Join(plan.Command, " "))
		for _, job := range plan.Jobs {
			fmt.Printf("  %s: %s\n", job.Host, strings.Join(job.ExecutorOptions, " "))
		}
	}
}

// writeProbeHostsTemplate is `rotari config --probe-hosts`: it writes the
// commented schedules template to the state directory's probe-hosts.toml,
// private to the user, or prints it with --output -. It never replaces a
// file.
func writeProbeHostsTemplate(fs *flag.FlagSet, list, notifications, launchers bool, format, output, basedir string) int {
	for _, conflict := range []struct {
		set  bool
		name string
	}{{list, "--list"}, {notifications, "--notifications"}, {launchers, "--launchers"}, {cliOptionSet(fs, "project-name"), "--project-name"}} {
		if conflict.set {
			printErrorf("--probe-hosts cannot be combined with %s; rotari reads %s only from the state directory", conflict.name, probehosts.FileName)
			return 1
		}
	}
	if format != "" && format != "toml" {
		printError("probe-hosts configuration only supports TOML")
		return 1
	}
	if output == "-" {
		_, _ = os.Stdout.Write(probehosts.Template())
		return 0
	}
	if output != "" {
		printErrorf("--probe-hosts writes %s in the state directory, which is the only place rotari reads it; choose the state directory with --basedir, or print the template with --output -", probehosts.FileName)
		return 1
	}
	baseDir, _, err := state.ResolveBaseDir(basedir)
	if err != nil {
		printErrorf("failed to resolve basedir: %v", err)
		return 1
	}
	if err := probehosts.WriteTemplate(baseDir); errors.Is(err, probehosts.ErrFileExists) {
		printErrorf("refusing to overwrite existing %s", probehosts.Path(baseDir))
		return 1
	} else if err != nil {
		printErrorf("failed to write %s: %v", probehosts.Path(baseDir), err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "Wrote %s. Add a [[schedule]], or edit them on the Web UI's Host report page, and keep rotari web running, without --allow-exec=false.\n", probehosts.Path(baseDir))
	return 0
}

// probeHostsBinary is the rotari that probe jobs run, by its absolute path,
// as a job's --require-gpus check does: rotari must be at that path on the
// hosts.
func probeHostsBinary() (string, error) {
	path, err := os.Executable()
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	return path, err
}

// startProbeHostsScheduler runs the scheduled host probes of every state
// directory the registries list, and of their startup state directories,
// until the returned stop is called; each registry's Web UI shows it.
func startProbeHostsScheduler(registries []webui.Options) (func(), error) {
	rotariPath, err := probeHostsBinary()
	if err != nil {
		return nil, fmt.Errorf("cannot find the rotari binary the probe jobs run: %w", err)
	}
	baseDirs := func() []string {
		var all []string
		for _, scope := range registries {
			listed, err := scope.ReloadBaseDirs()
			if err != nil {
				listed = scope.BaseDirs
			}
			if scope.BaseDir != "" {
				if current, err := filepath.Abs(scope.BaseDir); err == nil {
					listed = append(listed, current)
				}
			}
			for _, baseDir := range listed {
				if !slices.Contains(all, baseDir) {
					all = append(all, baseDir)
				}
			}
		}
		return all
	}
	scheduler := probehosts.NewScheduler(baseDirs, rotariPath, executor.ListNodes)
	scheduler.Logf = func(format string, args ...any) { fmt.Printf("probe-hosts: "+format+"\n", args...) }
	for index := range registries {
		registries[index].ProbeHosts = scheduler
	}
	ctx, cancel := context.WithCancel(context.Background())
	go scheduler.Run(ctx)
	return cancel, nil
}
