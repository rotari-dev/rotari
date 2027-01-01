# CLI reference

The command reference below is generated from `rotari schema --json`, the same
metadata used by command help and shell completion. Environment variables are
documented separately in [Environment variables](ENVIRONMENT_VARIABLES.md).

For options available from the CLI, environment, and configuration, values are
resolved in this order: explicit CLI value, environment variable, configuration
values, then built-in default. Ordinary files merge global → cwd workspace →
basedir → project; command sections then override root values. `--config FILE`
replaces automatic discovery with that file. See
[Configuration](CONFIGURATION.md#configuration-files) for location constraints,
`init`, source inspection, and file-only run snapshots.

## Short options

These short forms are aliases for their long options. Each is available only
for commands that support the corresponding long option; `-h` displays help.

| Short option | Long option | Purpose |
| --- | --- | --- |
| `-b DIR` | `--basedir DIR` | State directory |
| `-p NAME` | `--project-name NAME` | Project name |
| `-r ID` | `--run-id ID` | Run selector |
| `-j ID` | `--job-id ID` | Job selector; repeatable where supported |
| `-e EXECUTOR` | `--executor EXECUTOR` | Select or override the executor |
| `-h` | `--help` | Display help |

<!-- BEGIN GENERATED CLI REFERENCE -->

## Commands

### `rotari info`

show the current Rotari context and active run state

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory |
| `--json` | `` | `ROTARI_INFO_JSON` | print machine-readable JSON |

### `rotari init`

write cwd workspace location defaults and create their empty, registered basedir, without a project

Usage: `rotari init [BASEDIR [PROJECT]]`

### `rotari config`

generate a config file template

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--list` | `` | `ROTARI_CONFIG_LIST` | list existing config files |
| `--notifications` | `` | `CLI only` | generate notifications.toml instead of command defaults |
| `--launchers` | `` | `CLI only` | generate launchers.toml, the commands rotari web --allow-exec can run against artifacts, in the global config directory |
| `--probe-hosts` | `` | `CLI only` | generate probe-hosts.toml, the host probes rotari web --allow-exec, on by default, runs on a schedule, in the state directory |
| `--format` | `FORMAT` | `ROTARI_CONFIG_FORMAT` | config format: yaml, toml, or json (choices: yaml, toml, json) |
| `--output` | `FILE` | `ROTARI_CONFIG_OUTPUT` | output config file path |

### `rotari check`

check next-queue readiness and report active and interrupted runs

Usage: `rotari check [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--json` | `` | `ROTARI_CHECK_JSON` | print machine-readable JSON |
| `--deep` | `` | `ROTARI_CHECK_DEEP` | check local executables and working directories |
| `--quiet` | `` | `ROTARI_CHECK_QUIET` | suppress success output |

### `rotari probe`

report the CPUs, memory, GPUs, and disks this process can use, and fail when a requirement is not met

Run it in front of a job's command, as in rotari probe --require-gpus 1 && python train.py, to stop at once on a node that cannot run the job. It reads no configuration or project. Each requirement that is not met, or whose fact cannot be determined, prints a line starting with "rotari probe: requirement not met:" on stderr, and the command exits 1. Sizes are whole numbers with an optional K, M, G, T, or P suffix for powers of 1024. Only directories named by --path, --require-free, and --require-writable are write-checked; the working directory and TMPDIR are only read. Inside a job (ROTARI_JOB_DIR set), the report is also saved in the attempt, where show, the Web run page, and bugreport give it; when it cannot be saved, a warning says so and the exit code is unchanged.

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--require-gpus` | `N` | `CLI only` | require at least N GPUs listed by nvidia-smi and left visible by CUDA_VISIBLE_DEVICES |
| `--allocated-gpus` | `N` | `CLI only` | the number of GPUs the scheduler allocated to the job; a --require-gpus beyond it is reported as the allocation's, the same on every node, rather than the node's (a job's wrapper passes the count it detected); requires --require-gpus |
| `--require-cuda` | `VERSION` | `CLI only` | require an NVIDIA driver that supports at least this CUDA version, such as 12.1, as nvidia-smi reports it |
| `--require-cuda-init` | `` | `CLI only` | require that CUDA starts with at least one device, tried in a separate process through the driver's libcuda.so.1; needs python3 on PATH |
| `--require-cpus` | `N` | `CLI only` | require at least N usable CPUs, after the cgroup CPU quota |
| `--require-memory` | `SIZE` | `CLI only` | require a memory limit of at least SIZE: the host's memory, or the cgroup limit when smaller |
| `--require-free` | `DIR=SIZE (repeatable)` | `CLI only` | require DIR to be writable with at least SIZE free; DIR is literal, without ~ or variable expansion, and absolute or relative to the working directory; may be repeated |
| `--require-writable` | `DIR (repeatable)` | `CLI only` | require that a file can be created, written, synced, and removed in DIR; may be repeated |
| `--require-readable` | `PATH (repeatable)` | `CLI only` | require that the file or directory PATH can be read, a directory also searched, as a job's own --require-readable does; PATH is literal, and absolute or relative to the working directory; may be repeated |
| `--path` | `DIR (repeatable)` | `CLI only` | also report DIR's file system and whether it is writable, without requiring anything; may be repeated |
| `--timeout` | `DURATION` | `CLI only` | give up on nvidia-smi, on starting CUDA, or on one directory that does not answer within this long, such as a hung network file system (default 10s, at most 10m) |
| `--json` | `` | `CLI only` | print the report as JSON |

### `rotari probe-hosts`

submit rotari probe to each usable host of Slurm partitions, PBS, LSF, or Grid Engine queues, or a list, one job pinned to each host, or with HTCondor or ssh to each listed host, or locally to this host, as a run of the state directory's probe-hosts project, and print the run ID

Each job runs this rotari binary's probe by its absolute path, so rotari must be at the same path on the hosts, as for a job's --require-gpus check. Its report is saved in the attempt, where show, the Web run page, and host-report read it. The executor is --executor, else the configured one, else local. On Slurm, hosts sinfo reports down, drained, draining, failing, powered down, not responding, or unknown are skipped and listed. Each Slurm job asks for one task, one CPU, 1G of memory, and the GPUs --require-gpus requires (one for --require-cuda or --require-cuda-init alone), with a 5-minute time limit; --executor-option adds Slurm options or replaces these defaults, but not where the job runs or how long it may wait or run. A Slurm job not started within --pending-limit of its submission is removed by Slurm (--deadline) and fails with no host, so it counts against no host. On PBS, LSF, and Grid Engine, --queue lists a queue's hosts (pbsnodes, bqueues -l with bhosts and bmgroup, qstat -f) and skips those not taking jobs; each job is pinned to its host (PBS -l select=1:host=HOST:ncpus=1:mem=1gb, LSF -m HOST -n 1, Grid Engine -q QUEUE@HOST or -l hostname=HOST) with a 5-minute limit (walltime, -W, h_rt), asks PBS (ngpus) or LSF (-gpu) for the GPUs --require-gpus requires, and is added with add --pending-limit, so rotari cancels one still queued past it. With ssh, each --hosts host gets a job whose ssh target it is; no state is checked first, so an unreachable host fails its probe; --executor-option adds ssh options, and --require-gpus checks every GPU the host has. local probes this host alone and takes no hosts or options. An ssh or local job is stopped after 5 minutes (add --timeout), and --pending-limit is not for them. --probe-concurrency is the probe-hosts project's shared limit ([concurrency.project] total in its config.toml, which each round rewrites), so rounds started together share it; jobs past it wait in rotari, not in Slurm's queue. Each job is named probe-HOST; the run is named probe-hosts and its note lists the skipped hosts.

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory whose probe-hosts project records the round |
| `-e` / `--executor` | `EXECUTOR` | `ROTARI_EXECUTOR` | submit the probe jobs with this executor: slurm, pbs, lsf, sge, condor, ssh, or local (default: the configured executor, else local) (choices: condor, local, lsf, pbs, sge, slurm, ssh) |
| `--hosts` | `HOST,... (repeatable)` | `CLI only` | probe these hosts; comma-separated, may be repeated; not with --partition or --queue; needed with condor and ssh |
| `--partition` | `PARTITION,...` | `CLI only` | probe every usable node of these Slurm partitions, as sinfo lists them; comma-separated, a node in several submitted to the first; not with --hosts |
| `--queue` | `QUEUE,...` | `CLI only` | probe every usable host of these PBS, LSF, or Grid Engine queues, as pbsnodes, bqueues and bhosts, or qstat -f list them; comma-separated, a host in several submitted to the first; not with --hosts |
| `--exclude-hosts` | `HOST,... (repeatable)` | `CLI only` | leave these hosts out of those --partition, --queue, or --hosts lists, listed as skipped; comma-separated, may be repeated; each must be listed |
| `--executor-option` | `OPTION (repeatable)` | `CLI only` | add an option to every probe job: a Slurm option such as --account=NAME, or one replacing a default such as --mem=4G, a PBS, LSF, or Grid Engine option such as -A NAME or -l gpu=1, an HTCondor submit command such as +ProjectName="lab", or an ssh option such as -oConnectTimeout=10; not where the job runs or how long; may be repeated |
| `--require-gpus` | `N` | `CLI only` | require at least N usable GPUs on each host; each job asks for N GPUs |
| `--require-cuda` | `VERSION` | `CLI only` | require a driver that supports at least this CUDA version, such as 12.1; the job asks for a GPU |
| `--require-cuda-init` | `` | `CLI only` | require that CUDA starts on each host with at least one device, which a GPU listed by nvidia-smi does not show; the job asks for a GPU |
| `--require-free` | `DIR=SIZE (repeatable)` | `CLI only` | require DIR to be writable with at least SIZE free on each host; may be repeated |
| `--require-writable` | `DIR (repeatable)` | `CLI only` | require that a file can be created, written, synced, and removed in DIR on each host; may be repeated |
| `--require-readable` | `PATH (repeatable)` | `CLI only` | require that the file or directory PATH can be read on each host, a directory also searched; may be repeated |
| `--path` | `DIR (repeatable)` | `CLI only` | also report DIR's file system and free space on each host, without requiring anything; may be repeated |
| `--probe-concurrency` | `N` | `ROTARI_PROBE_HOSTS_PROBE_CONCURRENCY` | probe jobs of the probe-hosts project submitted or running at once (default 2) |
| `--pending-limit` | `DURATION` | `ROTARI_PROBE_HOSTS_PENDING_LIMIT` | remove a probe job that the scheduler has not started this long after its submission (default 10m, from 1m to 24h); not with ssh or local |
| `--dry-run` | `` | `CLI only` | list the hosts to probe and skip, and each job's command and executor options, without submitting |
| `--json` | `` | `CLI only` | print the round, or with --dry-run its plan, as JSON |

### `rotari reset`

discard the current, not-yet-run queue

Usage: `rotari reset [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--quiet` | `` | `ROTARI_RESET_QUIET` | suppress success output |
| `--dry-run` | `` | `CLI only` | print what the command would change, and the project revision, without writing |
| `--if-revision` | `REVISION` | `CLI only` | apply only if the project revision is still this one, as printed by --dry-run |

### `rotari cancel`

cancel a selected active run or its running jobs

Usage: `rotari cancel [JOB_ID|ATTEMPT_ID|RUN_ID ...]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-j` / `--job-id` | `ID (repeatable)` | `ROTARI_JOB_ID` | cancel a running job; may be repeated |
| `--job-name` | `NAME (repeatable)` | `ROTARI_JOB_NAME` | cancel the unfinished jobs with this name; may be repeated |
| `--stage` | `STAGE` | `ROTARI_CANCEL_STAGE` | cancel the unfinished jobs of this stage |
| `--matrix` | `NAME` | `ROTARI_CANCEL_MATRIX` | cancel the unfinished jobs of this matrix |
| `--wait` | `` | `ROTARI_CANCEL_WAIT` | wait until the cancel took effect: the whole run has stopped or, with a job selection, each selected job has stopped |
| `--yes` | `` | `CLI only` | cancel the jobs that filters select without asking |
| `-r` / `--run-id` | `ID` | `CLI only` | target this exact active run, optionally with a job selection |
| `--filter-state` | `STATE (repeatable)` | `CLI only` | select jobs in this state; may be repeated (choices: running, pending) |
| `--filter-host` | `PATTERN (repeatable)` | `CLI only` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `--filter-label` | `RE` | `CLI only` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `--filter-started-after` | `TIME` | `CLI only` | select jobs started at or after this time |
| `--filter-started-before` | `TIME` | `CLI only` | select jobs started before this time |
| `--filter-longer-than` | `DURATION` | `CLI only` | select jobs running at least this long |
| `--filter-shorter-than` | `DURATION` | `CLI only` | select jobs running less than this long |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |

### `rotari resubmit`

run selected cancelled or failed jobs of an active run again in that run, give jobs not submitted yet new executor options, and with --cancel stop running ones and run them again

Usage: `rotari resubmit [JOB_ID|ATTEMPT_ID|RUN_ID ...]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-j` / `--job-id` | `ID (repeatable)` | `ROTARI_JOB_ID` | resubmit this job; may be repeated |
| `--job-name` | `NAME (repeatable)` | `ROTARI_JOB_NAME` | resubmit the jobs with this name; may be repeated |
| `--stage` | `STAGE` | `ROTARI_RESUBMIT_STAGE` | resubmit the jobs of this stage |
| `--matrix` | `NAME` | `ROTARI_RESUBMIT_MATRIX` | resubmit the jobs of this matrix |
| `--cancel` | `` | `CLI only` | stop selected running or submitted jobs first, then run them again; without it they are skipped |
| `--dry-run` | `` | `CLI only` | preview each job's action, command, executor and effective options without stopping or changing jobs; filters need no confirmation |
| `--executor-option` | `OPTION (repeatable)` | `CLI only` | append this executor option after the jobs' options (their own, or else the run's) in their later attempts in this run, including the next attempt of jobs not submitted yet; when an option is then given twice, the executor decides which value takes effect: sbatch uses the last, so --executor-option=--mem=56G overrides a job's --mem=32G; may be repeated; the queue is not changed |
| `--yes` | `` | `CLI only` | resubmit the jobs that filters select without asking |
| `-r` / `--run-id` | `ID` | `CLI only` | target this exact active run, optionally with a job selection |
| `--filter-state` | `STATE (repeatable)` | `CLI only` | select jobs in this state; may be repeated (choices: running, pending, finished) |
| `--filter-host` | `PATTERN (repeatable)` | `CLI only` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `--filter-label` | `RE` | `CLI only` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `--filter-started-after` | `TIME` | `CLI only` | select jobs started at or after this time |
| `--filter-started-before` | `TIME` | `CLI only` | select jobs started before this time |
| `--filter-longer-than` | `DURATION` | `CLI only` | select jobs running at least this long |
| `--filter-shorter-than` | `DURATION` | `CLI only` | select jobs running less than this long |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |

### `rotari suspend`

suspend running jobs

Usage: `rotari suspend [JOB_ID|ATTEMPT_ID|RUN_ID ...]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-j` / `--job-id` | `ID (repeatable)` | `ROTARI_JOB_ID` | suspend a running job; may be repeated |
| `--job-name` | `NAME (repeatable)` | `ROTARI_JOB_NAME` | suspend the running jobs with this name; may be repeated |
| `--stage` | `STAGE` | `ROTARI_SUSPEND_STAGE` | suspend the running jobs of this stage |
| `--matrix` | `NAME` | `ROTARI_SUSPEND_MATRIX` | suspend the running jobs of this matrix |
| `--yes` | `` | `CLI only` | suspend the jobs that filters select without asking |
| `-r` / `--run-id` | `ID` | `CLI only` | target this exact active run, optionally with a job selection |
| `--filter-state` | `STATE (repeatable)` | `CLI only` | select jobs in this state; may be repeated (choices: running) |
| `--filter-host` | `PATTERN (repeatable)` | `CLI only` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `--filter-label` | `RE` | `CLI only` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `--filter-started-after` | `TIME` | `CLI only` | select jobs started at or after this time |
| `--filter-started-before` | `TIME` | `CLI only` | select jobs started before this time |
| `--filter-longer-than` | `DURATION` | `CLI only` | select jobs running at least this long |
| `--filter-shorter-than` | `DURATION` | `CLI only` | select jobs running less than this long |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |

### `rotari resume`

resume suspended jobs

Usage: `rotari resume [JOB_ID|ATTEMPT_ID|RUN_ID ...]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-j` / `--job-id` | `ID (repeatable)` | `ROTARI_JOB_ID` | resume a suspended job; may be repeated |
| `--job-name` | `NAME (repeatable)` | `ROTARI_JOB_NAME` | resume the suspended jobs with this name; may be repeated |
| `--stage` | `STAGE` | `ROTARI_RESUME_STAGE` | resume the suspended jobs of this stage |
| `--matrix` | `NAME` | `ROTARI_RESUME_MATRIX` | resume the suspended jobs of this matrix |
| `--yes` | `` | `CLI only` | resume the jobs that filters select without asking |
| `-r` / `--run-id` | `ID` | `CLI only` | target this exact active run, optionally with a job selection |
| `--filter-state` | `STATE (repeatable)` | `CLI only` | select jobs in this state; may be repeated (choices: running) |
| `--filter-host` | `PATTERN (repeatable)` | `CLI only` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `--filter-label` | `RE` | `CLI only` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `--filter-started-after` | `TIME` | `CLI only` | select jobs started at or after this time |
| `--filter-started-before` | `TIME` | `CLI only` | select jobs started before this time |
| `--filter-longer-than` | `DURATION` | `CLI only` | select jobs running at least this long |
| `--filter-shorter-than` | `DURATION` | `CLI only` | select jobs running less than this long |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |

### `rotari delete`

delete saved run history

Usage: `rotari delete [RUN_ID]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | run to delete |
| `--all` | `` | `CLI only` | delete every run of the project |
| `--project` | `` | `CLI only` | delete the whole project named by --project-name: its queue, runs, project configuration, and workflow definition, which ends its schedule |
| `--dry-run` | `` | `CLI only` | print what the command would change, and the project revision, without writing |
| `--if-revision` | `REVISION` | `CLI only` | apply only if the project revision is still this one, as printed by --dry-run |

### `rotari gc`

find and remove orphan run registry entries

Usage: `rotari gc [MASTERDIR]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory |
| `--dry-run` | `` | `CLI only` | list the orphan entries without removing them |

### `rotari unlock`

recover an interrupted run after assessing its coordinator and managed executions

Usage: `rotari unlock [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | select the interrupted run to recover and verify it against project state |
| `--assume-stopped` | `` | `CLI only` | explicitly attest that unverifiable coordinator and managed executions stopped; required for unknown execution evidence; never overrides verified live ownership or execution |
| `--dry-run` | `` | `CLI only` | change nothing; print whether unlock may recover the run, whether it would finalize or release it, and the evidence about its coordinator and jobs; run it before unlock |
| `--json` | `` | `CLI only` | print recovery assessment and refusal codes as JSON |

### `rotari continue`

continue an interrupted run under a new coordinator without resubmitting its active jobs

Usage: `rotari continue [RUN_ID]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | select the interrupted run to continue |
| `--assume-stopped` | `` | `CLI only` | attest that an unverifiable coordinator has stopped; never overrides a live coordinator |
| `--accept-environment-change` | `` | `CLI only` | allow new jobs to use a changed coordinator environment, recording the changed variable names |
| `--dry-run` | `` | `CLI only` | show what would be retained, imported, monitored, and dispatched without changing the run |
| `--json` | `` | `CLI only` | print machine-readable continuation assessment or run state |
| `--async` | `` | `ROTARI_RUN_ASYNC` | continue in the background without following progress |
| `--all` | `` | `CLI only` | continue, in the background, every interrupted run that needs no attestation, of every registered state directory or of --basedir, and say why the others are left; not with a run ID, --project-name, --assume-stopped, or --accept-environment-change |

### `rotari change`

change queued jobs, or with --run-id the jobs of that run, which replace the queue first; a command after the options replaces the jobs' command; put -- before it when combining with other edits

Usage: `rotari change <command ...>`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | first replace the queue with this run's jobs, then change them |
| `-j` / `--job-id` | `ID` | `ROTARI_JOB_ID` | target job ID |
| `--job-name` | `NAME` | `ROTARI_JOB_NAME` | target job name |
| `--stage` | `STAGE` | `ROTARI_CHANGE_STAGE` | change every job in a stage |
| `--matrix` | `NAME` | `ROTARI_CHANGE_MATRIX` | change every job of a matrix, named by its base job name |
| `--all` | `` | `CLI only` | change every job |
| `-e` / `--executor` | `EXECUTOR` | `CLI only` | replace job executor (choices: condor, local, lsf, pbs, sge, slurm, ssh) |
| `--executor-option` | `OPTION (repeatable)` | `CLI only` | replace the whole list of executor options (to change one, use --set-executor-option); each value is split into words by shell quoting rules; may be repeated |
| `--set-executor-option` | `--NAME=VALUE (repeatable)` | `CLI only` | set one of the jobs' own executor options, given as one --NAME=VALUE word such as --mem=56G, keeping the others: each word giving --NAME a value with = is replaced, and the option is appended when none does; an error for a job without executor options of its own or with one giving --NAME without =; short forms such as -p are not matched; may be repeated; not with --executor-option, --clear-executor-options, or --profile |
| `--clear-executor-options` | `` | `CLI only` | clear executor options |
| `--profile` | `NAME` | `CLI only` | replace the jobs' executor and executor options with those of this executor profile, a [profiles.NAME] config table; not with --executor, --executor-option, --set-executor-option, or --clear-executor-options |
| `--working-directory` | `DIR` | `CLI only` | working directory for the job; by default, the directory where rotari run or retry is started |
| `--clear-working-directory` | `` | `CLI only` | clear the job working directory |
| `--env` | `KEY=VALUE (repeatable)` | `CLI only` | replace job environment variables; may be repeated |
| `--set-env` | `KEY=VALUE (repeatable)` | `CLI only` | add or replace one job environment variable without changing other variables; may be repeated; not with --env or --clear-env |
| `--clear-env` | `` | `CLI only` | clear job environment variables |
| `--set-job-name` | `NAME` | `CLI only` | replace job name |
| `--depends-on` | `NAME\|ID (repeatable)` | `CLI only` | replace prerequisites, each a job, stage, array, or matrix name or a job ID; may be repeated |
| `--clear-depends-on` | `` | `CLI only` | clear prerequisites |
| `--depends-on-finished` | `NAME\|ID (repeatable)` | `CLI only` | replace prerequisites that only need to finish, whatever their result, each a name or a job ID; may be repeated |
| `--clear-depends-on-finished` | `` | `CLI only` | clear prerequisites that only need to finish |
| `--depends-on-task` | `NAME (repeatable)` | `CLI only` | replace the arrays or matrices whose counterpart tasks must succeed first (see add --depends-on-task); may be repeated |
| `--clear-depends-on-task` | `` | `CLI only` | clear task dependencies whose counterparts must succeed |
| `--depends-on-task-finished` | `NAME (repeatable)` | `CLI only` | replace the arrays or matrices whose counterpart tasks must finish first, whatever their result; may be repeated |
| `--clear-depends-on-task-finished` | `` | `CLI only` | clear task dependencies whose counterparts only need to finish |
| `--artifact` | `PATH (repeatable)` | `CLI only` | replace the declared artifact paths (see add --artifact); may be repeated |
| `--clear-artifacts` | `` | `CLI only` | clear the declared artifact paths |
| `--expect-written` | `PATTERN (repeatable)` | `CLI only` | replace per-job output patterns that warn when missing; may be repeated |
| `--clear-expect-written` | `` | `CLI only` | clear per-job warning-only output patterns |
| `--require-written` | `PATTERN (repeatable)` | `CLI only` | replace per-job output patterns that fail the job when missing; may be repeated |
| `--clear-require-written` | `` | `CLI only` | clear per-job required output patterns |
| `--require-readable` | `PATH (repeatable)` | `CLI only` | replace the paths that must be readable on the node before the job's command starts; may be repeated |
| `--clear-require-readable` | `` | `CLI only` | clear the paths that must be readable before the job's command starts |
| `--require-gpus` | `N` | `CLI only` | replace the GPU count rotari probe checks on the node before the job's command starts (see add --require-gpus) |
| `--clear-require-gpus` | `` | `CLI only` | remove the GPU count checked before the job's command starts |
| `--require-free` | `DIR=SIZE (repeatable)` | `CLI only` | replace the directories and free space rotari probe checks on the node before the job's command starts (see add --require-free); may be repeated |
| `--clear-require-free` | `` | `CLI only` | remove the free space checked before the job's command starts |
| `--tag` | `KEY=VALUE (repeatable)` | `CLI only` | set or replace one KEY=VALUE tag (see add --tag), keeping the job's other tags; may be repeated |
| `--clear-tag` | `KEY (repeatable)` | `CLI only` | remove the tag with this key; may be repeated |
| `--assume-gpus` | `N` | `CLI only` | replace the fallback GPU count (see add --assume-gpus) |
| `--clear-assume-gpus` | `` | `CLI only` | remove the fallback GPU count |
| `--assume-cpus` | `N` | `CLI only` | replace the fallback CPU count (see add --assume-cpus) |
| `--clear-assume-cpus` | `` | `CLI only` | remove the fallback CPU count |
| `--timeout` | `DURATION` | `CLI only` | replace the job timeout, such as 90m or 2h |
| `--clear-timeout` | `` | `CLI only` | remove the job timeout |
| `--pending-limit` | `DURATION` | `CLI only` | replace the job's pending limit, such as 30m (see add --pending-limit) |
| `--clear-pending-limit` | `` | `CLI only` | remove the job's pending limit |
| `--retry` | `N` | `CLI only` | replace the job's retry limit; 0 disables retries |
| `--clear-retry` | `` | `CLI only` | use the run's --retry limit for the job again and remove its retry delay settings |
| `--retry-delay` | `DURATION` | `CLI only` | replace the wait before the job's first retry, such as 30s |
| `--retry-backoff` | `FACTOR` | `CLI only` | replace the factor applied to the retry delay for each further retry |
| `--retry-max-delay` | `DURATION` | `CLI only` | replace the upper limit of the retry delay |
| `--retry-on` | `CONDITION (repeatable)` | `CLI only` | replace the job's retry-on conditions: retry only failures matching one of them (exit:N[,N...], kind:KIND, or cause:NAME); may be repeated |
| `--no-retry-on` | `CONDITION (repeatable)` | `CLI only` | replace the job's no-retry-on conditions: never retry failures matching one of them (exit:N[,N...], kind:KIND, or cause:NAME); may be repeated |
| `--clear-retry-on` | `` | `CLI only` | remove the job's retry-on and no-retry-on conditions, so the run's apply again |
| `--array-concurrency` | `N` | `CLI only` | replace the array's limit on tasks running at once |
| `--clear-array-concurrency` | `` | `CLI only` | remove the array's limit on tasks running at once |
| `--status` | `STATUS` | `CLI only` | mark the job with a status that result filters of the next run read in place of its recorded result (choices: success, failed, cancelled, unfinished) |
| `--clear-status` | `` | `CLI only` | remove the job's status mark |
| `--quiet` | `` | `ROTARI_CHANGE_QUIET` | suppress success output |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `--dry-run` | `` | `CLI only` | print what the command would change, and the project revision, without writing |
| `--if-revision` | `REVISION` | `CLI only` | apply only if the project revision is still this one, as printed by --dry-run |

### `rotari export`

export the current queue or saved runs as a workflow manifest

Usage: `rotari export [TARGET] [FILE]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID (repeatable)` | `ROTARI_RUN_ID` | run ID to export; may be repeated |
| `--format` | `FORMAT` | `ROTARI_EXPORT_FORMAT` | manifest format: yaml, toml, or json (choices: yaml, toml, json) |
| `--template` | `` | `ROTARI_EXPORT_TEMPLATE` | print a starter workflow manifest |
| `--output` | `FILE` | `CLI only` | write the workflow manifest to a file |

### `rotari import`

validate and replace a queue from a workflow manifest

Usage: `rotari import FILE [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--overwrite` | `` | `ROTARI_IMPORT_OVERWRITE` | replace a non-empty queue |
| `--json` | `` | `ROTARI_IMPORT_JSON` | print the import plan as JSON |
| `--dry-run` | `` | `CLI only` | print what the command would change, and the project revision, without writing |
| `--if-revision` | `REVISION` | `CLI only` | apply only if the project revision is still this one, as printed by --dry-run |

### `rotari remove`

remove queued jobs, or with --run-id jobs of that run, which replace the queue first

Usage: `rotari remove [JOB_ID ...]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | first replace the queue with this run's jobs, then remove from them |
| `-j` / `--job-id` | `ID (repeatable)` | `ROTARI_JOB_ID` | remove a job; may be repeated |
| `--job-name` | `NAME` | `ROTARI_JOB_NAME` | remove a job by name |
| `--stage` | `STAGE` | `ROTARI_REMOVE_STAGE` | remove every job in a stage |
| `--matrix` | `NAME` | `ROTARI_REMOVE_MATRIX` | remove every job of a matrix, named by its base job name |
| `--all` | `` | `CLI only` | remove every job |
| `--quiet` | `` | `ROTARI_REMOVE_QUIET` | suppress success output |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `--dry-run` | `` | `CLI only` | print what the command would change, and the project revision, without writing |
| `--if-revision` | `REVISION` | `CLI only` | apply only if the project revision is still this one, as printed by --dry-run |

### `rotari basedirs`

list state directories known to the master registry, or create an empty one

Usage: `rotari basedirs [PATH]`

| Subcommand | Description |
| --- | --- |
| `list` | list the known state directories (the default) |
| `create` | create an empty state directory at PATH, without a project, and register it; an existing state directory is registered, and any other non-empty directory is refused |

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory |

### `rotari projects`

list projects across known state directories

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | limit the listing to this state directory |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory |

### `rotari runs`

list active runs and recently finished runs across known state directories

Usage: `rotari runs [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory |
| `--since` | `DURATION` | `ROTARI_RUNS_SINCE` | include finished runs in this time window (default 1d), such as 24h or 7d; active or interrupted runs are always included; lifecycle filters narrow the results |
| `--json` | `` | `ROTARI_RUNS_JSON` | print machine-readable JSON |
| `--filter-running` | `` | `CLI only` | select runs in the running lifecycle |
| `--running` | `` | `CLI only` | short form of --filter-running |
| `--filter-interrupted` | `` | `CLI only` | select runs in the interrupted lifecycle |
| `--interrupted` | `` | `CLI only` | short form of --filter-interrupted |
| `--filter-incomplete` | `` | `CLI only` | select runs in the incomplete lifecycle |
| `--incomplete` | `` | `CLI only` | short form of --filter-incomplete |
| `--filter-finished` | `` | `CLI only` | select runs in the finished lifecycle |
| `--finished` | `` | `CLI only` | short form of --filter-finished |
| `--filter-failed` | `` | `CLI only` | select runs in the failed lifecycle |
| `--failed` | `` | `CLI only` | short form of --filter-failed |
| `--filter-cancelled` | `` | `CLI only` | select runs in the cancelled lifecycle |
| `--cancelled` | `` | `CLI only` | short form of --filter-cancelled |

### `rotari notifications`

list the notifications runs recorded for the Web inbox across known state directories, without marking them read

Usage: `rotari notifications [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory |
| `--since` | `DURATION` | `ROTARI_NOTIFICATIONS_SINCE` | include notifications recorded in this time window (default 1d), such as 24h or 7d; notifications are kept for 10 days |
| `--unread` | `` | `ROTARI_NOTIFICATIONS_UNREAD` | list only notifications the Web inbox has not marked read |
| `--json` | `` | `ROTARI_NOTIFICATIONS_JSON` | print machine-readable JSON |

### `rotari show`

show details for a project, run, job, or attempt

Usage: `rotari show [SELECTOR]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | run ID or latest |
| `--queue` | `` | `ROTARI_SHOW_QUEUE` | show the current queue even when a run is selected |
| `-j` / `--job-id` | `ID` | `ROTARI_JOB_ID` | job ID |
| `--job-name` | `NAME` | `ROTARI_JOB_NAME` | job name |
| `--failed` | `` | `ROTARI_SHOW_FAILED` | short form of --filter-failed |
| `--unfinished` | `` | `ROTARI_SHOW_UNFINISHED` | short form of --filter-unfinished |
| `--success` | `` | `ROTARI_SHOW_SUCCESS` | short form of --filter-success |
| `--stage` | `NAME` | `ROTARI_SHOW_STAGE` | show jobs in this stage only |
| `--matrix` | `NAME` | `ROTARI_SHOW_MATRIX` | show jobs of this matrix only, named by its base job name |
| `--logs` | `` | `ROTARI_SHOW_LOGS` | print output logs for all jobs |
| `--failed-logs` | `` | `ROTARI_SHOW_FAILED_LOGS` | print output logs for failed jobs |
| `--no-logs` | `` | `ROTARI_SHOW_NO_LOGS` | show one job or attempt's details without logs or automatic following |
| `--log-only` | `` | `CLI only` | print only the log of one job or attempt, unchanged, for a pipe or a file; with --stream or --tail, that part of it |
| `--stream` | `STREAM` | `ROTARI_SHOW_STREAM` | show both streams or select stdout/stderr |
| `--tail` | `N` | `ROTARI_SHOW_TAIL` | print only the last N lines of each log, with --logs, --failed-logs, --log-only, or a job's output |
| `--follow` | `` | `ROTARI_SHOW_FOLLOW` | follow one selected log stream until the run completes |
| `--no-pager` | `` | `ROTARI_SHOW_NO_PAGER` | print logs directly instead of using a pager |
| `--json` | `` | `ROTARI_SHOW_JSON` | print machine-readable JSON for a run |
| `--report` | `` | `ROTARI_SHOW_REPORT` | print a Markdown report: notes, a job table, and each job's evidence |
| `--artifacts` | `` | `ROTARI_SHOW_ARTIFACTS` | list every artifact candidate of one job attempt instead of its logs |
| `--wide` | `` | `ROTARI_SHOW_WIDE` | print the run or queue table in full: attempt IDs, submit times, expanded dependencies, whole commands, and the columns that are the same for every job |
| `--filter-failed` | `` | `CLI only` | select jobs with a failed result |
| `--filter-unfinished` | `` | `CLI only` | select jobs without a finished result |
| `--filter-success` | `` | `CLI only` | select jobs with a successful result |
| `--filter-exit-code` | `N (repeatable)` | `CLI only` | select jobs with this exit code; may be repeated |
| `--filter-failure-kind` | `KIND (repeatable)` | `CLI only` | select jobs of this failure kind; may be repeated (choices: timeout, cancelled, blocked, oom, signal, missing_written, unreadable_path, unmet_requirement, budget, error) |
| `--filter-diagnosis` | `VALUE (repeatable)` | `CLI only` | select failed jobs matching a current diagnosis rule; may be repeated |
| `--filter-failure-cause` | `CAUSE (repeatable)` | `CLI only` | select failed jobs that failure summaries group under this cause; may be repeated |
| `--filter-changed` | `` | `CLI only` | select queued jobs whose definition changed from the reference run |
| `--filter-new` | `` | `CLI only` | select queued jobs with no matching job in the reference run |
| `--filter-host` | `PATTERN (repeatable)` | `CLI only` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `--filter-label` | `RE` | `CLI only` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `--filter-started-after` | `TIME` | `CLI only` | select jobs started at or after this time |
| `--filter-started-before` | `TIME` | `CLI only` | select jobs started before this time |
| `--filter-finished-after` | `TIME` | `CLI only` | select jobs finished at or after this time |
| `--filter-finished-before` | `TIME` | `CLI only` | select jobs finished before this time |
| `--filter-longer-than` | `DURATION` | `CLI only` | select jobs running at least this long |
| `--filter-shorter-than` | `DURATION` | `CLI only` | select jobs running less than this long |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |

### `rotari notes`

keep notes in Markdown on Web UI pages, runs, and job attempts: why a run was made, or what its results showed

Usage: `rotari notes [TEXT | ID [TEXT]] [-- COMMAND]`

| Subcommand | Description |
| --- | --- |
| `list` | list the notes of every page, or of one page, read-only |
| `show` | print the note with ID, and where the files of its document are; --json adds every earlier revision |
| `add` | put a note with TEXT, a document (--from), a link (--url), or an app (--app) on a page, a run, or an attempt |
| `update` | replace the text, the title, the document, the link, or the app of the note with ID; what it said stays readable with show --revision |
| `append` | add TEXT on a new line to the note with ID |
| `remove` | take the note with ID off its page; its record stays in the notes file |

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | with add, put the note on the project's page, project/NAME, when --page is not given |
| `--page` | `PAGE` | `CLI only` | the Web UI page, such as /, project/NAME, or project/NAME/run/RUN_ID, or a run ID, or an attempt ID for the notes on that attempt: with list, only its notes; with add, where the note goes (without it, the project's page when a project name is given, or else /); with the others, look for the note only there (needed when its ID is on more than one page) |
| `--title` | `TITLE` | `CLI only` | with add and update, the note's title, one line; empty for none |
| `--from` | `PATH` | `CLI only` | with add and update, copy in a file, such as a report in Markdown, HTML, or PDF, or a directory of pages entered at index.html or index.md, with the images and other files they name; the Web UI opens the copy, which later changes to PATH do not reach. Hidden files are left out, and at most 2000 files and 50 MiB are taken. TEXT may then be left out |
| `--url` | `URL` | `CLI only` | with add and update, link the note to a page elsewhere, such as a tracker's (http or https); cannot be combined with --from. TEXT may then be left out |
| `--app` | `DIR` | `CLI only` | with add and update, have the note hold an app: the command after --, which serves pages over HTTP on 127.0.0.1 at the port in ROTARI_LAUNCHER_PORT. The Web UI shows the command and runs it in DIR when a person presses Start app, if rotari web has --allow-exec and no other user can write DIR. Nothing is copied. Cannot be combined with --from or --url. TEXT goes before -- and may be left out |
| `--revision` | `N` | `CLI only` | with show, print what the note said at revision N, counted from 1, instead of now |
| `--search` | `TEXT` | `CLI only` | with list, only the notes whose title or text contains every word of TEXT, ignoring case |
| `--all-basedirs` | `` | `CLI only` | with list, the notes of every known state directory (the registered ones and the default one), each under its path; cannot be combined with --basedir |
| `--json` | `` | `ROTARI_NOTES_JSON` | print JSON: with list, the pages and their notes; with the others, the note as saved (with remove, as it was), its page, and its basedir |

### `rotari stickies`

keep sticky notes on Web UI pages: a word for whoever opens the page next

Usage: `rotari stickies [TEXT | ID [TEXT]]`

| Subcommand | Description |
| --- | --- |
| `list` | list the notes of every page, or of one page, read-only |
| `show` | print the note with ID |
| `add` | put a note with TEXT on a page, after the notes already there |
| `update` | replace the text of the note with ID |
| `append` | add TEXT on a new line to the note with ID |
| `remove` | delete the note with ID |

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | with add, put the note on the project's page, project/NAME, when --page is not given |
| `--page` | `PAGE` | `CLI only` | the Web UI page, such as /, project/NAME, or project/NAME/run/RUN_ID, or a run ID or an attempt ID for the run's page: with list, only its notes; with add, where the note goes (without it, the project's page when a project name is given, or else /); with the others, look for the note only there (needed when its ID is on more than one page) |
| `--search` | `TEXT` | `CLI only` | with list, only the notes whose text contains every word of TEXT, ignoring case |
| `--all-basedirs` | `` | `CLI only` | with list, the notes of every known state directory (the registered ones and the default one), each under its path; cannot be combined with --basedir |
| `--json` | `` | `ROTARI_STICKIES_JSON` | print JSON: with list, the pages and their notes; with the others, the note as saved (with remove, as it was), its page, and its basedir |
| `--notify` | `` | `CLI only` | with add, also put the note in the Web inbox as a notification |

### `rotari status`

list every recorded run in this state directory, without modifying state

Usage: `rotari status [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `CLI only` | show only this run |
| `--json` | `` | `CLI only` | print machine-readable run and attempt states |

### `rotari lineage`

list runs, summarize one run, or compare two runs

Usage: `rotari lineage [RUN_ID ...]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID (repeatable)` | `CLI only` | run to summarize or compare instead of positional IDs; may be repeated |
| `--latest` | `` | `CLI only` | follow each job of the one given run through later retries, copies, and runs that added it again by name, and show its newest run, job ID, and status there |
| `--json` | `` | `ROTARI_LINEAGE_JSON` | print the lineage, summary, or comparison as JSON |

### `rotari jobs`

list running and recently finished jobs across known state directories

Usage: `rotari jobs [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory |
| `--format` | `FORMAT` | `ROTARI_JOBS_FORMAT` | output fields; use %s %b %p %a %n %c %t %f %e %h %l (%t is submitted time, %f finished time, %h the hosts, %l the attempt label) |
| `--since` | `DURATION` | `ROTARI_JOBS_SINCE` | include jobs finished within this duration (default 1d), such as 24h or 7d; unfinished jobs are always included |
| `--json` | `` | `ROTARI_JOBS_JSON` | print machine-readable JSON; not with --format |
| `--show` | `GROUPS` | `CLI only` | list only jobs in these state groups, comma-separated: running (running, waiting, pending, suspended), failed (failed, blocked, cancelled), succeeded, or other (unknown and the rest) |
| `--wide` | `` | `ROTARI_JOBS_WIDE` | add job names and elapsed times to the default fields, keep the time zone, (recorded), and the project and state directory columns even when every job shares them, and print whole state directories and commands; not with --format or --json |
| `--filter-failed` | `` | `CLI only` | select jobs with a failed result |
| `--filter-unfinished` | `` | `CLI only` | select jobs without a finished result |
| `--filter-success` | `` | `CLI only` | select jobs with a successful result |
| `--failed` | `` | `CLI only` | short form of --filter-failed |
| `--unfinished` | `` | `CLI only` | short form of --filter-unfinished |
| `--success` | `` | `CLI only` | short form of --filter-success |
| `--filter-running` | `` | `CLI only` | select jobs in the running state |
| `--running` | `` | `CLI only` | short form of --filter-running |
| `--filter-waiting` | `` | `CLI only` | select jobs in the waiting state |
| `--waiting` | `` | `CLI only` | short form of --filter-waiting |
| `--filter-suspended` | `` | `CLI only` | select jobs in the suspended state |
| `--suspended` | `` | `CLI only` | short form of --filter-suspended |
| `--filter-pending` | `` | `CLI only` | select jobs in the pending state |
| `--pending` | `` | `CLI only` | short form of --filter-pending |
| `--filter-unknown` | `` | `CLI only` | select jobs in the unknown state |
| `--unknown` | `` | `CLI only` | short form of --filter-unknown |

### `rotari host-report`

summarize per host how job attempts across known state directories ended there, with possible node issues and probe facts; what jobs saw, not the hosts' current state

Usage: `rotari host-report [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory |
| `--since` | `DURATION` | `ROTARI_HOST_REPORT_SINCE` | include attempts last seen within this duration (default 7d), such as 24h or 30d; running attempts are always included |
| `--all` | `` | `CLI only` | list every host in the text report, not only the first 20; --json always lists every host |
| `--json` | `` | `ROTARI_HOST_REPORT_JSON` | print machine-readable JSON |

### `rotari usage`

summarize wall time and allocated CPU/GPU resource-hours across job attempts, with optional duration estimates by script

Usage: `rotari usage [PROJECT]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory |
| `--by` | `KEY (repeatable)` | `ROTARI_USAGE_BY` | group by a tag key, project, script, stage, job-name, run-id, or job-id; may be repeated |
| `--since` | `DURATION` | `ROTARI_USAGE_SINCE` | include attempts started within this window (default 30d), such as 24h or 7d |
| `-r` / `--run-id` | `ID` | `CLI only` | limit usage to one run (requires a project); without --since, include the whole run |
| `--success` | `` | `CLI only` | include only successful attempts |
| `--estimate` | `` | `CLI only` | estimate median, range, sample count, and match level for each script using successful attempts of the last 90 days |
| `--attempts` | `` | `CLI only` | also list each group's attempts with run, job, start, wall time, CPU/GPU counts, resource-hours, and outcome |
| `--json` | `` | `ROTARI_USAGE_JSON` | print machine-readable JSON |

### `rotari wait`

wait for selected runs; a project snapshots its currently active runs

Usage: `rotari wait [PROJECT_OR_RUN_NAME_OR_RUN_ID ...]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `--disconnect-action` | `ACTION` | `ROTARI_DISCONNECT_ACTION` | when the wait client is killed or its terminal closes, detach or cancel selected runs (default detach); Ctrl-D or the end of terminal input always detaches (choices: detach, cancel) |
| `-r` / `--run-id` | `ID (repeatable)` | `ROTARI_RUN_ID` | run ID; may be repeated |
| `--timeout` | `DURATION` | `ROTARI_WAIT_TIMEOUT` | maximum wait duration |
| `--until-failure` | `` | `ROTARI_WAIT_UNTIL_FAILURE` | return as soon as a job of the run has failed with no retry left, without waiting for the rest |
| `--any` | `` | `CLI only` | return as soon as one selected run ends, like a shell's wait -n, and name the runs still running, which continue |
| `--json` | `` | `ROTARI_WAIT_JSON` | print each completed run as one JSON object |
| `--quiet` | `` | `ROTARI_WAIT_QUIET` | suppress normal progress and completion output; keep failure diagnostics and JSON results |
| `--all` | `` | `ROTARI_WAIT_ALL` | without a selector, wait for every active run in the basedir, not only those started from this shell |

### `rotari add`

add a command to a queue

Missing environment keys: add automatically warns when explicit --env keys used for the same script last time are omitted. It does not infer required variables from the script; validate them in the script.

Output checks and finish hooks: see rotari run --help.

Usage: `rotari add <command ...>`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-e` / `--executor` | `EXECUTOR` | `ROTARI_EXECUTOR` | job executor (choices: condor, local, lsf, pbs, sge, slurm, ssh) |
| `--executor-option` | `OPTION (repeatable)` | `ROTARI_EXECUTOR_OPTIONS` | option passed to the executor (sbatch/qsub/bsub/condor_submit/ssh); each value is split into words by shell quoting rules; replaces the run's executor options for this job; may be repeated |
| `--profile` | `NAME` | `ROTARI_ADD_PROFILE` | executor profile, a [profiles.NAME] config table: the jobs get its executor and executor options as if given with --executor and --executor-option, in place of configured ones, and --executor-option values are appended; not with --executor; an empty NAME uses no profile |
| `--output` | `FILE (repeatable)` | `CLI only` | stdout destination; stderr also goes here unless --error is specified; may be repeated |
| `--error` | `FILE (repeatable)` | `CLI only` | stderr destination; defaults to --output destinations; may be repeated |
| `--artifact` | `PATH (repeatable)` | `CLI only` | a file or directory the job writes or reads, recorded as an artifact candidate of each attempt besides the paths found statically in the job definition, which misses paths built at runtime; $ROTARI_ARRAY_TASK_ID, $ROTARI_JOB_DIR, and the job's --env and matrix variables expand; may be repeated |
| `--expect-written` | `PATTERN (repeatable)` | `CLI only` | warn when this job does not write a file matching the pattern, which may use the job's --env and matrix variables, $ROTARI_ARRAY_TASK_ID, and $ROTARI_JOB_DIR; may be repeated |
| `--require-written` | `PATTERN (repeatable)` | `CLI only` | fail this job when it does not write a file matching the pattern, which may use the job's --env and matrix variables, $ROTARI_ARRAY_TASK_ID, and $ROTARI_JOB_DIR; may be repeated |
| `--require-readable` | `PATH (repeatable)` | `CLI only` | fail this job before its command starts when PATH is not readable on the node it runs on (a directory must also be searchable); PATH is literal, without ~ or variable expansion, and absolute or relative to the job's working directory; may be repeated |
| `--require-gpus` | `N` | `CLI only` | fail this job before its command starts unless rotari probe finds at least N GPUs its process can use on the node, 0 to 100000 (see rotari probe; needs this rotari binary at the same path on the node); a profile's value is replaced; not part of the job's definition |
| `--require-free` | `DIR=SIZE (repeatable)` | `CLI only` | fail this job before its command starts unless rotari probe finds DIR writable with at least SIZE free on the node, such as /scratch=50G (K, M, G, T, P are powers of 1024; DIR is literal and absolute or relative to the job's working directory; needs this rotari binary at the same path on the node); may be repeated, once per DIR; replaces a profile's entry for the same DIR; not part of the job's definition |
| `--log-mode` | `MODE` | `CLI only` | internal log mode (choices: merge, separate) |
| `--open-mode` | `MODE` | `CLI only` | external output file mode (choices: append, truncate) |
| `--working-directory` | `DIR` | `ROTARI_ADD_WORKING_DIRECTORY` | working directory for the job; by default, the directory where rotari run or retry is started |
| `--env` | `KEY=VALUE (repeatable)` | `ROTARI_ADD_ENV` | environment variable for the job; may be repeated |
| `--job-name` | `NAME` | `ROTARI_JOB_NAME` | job name label |
| `--stage` | `NAME` | `ROTARI_ADD_STAGE` | stage that contains the job |
| `--tag` | `KEY=VALUE (repeatable)` | `CLI only` | a KEY=VALUE tag on the job, shown by show and selected by --filter-tag; KEY is up to 64 letters, digits, '_', '-', or '.'; not part of the job's definition, so --filter-changed ignores it; may be repeated |
| `--assume-gpus` | `N` | `CLI only` | fallback GPU count if the wrapper cannot detect one, 0 to 100000; does not reserve GPUs; detected counts take precedence; the job sees the resolved count as ROTARI_GPU_COUNT; not part of the job's definition, so --filter-changed ignores it |
| `--assume-cpus` | `N` | `CLI only` | fallback CPU core count if the wrapper cannot detect one, 1 to 100000; does not reserve CPUs; detected counts take precedence; the job sees the resolved count as ROTARI_CPU_COUNT; not part of the job's definition, so --filter-changed ignores it |
| `--depends-on` | `NAME\|ID (repeatable)` | `ROTARI_ADD_DEPENDS_ON` | a prerequisite that must succeed first: the name of a job, stage, array, or matrix, or a job ID (an array's ID stands for all its tasks); may be repeated |
| `--depends-on-finished` | `NAME\|ID (repeatable)` | `ROTARI_ADD_DEPENDS_ON_FINISHED` | a prerequisite, by name or job ID, that must finish first, whatever its result; may be repeated |
| `--depends-on-task` | `NAME (repeatable)` | `ROTARI_ADD_DEPENDS_ON_TASK` | name of an array or matrix: each task of this array, or member of this matrix, waits only for its counterparts there to succeed (the same task ID, the same values of shared matrix keys); may be repeated |
| `--depends-on-task-finished` | `NAME (repeatable)` | `ROTARI_ADD_DEPENDS_ON_TASK_FINISHED` | like --depends-on-task, but the counterparts only need to finish, whatever their result; may be repeated |
| `--timeout` | `DURATION` | `CLI only` | stop the job this long after it starts, such as 90m or 2h; it then fails with exit code 124 |
| `--pending-limit` | `DURATION` | `CLI only` | cancel the job if the scheduler has not started it this long after rotari submitted it, such as 30m (1m to 720h); it then fails as not started, on no host; needs the job's own slurm, pbs, lsf, sge, or condor executor (-e, a profile, or the configured one); time waiting in rotari, such as for a concurrency limit, does not count |
| `--retry` | `N` | `CLI only` | retry the job up to N times when it fails, instead of the run's --retry; 0 disables retries |
| `--retry-delay` | `DURATION` | `ROTARI_ADD_RETRY_DELAY` | wait this long before the job's first retry, such as 30s; retries are immediate by default |
| `--retry-backoff` | `FACTOR` | `ROTARI_ADD_RETRY_BACKOFF` | multiply the retry delay by this factor for each further retry, such as 2 |
| `--retry-max-delay` | `DURATION` | `ROTARI_ADD_RETRY_MAX_DELAY` | upper limit of the retry delay, such as 10m |
| `--retry-on` | `CONDITION (repeatable)` | `CLI only` | retry only failures matching one of these conditions: exit:N[,N...], kind:KIND, or cause:NAME; replaces the run's conditions for this job; may be repeated |
| `--no-retry-on` | `CONDITION (repeatable)` | `CLI only` | never retry failures matching one of these conditions, checked before --retry-on: exit:N[,N...], kind:KIND, or cause:NAME; replaces the run's conditions for this job; may be repeated |
| `--array` | `FIRST-LAST\|TASK[,TASK...]` | `ROTARI_ARRAY_RANGE` | create an array job range or selected tasks |
| `--array-concurrency` | `N` | `ROTARI_ADD_ARRAY_CONCURRENCY` | run at most N tasks of the array at once, on every executor; requires --array |
| `--matrix` | `KEY=VALUE[,VALUE...] (repeatable)` | `ROTARI_ADD_MATRIX` | expand a command into jobs from KEY=VALUE[,VALUE...] dimensions; may be repeated |
| `--matrix-exclude` | `KEY=VALUE[,KEY=VALUE...] (repeatable)` | `CLI only` | exclude matrix combinations matching KEY=VALUE[,KEY=VALUE...]; requires --matrix and may be repeated |
| `--json` | `` | `CLI only` | print allocated job IDs or the dry-run preview as JSON |
| `--quiet` | `` | `ROTARI_ADD_QUIET` | suppress success output |
| `--dry-run` | `` | `CLI only` | print what the command would change, and the project revision, without writing |
| `--if-revision` | `REVISION` | `CLI only` | apply only if the project revision is still this one, as printed by --dry-run |

### `rotari copy`

copy the latest run's jobs into the queue

Usage: `rotari copy [RUN_ID]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | source run ID; defaults to the latest run |
| `--to-project` | `NAME` | `CLI only` | copy into this project's queue instead, creating the project if needed; the copied jobs are unfinished there |
| `--failed` | `` | `ROTARI_COPY_FAILED` | short form of --filter-failed |
| `--unfinished` | `` | `ROTARI_COPY_UNFINISHED` | short form of --filter-unfinished |
| `--success` | `` | `ROTARI_COPY_SUCCESS` | short form of --filter-success |
| `-j` / `--job-id` | `ID (repeatable)` | `ROTARI_JOB_ID` | copy a job; may be repeated |
| `--job-name` | `NAME` | `ROTARI_JOB_NAME` | copy a job by name |
| `--stage` | `STAGE` | `ROTARI_COPY_STAGE` | only copy jobs in this stage, narrowed by any result filter |
| `--matrix` | `NAME` | `ROTARI_COPY_MATRIX` | only copy jobs of this matrix, named by its base job name, narrowed by any result filter |
| `--append` | `` | `ROTARI_COPY_APPEND` | append to a non-empty queue |
| `--overwrite` | `` | `ROTARI_COPY_OVERWRITE` | replace a non-empty queue |
| `--quiet` | `` | `ROTARI_COPY_QUIET` | suppress success output |
| `--filter-failed` | `` | `CLI only` | select jobs with a failed result |
| `--filter-unfinished` | `` | `CLI only` | select jobs without a finished result |
| `--filter-success` | `` | `CLI only` | select jobs with a successful result |
| `--filter-exit-code` | `N (repeatable)` | `CLI only` | select jobs with this exit code; may be repeated |
| `--filter-failure-kind` | `KIND (repeatable)` | `CLI only` | select jobs of this failure kind; may be repeated (choices: timeout, cancelled, blocked, oom, signal, missing_written, unreadable_path, unmet_requirement, budget, error) |
| `--filter-diagnosis` | `VALUE (repeatable)` | `CLI only` | select failed jobs matching a current diagnosis rule; may be repeated |
| `--filter-failure-cause` | `CAUSE (repeatable)` | `CLI only` | select failed jobs that failure summaries group under this cause; may be repeated |
| `--filter-host` | `PATTERN (repeatable)` | `CLI only` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `--filter-label` | `RE` | `CLI only` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `--filter-started-after` | `TIME` | `CLI only` | select jobs started at or after this time |
| `--filter-started-before` | `TIME` | `CLI only` | select jobs started before this time |
| `--filter-finished-after` | `TIME` | `CLI only` | select jobs finished at or after this time |
| `--filter-finished-before` | `TIME` | `CLI only` | select jobs finished before this time |
| `--filter-longer-than` | `DURATION` | `CLI only` | select jobs running at least this long |
| `--filter-shorter-than` | `DURATION` | `CLI only` | select jobs running less than this long |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `--dry-run` | `` | `CLI only` | print what the command would change, and the project revision, without writing |
| `--if-revision` | `REVISION` | `CLI only` | apply only if the project revision is still this one, as printed by --dry-run |

### `rotari run`

execute queued commands, optionally selecting jobs from a run; jobs that depend on a selected job execute too

Output checks: --watch-dir warns about overlapping writes after execution; it does not prevent overwrites. Run-level --expect-written warns about missing writes without changing success or retry selection; add --require-written to fail a job when one of its declared outputs is missing.

Finish hooks: run rotari config --notifications, then set argv in the [command] section of notifications.toml. The hook runs on the coordinator for selected events; hook errors do not change job/run outcomes.

Usage: `rotari run [RUN_ID]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | build the run from this saved run without changing the next queue; without it, a result filter copies the latest run only into an empty queue and otherwise uses the queued jobs |
| `--use-resubmit-options` | `` | `CLI only` | when starting from a saved run in this project, append each executed job's saved resubmit options after its normal options; not with --smoke |
| `--to-project` | `NAME` | `CLI only` | start the run in this project instead, creating it if needed, from the selected jobs of the saved run (--run-id, else the latest run); all of them execute there and no result is carried |
| `--run-name` | `NAME` | `ROTARI_RUN_NAME` | run name label |
| `--actor` | `LABEL` | `ROTARI_ACTOR` | who starts the run, such as an agent's name; recorded with the run and shown by show, runs, lineage, and the Web Activity page |
| `--note` | `TEXT` | `CLI only` | why this run is made; recorded with the run and shown by show and lineage; add more later with rotari notes add |
| `--local-concurrency` | `N` | `ROTARI_RUN_LOCAL_CONCURRENCY` | most local jobs running at once; 0 or unset: no limit |
| `--batch-concurrency` | `N` | `ROTARI_RUN_BATCH_CONCURRENCY` | most jobs submitted at once to each other executor (SSH, Slurm, PBS, LSF, SGE, HTCondor) without its own --<executor>-concurrency; 0 or unset: no limit |
| `--total-concurrency` | `N` | `ROTARI_RUN_TOTAL_CONCURRENCY` | most of the run's jobs running or submitted at once, on every executor; 0 or unset: no limit; to count the jobs of every run of a project, basedir, or masterdir, set total in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global] |
| `--tag-concurrency` | `KEY=N (repeatable)` | `ROTARI_RUN_TAG_CONCURRENCY` | most of the run's jobs running or submitted at once with each value of tag KEY, such as idea=10; jobs without the tag are not limited; may be repeated; to count the jobs of every run of a project, basedir, or masterdir, set tag.KEY in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global] |
| `--retry` | `N` | `ROTARI_RUN_RETRY` | retry failed jobs up to N times; explicit cancellations are not retried |
| `--retry-on` | `CONDITION (repeatable)` | `CLI only` | retry only failures matching one of these conditions: exit:N[,N...], kind:KIND, or cause:NAME; jobs with their own conditions keep them; may be repeated |
| `--no-retry-on` | `CONDITION (repeatable)` | `CLI only` | never retry failures matching one of these conditions, checked before --retry-on; jobs with their own conditions keep them; may be repeated |
| `--failed` | `` | `ROTARI_RUN_FAILED` | short form of --filter-failed; only execute failed jobs, others carry forward their previous result |
| `--unfinished` | `` | `ROTARI_RUN_UNFINISHED` | short form of --filter-unfinished; only execute unfinished jobs, others carry forward their previous result |
| `--success` | `` | `ROTARI_RUN_SUCCESS` | short form of --filter-success; only execute successful jobs, others carry forward their previous result |
| `-j` / `--job-id` | `ID (repeatable)` | `ROTARI_JOB_ID` | only execute this job and the jobs that depend on it, through --depends-on, --depends-on-finished, or --depends-on-task; may be repeated; not with a result filter; others carry forward their previous result |
| `--job-name` | `NAME` | `ROTARI_JOB_NAME` | only execute this job by name |
| `--stage` | `STAGE` | `ROTARI_RUN_STAGE` | only execute jobs in this stage, narrowed by any result filter; others carry forward their previous result |
| `--matrix` | `NAME` | `ROTARI_RUN_MATRIX` | only execute jobs of this matrix, named by its base job name, narrowed by any result filter; others carry forward their previous result |
| `--partial-array` | `` | `ROTARI_RUN_PARTIAL_ARRAY` | with a result filter, select array jobs per task instead of all-or-nothing (default true); pass =false to re-execute the whole array when any task matches |
| `--async` | `` | `ROTARI_RUN_ASYNC` | return after starting the run |
| `--json` | `` | `CLI only` | print the run ID and attempt states, or the dry-run plan, as JSON |
| `--disconnect-action` | `ACTION` | `ROTARI_DISCONNECT_ACTION` | when the client is killed or its terminal closes, detach or cancel (default detach); Ctrl-D or the end of terminal input always detaches (choices: detach, cancel) |
| `--quiet` | `` | `ROTARI_RUN_QUIET` | suppress progress and completion output |
| `-e` / `--executor` | `EXECUTOR` | `ROTARI_EXECUTOR` | execution executor override (choices: condor, local, lsf, pbs, sge, slurm, ssh) |
| `--env` | `ALL\|NONE` | `CLI only` | caller environment propagation mode (default ALL) (choices: ALL, NONE) |
| `--save-env` | `` | `ROTARI_RUN_SAVE_ENV` | save the values of the environment the jobs inherit, secrets included, in a file only you can read, until the run finishes, so that rotari continue restores them if the run is interrupted |
| `--notify` | `WHEN` | `CLI only` | always: notify how the run ended, whatever run_success and run_failure in notifications.toml select; never: notify nothing of this run (default: as notifications.toml says) (choices: always, never) |
| `--match-by` | `MODE` | `CLI only` | job identity matching (choices: job-id, fingerprint, id-and-fingerprint) |
| `--executor-option` | `OPTION (repeatable)` | `ROTARI_EXECUTOR_OPTIONS` | option passed to the executor (sbatch/qsub/bsub/condor_submit/ssh) of jobs without their own; each value is split into words by shell quoting rules; may be repeated |
| `--watch-dir` | `DIR (repeatable)` | `ROTARI_WATCH_DIR` | record which files under this directory, absolute or relative to each job's working directory, each attempt changed, and warn when another job also wrote one; not for SSH jobs; may be repeated |
| `--expect-written` | `PATTERN (repeatable)` | `ROTARI_EXPECT_WRITTEN` | warn when a successful job wrote no file matching this pattern; relative to each job's working directory or absolute; requires --watch-dir, not supported for SSH; does not change success or retry selection; may be repeated |
| `--smoke` | `` | `CLI only` | instead, try each job the run would execute once, changed as the [smoke] config section says (such as a shorter size and a time limit) and with ROTARI_SMOKE=1, in the project PROJECT.smoke, leaving this project's queue and history unchanged; reports whether each job passed: exited 0 and wrote each expect_written file |
| `--then-run` | `` | `CLI only` | with --smoke, start the real run with the same selection and options once every job passed; when any failed, start nothing and exit non-zero |
| `--smoke-env` | `NAME=VALUE (repeatable)` | `CLI only` | with --smoke, set this variable in each job, over its own value and the [smoke] env; may be repeated |
| `--smoke-executor-option` | `OPTION (repeatable)` | `CLI only` | with --smoke, give each job this executor option instead of its own and the [smoke] executor options; may be repeated |
| `--smoke-timeout` | `DURATION` | `CLI only` | with --smoke, each job's timeout instead of its own and the [smoke] timeout, such as 5m |
| `--ssh-concurrency` | `N` | `ROTARI_RUN_SSH_CONCURRENCY` | SSH executor concurrency |
| `--ssh-options` | `OPTION (repeatable)` | `ROTARI_RUN_SSH_OPTIONS` | SSH executor dispatch options; may be repeated |
| `--slurm-concurrency` | `N` | `ROTARI_RUN_SLURM_CONCURRENCY` | Slurm executor concurrency |
| `--slurm-options` | `OPTION (repeatable)` | `ROTARI_RUN_SLURM_OPTIONS` | Slurm executor dispatch options; may be repeated |
| `--slurm-submit-interval` | `DURATION` | `ROTARI_RUN_SLURM_SUBMIT_INTERVAL` | minimum Slurm submission interval |
| `--slurm-submit-retry-limit` | `N` | `ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT` | maximum retries for transient Slurm submission failures |
| `--pbs-concurrency` | `N` | `ROTARI_RUN_PBS_CONCURRENCY` | PBS executor concurrency |
| `--pbs-options` | `OPTION (repeatable)` | `ROTARI_RUN_PBS_OPTIONS` | PBS executor dispatch options; may be repeated |
| `--pbs-submit-interval` | `DURATION` | `ROTARI_RUN_PBS_SUBMIT_INTERVAL` | minimum PBS submission interval |
| `--pbs-submit-retry-limit` | `N` | `ROTARI_RUN_PBS_SUBMIT_RETRY_LIMIT` | maximum retries for transient PBS submission failures |
| `--lsf-concurrency` | `N` | `ROTARI_RUN_LSF_CONCURRENCY` | LSF executor concurrency |
| `--lsf-options` | `OPTION (repeatable)` | `ROTARI_RUN_LSF_OPTIONS` | LSF executor dispatch options; may be repeated |
| `--lsf-submit-interval` | `DURATION` | `ROTARI_RUN_LSF_SUBMIT_INTERVAL` | minimum LSF submission interval |
| `--lsf-submit-retry-limit` | `N` | `ROTARI_RUN_LSF_SUBMIT_RETRY_LIMIT` | maximum retries for transient LSF submission failures |
| `--sge-concurrency` | `N` | `ROTARI_RUN_SGE_CONCURRENCY` | SGE executor concurrency |
| `--sge-options` | `OPTION (repeatable)` | `ROTARI_RUN_SGE_OPTIONS` | SGE executor dispatch options; may be repeated |
| `--sge-submit-interval` | `DURATION` | `ROTARI_RUN_SGE_SUBMIT_INTERVAL` | minimum SGE submission interval |
| `--sge-submit-retry-limit` | `N` | `ROTARI_RUN_SGE_SUBMIT_RETRY_LIMIT` | maximum retries for transient SGE submission failures |
| `--condor-concurrency` | `N` | `ROTARI_RUN_CONDOR_CONCURRENCY` | HTCondor executor concurrency |
| `--condor-options` | `OPTION (repeatable)` | `ROTARI_RUN_CONDOR_OPTIONS` | HTCondor submit commands as KEY=VALUE, such as request_gpus=1; may be repeated |
| `--condor-submit-interval` | `DURATION` | `ROTARI_RUN_CONDOR_SUBMIT_INTERVAL` | minimum HTCondor submission interval |
| `--condor-submit-retry-limit` | `N` | `ROTARI_RUN_CONDOR_SUBMIT_RETRY_LIMIT` | maximum retries for transient HTCondor submission failures |
| `--filter-failed` | `` | `CLI only` | select jobs with a failed result |
| `--filter-unfinished` | `` | `CLI only` | select jobs without a finished result |
| `--filter-success` | `` | `CLI only` | select jobs with a successful result |
| `--filter-exit-code` | `N (repeatable)` | `CLI only` | select jobs with this exit code; may be repeated |
| `--filter-failure-kind` | `KIND (repeatable)` | `CLI only` | select jobs of this failure kind; may be repeated (choices: timeout, cancelled, blocked, oom, signal, missing_written, unreadable_path, unmet_requirement, budget, error) |
| `--filter-diagnosis` | `VALUE (repeatable)` | `CLI only` | select failed jobs matching a current diagnosis rule; may be repeated |
| `--filter-failure-cause` | `CAUSE (repeatable)` | `CLI only` | select failed jobs that failure summaries group under this cause; may be repeated |
| `--filter-changed` | `` | `CLI only` | select queued jobs whose definition changed from the reference run |
| `--filter-new` | `` | `CLI only` | select queued jobs with no matching job in the reference run |
| `--filter-host` | `PATTERN (repeatable)` | `CLI only` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `--filter-label` | `RE` | `CLI only` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `--filter-started-after` | `TIME` | `CLI only` | select jobs started at or after this time |
| `--filter-started-before` | `TIME` | `CLI only` | select jobs started before this time |
| `--filter-finished-after` | `TIME` | `CLI only` | select jobs finished at or after this time |
| `--filter-finished-before` | `TIME` | `CLI only` | select jobs finished before this time |
| `--filter-longer-than` | `DURATION` | `CLI only` | select jobs running at least this long |
| `--filter-shorter-than` | `DURATION` | `CLI only` | select jobs running less than this long |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `--dry-run` | `` | `CLI only` | print what the command would change, and the queue and plan revision, without writing |
| `--if-revision` | `REVISION` | `CLI only` | apply only if the queue and plan revision is still this one, as printed by --dry-run |

### `rotari retry`

run failed and unfinished jobs; with --job-id, run those jobs; jobs that depend on them execute too

Output checks: --watch-dir warns about overlapping writes after execution; it does not prevent overwrites. Run-level --expect-written warns about missing writes without changing success or retry selection; add --require-written to fail a job when one of its declared outputs is missing.

Finish hooks: run rotari config --notifications, then set argv in the [command] section of notifications.toml. The hook runs on the coordinator for selected events; hook errors do not change job/run outcomes.

Usage: `rotari retry [RUN_ID]`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | build the retry from this saved run without changing the next queue; without it, retry copies the latest run only into an empty queue and otherwise uses the queued jobs |
| `--use-resubmit-options` | `` | `CLI only` | when starting from a saved run in this project, append each executed job's saved resubmit options after its normal options; not with --smoke |
| `--to-project` | `NAME` | `CLI only` | start the run in this project instead, creating it if needed, from the selected jobs of the saved run (--run-id, else the latest run); all of them execute there and no result is carried |
| `--run-name` | `NAME` | `ROTARI_RUN_NAME` | run name label |
| `--actor` | `LABEL` | `ROTARI_ACTOR` | who starts the run, such as an agent's name; recorded with the run and shown by show, runs, lineage, and the Web Activity page |
| `--note` | `TEXT` | `CLI only` | why this run is made; recorded with the run and shown by show and lineage; add more later with rotari notes add |
| `--local-concurrency` | `N` | `ROTARI_RUN_LOCAL_CONCURRENCY` | most local jobs running at once; 0 or unset: no limit |
| `--batch-concurrency` | `N` | `ROTARI_RUN_BATCH_CONCURRENCY` | most jobs submitted at once to each other executor (SSH, Slurm, PBS, LSF, SGE, HTCondor) without its own --<executor>-concurrency; 0 or unset: no limit |
| `--total-concurrency` | `N` | `ROTARI_RUN_TOTAL_CONCURRENCY` | most of the run's jobs running or submitted at once, on every executor; 0 or unset: no limit; to count the jobs of every run of a project, basedir, or masterdir, set total in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global] |
| `--tag-concurrency` | `KEY=N (repeatable)` | `ROTARI_RUN_TAG_CONCURRENCY` | most of the run's jobs running or submitted at once with each value of tag KEY, such as idea=10; jobs without the tag are not limited; may be repeated; to count the jobs of every run of a project, basedir, or masterdir, set tag.KEY in the config table [concurrency.project], [concurrency.basedir], or [concurrency.global] |
| `--retry` | `N` | `ROTARI_RUN_RETRY` | retry failed jobs up to N times; explicit cancellations are not retried |
| `--retry-on` | `CONDITION (repeatable)` | `CLI only` | retry only failures matching one of these conditions: exit:N[,N...], kind:KIND, or cause:NAME; jobs with their own conditions keep them; may be repeated |
| `--no-retry-on` | `CONDITION (repeatable)` | `CLI only` | never retry failures matching one of these conditions, checked before --retry-on; jobs with their own conditions keep them; may be repeated |
| `--failed` | `` | `ROTARI_RUN_FAILED` | only execute failed jobs, instead of failed and unfinished jobs; others carry forward their previous result |
| `--unfinished` | `` | `ROTARI_RUN_UNFINISHED` | only execute unfinished jobs, instead of failed and unfinished jobs; others carry forward their previous result |
| `--success` | `` | `ROTARI_RUN_SUCCESS` | only execute successful jobs, instead of failed and unfinished jobs; others carry forward their previous result |
| `-j` / `--job-id` | `ID (repeatable)` | `ROTARI_JOB_ID` | only execute this job and the jobs that depend on it, through --depends-on, --depends-on-finished, or --depends-on-task, instead of failed and unfinished jobs; may be repeated |
| `--job-name` | `NAME` | `ROTARI_JOB_NAME` | only execute this job by name |
| `--stage` | `STAGE` | `ROTARI_RUN_STAGE` | only retry jobs in this stage |
| `--matrix` | `NAME` | `ROTARI_RUN_MATRIX` | only retry jobs of this matrix, named by its base job name |
| `--partial-array` | `` | `ROTARI_RUN_PARTIAL_ARRAY` | with a result filter, select array jobs per task instead of all-or-nothing (default true); pass =false to re-execute the whole array when any task matches |
| `--async` | `` | `ROTARI_RUN_ASYNC` | return after starting the run |
| `--json` | `` | `CLI only` | print the run ID and attempt states, or the dry-run plan, as JSON |
| `--disconnect-action` | `ACTION` | `ROTARI_DISCONNECT_ACTION` | when the client is killed or its terminal closes, detach or cancel (default detach); Ctrl-D or the end of terminal input always detaches (choices: detach, cancel) |
| `--quiet` | `` | `ROTARI_RUN_QUIET` | suppress progress and completion output |
| `-e` / `--executor` | `EXECUTOR` | `ROTARI_EXECUTOR` | execution executor override (choices: condor, local, lsf, pbs, sge, slurm, ssh) |
| `--env` | `ALL\|NONE` | `CLI only` | caller environment propagation mode (default ALL) (choices: ALL, NONE) |
| `--save-env` | `` | `ROTARI_RUN_SAVE_ENV` | save the values of the environment the jobs inherit, secrets included, in a file only you can read, until the run finishes, so that rotari continue restores them if the run is interrupted |
| `--notify` | `WHEN` | `CLI only` | always: notify how the run ended, whatever run_success and run_failure in notifications.toml select; never: notify nothing of this run (default: as notifications.toml says) (choices: always, never) |
| `--match-by` | `MODE` | `CLI only` | job identity matching (choices: job-id, fingerprint, id-and-fingerprint) |
| `--executor-option` | `OPTION (repeatable)` | `ROTARI_EXECUTOR_OPTIONS` | option passed to the executor (sbatch/qsub/bsub/condor_submit/ssh) of jobs without their own; each value is split into words by shell quoting rules; may be repeated |
| `--watch-dir` | `DIR (repeatable)` | `ROTARI_WATCH_DIR` | record which files under this directory, absolute or relative to each job's working directory, each attempt changed, and warn when another job also wrote one; not for SSH jobs; may be repeated |
| `--expect-written` | `PATTERN (repeatable)` | `ROTARI_EXPECT_WRITTEN` | warn when a successful job wrote no file matching this pattern; relative to each job's working directory or absolute; requires --watch-dir, not supported for SSH; does not change success or retry selection; may be repeated |
| `--smoke` | `` | `CLI only` | instead, try each job the run would execute once, changed as the [smoke] config section says (such as a shorter size and a time limit) and with ROTARI_SMOKE=1, in the project PROJECT.smoke, leaving this project's queue and history unchanged; reports whether each job passed: exited 0 and wrote each expect_written file |
| `--then-run` | `` | `CLI only` | with --smoke, start the real run with the same selection and options once every job passed; when any failed, start nothing and exit non-zero |
| `--smoke-env` | `NAME=VALUE (repeatable)` | `CLI only` | with --smoke, set this variable in each job, over its own value and the [smoke] env; may be repeated |
| `--smoke-executor-option` | `OPTION (repeatable)` | `CLI only` | with --smoke, give each job this executor option instead of its own and the [smoke] executor options; may be repeated |
| `--smoke-timeout` | `DURATION` | `CLI only` | with --smoke, each job's timeout instead of its own and the [smoke] timeout, such as 5m |
| `--ssh-concurrency` | `N` | `ROTARI_RUN_SSH_CONCURRENCY` | SSH executor concurrency |
| `--ssh-options` | `OPTION (repeatable)` | `ROTARI_RUN_SSH_OPTIONS` | SSH executor dispatch options; may be repeated |
| `--slurm-concurrency` | `N` | `ROTARI_RUN_SLURM_CONCURRENCY` | Slurm executor concurrency |
| `--slurm-options` | `OPTION (repeatable)` | `ROTARI_RUN_SLURM_OPTIONS` | Slurm executor dispatch options; may be repeated |
| `--slurm-submit-interval` | `DURATION` | `ROTARI_RUN_SLURM_SUBMIT_INTERVAL` | minimum Slurm submission interval |
| `--slurm-submit-retry-limit` | `N` | `ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT` | maximum retries for transient Slurm submission failures |
| `--pbs-concurrency` | `N` | `ROTARI_RUN_PBS_CONCURRENCY` | PBS executor concurrency |
| `--pbs-options` | `OPTION (repeatable)` | `ROTARI_RUN_PBS_OPTIONS` | PBS executor dispatch options; may be repeated |
| `--pbs-submit-interval` | `DURATION` | `ROTARI_RUN_PBS_SUBMIT_INTERVAL` | minimum PBS submission interval |
| `--pbs-submit-retry-limit` | `N` | `ROTARI_RUN_PBS_SUBMIT_RETRY_LIMIT` | maximum retries for transient PBS submission failures |
| `--lsf-concurrency` | `N` | `ROTARI_RUN_LSF_CONCURRENCY` | LSF executor concurrency |
| `--lsf-options` | `OPTION (repeatable)` | `ROTARI_RUN_LSF_OPTIONS` | LSF executor dispatch options; may be repeated |
| `--lsf-submit-interval` | `DURATION` | `ROTARI_RUN_LSF_SUBMIT_INTERVAL` | minimum LSF submission interval |
| `--lsf-submit-retry-limit` | `N` | `ROTARI_RUN_LSF_SUBMIT_RETRY_LIMIT` | maximum retries for transient LSF submission failures |
| `--sge-concurrency` | `N` | `ROTARI_RUN_SGE_CONCURRENCY` | SGE executor concurrency |
| `--sge-options` | `OPTION (repeatable)` | `ROTARI_RUN_SGE_OPTIONS` | SGE executor dispatch options; may be repeated |
| `--sge-submit-interval` | `DURATION` | `ROTARI_RUN_SGE_SUBMIT_INTERVAL` | minimum SGE submission interval |
| `--sge-submit-retry-limit` | `N` | `ROTARI_RUN_SGE_SUBMIT_RETRY_LIMIT` | maximum retries for transient SGE submission failures |
| `--condor-concurrency` | `N` | `ROTARI_RUN_CONDOR_CONCURRENCY` | HTCondor executor concurrency |
| `--condor-options` | `OPTION (repeatable)` | `ROTARI_RUN_CONDOR_OPTIONS` | HTCondor submit commands as KEY=VALUE, such as request_gpus=1; may be repeated |
| `--condor-submit-interval` | `DURATION` | `ROTARI_RUN_CONDOR_SUBMIT_INTERVAL` | minimum HTCondor submission interval |
| `--condor-submit-retry-limit` | `N` | `ROTARI_RUN_CONDOR_SUBMIT_RETRY_LIMIT` | maximum retries for transient HTCondor submission failures |
| `--filter-failed` | `` | `CLI only` | select jobs with a failed result |
| `--filter-unfinished` | `` | `CLI only` | select jobs without a finished result |
| `--filter-success` | `` | `CLI only` | select jobs with a successful result |
| `--filter-exit-code` | `N (repeatable)` | `CLI only` | select jobs with this exit code; may be repeated |
| `--filter-failure-kind` | `KIND (repeatable)` | `CLI only` | select jobs of this failure kind; may be repeated (choices: timeout, cancelled, blocked, oom, signal, missing_written, unreadable_path, unmet_requirement, budget, error) |
| `--filter-diagnosis` | `VALUE (repeatable)` | `CLI only` | select failed jobs matching a current diagnosis rule; may be repeated |
| `--filter-failure-cause` | `CAUSE (repeatable)` | `CLI only` | select failed jobs that failure summaries group under this cause; may be repeated |
| `--filter-changed` | `` | `CLI only` | select queued jobs whose definition changed from the reference run |
| `--filter-new` | `` | `CLI only` | select queued jobs with no matching job in the reference run |
| `--filter-host` | `PATTERN (repeatable)` | `CLI only` | select jobs run on a matching host: the hostname the job recorded or, for a job on one Slurm node, the node's Slurm name; may be repeated |
| `--filter-label` | `RE` | `CLI only` | select jobs whose attempt label, written to $ROTARI_LABEL_FILE, matches this Go regexp |
| `--filter-started-after` | `TIME` | `CLI only` | select jobs started at or after this time |
| `--filter-started-before` | `TIME` | `CLI only` | select jobs started before this time |
| `--filter-finished-after` | `TIME` | `CLI only` | select jobs finished at or after this time |
| `--filter-finished-before` | `TIME` | `CLI only` | select jobs finished before this time |
| `--filter-longer-than` | `DURATION` | `CLI only` | select jobs running at least this long |
| `--filter-shorter-than` | `DURATION` | `CLI only` | select jobs running less than this long |
| `--filter-command` | `RE` | `CLI only` | select jobs whose argv matches this Go regexp |
| `--filter-tag` | `KEY=VALUE (repeatable)` | `CLI only` | select jobs with this tag (see add --tag); when repeated, jobs with every one |
| `--filter-stage` | `NAME` | `CLI only` | select jobs in this stage; same as --stage |
| `--filter-not-stage` | `NAME (repeatable)` | `CLI only` | exclude jobs in this stage; may be repeated |
| `--filter-matrix` | `NAME` | `CLI only` | select jobs of this matrix, named by its base job name; same as --matrix |
| `--filter-not-matrix` | `NAME (repeatable)` | `CLI only` | exclude jobs of this matrix, named by its base job name; may be repeated |
| `--dry-run` | `` | `CLI only` | print what the command would change, and the queue and plan revision, without writing |
| `--if-revision` | `REVISION` | `CLI only` | apply only if the queue and plan revision is still this one, as printed by --dry-run |

### `rotari server`

manage the background server

| Subcommand | Description |
| --- | --- |
| `status` | show server status |
| `list` | list servers |
| `shutdown` | shut down server |

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | server registry directory |

### `rotari web`

serve the web status UI

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `--host` | `HOST` | `ROTARI_WEB_HOST` | HTTP listen host (live server only; cannot be combined with --static-dir); with job control, not read from a workspace, basedir, or project config |
| `--port` | `PORT` | `ROTARI_WEB_PORT` | HTTP listen port (live server only; cannot be combined with --static-dir) |
| `--detach` | `` | `CLI only` | start the live server in the background, where it outlives the session that started it, and return once it listens, printing its URL, PID, and log; if one already runs on this host for this user, report it instead, or fail if its options differ; stop it with --shutdown; cannot be combined with --static-dir |
| `--disconnect-action` | `ACTION` | `ROTARI_WEB_DISCONNECT_ACTION` | when the terminal of an attached rotari web closes, or its client gets SIGHUP or SIGTERM or is killed, stop the server or detach it (default stop); Ctrl-D at a terminal always detaches and Ctrl-C always stops; not with --detach (choices: stop, detach) |
| `--shutdown` | `` | `CLI only` | stop this host's detached server (see --detach): list what runs in its shells and ask first when anything does, send it SIGTERM, and wait for it to stop; takes no other server option |
| `--yes` | `` | `CLI only` | with --shutdown, stop the server without asking, even when its shells run something |
| `--static-dir` | `DIR` | `ROTARI_WEB_STATIC_DIR` | generate a static web UI |
| `--allow-control` | `` | `ROTARI_WEB_ALLOW_CONTROL` | enable job control (copy/change/remove/cancel/clear) in the live server, which then requires a token (generated and printed with a sign-in URL when none is set); false makes it read-only and serves it without a token unless one is set; incompatible with --static-dir |
| `--auth-token` | `TOKEN` | `ROTARI_WEB_AUTH_TOKEN` | require this token on the live server: browsers sign in with it, API clients send it in Authorization: Bearer or X-Rotari-Token; with job control, one is generated when none is set; cannot be combined with --static-dir; prefer ROTARI_WEB_AUTH_TOKEN for secrets; with job control, not read from a workspace, basedir, or project config |
| `--notifications` | `` | `ROTARI_WEB_NOTIFICATIONS` | default state of the browser desktop-notification toggle; pass --notifications=false to default it off |
| `--static-artifact-contents` | `` | `CLI only` | copy previewable artifact files (up to 10 MiB each, 100 MiB in all) into the static export so previews work there; requires --static-dir |
| `--artifact-root` | `DIR (repeatable)` | `CLI only` | also serve recorded artifact files under this directory, besides each job's working directory (live server only; may be repeated; cannot be combined with --static-dir) |
| `--add-masterdir` | `DIR (repeatable)` | `CLI only` | offer another trusted master registry directory in Settings to everyone using this server (live server only; may be repeated) |
| `--allow-exec` | `` | `ROTARI_WEB_ALLOW_EXEC` | let the Web UI run the commands registered in the global launchers.toml against artifacts, and submit, as you, the scheduled queues of each registered state directory, the workflow.yaml of its projects, and the scheduled host probes of its probe-hosts.toml (rotari config --probe-hosts), and continue the interrupted runs of the clusters in the global clusters.toml over ssh; on by default since v0.1.37 (--allow-exec=false turns it off; --allow-control=false and --static-dir turn it off unless it is set); requires job control and a token (generated and printed when none is set); cannot be combined with --static-dir; read only from the command line, the environment, the global config, or --config FILE when no other user can change it, not from a workspace, basedir, or project config |
| `--allow-terminal` | `` | `ROTARI_WEB_ALLOW_TERMINAL` | let the Web UI open a shell on this host, as you, for anyone who can sign in; on by default since v0.1.37 (--allow-terminal=false turns it off; --allow-control=false and --static-dir turn it off unless it is set); requires job control and a token (generated and printed when none is set), and a direct localhost connection or HTTPS; cannot be combined with --static-dir; read only from the command line, the environment, the global config, or --config FILE when no other user can change it, not from a workspace, basedir, or project config |
| `--terminal-idle-timeout` | `DURATION` | `ROTARI_WEB_TERMINAL_IDLE_TIMEOUT` | with --allow-terminal, end the shells this long after the last Web page closes: 0, the default, for no limit (shells then last as long as the server), or at least 2m |
| `--terminal-job-ports` | `` | `ROTARI_WEB_TERMINAL_JOB_PORTS` | with --allow-terminal, open the ports that running jobs listen on on other hosts, such as compute nodes, from their logs, through your own ssh and only when asked to (default true; pass --terminal-job-ports=false to connect to no other host); read only from the command line, the environment, the global config, or --config FILE when no other user can change it, not from a workspace, basedir, or project config, which can only turn it off |
| `--terminal-max-shells` | `COUNT` | `ROTARI_WEB_TERMINAL_MAX_SHELLS` | with --allow-terminal, how many shells may run at once (default 32) |
| `--terminal-max-shells-per-project` | `COUNT` | `ROTARI_WEB_TERMINAL_MAX_SHELLS_PER_PROJECT` | with --allow-terminal, how many shells of one project, or of one basedir's own pages, may run at once (default 8) |
| `--terminal-replay-size` | `SIZE` | `ROTARI_WEB_TERMINAL_REPLAY_SIZE` | with --allow-terminal, how much of each shell's recent output to show again after switching tabs or following a link, in bytes, KiB, or MiB, from 1KiB to 64MiB (default 256KiB) |
| `--terminal-shell` | `PATH` | `ROTARI_WEB_TERMINAL_SHELL` | with --allow-terminal, the shell to run (default: $SHELL, or /bin/sh) |
| `--terminal-shell-integration` | `` | `ROTARI_WEB_TERMINAL_SHELL_INTEGRATION` | with --allow-terminal, start bash and zsh with rotari's own startup files, which read yours and mark each prompt and command so that the terminal panel shows commands as blocks with their exit codes; your files are not changed, and other shells start as login shells either way (default true; pass --terminal-shell-integration=false to start bash and zsh as plain login shells) |
| `--allowed-host` | `NAME (repeatable)` | `ROTARI_WEB_ALLOWED_HOST` | also accept this Host name besides localhost, 127.0.0.1, ::1, and a specific --host: for every request with --allow-exec or --allow-terminal, otherwise for requests that change state (may be repeated); read only from the command line, the environment, the global config, or --config FILE when no other user can change it, not from a workspace, basedir, or project config |

### `rotari tableview`

view a delimited or JSON Lines table, a Markdown or script file, a PDF, an image, audio, or video file, or a directory's files in the Web UI's Table viewer

Usage: `rotari tableview PATH`

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--host` | `HOST` | `CLI only` | HTTP listen host |
| `--port` | `PORT` | `CLI only` | HTTP listen port; without it, the next free port after the default |
| `--auth-token` | `TOKEN` | `ROTARI_WEB_AUTH_TOKEN` | require this token in Authorization: Bearer or X-Rotari-Token; prefer ROTARI_WEB_AUTH_TOKEN for secrets; cannot be combined with --static-dir |
| `--static-dir` | `DIR` | `CLI only` | write a static snapshot of the Table viewer for a delimited or JSON Lines file (up to 10,000 rows, with its media files up to 10 MiB each, 100 MiB in all) instead of serving; filters are fixed, and delimited files also keep their separator and header row; cannot be combined with --host, --port, or --auth-token |

### `rotari mcp`

serve rotari's tools over MCP on stdio or a Unix socket, or connect to a resident listener

Modes: each process runs in one mode. With neither --listen nor --connect, rotari mcp serves one MCP client on its stdin/stdout and exits when that client disconnects. --listen is the server side: it keeps running and serves many clients on a Unix socket instead of stdin/stdout; it prints where it listens and how to connect on start. --connect is the client side: it relays its stdin/stdout to a running listener, so an MCP client can start rotari mcp --connect as its stdio server. --call TOOL and --list-tools are client sides for shells and scripts: each connects as --connect does, makes one request, prints the result, and exits. --endpoint only tells the client side where the listener is; without it, the client uses the listener recorded under the master directory. Stdio servers and a listener can run at the same time as separate processes, but only one listener may serve a master directory.

Tool sets: --tools chooses which tools a server offers. agent (the default on stdin/stdout) offers rotari_* tools that read runs, add notes to them, and preview each change to a project before making it. cli (the default with --listen) offers add, change, run, retry, continue, status, show, cancel, unlock, usage, host_report, and list, add, update, append and remove for both notes_ and stickies_, shaped like the CLI commands. Run and retry return a new run ID at once; continue returns the interrupted run's existing ID. A client uses the listener's tool set.

Addresses: --listen with no value uses MASTERDIR/mcp/HOST.sock; --listen unix:/absolute/path chooses the socket. --endpoint takes unix:/absolute/path on the listener's host, or ssh:HOST:/absolute/path from another host. TCP and HTTP are not supported, because the owner-only socket is the access control.

--call: --arguments is the tool's arguments as a JSON object, or - to read it from stdin; --list-tools shows each tool's arguments. A cli tool's cwd defaults to the current directory, which must also exist on the listener's host. The tool's text goes to stdout, or to stderr with its exit code when the tool reports an error; --json prints its structured result. Exit status 4 means the connection ended before the tool answered, so check status before repeating a run.

Examples, for agents whose jobs end before their runs do:

    # once, on a login host, in tmux or a service
    rotari mcp --listen
    # from a job on any host that sees the same master directory
    rotari mcp --list-tools
    rotari mcp --call add --arguments '{"project": "demo", "executor": "slurm", "command": ["python", "train.py"]}'
    rotari mcp --call run --arguments '{"project": "demo"}'
    rotari mcp --call status --arguments '{"project": "demo"}'
    # if interrupted, preview before continuing the same run
    rotari mcp --call continue --arguments '{"run_id": "RUN_ID", "dry_run": true}'
    # from a host that does not see it, over SSH
    rotari mcp --list-tools --endpoint ssh:login1:/home/me/.local/state/rotari/master/mcp/login1.sock

rotari guide short-jobs explains this workflow.

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `--masterdir` | `DIR` | `ROTARI_MASTERDIR` | master registry directory whose runs and basedirs the tools serve |
| `--listen` | `SOCKET` | `CLI only` | server side: keep running and serve many MCP clients on a Unix socket instead of stdin/stdout; SOCKET is unix:/absolute/path, and no value uses MASTERDIR/mcp/HOST.sock (TCP is not supported) |
| `--connect` | `` | `CLI only` | client side: relay stdin/stdout to a running listener, found under the master directory unless --endpoint is given |
| `--call` | `TOOL` | `CLI only` | client side: call one tool of a running listener, print its result, and exit with its status |
| `--list-tools` | `` | `CLI only` | client side: list a running listener's tools and their arguments |
| `--arguments` | `JSON` | `CLI only` | with --call: the tool's arguments as a JSON object, or - to read them from stdin |
| `--json` | `` | `CLI only` | with --call or --list-tools: print the structured result, or the tool list, as JSON |
| `--endpoint` | `ENDPOINT` | `CLI only` | where the client side finds the listener: unix:/absolute/path on its host, or ssh:HOST:/absolute/path from another host (TCP is not supported) |
| `--tools` | `PROFILE` | `CLI only` | which tools a server offers: agent (rotari_* tools with previews; default on stdin/stdout) or cli (add, change, run, retry, continue, status, show, cancel, unlock, usage, host_report, notes_* and stickies_*; default with --listen); not with --connect, --call, or --list-tools (choices: agent, cli) |

### `rotari completion`

print shell completion script

| Subcommand | Description |
| --- | --- |
| `bash` | bash completion |
| `zsh` | zsh completion |
| `fish` | fish completion |
| `install` | install completion for the current shell |

### `rotari schema`

print the CLI schema as JSON

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--json` | `` | `CLI only` | print the schema as JSON |

### `rotari guide`

print a usage guide for coding agents

With TOPIC, prints that workflow's guide instead; the guide lists the topics.

Usage: `rotari guide [TOPIC]`

### `rotari version`

print version

A release build also prints the address of its release notes on a second line, and every build but a local one what it was installed from: release binary, Python package (pip), Homebrew, container image, or go install (unknown when the build does not say).

### `rotari env`

list ROTARI environment variables

### `rotari bug-report`

collect evidence for a rotari bug report, with secrets removed

| Option | Value | Environment | Description |
| --- | --- | --- | --- |
| `--config` | `FILE` | `CLI only` | config file to use |
| `-b` / `--basedir` | `DIR` | `ROTARI_BASEDIR` | state directory |
| `-p` / `--project-name` | `NAME` | `ROTARI_PROJECT_NAME` | project name |
| `-r` / `--run-id` | `ID` | `ROTARI_RUN_ID` | run to collect (default: the latest run; an attempt ID given with --job-id also names its run) |
| `-j` / `--job-id` | `ID (repeatable)` | `ROTARI_JOB_ID` | job or attempt to collect (default: the run's jobs that did not succeed); may be repeated |
| `--output` | `FILE` | `CLI only` | write a .tar.gz bundle to FILE instead of printing the Markdown summary |
| `--full-output` | `` | `CLI only` | include whole job output files, up to 64 MiB each, instead of their last 64 KiB |
| `--no-output` | `` | `CLI only` | include no job output |
| `--no-redact` | `` | `CLI only` | keep paths and hostnames; secrets are removed regardless |

<!-- END GENERATED CLI REFERENCE -->
