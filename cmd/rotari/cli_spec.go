package main

import (
	"errors"
	"flag"
	"fmt"
	"github.com/rotari-dev/rotari/internal/model"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type cliFlagSpec struct {
	Name        string
	Description string
	ValueName   string
	Values      []string
	Repeated    bool
	// CommandLineOnly keeps config files and environment variables from
	// supplying the flag, for values such as an output path or a per-job
	// setting that shares a name with a run option. cliString and cliInt
	// honor it.
	CommandLineOnly bool
}

type cliSubcommandSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type cliCommandSpec struct {
	Name        string
	Description string
	Notes       string
	Flags       []cliFlagSpec
	Subcommands []cliSubcommandSpec
	Positional  string
}

var cliShortFlagNames = map[string]string{
	"basedir":      "b",
	"project-name": "p",
	"run-id":       "r",
	"job-id":       "j",
	"executor":     "e",
}

var cliEnvironmentVariables = map[string]string{
	"basedir":                   envBaseDir,
	"project-name":              envProjectName,
	"masterdir":                 envMasterDir,
	"run-id":                    envRunID,
	"job-id":                    envJobID,
	"job-name":                  envJobName,
	"executor":                  envExecutor,
	"executor-option":           envExecutorOpts,
	"watch-dir":                 envWatchDir,
	"expect-written":            envExpectWritten,
	"disconnect-action":         envDisconnectAction,
	"run-name":                  envRunName,
	"actor":                     envActor,
	"local-concurrency":         envRunLocalConc,
	"batch-concurrency":         envRunBatchConc,
	"ssh-concurrency":           envRunSSHConc,
	"ssh-options":               envRunSSHOptions,
	"slurm-concurrency":         envRunSlurmConc,
	"slurm-options":             envRunSlurmOptions,
	"slurm-submit-interval":     envRunSlurmSubmitInterval,
	"slurm-submit-retry-limit":  envRunSlurmSubmitRetryLimit,
	"pbs-concurrency":           envRunPBSConc,
	"pbs-options":               envRunPBSOptions,
	"pbs-submit-interval":       envRunPBSSubmitInterval,
	"pbs-submit-retry-limit":    envRunPBSSubmitRetryLimit,
	"lsf-concurrency":           envRunLSFConc,
	"lsf-options":               envRunLSFOptions,
	"lsf-submit-interval":       envRunLSFSubmitInterval,
	"lsf-submit-retry-limit":    envRunLSFSubmitRetryLimit,
	"sge-concurrency":           envRunSGEConc,
	"total-concurrency":         envRunTotalConc,
	"tag-concurrency":           envRunTagConc,
	"sge-options":               envRunSGEOptions,
	"sge-submit-interval":       envRunSGESubmitInterval,
	"sge-submit-retry-limit":    envRunSGESubmitRetryLimit,
	"condor-concurrency":        envRunCondorConc,
	"condor-options":            envRunCondorOptions,
	"condor-submit-interval":    envRunCondorSubmitInterval,
	"condor-submit-retry-limit": envRunCondorSubmitRetryLimit,
	"retry":                     envRunRetry,
	"async":                     envRunAsync,
	"save-env":                  envRunSaveEnv,
	"quiet":                     envQuiet,
	"add-quiet":                 envAddQuiet,
	"copy-quiet":                envCopyQuiet,
	"change-quiet":              envChangeQuiet,
	"remove-quiet":              envRemoveQuiet,
	"reset-quiet":               envResetQuiet,
	"check-quiet":               envCheckQuiet,
	"run-quiet":                 envRunQuiet,
	"array":                     envArrayRange,
	"timeout":                   envWaitTimeout,
	"host":                      envWebHost,
	"port":                      envWebPort,
	"static-dir":                envWebStaticDir,
	"allow-control":             envWebAllowControl,
	"auth-token":                envWebAuthToken,
	"notifications":             envWebNotifications,
}

func commonCLIFlags() []cliFlagSpec {
	return []cliFlagSpec{
		{Name: "config", Description: "config file to use", ValueName: "FILE", CommandLineOnly: true},
		{Name: "basedir", Description: "state directory", ValueName: "DIR"},
		{Name: "project-name", Description: "project name", ValueName: "NAME"},
	}
}

const runCommandNotes = "Output checks: --watch-dir warns about overlapping writes after execution; it does not prevent overwrites. Run-level --expect-written warns about missing writes without changing success or retry selection; add --require-written to fail a job when one of its declared outputs is missing.\n\n" +
	"Finish hooks: run rotari config --notifications, then set argv in the [command] section of notifications.toml. The hook runs on the coordinator for selected events; hook errors do not change job/run outcomes."

var cliCommandSpecs = []cliCommandSpec{
	{
		Name:        "info",
		Description: "show the current Rotari context and active run state",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "masterdir", Description: "master registry directory", ValueName: "DIR"},
			cliFlagSpec{Name: "json", Description: "print machine-readable JSON"},
		),
	},
	{
		Name:        "init",
		Description: "write cwd workspace location defaults and create their empty, registered basedir, without a project",
		Positional:  "[BASEDIR [PROJECT]]",
	},
	{
		Name:        "config",
		Description: "generate a config file template",
		Flags: append([]cliFlagSpec{{Name: "basedir", Description: "state directory", ValueName: "DIR"}, {Name: "project-name", Description: "project name", ValueName: "NAME"}},
			cliFlagSpec{Name: "list", Description: "list existing config files"},
			cliFlagSpec{Name: "notifications", Description: "generate notifications.toml instead of command defaults", CommandLineOnly: true},
			cliFlagSpec{Name: "launchers", Description: "generate launchers.toml, the commands rotari web --allow-exec can run against artifacts, in the global config directory", CommandLineOnly: true},
			cliFlagSpec{Name: "probe-hosts", Description: "generate probe-hosts.toml, the host probes rotari web --allow-exec, on by default, runs on a schedule, in the state directory", CommandLineOnly: true},
			cliFlagSpec{Name: "format", Description: "config format: yaml, toml, or json", ValueName: "FORMAT", Values: []string{"yaml", "toml", "json"}},
			cliFlagSpec{Name: "output", Description: "output config file path", ValueName: "FILE"},
		),
	},
	{
		Name:        "check",
		Description: "check next-queue readiness and report active and interrupted runs",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "json", Description: "print machine-readable JSON"},
			cliFlagSpec{Name: "deep", Description: "check local executables and working directories"},
			cliFlagSpec{Name: "quiet", Description: "suppress success output"},
		),
		Positional: "[PROJECT]",
	},
	{
		Name:        "probe",
		Description: "report the CPUs, memory, GPUs, and disks this process can use, and fail when a requirement is not met",
		Notes:       "Run it in front of a job's command, as in rotari probe --require-gpus 1 && python train.py, to stop at once on a node that cannot run the job. It reads no configuration or project. Each requirement that is not met, or whose fact cannot be determined, prints a line starting with \"rotari probe: requirement not met:\" on stderr, and the command exits 1. Sizes are whole numbers with an optional K, M, G, T, or P suffix for powers of 1024. Only directories named by --path, --require-free, and --require-writable are write-checked; the working directory and TMPDIR are only read. Inside a job (ROTARI_JOB_DIR set), the report is also saved in the attempt, where show, the Web run page, and bugreport give it; when it cannot be saved, a warning says so and the exit code is unchanged.",
		Flags: []cliFlagSpec{
			{Name: "require-gpus", Description: "require at least N GPUs listed by nvidia-smi and left visible by CUDA_VISIBLE_DEVICES", ValueName: "N", CommandLineOnly: true},
			{Name: "allocated-gpus", Description: "the number of GPUs the scheduler allocated to the job; a --require-gpus beyond it is reported as the allocation's, the same on every node, rather than the node's (a job's wrapper passes the count it detected); requires --require-gpus", ValueName: "N", CommandLineOnly: true},
			{Name: "require-cuda", Description: "require an NVIDIA driver that supports at least this CUDA version, such as 12.1, as nvidia-smi reports it", ValueName: "VERSION", CommandLineOnly: true},
			{Name: "require-cuda-init", Description: "require that CUDA starts with at least one device, tried in a separate process through the driver's libcuda.so.1; needs python3 on PATH", CommandLineOnly: true},
			{Name: "require-cpus", Description: "require at least N usable CPUs, after the cgroup CPU quota", ValueName: "N", CommandLineOnly: true},
			{Name: "require-memory", Description: "require a memory limit of at least SIZE: the host's memory, or the cgroup limit when smaller", ValueName: "SIZE", CommandLineOnly: true},
			{Name: "require-free", Description: "require DIR to be writable with at least SIZE free; DIR is literal, without ~ or variable expansion, and absolute or relative to the working directory; may be repeated", ValueName: "DIR=SIZE", Repeated: true, CommandLineOnly: true},
			{Name: "require-writable", Description: "require that a file can be created, written, synced, and removed in DIR; may be repeated", ValueName: "DIR", Repeated: true, CommandLineOnly: true},
			{Name: "require-readable", Description: "require that the file or directory PATH can be read, a directory also searched, as a job's own --require-readable does; PATH is literal, and absolute or relative to the working directory; may be repeated", ValueName: "PATH", Repeated: true, CommandLineOnly: true},
			{Name: "path", Description: "also report DIR's file system and whether it is writable, without requiring anything; may be repeated", ValueName: "DIR", Repeated: true, CommandLineOnly: true},
			{Name: "timeout", Description: "give up on nvidia-smi, on starting CUDA, or on one directory that does not answer within this long, such as a hung network file system (default 10s, at most 10m)", ValueName: "DURATION", CommandLineOnly: true},
			{Name: "json", Description: "print the report as JSON", CommandLineOnly: true},
		},
	},
	{
		Name:        "probe-hosts",
		Description: "submit rotari probe to each usable host of Slurm partitions, PBS, LSF, or Grid Engine queues, or a list, one job pinned to each host, or with HTCondor or ssh to each listed host, or locally to this host, as a run of the state directory's probe-hosts project, and print the run ID",
		Notes:       "Each job runs this rotari binary's probe by its absolute path, so rotari must be at the same path on the hosts, as for a job's --require-gpus check. Its report is saved in the attempt, where show, the Web run page, and host-report read it. The executor is --executor, else the configured one, else local. On Slurm, hosts sinfo reports down, drained, draining, failing, powered down, not responding, or unknown are skipped and listed. Each Slurm job asks for one task, one CPU, 1G of memory, and the GPUs --require-gpus requires (one for --require-cuda or --require-cuda-init alone), with a 5-minute time limit; --executor-option adds Slurm options or replaces these defaults, but not where the job runs or how long it may wait or run. A Slurm job not started within --pending-limit of its submission is removed by Slurm (--deadline) and fails with no host, so it counts against no host. On PBS, LSF, and Grid Engine, --queue lists a queue's hosts (pbsnodes, bqueues -l with bhosts and bmgroup, qstat -f) and skips those not taking jobs; each job is pinned to its host (PBS -l select=1:host=HOST:ncpus=1:mem=1gb, LSF -m HOST -n 1, Grid Engine -q QUEUE@HOST or -l hostname=HOST) with a 5-minute limit (walltime, -W, h_rt), asks PBS (ngpus) or LSF (-gpu) for the GPUs --require-gpus requires, and is added with add --pending-limit, so rotari cancels one still queued past it. With ssh, each --hosts host gets a job whose ssh target it is; no state is checked first, so an unreachable host fails its probe; --executor-option adds ssh options, and --require-gpus checks every GPU the host has. local probes this host alone and takes no hosts or options. An ssh or local job is stopped after 5 minutes (add --timeout), and --pending-limit is not for them. --probe-concurrency is the probe-hosts project's shared limit ([concurrency.project] total in its config.toml, which each round rewrites), so rounds started together share it; jobs past it wait in rotari, not in Slurm's queue. Each job is named probe-HOST; the run is named probe-hosts and its note lists the skipped hosts.",
		Flags: []cliFlagSpec{
			{Name: "config", Description: "config file to use", ValueName: "FILE", CommandLineOnly: true},
			{Name: "basedir", Description: "state directory whose probe-hosts project records the round", ValueName: "DIR"},
			{Name: "executor", Description: "submit the probe jobs with this executor: slurm, pbs, lsf, sge, condor, ssh, or local (default: the configured executor, else local)", ValueName: "EXECUTOR", Values: executorRegistry.Names()},
			{Name: "hosts", Description: "probe these hosts; comma-separated, may be repeated; not with --partition or --queue; needed with condor and ssh", ValueName: "HOST,...", Repeated: true, CommandLineOnly: true},
			{Name: "partition", Description: "probe every usable node of these Slurm partitions, as sinfo lists them; comma-separated, a node in several submitted to the first; not with --hosts", ValueName: "PARTITION,...", CommandLineOnly: true},
			{Name: "queue", Description: "probe every usable host of these PBS, LSF, or Grid Engine queues, as pbsnodes, bqueues and bhosts, or qstat -f list them; comma-separated, a host in several submitted to the first; not with --hosts", ValueName: "QUEUE,...", CommandLineOnly: true},
			{Name: "exclude-hosts", Description: "leave these hosts out of those --partition, --queue, or --hosts lists, listed as skipped; comma-separated, may be repeated; each must be listed", ValueName: "HOST,...", Repeated: true, CommandLineOnly: true},
			{Name: "executor-option", Description: "add an option to every probe job: a Slurm option such as --account=NAME, or one replacing a default such as --mem=4G, a PBS, LSF, or Grid Engine option such as -A NAME or -l gpu=1, an HTCondor submit command such as +ProjectName=\"lab\", or an ssh option such as -oConnectTimeout=10; not where the job runs or how long; may be repeated", ValueName: "OPTION", Repeated: true, CommandLineOnly: true},
			{Name: "require-gpus", Description: "require at least N usable GPUs on each host; each job asks for N GPUs", ValueName: "N", CommandLineOnly: true},
			{Name: "require-cuda", Description: "require a driver that supports at least this CUDA version, such as 12.1; the job asks for a GPU", ValueName: "VERSION", CommandLineOnly: true},
			{Name: "require-cuda-init", Description: "require that CUDA starts on each host with at least one device, which a GPU listed by nvidia-smi does not show; the job asks for a GPU", CommandLineOnly: true},
			{Name: "require-free", Description: "require DIR to be writable with at least SIZE free on each host; may be repeated", ValueName: "DIR=SIZE", Repeated: true, CommandLineOnly: true},
			{Name: "require-writable", Description: "require that a file can be created, written, synced, and removed in DIR on each host; may be repeated", ValueName: "DIR", Repeated: true, CommandLineOnly: true},
			{Name: "require-readable", Description: "require that the file or directory PATH can be read on each host, a directory also searched; may be repeated", ValueName: "PATH", Repeated: true, CommandLineOnly: true},
			{Name: "path", Description: "also report DIR's file system and free space on each host, without requiring anything; may be repeated", ValueName: "DIR", Repeated: true, CommandLineOnly: true},
			{Name: "probe-concurrency", Description: "probe jobs of the probe-hosts project submitted or running at once (default 2)", ValueName: "N"},
			{Name: "pending-limit", Description: "remove a probe job that the scheduler has not started this long after its submission (default 10m, from 1m to 24h); not with ssh or local", ValueName: "DURATION"},
			{Name: "dry-run", Description: "list the hosts to probe and skip, and each job's command and executor options, without submitting", CommandLineOnly: true},
			{Name: "json", Description: "print the round, or with --dry-run its plan, as JSON", CommandLineOnly: true},
		},
	},
	{
		Name:        "reset",
		Description: "discard the current, not-yet-run queue",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "quiet", Description: "suppress success output"},
		),
		Positional: "[PROJECT]",
	},
	{
		Name:        "cancel",
		Description: "cancel a selected active run or its running jobs",
		Flags: append(append(commonCLIFlags(),
			cliFlagSpec{Name: "job-id", Description: "cancel a running job; may be repeated", ValueName: "ID"},
			cliFlagSpec{Name: "job-name", Description: "cancel the unfinished jobs with this name; may be repeated", ValueName: "NAME"},
			cliFlagSpec{Name: "stage", Description: "cancel the unfinished jobs of this stage", ValueName: "STAGE"},
			cliFlagSpec{Name: "matrix", Description: "cancel the unfinished jobs of this matrix", ValueName: "NAME"},
			cliFlagSpec{Name: "wait", Description: "wait until the cancel took effect: the whole run has stopped or, with a job selection, each selected job has stopped"},
			cliFlagSpec{Name: "yes", Description: "cancel the jobs that filters select without asking", CommandLineOnly: true},
		), jobControlFilterSpecs(cancelStates)...),
		Positional: "[JOB_ID|ATTEMPT_ID|RUN_ID ...]",
	},
	{
		Name:        "resubmit",
		Description: "run selected cancelled or failed jobs of an active run again in that run, give jobs not submitted yet new executor options, and with --cancel stop running ones and run them again",
		Flags: append(append(commonCLIFlags(),
			cliFlagSpec{Name: "job-id", Description: "resubmit this job; may be repeated", ValueName: "ID"},
			cliFlagSpec{Name: "job-name", Description: "resubmit the jobs with this name; may be repeated", ValueName: "NAME"},
			cliFlagSpec{Name: "stage", Description: "resubmit the jobs of this stage", ValueName: "STAGE"},
			cliFlagSpec{Name: "matrix", Description: "resubmit the jobs of this matrix", ValueName: "NAME"},
			cliFlagSpec{Name: "cancel", Description: "stop selected running or submitted jobs first, then run them again; without it they are skipped", CommandLineOnly: true},
			cliFlagSpec{Name: "dry-run", Description: "preview each job's action, command, executor and effective options without stopping or changing jobs; filters need no confirmation", CommandLineOnly: true},
			cliFlagSpec{Name: "executor-option", Description: "append this executor option after the jobs' options (their own, or else the run's) in their later attempts in this run, including the next attempt of jobs not submitted yet; when an option is then given twice, the executor decides which value takes effect: sbatch uses the last, so --executor-option=--mem=56G overrides a job's --mem=32G; may be repeated; the queue is not changed", ValueName: "OPTION", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "yes", Description: "resubmit the jobs that filters select without asking", CommandLineOnly: true},
		), jobControlFilterSpecs(resubmitStates)...),
		Positional: "[JOB_ID|ATTEMPT_ID|RUN_ID ...]",
	},
	{
		Name:        "suspend",
		Description: "suspend running jobs",
		Flags: append(append(commonCLIFlags(),
			cliFlagSpec{Name: "job-id", Description: "suspend a running job; may be repeated", ValueName: "ID"},
			cliFlagSpec{Name: "job-name", Description: "suspend the running jobs with this name; may be repeated", ValueName: "NAME"},
			cliFlagSpec{Name: "stage", Description: "suspend the running jobs of this stage", ValueName: "STAGE"},
			cliFlagSpec{Name: "matrix", Description: "suspend the running jobs of this matrix", ValueName: "NAME"},
			cliFlagSpec{Name: "yes", Description: "suspend the jobs that filters select without asking", CommandLineOnly: true},
		), jobControlFilterSpecs(signalStates)...),
		Positional: "[JOB_ID|ATTEMPT_ID|RUN_ID ...]",
	},
	{
		Name:        "resume",
		Description: "resume suspended jobs",
		Flags: append(append(commonCLIFlags(),
			cliFlagSpec{Name: "job-id", Description: "resume a suspended job; may be repeated", ValueName: "ID"},
			cliFlagSpec{Name: "job-name", Description: "resume the suspended jobs with this name; may be repeated", ValueName: "NAME"},
			cliFlagSpec{Name: "stage", Description: "resume the suspended jobs of this stage", ValueName: "STAGE"},
			cliFlagSpec{Name: "matrix", Description: "resume the suspended jobs of this matrix", ValueName: "NAME"},
			cliFlagSpec{Name: "yes", Description: "resume the jobs that filters select without asking", CommandLineOnly: true},
		), jobControlFilterSpecs(signalStates)...),
		Positional: "[JOB_ID|ATTEMPT_ID|RUN_ID ...]",
	},
	{
		Name:        "delete",
		Description: "delete saved run history",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "run to delete", ValueName: "ID"},
			cliFlagSpec{Name: "all", Description: "delete every run of the project", CommandLineOnly: true},
			cliFlagSpec{Name: "project", Description: "delete the whole project named by --project-name: its queue, runs, project configuration, and workflow definition, which ends its schedule", CommandLineOnly: true},
		),
		Positional: "[RUN_ID]",
	},
	{
		Name:        "gc",
		Description: "find and remove orphan run registry entries",
		Flags: []cliFlagSpec{
			{Name: "config", Description: "config file to use", ValueName: "FILE", CommandLineOnly: true},
			{Name: "masterdir", Description: "master registry directory", ValueName: "DIR"},
			{Name: "dry-run", Description: "list the orphan entries without removing them", CommandLineOnly: true},
		},
		Positional: "[MASTERDIR]",
	},
	{
		Name:        "unlock",
		Description: "recover an interrupted run after assessing its coordinator and managed executions",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "select the interrupted run to recover and verify it against project state", ValueName: "ID"},
			cliFlagSpec{Name: "assume-stopped", Description: "explicitly attest that unverifiable coordinator and managed executions stopped; required for unknown execution evidence; never overrides verified live ownership or execution", CommandLineOnly: true},
			cliFlagSpec{Name: "dry-run", Description: "change nothing; print whether unlock may recover the run, whether it would finalize or release it, and the evidence about its coordinator and jobs; run it before unlock", CommandLineOnly: true},
			cliFlagSpec{Name: "json", Description: "print recovery assessment and refusal codes as JSON", CommandLineOnly: true}),
		Positional: "[PROJECT]",
	},
	{
		Name:        "continue",
		Description: "continue an interrupted run under a new coordinator without resubmitting its active jobs",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "select the interrupted run to continue", ValueName: "ID"},
			cliFlagSpec{Name: "assume-stopped", Description: "attest that an unverifiable coordinator has stopped; never overrides a live coordinator", CommandLineOnly: true},
			cliFlagSpec{Name: "accept-environment-change", Description: "allow new jobs to use a changed coordinator environment, recording the changed variable names", CommandLineOnly: true},
			cliFlagSpec{Name: "dry-run", Description: "show what would be retained, imported, monitored, and dispatched without changing the run", CommandLineOnly: true},
			cliFlagSpec{Name: "json", Description: "print machine-readable continuation assessment or run state", CommandLineOnly: true},
			cliFlagSpec{Name: "async", Description: "continue in the background without following progress"},
			cliFlagSpec{Name: "all", Description: "continue, in the background, every interrupted run that needs no attestation, of every registered state directory or of --basedir, and say why the others are left; not with a run ID, --project-name, --assume-stopped, or --accept-environment-change", CommandLineOnly: true},
		),
		Positional: "[RUN_ID]",
	},
	{
		Name:        "change",
		Description: "change queued jobs, or with --run-id the jobs of that run, which replace the queue first; a command after the options replaces the jobs' command; put -- before it when combining with other edits",
		Flags: append(append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "first replace the queue with this run's jobs, then change them", ValueName: "ID"},
			cliFlagSpec{Name: "job-id", Description: "target job ID", ValueName: "ID"},
			cliFlagSpec{Name: "job-name", Description: "target job name", ValueName: "NAME"},
			cliFlagSpec{Name: "stage", Description: "change every job in a stage", ValueName: "STAGE"},
			cliFlagSpec{Name: "matrix", Description: "change every job of a matrix, named by its base job name", ValueName: "NAME"},
			cliFlagSpec{Name: "all", Description: "change every job", CommandLineOnly: true},
			cliFlagSpec{Name: "executor", Description: "replace job executor", ValueName: "EXECUTOR", Values: executorRegistry.Names(), CommandLineOnly: true},
			cliFlagSpec{Name: "executor-option", Description: "replace the whole list of executor options (to change one, use --set-executor-option); each value is split into words by shell quoting rules; may be repeated", ValueName: "OPTION", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "set-executor-option", Description: "set one of the jobs' own executor options, given as one --NAME=VALUE word such as --mem=56G, keeping the others: each word giving --NAME a value with = is replaced, and the option is appended when none does; an error for a job without executor options of its own or with one giving --NAME without =; short forms such as -p are not matched; may be repeated; not with --executor-option, --clear-executor-options, or --profile", ValueName: "--NAME=VALUE", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-executor-options", Description: "clear executor options", CommandLineOnly: true},
			cliFlagSpec{Name: "profile", Description: "replace the jobs' executor and executor options with those of this executor profile, a [profiles.NAME] config table; not with --executor, --executor-option, --set-executor-option, or --clear-executor-options", ValueName: "NAME", CommandLineOnly: true},
			cliFlagSpec{Name: "working-directory", Description: "working directory for the job; by default, the directory where rotari run or retry is started", ValueName: "DIR", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-working-directory", Description: "clear the job working directory", CommandLineOnly: true},
			cliFlagSpec{Name: "env", Description: "replace job environment variables; may be repeated", ValueName: "KEY=VALUE", CommandLineOnly: true},
			cliFlagSpec{Name: "set-env", Description: "add or replace one job environment variable without changing other variables; may be repeated; not with --env or --clear-env", ValueName: "KEY=VALUE", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-env", Description: "clear job environment variables", CommandLineOnly: true},
			cliFlagSpec{Name: "set-job-name", Description: "replace job name", ValueName: "NAME", CommandLineOnly: true},
			cliFlagSpec{Name: "depends-on", Description: "replace prerequisites, each a job, stage, array, or matrix name or a job ID; may be repeated", ValueName: "NAME|ID", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-depends-on", Description: "clear prerequisites", CommandLineOnly: true},
			cliFlagSpec{Name: "depends-on-finished", Description: "replace prerequisites that only need to finish, whatever their result, each a name or a job ID; may be repeated", ValueName: "NAME|ID", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-depends-on-finished", Description: "clear prerequisites that only need to finish", CommandLineOnly: true},
			cliFlagSpec{Name: "depends-on-task", Description: "replace the arrays or matrices whose counterpart tasks must succeed first (see add --depends-on-task); may be repeated", ValueName: "NAME", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-depends-on-task", Description: "clear task dependencies whose counterparts must succeed", CommandLineOnly: true},
			cliFlagSpec{Name: "depends-on-task-finished", Description: "replace the arrays or matrices whose counterpart tasks must finish first, whatever their result; may be repeated", ValueName: "NAME", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-depends-on-task-finished", Description: "clear task dependencies whose counterparts only need to finish", CommandLineOnly: true},
			cliFlagSpec{Name: "artifact", Description: "replace the declared artifact paths (see add --artifact); may be repeated", ValueName: "PATH", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-artifacts", Description: "clear the declared artifact paths", CommandLineOnly: true},
			cliFlagSpec{Name: "expect-written", Description: "replace per-job output patterns that warn when missing; may be repeated", ValueName: "PATTERN", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-expect-written", Description: "clear per-job warning-only output patterns", CommandLineOnly: true},
			cliFlagSpec{Name: "require-written", Description: "replace per-job output patterns that fail the job when missing; may be repeated", ValueName: "PATTERN", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-require-written", Description: "clear per-job required output patterns", CommandLineOnly: true},
			cliFlagSpec{Name: "require-readable", Description: "replace the paths that must be readable on the node before the job's command starts; may be repeated", ValueName: "PATH", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-require-readable", Description: "clear the paths that must be readable before the job's command starts", CommandLineOnly: true},
			cliFlagSpec{Name: "require-gpus", Description: "replace the GPU count rotari probe checks on the node before the job's command starts (see add --require-gpus)", ValueName: "N", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-require-gpus", Description: "remove the GPU count checked before the job's command starts", CommandLineOnly: true},
			cliFlagSpec{Name: "require-free", Description: "replace the directories and free space rotari probe checks on the node before the job's command starts (see add --require-free); may be repeated", ValueName: "DIR=SIZE", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-require-free", Description: "remove the free space checked before the job's command starts", CommandLineOnly: true},
			cliFlagSpec{Name: "tag", Description: "set or replace one KEY=VALUE tag (see add --tag), keeping the job's other tags; may be repeated", ValueName: "KEY=VALUE", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-tag", Description: "remove the tag with this key; may be repeated", ValueName: "KEY", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "assume-gpus", Description: "replace the fallback GPU count (see add --assume-gpus)", ValueName: "N", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-assume-gpus", Description: "remove the fallback GPU count", CommandLineOnly: true},
			cliFlagSpec{Name: "assume-cpus", Description: "replace the fallback CPU count (see add --assume-cpus)", ValueName: "N", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-assume-cpus", Description: "remove the fallback CPU count", CommandLineOnly: true},
			cliFlagSpec{Name: "timeout", Description: "replace the job timeout, such as 90m or 2h", ValueName: "DURATION", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-timeout", Description: "remove the job timeout", CommandLineOnly: true},
			cliFlagSpec{Name: "pending-limit", Description: "replace the job's pending limit, such as 30m (see add --pending-limit)", ValueName: "DURATION", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-pending-limit", Description: "remove the job's pending limit", CommandLineOnly: true},
			cliFlagSpec{Name: "retry", Description: "replace the job's retry limit; 0 disables retries", ValueName: "N", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-retry", Description: "use the run's --retry limit for the job again and remove its retry delay settings", CommandLineOnly: true},
			cliFlagSpec{Name: "retry-delay", Description: "replace the wait before the job's first retry, such as 30s", ValueName: "DURATION", CommandLineOnly: true},
			cliFlagSpec{Name: "retry-backoff", Description: "replace the factor applied to the retry delay for each further retry", ValueName: "FACTOR", CommandLineOnly: true},
			cliFlagSpec{Name: "retry-max-delay", Description: "replace the upper limit of the retry delay", ValueName: "DURATION", CommandLineOnly: true},
			cliFlagSpec{Name: "retry-on", Description: "replace the job's retry-on conditions: retry only failures matching one of them (exit:N[,N...], kind:KIND, or cause:NAME); may be repeated", ValueName: "CONDITION", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "no-retry-on", Description: "replace the job's no-retry-on conditions: never retry failures matching one of them (exit:N[,N...], kind:KIND, or cause:NAME); may be repeated", ValueName: "CONDITION", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-retry-on", Description: "remove the job's retry-on and no-retry-on conditions, so the run's apply again", CommandLineOnly: true},
			cliFlagSpec{Name: "array-concurrency", Description: "replace the array's limit on tasks running at once", ValueName: "N", CommandLineOnly: true},
			cliFlagSpec{Name: "clear-array-concurrency", Description: "remove the array's limit on tasks running at once", CommandLineOnly: true},
			cliFlagSpec{Name: "status", Description: "mark the job with a status that result filters of the next run read in place of its recorded result", ValueName: "STATUS", Values: []string{"success", "failed", "cancelled", "unfinished"}, CommandLineOnly: true},
			cliFlagSpec{Name: "clear-status", Description: "remove the job's status mark", CommandLineOnly: true},
			cliFlagSpec{Name: "quiet", Description: "suppress success output"},
		), jobFilterFlagSpecs(definitionJobFilters)...),
		Positional: "<command ...>",
	},
	{
		Name:        "export",
		Description: "export the current queue or saved runs as a workflow manifest",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "run ID to export; may be repeated", ValueName: "ID", Repeated: true},
			cliFlagSpec{Name: "format", Description: "manifest format: yaml, toml, or json", ValueName: "FORMAT", Values: []string{"yaml", "toml", "json"}},
			cliFlagSpec{Name: "template", Description: "print a starter workflow manifest"},
			cliFlagSpec{Name: "output", Description: "write the workflow manifest to a file", ValueName: "FILE", CommandLineOnly: true},
		),
		Positional: "[TARGET] [FILE]",
	},
	{
		Name:        "import",
		Description: "validate and replace a queue from a workflow manifest",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "overwrite", Description: "replace a non-empty queue"},
			cliFlagSpec{Name: "json", Description: "print the import plan as JSON"},
		),
		Positional: "FILE [PROJECT]",
	},
	{
		Name:        "remove",
		Description: "remove queued jobs, or with --run-id jobs of that run, which replace the queue first",
		Flags: append(append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "first replace the queue with this run's jobs, then remove from them", ValueName: "ID"},
			cliFlagSpec{Name: "job-id", Description: "remove a job; may be repeated", ValueName: "ID"},
			cliFlagSpec{Name: "job-name", Description: "remove a job by name", ValueName: "NAME"},
			cliFlagSpec{Name: "stage", Description: "remove every job in a stage", ValueName: "STAGE"},
			cliFlagSpec{Name: "matrix", Description: "remove every job of a matrix, named by its base job name", ValueName: "NAME"},
			cliFlagSpec{Name: "all", Description: "remove every job", CommandLineOnly: true},
			cliFlagSpec{Name: "quiet", Description: "suppress success output"},
		), jobFilterFlagSpecs(definitionJobFilters)...),
		Positional: "[JOB_ID ...]",
	},
	{
		Name:        "basedirs",
		Description: "list state directories known to the master registry, or create an empty one",
		Flags:       []cliFlagSpec{{Name: "masterdir", Description: "master registry directory", ValueName: "DIR"}},
		Subcommands: []cliSubcommandSpec{
			{Name: "list", Description: "list the known state directories (the default)"},
			{Name: "create", Description: "create an empty state directory at PATH, without a project, and register it; an existing state directory is registered, and any other non-empty directory is refused"},
		},
		Positional: "[PATH]",
	},
	{
		Name:        "projects",
		Description: "list projects across known state directories",
		Flags:       []cliFlagSpec{{Name: "basedir", Description: "limit the listing to this state directory", ValueName: "DIR"}, {Name: "masterdir", Description: "master registry directory", ValueName: "DIR"}},
	},
	{
		Name:        "runs",
		Description: "list active runs and recently finished runs across known state directories",
		Flags: append(append(commonCLIFlags(),
			cliFlagSpec{Name: "masterdir", Description: "master registry directory", ValueName: "DIR"},
			cliFlagSpec{Name: "since", Description: "include finished runs in this time window (default 1d), such as 24h or 7d; active or interrupted runs are always included; lifecycle filters narrow the results", ValueName: "DURATION"},
			cliFlagSpec{Name: "json", Description: "print machine-readable JSON"},
		), runLifecycleFilterSpecs()...),
		Positional: "[PROJECT]",
	},
	{
		Name:        "notifications",
		Description: "list the notifications runs recorded for the Web inbox across known state directories, without marking them read",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "masterdir", Description: "master registry directory", ValueName: "DIR"},
			cliFlagSpec{Name: "since", Description: "include notifications recorded in this time window (default 1d), such as 24h or 7d; notifications are kept for 10 days", ValueName: "DURATION"},
			cliFlagSpec{Name: "unread", Description: "list only notifications the Web inbox has not marked read"},
			cliFlagSpec{Name: "json", Description: "print machine-readable JSON"},
		),
		Positional: "[PROJECT]",
	},
	{
		Name:        "show",
		Description: "show details for a project, run, job, or attempt",
		Flags: append(append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "run ID or latest", ValueName: "ID"},
			cliFlagSpec{Name: "queue", Description: "show the current queue even when a run is selected"},
			cliFlagSpec{Name: "job-id", Description: "job ID", ValueName: "ID"},
			cliFlagSpec{Name: "job-name", Description: "job name", ValueName: "NAME"},
			cliFlagSpec{Name: "failed", Description: "short form of --filter-failed"},
			cliFlagSpec{Name: "unfinished", Description: "short form of --filter-unfinished"},
			cliFlagSpec{Name: "success", Description: "short form of --filter-success"},
			cliFlagSpec{Name: "stage", Description: "show jobs in this stage only", ValueName: "NAME"},
			cliFlagSpec{Name: "matrix", Description: "show jobs of this matrix only, named by its base job name", ValueName: "NAME"},
			cliFlagSpec{Name: "logs", Description: "print output logs for all jobs"},
			cliFlagSpec{Name: "failed-logs", Description: "print output logs for failed jobs"},
			cliFlagSpec{Name: "no-logs", Description: "show one job or attempt's details without logs or automatic following"},
			cliFlagSpec{Name: "log-only", Description: "print only the log of one job or attempt, unchanged, for a pipe or a file; with --stream or --tail, that part of it", CommandLineOnly: true},
			cliFlagSpec{Name: "stream", Description: "show both streams or select stdout/stderr", ValueName: "STREAM"},
			cliFlagSpec{Name: "tail", Description: "print only the last N lines of each log, with --logs, --failed-logs, --log-only, or a job's output", ValueName: "N"},
			cliFlagSpec{Name: "follow", Description: "follow one selected log stream until the run completes"},
			cliFlagSpec{Name: "no-pager", Description: "print logs directly instead of using a pager"},
			cliFlagSpec{Name: "json", Description: "print machine-readable JSON for a run"},
			cliFlagSpec{Name: "report", Description: "print a Markdown report: notes, a job table, and each job's evidence"},
			cliFlagSpec{Name: "artifacts", Description: "list every artifact candidate of one job attempt instead of its logs"},
			cliFlagSpec{Name: "wide", Description: "print the run or queue table in full: attempt IDs, submit times, expanded dependencies, whole commands, and the columns that are the same for every job"},
		), jobFilterFlagSpecs(queueRunJobFilters)...),
		Positional: "[SELECTOR]",
	},
	{
		Name:        "notes",
		Description: "keep notes in Markdown on Web UI pages, runs, and job attempts: why a run was made, or what its results showed",
		Flags: []cliFlagSpec{
			{Name: "config", Description: "config file to use", ValueName: "FILE", CommandLineOnly: true},
			{Name: "basedir", Description: "state directory", ValueName: "DIR"},
			{Name: "project-name", Description: "with add, put the note on the project's page, project/NAME, when --page is not given", ValueName: "NAME"},
			{Name: "page", Description: "the Web UI page, such as /, project/NAME, or project/NAME/run/RUN_ID, or a run ID, or an attempt ID for the notes on that attempt: with list, only its notes; with add, where the note goes (without it, the project's page when a project name is given, or else /); with the others, look for the note only there (needed when its ID is on more than one page)", ValueName: "PAGE", CommandLineOnly: true},
			{Name: "title", Description: "with add and update, the note's title, one line; empty for none", ValueName: "TITLE", CommandLineOnly: true},
			{Name: "from", Description: "with add and update, copy in a file, such as a report in Markdown, HTML, or PDF, or a directory of pages entered at index.html or index.md, with the images and other files they name; the Web UI opens the copy, which later changes to PATH do not reach. Hidden files are left out, and at most 2000 files and 50 MiB are taken. TEXT may then be left out", ValueName: "PATH", CommandLineOnly: true},
			{Name: "url", Description: "with add and update, link the note to a page elsewhere, such as a tracker's (http or https); cannot be combined with --from. TEXT may then be left out", ValueName: "URL", CommandLineOnly: true},
			{Name: "app", Description: "with add and update, have the note hold an app: the command after --, which serves pages over HTTP on 127.0.0.1 at the port in ROTARI_LAUNCHER_PORT. The Web UI shows the command and runs it in DIR when a person presses Start app, if rotari web has --allow-exec and no other user can write DIR. Nothing is copied. Cannot be combined with --from or --url. TEXT goes before -- and may be left out", ValueName: "DIR", CommandLineOnly: true},
			{Name: "revision", Description: "with show, print what the note said at revision N, counted from 1, instead of now", ValueName: "N", CommandLineOnly: true},
			{Name: "search", Description: "with list, only the notes whose title or text contains every word of TEXT, ignoring case", ValueName: "TEXT", CommandLineOnly: true},
			{Name: "all-basedirs", Description: "with list, the notes of every known state directory (the registered ones and the default one), each under its path; cannot be combined with --basedir", CommandLineOnly: true},
			{Name: "json", Description: "print JSON: with list, the pages and their notes; with the others, the note as saved (with remove, as it was), its page, and its basedir"},
		},
		Subcommands: []cliSubcommandSpec{
			{Name: "list", Description: "list the notes of every page, or of one page, read-only"},
			{Name: "show", Description: "print the note with ID, and where the files of its document are; --json adds every earlier revision"},
			{Name: "add", Description: "put a note with TEXT, a document (--from), a link (--url), or an app (--app) on a page, a run, or an attempt"},
			{Name: "update", Description: "replace the text, the title, the document, the link, or the app of the note with ID; what it said stays readable with show --revision"},
			{Name: "append", Description: "add TEXT on a new line to the note with ID"},
			{Name: "remove", Description: "take the note with ID off its page; its record stays in the notes file"},
		},
		Positional: "[TEXT | ID [TEXT]] [-- COMMAND]",
	},
	{
		Name:        "stickies",
		Description: "keep sticky notes on Web UI pages: a word for whoever opens the page next",
		Flags: []cliFlagSpec{
			{Name: "config", Description: "config file to use", ValueName: "FILE", CommandLineOnly: true},
			{Name: "basedir", Description: "state directory", ValueName: "DIR"},
			{Name: "project-name", Description: "with add, put the note on the project's page, project/NAME, when --page is not given", ValueName: "NAME"},
			{Name: "page", Description: "the Web UI page, such as /, project/NAME, or project/NAME/run/RUN_ID, or a run ID or an attempt ID for the run's page: with list, only its notes; with add, where the note goes (without it, the project's page when a project name is given, or else /); with the others, look for the note only there (needed when its ID is on more than one page)", ValueName: "PAGE", CommandLineOnly: true},
			{Name: "search", Description: "with list, only the notes whose text contains every word of TEXT, ignoring case", ValueName: "TEXT", CommandLineOnly: true},
			{Name: "all-basedirs", Description: "with list, the notes of every known state directory (the registered ones and the default one), each under its path; cannot be combined with --basedir", CommandLineOnly: true},
			{Name: "json", Description: "print JSON: with list, the pages and their notes; with the others, the note as saved (with remove, as it was), its page, and its basedir"},
			{Name: "notify", Description: "with add, also put the note in the Web inbox as a notification", CommandLineOnly: true},
		},
		Subcommands: []cliSubcommandSpec{
			{Name: "list", Description: "list the notes of every page, or of one page, read-only"},
			{Name: "show", Description: "print the note with ID"},
			{Name: "add", Description: "put a note with TEXT on a page, after the notes already there"},
			{Name: "update", Description: "replace the text of the note with ID"},
			{Name: "append", Description: "add TEXT on a new line to the note with ID"},
			{Name: "remove", Description: "delete the note with ID"},
		},
		Positional: "[TEXT | ID [TEXT]]",
	},
	{
		Name:        "status",
		Description: "list every recorded run in this state directory, without modifying state",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "show only this run", ValueName: "ID", CommandLineOnly: true},
			cliFlagSpec{Name: "json", Description: "print machine-readable run and attempt states", CommandLineOnly: true}),
		Positional: "[PROJECT]",
	},
	{
		Name:        "lineage",
		Description: "list runs, summarize one run, or compare two runs",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "run to summarize or compare instead of positional IDs; may be repeated", ValueName: "ID", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "latest", Description: "follow each job of the one given run through later retries, copies, and runs that added it again by name, and show its newest run, job ID, and status there", CommandLineOnly: true},
			cliFlagSpec{Name: "json", Description: "print the lineage, summary, or comparison as JSON"},
		),
		Positional: "[RUN_ID ...]",
	},
	{
		Name:        "jobs",
		Description: "list running and recently finished jobs across known state directories",
		Flags:       jobsCommandFlags(),
		Positional:  "[PROJECT]",
	},
	{
		Name:        "host-report",
		Description: "summarize per host how job attempts across known state directories ended there, with possible node issues and probe facts; what jobs saw, not the hosts' current state",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "masterdir", Description: "master registry directory", ValueName: "DIR"},
			cliFlagSpec{Name: "since", Description: "include attempts last seen within this duration (default 7d), such as 24h or 30d; running attempts are always included", ValueName: "DURATION"},
			cliFlagSpec{Name: "all", Description: "list every host in the text report, not only the first 20; --json always lists every host", CommandLineOnly: true},
			cliFlagSpec{Name: "json", Description: "print machine-readable JSON"},
		),
		Positional: "[PROJECT]",
	},
	{
		Name:        "usage",
		Description: "summarize wall time and allocated CPU/GPU resource-hours across job attempts, with optional duration estimates by script",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "masterdir", Description: "master registry directory", ValueName: "DIR"},
			cliFlagSpec{Name: "by", Description: "group by a tag key, project, script, stage, job-name, run-id, or job-id; may be repeated", ValueName: "KEY", Repeated: true},
			cliFlagSpec{Name: "since", Description: "include attempts started within this window (default 30d), such as 24h or 7d", ValueName: "DURATION"},
			cliFlagSpec{Name: "run-id", Description: "limit usage to one run (requires a project); without --since, include the whole run", ValueName: "ID", CommandLineOnly: true},
			cliFlagSpec{Name: "success", Description: "include only successful attempts", CommandLineOnly: true},
			cliFlagSpec{Name: "estimate", Description: "estimate median, range, sample count, and match level for each script using successful attempts of the last 90 days", CommandLineOnly: true},
			cliFlagSpec{Name: "attempts", Description: "also list each group's attempts with run, job, start, wall time, CPU/GPU counts, resource-hours, and outcome", CommandLineOnly: true},
			cliFlagSpec{Name: "json", Description: "print machine-readable JSON"},
		),
		Positional: "[PROJECT]",
	},
	{
		Name:        "wait",
		Description: "wait for selected runs; a project snapshots its currently active runs",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "disconnect-action", Description: "when the wait client is killed or its terminal closes, detach or cancel selected runs (default detach); Ctrl-D or the end of terminal input always detaches", ValueName: "ACTION", Values: []string{"detach", "cancel"}},
			cliFlagSpec{Name: "run-id", Description: "run ID; may be repeated", ValueName: "ID"},
			cliFlagSpec{Name: "timeout", Description: "maximum wait duration", ValueName: "DURATION"},
			cliFlagSpec{Name: "until-failure", Description: "return as soon as a job of the run has failed with no retry left, without waiting for the rest"},
			cliFlagSpec{Name: "any", Description: "return as soon as one selected run ends, like a shell's wait -n, and name the runs still running, which continue", CommandLineOnly: true},
			cliFlagSpec{Name: "json", Description: "print each completed run as one JSON object"},
			cliFlagSpec{Name: "quiet", Description: "suppress normal progress and completion output; keep failure diagnostics and JSON results"},
			cliFlagSpec{Name: "all", Description: "without a selector, wait for every active run in the basedir, not only those started from this shell"},
		),
		Positional: "[PROJECT_OR_RUN_NAME_OR_RUN_ID ...]",
	},
	{
		Name:        "add",
		Description: "add a command to a queue",
		Notes:       "Missing environment keys: add automatically warns when explicit --env keys used for the same script last time are omitted. It does not infer required variables from the script; validate them in the script.\n\nOutput checks and finish hooks: see rotari run --help.",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "executor", Description: "job executor", ValueName: "EXECUTOR", Values: executorRegistry.Names()},
			cliFlagSpec{Name: "executor-option", Description: "option passed to the executor (sbatch/qsub/bsub/condor_submit/ssh); each value is split into words by shell quoting rules; replaces the run's executor options for this job; may be repeated", ValueName: "OPTION"},
			cliFlagSpec{Name: "profile", Description: "executor profile, a [profiles.NAME] config table: the jobs get its executor and executor options as if given with --executor and --executor-option, in place of configured ones, and --executor-option values are appended; not with --executor; an empty NAME uses no profile", ValueName: "NAME"},
			cliFlagSpec{Name: "output", Description: "stdout destination; stderr also goes here unless --error is specified; may be repeated", ValueName: "FILE", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "error", Description: "stderr destination; defaults to --output destinations; may be repeated", ValueName: "FILE", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "artifact", Description: "a file or directory the job writes or reads, recorded as an artifact candidate of each attempt besides the paths found statically in the job definition, which misses paths built at runtime; $ROTARI_ARRAY_TASK_ID, $ROTARI_JOB_DIR, and the job's --env and matrix variables expand; may be repeated", ValueName: "PATH", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "expect-written", Description: "warn when this job does not write a file matching the pattern, which may use the job's --env and matrix variables, $ROTARI_ARRAY_TASK_ID, and $ROTARI_JOB_DIR; may be repeated", ValueName: "PATTERN", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "require-written", Description: "fail this job when it does not write a file matching the pattern, which may use the job's --env and matrix variables, $ROTARI_ARRAY_TASK_ID, and $ROTARI_JOB_DIR; may be repeated", ValueName: "PATTERN", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "require-readable", Description: "fail this job before its command starts when PATH is not readable on the node it runs on (a directory must also be searchable); PATH is literal, without ~ or variable expansion, and absolute or relative to the job's working directory; may be repeated", ValueName: "PATH", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "require-gpus", Description: "fail this job before its command starts unless rotari probe finds at least N GPUs its process can use on the node, 0 to 100000 (see rotari probe; needs this rotari binary at the same path on the node); a profile's value is replaced; not part of the job's definition", ValueName: "N", CommandLineOnly: true},
			cliFlagSpec{Name: "require-free", Description: "fail this job before its command starts unless rotari probe finds DIR writable with at least SIZE free on the node, such as /scratch=50G (K, M, G, T, P are powers of 1024; DIR is literal and absolute or relative to the job's working directory; needs this rotari binary at the same path on the node); may be repeated, once per DIR; replaces a profile's entry for the same DIR; not part of the job's definition", ValueName: "DIR=SIZE", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "log-mode", Description: "internal log mode", ValueName: "MODE", Values: []string{"merge", "separate"}, CommandLineOnly: true},
			cliFlagSpec{Name: "open-mode", Description: "external output file mode", ValueName: "MODE", Values: []string{"append", "truncate"}, CommandLineOnly: true},
			cliFlagSpec{Name: "working-directory", Description: "working directory for the job; by default, the directory where rotari run or retry is started", ValueName: "DIR"},
			cliFlagSpec{Name: "env", Description: "environment variable for the job; may be repeated", ValueName: "KEY=VALUE"},
			cliFlagSpec{Name: "job-name", Description: "job name label", ValueName: "NAME"},
			cliFlagSpec{Name: "stage", Description: "stage that contains the job", ValueName: "NAME"},
			cliFlagSpec{Name: "tag", Description: "a KEY=VALUE tag on the job, shown by show and selected by --filter-tag; KEY is up to 64 letters, digits, '_', '-', or '.'; not part of the job's definition, so --filter-changed ignores it; may be repeated", ValueName: "KEY=VALUE", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "assume-gpus", Description: "fallback GPU count if the wrapper cannot detect one, 0 to 100000; does not reserve GPUs; detected counts take precedence; the job sees the resolved count as ROTARI_GPU_COUNT; not part of the job's definition, so --filter-changed ignores it", ValueName: "N", CommandLineOnly: true},
			cliFlagSpec{Name: "assume-cpus", Description: "fallback CPU core count if the wrapper cannot detect one, 1 to 100000; does not reserve CPUs; detected counts take precedence; the job sees the resolved count as ROTARI_CPU_COUNT; not part of the job's definition, so --filter-changed ignores it", ValueName: "N", CommandLineOnly: true},
			cliFlagSpec{Name: "depends-on", Description: "a prerequisite that must succeed first: the name of a job, stage, array, or matrix, or a job ID (an array's ID stands for all its tasks); may be repeated", ValueName: "NAME|ID"},
			cliFlagSpec{Name: "depends-on-finished", Description: "a prerequisite, by name or job ID, that must finish first, whatever its result; may be repeated", ValueName: "NAME|ID"},
			cliFlagSpec{Name: "depends-on-task", Description: "name of an array or matrix: each task of this array, or member of this matrix, waits only for its counterparts there to succeed (the same task ID, the same values of shared matrix keys); may be repeated", ValueName: "NAME"},
			cliFlagSpec{Name: "depends-on-task-finished", Description: "like --depends-on-task, but the counterparts only need to finish, whatever their result; may be repeated", ValueName: "NAME"},
			cliFlagSpec{Name: "timeout", Description: "stop the job this long after it starts, such as 90m or 2h; it then fails with exit code 124", ValueName: "DURATION", CommandLineOnly: true},
			cliFlagSpec{Name: "pending-limit", Description: "cancel the job if the scheduler has not started it this long after rotari submitted it, such as 30m (1m to 720h); it then fails as not started, on no host; needs the job's own slurm, pbs, lsf, sge, or condor executor (-e, a profile, or the configured one); time waiting in rotari, such as for a concurrency limit, does not count", ValueName: "DURATION", CommandLineOnly: true},
			cliFlagSpec{Name: "retry", Description: "retry the job up to N times when it fails, instead of the run's --retry; 0 disables retries", ValueName: "N", CommandLineOnly: true},
			cliFlagSpec{Name: "retry-delay", Description: "wait this long before the job's first retry, such as 30s; retries are immediate by default", ValueName: "DURATION"},
			cliFlagSpec{Name: "retry-backoff", Description: "multiply the retry delay by this factor for each further retry, such as 2", ValueName: "FACTOR"},
			cliFlagSpec{Name: "retry-max-delay", Description: "upper limit of the retry delay, such as 10m", ValueName: "DURATION"},
			cliFlagSpec{Name: "retry-on", Description: "retry only failures matching one of these conditions: exit:N[,N...], kind:KIND, or cause:NAME; replaces the run's conditions for this job; may be repeated", ValueName: "CONDITION", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "no-retry-on", Description: "never retry failures matching one of these conditions, checked before --retry-on: exit:N[,N...], kind:KIND, or cause:NAME; replaces the run's conditions for this job; may be repeated", ValueName: "CONDITION", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "array", Description: "create an array job range or selected tasks", ValueName: "FIRST-LAST|TASK[,TASK...]"},
			cliFlagSpec{Name: "array-concurrency", Description: "run at most N tasks of the array at once, on every executor; requires --array", ValueName: "N"},
			cliFlagSpec{Name: "matrix", Description: "expand a command into jobs from KEY=VALUE[,VALUE...] dimensions; may be repeated", ValueName: "KEY=VALUE[,VALUE...]"},
			cliFlagSpec{Name: "matrix-exclude", Description: "exclude matrix combinations matching KEY=VALUE[,KEY=VALUE...]; requires --matrix and may be repeated", ValueName: "KEY=VALUE[,KEY=VALUE...]", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "json", Description: "print allocated job IDs or the dry-run preview as JSON", CommandLineOnly: true},
			cliFlagSpec{Name: "quiet", Description: "suppress success output"},
		),
		Positional: "<command ...>",
	},
	{
		Name:        "copy",
		Description: "copy the latest run's jobs into the queue",
		Flags: append(append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "source run ID; defaults to the latest run", ValueName: "ID"},
			cliFlagSpec{Name: "to-project", Description: "copy into this project's queue instead, creating the project if needed; the copied jobs are unfinished there", ValueName: "NAME", CommandLineOnly: true},
			cliFlagSpec{Name: "failed", Description: "short form of --filter-failed"},
			cliFlagSpec{Name: "unfinished", Description: "short form of --filter-unfinished"},
			cliFlagSpec{Name: "success", Description: "short form of --filter-success"},
			cliFlagSpec{Name: "job-id", Description: "copy a job; may be repeated", ValueName: "ID"},
			cliFlagSpec{Name: "job-name", Description: "copy a job by name", ValueName: "NAME"},
			cliFlagSpec{Name: "stage", Description: "only copy jobs in this stage, narrowed by any result filter", ValueName: "STAGE"},
			cliFlagSpec{Name: "matrix", Description: "only copy jobs of this matrix, named by its base job name, narrowed by any result filter", ValueName: "NAME"},
			cliFlagSpec{Name: "append", Description: "append to a non-empty queue"},
			cliFlagSpec{Name: "overwrite", Description: "replace a non-empty queue"},
			cliFlagSpec{Name: "quiet", Description: "suppress success output"},
		), jobFilterFlagSpecs(runJobFilters)...),
		Positional: "[RUN_ID]",
	},
	{
		Name:        "run",
		Description: "execute queued commands, optionally selecting jobs from a run; jobs that depend on a selected job execute too",
		Notes:       runCommandNotes,
		Flags:       runCommandFlags(false),
		Positional:  "[RUN_ID]",
	},
	{
		Name:        "retry",
		Description: "run failed and unfinished jobs; with --job-id, run those jobs; jobs that depend on them execute too",
		Notes:       runCommandNotes,
		Flags:       runCommandFlags(true),
		Positional:  "[RUN_ID]",
	},
	{
		Name:        "server",
		Description: "manage the background server",
		Flags: []cliFlagSpec{
			{Name: "config", Description: "config file to use", ValueName: "FILE", CommandLineOnly: true},
			{Name: "basedir", Description: "state directory", ValueName: "DIR"},
			{Name: "masterdir", Description: "server registry directory", ValueName: "DIR"},
		},
		Subcommands: []cliSubcommandSpec{
			{Name: "status", Description: "show server status"},
			{Name: "list", Description: "list servers"},
			{Name: "shutdown", Description: "shut down server"},
		},
	},
	{
		Name:        "web",
		Description: "serve the web status UI",
		Flags: append([]cliFlagSpec{{Name: "config", Description: "config file to use", ValueName: "FILE", CommandLineOnly: true}, {Name: "basedir", Description: "state directory", ValueName: "DIR"}},
			cliFlagSpec{Name: "host", Description: "HTTP listen host (live server only; cannot be combined with --static-dir); with job control, not read from a workspace, basedir, or project config", ValueName: "HOST"},
			cliFlagSpec{Name: "port", Description: "HTTP listen port (live server only; cannot be combined with --static-dir)", ValueName: "PORT"},
			cliFlagSpec{Name: "detach", Description: "start the live server in the background, where it outlives the session that started it, and return once it listens, printing its URL, PID, and log; if one already runs on this host for this user, report it instead, or fail if its options differ; stop it with --shutdown; cannot be combined with --static-dir", CommandLineOnly: true},
			cliFlagSpec{Name: "disconnect-action", Description: "when the terminal of an attached rotari web closes, or its client gets SIGHUP or SIGTERM or is killed, stop the server or detach it (default stop); Ctrl-D at a terminal always detaches and Ctrl-C always stops; not with --detach", ValueName: "ACTION", Values: []string{"stop", "detach"}},
			cliFlagSpec{Name: "shutdown", Description: "stop this host's detached server (see --detach): list what runs in its shells and ask first when anything does, send it SIGTERM, and wait for it to stop; takes no other server option", CommandLineOnly: true},
			cliFlagSpec{Name: "yes", Description: "with --shutdown, stop the server without asking, even when its shells run something", CommandLineOnly: true},
			cliFlagSpec{Name: "static-dir", Description: "generate a static web UI", ValueName: "DIR"},
			cliFlagSpec{Name: "allow-control", Description: "enable job control (copy/change/remove/cancel/clear) in the live server, which then requires a token (generated and printed with a sign-in URL when none is set); false makes it read-only and serves it without a token unless one is set; incompatible with --static-dir"},
			cliFlagSpec{Name: "auth-token", Description: "require this token on the live server: browsers sign in with it, API clients send it in Authorization: Bearer or X-Rotari-Token; with job control, one is generated when none is set; cannot be combined with --static-dir; prefer ROTARI_WEB_AUTH_TOKEN for secrets; with job control, not read from a workspace, basedir, or project config", ValueName: "TOKEN"},
			cliFlagSpec{Name: "notifications", Description: "default state of the browser desktop-notification toggle; pass --notifications=false to default it off"},
			cliFlagSpec{Name: "static-artifact-contents", Description: "copy previewable artifact files (up to 10 MiB each, 100 MiB in all) into the static export so previews work there; requires --static-dir", CommandLineOnly: true},
			cliFlagSpec{Name: "artifact-root", Description: "also serve recorded artifact files under this directory, besides each job's working directory (live server only; may be repeated; cannot be combined with --static-dir)", ValueName: "DIR", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "add-masterdir", Description: "offer another trusted master registry directory in Settings to everyone using this server (live server only; may be repeated)", ValueName: "DIR", Repeated: true, CommandLineOnly: true},
			cliFlagSpec{Name: "allow-exec", Description: "let the Web UI run the commands registered in the global launchers.toml against artifacts, and submit, as you, the scheduled queues of each registered state directory, the workflow.yaml of its projects, and the scheduled host probes of its probe-hosts.toml (rotari config --probe-hosts), and continue the interrupted runs of the clusters in the global clusters.toml over ssh; on by default since v0.1.37 (--allow-exec=false turns it off; --allow-control=false and --static-dir turn it off unless it is set); requires job control and a token (generated and printed when none is set); cannot be combined with --static-dir; read only from the command line, the environment, the global config, or --config FILE when no other user can change it, not from a workspace, basedir, or project config"},
			cliFlagSpec{Name: "allow-terminal", Description: "let the Web UI open a shell on this host, as you, for anyone who can sign in; on by default since v0.1.37 (--allow-terminal=false turns it off; --allow-control=false and --static-dir turn it off unless it is set); requires job control and a token (generated and printed when none is set), and a direct localhost connection or HTTPS; cannot be combined with --static-dir; read only from the command line, the environment, the global config, or --config FILE when no other user can change it, not from a workspace, basedir, or project config"},
			cliFlagSpec{Name: "terminal-idle-timeout", Description: "with --allow-terminal, end the shells this long after the last Web page closes: 0, the default, for no limit (shells then last as long as the server), or at least 2m", ValueName: "DURATION"},
			cliFlagSpec{Name: "terminal-job-ports", Description: "with --allow-terminal, open the ports that running jobs listen on on other hosts, such as compute nodes, from their logs, through your own ssh and only when asked to (default true; pass --terminal-job-ports=false to connect to no other host); read only from the command line, the environment, the global config, or --config FILE when no other user can change it, not from a workspace, basedir, or project config, which can only turn it off"},
			cliFlagSpec{Name: "terminal-max-shells", Description: "with --allow-terminal, how many shells may run at once (default 32)", ValueName: "COUNT"},
			cliFlagSpec{Name: "terminal-max-shells-per-project", Description: "with --allow-terminal, how many shells of one project, or of one basedir's own pages, may run at once (default 8)", ValueName: "COUNT"},
			cliFlagSpec{Name: "terminal-replay-size", Description: "with --allow-terminal, how much of each shell's recent output to show again after switching tabs or following a link, in bytes, KiB, or MiB, from 1KiB to 64MiB (default 256KiB)", ValueName: "SIZE"},
			cliFlagSpec{Name: "terminal-shell", Description: "with --allow-terminal, the shell to run (default: $SHELL, or /bin/sh)", ValueName: "PATH"},
			cliFlagSpec{Name: "terminal-shell-integration", Description: "with --allow-terminal, start bash and zsh with rotari's own startup files, which read yours and mark each prompt and command so that the terminal panel shows commands as blocks with their exit codes; your files are not changed, and other shells start as login shells either way (default true; pass --terminal-shell-integration=false to start bash and zsh as plain login shells)"},
			cliFlagSpec{Name: "allowed-host", Description: "also accept this Host name besides localhost, 127.0.0.1, ::1, and a specific --host: for every request with --allow-exec or --allow-terminal, otherwise for requests that change state (may be repeated); read only from the command line, the environment, the global config, or --config FILE when no other user can change it, not from a workspace, basedir, or project config", ValueName: "NAME", Repeated: true},
		),
	},
	{
		Name:        "tableview",
		Description: "view a delimited or JSON Lines table, a Markdown or script file, a PDF, an image, audio, or video file, or a directory's files in the Web UI's Table viewer",
		Positional:  "PATH",
		Flags: []cliFlagSpec{
			{Name: "host", Description: "HTTP listen host", ValueName: "HOST", CommandLineOnly: true},
			{Name: "port", Description: "HTTP listen port; without it, the next free port after the default", ValueName: "PORT", CommandLineOnly: true},
			{Name: "auth-token", Description: "require this token in Authorization: Bearer or X-Rotari-Token; prefer ROTARI_WEB_AUTH_TOKEN for secrets; cannot be combined with --static-dir", ValueName: "TOKEN"},
			{Name: "static-dir", Description: "write a static snapshot of the Table viewer for a delimited or JSON Lines file (up to 10,000 rows, with its media files up to 10 MiB each, 100 MiB in all) instead of serving; filters are fixed, and delimited files also keep their separator and header row; cannot be combined with --host, --port, or --auth-token", ValueName: "DIR", CommandLineOnly: true},
		},
	},
	{
		Name:        "mcp",
		Description: "serve rotari's tools over MCP on stdio or a Unix socket, or connect to a resident listener",
		Notes: "Modes: each process runs in one mode. With neither --listen nor --connect, rotari mcp serves one MCP client on its stdin/stdout and exits when that client disconnects. --listen is the server side: it keeps running and serves many clients on a Unix socket instead of stdin/stdout; it prints where it listens and how to connect on start. --connect is the client side: it relays its stdin/stdout to a running listener, so an MCP client can start rotari mcp --connect as its stdio server. --call TOOL and --list-tools are client sides for shells and scripts: each connects as --connect does, makes one request, prints the result, and exits. --endpoint only tells the client side where the listener is; without it, the client uses the listener recorded under the master directory. Stdio servers and a listener can run at the same time as separate processes, but only one listener may serve a master directory.\n\n" +
			"Tool sets: --tools chooses which tools a server offers. agent (the default on stdin/stdout) offers rotari_* tools that read runs, add notes to them, and preview each change to a project before making it. cli (the default with --listen) offers add, change, run, retry, continue, status, show, cancel, unlock, usage, host_report, and list, add, update, append and remove for both notes_ and stickies_, shaped like the CLI commands. Run and retry return a new run ID at once; continue returns the interrupted run's existing ID. A client uses the listener's tool set.\n\n" +
			"Addresses: --listen with no value uses MASTERDIR/mcp/HOST.sock; --listen unix:/absolute/path chooses the socket. --endpoint takes unix:/absolute/path on the listener's host, or ssh:HOST:/absolute/path from another host. TCP and HTTP are not supported, because the owner-only socket is the access control.\n\n" +
			"--call: --arguments is the tool's arguments as a JSON object, or - to read it from stdin; --list-tools shows each tool's arguments. A cli tool's cwd defaults to the current directory, which must also exist on the listener's host. The tool's text goes to stdout, or to stderr with its exit code when the tool reports an error; --json prints its structured result. Exit status 4 means the connection ended before the tool answered, so check status before repeating a run.\n\n" +
			"Examples, for agents whose jobs end before their runs do:\n\n" +
			"    # once, on a login host, in tmux or a service\n" +
			"    rotari mcp --listen\n" +
			"    # from a job on any host that sees the same master directory\n" +
			"    rotari mcp --list-tools\n" +
			"    rotari mcp --call add --arguments '{\"project\": \"demo\", \"executor\": \"slurm\", \"command\": [\"python\", \"train.py\"]}'\n" +
			"    rotari mcp --call run --arguments '{\"project\": \"demo\"}'\n" +
			"    rotari mcp --call status --arguments '{\"project\": \"demo\"}'\n" +
			"    # if interrupted, preview before continuing the same run\n" +
			"    rotari mcp --call continue --arguments '{\"run_id\": \"RUN_ID\", \"dry_run\": true}'\n" +
			"    # from a host that does not see it, over SSH\n" +
			"    rotari mcp --list-tools --endpoint ssh:login1:/home/me/.local/state/rotari/master/mcp/login1.sock\n\n" +
			"rotari guide short-jobs explains this workflow.",
		Flags: []cliFlagSpec{
			{Name: "config", Description: "config file to use", ValueName: "FILE", CommandLineOnly: true},
			{Name: "masterdir", Description: "master registry directory whose runs and basedirs the tools serve", ValueName: "DIR"},
			{Name: "listen", Description: "server side: keep running and serve many MCP clients on a Unix socket instead of stdin/stdout; SOCKET is unix:/absolute/path, and no value uses MASTERDIR/mcp/HOST.sock (TCP is not supported)", ValueName: "SOCKET", CommandLineOnly: true},
			{Name: "connect", Description: "client side: relay stdin/stdout to a running listener, found under the master directory unless --endpoint is given", CommandLineOnly: true},
			{Name: "call", Description: "client side: call one tool of a running listener, print its result, and exit with its status", ValueName: "TOOL", CommandLineOnly: true},
			{Name: "list-tools", Description: "client side: list a running listener's tools and their arguments", CommandLineOnly: true},
			{Name: "arguments", Description: "with --call: the tool's arguments as a JSON object, or - to read them from stdin", ValueName: "JSON", CommandLineOnly: true},
			{Name: "json", Description: "with --call or --list-tools: print the structured result, or the tool list, as JSON", CommandLineOnly: true},
			{Name: "endpoint", Description: "where the client side finds the listener: unix:/absolute/path on its host, or ssh:HOST:/absolute/path from another host (TCP is not supported)", ValueName: "ENDPOINT", CommandLineOnly: true},
			{Name: "tools", Description: "which tools a server offers: agent (rotari_* tools with previews; default on stdin/stdout) or cli (add, change, run, retry, continue, status, show, cancel, unlock, usage, host_report, notes_* and stickies_*; default with --listen); not with --connect, --call, or --list-tools", ValueName: "PROFILE", Values: []string{"agent", "cli"}, CommandLineOnly: true},
		},
	},
	{
		Name:        "completion",
		Description: "print shell completion script",
		Subcommands: []cliSubcommandSpec{
			{Name: "bash", Description: "bash completion"},
			{Name: "zsh", Description: "zsh completion"},
			{Name: "fish", Description: "fish completion"},
			{Name: "install", Description: "install completion for the current shell"},
		},
	},
	{
		Name:        "schema",
		Description: "print the CLI schema as JSON",
		Flags:       []cliFlagSpec{{Name: "json", Description: "print the schema as JSON", CommandLineOnly: true}},
	},
	{
		Name:        "guide",
		Description: "print a usage guide for coding agents",
		Positional:  "[TOPIC]",
		Notes:       "With TOPIC, prints that workflow's guide instead; the guide lists the topics.",
	},
	{
		Name:        "version",
		Description: "print version",
		Notes:       "A release build also prints the address of its release notes on a second line, and every build but a local one what it was installed from: release binary, Python package (pip), Homebrew, container image, or go install (unknown when the build does not say).",
	},
	{
		Name:        "env",
		Description: "list ROTARI environment variables",
	},
	{
		Name:        "bug-report",
		Description: "collect evidence for a rotari bug report, with secrets removed",
		Flags: append(commonCLIFlags(),
			cliFlagSpec{Name: "run-id", Description: "run to collect (default: the latest run; an attempt ID given with --job-id also names its run)", ValueName: "ID"},
			cliFlagSpec{Name: "job-id", Description: "job or attempt to collect (default: the run's jobs that did not succeed); may be repeated", ValueName: "ID"},
			cliFlagSpec{Name: "output", Description: "write a .tar.gz bundle to FILE instead of printing the Markdown summary", ValueName: "FILE", CommandLineOnly: true},
			cliFlagSpec{Name: "full-output", Description: "include whole job output files, up to 64 MiB each, instead of their last 64 KiB", CommandLineOnly: true},
			cliFlagSpec{Name: "no-output", Description: "include no job output", CommandLineOnly: true},
			cliFlagSpec{Name: "no-redact", Description: "keep paths and hostnames; secrets are removed regardless", CommandLineOnly: true},
		),
	},
}

func cliCommandNames() []string {
	names := make([]string, 0, len(cliCommandSpecs))
	for _, command := range cliCommandSpecs {
		names = append(names, command.Name)
	}
	return names
}

// cliSimilarCommand returns one unambiguous nearby command name for a typo.
// Commands are short ASCII words, so a small rune-based edit distance is
// sufficient and avoids suggesting an unrelated command.
func cliSimilarCommand(input string) string {
	best, bestDistance := "", 3
	for _, name := range cliCommandNames() {
		distance := cliEditDistance(input, name)
		if distance < bestDistance {
			best, bestDistance = name, distance
		} else if distance == bestDistance {
			best = ""
		}
	}
	return best
}

func cliEditDistance(left, right string) int {
	leftRunes, rightRunes := []rune(left), []rune(right)
	previous := make([]int, len(rightRunes)+1)
	for index := range previous {
		previous[index] = index
	}
	for leftIndex, leftRune := range leftRunes {
		current := make([]int, len(rightRunes)+1)
		current[0] = leftIndex + 1
		for rightIndex, rightRune := range rightRunes {
			cost := 0
			if leftRune != rightRune {
				cost = 1
			}
			current[rightIndex+1] = min(previous[rightIndex+1]+1, current[rightIndex]+1, previous[rightIndex]+cost)
		}
		previous = current
	}
	return previous[len(rightRunes)]
}

func cliUsage(name string) string {
	for _, command := range cliCommandSpecs {
		if command.Name == name {
			parts := []string{"rotari", command.Name}
			if len(command.Subcommands) > 0 {
				subcommands := make([]string, 0, len(command.Subcommands))
				for _, subcommand := range command.Subcommands {
					subcommands = append(subcommands, subcommand.Name)
				}
				parts = append(parts, "<"+strings.Join(subcommands, "|")+">")
			}
			for _, flagSpec := range command.Flags {
				longUsage := "--" + flagSpec.Name
				if flagSpec.ValueName != "" {
					longUsage += " " + flagSpec.ValueName
				}
				flagUsage := longUsage
				if short := cliShortFlagNames[flagSpec.Name]; short != "" {
					shortUsage := "-" + short
					if flagSpec.ValueName != "" {
						shortUsage += " " + flagSpec.ValueName
					}
					flagUsage = shortUsage + "|" + longUsage
				}
				parts = append(parts, "["+flagUsage+"]")
			}
			if command.Positional != "" {
				parts = append(parts, command.Positional)
			}
			return strings.Join(parts, " ")
		}
	}
	return "rotari " + name
}

// runCommandFlags returns the options of run, or with retry those of retry,
// which parses run's options and takes every one of them. Options whose
// meaning differs for retry, whose default selection is failed and
// unfinished jobs, are described for it.
func runCommandFlags(retry bool) []cliFlagSpec {
	flags := append(append(commonCLIFlags(),
		cliFlagSpec{Name: "run-id", Description: "build the run from this saved run without changing the next queue; without it, a result filter copies the latest run only into an empty queue and otherwise uses the queued jobs", ValueName: "ID"},
		cliFlagSpec{Name: "use-resubmit-options", Description: "when starting from a saved run in this project, append each executed job's saved resubmit options after its normal options; not with --smoke", CommandLineOnly: true},
		cliFlagSpec{Name: "to-project", Description: "start the run in this project instead, creating it if needed, from the selected jobs of the saved run (--run-id, else the latest run); all of them execute there and no result is carried", ValueName: "NAME", CommandLineOnly: true},
		cliFlagSpec{Name: "run-name", Description: "run name label", ValueName: "NAME"},
		cliFlagSpec{Name: "actor", Description: "who starts the run, such as an agent's name; recorded with the run and shown by show, runs, lineage, and the Web Activity page", ValueName: "LABEL"},
		cliFlagSpec{Name: "note", Description: "why this run is made; recorded with the run and shown by show and lineage; add more later with rotari notes add", ValueName: "TEXT", CommandLineOnly: true},
		cliFlagSpec{Name: "local-concurrency", Description: "most local jobs running at once; 0 or unset: no limit", ValueName: "N"},
		cliFlagSpec{Name: "batch-concurrency", Description: "most jobs submitted at once to each other executor (SSH, Slurm, PBS, LSF, SGE, HTCondor) without its own --<executor>-concurrency; 0 or unset: no limit", ValueName: "N"},
		cliFlagSpec{Name: "total-concurrency", Description: "most of the run's jobs running or submitted at once, on every executor; 0 or unset: no limit; to count the jobs of every run of a project, basedir, or masterdir, set total in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global]", ValueName: "N"},
		cliFlagSpec{Name: "tag-concurrency", Description: "most of the run's jobs running or submitted at once with each value of tag KEY, such as idea=10; jobs without the tag are not limited; may be repeated; to count the jobs of every run of a project, basedir, or masterdir, set tag.KEY in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global]", ValueName: "KEY=N", Repeated: true},
		cliFlagSpec{Name: "retry", Description: "retry failed jobs up to N times; explicit cancellations are not retried", ValueName: "N"},
		cliFlagSpec{Name: "retry-on", Description: "retry only failures matching one of these conditions: exit:N[,N...], kind:KIND, or cause:NAME; jobs with their own conditions keep them; may be repeated", ValueName: "CONDITION", Repeated: true, CommandLineOnly: true},
		cliFlagSpec{Name: "no-retry-on", Description: "never retry failures matching one of these conditions, checked before --retry-on; jobs with their own conditions keep them; may be repeated", ValueName: "CONDITION", Repeated: true, CommandLineOnly: true},
		cliFlagSpec{Name: "failed", Description: "short form of --filter-failed; only execute failed jobs, others carry forward their previous result"},
		cliFlagSpec{Name: "unfinished", Description: "short form of --filter-unfinished; only execute unfinished jobs, others carry forward their previous result"},
		cliFlagSpec{Name: "success", Description: "short form of --filter-success; only execute successful jobs, others carry forward their previous result"},
		cliFlagSpec{Name: "job-id", Description: "only execute this job and the jobs that depend on it, through --depends-on, --depends-on-finished, or --depends-on-task; may be repeated; not with a result filter; others carry forward their previous result", ValueName: "ID"},
		cliFlagSpec{Name: "job-name", Description: "only execute this job by name", ValueName: "NAME"},
		cliFlagSpec{Name: "stage", Description: "only execute jobs in this stage, narrowed by any result filter; others carry forward their previous result", ValueName: "STAGE"},
		cliFlagSpec{Name: "matrix", Description: "only execute jobs of this matrix, named by its base job name, narrowed by any result filter; others carry forward their previous result", ValueName: "NAME"},
		cliFlagSpec{Name: "partial-array", Description: "with a result filter, select array jobs per task instead of all-or-nothing (default true); pass =false to re-execute the whole array when any task matches"},
		cliFlagSpec{Name: "async", Description: "return after starting the run"},
		cliFlagSpec{Name: "json", Description: "print the run ID and attempt states, or the dry-run plan, as JSON", CommandLineOnly: true},
		cliFlagSpec{Name: "disconnect-action", Description: "when the client is killed or its terminal closes, detach or cancel (default detach); Ctrl-D or the end of terminal input always detaches", ValueName: "ACTION", Values: []string{"detach", "cancel"}},
		cliFlagSpec{Name: "quiet", Description: "suppress progress and completion output"},
		cliFlagSpec{Name: "executor", Description: "execution executor override", ValueName: "EXECUTOR", Values: executorRegistry.Names()},
		cliFlagSpec{Name: "env", Description: "caller environment propagation mode (default ALL)", ValueName: "ALL|NONE", Values: []string{"ALL", "NONE"}, CommandLineOnly: true},
		cliFlagSpec{Name: "save-env", Description: "save the values of the environment the jobs inherit, secrets included, in a file only you can read, until the run finishes, so that rotari continue restores them if the run is interrupted"},
		cliFlagSpec{Name: "notify", Description: "always: notify how the run ended, whatever run_success and run_failure in notifications.toml select; never: notify nothing of this run (default: as notifications.toml says)", ValueName: "WHEN", Values: []string{model.NotifyAlways, model.NotifyNever}, CommandLineOnly: true},
		cliFlagSpec{Name: "match-by", Description: "job identity matching", ValueName: "MODE", Values: []string{"job-id", "fingerprint", "id-and-fingerprint"}, CommandLineOnly: true},
		cliFlagSpec{Name: "executor-option", Description: "option passed to the executor (sbatch/qsub/bsub/condor_submit/ssh) of jobs without their own; each value is split into words by shell quoting rules; may be repeated", ValueName: "OPTION"},
		cliFlagSpec{Name: "watch-dir", Description: "record which files under this directory, absolute or relative to each job's working directory, each attempt changed, and warn when another job also wrote one; not for SSH jobs; may be repeated", ValueName: "DIR", Repeated: true},
		cliFlagSpec{Name: "expect-written", Description: "warn when a successful job wrote no file matching this pattern; relative to each job's working directory or absolute; requires --watch-dir, not supported for SSH; does not change success or retry selection; may be repeated", ValueName: "PATTERN", Repeated: true},
		cliFlagSpec{Name: "smoke", Description: "instead, try each job the run would execute once, changed as the [smoke] config section says (such as a shorter size and a time limit) and with ROTARI_SMOKE=1, in the project PROJECT.smoke, leaving this project's queue and history unchanged; reports whether each job passed: exited 0 and wrote each expect_written file", CommandLineOnly: true},
		cliFlagSpec{Name: "then-run", Description: "with --smoke, start the real run with the same selection and options once every job passed; when any failed, start nothing and exit non-zero", CommandLineOnly: true},
		cliFlagSpec{Name: "smoke-env", Description: "with --smoke, set this variable in each job, over its own value and the [smoke] env; may be repeated", ValueName: "NAME=VALUE", Repeated: true, CommandLineOnly: true},
		cliFlagSpec{Name: "smoke-executor-option", Description: "with --smoke, give each job this executor option instead of its own and the [smoke] executor options; may be repeated", ValueName: "OPTION", Repeated: true, CommandLineOnly: true},
		cliFlagSpec{Name: "smoke-timeout", Description: "with --smoke, each job's timeout instead of its own and the [smoke] timeout, such as 5m", ValueName: "DURATION", CommandLineOnly: true},
		cliFlagSpec{Name: "ssh-concurrency", Description: "SSH executor concurrency", ValueName: "N"},
		cliFlagSpec{Name: "ssh-options", Description: "SSH executor dispatch options; may be repeated", ValueName: "OPTION"},
		cliFlagSpec{Name: "slurm-concurrency", Description: "Slurm executor concurrency", ValueName: "N"},
		cliFlagSpec{Name: "slurm-options", Description: "Slurm executor dispatch options; may be repeated", ValueName: "OPTION"},
		cliFlagSpec{Name: "slurm-submit-interval", Description: "minimum Slurm submission interval", ValueName: "DURATION"},
		cliFlagSpec{Name: "slurm-submit-retry-limit", Description: "maximum retries for transient Slurm submission failures", ValueName: "N"},
		cliFlagSpec{Name: "pbs-concurrency", Description: "PBS executor concurrency", ValueName: "N"},
		cliFlagSpec{Name: "pbs-options", Description: "PBS executor dispatch options; may be repeated", ValueName: "OPTION"},
		cliFlagSpec{Name: "pbs-submit-interval", Description: "minimum PBS submission interval", ValueName: "DURATION"},
		cliFlagSpec{Name: "pbs-submit-retry-limit", Description: "maximum retries for transient PBS submission failures", ValueName: "N"},
		cliFlagSpec{Name: "lsf-concurrency", Description: "LSF executor concurrency", ValueName: "N"},
		cliFlagSpec{Name: "lsf-options", Description: "LSF executor dispatch options; may be repeated", ValueName: "OPTION"},
		cliFlagSpec{Name: "lsf-submit-interval", Description: "minimum LSF submission interval", ValueName: "DURATION"},
		cliFlagSpec{Name: "lsf-submit-retry-limit", Description: "maximum retries for transient LSF submission failures", ValueName: "N"},
		cliFlagSpec{Name: "sge-concurrency", Description: "SGE executor concurrency", ValueName: "N"},
		cliFlagSpec{Name: "sge-options", Description: "SGE executor dispatch options; may be repeated", ValueName: "OPTION"},
		cliFlagSpec{Name: "sge-submit-interval", Description: "minimum SGE submission interval", ValueName: "DURATION"},
		cliFlagSpec{Name: "sge-submit-retry-limit", Description: "maximum retries for transient SGE submission failures", ValueName: "N"},
		cliFlagSpec{Name: "condor-concurrency", Description: "HTCondor executor concurrency", ValueName: "N"},
		cliFlagSpec{Name: "condor-options", Description: "HTCondor submit commands as KEY=VALUE, such as request_gpus=1; may be repeated", ValueName: "OPTION"},
		cliFlagSpec{Name: "condor-submit-interval", Description: "minimum HTCondor submission interval", ValueName: "DURATION"},
		cliFlagSpec{Name: "condor-submit-retry-limit", Description: "maximum retries for transient HTCondor submission failures", ValueName: "N"},
	), jobFilterFlagSpecs(queueRunJobFilters)...)
	if !retry {
		return flags
	}
	retryDescriptions := map[string]string{
		"run-id":     "build the retry from this saved run without changing the next queue; without it, retry copies the latest run only into an empty queue and otherwise uses the queued jobs",
		"failed":     "only execute failed jobs, instead of failed and unfinished jobs; others carry forward their previous result",
		"unfinished": "only execute unfinished jobs, instead of failed and unfinished jobs; others carry forward their previous result",
		"success":    "only execute successful jobs, instead of failed and unfinished jobs; others carry forward their previous result",
		"job-id":     "only execute this job and the jobs that depend on it, through --depends-on, --depends-on-finished, or --depends-on-task, instead of failed and unfinished jobs; may be repeated",
		"stage":      "only retry jobs in this stage",
		"matrix":     "only retry jobs of this matrix, named by its base job name",
	}
	for index := range flags {
		if description, ok := retryDescriptions[flags[index].Name]; ok {
			flags[index].Description = description
		}
	}
	return flags
}

// isHelpArgument reports whether arg requests help, matching the flag package.
func isHelpArgument(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "-help"
}

// printSubcommandHelp writes the help of a command that dispatches on a
// subcommand instead of parsing a FlagSet; see writeCommandHelp.
func printSubcommandHelp(name string) {
	writeCommandHelp(os.Stdout, name, nil)
}

func printUnknownSubcommand(name, input string) int {
	printErrorf("unknown %s command: %s", name, input)
	subcommands := cliSubcommandNames(name)
	if len(subcommands) > 0 {
		printErrorf("available commands: %s", strings.Join(subcommands, ", "))
	}
	if (name == "stickies" || name == "notes") && input == "--json" {
		printErrorf("use 'rotari %s list --json'", name)
	}
	return 1
}

// helpShown records that a command printed its help, so run exits 0 although
// the command returns 1 for the flag.ErrHelp its parse reported.
var helpShown bool

// helpCommandName names the command whose help fs belongs to: the command the
// user typed, which differs from fs.Name() when commands share a FlagSet, as
// retry shares run's.
func helpCommandName(fs *flag.FlagSet) string {
	if cliConfigCommand != "" {
		return cliConfigCommand
	}
	return fs.Name()
}

// writeCommandHelp writes command name's help from its cliCommandSpecs entry:
// its description, usage, subcommands, and each option with its
// description and, from fs when given, its effective default, which config
// files and the environment can change. `rotari guide` points here for
// options instead of listing them.
func writeCommandHelp(w io.Writer, name string, fs *flag.FlagSet) {
	helpShown = true
	var command cliCommandSpec
	for _, candidate := range cliCommandSpecs {
		if candidate.Name == name {
			command = candidate
		}
	}
	if command.Name == "" {
		fmt.Fprintf(w, "usage: rotari %s\n", name)
		if fs != nil {
			fs.SetOutput(w)
			fs.PrintDefaults()
		}
		return
	}
	var builder strings.Builder
	if command.Description != "" {
		fmt.Fprintf(&builder, "rotari %s: %s.\n\n", command.Name, upperFirst(command.Description))
	}
	usage := []string{"rotari", command.Name}
	if len(command.Subcommands) > 0 {
		usage = append(usage, "<"+strings.Join(cliSubcommandNames(command.Name), "|")+">")
	}
	if len(command.Flags) > 0 {
		usage = append(usage, "[options]")
	}
	if command.Positional != "" {
		usage = append(usage, command.Positional)
	}
	fmt.Fprintf(&builder, "usage: %s\n", strings.Join(usage, " "))
	if command.Notes != "" {
		fmt.Fprintf(&builder, "\n%s\n", command.Notes)
	}
	if len(command.Subcommands) > 0 {
		width := 0
		for _, subcommand := range command.Subcommands {
			width = max(width, len(subcommand.Name))
		}
		builder.WriteString("\nSubcommands:\n")
		for _, subcommand := range command.Subcommands {
			fmt.Fprintf(&builder, "  %-*s  %s\n", width, subcommand.Name, subcommand.Description)
		}
	}
	// The per-executor and --filter-* options get headings of their own,
	// after the others.
	var general, filters strings.Builder
	executorOptions := map[string][]executorOption{}
	var executorKinds []string
	for _, flagSpec := range command.Flags {
		if kind, executorName := executorOptionKind(flagSpec.Name); kind != "" {
			if executorOptions[kind] == nil {
				executorKinds = append(executorKinds, kind)
			}
			executorOptions[kind] = append(executorOptions[kind], executorOption{spec: flagSpec, executor: executorName, defaultValue: helpDefault(fs, flagSpec.Name)})
			continue
		}
		target := &general
		if strings.HasPrefix(flagSpec.Name, filterFlagPrefix) {
			target = &filters
		}
		option := "--" + flagSpec.Name
		if flagSpec.ValueName != "" {
			option += " " + flagSpec.ValueName
		}
		if short := cliShortFlagNames[flagSpec.Name]; short != "" {
			option += ", -" + short
		}
		description := cliFlagDescriptionFor(name, flagSpec)
		// Some descriptions state their default, which the generated
		// references show; do not repeat it.
		if defaultValue := helpDefault(fs, flagSpec.Name); defaultValue != "" && !strings.Contains(description, "(default ") {
			description += " (default " + defaultValue + ")"
		}
		fmt.Fprintf(target, "  %s\n      %s\n", option, description)
	}
	if general.Len() > 0 {
		builder.WriteString("\nOptions:\n" + general.String())
	}
	if len(executorKinds) > 0 {
		builder.WriteString("\nExecutor options, each for the executor it names:\n")
		for _, kind := range executorKinds {
			writeExecutorOptions(&builder, name, kind, executorOptions[kind])
		}
	}
	if filters.Len() > 0 {
		builder.WriteString("\nFilters:\n" + filters.String())
	}
	fmt.Fprint(w, builder.String())
}

// parseLeadingFlags parses the options before a job command, for add and
// change: unlike cliParse it stops at the first argument that is not an
// option, which begins the job's command. Help is written as cliParse writes
// it.
func parseLeadingFlags(fs *flag.FlagSet, args []string) error {
	var parseOutput strings.Builder
	originalOutput := fs.Output()
	fs.SetOutput(&parseOutput)
	err := parseCLIFlagSet(fs, args, true)
	fs.SetOutput(originalOutput)
	if errors.Is(err, flag.ErrHelp) {
		writeCommandHelp(os.Stdout, helpCommandName(fs), fs)
	} else if err != nil {
		reportCLIFlagError(fs, originalOutput, parseOutput.String())
	}
	return err
}

// helpDefault returns how help shows the default of the option name, or ""
// when help leaves it out.
func helpDefault(fs *flag.FlagSet, name string) string {
	if fs == nil {
		return ""
	}
	defined := fs.Lookup(name)
	if defined == nil || isZeroDefault(defined.DefValue) {
		return ""
	}
	// Quoted for string flags, as the flag package prints it.
	if kind, _ := flag.UnquoteUsage(defined); kind == "string" {
		return strconv.Quote(defined.DefValue)
	}
	return defined.DefValue
}

// executorOptionDescriptions describes each kind of per-executor option,
// such as --slurm-concurrency, which the scheduler and SSH executors repeat
// under their own names. Help lists each kind once.
var executorOptionDescriptions = map[string]string{
	"concurrency":        "executor concurrency",
	"options":            "executor dispatch options; may be repeated",
	"submit-interval":    "minimum submission interval",
	"submit-retry-limit": "maximum retries for transient submission failures",
}

type executorOption struct {
	spec         cliFlagSpec
	executor     string
	defaultValue string
}

// executorOptionKind returns the kind and executor of a per-executor option,
// such as "concurrency" and "slurm" for slurm-concurrency, or "" for another
// option. --local-concurrency stays among the general options, because the
// local executor is the default.
func executorOptionKind(name string) (kind, executorName string) {
	for _, candidate := range executorRegistry.Names() {
		if candidate == "local" {
			continue
		}
		if rest, ok := strings.CutPrefix(name, candidate+"-"); ok {
			if _, known := executorOptionDescriptions[rest]; known {
				return rest, candidate
			}
		}
	}
	return "", ""
}

// writeExecutorOptions writes one kind of per-executor option: every option
// name on one line, then the shared description. An environment variable or
// default shared by the options is shown once, with <EXECUTOR> standing for
// the executor in the variable's name.
func writeExecutorOptions(builder *strings.Builder, command, kind string, options []executorOption) {
	names := make([]string, 0, len(options))
	var environment, defaults, assignments []string
	for _, option := range options {
		names = append(names, "--"+option.spec.Name)
		if envName := cliCommandEnvironmentVariable(command, option.spec.Name); envName != "" && !option.spec.CommandLineOnly {
			environment = append(environment, strings.Replace(envName, "_"+strings.ToUpper(option.executor)+"_", "_<EXECUTOR>_", 1))
		}
		defaults = append(defaults, option.defaultValue)
		if option.defaultValue != "" {
			assignments = append(assignments, option.spec.Name+"="+option.defaultValue)
		}
	}
	line := "  " + strings.Join(names, ", ")
	if valueName := options[0].spec.ValueName; valueName != "" {
		line += " " + valueName
	}
	description := executorOptionDescriptions[kind]
	if environment = slices.Compact(environment); len(environment) > 0 {
		description += " (env: " + strings.Join(environment, ", ") + ")"
	}
	if len(slices.Compact(defaults)) == 1 && defaults[0] != "" {
		description += " (default " + defaults[0] + ")"
	} else if len(assignments) > 0 {
		description += " (defaults: " + strings.Join(assignments, ", ") + ")"
	}
	fmt.Fprintf(builder, "%s\n      %s\n", line, description)
}

// isZeroDefault reports a default that help leaves out, as the flag package
// does.
func isZeroDefault(value string) bool {
	return value == "" || value == "false" || value == "0" || value == "[]"
}

func cliSubcommandNames(name string) []string {
	for _, command := range cliCommandSpecs {
		if command.Name != name {
			continue
		}
		names := make([]string, 0, len(command.Subcommands))
		for _, subcommand := range command.Subcommands {
			names = append(names, subcommand.Name)
		}
		return names
	}
	return nil
}

// cliCommandFlag returns the metadata of flag name as defined by command, so
// commands that share a flag name keep their own descriptions. Internal
// commands without metadata fall back to cliFlag.
func cliCommandFlag(command, name string) cliFlagSpec {
	commandFound := false
	for _, commandSpec := range cliCommandSpecs {
		if commandSpec.Name != command {
			continue
		}
		commandFound = true
		for _, flagSpec := range commandSpec.Flags {
			if flagSpec.Name == name {
				return flagSpec
			}
		}
	}
	// Tests and internal callers may add a local flag directly to a FlagSet
	// without adding public CLI metadata.
	if !commandFound {
		return cliFlag(name)
	}
	return cliFlagSpec{Name: name}
}

// cliFlag returns the first metadata defined for flag name by any command.
func cliFlag(name string) cliFlagSpec {
	for _, command := range cliCommandSpecs {
		for _, flagSpec := range command.Flags {
			if flagSpec.Name == name {
				return flagSpec
			}
		}
	}
	panic("undefined CLI flag: " + name)
}

func cliString(fs *flag.FlagSet, name, defaultValue string) *string {
	return cliDefaults().stringFlag(fs, name, defaultValue)
}

func (d optionDefaults) stringFlag(fs *flag.FlagSet, name, defaultValue string) *string {
	if fs.Name() != "config" && fs.Lookup("config") == nil {
		configSpec := cliCommandFlag(fs.Name(), "config")
		fs.String(configSpec.Name, "", cliFlagDescription(configSpec))
	}
	spec := cliCommandFlag(fs.Name(), name)
	if !spec.CommandLineOnly {
		if !d.cli || !cliIgnoreImplicitLocationDefaults[name] {
			defaultValue = d.configuredString(fs, spec, defaultValue)
		}
		if d.cli && name == "basedir" && cliLocatedBaseDir != "" {
			defaultValue = cliLocatedBaseDir
		}
	}
	target := new(string)
	*target = defaultValue
	description := cliFlagDescriptionFor(fs.Name(), spec)
	if len(spec.Values) > 0 {
		value := &cliChoiceValue{target: target, choices: spec.Values}
		fs.Var(value, spec.Name, description)
		if short := cliShortFlagNames[name]; short != "" {
			fs.Var(value, short, description+" (shorthand)")
		}
		return target
	}
	fs.StringVar(target, spec.Name, defaultValue, description)
	if short := cliShortFlagNames[name]; short != "" {
		fs.StringVar(target, short, defaultValue, description+" (shorthand)")
	}
	return target
}

// cliParse parses args with options allowed before, between, and after
// positional arguments; "--" ends the options, and every later argument is
// positional. add and change call fs.Parse instead: their positional
// arguments are a job command, whose own options must reach the job.
func cliParse(fs *flag.FlagSet, args []string) error {
	var parseOutput strings.Builder
	originalOutput := fs.Output()
	fs.SetOutput(&parseOutput)
	defer fs.SetOutput(originalOutput)

	var positional []string
	for {
		if err := parseCLIFlagSet(fs, args, false); err != nil {
			if err != flag.ErrHelp {
				reportCLIFlagError(fs, originalOutput, parseOutput.String())
			} else {
				writeCommandHelp(os.Stdout, helpCommandName(fs), fs)
			}
			return err
		}
		rest := fs.Args()
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			positional = append(positional, rest...)
			break
		}
		if len(rest) == 0 {
			break
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
	return fs.Parse(append([]string{"--"}, positional...))
}

// reportCLIFlagError prints the error the flag package wrote to output,
// naming options as users type them and suggesting the option an unknown
// one most likely meant. The flag package follows its error with every
// option's description; the report points to the command's help instead.
func reportCLIFlagError(fs *flag.FlagSet, helpOutput io.Writer, output string) {
	message, descriptions, _ := strings.Cut(strings.TrimSuffix(output, "\n"), "\n")
	if message == "" {
		return
	}
	printError(cliFlagErrorIn(fs, message))
	if strings.TrimSpace(descriptions) != "" {
		fmt.Fprintf(helpOutput, "Run 'rotari %s --help' to list its options.\n", helpCommandName(fs))
	}
}

var cliUnknownFlagPattern = regexp.MustCompile(`^flag provided but not defined: -(\S+)$`)

// cliFlagErrorIn is cliFlagError for an error of fs, adding to an unknown
// option the options of fs it most likely meant.
func cliFlagErrorIn(fs *flag.FlagSet, message string) string {
	translated := cliFlagError(message)
	if match := cliUnknownFlagPattern.FindStringSubmatch(message); match != nil {
		if similar := cliSimilarOptions(fs, match[1]); len(similar) > 0 {
			names := make([]string, len(similar))
			for index, name := range similar {
				names[index] = "--" + name
				if short := cliShortFlagNames[name]; short != "" && fs.Lookup(short) != nil {
					names[index] += " (-" + short + ")"
				}
			}
			translated += "; did you mean " + strings.Join(names, " or ") + "?"
		}
	}
	return translated
}

// cliSimilarOptions returns the long options of fs that the unknown long
// option most likely meant: the up to three it begins, such as --project-name
// for --project, or else the one closest within two edits. It returns none
// for a single letter, when more options begin with it, or when two are
// equally close.
func cliSimilarOptions(fs *flag.FlagSet, unknown string) []string {
	if len(unknown) < 2 {
		return nil
	}
	var prefixed []string
	best, bestDistance := "", 3
	fs.VisitAll(func(defined *flag.Flag) {
		if len(defined.Name) < 2 {
			return
		}
		if strings.HasPrefix(defined.Name, unknown) {
			prefixed = append(prefixed, defined.Name)
		}
		if distance := cliEditDistance(unknown, defined.Name); distance < bestDistance {
			best, bestDistance = defined.Name, distance
		} else if distance == bestDistance {
			best = ""
		}
	})
	switch {
	case len(prefixed) > 3:
		return nil
	case len(prefixed) > 0:
		return prefixed
	case best != "" && len(unknown) > bestDistance*2:
		return []string{best}
	}
	return nil
}

// cliFlagErrorPatterns rewrites the flag package's errors to name options
// with the dashes users type: two for long names, one for single letters.
// Each format receives the option name, then the pattern's other groups.
var cliFlagErrorPatterns = []struct {
	pattern *regexp.Regexp
	format  string
}{
	{cliUnknownFlagPattern, "unknown option %s"},
	{regexp.MustCompile(`^flag needs an argument: -(\S+)$`), "option %s needs a value"},
	{regexp.MustCompile(`^invalid boolean value (?P<value>".*") for -(\S+): (?P<reason>.*)$`), "invalid boolean value %[2]s for option %[1]s: %[3]s"},
	{regexp.MustCompile(`^invalid value (?P<value>".*") for flag -(\S+): (?P<reason>.*)$`), "invalid value %[2]s for option %[1]s: %[3]s"},
}

func cliFlagError(message string) string {
	for _, rule := range cliFlagErrorPatterns {
		match := rule.pattern.FindStringSubmatch(message)
		if match == nil {
			continue
		}
		args := []any{}
		for index, group := range rule.pattern.SubexpNames()[1:] {
			if group == "" {
				args = append([]any{cliOptionName(match[index+1])}, args...)
			} else {
				args = append(args, match[index+1])
			}
		}
		return fmt.Sprintf(rule.format, args...)
	}
	return message
}

func cliOptionName(name string) string {
	if len(name) == 1 {
		return "-" + name
	}
	return "--" + name
}

func parseCLIFlagSet(fs *flag.FlagSet, args []string, stopAtPositional bool) error {
	if err := rejectDuplicateSingleValueFlags(fs, args, stopAtPositional); err != nil {
		fmt.Fprintln(fs.Output(), err)
		return err
	}
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		if problems := takeConfiguredProblems(fs); problems != nil {
			printWarningf("WARNING: %v; showing help with the built-in defaults for these options", problems)
		}
		return err
	}
	if err != nil {
		return err
	}
	if problems := takeConfiguredProblems(fs); problems != nil {
		printError(problems)
		return problems
	}
	return nil
}

// commandLineValues is values, a repeated option's, when the command line
// gave the option, whose values then replaced its defaults; otherwise none.
func commandLineValues(fs *flag.FlagSet, name string, values []string) []string {
	if cliOptionSet(fs, name) {
		return values
	}
	return nil
}

func cliOptionSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(actual *flag.Flag) {
		if actual.Name == name || actual.Name == cliShortFlagNames[name] {
			set = true
		}
	})
	return set
}

func rejectDuplicateSingleValueFlags(fs *flag.FlagSet, args []string, stopAtPositional bool) error {
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		name, hasValue, isOption, endOptions := cliArgumentOption(args[i])
		if endOptions {
			break
		}
		if !isOption {
			if stopAtPositional {
				break
			}
			continue
		}
		option := fs.Lookup(name)
		if option == nil {
			continue
		}
		canonical := cliCanonicalFlagName(name)
		if err := recordSingleValueOption(fs.Name(), canonical, seen); err != nil {
			return err
		}
		if cliOptionConsumesNextArgument(option, hasValue) {
			i++
		}
	}
	return nil
}

func cliArgumentOption(arg string) (name string, hasValue, isOption, endOptions bool) {
	if arg == "--" {
		return "", false, false, true
	}
	if len(arg) < 2 || arg[0] != '-' {
		return "", false, false, false
	}
	if strings.HasPrefix(arg, "--") {
		arg = strings.TrimPrefix(arg, "--")
	} else {
		arg = strings.TrimPrefix(arg, "-")
	}
	name, _, hasValue = strings.Cut(arg, "=")
	return name, hasValue, true, false
}

func cliCanonicalFlagName(name string) string {
	for long, short := range cliShortFlagNames {
		if short == name {
			return long
		}
	}
	return name
}

func recordSingleValueOption(command, name string, seen map[string]bool) error {
	if cliFlagRepeated(cliCommandFlag(command, name)) {
		return nil
	}
	if seen[name] {
		return fmt.Errorf("flag --%s cannot be specified more than once", name)
	}
	seen[name] = true
	return nil
}

func cliOptionConsumesNextArgument(option *flag.Flag, hasValue bool) bool {
	if hasValue {
		return false
	}
	boolean, ok := option.Value.(interface{ IsBoolFlag() bool })
	return !ok || !boolean.IsBoolFlag()
}

func cliFlagRepeated(spec cliFlagSpec) bool {
	return spec.Repeated || strings.Contains(spec.Description, "may be repeated")
}

type cliChoiceValue struct {
	target  *string
	choices []string
}

func (value *cliChoiceValue) String() string {
	if value == nil || value.target == nil {
		return ""
	}
	return *value.target
}

func (value *cliChoiceValue) Set(candidate string) error {
	for _, choice := range value.choices {
		if candidate == choice {
			*value.target = candidate
			return nil
		}
	}
	return fmt.Errorf("invalid choice %q (choose from %s)", candidate, strings.Join(value.choices, ", "))
}

func cliFlagDescription(spec cliFlagSpec) string {
	return cliFlagDescriptionFor(cliConfigCommand, spec)
}

func cliFlagDescriptionFor(command string, spec cliFlagSpec) string {
	description := spec.Description
	if len(spec.Values) > 0 {
		description += " (choices: " + strings.Join(spec.Values, ", ") + ")"
	}
	if envName := cliCommandEnvironmentVariable(command, spec.Name); envName != "" && !spec.CommandLineOnly {
		description += " (env: " + envName + ")"
		if spec.Name == "quiet" {
			description += " (also ROTARI_QUIET)"
		}
	}
	return description
}

// cliCommandEnvironmentVariable preserves explicit shared/legacy names and
// derives ROTARI_<COMMAND>_<OPTION> for every other CLI-default option.
func cliCommandEnvironmentVariable(command, name string) string {
	if name == "quiet" && command != "" {
		if command == "retry" {
			command = "run" // retry parses the shared run flag set.
		}
		return commandQuietEnvironmentVariable(command)
	}
	if command == "web" && name == "disconnect-action" {
		// Not run's ROTARI_DISCONNECT_ACTION, whose values (detach, cancel) and
		// intent are a run's.
		return envWebDisconnectAction
	}
	if environment, ok := cliEnvironmentVariables[name]; ok {
		return environment
	}
	if command == "" {
		return ""
	}
	if command == "retry" {
		command = "run" // retry parses the shared run flag set.
	}
	return "ROTARI_" + strings.ToUpper(strings.ReplaceAll(command, "-", "_")) + "_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
}

func cliStringVar(fs *flag.FlagSet, target *string, name, defaultValue string) {
	spec := cliCommandFlag(fs.Name(), name)
	description := cliFlagDescriptionFor(fs.Name(), spec)
	fs.StringVar(target, spec.Name, defaultValue, description)
	if short := cliShortFlagNames[name]; short != "" {
		fs.StringVar(target, short, defaultValue, description+" (shorthand)")
	}
}

func cliBool(fs *flag.FlagSet, name string, defaultValue bool) *bool {
	return cliDefaults().boolFlag(fs, name, defaultValue)
}

func (d optionDefaults) boolFlag(fs *flag.FlagSet, name string, defaultValue bool) *bool {
	spec := cliCommandFlag(fs.Name(), name)
	if !spec.CommandLineOnly {
		environmentNames := []string{cliCommandEnvironmentVariable(fs.Name(), name)}
		if name == "quiet" {
			environmentNames = []string{envQuiet, cliCommandEnvironmentVariable(fs.Name(), name)}
		}
		for _, value := range d.configuredSources(name, environmentNames...) {
			if parsed, err := value.boolean(name); err != nil {
				addConfiguredProblem(fs, err)
			} else {
				defaultValue = parsed
			}
		}
	}
	target := new(bool)
	description := cliFlagDescriptionFor(fs.Name(), spec)
	fs.BoolVar(target, spec.Name, defaultValue, description)
	if short := cliShortFlagNames[name]; short != "" {
		fs.BoolVar(target, short, defaultValue, description+" (shorthand)")
	}
	return target
}

func commandQuietEnvironmentVariable(command string) string {
	return "ROTARI_" + strings.ToUpper(strings.ReplaceAll(command, "-", "_")) + "_QUIET"
}

func cliInt(fs *flag.FlagSet, name string, defaultValue int) *int {
	return cliDefaults().intFlag(fs, name, defaultValue)
}

func (d optionDefaults) intFlag(fs *flag.FlagSet, name string, defaultValue int) *int {
	spec := cliCommandFlag(fs.Name(), name)
	if !spec.CommandLineOnly {
		for _, value := range d.configuredSources(name, cliCommandEnvironmentVariable(fs.Name(), name)) {
			if parsed, err := value.integer(name); err != nil {
				addConfiguredProblem(fs, err)
			} else {
				defaultValue = parsed
			}
		}
	}
	target := new(int)
	description := cliFlagDescriptionFor(fs.Name(), spec)
	fs.IntVar(target, spec.Name, defaultValue, description)
	if short := cliShortFlagNames[name]; short != "" {
		fs.IntVar(target, short, defaultValue, description+" (shorthand)")
	}
	return target
}

func cliDuration(fs *flag.FlagSet, name string, defaultValue time.Duration) *time.Duration {
	return cliDefaults().durationFlag(fs, name, defaultValue)
}

func (d optionDefaults) durationFlag(fs *flag.FlagSet, name string, defaultValue time.Duration) *time.Duration {
	spec := cliCommandFlag(fs.Name(), name)
	if spec.CommandLineOnly {
		target := new(time.Duration)
		fs.DurationVar(target, spec.Name, defaultValue, cliFlagDescriptionFor(fs.Name(), spec))
		return target
	}
	for _, value := range d.configuredSources(name, cliCommandEnvironmentVariable(fs.Name(), name)) {
		if parsed, err := value.duration(name); err != nil {
			addConfiguredProblem(fs, err)
		} else {
			defaultValue = parsed
		}
	}
	target := new(time.Duration)
	description := cliFlagDescriptionFor(fs.Name(), spec)
	fs.DurationVar(target, spec.Name, defaultValue, description)
	if short := cliShortFlagNames[name]; short != "" {
		fs.DurationVar(target, short, defaultValue, description+" (shorthand)")
	}
	return target
}

// resettableValue is the value of a repeated or custom option, from which
// the values its defaults gave can be cleared.
type resettableValue interface {
	flag.Value
	Reset()
}

func cliValue(fs *flag.FlagSet, target resettableValue, name string) {
	cliDefaults().valueFlag(fs, target, name)
}

func (d optionDefaults) valueFlag(fs *flag.FlagSet, target resettableValue, name string) {
	spec := cliCommandFlag(fs.Name(), name)
	var value flag.Value = target
	if !spec.CommandLineOnly && d.configuredRepeated(fs, target, name) {
		value = &replacingValue{resettableValue: target}
	}
	description := cliFlagDescriptionFor(fs.Name(), spec)
	fs.Var(value, spec.Name, description)
	if short := cliShortFlagNames[name]; short != "" {
		fs.Var(value, short, description+" (shorthand)")
	}
}

// replacingValue holds the values the environment or configuration gave a
// repeated option. The first value on the command line clears them, so the
// command line's values replace them, as an explicit value takes precedence
// over its defaults (CLI-3).
type replacingValue struct {
	resettableValue
	given bool
}

func (value *replacingValue) Set(text string) error {
	if !value.given {
		value.given = true
		value.Reset()
	}
	return value.resettableValue.Set(text)
}
