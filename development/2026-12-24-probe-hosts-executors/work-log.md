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
