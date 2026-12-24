# Work log: `rotari probe-hosts` on every executor

## 2026-12-24 — Phase 1: `add --pending-limit`

See the [pending limit work log](../2026-12-24-pending-limit/work-log.md).

## 2026-12-24 — Phase 2: the executor table, ssh, and local

- **Change:** `probehosts.Request.Executor` and a per-executor `target`
  table (`internal/probehosts/executors.go`): the group flag, whether it
  takes `--hosts`, whether the scheduler lists states, whether the pending
  limit applies and GPUs are allocated, owned options, the small request,
  pinning, and the GPU request. Slurm's behavior is unchanged; ssh pins
  with the host as the first executor option and checks no states; local
  probes `os.Hostname()`. ssh and local jobs get `add --timeout 5m` (the
  plan's `timeout`) and no pending limit. `NodeLister` takes the executor
  (`executor.ListNodes`). `probe-hosts --executor` (default the configured
  executor, else local, decision E4); CLI-63 with
  `TestProbeHostsRunsLocallyAndOverSSH`, `docs/RUNNING.md`, and
  `changes/unreleased/probe-hosts-ssh-local.md`.
- **Reason:** phase 2 of the [plan](plan.md).
- **Plan impact:** an executor option must be one word, so a value can
  never be read as the ssh target. The ssh test uses `.invalid` hosts:
  the ssh executor runs ssh by its absolute path, so a fake on PATH is
  not used.

## 2026-12-24 — Phase 3: PBS, LSF, and Grid Engine

- **Change:** `executor.ListNodes` (`internal/executor/scheduler_nodes.go`)
  lists PBS (`pbsnodes -a`, queue by `queue` or
  `resources_available.Qlist`), LSF (`bhosts -w`, a queue's `HOSTS:` from
  `bqueues -l` with groups through `bmgroup -w -r`, `all`, and `~`
  exclusions), and Grid Engine (`qstat -f [-q Q]` instances) with unit
  tests of each parser. probehosts targets for pbs, lsf, and sge pin each
  job, set a 5-minute limit, ask PBS and LSF for GPUs, refuse options and
  resources that set these (`ownedText` for `select=`, `walltime=`,
  `hostname=`, `h_rt=`), and add each job with `add --pending-limit`.
  `probe-hosts --queue`; CLI-63, `TestProbeHostsOnPBSLSFAndSGE` (fake node
  listings per scheduler, and a PBS round whose queued probe rotari
  cancels), `docs/RUNNING.md`, `changes/unreleased/probe-hosts-schedulers.md`.
- **Reason:** phase 3 of the [plan](plan.md).
- **Plan impact:** an executor option may again hold several words (Grid
  Engine's `-l gpu=1` needs two); each option must begin with an option
  name, and every word is checked against the owned options and
  resources. SGE named hosts use `-l hostname=HOST` from a `qstat -f`
  listing of every queue.

## 2026-12-24 — Phase 4: schedules and the Web form for every executor

- **Change:** a schedule's `executor` takes every probe-hosts executor and
  its `queue`; `slurm` stays the default (E4). ssh and local schedules
  have no pending limit (an explicit one is refused) and write none back.
  The template's key comments name the executors. The Web form offers all
  six executors and shows only the rows the chosen one takes
  (`data-executors`), leaving hidden fields out of the saved schedule; the
  table names a queue's or this host's target. WEB-96, `docs/RUNNING.md`,
  `docs/WEB.md`, `changes/unreleased/probe-hosts-schedule-executors.md`;
  `TestSchedulesTakeEveryExecutor`, `TestScheduledProbesSection`.
- **Reason:** phase 4 of the [plan](plan.md).
- **Plan impact:** none; the plan is complete.
- **Remaining:** E5's run in the PBS container of
  `scripts/scheduler-integration.sh` was not done; PBS, LSF, and Grid
  Engine are covered by fakes only.
