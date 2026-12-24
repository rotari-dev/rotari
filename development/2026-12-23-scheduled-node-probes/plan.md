# Plan: Scheduled node probes from `rotari web`

Created: 2026-12-23 (before implementation)
Status: Accepted 2026-12-23 with decisions A–I below; phase 1 implemented
2026-12-24 (see As built); phases 2–4 not started.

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
- The schedules' configuration (targets, checks, interval, on/off) is one
  config file that the Web UI can create and edit, and that the CLI can
  generate the same way, as `rotari config --notifications` and
  `--launchers` generate theirs.

## Scope

1. **One-shot command** `rotari probe-hosts` (decision A):
   resolves the targets, submits one probe job per host, and returns the run
   ID. Checks: `--require-gpus`, `--require-cuda`, `--require-free`,
   `--require-writable`, `--path`, as `rotari probe` takes them. Executor
   options (account, QoS, `--gres`) pass through as for `add`.
2. **Schedule in `rotari web`**: an option enables the scheduler; the Web UI
   lists the probe schedules, shows each one's last round, and turns each on
   or off.
3. **Configuration**: the schedules live in one TOML file (`probe-hosts.toml`, decision I). `rotari config --probe-hosts` writes a
   commented template, and the Web UI creates, edits, and validates the same
   file, so either path gives the same result; the scheduler reads only that
   file.
4. **Reading the results**: nothing new beyond marking which runs are probe
   rounds, so `host-report` can say a fact came from a scheduled probe.

## Non-goals

- A new daemon, or a scheduler outside `rotari web`.
- Probing on the local or SSH executors in the first version.
- Taking whole nodes: the default request stays small (decision E).
- Changing `rotari probe` itself.

## Decisions

Taken with the user on 2026-12-23 (A, B, C, E, F, H, I, and the CLI
toggle); D and G are the only workable choice and were not asked; the
comment handling in I was Claude's proposal, which the user accepted the
same day.

- **A. Name: `rotari probe-hosts`** (the user's choice over `probe-nodes`
  and a `rotari probe --submit` mode), matching `host-report` and
  `--filter-host`. The config file and flags below follow it.
- **B. Records: a visible project of its own** in each state directory,
  `probe-hosts`, whose rounds are ordinary runs that `show`, `jobs`, the
  Web UI, and `host-report` read with no special case.
- **C. Targets, from the first version:** Slurm takes `--hosts` or
  `--partition` (a partition becomes its nodes through
  `sinfo -N -h -p PART -o %N` at submit time); PBS takes `--hosts` or
  `--queue` (the queue's hosts from `pbsnodes`). Nodes the scheduler
  reports down, drained, or offline are skipped and listed as skipped, not
  probed. PBS's queue listing has no real cluster to check against here;
  it is tested with fake commands and its limits documented.
- **D. One job per host**, pinned with `--nodelist=HOST` (Slurm) or
  `select=1:host=HOST` (PBS); an array cannot pin each task to a node.
- **D2. Not all at once** (the user, 2026-12-23: many hosts submitted
  together get in the way). A round never has more than a few probe jobs
  submitted at a time: default 2, changeable with
  `probe-hosts --probe-concurrency N` (renamed in phase 1; see As built) (also from the environment or config, as any
  CLI option) and per schedule as `concurrency` in `probe-hosts.toml`. It
  is the existing concurrency limit, set at the project level of the
  `probe-hosts` project (the shared limits of RUN-38), so rounds of
  different schedules, and a one-shot round started while a scheduled one
  runs, share the same budget instead of adding up. Jobs past the limit
  wait in rotari, not in the scheduler's queue, so the pending limit (F)
  counts only from submission. Rounds of different schedules that fall due
  together start one after the other.
- **E. Minimal requests:** one CPU, little memory, a short time limit, and
  one GPU only when a GPU check is asked for. A probe then checks that the
  driver, CUDA, and a device work, not every GPU of the node; a user who
  wants more adds executor options.
- **F. Pending limit:** a probe not started after a limit (default 10
  minutes, the user's choice over 30). The user asked that the default be
  changeable: `probe-hosts --pending-limit DURATION`, which like other CLI
  options can also come from the environment or config (CLI-3), and a
  schedule's `pending_limit` in `probe-hosts.toml`, editable in the Web UI.
  A probe not started within it is removed, so a round never leaves work
  in the queue.
- **Interval** (the user, 2026-12-23): a schedule's `interval` defaults
  to 6 hours and is changeable per schedule in `probe-hosts.toml` and the
  Web UI. It counts from the start of the schedule's last round, kept in the
  state directory, so a `rotari web` restart does not start a round early.
  When a round falls due while the previous round of that schedule is still
  running, it is skipped and the Web UI says so; an interval shorter than
  the pending limit (F) is refused when the file is validated.
- **G. One submitter per state directory:** `rotari web` servers reading
  the same state directory take a lease before a round, as the run
  coordinator does, so two servers never both submit it. The time of each
  schedule's last round lives in the state directory.
- **H. Off by default:** `rotari web --allow-probe-hosts` enables the
  scheduler; without it no schedule runs, whatever its `enabled` says, and
  the Web UI says so. Creating, editing, and switching schedules from the
  Web UI needs job control and its token, as other actions that start work.
- **I. Config file in the state directory:** `probe-hosts.toml` in each
  state directory, beside the `probe-hosts` project it records into. One
  `[[schedule]]` table per schedule: `name`, `executor`, `hosts` or
  `partition` / `queue`, `executor_options`, the checks (`require_gpus`,
  `require_cuda`, `require_free`, `require_writable`, `paths`), `interval`,
  `pending_limit`, and `enabled`. `rotari config --probe-hosts` writes a
  commented template there; the Web UI creates, validates, and edits the
  same file, so either path gives the same result. The scheduler reads only
  that file, again before every round. Comments: the Web UI
  saves the file in the template's layout and refuses to save over a file
  changed on disk since it was read; when the file holds comments of its
  own, it says they will be dropped and saves only after confirmation.
- **No CLI toggle** (the user's choice): the CLI generates the template and
  the one-shot command; schedules are switched in the Web UI or by editing
  `enabled` in the file.

## Phases (tentative)

1. The one-shot command with Slurm targets, its contract and conformance
   tests with fake `sinfo` / `sbatch` / `sacct`.
2. PBS targets (hosts and queues).
3. The config file and `rotari config --probe-hosts`; the scheduler in
   `rotari web`; its Web UI page to create, edit, and turn schedules on or
   off.
4. `host-report` marks facts that came from scheduled probes.

## As built: phase 1 (2026-12-24)

- **`--probe-concurrency`, not `--concurrency`.** A configurable CLI option
  named `concurrency` is read from config under the same key as the
  existing `[concurrency]` table, so the `config.toml` that probe-hosts
  writes made the next round fail ("invalid concurrency … want a whole
  number"). The option and its environment/config key are therefore
  `probe-concurrency`; the schedule field in `probe-hosts.toml` (phase 3)
  can still be `concurrency`, since that file is not CLI config.
- **Pending limit through Slurm.** Each job gets `--time=5` and
  `--deadline=now+(pending limit + time limit)`; Slurm removes a job not
  started in time, and its attempt ends failed in state `DEADLINE` with no
  node, so `host-report` counts it against no host. `now` is taken at
  `sbatch`, which rotari calls only when a concurrency slot is free, so the
  limit counts from submission as D2 requires. The executor itself passes
  no `--time` (rotari enforces job timeouts in its wrapper), so probe-hosts
  sets both and refuses them, and the other options it owns, in
  `--executor-option`.
- **Submission** runs `rotari add` per host and one `rotari run --async`
  as subprocesses of the same binary, under the lease
  `projects/probe-hosts/probe-hosts.lock`, so add's and run's own checks
  apply unchanged. It refuses a `probe-hosts` queue that already holds
  jobs (an interrupted or concurrent round) and says how to clear it.
  Each round executes every job; nothing is carried from an earlier round.
- **The shared limit** is `[concurrency.project] total = N` in
  `projects/probe-hosts/config.toml`, written before any job is added.
  probe-hosts writes only a file that starts with its own header line and
  refuses a `config.toml` without it, or a YAML/JSON project config, rather
  than overwrite what a person wrote.
- **Node listing** uses `sinfo --Node`; a named host that `sinfo` does not
  list is skipped as `unknown`. Usable states are idle, mixed, allocated,
  completing, and planned without a state suffix (`*`, `~`, `#`, …).
- **Interfaces:** CLI only (CLI-63). MCP and the Python client are not in
  phase 1; whether agents should start probe rounds is left to decide with
  phase 3, when the scheduler exists.
- **Checked on real Slurm 19.05 (2026-12-24),** with the user's approval,
  on partition `test` (ks000, ks001), the binary and a separate state
  directory on NFS: both probes succeeded, Slurm recorded the 5-minute
  limit and a deadline 15 minutes after submission, `host-report` showed
  each node's memory and `/tmp` from the probes, and with
  `--probe-concurrency 1` the second job was submitted only after the
  first ended. Not seen on the real cluster: a probe removed by its
  deadline. The probes record the nodes' full host names
  (`ks000.cslab.kecl.ntt.co.jp`), while Slurm and `--hosts` use `ks000`.

## Tests and validation for completion

Decided per phase; at least conformance through the binary with fake
scheduler commands, and a real Slurm check on a GPU partition before the
scheduler is enabled by default anywhere.
