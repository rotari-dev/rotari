# Plan: Scheduled node probes from `rotari web`

Created: 2026-12-23 (before implementation)
Status: Draft; direction agreed with the user on 2026-12-23, decisions
A–H below open.

## Purpose

`rotari host-report` ([host-history plan](../2026-12-23-host-history/plan.md))
shows node facts only where a job happened to run `rotari probe`, which jobs
do only when asked (`--require-gpus`, `--require-free`, or `rotari probe` in
the command). Probing every job was rejected: it costs seconds per job and
needs the rotari binary on every node.

Instead, rotari submits `rotari probe` itself, as ordinary jobs through the
Slurm or PBS executor, to the hosts or partitions the user names, with the
checks the user chooses, on a schedule. Their reports are saved in the
attempts like any probe's, so `host-report` and the run pages read them
with no new storage.

## Direction agreed with the user (2026-12-23)

- A command submits one round of probes; GPU and path checks are its
  options (those of `rotari probe`). On Slurm the targets are named hosts or
  a partition; PBS likewise with a queue and hosts.
- Rotari does not get another resident program. The periodic schedule runs
  inside `rotari web`, started by an option of `rotari web`, and is switched
  on and off from the Web UI. (Cron alone was not wanted; the one-shot
  command stays for agents and scripts, which do not use the Web UI.)

## Scope

1. **One-shot command** (working name `rotari probe-nodes`, decision A):
   resolves the targets, submits one probe job per host, and returns the run
   ID. Checks: `--require-gpus`, `--require-cuda`, `--require-free`,
   `--require-writable`, `--path`, as `rotari probe` takes them. Executor
   options (account, QoS, `--gres`) pass through as for `add`.
2. **Schedule in `rotari web`**: an option enables the scheduler; the Web UI
   lists the probe schedules, shows each one's last round, and turns each on
   or off.
3. **Reading the results**: nothing new beyond marking which runs are probe
   rounds, so `host-report` can say a fact came from a scheduled probe.

## Non-goals

- A new daemon, or a scheduler outside `rotari web`.
- Probing on the local or SSH executors in the first version.
- Taking whole nodes: the default request stays small (decision E).
- Changing `rotari probe` itself.

## Open decisions

- **A. Name** of the one-shot command: `probe-nodes`, `probe-hosts`, or a
  `rotari probe --submit` mode.
- **B. Where rounds are recorded**: a project of its own per state directory
  (such as `node-probes`), visible like any project, or a hidden one.
- **C. Target resolution**: a partition becomes its nodes through
  `sinfo -N -h -p PART -o %N` at submit time; nodes that are down or
  drained are skipped and listed as skipped, not probed. PBS: `pbsnodes` for
  a queue's hosts, or named hosts only in the first version.
- **D. One job per host**: each gets `--nodelist=HOST` (Slurm) or
  `select=1:host=HOST` (PBS); an array cannot pin each task to a node.
  Concurrency through the existing `slurm_concurrency` / `batch_concurrency`.
- **E. What a probe job requests**: by default one CPU, little memory, a
  short `--time`, and `--gres=gpu:1` only when a GPU check is asked for. A
  probe then sees only its own allocation, so it checks that the driver,
  CUDA, and a device work, not every GPU of the node; checking all of them
  needs the whole node, which is an explicit option or a non-goal.
- **F. Pending probes**: a busy node may not start a probe for hours. A
  probe still pending after a limit is cancelled and recorded as "not
  probed: pending", so a round never leaves stale work in the queue.
- **G. Schedule state**: where schedules and their on/off live (the state
  directory, so every `rotari web` reading it sees the same), how a
  `rotari web` restart resumes them, and how two `rotari web` servers on one
  state directory avoid both submitting (a lease, as the run coordinator
  uses).
- **H. The `rotari web` option and access**: a flag such as
  `--allow-node-probes` (off by default, since it submits jobs as the user)
  that enables the scheduler, and that switching schedules needs job
  control and its token, as other actions that start work do.

## Phases (tentative)

1. The one-shot command with Slurm targets, its contract and conformance
   tests with fake `sinfo` / `sbatch` / `sacct`.
2. PBS targets.
3. The scheduler in `rotari web` and its Web UI page with on/off.
4. `host-report` marks facts that came from scheduled probes.

## Tests and validation for completion

Decided per phase; at least conformance through the binary with fake
scheduler commands, and a real Slurm check on a GPU partition before the
scheduler is enabled by default anywhere.
