package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// cmdProbe reports what the calling process can use and checks the
// requirements given. It reads no configuration, basedir, or project, so it
// runs the same inside any job on any node.
func cmdProbe(args []string) int {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	requireGPUs := cliString(fs, "require-gpus", "")
	allocatedGPUs := cliString(fs, "allocated-gpus", "")
	requireCUDA := cliString(fs, "require-cuda", "")
	requireCPUs := cliString(fs, "require-cpus", "")
	requireMemory := cliString(fs, "require-memory", "")
	var requireFree, requireWritable, paths stringSliceFlag
	cliValue(fs, &requireFree, "require-free")
	cliValue(fs, &requireWritable, "require-writable")
	cliValue(fs, &paths, "path")
	timeout := cliDuration(fs, "timeout", hostprobe.DefaultTimeout)
	jsonOutput := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	if fs.NArg() > 0 {
		printError("usage: " + cliUsage("probe"))
		return 1
	}
	options, err := probeOptions(*requireGPUs, *allocatedGPUs, *requireCUDA, *requireCPUs, *requireMemory, requireFree, requireWritable, paths, *timeout)
	if err != nil {
		printErrorf("%v", err)
		return 1
	}
	report := hostprobe.Probe(context.Background(), hostprobe.SystemEnv(), options)
	recordProbe(report)
	if *jsonOutput {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			printErrorf("write report: %v", err)
			return 1
		}
	} else {
		writeProbeReport(os.Stdout, report)
	}
	for _, verdict := range report.Requirements {
		if !verdict.Met {
			fmt.Fprintln(os.Stderr, hostprobe.RequirementNotMetPrefix+" "+verdict.String())
		}
	}
	if !report.Met {
		return 1
	}
	return 0
}

// recordProbe saves the report in the attempt the probe runs in, so show and
// the Web UI give it. Saving is auxiliary to the check: when it fails, as in
// an SSH job whose job directory is on the coordinator's host, a warning says
// why and the exit code still follows the requirements alone.
func recordProbe(report hostprobe.Report) {
	jobDir := os.Getenv(envJobDir)
	if jobDir == "" {
		return
	}
	data, err := json.Marshal(report)
	if err == nil {
		_, err = state.WriteAttemptProbe(jobDir, report.ProbedAt, os.Getpid(), data)
	}
	if err != nil {
		printWarningf("WARNING: rotari probe: the report is not saved in the attempt: %v", err)
	}
}

func probeOptions(gpus, allocatedGPUs, cuda, cpus, memory string, free, writable, paths []string, timeout time.Duration) (hostprobe.Options, error) {
	var options hostprobe.Options
	workingDirectory, err := os.Getwd()
	if err != nil {
		return options, fmt.Errorf("cannot read the working directory: %w", err)
	}
	options.WorkingDirectory = workingDirectory
	if timeout <= 0 || timeout > hostprobe.MaxTimeout {
		return options, fmt.Errorf("invalid --timeout %s: want more than 0 and at most %s", timeout, hostprobe.MaxTimeout)
	}
	options.Timeout = timeout
	if options.Requirements.GPUs, err = probeCount("require-gpus", gpus); err != nil {
		return options, err
	}
	if options.Requirements.AllocatedGPUs, err = probeCount("allocated-gpus", allocatedGPUs); err != nil {
		return options, err
	}
	if options.Requirements.AllocatedGPUs != nil && options.Requirements.GPUs == nil {
		return options, fmt.Errorf("--allocated-gpus requires --require-gpus")
	}
	if cuda != "" {
		version, err := hostprobe.ParseCUDAVersion(cuda)
		if err != nil {
			return options, fmt.Errorf("invalid --require-cuda: %w", err)
		}
		options.Requirements.CUDA = &version
	}
	if options.Requirements.CPUs, err = probeCount("require-cpus", cpus); err != nil {
		return options, err
	}
	if memory != "" {
		bytes, err := model.ParseSize(memory)
		if err != nil {
			return options, fmt.Errorf("invalid --require-memory: %w", err)
		}
		options.Requirements.Memory = &bytes
	}
	for _, value := range free {
		requirement, err := model.ParseFreeRequirement(value)
		if err != nil {
			return options, fmt.Errorf("invalid --require-free: %w", err)
		}
		options.Requirements.Free = append(options.Requirements.Free, requirement)
	}
	for _, dir := range writable {
		if err := model.CheckRequirementDir(dir); err != nil {
			return options, fmt.Errorf("invalid --require-writable: %w", err)
		}
		options.Requirements.Writable = append(options.Requirements.Writable, dir)
	}
	for _, dir := range paths {
		if err := model.CheckRequirementDir(dir); err != nil {
			return options, fmt.Errorf("invalid --path: %w", err)
		}
		options.Paths = append(options.Paths, dir)
	}
	return options, nil
}

func probeCount(name, value string) (*int, error) {
	if value == "" {
		return nil, nil
	}
	count, err := strconv.Atoi(value)
	if err != nil || count < 0 || count > model.MaxRequireCount {
		return nil, fmt.Errorf("invalid --%s %q: want a whole number from 0 to %d", name, value, model.MaxRequireCount)
	}
	return &count, nil
}

// writeProbeReport prints a report for people.
func writeProbeReport(w io.Writer, report hostprobe.Report) {
	host := report.Host
	if host == "" {
		host = "unknown"
	}
	fmt.Fprintf(w, "host: %s\n", host)
	fmt.Fprintf(w, "cpus: %s\n", probeCPUText(report.CPUs))
	fmt.Fprintf(w, "memory: %s\n", probeMemoryText(report.Memory))
	fmt.Fprintf(w, "gpus: %s\n", probeGPUText(report.GPUs))
	for _, gpu := range report.GPUs.Devices {
		fmt.Fprintf(w, "  %s  %s  %s MiB  driver %s  %s\n", gpu.Index, gpu.Name, gpu.MemoryTotalMiB, gpu.DriverVersion, gpu.UUID)
	}
	fmt.Fprintln(w, "disks:")
	for _, disk := range report.Disks {
		fmt.Fprintf(w, "  %s  (%s)  %s\n", disk.Path, probeRolesText(disk.Roles), probeDiskText(disk))
	}
	if len(report.Requirements) == 0 {
		return
	}
	fmt.Fprintln(w, "requirements:")
	for _, verdict := range report.Requirements {
		mark := "ok  "
		if !verdict.Met {
			mark = "FAIL"
		}
		fmt.Fprintf(w, "  %s  %s\n", mark, verdict)
	}
}

func probeCPUText(cpus hostprobe.CPUs) string {
	text := fmt.Sprintf("%d usable", cpus.Usable)
	switch cpus.QuotaStatus {
	case hostprobe.LimitSet:
		text += ", cgroup quota " + strconv.FormatFloat(*cpus.Quota, 'f', -1, 64)
	case hostprobe.LimitUnknown:
		text += ", cgroup quota unknown (" + probeSourceProblems(cpus.Sources) + ")"
	}
	return text
}

func probeMemoryText(memory hostprobe.Memory) string {
	var parts []string
	if memory.HostTotalBytes != nil {
		parts = append(parts, hostprobe.FormatBytes(*memory.HostTotalBytes)+" host")
	} else {
		parts = append(parts, "host total unknown")
	}
	switch memory.CgroupLimitStatus {
	case hostprobe.LimitSet:
		parts = append(parts, "cgroup limit "+hostprobe.FormatBytes(*memory.CgroupLimitBytes))
	case hostprobe.LimitUnknown:
		parts = append(parts, "cgroup limit unknown")
	}
	if memory.EffectiveBytes != nil {
		parts = append(parts, hostprobe.FormatBytes(*memory.EffectiveBytes)+" usable")
	} else {
		parts = append(parts, "usable unknown ("+probeSourceProblems(memory.Sources)+")")
	}
	return strings.Join(parts, ", ")
}

func probeGPUText(gpus hostprobe.GPUs) string {
	var text string
	if gpus.Usable == nil {
		text = "unknown (" + probeSourceProblems(gpus.Sources) + ")"
	} else {
		text = fmt.Sprintf("%d usable of %d listed by nvidia-smi", *gpus.Usable, len(gpus.Devices))
	}
	if gpus.DriverCUDAVersion != nil {
		text += ", driver supports CUDA " + *gpus.DriverCUDAVersion
	}
	if gpus.CUDAVisibleDevices != nil {
		text += fmt.Sprintf(", CUDA_VISIBLE_DEVICES=%q", *gpus.CUDAVisibleDevices)
	}
	if len(gpus.DeviceFiles) > 0 {
		text += fmt.Sprintf(", %d device files", len(gpus.DeviceFiles))
	}
	return text
}

func probeSourceProblems(sources []hostprobe.Source) string {
	var problems []string
	for _, source := range sources {
		if source.Status == hostprobe.StatusOK {
			continue
		}
		problem := source.Name + " " + strings.ReplaceAll(source.Status, "_", " ")
		if source.Detail != "" {
			problem += ": " + source.Detail
		}
		problems = append(problems, problem)
	}
	return strings.Join(problems, "; ")
}

func probeRolesText(roles []string) string {
	names := map[string]string{
		hostprobe.RoleWorkingDirectory: "working directory",
		hostprobe.RoleTMPDIR:           "TMPDIR",
		hostprobe.RolePath:             "--path",
		hostprobe.RoleRequireFree:      "--require-free",
		hostprobe.RoleRequireWritable:  "--require-writable",
	}
	var text []string
	for _, role := range roles {
		text = append(text, names[role])
	}
	return strings.Join(text, ", ")
}

func probeDiskText(disk hostprobe.Disk) string {
	if disk.Status != hostprobe.StatusOK {
		return strings.ReplaceAll(disk.Status, "_", " ") + ": " + disk.Detail
	}
	text := fmt.Sprintf("%s, %s free, %d inodes free", disk.FSType, hostprobe.FormatBytes(*disk.FreeBytes), *disk.FreeInodes)
	if *disk.ReadOnly {
		text += ", read-only"
	}
	if disk.Write != nil {
		if disk.Write.Status == hostprobe.StatusOK {
			text += ", writable"
		} else {
			text += ", write " + strings.ReplaceAll(disk.Write.Status, "_", " ") + ": " + disk.Write.Detail
		}
	}
	return text
}

// probeSummaryLine gives one saved report in a line, as show -j lists it:
// when and where it ran, the GPUs it saw, and each requirement.
func probeSummaryLine(report hostprobe.Report) string {
	parts := []string{report.ProbedAt.Local().Format("2006-01-02 15:04:05"), "on " + valueOrUnknown(report.Host)}
	if report.GPUs.Usable != nil {
		gpus := fmt.Sprintf("%d GPUs usable", *report.GPUs.Usable)
		if report.GPUs.DriverCUDAVersion != nil {
			gpus += " (driver CUDA " + *report.GPUs.DriverCUDAVersion + ")"
		}
		parts = append(parts, gpus)
	} else {
		parts = append(parts, "GPUs unknown")
	}
	for _, verdict := range report.Requirements {
		mark := "ok"
		if !verdict.Met {
			mark = "FAIL"
		}
		parts = append(parts, mark+" "+verdict.String())
	}
	return strings.Join(parts, ", ")
}

func valueOrUnknown(value string) string {
	if value == "" {
		return "unknown host"
	}
	return value
}
