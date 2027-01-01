"""Generated from `rotari schema --json`; do not edit manually."""

from __future__ import annotations

from typing import Any

CLI_SCHEMA: dict[str, Any] = {
    "commands": [
        {
            "description": "show the current Rotari context and active run state",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "master registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
                {
                    "description": "print machine-readable JSON",
                    "environment": "ROTARI_INFO_JSON",
                    "name": "json",
                },
            ],
            "name": "info",
        },
        {
            "description": "write cwd workspace location defaults and create their "
            "empty, registered basedir, without a project",
            "name": "init",
            "positional": "[BASEDIR [PROJECT]]",
        },
        {
            "description": "generate a config file template",
            "flags": [
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "list existing config files",
                    "environment": "ROTARI_CONFIG_LIST",
                    "name": "list",
                },
                {
                    "command_line_only": True,
                    "description": "generate notifications.toml instead of "
                    "command defaults",
                    "name": "notifications",
                },
                {
                    "command_line_only": True,
                    "description": "generate launchers.toml, the commands rotari "
                    "web --allow-exec can run against artifacts, "
                    "in the global config directory",
                    "name": "launchers",
                },
                {
                    "command_line_only": True,
                    "description": "generate probe-hosts.toml, the host probes "
                    "rotari web --allow-exec, on by default, runs "
                    "on a schedule, in the state directory",
                    "name": "probe-hosts",
                },
                {
                    "description": "config format: yaml, toml, or json",
                    "environment": "ROTARI_CONFIG_FORMAT",
                    "name": "format",
                    "value_name": "FORMAT",
                    "values": ["yaml", "toml", "json"],
                },
                {
                    "description": "output config file path",
                    "environment": "ROTARI_CONFIG_OUTPUT",
                    "name": "output",
                    "value_name": "FILE",
                },
            ],
            "name": "config",
        },
        {
            "description": "check next-queue readiness and report active and "
            "interrupted runs",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "print machine-readable JSON",
                    "environment": "ROTARI_CHECK_JSON",
                    "name": "json",
                },
                {
                    "description": "check local executables and working directories",
                    "environment": "ROTARI_CHECK_DEEP",
                    "name": "deep",
                },
                {
                    "description": "suppress success output",
                    "environment": "ROTARI_CHECK_QUIET",
                    "name": "quiet",
                },
            ],
            "name": "check",
            "positional": "[PROJECT]",
        },
        {
            "description": "report the CPUs, memory, GPUs, and disks this process "
            "can use, and fail when a requirement is not met",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "require at least N GPUs listed by nvidia-smi "
                    "and left visible by CUDA_VISIBLE_DEVICES",
                    "name": "require-gpus",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "the number of GPUs the scheduler allocated "
                    "to the job; a --require-gpus beyond it is "
                    "reported as the allocation's, the same on "
                    "every node, rather than the node's (a job's "
                    "wrapper passes the count it detected); "
                    "requires --require-gpus",
                    "name": "allocated-gpus",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "require an NVIDIA driver that supports at "
                    "least this CUDA version, such as 12.1, as "
                    "nvidia-smi reports it",
                    "name": "require-cuda",
                    "value_name": "VERSION",
                },
                {
                    "command_line_only": True,
                    "description": "require that CUDA starts with at least one "
                    "device, tried in a separate process through "
                    "the driver's libcuda.so.1; needs python3 on "
                    "PATH",
                    "name": "require-cuda-init",
                },
                {
                    "command_line_only": True,
                    "description": "require at least N usable CPUs, after the "
                    "cgroup CPU quota",
                    "name": "require-cpus",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "require a memory limit of at least SIZE: the "
                    "host's memory, or the cgroup limit when "
                    "smaller",
                    "name": "require-memory",
                    "value_name": "SIZE",
                },
                {
                    "command_line_only": True,
                    "description": "require DIR to be writable with at least "
                    "SIZE free; DIR is literal, without ~ or "
                    "variable expansion, and absolute or relative "
                    "to the working directory; may be repeated",
                    "name": "require-free",
                    "repeated": True,
                    "value_name": "DIR=SIZE",
                },
                {
                    "command_line_only": True,
                    "description": "require that a file can be created, written, "
                    "synced, and removed in DIR; may be repeated",
                    "name": "require-writable",
                    "repeated": True,
                    "value_name": "DIR",
                },
                {
                    "command_line_only": True,
                    "description": "require that the file or directory PATH can "
                    "be read, a directory also searched, as a "
                    "job's own --require-readable does; PATH is "
                    "literal, and absolute or relative to the "
                    "working directory; may be repeated",
                    "name": "require-readable",
                    "repeated": True,
                    "value_name": "PATH",
                },
                {
                    "command_line_only": True,
                    "description": "also report DIR's file system and whether it "
                    "is writable, without requiring anything; may "
                    "be repeated",
                    "name": "path",
                    "repeated": True,
                    "value_name": "DIR",
                },
                {
                    "command_line_only": True,
                    "description": "give up on nvidia-smi, on starting CUDA, or "
                    "on one directory that does not answer within "
                    "this long, such as a hung network file "
                    "system (default 10s, at most 10m)",
                    "name": "timeout",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "print the report as JSON",
                    "name": "json",
                },
            ],
            "name": "probe",
            "notes": "Run it in front of a job's command, as in rotari probe "
            "--require-gpus 1 && python train.py, to stop at once on a "
            "node that cannot run the job. It reads no configuration or "
            "project. Each requirement that is not met, or whose fact "
            'cannot be determined, prints a line starting with "rotari '
            'probe: requirement not met:" on stderr, and the command exits '
            "1. Sizes are whole numbers with an optional K, M, G, T, or P "
            "suffix for powers of 1024. Only directories named by --path, "
            "--require-free, and --require-writable are write-checked; the "
            "working directory and TMPDIR are only read. Inside a job "
            "(ROTARI_JOB_DIR set), the report is also saved in the "
            "attempt, where show, the Web run page, and bugreport give it; "
            "when it cannot be saved, a warning says so and the exit code "
            "is unchanged.",
        },
        {
            "description": "submit rotari probe to each usable host of Slurm "
            "partitions, PBS, LSF, or Grid Engine queues, or a list, "
            "one job pinned to each host, or with HTCondor or ssh to "
            "each listed host, or locally to this host, as a run of "
            "the state directory's probe-hosts project, and print "
            "the run ID",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory whose probe-hosts project "
                    "records the round",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "submit the probe jobs with this executor: "
                    "slurm, pbs, lsf, sge, condor, ssh, or local "
                    "(default: the configured executor, else "
                    "local)",
                    "environment": "ROTARI_EXECUTOR",
                    "name": "executor",
                    "short": "e",
                    "value_name": "EXECUTOR",
                    "values": ["condor", "local", "lsf", "pbs", "sge", "slurm", "ssh"],
                },
                {
                    "command_line_only": True,
                    "description": "probe these hosts; comma-separated, may be "
                    "repeated; not with --partition or --queue; "
                    "needed with condor and ssh",
                    "name": "hosts",
                    "repeated": True,
                    "value_name": "HOST,...",
                },
                {
                    "command_line_only": True,
                    "description": "probe every usable node of these Slurm "
                    "partitions, as sinfo lists them; "
                    "comma-separated, a node in several submitted "
                    "to the first; not with --hosts",
                    "name": "partition",
                    "value_name": "PARTITION,...",
                },
                {
                    "command_line_only": True,
                    "description": "probe every usable host of these PBS, LSF, "
                    "or Grid Engine queues, as pbsnodes, bqueues "
                    "and bhosts, or qstat -f list them; "
                    "comma-separated, a host in several submitted "
                    "to the first; not with --hosts",
                    "name": "queue",
                    "value_name": "QUEUE,...",
                },
                {
                    "command_line_only": True,
                    "description": "leave these hosts out of those --partition, "
                    "--queue, or --hosts lists, listed as "
                    "skipped; comma-separated, may be repeated; "
                    "each must be listed",
                    "name": "exclude-hosts",
                    "repeated": True,
                    "value_name": "HOST,...",
                },
                {
                    "command_line_only": True,
                    "description": "add an option to every probe job: a Slurm "
                    "option such as --account=NAME, or one "
                    "replacing a default such as --mem=4G, a PBS, "
                    "LSF, or Grid Engine option such as -A NAME "
                    "or -l gpu=1, an HTCondor submit command such "
                    'as +ProjectName="lab", or an ssh option such '
                    "as -oConnectTimeout=10; not where the job "
                    "runs or how long; may be repeated",
                    "name": "executor-option",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "command_line_only": True,
                    "description": "require at least N usable GPUs on each host; "
                    "each job asks for N GPUs",
                    "name": "require-gpus",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "require a driver that supports at least this "
                    "CUDA version, such as 12.1; the job asks for "
                    "a GPU",
                    "name": "require-cuda",
                    "value_name": "VERSION",
                },
                {
                    "command_line_only": True,
                    "description": "require that CUDA starts on each host with "
                    "at least one device, which a GPU listed by "
                    "nvidia-smi does not show; the job asks for a "
                    "GPU",
                    "name": "require-cuda-init",
                },
                {
                    "command_line_only": True,
                    "description": "require DIR to be writable with at least "
                    "SIZE free on each host; may be repeated",
                    "name": "require-free",
                    "repeated": True,
                    "value_name": "DIR=SIZE",
                },
                {
                    "command_line_only": True,
                    "description": "require that a file can be created, written, "
                    "synced, and removed in DIR on each host; may "
                    "be repeated",
                    "name": "require-writable",
                    "repeated": True,
                    "value_name": "DIR",
                },
                {
                    "command_line_only": True,
                    "description": "require that the file or directory PATH can "
                    "be read on each host, a directory also "
                    "searched; may be repeated",
                    "name": "require-readable",
                    "repeated": True,
                    "value_name": "PATH",
                },
                {
                    "command_line_only": True,
                    "description": "also report DIR's file system and free space "
                    "on each host, without requiring anything; "
                    "may be repeated",
                    "name": "path",
                    "repeated": True,
                    "value_name": "DIR",
                },
                {
                    "description": "probe jobs of the probe-hosts project "
                    "submitted or running at once (default 2)",
                    "environment": "ROTARI_PROBE_HOSTS_PROBE_CONCURRENCY",
                    "name": "probe-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "remove a probe job that the scheduler has "
                    "not started this long after its submission "
                    "(default 10m, from 1m to 24h); not with ssh "
                    "or local",
                    "environment": "ROTARI_PROBE_HOSTS_PENDING_LIMIT",
                    "name": "pending-limit",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "list the hosts to probe and skip, and each "
                    "job's command and executor options, without "
                    "submitting",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "print the round, or with --dry-run its plan, "
                    "as JSON",
                    "name": "json",
                },
            ],
            "name": "probe-hosts",
            "notes": "Each job runs this rotari binary's probe by its absolute "
            "path, so rotari must be at the same path on the hosts, as for "
            "a job's --require-gpus check. Its report is saved in the "
            "attempt, where show, the Web run page, and host-report read "
            "it. The executor is --executor, else the configured one, else "
            "local. On Slurm, hosts sinfo reports down, drained, draining, "
            "failing, powered down, not responding, or unknown are skipped "
            "and listed. Each Slurm job asks for one task, one CPU, 1G of "
            "memory, and the GPUs --require-gpus requires (one for "
            "--require-cuda or --require-cuda-init alone), with a 5-minute "
            "time limit; --executor-option adds Slurm options or replaces "
            "these defaults, but not where the job runs or how long it may "
            "wait or run. A Slurm job not started within --pending-limit "
            "of its submission is removed by Slurm (--deadline) and fails "
            "with no host, so it counts against no host. On PBS, LSF, and "
            "Grid Engine, --queue lists a queue's hosts (pbsnodes, bqueues "
            "-l with bhosts and bmgroup, qstat -f) and skips those not "
            "taking jobs; each job is pinned to its host (PBS -l "
            "select=1:host=HOST:ncpus=1:mem=1gb, LSF -m HOST -n 1, Grid "
            "Engine -q QUEUE@HOST or -l hostname=HOST) with a 5-minute "
            "limit (walltime, -W, h_rt), asks PBS (ngpus) or LSF (-gpu) "
            "for the GPUs --require-gpus requires, and is added with add "
            "--pending-limit, so rotari cancels one still queued past it. "
            "With ssh, each --hosts host gets a job whose ssh target it "
            "is; no state is checked first, so an unreachable host fails "
            "its probe; --executor-option adds ssh options, and "
            "--require-gpus checks every GPU the host has. local probes "
            "this host alone and takes no hosts or options. An ssh or "
            "local job is stopped after 5 minutes (add --timeout), and "
            "--pending-limit is not for them. --probe-concurrency is the "
            "probe-hosts project's shared limit ([concurrency.project] "
            "total in its config.toml, which each round rewrites), so "
            "rounds started together share it; jobs past it wait in "
            "rotari, not in Slurm's queue. Each job is named probe-HOST; "
            "the run is named probe-hosts and its note lists the skipped "
            "hosts.",
        },
        {
            "description": "discard the current, not-yet-run queue",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "suppress success output",
                    "environment": "ROTARI_RESET_QUIET",
                    "name": "quiet",
                },
                {
                    "command_line_only": True,
                    "description": "print what the command would change, and the "
                    "project revision, without writing",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "apply only if the project revision is still "
                    "this one, as printed by --dry-run",
                    "name": "if-revision",
                    "value_name": "REVISION",
                },
            ],
            "name": "reset",
            "positional": "[PROJECT]",
        },
        {
            "description": "cancel a selected active run or its running jobs",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "cancel a running job; may be repeated",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "repeated": True,
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "cancel the unfinished jobs with this name; "
                    "may be repeated",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "description": "cancel the unfinished jobs of this stage",
                    "environment": "ROTARI_CANCEL_STAGE",
                    "name": "stage",
                    "value_name": "STAGE",
                },
                {
                    "description": "cancel the unfinished jobs of this matrix",
                    "environment": "ROTARI_CANCEL_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "description": "wait until the cancel took effect: the whole "
                    "run has stopped or, with a job selection, "
                    "each selected job has stopped",
                    "environment": "ROTARI_CANCEL_WAIT",
                    "name": "wait",
                },
                {
                    "command_line_only": True,
                    "description": "cancel the jobs that filters select without asking",
                    "name": "yes",
                },
                {
                    "command_line_only": True,
                    "description": "target this exact active run, optionally "
                    "with a job selection",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this state; may be repeated",
                    "name": "filter-state",
                    "repeated": True,
                    "value_name": "STATE",
                    "values": ["running", "pending"],
                },
                {
                    "command_line_only": True,
                    "description": "select jobs run on a matching host: the "
                    "hostname the job recorded or, for a job on "
                    "one Slurm node, the node's Slurm name; may "
                    "be repeated",
                    "name": "filter-host",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose attempt label, written to "
                    "$ROTARI_LABEL_FILE, matches this Go regexp",
                    "name": "filter-label",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started at or after this time",
                    "name": "filter-started-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started before this time",
                    "name": "filter-started-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running at least this long",
                    "name": "filter-longer-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running less than this long",
                    "name": "filter-shorter-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
            ],
            "name": "cancel",
            "positional": "[JOB_ID|ATTEMPT_ID|RUN_ID ...]",
        },
        {
            "description": "run selected cancelled or failed jobs of an active run "
            "again in that run, give jobs not submitted yet new "
            "executor options, and with --cancel stop running ones "
            "and run them again",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "resubmit this job; may be repeated",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "repeated": True,
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "resubmit the jobs with this name; may be repeated",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "description": "resubmit the jobs of this stage",
                    "environment": "ROTARI_RESUBMIT_STAGE",
                    "name": "stage",
                    "value_name": "STAGE",
                },
                {
                    "description": "resubmit the jobs of this matrix",
                    "environment": "ROTARI_RESUBMIT_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "stop selected running or submitted jobs "
                    "first, then run them again; without it they "
                    "are skipped",
                    "name": "cancel",
                },
                {
                    "command_line_only": True,
                    "description": "preview each job's action, command, executor "
                    "and effective options without stopping or "
                    "changing jobs; filters need no confirmation",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "append this executor option after the jobs' "
                    "options (their own, or else the run's) in "
                    "their later attempts in this run, including "
                    "the next attempt of jobs not submitted yet; "
                    "when an option is then given twice, the "
                    "executor decides which value takes effect: "
                    "sbatch uses the last, so "
                    "--executor-option=--mem=56G overrides a "
                    "job's --mem=32G; may be repeated; the queue "
                    "is not changed",
                    "name": "executor-option",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "command_line_only": True,
                    "description": "resubmit the jobs that filters select "
                    "without asking",
                    "name": "yes",
                },
                {
                    "command_line_only": True,
                    "description": "target this exact active run, optionally "
                    "with a job selection",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this state; may be repeated",
                    "name": "filter-state",
                    "repeated": True,
                    "value_name": "STATE",
                    "values": ["running", "pending", "finished"],
                },
                {
                    "command_line_only": True,
                    "description": "select jobs run on a matching host: the "
                    "hostname the job recorded or, for a job on "
                    "one Slurm node, the node's Slurm name; may "
                    "be repeated",
                    "name": "filter-host",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose attempt label, written to "
                    "$ROTARI_LABEL_FILE, matches this Go regexp",
                    "name": "filter-label",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started at or after this time",
                    "name": "filter-started-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started before this time",
                    "name": "filter-started-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running at least this long",
                    "name": "filter-longer-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running less than this long",
                    "name": "filter-shorter-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
            ],
            "name": "resubmit",
            "positional": "[JOB_ID|ATTEMPT_ID|RUN_ID ...]",
        },
        {
            "description": "suspend running jobs",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "suspend a running job; may be repeated",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "repeated": True,
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "suspend the running jobs with this name; may "
                    "be repeated",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "description": "suspend the running jobs of this stage",
                    "environment": "ROTARI_SUSPEND_STAGE",
                    "name": "stage",
                    "value_name": "STAGE",
                },
                {
                    "description": "suspend the running jobs of this matrix",
                    "environment": "ROTARI_SUSPEND_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "suspend the jobs that filters select without "
                    "asking",
                    "name": "yes",
                },
                {
                    "command_line_only": True,
                    "description": "target this exact active run, optionally "
                    "with a job selection",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this state; may be repeated",
                    "name": "filter-state",
                    "repeated": True,
                    "value_name": "STATE",
                    "values": ["running"],
                },
                {
                    "command_line_only": True,
                    "description": "select jobs run on a matching host: the "
                    "hostname the job recorded or, for a job on "
                    "one Slurm node, the node's Slurm name; may "
                    "be repeated",
                    "name": "filter-host",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose attempt label, written to "
                    "$ROTARI_LABEL_FILE, matches this Go regexp",
                    "name": "filter-label",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started at or after this time",
                    "name": "filter-started-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started before this time",
                    "name": "filter-started-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running at least this long",
                    "name": "filter-longer-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running less than this long",
                    "name": "filter-shorter-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
            ],
            "name": "suspend",
            "positional": "[JOB_ID|ATTEMPT_ID|RUN_ID ...]",
        },
        {
            "description": "resume suspended jobs",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "resume a suspended job; may be repeated",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "repeated": True,
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "resume the suspended jobs with this name; "
                    "may be repeated",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "description": "resume the suspended jobs of this stage",
                    "environment": "ROTARI_RESUME_STAGE",
                    "name": "stage",
                    "value_name": "STAGE",
                },
                {
                    "description": "resume the suspended jobs of this matrix",
                    "environment": "ROTARI_RESUME_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "resume the jobs that filters select without asking",
                    "name": "yes",
                },
                {
                    "command_line_only": True,
                    "description": "target this exact active run, optionally "
                    "with a job selection",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this state; may be repeated",
                    "name": "filter-state",
                    "repeated": True,
                    "value_name": "STATE",
                    "values": ["running"],
                },
                {
                    "command_line_only": True,
                    "description": "select jobs run on a matching host: the "
                    "hostname the job recorded or, for a job on "
                    "one Slurm node, the node's Slurm name; may "
                    "be repeated",
                    "name": "filter-host",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose attempt label, written to "
                    "$ROTARI_LABEL_FILE, matches this Go regexp",
                    "name": "filter-label",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started at or after this time",
                    "name": "filter-started-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started before this time",
                    "name": "filter-started-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running at least this long",
                    "name": "filter-longer-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running less than this long",
                    "name": "filter-shorter-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
            ],
            "name": "resume",
            "positional": "[JOB_ID|ATTEMPT_ID|RUN_ID ...]",
        },
        {
            "description": "delete saved run history",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "run to delete",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "delete every run of the project",
                    "name": "all",
                },
                {
                    "command_line_only": True,
                    "description": "delete the whole project named by "
                    "--project-name: its queue, runs, project "
                    "configuration, and workflow definition, "
                    "which ends its schedule",
                    "name": "project",
                },
                {
                    "command_line_only": True,
                    "description": "print what the command would change, and the "
                    "project revision, without writing",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "apply only if the project revision is still "
                    "this one, as printed by --dry-run",
                    "name": "if-revision",
                    "value_name": "REVISION",
                },
            ],
            "name": "delete",
            "positional": "[RUN_ID]",
        },
        {
            "description": "find and remove orphan run registry entries",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "master registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
                {
                    "command_line_only": True,
                    "description": "list the orphan entries without removing them",
                    "name": "dry-run",
                },
            ],
            "name": "gc",
            "positional": "[MASTERDIR]",
        },
        {
            "description": "recover an interrupted run after assessing its "
            "coordinator and managed executions",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "select the interrupted run to recover and "
                    "verify it against project state",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "explicitly attest that unverifiable "
                    "coordinator and managed executions stopped; "
                    "required for unknown execution evidence; "
                    "never overrides verified live ownership or "
                    "execution",
                    "name": "assume-stopped",
                },
                {
                    "command_line_only": True,
                    "description": "change nothing; print whether unlock may "
                    "recover the run, whether it would finalize "
                    "or release it, and the evidence about its "
                    "coordinator and jobs; run it before unlock",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "print recovery assessment and refusal codes "
                    "as JSON",
                    "name": "json",
                },
            ],
            "name": "unlock",
            "positional": "[PROJECT]",
        },
        {
            "description": "continue an interrupted run under a new coordinator "
            "without resubmitting its active jobs",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "select the interrupted run to continue",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "attest that an unverifiable coordinator has "
                    "stopped; never overrides a live coordinator",
                    "name": "assume-stopped",
                },
                {
                    "command_line_only": True,
                    "description": "allow new jobs to use a changed coordinator "
                    "environment, recording the changed variable "
                    "names",
                    "name": "accept-environment-change",
                },
                {
                    "command_line_only": True,
                    "description": "show what would be retained, imported, "
                    "monitored, and dispatched without changing "
                    "the run",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "print machine-readable continuation "
                    "assessment or run state",
                    "name": "json",
                },
                {
                    "description": "continue in the background without following "
                    "progress",
                    "environment": "ROTARI_RUN_ASYNC",
                    "name": "async",
                },
                {
                    "command_line_only": True,
                    "description": "continue, in the background, every "
                    "interrupted run that needs no attestation, "
                    "of every registered state directory or of "
                    "--basedir, and say why the others are left; "
                    "not with a run ID, --project-name, "
                    "--assume-stopped, or "
                    "--accept-environment-change",
                    "name": "all",
                },
            ],
            "name": "continue",
            "positional": "[RUN_ID]",
        },
        {
            "description": "change queued jobs, or with --run-id the jobs of that "
            "run, which replace the queue first; a command after the "
            "options replaces the jobs' command; put -- before it "
            "when combining with other edits",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "first replace the queue with this run's "
                    "jobs, then change them",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "description": "target job ID",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "target job name",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "value_name": "NAME",
                },
                {
                    "description": "change every job in a stage",
                    "environment": "ROTARI_CHANGE_STAGE",
                    "name": "stage",
                    "value_name": "STAGE",
                },
                {
                    "description": "change every job of a matrix, named by its "
                    "base job name",
                    "environment": "ROTARI_CHANGE_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "change every job",
                    "name": "all",
                },
                {
                    "command_line_only": True,
                    "description": "replace job executor",
                    "name": "executor",
                    "short": "e",
                    "value_name": "EXECUTOR",
                    "values": ["condor", "local", "lsf", "pbs", "sge", "slurm", "ssh"],
                },
                {
                    "command_line_only": True,
                    "description": "replace the whole list of executor options "
                    "(to change one, use --set-executor-option); "
                    "each value is split into words by shell "
                    "quoting rules; may be repeated",
                    "name": "executor-option",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "command_line_only": True,
                    "description": "set one of the jobs' own executor options, "
                    "given as one --NAME=VALUE word such as "
                    "--mem=56G, keeping the others: each word "
                    "giving --NAME a value with = is replaced, "
                    "and the option is appended when none does; "
                    "an error for a job without executor options "
                    "of its own or with one giving --NAME without "
                    "=; short forms such as -p are not matched; "
                    "may be repeated; not with --executor-option, "
                    "--clear-executor-options, or --profile",
                    "name": "set-executor-option",
                    "repeated": True,
                    "value_name": "--NAME=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "clear executor options",
                    "name": "clear-executor-options",
                },
                {
                    "command_line_only": True,
                    "description": "replace the jobs' executor and executor "
                    "options with those of this executor profile, "
                    "a [profiles.NAME] config table; not with "
                    "--executor, --executor-option, "
                    "--set-executor-option, or "
                    "--clear-executor-options",
                    "name": "profile",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "working directory for the job; by default, "
                    "the directory where rotari run or retry is "
                    "started",
                    "name": "working-directory",
                    "value_name": "DIR",
                },
                {
                    "command_line_only": True,
                    "description": "clear the job working directory",
                    "name": "clear-working-directory",
                },
                {
                    "command_line_only": True,
                    "description": "replace job environment variables; may be repeated",
                    "name": "env",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "add or replace one job environment variable "
                    "without changing other variables; may be "
                    "repeated; not with --env or --clear-env",
                    "name": "set-env",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "clear job environment variables",
                    "name": "clear-env",
                },
                {
                    "command_line_only": True,
                    "description": "replace job name",
                    "name": "set-job-name",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "replace prerequisites, each a job, stage, "
                    "array, or matrix name or a job ID; may be "
                    "repeated",
                    "name": "depends-on",
                    "repeated": True,
                    "value_name": "NAME|ID",
                },
                {
                    "command_line_only": True,
                    "description": "clear prerequisites",
                    "name": "clear-depends-on",
                },
                {
                    "command_line_only": True,
                    "description": "replace prerequisites that only need to "
                    "finish, whatever their result, each a name "
                    "or a job ID; may be repeated",
                    "name": "depends-on-finished",
                    "repeated": True,
                    "value_name": "NAME|ID",
                },
                {
                    "command_line_only": True,
                    "description": "clear prerequisites that only need to finish",
                    "name": "clear-depends-on-finished",
                },
                {
                    "command_line_only": True,
                    "description": "replace the arrays or matrices whose "
                    "counterpart tasks must succeed first (see "
                    "add --depends-on-task); may be repeated",
                    "name": "depends-on-task",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "clear task dependencies whose counterparts "
                    "must succeed",
                    "name": "clear-depends-on-task",
                },
                {
                    "command_line_only": True,
                    "description": "replace the arrays or matrices whose "
                    "counterpart tasks must finish first, "
                    "whatever their result; may be repeated",
                    "name": "depends-on-task-finished",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "clear task dependencies whose counterparts "
                    "only need to finish",
                    "name": "clear-depends-on-task-finished",
                },
                {
                    "command_line_only": True,
                    "description": "replace the declared artifact paths (see add "
                    "--artifact); may be repeated",
                    "name": "artifact",
                    "repeated": True,
                    "value_name": "PATH",
                },
                {
                    "command_line_only": True,
                    "description": "clear the declared artifact paths",
                    "name": "clear-artifacts",
                },
                {
                    "command_line_only": True,
                    "description": "replace per-job output patterns that warn "
                    "when missing; may be repeated",
                    "name": "expect-written",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "clear per-job warning-only output patterns",
                    "name": "clear-expect-written",
                },
                {
                    "command_line_only": True,
                    "description": "replace per-job output patterns that fail "
                    "the job when missing; may be repeated",
                    "name": "require-written",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "clear per-job required output patterns",
                    "name": "clear-require-written",
                },
                {
                    "command_line_only": True,
                    "description": "replace the paths that must be readable on "
                    "the node before the job's command starts; "
                    "may be repeated",
                    "name": "require-readable",
                    "repeated": True,
                    "value_name": "PATH",
                },
                {
                    "command_line_only": True,
                    "description": "clear the paths that must be readable before "
                    "the job's command starts",
                    "name": "clear-require-readable",
                },
                {
                    "command_line_only": True,
                    "description": "replace the GPU count rotari probe checks on "
                    "the node before the job's command starts "
                    "(see add --require-gpus)",
                    "name": "require-gpus",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "remove the GPU count checked before the "
                    "job's command starts",
                    "name": "clear-require-gpus",
                },
                {
                    "command_line_only": True,
                    "description": "replace the directories and free space "
                    "rotari probe checks on the node before the "
                    "job's command starts (see add "
                    "--require-free); may be repeated",
                    "name": "require-free",
                    "repeated": True,
                    "value_name": "DIR=SIZE",
                },
                {
                    "command_line_only": True,
                    "description": "remove the free space checked before the "
                    "job's command starts",
                    "name": "clear-require-free",
                },
                {
                    "command_line_only": True,
                    "description": "set or replace one KEY=VALUE tag (see add "
                    "--tag), keeping the job's other tags; may be "
                    "repeated",
                    "name": "tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "remove the tag with this key; may be repeated",
                    "name": "clear-tag",
                    "repeated": True,
                    "value_name": "KEY",
                },
                {
                    "command_line_only": True,
                    "description": "replace the fallback GPU count (see add "
                    "--assume-gpus)",
                    "name": "assume-gpus",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "remove the fallback GPU count",
                    "name": "clear-assume-gpus",
                },
                {
                    "command_line_only": True,
                    "description": "replace the fallback CPU count (see add "
                    "--assume-cpus)",
                    "name": "assume-cpus",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "remove the fallback CPU count",
                    "name": "clear-assume-cpus",
                },
                {
                    "command_line_only": True,
                    "description": "replace the job timeout, such as 90m or 2h",
                    "name": "timeout",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "remove the job timeout",
                    "name": "clear-timeout",
                },
                {
                    "command_line_only": True,
                    "description": "replace the job's pending limit, such as 30m "
                    "(see add --pending-limit)",
                    "name": "pending-limit",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "remove the job's pending limit",
                    "name": "clear-pending-limit",
                },
                {
                    "command_line_only": True,
                    "description": "replace the job's retry limit; 0 disables retries",
                    "name": "retry",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "use the run's --retry limit for the job "
                    "again and remove its retry delay settings",
                    "name": "clear-retry",
                },
                {
                    "command_line_only": True,
                    "description": "replace the wait before the job's first "
                    "retry, such as 30s",
                    "name": "retry-delay",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "replace the factor applied to the retry "
                    "delay for each further retry",
                    "name": "retry-backoff",
                    "value_name": "FACTOR",
                },
                {
                    "command_line_only": True,
                    "description": "replace the upper limit of the retry delay",
                    "name": "retry-max-delay",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "replace the job's retry-on conditions: retry "
                    "only failures matching one of them "
                    "(exit:N[,N...], kind:KIND, or cause:NAME); "
                    "may be repeated",
                    "name": "retry-on",
                    "repeated": True,
                    "value_name": "CONDITION",
                },
                {
                    "command_line_only": True,
                    "description": "replace the job's no-retry-on conditions: "
                    "never retry failures matching one of them "
                    "(exit:N[,N...], kind:KIND, or cause:NAME); "
                    "may be repeated",
                    "name": "no-retry-on",
                    "repeated": True,
                    "value_name": "CONDITION",
                },
                {
                    "command_line_only": True,
                    "description": "remove the job's retry-on and no-retry-on "
                    "conditions, so the run's apply again",
                    "name": "clear-retry-on",
                },
                {
                    "command_line_only": True,
                    "description": "replace the array's limit on tasks running at once",
                    "name": "array-concurrency",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "remove the array's limit on tasks running at once",
                    "name": "clear-array-concurrency",
                },
                {
                    "command_line_only": True,
                    "description": "mark the job with a status that result "
                    "filters of the next run read in place of its "
                    "recorded result",
                    "name": "status",
                    "value_name": "STATUS",
                    "values": ["success", "failed", "cancelled", "unfinished"],
                },
                {
                    "command_line_only": True,
                    "description": "remove the job's status mark",
                    "name": "clear-status",
                },
                {
                    "description": "suppress success output",
                    "environment": "ROTARI_CHANGE_QUIET",
                    "name": "quiet",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "print what the command would change, and the "
                    "project revision, without writing",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "apply only if the project revision is still "
                    "this one, as printed by --dry-run",
                    "name": "if-revision",
                    "value_name": "REVISION",
                },
            ],
            "name": "change",
            "positional": "<command ...>",
        },
        {
            "description": "export the current queue or saved runs as a workflow "
            "manifest",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "run ID to export; may be repeated",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "repeated": True,
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "description": "manifest format: yaml, toml, or json",
                    "environment": "ROTARI_EXPORT_FORMAT",
                    "name": "format",
                    "value_name": "FORMAT",
                    "values": ["yaml", "toml", "json"],
                },
                {
                    "description": "print a starter workflow manifest",
                    "environment": "ROTARI_EXPORT_TEMPLATE",
                    "name": "template",
                },
                {
                    "command_line_only": True,
                    "description": "write the workflow manifest to a file",
                    "name": "output",
                    "value_name": "FILE",
                },
            ],
            "name": "export",
            "positional": "[TARGET] [FILE]",
        },
        {
            "description": "validate and replace a queue from a workflow manifest",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "replace a non-empty queue",
                    "environment": "ROTARI_IMPORT_OVERWRITE",
                    "name": "overwrite",
                },
                {
                    "description": "print the import plan as JSON",
                    "environment": "ROTARI_IMPORT_JSON",
                    "name": "json",
                },
                {
                    "command_line_only": True,
                    "description": "print what the command would change, and the "
                    "project revision, without writing",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "apply only if the project revision is still "
                    "this one, as printed by --dry-run",
                    "name": "if-revision",
                    "value_name": "REVISION",
                },
            ],
            "name": "import",
            "positional": "FILE [PROJECT]",
        },
        {
            "description": "remove queued jobs, or with --run-id jobs of that run, "
            "which replace the queue first",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "first replace the queue with this run's "
                    "jobs, then remove from them",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "description": "remove a job; may be repeated",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "repeated": True,
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "remove a job by name",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "value_name": "NAME",
                },
                {
                    "description": "remove every job in a stage",
                    "environment": "ROTARI_REMOVE_STAGE",
                    "name": "stage",
                    "value_name": "STAGE",
                },
                {
                    "description": "remove every job of a matrix, named by its "
                    "base job name",
                    "environment": "ROTARI_REMOVE_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "remove every job",
                    "name": "all",
                },
                {
                    "description": "suppress success output",
                    "environment": "ROTARI_REMOVE_QUIET",
                    "name": "quiet",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "print what the command would change, and the "
                    "project revision, without writing",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "apply only if the project revision is still "
                    "this one, as printed by --dry-run",
                    "name": "if-revision",
                    "value_name": "REVISION",
                },
            ],
            "name": "remove",
            "positional": "[JOB_ID ...]",
        },
        {
            "description": "list state directories known to the master registry, or "
            "create an empty one",
            "flags": [
                {
                    "description": "master registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                }
            ],
            "name": "basedirs",
            "positional": "[PATH]",
            "subcommands": [
                {
                    "description": "list the known state directories (the default)",
                    "name": "list",
                },
                {
                    "description": "create an empty state directory at "
                    "PATH, without a project, and register "
                    "it; an existing state directory is "
                    "registered, and any other non-empty "
                    "directory is refused",
                    "name": "create",
                },
            ],
        },
        {
            "description": "list projects across known state directories",
            "flags": [
                {
                    "description": "limit the listing to this state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "master registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
            ],
            "name": "projects",
        },
        {
            "description": "list active runs and recently finished runs across "
            "known state directories",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "master registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
                {
                    "description": "include finished runs in this time window "
                    "(default 1d), such as 24h or 7d; active or "
                    "interrupted runs are always included; "
                    "lifecycle filters narrow the results",
                    "environment": "ROTARI_RUNS_SINCE",
                    "name": "since",
                    "value_name": "DURATION",
                },
                {
                    "description": "print machine-readable JSON",
                    "environment": "ROTARI_RUNS_JSON",
                    "name": "json",
                },
                {
                    "command_line_only": True,
                    "description": "select runs in the running lifecycle",
                    "name": "filter-running",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-running",
                    "name": "running",
                },
                {
                    "command_line_only": True,
                    "description": "select runs in the interrupted lifecycle",
                    "name": "filter-interrupted",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-interrupted",
                    "name": "interrupted",
                },
                {
                    "command_line_only": True,
                    "description": "select runs in the incomplete lifecycle",
                    "name": "filter-incomplete",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-incomplete",
                    "name": "incomplete",
                },
                {
                    "command_line_only": True,
                    "description": "select runs in the finished lifecycle",
                    "name": "filter-finished",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-finished",
                    "name": "finished",
                },
                {
                    "command_line_only": True,
                    "description": "select runs in the failed lifecycle",
                    "name": "filter-failed",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-failed",
                    "name": "failed",
                },
                {
                    "command_line_only": True,
                    "description": "select runs in the cancelled lifecycle",
                    "name": "filter-cancelled",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-cancelled",
                    "name": "cancelled",
                },
            ],
            "name": "runs",
            "positional": "[PROJECT]",
        },
        {
            "description": "list the notifications runs recorded for the Web inbox "
            "across known state directories, without marking them "
            "read",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "master registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
                {
                    "description": "include notifications recorded in this time "
                    "window (default 1d), such as 24h or 7d; "
                    "notifications are kept for 10 days",
                    "environment": "ROTARI_NOTIFICATIONS_SINCE",
                    "name": "since",
                    "value_name": "DURATION",
                },
                {
                    "description": "list only notifications the Web inbox has "
                    "not marked read",
                    "environment": "ROTARI_NOTIFICATIONS_UNREAD",
                    "name": "unread",
                },
                {
                    "description": "print machine-readable JSON",
                    "environment": "ROTARI_NOTIFICATIONS_JSON",
                    "name": "json",
                },
            ],
            "name": "notifications",
            "positional": "[PROJECT]",
        },
        {
            "description": "show details for a project, run, job, or attempt",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "run ID or latest",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "description": "show the current queue even when a run is selected",
                    "environment": "ROTARI_SHOW_QUEUE",
                    "name": "queue",
                },
                {
                    "description": "job ID",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "job name",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "value_name": "NAME",
                },
                {
                    "description": "short form of --filter-failed",
                    "environment": "ROTARI_SHOW_FAILED",
                    "name": "failed",
                },
                {
                    "description": "short form of --filter-unfinished",
                    "environment": "ROTARI_SHOW_UNFINISHED",
                    "name": "unfinished",
                },
                {
                    "description": "short form of --filter-success",
                    "environment": "ROTARI_SHOW_SUCCESS",
                    "name": "success",
                },
                {
                    "description": "show jobs in this stage only",
                    "environment": "ROTARI_SHOW_STAGE",
                    "name": "stage",
                    "value_name": "NAME",
                },
                {
                    "description": "show jobs of this matrix only, named by its "
                    "base job name",
                    "environment": "ROTARI_SHOW_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "description": "print output logs for all jobs",
                    "environment": "ROTARI_SHOW_LOGS",
                    "name": "logs",
                },
                {
                    "description": "print output logs for failed jobs",
                    "environment": "ROTARI_SHOW_FAILED_LOGS",
                    "name": "failed-logs",
                },
                {
                    "description": "show one job or attempt's details without "
                    "logs or automatic following",
                    "environment": "ROTARI_SHOW_NO_LOGS",
                    "name": "no-logs",
                },
                {
                    "command_line_only": True,
                    "description": "print only the log of one job or attempt, "
                    "unchanged, for a pipe or a file; with "
                    "--stream or --tail, that part of it",
                    "name": "log-only",
                },
                {
                    "description": "show both streams or select stdout/stderr",
                    "environment": "ROTARI_SHOW_STREAM",
                    "name": "stream",
                    "value_name": "STREAM",
                },
                {
                    "description": "print only the last N lines of each log, "
                    "with --logs, --failed-logs, --log-only, or a "
                    "job's output",
                    "environment": "ROTARI_SHOW_TAIL",
                    "name": "tail",
                    "value_name": "N",
                },
                {
                    "description": "follow one selected log stream until the run "
                    "completes",
                    "environment": "ROTARI_SHOW_FOLLOW",
                    "name": "follow",
                },
                {
                    "description": "print logs directly instead of using a pager",
                    "environment": "ROTARI_SHOW_NO_PAGER",
                    "name": "no-pager",
                },
                {
                    "description": "print machine-readable JSON for a run",
                    "environment": "ROTARI_SHOW_JSON",
                    "name": "json",
                },
                {
                    "description": "print a Markdown report: notes, a job table, "
                    "and each job's evidence",
                    "environment": "ROTARI_SHOW_REPORT",
                    "name": "report",
                },
                {
                    "description": "list every artifact candidate of one job "
                    "attempt instead of its logs",
                    "environment": "ROTARI_SHOW_ARTIFACTS",
                    "name": "artifacts",
                },
                {
                    "description": "print the run or queue table in full: "
                    "attempt IDs, submit times, expanded "
                    "dependencies, whole commands, and the "
                    "columns that are the same for every job",
                    "environment": "ROTARI_SHOW_WIDE",
                    "name": "wide",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a failed result",
                    "name": "filter-failed",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs without a finished result",
                    "name": "filter-unfinished",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a successful result",
                    "name": "filter-success",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this exit code; may be repeated",
                    "name": "filter-exit-code",
                    "repeated": True,
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this failure kind; may be repeated",
                    "name": "filter-failure-kind",
                    "repeated": True,
                    "value_name": "KIND",
                    "values": [
                        "timeout",
                        "cancelled",
                        "blocked",
                        "oom",
                        "signal",
                        "missing_written",
                        "unreadable_path",
                        "unmet_requirement",
                        "budget",
                        "error",
                    ],
                },
                {
                    "command_line_only": True,
                    "description": "select failed jobs matching a current "
                    "diagnosis rule; may be repeated",
                    "name": "filter-diagnosis",
                    "repeated": True,
                    "value_name": "VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select failed jobs that failure summaries "
                    "group under this cause; may be repeated",
                    "name": "filter-failure-cause",
                    "repeated": True,
                    "value_name": "CAUSE",
                },
                {
                    "command_line_only": True,
                    "description": "select queued jobs whose definition changed "
                    "from the reference run",
                    "name": "filter-changed",
                },
                {
                    "command_line_only": True,
                    "description": "select queued jobs with no matching job in "
                    "the reference run",
                    "name": "filter-new",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs run on a matching host: the "
                    "hostname the job recorded or, for a job on "
                    "one Slurm node, the node's Slurm name; may "
                    "be repeated",
                    "name": "filter-host",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose attempt label, written to "
                    "$ROTARI_LABEL_FILE, matches this Go regexp",
                    "name": "filter-label",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started at or after this time",
                    "name": "filter-started-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started before this time",
                    "name": "filter-started-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs finished at or after this time",
                    "name": "filter-finished-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs finished before this time",
                    "name": "filter-finished-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running at least this long",
                    "name": "filter-longer-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running less than this long",
                    "name": "filter-shorter-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
            ],
            "name": "show",
            "positional": "[SELECTOR]",
        },
        {
            "description": "keep notes in Markdown on Web UI pages, runs, and job "
            "attempts: why a run was made, or what its results "
            "showed",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "with add, put the note on the project's "
                    "page, project/NAME, when --page is not given",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "the Web UI page, such as /, project/NAME, or "
                    "project/NAME/run/RUN_ID, or a run ID, or an "
                    "attempt ID for the notes on that attempt: "
                    "with list, only its notes; with add, where "
                    "the note goes (without it, the project's "
                    "page when a project name is given, or else "
                    "/); with the others, look for the note only "
                    "there (needed when its ID is on more than "
                    "one page)",
                    "name": "page",
                    "value_name": "PAGE",
                },
                {
                    "command_line_only": True,
                    "description": "with add and update, the note's title, one "
                    "line; empty for none",
                    "name": "title",
                    "value_name": "TITLE",
                },
                {
                    "command_line_only": True,
                    "description": "with add and update, copy in a file, such as "
                    "a report in Markdown, HTML, or PDF, or a "
                    "directory of pages entered at index.html or "
                    "index.md, with the images and other files "
                    "they name; the Web UI opens the copy, which "
                    "later changes to PATH do not reach. Hidden "
                    "files are left out, and at most 2000 files "
                    "and 50 MiB are taken. TEXT may then be left "
                    "out",
                    "name": "from",
                    "value_name": "PATH",
                },
                {
                    "command_line_only": True,
                    "description": "with add and update, link the note to a page "
                    "elsewhere, such as a tracker's (http or "
                    "https); cannot be combined with --from. TEXT "
                    "may then be left out",
                    "name": "url",
                    "value_name": "URL",
                },
                {
                    "command_line_only": True,
                    "description": "with add and update, have the note hold an "
                    "app: the command after --, which serves "
                    "pages over HTTP on 127.0.0.1 at the port in "
                    "ROTARI_LAUNCHER_PORT. The Web UI shows the "
                    "command and runs it in DIR when a person "
                    "presses Start app, if rotari web has "
                    "--allow-exec and no other user can write "
                    "DIR. Nothing is copied. Cannot be combined "
                    "with --from or --url. TEXT goes before -- "
                    "and may be left out",
                    "name": "app",
                    "value_name": "DIR",
                },
                {
                    "command_line_only": True,
                    "description": "with show, print what the note said at "
                    "revision N, counted from 1, instead of now",
                    "name": "revision",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "with list, only the notes whose title or "
                    "text contains every word of TEXT, ignoring "
                    "case",
                    "name": "search",
                    "value_name": "TEXT",
                },
                {
                    "command_line_only": True,
                    "description": "with list, the notes of every known state "
                    "directory (the registered ones and the "
                    "default one), each under its path; cannot be "
                    "combined with --basedir",
                    "name": "all-basedirs",
                },
                {
                    "description": "print JSON: with list, the pages and their "
                    "notes; with the others, the note as saved "
                    "(with remove, as it was), its page, and its "
                    "basedir",
                    "environment": "ROTARI_NOTES_JSON",
                    "name": "json",
                },
            ],
            "name": "notes",
            "positional": "[TEXT | ID [TEXT]] [-- COMMAND]",
            "subcommands": [
                {
                    "description": "list the notes of every page, or of "
                    "one page, read-only",
                    "name": "list",
                },
                {
                    "description": "print the note with ID, and where the "
                    "files of its document are; --json adds "
                    "every earlier revision",
                    "name": "show",
                },
                {
                    "description": "put a note with TEXT, a document "
                    "(--from), a link (--url), or an app "
                    "(--app) on a page, a run, or an "
                    "attempt",
                    "name": "add",
                },
                {
                    "description": "replace the text, the title, the "
                    "document, the link, or the app of the "
                    "note with ID; what it said stays "
                    "readable with show --revision",
                    "name": "update",
                },
                {
                    "description": "add TEXT on a new line to the note with ID",
                    "name": "append",
                },
                {
                    "description": "take the note with ID off its page; "
                    "its record stays in the notes file",
                    "name": "remove",
                },
            ],
        },
        {
            "description": "keep sticky notes on Web UI pages: a word for whoever "
            "opens the page next",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "with add, put the note on the project's "
                    "page, project/NAME, when --page is not given",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "the Web UI page, such as /, project/NAME, or "
                    "project/NAME/run/RUN_ID, or a run ID or an "
                    "attempt ID for the run's page: with list, "
                    "only its notes; with add, where the note "
                    "goes (without it, the project's page when a "
                    "project name is given, or else /); with the "
                    "others, look for the note only there (needed "
                    "when its ID is on more than one page)",
                    "name": "page",
                    "value_name": "PAGE",
                },
                {
                    "command_line_only": True,
                    "description": "with list, only the notes whose text "
                    "contains every word of TEXT, ignoring case",
                    "name": "search",
                    "value_name": "TEXT",
                },
                {
                    "command_line_only": True,
                    "description": "with list, the notes of every known state "
                    "directory (the registered ones and the "
                    "default one), each under its path; cannot be "
                    "combined with --basedir",
                    "name": "all-basedirs",
                },
                {
                    "description": "print JSON: with list, the pages and their "
                    "notes; with the others, the note as saved "
                    "(with remove, as it was), its page, and its "
                    "basedir",
                    "environment": "ROTARI_STICKIES_JSON",
                    "name": "json",
                },
                {
                    "command_line_only": True,
                    "description": "with add, also put the note in the Web inbox "
                    "as a notification",
                    "name": "notify",
                },
            ],
            "name": "stickies",
            "positional": "[TEXT | ID [TEXT]]",
            "subcommands": [
                {
                    "description": "list the notes of every page, or of "
                    "one page, read-only",
                    "name": "list",
                },
                {"description": "print the note with ID", "name": "show"},
                {
                    "description": "put a note with TEXT on a page, after "
                    "the notes already there",
                    "name": "add",
                },
                {
                    "description": "replace the text of the note with ID",
                    "name": "update",
                },
                {
                    "description": "add TEXT on a new line to the note with ID",
                    "name": "append",
                },
                {"description": "delete the note with ID", "name": "remove"},
            ],
        },
        {
            "description": "list every recorded run in this state directory, "
            "without modifying state",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "show only this run",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "print machine-readable run and attempt states",
                    "name": "json",
                },
            ],
            "name": "status",
            "positional": "[PROJECT]",
        },
        {
            "description": "list runs, summarize one run, or compare two runs",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "run to summarize or compare instead of "
                    "positional IDs; may be repeated",
                    "name": "run-id",
                    "repeated": True,
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "follow each job of the one given run through "
                    "later retries, copies, and runs that added "
                    "it again by name, and show its newest run, "
                    "job ID, and status there",
                    "name": "latest",
                },
                {
                    "description": "print the lineage, summary, or comparison as JSON",
                    "environment": "ROTARI_LINEAGE_JSON",
                    "name": "json",
                },
            ],
            "name": "lineage",
            "positional": "[RUN_ID ...]",
        },
        {
            "description": "list running and recently finished jobs across known "
            "state directories",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "master registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
                {
                    "description": "output fields; use %s %b %p %a %n %c %t %f "
                    "%e %h %l (%t is submitted time, %f finished "
                    "time, %h the hosts, %l the attempt label)",
                    "environment": "ROTARI_JOBS_FORMAT",
                    "name": "format",
                    "value_name": "FORMAT",
                },
                {
                    "description": "include jobs finished within this duration "
                    "(default 1d), such as 24h or 7d; unfinished "
                    "jobs are always included",
                    "environment": "ROTARI_JOBS_SINCE",
                    "name": "since",
                    "value_name": "DURATION",
                },
                {
                    "description": "print machine-readable JSON; not with --format",
                    "environment": "ROTARI_JOBS_JSON",
                    "name": "json",
                },
                {
                    "command_line_only": True,
                    "description": "list only jobs in these state groups, "
                    "comma-separated: running (running, waiting, "
                    "pending, suspended), failed (failed, "
                    "blocked, cancelled), succeeded, or other "
                    "(unknown and the rest)",
                    "name": "show",
                    "value_name": "GROUPS",
                },
                {
                    "description": "add job names and elapsed times to the "
                    "default fields, keep the time zone, "
                    "(recorded), and the project and state "
                    "directory columns even when every job shares "
                    "them, and print whole state directories and "
                    "commands; not with --format or --json",
                    "environment": "ROTARI_JOBS_WIDE",
                    "name": "wide",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a failed result",
                    "name": "filter-failed",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs without a finished result",
                    "name": "filter-unfinished",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a successful result",
                    "name": "filter-success",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-failed",
                    "name": "failed",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-unfinished",
                    "name": "unfinished",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-success",
                    "name": "success",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in the running state",
                    "name": "filter-running",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-running",
                    "name": "running",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in the waiting state",
                    "name": "filter-waiting",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-waiting",
                    "name": "waiting",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in the suspended state",
                    "name": "filter-suspended",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-suspended",
                    "name": "suspended",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in the pending state",
                    "name": "filter-pending",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-pending",
                    "name": "pending",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in the unknown state",
                    "name": "filter-unknown",
                },
                {
                    "command_line_only": True,
                    "description": "short form of --filter-unknown",
                    "name": "unknown",
                },
            ],
            "name": "jobs",
            "positional": "[PROJECT]",
        },
        {
            "description": "summarize per host how job attempts across known state "
            "directories ended there, with possible node issues and "
            "probe facts; what jobs saw, not the hosts' current "
            "state",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "master registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
                {
                    "description": "include attempts last seen within this "
                    "duration (default 7d), such as 24h or 30d; "
                    "running attempts are always included",
                    "environment": "ROTARI_HOST_REPORT_SINCE",
                    "name": "since",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "list every host in the text report, not only "
                    "the first 20; --json always lists every host",
                    "name": "all",
                },
                {
                    "description": "print machine-readable JSON",
                    "environment": "ROTARI_HOST_REPORT_JSON",
                    "name": "json",
                },
            ],
            "name": "host-report",
            "positional": "[PROJECT]",
        },
        {
            "description": "summarize wall time and allocated CPU/GPU "
            "resource-hours across job attempts, with optional "
            "duration estimates by script",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "master registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
                {
                    "description": "group by a tag key, project, script, stage, "
                    "job-name, run-id, or job-id; may be repeated",
                    "environment": "ROTARI_USAGE_BY",
                    "name": "by",
                    "repeated": True,
                    "value_name": "KEY",
                },
                {
                    "description": "include attempts started within this window "
                    "(default 30d), such as 24h or 7d",
                    "environment": "ROTARI_USAGE_SINCE",
                    "name": "since",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "limit usage to one run (requires a project); "
                    "without --since, include the whole run",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "include only successful attempts",
                    "name": "success",
                },
                {
                    "command_line_only": True,
                    "description": "estimate median, range, sample count, and "
                    "match level for each script using successful "
                    "attempts of the last 90 days",
                    "name": "estimate",
                },
                {
                    "command_line_only": True,
                    "description": "also list each group's attempts with run, "
                    "job, start, wall time, CPU/GPU counts, "
                    "resource-hours, and outcome",
                    "name": "attempts",
                },
                {
                    "description": "print machine-readable JSON",
                    "environment": "ROTARI_USAGE_JSON",
                    "name": "json",
                },
            ],
            "name": "usage",
            "positional": "[PROJECT]",
        },
        {
            "description": "wait for selected runs; a project snapshots its "
            "currently active runs",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "when the wait client is killed or its "
                    "terminal closes, detach or cancel selected "
                    "runs (default detach); Ctrl-D or the end of "
                    "terminal input always detaches",
                    "environment": "ROTARI_DISCONNECT_ACTION",
                    "name": "disconnect-action",
                    "value_name": "ACTION",
                    "values": ["detach", "cancel"],
                },
                {
                    "description": "run ID; may be repeated",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "repeated": True,
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "description": "maximum wait duration",
                    "environment": "ROTARI_WAIT_TIMEOUT",
                    "name": "timeout",
                    "value_name": "DURATION",
                },
                {
                    "description": "return as soon as a job of the run has "
                    "failed with no retry left, without waiting "
                    "for the rest",
                    "environment": "ROTARI_WAIT_UNTIL_FAILURE",
                    "name": "until-failure",
                },
                {
                    "command_line_only": True,
                    "description": "return as soon as one selected run ends, "
                    "like a shell's wait -n, and name the runs "
                    "still running, which continue",
                    "name": "any",
                },
                {
                    "description": "print each completed run as one JSON object",
                    "environment": "ROTARI_WAIT_JSON",
                    "name": "json",
                },
                {
                    "description": "suppress normal progress and completion "
                    "output; keep failure diagnostics and JSON "
                    "results",
                    "environment": "ROTARI_WAIT_QUIET",
                    "name": "quiet",
                },
                {
                    "description": "without a selector, wait for every active "
                    "run in the basedir, not only those started "
                    "from this shell",
                    "environment": "ROTARI_WAIT_ALL",
                    "name": "all",
                },
            ],
            "name": "wait",
            "positional": "[PROJECT_OR_RUN_NAME_OR_RUN_ID ...]",
        },
        {
            "description": "add a command to a queue",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "job executor",
                    "environment": "ROTARI_EXECUTOR",
                    "name": "executor",
                    "short": "e",
                    "value_name": "EXECUTOR",
                    "values": ["condor", "local", "lsf", "pbs", "sge", "slurm", "ssh"],
                },
                {
                    "description": "option passed to the executor "
                    "(sbatch/qsub/bsub/condor_submit/ssh); each "
                    "value is split into words by shell quoting "
                    "rules; replaces the run's executor options "
                    "for this job; may be repeated",
                    "environment": "ROTARI_EXECUTOR_OPTIONS",
                    "name": "executor-option",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "executor profile, a [profiles.NAME] config "
                    "table: the jobs get its executor and "
                    "executor options as if given with --executor "
                    "and --executor-option, in place of "
                    "configured ones, and --executor-option "
                    "values are appended; not with --executor; an "
                    "empty NAME uses no profile",
                    "environment": "ROTARI_ADD_PROFILE",
                    "name": "profile",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "stdout destination; stderr also goes here "
                    "unless --error is specified; may be repeated",
                    "name": "output",
                    "repeated": True,
                    "value_name": "FILE",
                },
                {
                    "command_line_only": True,
                    "description": "stderr destination; defaults to --output "
                    "destinations; may be repeated",
                    "name": "error",
                    "repeated": True,
                    "value_name": "FILE",
                },
                {
                    "command_line_only": True,
                    "description": "a file or directory the job writes or reads, "
                    "recorded as an artifact candidate of each "
                    "attempt besides the paths found statically "
                    "in the job definition, which misses paths "
                    "built at runtime; $ROTARI_ARRAY_TASK_ID, "
                    "$ROTARI_JOB_DIR, and the job's --env and "
                    "matrix variables expand; may be repeated",
                    "name": "artifact",
                    "repeated": True,
                    "value_name": "PATH",
                },
                {
                    "command_line_only": True,
                    "description": "warn when this job does not write a file "
                    "matching the pattern, which may use the "
                    "job's --env and matrix variables, "
                    "$ROTARI_ARRAY_TASK_ID, and $ROTARI_JOB_DIR; "
                    "may be repeated",
                    "name": "expect-written",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "fail this job when it does not write a file "
                    "matching the pattern, which may use the "
                    "job's --env and matrix variables, "
                    "$ROTARI_ARRAY_TASK_ID, and $ROTARI_JOB_DIR; "
                    "may be repeated",
                    "name": "require-written",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "fail this job before its command starts when "
                    "PATH is not readable on the node it runs on "
                    "(a directory must also be searchable); PATH "
                    "is literal, without ~ or variable expansion, "
                    "and absolute or relative to the job's "
                    "working directory; may be repeated",
                    "name": "require-readable",
                    "repeated": True,
                    "value_name": "PATH",
                },
                {
                    "command_line_only": True,
                    "description": "fail this job before its command starts "
                    "unless rotari probe finds at least N GPUs "
                    "its process can use on the node, 0 to 100000 "
                    "(see rotari probe; needs this rotari binary "
                    "at the same path on the node); a profile's "
                    "value is replaced; not part of the job's "
                    "definition",
                    "name": "require-gpus",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "fail this job before its command starts "
                    "unless rotari probe finds DIR writable with "
                    "at least SIZE free on the node, such as "
                    "/scratch=50G (K, M, G, T, P are powers of "
                    "1024; DIR is literal and absolute or "
                    "relative to the job's working directory; "
                    "needs this rotari binary at the same path on "
                    "the node); may be repeated, once per DIR; "
                    "replaces a profile's entry for the same DIR; "
                    "not part of the job's definition",
                    "name": "require-free",
                    "repeated": True,
                    "value_name": "DIR=SIZE",
                },
                {
                    "command_line_only": True,
                    "description": "internal log mode",
                    "name": "log-mode",
                    "value_name": "MODE",
                    "values": ["merge", "separate"],
                },
                {
                    "command_line_only": True,
                    "description": "external output file mode",
                    "name": "open-mode",
                    "value_name": "MODE",
                    "values": ["append", "truncate"],
                },
                {
                    "description": "working directory for the job; by default, "
                    "the directory where rotari run or retry is "
                    "started",
                    "environment": "ROTARI_ADD_WORKING_DIRECTORY",
                    "name": "working-directory",
                    "value_name": "DIR",
                },
                {
                    "description": "environment variable for the job; may be repeated",
                    "environment": "ROTARI_ADD_ENV",
                    "name": "env",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "description": "job name label",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "value_name": "NAME",
                },
                {
                    "description": "stage that contains the job",
                    "environment": "ROTARI_ADD_STAGE",
                    "name": "stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "a KEY=VALUE tag on the job, shown by show "
                    "and selected by --filter-tag; KEY is up to "
                    "64 letters, digits, '_', '-', or '.'; not "
                    "part of the job's definition, so "
                    "--filter-changed ignores it; may be repeated",
                    "name": "tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "fallback GPU count if the wrapper cannot "
                    "detect one, 0 to 100000; does not reserve "
                    "GPUs; detected counts take precedence; the "
                    "job sees the resolved count as "
                    "ROTARI_GPU_COUNT; not part of the job's "
                    "definition, so --filter-changed ignores it",
                    "name": "assume-gpus",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "fallback CPU core count if the wrapper "
                    "cannot detect one, 1 to 100000; does not "
                    "reserve CPUs; detected counts take "
                    "precedence; the job sees the resolved count "
                    "as ROTARI_CPU_COUNT; not part of the job's "
                    "definition, so --filter-changed ignores it",
                    "name": "assume-cpus",
                    "value_name": "N",
                },
                {
                    "description": "a prerequisite that must succeed first: the "
                    "name of a job, stage, array, or matrix, or a "
                    "job ID (an array's ID stands for all its "
                    "tasks); may be repeated",
                    "environment": "ROTARI_ADD_DEPENDS_ON",
                    "name": "depends-on",
                    "repeated": True,
                    "value_name": "NAME|ID",
                },
                {
                    "description": "a prerequisite, by name or job ID, that must "
                    "finish first, whatever its result; may be "
                    "repeated",
                    "environment": "ROTARI_ADD_DEPENDS_ON_FINISHED",
                    "name": "depends-on-finished",
                    "repeated": True,
                    "value_name": "NAME|ID",
                },
                {
                    "description": "name of an array or matrix: each task of "
                    "this array, or member of this matrix, waits "
                    "only for its counterparts there to succeed "
                    "(the same task ID, the same values of shared "
                    "matrix keys); may be repeated",
                    "environment": "ROTARI_ADD_DEPENDS_ON_TASK",
                    "name": "depends-on-task",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "description": "like --depends-on-task, but the counterparts "
                    "only need to finish, whatever their result; "
                    "may be repeated",
                    "environment": "ROTARI_ADD_DEPENDS_ON_TASK_FINISHED",
                    "name": "depends-on-task-finished",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "stop the job this long after it starts, such "
                    "as 90m or 2h; it then fails with exit code "
                    "124",
                    "name": "timeout",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "cancel the job if the scheduler has not "
                    "started it this long after rotari submitted "
                    "it, such as 30m (1m to 720h); it then fails "
                    "as not started, on no host; needs the job's "
                    "own slurm, pbs, lsf, sge, or condor executor "
                    "(-e, a profile, or the configured one); time "
                    "waiting in rotari, such as for a concurrency "
                    "limit, does not count",
                    "name": "pending-limit",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "retry the job up to N times when it fails, "
                    "instead of the run's --retry; 0 disables "
                    "retries",
                    "name": "retry",
                    "value_name": "N",
                },
                {
                    "description": "wait this long before the job's first retry, "
                    "such as 30s; retries are immediate by "
                    "default",
                    "environment": "ROTARI_ADD_RETRY_DELAY",
                    "name": "retry-delay",
                    "value_name": "DURATION",
                },
                {
                    "description": "multiply the retry delay by this factor for "
                    "each further retry, such as 2",
                    "environment": "ROTARI_ADD_RETRY_BACKOFF",
                    "name": "retry-backoff",
                    "value_name": "FACTOR",
                },
                {
                    "description": "upper limit of the retry delay, such as 10m",
                    "environment": "ROTARI_ADD_RETRY_MAX_DELAY",
                    "name": "retry-max-delay",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "retry only failures matching one of these "
                    "conditions: exit:N[,N...], kind:KIND, or "
                    "cause:NAME; replaces the run's conditions "
                    "for this job; may be repeated",
                    "name": "retry-on",
                    "repeated": True,
                    "value_name": "CONDITION",
                },
                {
                    "command_line_only": True,
                    "description": "never retry failures matching one of these "
                    "conditions, checked before --retry-on: "
                    "exit:N[,N...], kind:KIND, or cause:NAME; "
                    "replaces the run's conditions for this job; "
                    "may be repeated",
                    "name": "no-retry-on",
                    "repeated": True,
                    "value_name": "CONDITION",
                },
                {
                    "description": "create an array job range or selected tasks",
                    "environment": "ROTARI_ARRAY_RANGE",
                    "name": "array",
                    "value_name": "FIRST-LAST|TASK[,TASK...]",
                },
                {
                    "description": "run at most N tasks of the array at once, on "
                    "every executor; requires --array",
                    "environment": "ROTARI_ADD_ARRAY_CONCURRENCY",
                    "name": "array-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "expand a command into jobs from "
                    "KEY=VALUE[,VALUE...] dimensions; may be "
                    "repeated",
                    "environment": "ROTARI_ADD_MATRIX",
                    "name": "matrix",
                    "repeated": True,
                    "value_name": "KEY=VALUE[,VALUE...]",
                },
                {
                    "command_line_only": True,
                    "description": "exclude matrix combinations matching "
                    "KEY=VALUE[,KEY=VALUE...]; requires --matrix "
                    "and may be repeated",
                    "name": "matrix-exclude",
                    "repeated": True,
                    "value_name": "KEY=VALUE[,KEY=VALUE...]",
                },
                {
                    "command_line_only": True,
                    "description": "print allocated job IDs or the dry-run "
                    "preview as JSON",
                    "name": "json",
                },
                {
                    "description": "suppress success output",
                    "environment": "ROTARI_ADD_QUIET",
                    "name": "quiet",
                },
                {
                    "command_line_only": True,
                    "description": "print what the command would change, and the "
                    "project revision, without writing",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "apply only if the project revision is still "
                    "this one, as printed by --dry-run",
                    "name": "if-revision",
                    "value_name": "REVISION",
                },
            ],
            "name": "add",
            "notes": "Missing environment keys: add automatically warns when "
            "explicit --env keys used for the same script last time are "
            "omitted. It does not infer required variables from the "
            "script; validate them in the script.\n"
            "\n"
            "Output checks and finish hooks: see rotari run --help.",
            "positional": "<command ...>",
        },
        {
            "description": "copy the latest run's jobs into the queue",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "source run ID; defaults to the latest run",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "copy into this project's queue instead, "
                    "creating the project if needed; the copied "
                    "jobs are unfinished there",
                    "name": "to-project",
                    "value_name": "NAME",
                },
                {
                    "description": "short form of --filter-failed",
                    "environment": "ROTARI_COPY_FAILED",
                    "name": "failed",
                },
                {
                    "description": "short form of --filter-unfinished",
                    "environment": "ROTARI_COPY_UNFINISHED",
                    "name": "unfinished",
                },
                {
                    "description": "short form of --filter-success",
                    "environment": "ROTARI_COPY_SUCCESS",
                    "name": "success",
                },
                {
                    "description": "copy a job; may be repeated",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "repeated": True,
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "copy a job by name",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "value_name": "NAME",
                },
                {
                    "description": "only copy jobs in this stage, narrowed by "
                    "any result filter",
                    "environment": "ROTARI_COPY_STAGE",
                    "name": "stage",
                    "value_name": "STAGE",
                },
                {
                    "description": "only copy jobs of this matrix, named by its "
                    "base job name, narrowed by any result filter",
                    "environment": "ROTARI_COPY_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "description": "append to a non-empty queue",
                    "environment": "ROTARI_COPY_APPEND",
                    "name": "append",
                },
                {
                    "description": "replace a non-empty queue",
                    "environment": "ROTARI_COPY_OVERWRITE",
                    "name": "overwrite",
                },
                {
                    "description": "suppress success output",
                    "environment": "ROTARI_COPY_QUIET",
                    "name": "quiet",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a failed result",
                    "name": "filter-failed",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs without a finished result",
                    "name": "filter-unfinished",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a successful result",
                    "name": "filter-success",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this exit code; may be repeated",
                    "name": "filter-exit-code",
                    "repeated": True,
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this failure kind; may be repeated",
                    "name": "filter-failure-kind",
                    "repeated": True,
                    "value_name": "KIND",
                    "values": [
                        "timeout",
                        "cancelled",
                        "blocked",
                        "oom",
                        "signal",
                        "missing_written",
                        "unreadable_path",
                        "unmet_requirement",
                        "budget",
                        "error",
                    ],
                },
                {
                    "command_line_only": True,
                    "description": "select failed jobs matching a current "
                    "diagnosis rule; may be repeated",
                    "name": "filter-diagnosis",
                    "repeated": True,
                    "value_name": "VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select failed jobs that failure summaries "
                    "group under this cause; may be repeated",
                    "name": "filter-failure-cause",
                    "repeated": True,
                    "value_name": "CAUSE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs run on a matching host: the "
                    "hostname the job recorded or, for a job on "
                    "one Slurm node, the node's Slurm name; may "
                    "be repeated",
                    "name": "filter-host",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose attempt label, written to "
                    "$ROTARI_LABEL_FILE, matches this Go regexp",
                    "name": "filter-label",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started at or after this time",
                    "name": "filter-started-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started before this time",
                    "name": "filter-started-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs finished at or after this time",
                    "name": "filter-finished-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs finished before this time",
                    "name": "filter-finished-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running at least this long",
                    "name": "filter-longer-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running less than this long",
                    "name": "filter-shorter-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "print what the command would change, and the "
                    "project revision, without writing",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "apply only if the project revision is still "
                    "this one, as printed by --dry-run",
                    "name": "if-revision",
                    "value_name": "REVISION",
                },
            ],
            "name": "copy",
            "positional": "[RUN_ID]",
        },
        {
            "description": "execute queued commands, optionally selecting jobs from "
            "a run; jobs that depend on a selected job execute too",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "build the run from this saved run without "
                    "changing the next queue; without it, a "
                    "result filter copies the latest run only "
                    "into an empty queue and otherwise uses the "
                    "queued jobs",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "when starting from a saved run in this "
                    "project, append each executed job's saved "
                    "resubmit options after its normal options; "
                    "not with --smoke",
                    "name": "use-resubmit-options",
                },
                {
                    "command_line_only": True,
                    "description": "start the run in this project instead, "
                    "creating it if needed, from the selected "
                    "jobs of the saved run (--run-id, else the "
                    "latest run); all of them execute there and "
                    "no result is carried",
                    "name": "to-project",
                    "value_name": "NAME",
                },
                {
                    "description": "run name label",
                    "environment": "ROTARI_RUN_NAME",
                    "name": "run-name",
                    "value_name": "NAME",
                },
                {
                    "description": "who starts the run, such as an agent's name; "
                    "recorded with the run and shown by show, "
                    "runs, lineage, and the Web Activity page",
                    "environment": "ROTARI_ACTOR",
                    "name": "actor",
                    "value_name": "LABEL",
                },
                {
                    "command_line_only": True,
                    "description": "why this run is made; recorded with the run "
                    "and shown by show and lineage; add more "
                    "later with rotari notes add",
                    "name": "note",
                    "value_name": "TEXT",
                },
                {
                    "description": "most local jobs running at once; 0 or unset: "
                    "no limit",
                    "environment": "ROTARI_RUN_LOCAL_CONCURRENCY",
                    "name": "local-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "most jobs submitted at once to each other "
                    "executor (SSH, Slurm, PBS, LSF, SGE, "
                    "HTCondor) without its own "
                    "--<executor>-concurrency; 0 or unset: no "
                    "limit",
                    "environment": "ROTARI_RUN_BATCH_CONCURRENCY",
                    "name": "batch-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "most of the run's jobs running or submitted "
                    "at once, on every executor; 0 or unset: no "
                    "limit; to count the jobs of every run of a "
                    "project, basedir, or masterdir, set total in "
                    "the config table [concurrency.project], "
                    "[concurrency.basedir], or "
                    "[concurrency.global]",
                    "environment": "ROTARI_RUN_TOTAL_CONCURRENCY",
                    "name": "total-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "most of the run's jobs running or submitted "
                    "at once with each value of tag KEY, such as "
                    "idea=10; jobs without the tag are not "
                    "limited; may be repeated; to count the jobs "
                    "of every run of a project, basedir, or "
                    "masterdir, set tag.KEY in the config table "
                    "[concurrency.project], "
                    "[concurrency.basedir], or "
                    "[concurrency.global]",
                    "environment": "ROTARI_RUN_TAG_CONCURRENCY",
                    "name": "tag-concurrency",
                    "repeated": True,
                    "value_name": "KEY=N",
                },
                {
                    "description": "retry failed jobs up to N times; explicit "
                    "cancellations are not retried",
                    "environment": "ROTARI_RUN_RETRY",
                    "name": "retry",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "retry only failures matching one of these "
                    "conditions: exit:N[,N...], kind:KIND, or "
                    "cause:NAME; jobs with their own conditions "
                    "keep them; may be repeated",
                    "name": "retry-on",
                    "repeated": True,
                    "value_name": "CONDITION",
                },
                {
                    "command_line_only": True,
                    "description": "never retry failures matching one of these "
                    "conditions, checked before --retry-on; jobs "
                    "with their own conditions keep them; may be "
                    "repeated",
                    "name": "no-retry-on",
                    "repeated": True,
                    "value_name": "CONDITION",
                },
                {
                    "description": "short form of --filter-failed; only execute "
                    "failed jobs, others carry forward their "
                    "previous result",
                    "environment": "ROTARI_RUN_FAILED",
                    "name": "failed",
                },
                {
                    "description": "short form of --filter-unfinished; only "
                    "execute unfinished jobs, others carry "
                    "forward their previous result",
                    "environment": "ROTARI_RUN_UNFINISHED",
                    "name": "unfinished",
                },
                {
                    "description": "short form of --filter-success; only execute "
                    "successful jobs, others carry forward their "
                    "previous result",
                    "environment": "ROTARI_RUN_SUCCESS",
                    "name": "success",
                },
                {
                    "description": "only execute this job and the jobs that "
                    "depend on it, through --depends-on, "
                    "--depends-on-finished, or --depends-on-task; "
                    "may be repeated; not with a result filter; "
                    "others carry forward their previous result",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "repeated": True,
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "only execute this job by name",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "value_name": "NAME",
                },
                {
                    "description": "only execute jobs in this stage, narrowed by "
                    "any result filter; others carry forward "
                    "their previous result",
                    "environment": "ROTARI_RUN_STAGE",
                    "name": "stage",
                    "value_name": "STAGE",
                },
                {
                    "description": "only execute jobs of this matrix, named by "
                    "its base job name, narrowed by any result "
                    "filter; others carry forward their previous "
                    "result",
                    "environment": "ROTARI_RUN_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "description": "with a result filter, select array jobs per "
                    "task instead of all-or-nothing (default "
                    "true); pass =false to re-execute the whole "
                    "array when any task matches",
                    "environment": "ROTARI_RUN_PARTIAL_ARRAY",
                    "name": "partial-array",
                },
                {
                    "description": "return after starting the run",
                    "environment": "ROTARI_RUN_ASYNC",
                    "name": "async",
                },
                {
                    "command_line_only": True,
                    "description": "print the run ID and attempt states, or the "
                    "dry-run plan, as JSON",
                    "name": "json",
                },
                {
                    "description": "when the client is killed or its terminal "
                    "closes, detach or cancel (default detach); "
                    "Ctrl-D or the end of terminal input always "
                    "detaches",
                    "environment": "ROTARI_DISCONNECT_ACTION",
                    "name": "disconnect-action",
                    "value_name": "ACTION",
                    "values": ["detach", "cancel"],
                },
                {
                    "description": "suppress progress and completion output",
                    "environment": "ROTARI_RUN_QUIET",
                    "name": "quiet",
                },
                {
                    "description": "execution executor override",
                    "environment": "ROTARI_EXECUTOR",
                    "name": "executor",
                    "short": "e",
                    "value_name": "EXECUTOR",
                    "values": ["condor", "local", "lsf", "pbs", "sge", "slurm", "ssh"],
                },
                {
                    "command_line_only": True,
                    "description": "caller environment propagation mode (default ALL)",
                    "name": "env",
                    "value_name": "ALL|NONE",
                    "values": ["ALL", "NONE"],
                },
                {
                    "description": "save the values of the environment the jobs "
                    "inherit, secrets included, in a file only "
                    "you can read, until the run finishes, so "
                    "that rotari continue restores them if the "
                    "run is interrupted",
                    "environment": "ROTARI_RUN_SAVE_ENV",
                    "name": "save-env",
                },
                {
                    "command_line_only": True,
                    "description": "always: notify how the run ended, whatever "
                    "run_success and run_failure in "
                    "notifications.toml select; never: notify "
                    "nothing of this run (default: as "
                    "notifications.toml says)",
                    "name": "notify",
                    "value_name": "WHEN",
                    "values": ["always", "never"],
                },
                {
                    "command_line_only": True,
                    "description": "job identity matching",
                    "name": "match-by",
                    "value_name": "MODE",
                    "values": ["job-id", "fingerprint", "id-and-fingerprint"],
                },
                {
                    "description": "option passed to the executor "
                    "(sbatch/qsub/bsub/condor_submit/ssh) of jobs "
                    "without their own; each value is split into "
                    "words by shell quoting rules; may be "
                    "repeated",
                    "environment": "ROTARI_EXECUTOR_OPTIONS",
                    "name": "executor-option",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "record which files under this directory, "
                    "absolute or relative to each job's working "
                    "directory, each attempt changed, and warn "
                    "when another job also wrote one; not for SSH "
                    "jobs; may be repeated",
                    "environment": "ROTARI_WATCH_DIR",
                    "name": "watch-dir",
                    "repeated": True,
                    "value_name": "DIR",
                },
                {
                    "description": "warn when a successful job wrote no file "
                    "matching this pattern; relative to each "
                    "job's working directory or absolute; "
                    "requires --watch-dir, not supported for SSH; "
                    "does not change success or retry selection; "
                    "may be repeated",
                    "environment": "ROTARI_EXPECT_WRITTEN",
                    "name": "expect-written",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "instead, try each job the run would execute "
                    "once, changed as the [smoke] config section "
                    "says (such as a shorter size and a time "
                    "limit) and with ROTARI_SMOKE=1, in the "
                    "project PROJECT.smoke, leaving this "
                    "project's queue and history unchanged; "
                    "reports whether each job passed: exited 0 "
                    "and wrote each expect_written file",
                    "name": "smoke",
                },
                {
                    "command_line_only": True,
                    "description": "with --smoke, start the real run with the "
                    "same selection and options once every job "
                    "passed; when any failed, start nothing and "
                    "exit non-zero",
                    "name": "then-run",
                },
                {
                    "command_line_only": True,
                    "description": "with --smoke, set this variable in each job, "
                    "over its own value and the [smoke] env; may "
                    "be repeated",
                    "name": "smoke-env",
                    "repeated": True,
                    "value_name": "NAME=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "with --smoke, give each job this executor "
                    "option instead of its own and the [smoke] "
                    "executor options; may be repeated",
                    "name": "smoke-executor-option",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "command_line_only": True,
                    "description": "with --smoke, each job's timeout instead of "
                    "its own and the [smoke] timeout, such as 5m",
                    "name": "smoke-timeout",
                    "value_name": "DURATION",
                },
                {
                    "description": "SSH executor concurrency",
                    "environment": "ROTARI_RUN_SSH_CONCURRENCY",
                    "name": "ssh-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "SSH executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_SSH_OPTIONS",
                    "name": "ssh-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "Slurm executor concurrency",
                    "environment": "ROTARI_RUN_SLURM_CONCURRENCY",
                    "name": "slurm-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "Slurm executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_SLURM_OPTIONS",
                    "name": "slurm-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum Slurm submission interval",
                    "environment": "ROTARI_RUN_SLURM_SUBMIT_INTERVAL",
                    "name": "slurm-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient Slurm "
                    "submission failures",
                    "environment": "ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT",
                    "name": "slurm-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "description": "PBS executor concurrency",
                    "environment": "ROTARI_RUN_PBS_CONCURRENCY",
                    "name": "pbs-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "PBS executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_PBS_OPTIONS",
                    "name": "pbs-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum PBS submission interval",
                    "environment": "ROTARI_RUN_PBS_SUBMIT_INTERVAL",
                    "name": "pbs-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient PBS submission "
                    "failures",
                    "environment": "ROTARI_RUN_PBS_SUBMIT_RETRY_LIMIT",
                    "name": "pbs-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "description": "LSF executor concurrency",
                    "environment": "ROTARI_RUN_LSF_CONCURRENCY",
                    "name": "lsf-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "LSF executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_LSF_OPTIONS",
                    "name": "lsf-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum LSF submission interval",
                    "environment": "ROTARI_RUN_LSF_SUBMIT_INTERVAL",
                    "name": "lsf-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient LSF submission "
                    "failures",
                    "environment": "ROTARI_RUN_LSF_SUBMIT_RETRY_LIMIT",
                    "name": "lsf-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "description": "SGE executor concurrency",
                    "environment": "ROTARI_RUN_SGE_CONCURRENCY",
                    "name": "sge-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "SGE executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_SGE_OPTIONS",
                    "name": "sge-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum SGE submission interval",
                    "environment": "ROTARI_RUN_SGE_SUBMIT_INTERVAL",
                    "name": "sge-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient SGE submission "
                    "failures",
                    "environment": "ROTARI_RUN_SGE_SUBMIT_RETRY_LIMIT",
                    "name": "sge-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "description": "HTCondor executor concurrency",
                    "environment": "ROTARI_RUN_CONDOR_CONCURRENCY",
                    "name": "condor-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "HTCondor submit commands as KEY=VALUE, such "
                    "as request_gpus=1; may be repeated",
                    "environment": "ROTARI_RUN_CONDOR_OPTIONS",
                    "name": "condor-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum HTCondor submission interval",
                    "environment": "ROTARI_RUN_CONDOR_SUBMIT_INTERVAL",
                    "name": "condor-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient HTCondor "
                    "submission failures",
                    "environment": "ROTARI_RUN_CONDOR_SUBMIT_RETRY_LIMIT",
                    "name": "condor-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a failed result",
                    "name": "filter-failed",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs without a finished result",
                    "name": "filter-unfinished",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a successful result",
                    "name": "filter-success",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this exit code; may be repeated",
                    "name": "filter-exit-code",
                    "repeated": True,
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this failure kind; may be repeated",
                    "name": "filter-failure-kind",
                    "repeated": True,
                    "value_name": "KIND",
                    "values": [
                        "timeout",
                        "cancelled",
                        "blocked",
                        "oom",
                        "signal",
                        "missing_written",
                        "unreadable_path",
                        "unmet_requirement",
                        "budget",
                        "error",
                    ],
                },
                {
                    "command_line_only": True,
                    "description": "select failed jobs matching a current "
                    "diagnosis rule; may be repeated",
                    "name": "filter-diagnosis",
                    "repeated": True,
                    "value_name": "VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select failed jobs that failure summaries "
                    "group under this cause; may be repeated",
                    "name": "filter-failure-cause",
                    "repeated": True,
                    "value_name": "CAUSE",
                },
                {
                    "command_line_only": True,
                    "description": "select queued jobs whose definition changed "
                    "from the reference run",
                    "name": "filter-changed",
                },
                {
                    "command_line_only": True,
                    "description": "select queued jobs with no matching job in "
                    "the reference run",
                    "name": "filter-new",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs run on a matching host: the "
                    "hostname the job recorded or, for a job on "
                    "one Slurm node, the node's Slurm name; may "
                    "be repeated",
                    "name": "filter-host",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose attempt label, written to "
                    "$ROTARI_LABEL_FILE, matches this Go regexp",
                    "name": "filter-label",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started at or after this time",
                    "name": "filter-started-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started before this time",
                    "name": "filter-started-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs finished at or after this time",
                    "name": "filter-finished-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs finished before this time",
                    "name": "filter-finished-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running at least this long",
                    "name": "filter-longer-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running less than this long",
                    "name": "filter-shorter-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "print what the command would change, and the "
                    "queue and plan revision, without writing",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "apply only if the queue and plan revision is "
                    "still this one, as printed by --dry-run",
                    "name": "if-revision",
                    "value_name": "REVISION",
                },
            ],
            "name": "run",
            "notes": "Output checks: --watch-dir warns about overlapping writes "
            "after execution; it does not prevent overwrites. Run-level "
            "--expect-written warns about missing writes without changing "
            "success or retry selection; add --require-written to fail a "
            "job when one of its declared outputs is missing.\n"
            "\n"
            "Finish hooks: run rotari config --notifications, then set "
            "argv in the [command] section of notifications.toml. The hook "
            "runs on the coordinator for selected events; hook errors do "
            "not change job/run outcomes.",
            "positional": "[RUN_ID]",
        },
        {
            "description": "run failed and unfinished jobs; with --job-id, run "
            "those jobs; jobs that depend on them execute too",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "build the retry from this saved run without "
                    "changing the next queue; without it, retry "
                    "copies the latest run only into an empty "
                    "queue and otherwise uses the queued jobs",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "when starting from a saved run in this "
                    "project, append each executed job's saved "
                    "resubmit options after its normal options; "
                    "not with --smoke",
                    "name": "use-resubmit-options",
                },
                {
                    "command_line_only": True,
                    "description": "start the run in this project instead, "
                    "creating it if needed, from the selected "
                    "jobs of the saved run (--run-id, else the "
                    "latest run); all of them execute there and "
                    "no result is carried",
                    "name": "to-project",
                    "value_name": "NAME",
                },
                {
                    "description": "run name label",
                    "environment": "ROTARI_RUN_NAME",
                    "name": "run-name",
                    "value_name": "NAME",
                },
                {
                    "description": "who starts the run, such as an agent's name; "
                    "recorded with the run and shown by show, "
                    "runs, lineage, and the Web Activity page",
                    "environment": "ROTARI_ACTOR",
                    "name": "actor",
                    "value_name": "LABEL",
                },
                {
                    "command_line_only": True,
                    "description": "why this run is made; recorded with the run "
                    "and shown by show and lineage; add more "
                    "later with rotari notes add",
                    "name": "note",
                    "value_name": "TEXT",
                },
                {
                    "description": "most local jobs running at once; 0 or unset: "
                    "no limit",
                    "environment": "ROTARI_RUN_LOCAL_CONCURRENCY",
                    "name": "local-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "most jobs submitted at once to each other "
                    "executor (SSH, Slurm, PBS, LSF, SGE, "
                    "HTCondor) without its own "
                    "--<executor>-concurrency; 0 or unset: no "
                    "limit",
                    "environment": "ROTARI_RUN_BATCH_CONCURRENCY",
                    "name": "batch-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "most of the run's jobs running or submitted "
                    "at once, on every executor; 0 or unset: no "
                    "limit; to count the jobs of every run of a "
                    "project, basedir, or masterdir, set total in "
                    "the config table [concurrency.project], "
                    "[concurrency.basedir], or "
                    "[concurrency.global]",
                    "environment": "ROTARI_RUN_TOTAL_CONCURRENCY",
                    "name": "total-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "most of the run's jobs running or submitted "
                    "at once with each value of tag KEY, such as "
                    "idea=10; jobs without the tag are not "
                    "limited; may be repeated; to count the jobs "
                    "of every run of a project, basedir, or "
                    "masterdir, set tag.KEY in the config table "
                    "[concurrency.project], "
                    "[concurrency.basedir], or "
                    "[concurrency.global]",
                    "environment": "ROTARI_RUN_TAG_CONCURRENCY",
                    "name": "tag-concurrency",
                    "repeated": True,
                    "value_name": "KEY=N",
                },
                {
                    "description": "retry failed jobs up to N times; explicit "
                    "cancellations are not retried",
                    "environment": "ROTARI_RUN_RETRY",
                    "name": "retry",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "retry only failures matching one of these "
                    "conditions: exit:N[,N...], kind:KIND, or "
                    "cause:NAME; jobs with their own conditions "
                    "keep them; may be repeated",
                    "name": "retry-on",
                    "repeated": True,
                    "value_name": "CONDITION",
                },
                {
                    "command_line_only": True,
                    "description": "never retry failures matching one of these "
                    "conditions, checked before --retry-on; jobs "
                    "with their own conditions keep them; may be "
                    "repeated",
                    "name": "no-retry-on",
                    "repeated": True,
                    "value_name": "CONDITION",
                },
                {
                    "description": "only execute failed jobs, instead of failed "
                    "and unfinished jobs; others carry forward "
                    "their previous result",
                    "environment": "ROTARI_RUN_FAILED",
                    "name": "failed",
                },
                {
                    "description": "only execute unfinished jobs, instead of "
                    "failed and unfinished jobs; others carry "
                    "forward their previous result",
                    "environment": "ROTARI_RUN_UNFINISHED",
                    "name": "unfinished",
                },
                {
                    "description": "only execute successful jobs, instead of "
                    "failed and unfinished jobs; others carry "
                    "forward their previous result",
                    "environment": "ROTARI_RUN_SUCCESS",
                    "name": "success",
                },
                {
                    "description": "only execute this job and the jobs that "
                    "depend on it, through --depends-on, "
                    "--depends-on-finished, or --depends-on-task, "
                    "instead of failed and unfinished jobs; may "
                    "be repeated",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "repeated": True,
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "description": "only execute this job by name",
                    "environment": "ROTARI_JOB_NAME",
                    "name": "job-name",
                    "value_name": "NAME",
                },
                {
                    "description": "only retry jobs in this stage",
                    "environment": "ROTARI_RUN_STAGE",
                    "name": "stage",
                    "value_name": "STAGE",
                },
                {
                    "description": "only retry jobs of this matrix, named by its "
                    "base job name",
                    "environment": "ROTARI_RUN_MATRIX",
                    "name": "matrix",
                    "value_name": "NAME",
                },
                {
                    "description": "with a result filter, select array jobs per "
                    "task instead of all-or-nothing (default "
                    "true); pass =false to re-execute the whole "
                    "array when any task matches",
                    "environment": "ROTARI_RUN_PARTIAL_ARRAY",
                    "name": "partial-array",
                },
                {
                    "description": "return after starting the run",
                    "environment": "ROTARI_RUN_ASYNC",
                    "name": "async",
                },
                {
                    "command_line_only": True,
                    "description": "print the run ID and attempt states, or the "
                    "dry-run plan, as JSON",
                    "name": "json",
                },
                {
                    "description": "when the client is killed or its terminal "
                    "closes, detach or cancel (default detach); "
                    "Ctrl-D or the end of terminal input always "
                    "detaches",
                    "environment": "ROTARI_DISCONNECT_ACTION",
                    "name": "disconnect-action",
                    "value_name": "ACTION",
                    "values": ["detach", "cancel"],
                },
                {
                    "description": "suppress progress and completion output",
                    "environment": "ROTARI_RUN_QUIET",
                    "name": "quiet",
                },
                {
                    "description": "execution executor override",
                    "environment": "ROTARI_EXECUTOR",
                    "name": "executor",
                    "short": "e",
                    "value_name": "EXECUTOR",
                    "values": ["condor", "local", "lsf", "pbs", "sge", "slurm", "ssh"],
                },
                {
                    "command_line_only": True,
                    "description": "caller environment propagation mode (default ALL)",
                    "name": "env",
                    "value_name": "ALL|NONE",
                    "values": ["ALL", "NONE"],
                },
                {
                    "description": "save the values of the environment the jobs "
                    "inherit, secrets included, in a file only "
                    "you can read, until the run finishes, so "
                    "that rotari continue restores them if the "
                    "run is interrupted",
                    "environment": "ROTARI_RUN_SAVE_ENV",
                    "name": "save-env",
                },
                {
                    "command_line_only": True,
                    "description": "always: notify how the run ended, whatever "
                    "run_success and run_failure in "
                    "notifications.toml select; never: notify "
                    "nothing of this run (default: as "
                    "notifications.toml says)",
                    "name": "notify",
                    "value_name": "WHEN",
                    "values": ["always", "never"],
                },
                {
                    "command_line_only": True,
                    "description": "job identity matching",
                    "name": "match-by",
                    "value_name": "MODE",
                    "values": ["job-id", "fingerprint", "id-and-fingerprint"],
                },
                {
                    "description": "option passed to the executor "
                    "(sbatch/qsub/bsub/condor_submit/ssh) of jobs "
                    "without their own; each value is split into "
                    "words by shell quoting rules; may be "
                    "repeated",
                    "environment": "ROTARI_EXECUTOR_OPTIONS",
                    "name": "executor-option",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "record which files under this directory, "
                    "absolute or relative to each job's working "
                    "directory, each attempt changed, and warn "
                    "when another job also wrote one; not for SSH "
                    "jobs; may be repeated",
                    "environment": "ROTARI_WATCH_DIR",
                    "name": "watch-dir",
                    "repeated": True,
                    "value_name": "DIR",
                },
                {
                    "description": "warn when a successful job wrote no file "
                    "matching this pattern; relative to each "
                    "job's working directory or absolute; "
                    "requires --watch-dir, not supported for SSH; "
                    "does not change success or retry selection; "
                    "may be repeated",
                    "environment": "ROTARI_EXPECT_WRITTEN",
                    "name": "expect-written",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "instead, try each job the run would execute "
                    "once, changed as the [smoke] config section "
                    "says (such as a shorter size and a time "
                    "limit) and with ROTARI_SMOKE=1, in the "
                    "project PROJECT.smoke, leaving this "
                    "project's queue and history unchanged; "
                    "reports whether each job passed: exited 0 "
                    "and wrote each expect_written file",
                    "name": "smoke",
                },
                {
                    "command_line_only": True,
                    "description": "with --smoke, start the real run with the "
                    "same selection and options once every job "
                    "passed; when any failed, start nothing and "
                    "exit non-zero",
                    "name": "then-run",
                },
                {
                    "command_line_only": True,
                    "description": "with --smoke, set this variable in each job, "
                    "over its own value and the [smoke] env; may "
                    "be repeated",
                    "name": "smoke-env",
                    "repeated": True,
                    "value_name": "NAME=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "with --smoke, give each job this executor "
                    "option instead of its own and the [smoke] "
                    "executor options; may be repeated",
                    "name": "smoke-executor-option",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "command_line_only": True,
                    "description": "with --smoke, each job's timeout instead of "
                    "its own and the [smoke] timeout, such as 5m",
                    "name": "smoke-timeout",
                    "value_name": "DURATION",
                },
                {
                    "description": "SSH executor concurrency",
                    "environment": "ROTARI_RUN_SSH_CONCURRENCY",
                    "name": "ssh-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "SSH executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_SSH_OPTIONS",
                    "name": "ssh-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "Slurm executor concurrency",
                    "environment": "ROTARI_RUN_SLURM_CONCURRENCY",
                    "name": "slurm-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "Slurm executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_SLURM_OPTIONS",
                    "name": "slurm-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum Slurm submission interval",
                    "environment": "ROTARI_RUN_SLURM_SUBMIT_INTERVAL",
                    "name": "slurm-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient Slurm "
                    "submission failures",
                    "environment": "ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT",
                    "name": "slurm-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "description": "PBS executor concurrency",
                    "environment": "ROTARI_RUN_PBS_CONCURRENCY",
                    "name": "pbs-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "PBS executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_PBS_OPTIONS",
                    "name": "pbs-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum PBS submission interval",
                    "environment": "ROTARI_RUN_PBS_SUBMIT_INTERVAL",
                    "name": "pbs-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient PBS submission "
                    "failures",
                    "environment": "ROTARI_RUN_PBS_SUBMIT_RETRY_LIMIT",
                    "name": "pbs-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "description": "LSF executor concurrency",
                    "environment": "ROTARI_RUN_LSF_CONCURRENCY",
                    "name": "lsf-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "LSF executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_LSF_OPTIONS",
                    "name": "lsf-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum LSF submission interval",
                    "environment": "ROTARI_RUN_LSF_SUBMIT_INTERVAL",
                    "name": "lsf-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient LSF submission "
                    "failures",
                    "environment": "ROTARI_RUN_LSF_SUBMIT_RETRY_LIMIT",
                    "name": "lsf-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "description": "SGE executor concurrency",
                    "environment": "ROTARI_RUN_SGE_CONCURRENCY",
                    "name": "sge-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "SGE executor dispatch options; may be repeated",
                    "environment": "ROTARI_RUN_SGE_OPTIONS",
                    "name": "sge-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum SGE submission interval",
                    "environment": "ROTARI_RUN_SGE_SUBMIT_INTERVAL",
                    "name": "sge-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient SGE submission "
                    "failures",
                    "environment": "ROTARI_RUN_SGE_SUBMIT_RETRY_LIMIT",
                    "name": "sge-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "description": "HTCondor executor concurrency",
                    "environment": "ROTARI_RUN_CONDOR_CONCURRENCY",
                    "name": "condor-concurrency",
                    "value_name": "N",
                },
                {
                    "description": "HTCondor submit commands as KEY=VALUE, such "
                    "as request_gpus=1; may be repeated",
                    "environment": "ROTARI_RUN_CONDOR_OPTIONS",
                    "name": "condor-options",
                    "repeated": True,
                    "value_name": "OPTION",
                },
                {
                    "description": "minimum HTCondor submission interval",
                    "environment": "ROTARI_RUN_CONDOR_SUBMIT_INTERVAL",
                    "name": "condor-submit-interval",
                    "value_name": "DURATION",
                },
                {
                    "description": "maximum retries for transient HTCondor "
                    "submission failures",
                    "environment": "ROTARI_RUN_CONDOR_SUBMIT_RETRY_LIMIT",
                    "name": "condor-submit-retry-limit",
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a failed result",
                    "name": "filter-failed",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs without a finished result",
                    "name": "filter-unfinished",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with a successful result",
                    "name": "filter-success",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this exit code; may be repeated",
                    "name": "filter-exit-code",
                    "repeated": True,
                    "value_name": "N",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this failure kind; may be repeated",
                    "name": "filter-failure-kind",
                    "repeated": True,
                    "value_name": "KIND",
                    "values": [
                        "timeout",
                        "cancelled",
                        "blocked",
                        "oom",
                        "signal",
                        "missing_written",
                        "unreadable_path",
                        "unmet_requirement",
                        "budget",
                        "error",
                    ],
                },
                {
                    "command_line_only": True,
                    "description": "select failed jobs matching a current "
                    "diagnosis rule; may be repeated",
                    "name": "filter-diagnosis",
                    "repeated": True,
                    "value_name": "VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select failed jobs that failure summaries "
                    "group under this cause; may be repeated",
                    "name": "filter-failure-cause",
                    "repeated": True,
                    "value_name": "CAUSE",
                },
                {
                    "command_line_only": True,
                    "description": "select queued jobs whose definition changed "
                    "from the reference run",
                    "name": "filter-changed",
                },
                {
                    "command_line_only": True,
                    "description": "select queued jobs with no matching job in "
                    "the reference run",
                    "name": "filter-new",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs run on a matching host: the "
                    "hostname the job recorded or, for a job on "
                    "one Slurm node, the node's Slurm name; may "
                    "be repeated",
                    "name": "filter-host",
                    "repeated": True,
                    "value_name": "PATTERN",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose attempt label, written to "
                    "$ROTARI_LABEL_FILE, matches this Go regexp",
                    "name": "filter-label",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started at or after this time",
                    "name": "filter-started-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs started before this time",
                    "name": "filter-started-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs finished at or after this time",
                    "name": "filter-finished-after",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs finished before this time",
                    "name": "filter-finished-before",
                    "value_name": "TIME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running at least this long",
                    "name": "filter-longer-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs running less than this long",
                    "name": "filter-shorter-than",
                    "value_name": "DURATION",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs whose argv matches this Go regexp",
                    "name": "filter-command",
                    "value_name": "RE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs with this tag (see add --tag); "
                    "when repeated, jobs with every one",
                    "name": "filter-tag",
                    "repeated": True,
                    "value_name": "KEY=VALUE",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs in this stage; same as --stage",
                    "name": "filter-stage",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs in this stage; may be repeated",
                    "name": "filter-not-stage",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "select jobs of this matrix, named by its "
                    "base job name; same as --matrix",
                    "name": "filter-matrix",
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "exclude jobs of this matrix, named by its "
                    "base job name; may be repeated",
                    "name": "filter-not-matrix",
                    "repeated": True,
                    "value_name": "NAME",
                },
                {
                    "command_line_only": True,
                    "description": "print what the command would change, and the "
                    "queue and plan revision, without writing",
                    "name": "dry-run",
                },
                {
                    "command_line_only": True,
                    "description": "apply only if the queue and plan revision is "
                    "still this one, as printed by --dry-run",
                    "name": "if-revision",
                    "value_name": "REVISION",
                },
            ],
            "name": "retry",
            "notes": "Output checks: --watch-dir warns about overlapping writes "
            "after execution; it does not prevent overwrites. Run-level "
            "--expect-written warns about missing writes without changing "
            "success or retry selection; add --require-written to fail a "
            "job when one of its declared outputs is missing.\n"
            "\n"
            "Finish hooks: run rotari config --notifications, then set "
            "argv in the [command] section of notifications.toml. The hook "
            "runs on the coordinator for selected events; hook errors do "
            "not change job/run outcomes.",
            "positional": "[RUN_ID]",
        },
        {
            "description": "manage the background server",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "server registry directory",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
            ],
            "name": "server",
            "subcommands": [
                {"description": "show server status", "name": "status"},
                {"description": "list servers", "name": "list"},
                {"description": "shut down server", "name": "shutdown"},
            ],
        },
        {
            "description": "serve the web status UI",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "HTTP listen host (live server only; cannot "
                    "be combined with --static-dir); with job "
                    "control, not read from a workspace, basedir, "
                    "or project config",
                    "environment": "ROTARI_WEB_HOST",
                    "name": "host",
                    "value_name": "HOST",
                },
                {
                    "description": "HTTP listen port (live server only; cannot "
                    "be combined with --static-dir)",
                    "environment": "ROTARI_WEB_PORT",
                    "name": "port",
                    "value_name": "PORT",
                },
                {
                    "command_line_only": True,
                    "description": "start the live server in the background, "
                    "where it outlives the session that started "
                    "it, and return once it listens, printing its "
                    "URL, PID, and log; if one already runs on "
                    "this host for this user, report it instead, "
                    "or fail if its options differ; stop it with "
                    "--shutdown; cannot be combined with "
                    "--static-dir",
                    "name": "detach",
                },
                {
                    "description": "when the terminal of an attached rotari web "
                    "closes, or its client gets SIGHUP or SIGTERM "
                    "or is killed, stop the server or detach it "
                    "(default stop); Ctrl-D at a terminal always "
                    "detaches and Ctrl-C always stops; not with "
                    "--detach",
                    "environment": "ROTARI_WEB_DISCONNECT_ACTION",
                    "name": "disconnect-action",
                    "value_name": "ACTION",
                    "values": ["stop", "detach"],
                },
                {
                    "command_line_only": True,
                    "description": "stop this host's detached server (see "
                    "--detach): list what runs in its shells and "
                    "ask first when anything does, send it "
                    "SIGTERM, and wait for it to stop; takes no "
                    "other server option",
                    "name": "shutdown",
                },
                {
                    "command_line_only": True,
                    "description": "with --shutdown, stop the server without "
                    "asking, even when its shells run something",
                    "name": "yes",
                },
                {
                    "description": "generate a static web UI",
                    "environment": "ROTARI_WEB_STATIC_DIR",
                    "name": "static-dir",
                    "value_name": "DIR",
                },
                {
                    "description": "enable job control "
                    "(copy/change/remove/cancel/clear) in the "
                    "live server, which then requires a token "
                    "(generated and printed with a sign-in URL "
                    "when none is set); false makes it read-only "
                    "and serves it without a token unless one is "
                    "set; incompatible with --static-dir",
                    "environment": "ROTARI_WEB_ALLOW_CONTROL",
                    "name": "allow-control",
                },
                {
                    "description": "require this token on the live server: "
                    "browsers sign in with it, API clients send "
                    "it in Authorization: Bearer or "
                    "X-Rotari-Token; with job control, one is "
                    "generated when none is set; cannot be "
                    "combined with --static-dir; prefer "
                    "ROTARI_WEB_AUTH_TOKEN for secrets; with job "
                    "control, not read from a workspace, basedir, "
                    "or project config",
                    "environment": "ROTARI_WEB_AUTH_TOKEN",
                    "name": "auth-token",
                    "value_name": "TOKEN",
                },
                {
                    "description": "default state of the browser "
                    "desktop-notification toggle; pass "
                    "--notifications=false to default it off",
                    "environment": "ROTARI_WEB_NOTIFICATIONS",
                    "name": "notifications",
                },
                {
                    "command_line_only": True,
                    "description": "copy previewable artifact files (up to 10 "
                    "MiB each, 100 MiB in all) into the static "
                    "export so previews work there; requires "
                    "--static-dir",
                    "name": "static-artifact-contents",
                },
                {
                    "command_line_only": True,
                    "description": "also serve recorded artifact files under "
                    "this directory, besides each job's working "
                    "directory (live server only; may be "
                    "repeated; cannot be combined with "
                    "--static-dir)",
                    "name": "artifact-root",
                    "repeated": True,
                    "value_name": "DIR",
                },
                {
                    "command_line_only": True,
                    "description": "offer another trusted master registry "
                    "directory in Settings to everyone using this "
                    "server (live server only; may be repeated)",
                    "name": "add-masterdir",
                    "repeated": True,
                    "value_name": "DIR",
                },
                {
                    "description": "let the Web UI run the commands registered "
                    "in the global launchers.toml against "
                    "artifacts, and submit, as you, the scheduled "
                    "queues of each registered state directory, "
                    "the workflow.yaml of its projects, and the "
                    "scheduled host probes of its "
                    "probe-hosts.toml (rotari config "
                    "--probe-hosts), and continue the interrupted "
                    "runs of the clusters in the global "
                    "clusters.toml over ssh; on by default since "
                    "v0.1.37 (--allow-exec=false turns it off; "
                    "--allow-control=false and --static-dir turn "
                    "it off unless it is set); requires job "
                    "control and a token (generated and printed "
                    "when none is set); cannot be combined with "
                    "--static-dir; read only from the command "
                    "line, the environment, the global config, or "
                    "--config FILE when no other user can change "
                    "it, not from a workspace, basedir, or "
                    "project config",
                    "environment": "ROTARI_WEB_ALLOW_EXEC",
                    "name": "allow-exec",
                },
                {
                    "description": "let the Web UI open a shell on this host, as "
                    "you, for anyone who can sign in; on by "
                    "default since v0.1.37 "
                    "(--allow-terminal=false turns it off; "
                    "--allow-control=false and --static-dir turn "
                    "it off unless it is set); requires job "
                    "control and a token (generated and printed "
                    "when none is set), and a direct localhost "
                    "connection or HTTPS; cannot be combined with "
                    "--static-dir; read only from the command "
                    "line, the environment, the global config, or "
                    "--config FILE when no other user can change "
                    "it, not from a workspace, basedir, or "
                    "project config",
                    "environment": "ROTARI_WEB_ALLOW_TERMINAL",
                    "name": "allow-terminal",
                },
                {
                    "description": "with --allow-terminal, end the shells this "
                    "long after the last Web page closes: 0, the "
                    "default, for no limit (shells then last as "
                    "long as the server), or at least 2m",
                    "environment": "ROTARI_WEB_TERMINAL_IDLE_TIMEOUT",
                    "name": "terminal-idle-timeout",
                    "value_name": "DURATION",
                },
                {
                    "description": "with --allow-terminal, open the ports that "
                    "running jobs listen on on other hosts, such "
                    "as compute nodes, from their logs, through "
                    "your own ssh and only when asked to (default "
                    "true; pass --terminal-job-ports=false to "
                    "connect to no other host); read only from "
                    "the command line, the environment, the "
                    "global config, or --config FILE when no "
                    "other user can change it, not from a "
                    "workspace, basedir, or project config, which "
                    "can only turn it off",
                    "environment": "ROTARI_WEB_TERMINAL_JOB_PORTS",
                    "name": "terminal-job-ports",
                },
                {
                    "description": "with --allow-terminal, how many shells may "
                    "run at once (default 32)",
                    "environment": "ROTARI_WEB_TERMINAL_MAX_SHELLS",
                    "name": "terminal-max-shells",
                    "value_name": "COUNT",
                },
                {
                    "description": "with --allow-terminal, how many shells of "
                    "one project, or of one basedir's own pages, "
                    "may run at once (default 8)",
                    "environment": "ROTARI_WEB_TERMINAL_MAX_SHELLS_PER_PROJECT",
                    "name": "terminal-max-shells-per-project",
                    "value_name": "COUNT",
                },
                {
                    "description": "with --allow-terminal, how much of each "
                    "shell's recent output to show again after "
                    "switching tabs or following a link, in "
                    "bytes, KiB, or MiB, from 1KiB to 64MiB "
                    "(default 256KiB)",
                    "environment": "ROTARI_WEB_TERMINAL_REPLAY_SIZE",
                    "name": "terminal-replay-size",
                    "value_name": "SIZE",
                },
                {
                    "description": "with --allow-terminal, the shell to run "
                    "(default: $SHELL, or /bin/sh)",
                    "environment": "ROTARI_WEB_TERMINAL_SHELL",
                    "name": "terminal-shell",
                    "value_name": "PATH",
                },
                {
                    "description": "with --allow-terminal, start bash and zsh "
                    "with rotari's own startup files, which read "
                    "yours and mark each prompt and command so "
                    "that the terminal panel shows commands as "
                    "blocks with their exit codes; your files are "
                    "not changed, and other shells start as login "
                    "shells either way (default true; pass "
                    "--terminal-shell-integration=false to start "
                    "bash and zsh as plain login shells)",
                    "environment": "ROTARI_WEB_TERMINAL_SHELL_INTEGRATION",
                    "name": "terminal-shell-integration",
                },
                {
                    "description": "also accept this Host name besides "
                    "localhost, 127.0.0.1, ::1, and a specific "
                    "--host: for every request with --allow-exec "
                    "or --allow-terminal, otherwise for requests "
                    "that change state (may be repeated); read "
                    "only from the command line, the environment, "
                    "the global config, or --config FILE when no "
                    "other user can change it, not from a "
                    "workspace, basedir, or project config",
                    "environment": "ROTARI_WEB_ALLOWED_HOST",
                    "name": "allowed-host",
                    "repeated": True,
                    "value_name": "NAME",
                },
            ],
            "name": "web",
        },
        {
            "description": "view a delimited or JSON Lines table, a Markdown or "
            "script file, a PDF, an image, audio, or video file, or "
            "a directory's files in the Web UI's Table viewer",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "HTTP listen host",
                    "name": "host",
                    "value_name": "HOST",
                },
                {
                    "command_line_only": True,
                    "description": "HTTP listen port; without it, the next free "
                    "port after the default",
                    "name": "port",
                    "value_name": "PORT",
                },
                {
                    "description": "require this token in Authorization: Bearer "
                    "or X-Rotari-Token; prefer "
                    "ROTARI_WEB_AUTH_TOKEN for secrets; cannot be "
                    "combined with --static-dir",
                    "environment": "ROTARI_WEB_AUTH_TOKEN",
                    "name": "auth-token",
                    "value_name": "TOKEN",
                },
                {
                    "command_line_only": True,
                    "description": "write a static snapshot of the Table viewer "
                    "for a delimited or JSON Lines file (up to "
                    "10,000 rows, with its media files up to 10 "
                    "MiB each, 100 MiB in all) instead of "
                    "serving; filters are fixed, and delimited "
                    "files also keep their separator and header "
                    "row; cannot be combined with --host, --port, "
                    "or --auth-token",
                    "name": "static-dir",
                    "value_name": "DIR",
                },
            ],
            "name": "tableview",
            "positional": "PATH",
        },
        {
            "description": "serve rotari's tools over MCP on stdio or a Unix "
            "socket, or connect to a resident listener",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "master registry directory whose runs and "
                    "basedirs the tools serve",
                    "environment": "ROTARI_MASTERDIR",
                    "name": "masterdir",
                    "value_name": "DIR",
                },
                {
                    "command_line_only": True,
                    "description": "server side: keep running and serve many MCP "
                    "clients on a Unix socket instead of "
                    "stdin/stdout; SOCKET is unix:/absolute/path, "
                    "and no value uses MASTERDIR/mcp/HOST.sock "
                    "(TCP is not supported)",
                    "name": "listen",
                    "value_name": "SOCKET",
                },
                {
                    "command_line_only": True,
                    "description": "client side: relay stdin/stdout to a running "
                    "listener, found under the master directory "
                    "unless --endpoint is given",
                    "name": "connect",
                },
                {
                    "command_line_only": True,
                    "description": "client side: call one tool of a running "
                    "listener, print its result, and exit with "
                    "its status",
                    "name": "call",
                    "value_name": "TOOL",
                },
                {
                    "command_line_only": True,
                    "description": "client side: list a running listener's tools "
                    "and their arguments",
                    "name": "list-tools",
                },
                {
                    "command_line_only": True,
                    "description": "with --call: the tool's arguments as a JSON "
                    "object, or - to read them from stdin",
                    "name": "arguments",
                    "value_name": "JSON",
                },
                {
                    "command_line_only": True,
                    "description": "with --call or --list-tools: print the "
                    "structured result, or the tool list, as JSON",
                    "name": "json",
                },
                {
                    "command_line_only": True,
                    "description": "where the client side finds the listener: "
                    "unix:/absolute/path on its host, or "
                    "ssh:HOST:/absolute/path from another host "
                    "(TCP is not supported)",
                    "name": "endpoint",
                    "value_name": "ENDPOINT",
                },
                {
                    "command_line_only": True,
                    "description": "which tools a server offers: agent (rotari_* "
                    "tools with previews; default on "
                    "stdin/stdout) or cli (add, change, run, "
                    "retry, continue, status, show, cancel, "
                    "unlock, usage, host_report, notes_* and "
                    "stickies_*; default with --listen); not with "
                    "--connect, --call, or --list-tools",
                    "name": "tools",
                    "value_name": "PROFILE",
                    "values": ["agent", "cli"],
                },
            ],
            "name": "mcp",
            "notes": "Modes: each process runs in one mode. With neither --listen "
            "nor --connect, rotari mcp serves one MCP client on its "
            "stdin/stdout and exits when that client disconnects. --listen "
            "is the server side: it keeps running and serves many clients "
            "on a Unix socket instead of stdin/stdout; it prints where it "
            "listens and how to connect on start. --connect is the client "
            "side: it relays its stdin/stdout to a running listener, so an "
            "MCP client can start rotari mcp --connect as its stdio "
            "server. --call TOOL and --list-tools are client sides for "
            "shells and scripts: each connects as --connect does, makes "
            "one request, prints the result, and exits. --endpoint only "
            "tells the client side where the listener is; without it, the "
            "client uses the listener recorded under the master directory. "
            "Stdio servers and a listener can run at the same time as "
            "separate processes, but only one listener may serve a master "
            "directory.\n"
            "\n"
            "Tool sets: --tools chooses which tools a server offers. agent "
            "(the default on stdin/stdout) offers rotari_* tools that read "
            "runs, add notes to them, and preview each change to a project "
            "before making it. cli (the default with --listen) offers add, "
            "change, run, retry, continue, status, show, cancel, unlock, "
            "usage, host_report, and list, add, update, append and remove "
            "for both notes_ and stickies_, shaped like the CLI commands. "
            "Run and retry return a new run ID at once; continue returns "
            "the interrupted run's existing ID. A client uses the "
            "listener's tool set.\n"
            "\n"
            "Addresses: --listen with no value uses "
            "MASTERDIR/mcp/HOST.sock; --listen unix:/absolute/path chooses "
            "the socket. --endpoint takes unix:/absolute/path on the "
            "listener's host, or ssh:HOST:/absolute/path from another "
            "host. TCP and HTTP are not supported, because the owner-only "
            "socket is the access control.\n"
            "\n"
            "--call: --arguments is the tool's arguments as a JSON object, "
            "or - to read it from stdin; --list-tools shows each tool's "
            "arguments. A cli tool's cwd defaults to the current "
            "directory, which must also exist on the listener's host. The "
            "tool's text goes to stdout, or to stderr with its exit code "
            "when the tool reports an error; --json prints its structured "
            "result. Exit status 4 means the connection ended before the "
            "tool answered, so check status before repeating a run.\n"
            "\n"
            "Examples, for agents whose jobs end before their runs do:\n"
            "\n"
            "    # once, on a login host, in tmux or a service\n"
            "    rotari mcp --listen\n"
            "    # from a job on any host that sees the same master "
            "directory\n"
            "    rotari mcp --list-tools\n"
            '    rotari mcp --call add --arguments \'{"project": "demo", '
            '"executor": "slurm", "command": ["python", "train.py"]}\'\n'
            '    rotari mcp --call run --arguments \'{"project": '
            '"demo"}\'\n'
            '    rotari mcp --call status --arguments \'{"project": '
            '"demo"}\'\n'
            "    # if interrupted, preview before continuing the same run\n"
            '    rotari mcp --call continue --arguments \'{"run_id": '
            '"RUN_ID", "dry_run": true}\'\n'
            "    # from a host that does not see it, over SSH\n"
            "    rotari mcp --list-tools --endpoint "
            "ssh:login1:/home/me/.local/state/rotari/master/mcp/login1.sock\n"
            "\n"
            "rotari guide short-jobs explains this workflow.",
        },
        {
            "description": "print shell completion script",
            "name": "completion",
            "subcommands": [
                {"description": "bash completion", "name": "bash"},
                {"description": "zsh completion", "name": "zsh"},
                {"description": "fish completion", "name": "fish"},
                {
                    "description": "install completion for the current shell",
                    "name": "install",
                },
            ],
        },
        {
            "description": "print the CLI schema as JSON",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "print the schema as JSON",
                    "name": "json",
                }
            ],
            "name": "schema",
        },
        {
            "description": "print a usage guide for coding agents",
            "name": "guide",
            "notes": "With TOPIC, prints that workflow's guide instead; the guide "
            "lists the topics.",
            "positional": "[TOPIC]",
        },
        {
            "description": "print version",
            "name": "version",
            "notes": "A release build also prints the address of its release notes "
            "on a second line, and every build but a local one what it was "
            "installed from: release binary, Python package (pip), "
            "Homebrew, container image, or go install (unknown when the "
            "build does not say).",
        },
        {"description": "list ROTARI environment variables", "name": "env"},
        {
            "description": "collect evidence for a rotari bug report, with secrets "
            "removed",
            "flags": [
                {
                    "command_line_only": True,
                    "description": "config file to use",
                    "name": "config",
                    "value_name": "FILE",
                },
                {
                    "description": "state directory",
                    "environment": "ROTARI_BASEDIR",
                    "name": "basedir",
                    "short": "b",
                    "value_name": "DIR",
                },
                {
                    "description": "project name",
                    "environment": "ROTARI_PROJECT_NAME",
                    "name": "project-name",
                    "short": "p",
                    "value_name": "NAME",
                },
                {
                    "description": "run to collect (default: the latest run; an "
                    "attempt ID given with --job-id also names "
                    "its run)",
                    "environment": "ROTARI_RUN_ID",
                    "name": "run-id",
                    "short": "r",
                    "value_name": "ID",
                },
                {
                    "description": "job or attempt to collect (default: the "
                    "run's jobs that did not succeed); may be "
                    "repeated",
                    "environment": "ROTARI_JOB_ID",
                    "name": "job-id",
                    "repeated": True,
                    "short": "j",
                    "value_name": "ID",
                },
                {
                    "command_line_only": True,
                    "description": "write a .tar.gz bundle to FILE instead of "
                    "printing the Markdown summary",
                    "name": "output",
                    "value_name": "FILE",
                },
                {
                    "command_line_only": True,
                    "description": "include whole job output files, up to 64 MiB "
                    "each, instead of their last 64 KiB",
                    "name": "full-output",
                },
                {
                    "command_line_only": True,
                    "description": "include no job output",
                    "name": "no-output",
                },
                {
                    "command_line_only": True,
                    "description": "keep paths and hostnames; secrets are "
                    "removed regardless",
                    "name": "no-redact",
                },
            ],
            "name": "bug-report",
        },
    ],
    "environments": [
        {
            "array": True,
            "cli_default": True,
            "description": "State directory; --basedir default.",
            "job": True,
            "name": "ROTARI_BASEDIR",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Project name; --project-name default.",
            "job": True,
            "name": "ROTARI_PROJECT_NAME",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Server registry directory; --masterdir default.",
            "job": False,
            "name": "ROTARI_MASTERDIR",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Current run ID; --run-id default.",
            "job": True,
            "name": "ROTARI_RUN_ID",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Current job ID; --job-id default.",
            "job": True,
            "name": "ROTARI_JOB_ID",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Current job attempt ID.",
            "job": True,
            "name": "ROTARI_ATTEMPT_ID",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Current job name; --job-name default.",
            "job": True,
            "name": "ROTARI_JOB_NAME",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Current executor; --executor default.",
            "job": True,
            "name": "ROTARI_EXECUTOR",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Default scheduler executor options.",
            "job": True,
            "name": "ROTARI_EXECUTOR_OPTIONS",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Run name; --run-name default.",
            "job": True,
            "name": "ROTARI_RUN_NAME",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Who starts runs, such as an agent's name; --actor "
            "default and the actor of runs started through MCP.",
            "job": False,
            "name": "ROTARI_ACTOR",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Local worker limit, 0 for none; --local-concurrency "
            "default.",
            "job": True,
            "name": "ROTARI_RUN_LOCAL_CONCURRENCY",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Non-local submission limit, 0 for none; "
            "--batch-concurrency default.",
            "job": True,
            "name": "ROTARI_RUN_BATCH_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "SSH worker limit; --ssh-concurrency default.",
            "job": False,
            "name": "ROTARI_RUN_SSH_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "SSH dispatch options; --ssh-options default.",
            "job": False,
            "name": "ROTARI_RUN_SSH_OPTIONS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Slurm worker limit; --slurm-concurrency default.",
            "job": False,
            "name": "ROTARI_RUN_SLURM_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Slurm dispatch options; --slurm-options default.",
            "job": False,
            "name": "ROTARI_RUN_SLURM_OPTIONS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Slurm submit interval; --slurm-submit-interval default.",
            "job": False,
            "name": "ROTARI_RUN_SLURM_SUBMIT_INTERVAL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Slurm transient submit retry limit; "
            "--slurm-submit-retry-limit default.",
            "job": False,
            "name": "ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "PBS worker limit; --pbs-concurrency default.",
            "job": False,
            "name": "ROTARI_RUN_PBS_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "PBS dispatch options; --pbs-options default.",
            "job": False,
            "name": "ROTARI_RUN_PBS_OPTIONS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "PBS submit interval; --pbs-submit-interval default.",
            "job": False,
            "name": "ROTARI_RUN_PBS_SUBMIT_INTERVAL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "PBS transient submit retry limit; "
            "--pbs-submit-retry-limit default.",
            "job": False,
            "name": "ROTARI_RUN_PBS_SUBMIT_RETRY_LIMIT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "LSF worker limit; --lsf-concurrency default.",
            "job": False,
            "name": "ROTARI_RUN_LSF_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "LSF dispatch options; --lsf-options default.",
            "job": False,
            "name": "ROTARI_RUN_LSF_OPTIONS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "LSF submit interval; --lsf-submit-interval default.",
            "job": False,
            "name": "ROTARI_RUN_LSF_SUBMIT_INTERVAL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "LSF transient submit retry limit; "
            "--lsf-submit-retry-limit default.",
            "job": False,
            "name": "ROTARI_RUN_LSF_SUBMIT_RETRY_LIMIT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "SGE worker limit; --sge-concurrency default.",
            "job": False,
            "name": "ROTARI_RUN_SGE_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "SGE dispatch options; --sge-options default.",
            "job": False,
            "name": "ROTARI_RUN_SGE_OPTIONS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "SGE submit interval; --sge-submit-interval default.",
            "job": False,
            "name": "ROTARI_RUN_SGE_SUBMIT_INTERVAL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "SGE transient submit retry limit; "
            "--sge-submit-retry-limit default.",
            "job": False,
            "name": "ROTARI_RUN_SGE_SUBMIT_RETRY_LIMIT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "HTCondor worker limit; --condor-concurrency default.",
            "job": False,
            "name": "ROTARI_RUN_CONDOR_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "HTCondor submit commands; --condor-options default.",
            "job": False,
            "name": "ROTARI_RUN_CONDOR_OPTIONS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "HTCondor submit interval; --condor-submit-interval "
            "default.",
            "job": False,
            "name": "ROTARI_RUN_CONDOR_SUBMIT_INTERVAL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "HTCondor transient submit retry limit; "
            "--condor-submit-retry-limit default.",
            "job": False,
            "name": "ROTARI_RUN_CONDOR_SUBMIT_RETRY_LIMIT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Limit of all the run's running jobs; "
            "--total-concurrency default.",
            "job": False,
            "name": "ROTARI_RUN_TOTAL_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "The run's limits per tag value, as "
            "KEY=N[,KEY=N...]; --tag-concurrency default, "
            "applied over the config key by key.",
            "job": False,
            "name": "ROTARI_RUN_TAG_CONCURRENCY",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Retry count; --retry default.",
            "job": True,
            "name": "ROTARI_RUN_RETRY",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Async run mode; --async default.",
            "job": True,
            "name": "ROTARI_RUN_ASYNC",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Save the inherited environment for continuing an "
            "interrupted run; --save-env default for run and "
            "retry.",
            "job": False,
            "name": "ROTARI_RUN_SAVE_ENV",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "One directory in which each attempt's changed files "
            "are recorded; --watch-dir default for run and "
            "retry.",
            "job": False,
            "name": "ROTARI_WATCH_DIR",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "One expected-written pattern; --expect-written "
            "default for run and retry. Requires watched "
            "directories and warns without changing job success.",
            "job": False,
            "name": "ROTARI_EXPECT_WRITTEN",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default action when a synchronous run or wait "
            "client disconnects; detach or cancel.",
            "job": False,
            "name": "ROTARI_DISCONNECT_ACTION",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Global quiet mode; --quiet default.",
            "job": True,
            "name": "ROTARI_QUIET",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Add command quiet mode; --quiet default.",
            "job": False,
            "name": "ROTARI_ADD_QUIET",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --profile: the executor "
            "profile, a [profiles.NAME] config table, whose "
            "executor and executor options added jobs get; ahead "
            "of ROTARI_EXECUTOR and configured defaults; empty "
            "uses no profile.",
            "job": False,
            "name": "ROTARI_ADD_PROFILE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Copy command quiet mode; --quiet default.",
            "job": False,
            "name": "ROTARI_COPY_QUIET",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Change command quiet mode; --quiet default.",
            "job": False,
            "name": "ROTARI_CHANGE_QUIET",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Remove command quiet mode; --quiet default.",
            "job": False,
            "name": "ROTARI_REMOVE_QUIET",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Reset command quiet mode; --quiet default.",
            "job": False,
            "name": "ROTARI_RESET_QUIET",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Check command quiet mode; --quiet default.",
            "job": False,
            "name": "ROTARI_CHECK_QUIET",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Run-specific quiet mode; --quiet default.",
            "job": True,
            "name": "ROTARI_RUN_QUIET",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Wait command quiet mode; --quiet default.",
            "job": False,
            "name": "ROTARI_WAIT_QUIET",
        },
        {
            "array": True,
            "cli_default": True,
            "description": "Array range; --array default.",
            "job": True,
            "name": "ROTARI_ARRAY_RANGE",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Absolute path to the rotari binary.",
            "job": True,
            "name": "ROTARI_BIN",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Current run directory.",
            "job": True,
            "name": "ROTARI_RUN_DIR",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Current job directory.",
            "job": True,
            "name": "ROTARI_JOB_DIR",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "File the job may write one line to; rotari shows it "
            "as the attempt's label.",
            "job": True,
            "name": "ROTARI_LABEL_FILE",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Directories, one per line, in which the job's "
            "wrapper lists the files the attempt changed (run "
            "--watch-dir); empty when the run watches none, "
            "replacing a value inherited from a surrounding run.",
            "job": True,
            "name": "ROTARI_WATCHED_DIRS",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Wrapper-only searches for the files a job's "
            "expect_written and require_written patterns can "
            "match; the wrapper removes it before the job "
            "command starts.",
            "job": True,
            "name": "ROTARI_OUTPUT_SEARCHES",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "The GPU count detected by the wrapper or supplied "
            "by --assume-gpus; empty when unknown.",
            "job": True,
            "name": "ROTARI_GPU_COUNT",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Wrapper-only GPU count fallback supplied by "
            "--assume-gpus; the wrapper removes it before the "
            "job command starts.",
            "job": True,
            "name": "ROTARI_ASSUMED_GPU_COUNT",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "The CPU count detected by the wrapper or supplied "
            "by --assume-cpus; empty when unknown.",
            "job": True,
            "name": "ROTARI_CPU_COUNT",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Wrapper-only CPU count fallback supplied by "
            "--assume-cpus; the wrapper removes it before the "
            "job command starts.",
            "job": True,
            "name": "ROTARI_ASSUMED_CPU_COUNT",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Working directory from which the run started.",
            "job": True,
            "name": "ROTARI_CWD",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Current array task number.",
            "job": False,
            "name": "ROTARI_ARRAY_TASK_ID",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "First array task number.",
            "job": False,
            "name": "ROTARI_ARRAY_FIRST",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Last array task number.",
            "job": False,
            "name": "ROTARI_ARRAY_LAST",
        },
        {
            "array": True,
            "cli_default": False,
            "description": "Number of tasks in the array.",
            "job": False,
            "name": "ROTARI_ARRAY_SIZE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "--timeout default for wait.",
            "job": False,
            "name": "ROTARI_WAIT_TIMEOUT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "--host default for web.",
            "job": False,
            "name": "ROTARI_WEB_HOST",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "--port default for web.",
            "job": False,
            "name": "ROTARI_WEB_PORT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "--static-dir default for web.",
            "job": False,
            "name": "ROTARI_WEB_STATIC_DIR",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "--allow-control default for web.",
            "job": False,
            "name": "ROTARI_WEB_ALLOW_CONTROL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "--auth-token default for web and tableview; never "
            "exposed by the Web UI.",
            "job": False,
            "name": "ROTARI_WEB_AUTH_TOKEN",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "--notifications default for web.",
            "job": False,
            "name": "ROTARI_WEB_NOTIFICATIONS",
        },
        {
            "array": False,
            "cli_default": False,
            "description": "Webhook URL; overrides webhook.url in notifications.toml.",
            "job": False,
            "name": "ROTARI_WEBHOOK_URL",
        },
        {
            "array": False,
            "cli_default": False,
            "description": "Latest-release address the Web UI's Check for "
            "updates asks (default: GitHub's, for "
            "rotari-dev/rotari).",
            "job": False,
            "name": "ROTARI_UPDATE_CHECK_URL",
        },
        {
            "array": False,
            "cli_default": False,
            "description": "set to true for 0700/0600 state directory "
            "permissions instead of the default 0755/0644 "
            "(shared state).",
            "job": False,
            "name": "ROTARI_PRIVATE_STATE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari info --json.",
            "job": False,
            "name": "ROTARI_INFO_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari config --list.",
            "job": False,
            "name": "ROTARI_CONFIG_LIST",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari config --format.",
            "job": False,
            "name": "ROTARI_CONFIG_FORMAT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari config --output.",
            "job": False,
            "name": "ROTARI_CONFIG_OUTPUT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari check --json.",
            "job": False,
            "name": "ROTARI_CHECK_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari check --deep.",
            "job": False,
            "name": "ROTARI_CHECK_DEEP",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari probe-hosts --probe-concurrency.",
            "job": False,
            "name": "ROTARI_PROBE_HOSTS_PROBE_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari probe-hosts --pending-limit.",
            "job": False,
            "name": "ROTARI_PROBE_HOSTS_PENDING_LIMIT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari cancel --stage.",
            "job": False,
            "name": "ROTARI_CANCEL_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari cancel --matrix.",
            "job": False,
            "name": "ROTARI_CANCEL_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari cancel --wait.",
            "job": False,
            "name": "ROTARI_CANCEL_WAIT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari resubmit --stage.",
            "job": False,
            "name": "ROTARI_RESUBMIT_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari resubmit --matrix.",
            "job": False,
            "name": "ROTARI_RESUBMIT_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari suspend --stage.",
            "job": False,
            "name": "ROTARI_SUSPEND_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari suspend --matrix.",
            "job": False,
            "name": "ROTARI_SUSPEND_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari resume --stage.",
            "job": False,
            "name": "ROTARI_RESUME_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari resume --matrix.",
            "job": False,
            "name": "ROTARI_RESUME_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari change --stage.",
            "job": False,
            "name": "ROTARI_CHANGE_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari change --matrix.",
            "job": False,
            "name": "ROTARI_CHANGE_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari export --format.",
            "job": False,
            "name": "ROTARI_EXPORT_FORMAT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari export --template.",
            "job": False,
            "name": "ROTARI_EXPORT_TEMPLATE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari import --overwrite.",
            "job": False,
            "name": "ROTARI_IMPORT_OVERWRITE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari import --json.",
            "job": False,
            "name": "ROTARI_IMPORT_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari remove --stage.",
            "job": False,
            "name": "ROTARI_REMOVE_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari remove --matrix.",
            "job": False,
            "name": "ROTARI_REMOVE_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari runs --since.",
            "job": False,
            "name": "ROTARI_RUNS_SINCE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari runs --json.",
            "job": False,
            "name": "ROTARI_RUNS_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari notifications --since.",
            "job": False,
            "name": "ROTARI_NOTIFICATIONS_SINCE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari notifications --unread.",
            "job": False,
            "name": "ROTARI_NOTIFICATIONS_UNREAD",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari notifications --json.",
            "job": False,
            "name": "ROTARI_NOTIFICATIONS_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --queue.",
            "job": False,
            "name": "ROTARI_SHOW_QUEUE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --failed.",
            "job": False,
            "name": "ROTARI_SHOW_FAILED",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --unfinished.",
            "job": False,
            "name": "ROTARI_SHOW_UNFINISHED",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --success.",
            "job": False,
            "name": "ROTARI_SHOW_SUCCESS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --stage.",
            "job": False,
            "name": "ROTARI_SHOW_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --matrix.",
            "job": False,
            "name": "ROTARI_SHOW_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --logs.",
            "job": False,
            "name": "ROTARI_SHOW_LOGS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --failed-logs.",
            "job": False,
            "name": "ROTARI_SHOW_FAILED_LOGS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --no-logs.",
            "job": False,
            "name": "ROTARI_SHOW_NO_LOGS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --stream.",
            "job": False,
            "name": "ROTARI_SHOW_STREAM",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --tail.",
            "job": False,
            "name": "ROTARI_SHOW_TAIL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --follow.",
            "job": False,
            "name": "ROTARI_SHOW_FOLLOW",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --no-pager.",
            "job": False,
            "name": "ROTARI_SHOW_NO_PAGER",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --json.",
            "job": False,
            "name": "ROTARI_SHOW_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --report.",
            "job": False,
            "name": "ROTARI_SHOW_REPORT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --artifacts.",
            "job": False,
            "name": "ROTARI_SHOW_ARTIFACTS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari show --wide.",
            "job": False,
            "name": "ROTARI_SHOW_WIDE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari notes --json.",
            "job": False,
            "name": "ROTARI_NOTES_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari stickies --json.",
            "job": False,
            "name": "ROTARI_STICKIES_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari lineage --json.",
            "job": False,
            "name": "ROTARI_LINEAGE_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari jobs --format.",
            "job": False,
            "name": "ROTARI_JOBS_FORMAT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari jobs --since.",
            "job": False,
            "name": "ROTARI_JOBS_SINCE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari jobs --json.",
            "job": False,
            "name": "ROTARI_JOBS_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari jobs --wide.",
            "job": False,
            "name": "ROTARI_JOBS_WIDE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari host-report --since.",
            "job": False,
            "name": "ROTARI_HOST_REPORT_SINCE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari host-report --json.",
            "job": False,
            "name": "ROTARI_HOST_REPORT_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari usage --by.",
            "job": False,
            "name": "ROTARI_USAGE_BY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari usage --since.",
            "job": False,
            "name": "ROTARI_USAGE_SINCE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari usage --json.",
            "job": False,
            "name": "ROTARI_USAGE_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari wait --until-failure.",
            "job": False,
            "name": "ROTARI_WAIT_UNTIL_FAILURE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari wait --json.",
            "job": False,
            "name": "ROTARI_WAIT_JSON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari wait --all.",
            "job": False,
            "name": "ROTARI_WAIT_ALL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --working-directory.",
            "job": False,
            "name": "ROTARI_ADD_WORKING_DIRECTORY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --env.",
            "job": False,
            "name": "ROTARI_ADD_ENV",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --stage.",
            "job": False,
            "name": "ROTARI_ADD_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --depends-on.",
            "job": False,
            "name": "ROTARI_ADD_DEPENDS_ON",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --depends-on-finished.",
            "job": False,
            "name": "ROTARI_ADD_DEPENDS_ON_FINISHED",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --depends-on-task.",
            "job": False,
            "name": "ROTARI_ADD_DEPENDS_ON_TASK",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --depends-on-task-finished.",
            "job": False,
            "name": "ROTARI_ADD_DEPENDS_ON_TASK_FINISHED",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --retry-delay.",
            "job": False,
            "name": "ROTARI_ADD_RETRY_DELAY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --retry-backoff.",
            "job": False,
            "name": "ROTARI_ADD_RETRY_BACKOFF",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --retry-max-delay.",
            "job": False,
            "name": "ROTARI_ADD_RETRY_MAX_DELAY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --array-concurrency.",
            "job": False,
            "name": "ROTARI_ADD_ARRAY_CONCURRENCY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari add --matrix.",
            "job": False,
            "name": "ROTARI_ADD_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari copy --failed.",
            "job": False,
            "name": "ROTARI_COPY_FAILED",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari copy --unfinished.",
            "job": False,
            "name": "ROTARI_COPY_UNFINISHED",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari copy --success.",
            "job": False,
            "name": "ROTARI_COPY_SUCCESS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari copy --stage.",
            "job": False,
            "name": "ROTARI_COPY_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari copy --matrix.",
            "job": False,
            "name": "ROTARI_COPY_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari copy --append.",
            "job": False,
            "name": "ROTARI_COPY_APPEND",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari copy --overwrite.",
            "job": False,
            "name": "ROTARI_COPY_OVERWRITE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari run --failed.",
            "job": False,
            "name": "ROTARI_RUN_FAILED",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari run --unfinished.",
            "job": False,
            "name": "ROTARI_RUN_UNFINISHED",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari run --success.",
            "job": False,
            "name": "ROTARI_RUN_SUCCESS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari run --stage.",
            "job": False,
            "name": "ROTARI_RUN_STAGE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari run --matrix.",
            "job": False,
            "name": "ROTARI_RUN_MATRIX",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari run --partial-array.",
            "job": False,
            "name": "ROTARI_RUN_PARTIAL_ARRAY",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --disconnect-action.",
            "job": False,
            "name": "ROTARI_WEB_DISCONNECT_ACTION",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --allow-exec.",
            "job": False,
            "name": "ROTARI_WEB_ALLOW_EXEC",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --allow-terminal.",
            "job": False,
            "name": "ROTARI_WEB_ALLOW_TERMINAL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --terminal-idle-timeout.",
            "job": False,
            "name": "ROTARI_WEB_TERMINAL_IDLE_TIMEOUT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --terminal-job-ports.",
            "job": False,
            "name": "ROTARI_WEB_TERMINAL_JOB_PORTS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --terminal-max-shells.",
            "job": False,
            "name": "ROTARI_WEB_TERMINAL_MAX_SHELLS",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --terminal-max-shells-per-project.",
            "job": False,
            "name": "ROTARI_WEB_TERMINAL_MAX_SHELLS_PER_PROJECT",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --terminal-replay-size.",
            "job": False,
            "name": "ROTARI_WEB_TERMINAL_REPLAY_SIZE",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --terminal-shell.",
            "job": False,
            "name": "ROTARI_WEB_TERMINAL_SHELL",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --terminal-shell-integration.",
            "job": False,
            "name": "ROTARI_WEB_TERMINAL_SHELL_INTEGRATION",
        },
        {
            "array": False,
            "cli_default": True,
            "description": "Default for rotari web --allowed-host.",
            "job": False,
            "name": "ROTARI_WEB_ALLOWED_HOST",
        },
    ],
    "version": 1,
}
