# Plan: Scheduled node probes from `rotari web`

Created: 2026-12-23 (before implementation)
Status: active. Accepted 2026-12-23 with decisions A–I below; phase 1 implemented
2026-12-24 (see As built); phases 2–4 not started.
Remaining: phases 2–4.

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
- **H. Off by default** (replaced 2026-12-26, see "Permission merged into
  `--allow-exec`"): `rotari web --allow-probe-hosts` enables the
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
2. PBS targets (hosts and queues). Replaced on 2026-12-24 by the
   [probe-hosts executors plan](../2026-12-24-probe-hosts-executors/plan.md),
   which covers PBS, LSF, SGE, ssh, and local.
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

## As built: phase 3 (2026-12-24)

Done before phase 2 (PBS), as proposed: the scheduler and its page do not
depend on the executor, and `Schedule.Validate` refuses `executor = "pbs"`
as not supported yet.

- **The file** is `probe-hosts.toml` in the state directory, one
  `[[schedule]]` per schedule (CLI-64, WEB-96). rotari reads it only when it
  is a regular file, not a link, owned by the server's user and writable by
  no one else, at most 1 MiB. The full `internal/trustedfile` check (every
  parent directory too) is not used: on this machine `/data/store5` is
  group-writable and `/data/store5/2026` world-writable without the sticky
  bit, so it would refuse every state directory here. An unknown key, an
  invalid value, or a repeated name leaves the whole file unread rather
  than running part of it.
- **Names** are up to 64 letters, digits, `.`, `_`, `-`, starting with a
  letter or digit: they go into the run's note and the `schedule=NAME` tag.
- **Interval** is at least 10 minutes and at least the pending limit plus
  the 5-minute time limit, so a round can end before the next falls due.
  Durations take Go's form or `Nd`.
- **The scheduler** is one goroutine per server (`probehosts.Scheduler`),
  passing at startup and every minute over the state directories the
  server lists. Its records are `projects/probe-hosts/schedules.json`. A
  pass decides under the project's submit lock without waiting
  (`holdSubmitLock(paths, 0)`): when it is held, by another server or a
  round started by hand, the pass leaves the decision to the next one, and
  it re-reads the records under the lock, so two servers never submit the
  same round. `rotari probe-hosts` now waits up to a minute for the same
  lock.
- **Skipping:** a round falling due while the schedule's previous run is
  running or interrupted is skipped, recorded with the reason, and counts
  as the last round, so the next is an interval later rather than every
  minute. An interrupted run blocks until it is continued or unlocked,
  since its queue would otherwise refuse the next round anyway.
- **Errors:** a round that could not be submitted (such as `sinfo`
  failing) is recorded with its error and retried 10 minutes later, not
  every minute. The server also prints a line per round started or failed.
- **Saving from the page** sends the whole list with the revision (content
  hash) it read. The server refuses a changed file (409) and, when the file
  holds comments of its own, answers 409 with
  `X-Rotari-Probe-Hosts: own-comments` until the page sends
  `drop_comments` after the user agreed. It saves in the template's layout
  with defaults left out, mode 0600, and creates the state directory when
  nothing has written to it yet (found by the conformance test). A save
  triggers a pass at once when the scheduler runs.
- **Off by default** (replaced 2026-12-26, see below): `--allow-probe-hosts` is in `webTrustedOptions`, read
  only from the command line, the environment, the global config, or
  `--config`; `--detach` compares it with a running server; `--static-dir`
  refuses it. Without it the page still lists and saves schedules and says
  none runs.
- **Interfaces:** CLI (`config --probe-hosts`, `web --allow-probe-hosts`)
  and Web. MCP and the Python client get nothing yet; whether agents
  should start or edit schedules is still open.
- **Resolved (2026-12-24):** the probes record the nodes' full host names
  while schedules and Slurm use short ones (phase 1 note). The user chose
  to name a Slurm job's host by its Slurm node name wherever jobs are
  counted per host (contract CLI-65): `host-report` and Failures by node
  now use `SLURMD_NODENAME`, show the differing hostname beside it, and
  `--filter-host` matches either, so probe rows and failure rows land on
  the same `ks000`.

## Scheduling other jobs: deferred (2026-12-24)

The scheduler's timing, skipping, retry, and locking do not depend on probes,
so it could start any job definition. The user has no other use for it now,
and chose to release probe-hosts as it is while leaving room for that.
Nothing is renamed: a general scheduler can be added beside it.

The [scheduled runs plan](../2026-12-26-scheduled-runs/plan.md), on hold,
now holds the design; where it differs from the list below, it is the newer.

If a concrete use appears:

- Give it its own configuration file. `--allow-exec` covers it, as it does
  the scheduled probes (2026-12-26; this said it needed its own option).
- Take the shared parts out of `internal/probehosts` then, not before.
- Settle what probes avoid: the environment and working directory (a
  scheduled run would otherwise inherit `rotari web`'s), a project of its
  own (`import` replaces a project's queue), who may write the job
  definition, how many past runs to keep, and whether a one-shot command
  submits due rounds without `rotari web`.
- Comparing a round with the previous one, and notifying only on a change,
  is what would add most over cron. Event triggers, chains of runs, and
  backfill stay out of scope.

## Permission merged into `--allow-exec` (2026-12-26)

The user found `--allow-probe-hosts` unnecessary, and it is removed before
any release had it. `--allow-exec`, on by default, lets the server run
registered commands as the user, which is more than submitting `rotari
probe` with fixed checks. A schedule's `enabled` and the file itself, which
must be the user's own, still decide what runs.

With the scheduler on in every `rotari web`, a server on a host without the
scheduler's commands is likely to look at a due round first. It records no
failure, which would hold the round back for 10 minutes for every server;
it leaves the round due and reports the reason as its own problem.

## Tests and validation for completion

Decided per phase; at least conformance through the binary with fake
scheduler commands, and a real Slurm check on a GPU partition before the
scheduler is enabled by default anywhere.
