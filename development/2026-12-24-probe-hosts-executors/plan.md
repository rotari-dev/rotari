# Plan: `rotari probe-hosts` on every executor

Created: 2026-12-24 (before implementation)
Status: done. Implemented 2026-12-24 (phases 1–4; see the work log). Accepted with decisions E1–E5 below.

## Purpose

`rotari probe-hosts` and its schedules
([scheduled node probes plan](../2026-12-23-scheduled-node-probes/plan.md))
work only on Slurm. The user asked (2026-12-24) for every executor rotari
has: PBS, LSF, Grid Engine, ssh, and local. This replaces that plan's
phase 2 (PBS only).

## Scope

`probe-hosts --executor NAME` and a schedule's `executor`, with per-executor
targets, pinning, request, and pending limit:

| Executor | Targets | Node states | Pinned with | Small request | GPUs | Pending limit |
| --- | --- | --- | --- | --- | --- | --- |
| slurm | `--partition`, `--hosts` | `sinfo` (as now) | `--nodelist`, `--partition` | as now | `--gres=gpu:N` | `--deadline` (as now) |
| pbs | `--queue`, `--hosts` | `pbsnodes -a` | `-l select=1:host=H:ncpus=1:mem=1gb`, `-q` | `-l walltime=00:05:00` | `:ngpus=N` in the select | `add --pending-limit` |
| lsf | `--queue`, `--hosts` | `bhosts -w` | `-m H`, `-q` | `-n 1`, `-W 5`, `-R rusage[mem=1024]` | `-gpu num=N` | `add --pending-limit` |
| sge | `--queue`, `--hosts` | `qstat -f -q Q` / `qhost` | `-q Q@H`, or `-l hostname=H` | `-l h_rt=0:5:0` | none: site-specific, from `--executor-option` | `add --pending-limit` |
| ssh | `--hosts` | none: every host is tried | the host, as the executor's first option | none | none: probes what the host has | none |
| local | none: this host | none | none | none | none | none |

- **Queues** (`--queue Q,...`, `queue` in a schedule): a queue's hosts at
  submit time. PBS: nodes whose `queue` attribute or
  `resources_available.Qlist` names the queue; a queue no node is tied to
  is refused (PBS does not otherwise say which hosts a queue uses). LSF:
  the `HOSTS:` of `bqueues -l Q`, `all` meaning every host of `bhosts`, a
  host group expanded with `bmgroup`. SGE: the queue instances `Q@H` of
  `qstat -f -q Q`, with their states. Several queues behave as several
  partitions do: listed in order, a host in more than one probed once, in
  the first.
- **Usable states.** PBS: `free`, `job-busy`, `job-exclusive`, `resv-exclusive`;
  others (`offline`, `down`, `state-unknown`, ...) skipped. LSF: `ok`,
  `closed_Full`, `closed_Excl`; `closed_Adm`, `closed_LIM`, `unavail`,
  `unreach`, ... skipped. SGE: an instance with no state letters or only
  `a` (alarm); `u`, `d`, `D`, `E`, `s`, `S`, `C`, `c`, `o` skipped.
- **Owned options** per executor (where the job runs and how long it may
  run), refused in `--executor-option` as `--nodelist` is on Slurm.
- **ssh:** every `--hosts` host gets a job whose first executor option is
  the host; `--executor-option` adds ssh options. No state check, so an
  unreachable host fails its probe, which `host-report` shows. Without an
  allocation, `--require-gpus` checks the GPUs the host has: probe-hosts
  passes no `--allocated-gpus`. `--pending-limit` is refused.
- **local:** one job on the host rotari runs on; `--hosts`, `--queue`,
  `--partition`, `--exclude-hosts`, and `--pending-limit` are refused.
- **Web:** the schedule form offers every executor and shows the target
  fields that executor takes (partition for slurm, queue for pbs, lsf,
  sge, hosts for all but local), with their descriptions.

## Non-goals

- Taking whole nodes, or a site's GPU complex on SGE.
- Checking ssh hosts' reachability before submitting.

## Decisions

- **E1. Executors:** PBS, LSF, SGE, ssh, and local (the user, 2026-12-24).
- **E2. Pending limit off Slurm:** rotari cancels a probe still queued,
  through the public `add --pending-limit`
  ([pending limit plan](../2026-12-24-pending-limit/plan.md)); Slurm keeps
  `--deadline`.
- **E3. `--queue`** for PBS, LSF, and SGE; `--partition` stays Slurm's.
  Each executor refuses the other's flag.
- **E4. Default executor:** the configured one, as for `rotari add`
  (local when none); a schedule's `executor` stays `slurm` when unset, as
  files written so far mean.
- **E5. Testing:** fake `pbsnodes`, `bhosts`, `bqueues`, `bmgroup`,
  `bsub`, `qstat`, `qhost`, `qsub` (PBS's and SGE's), and ssh in
  conformance; PBS also in
  the PBS container of `scripts/scheduler-integration.sh` if its image
  allows. LSF and SGE are checked with fakes only; their limits are
  documented.

## Phases

1. `add --pending-limit` (its own plan).
2. probe-hosts: the executor abstraction (lister, pinning, request, owned
   options) with Slurm unchanged, then local and ssh.
3. PBS, LSF, SGE targets and queues.
4. Schedules and the Web form for every executor.

## Tests and validation for completion

- Unit tests per executor of listing (from recorded command output),
  states, pinning, and owned options.
- Conformance per executor with fake commands: a round's jobs and options,
  skipped hosts, a queue's hosts, refusals of the other executors' flags.
- `scripts/check.sh`; the PBS container when available.
