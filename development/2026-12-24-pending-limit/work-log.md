# Work log: `rotari add --pending-limit`

## 2026-12-24 — Add `--pending-limit`

- **Change:** `add --pending-limit DURATION` (1m to 720h), `change
  --pending-limit` / `--clear-pending-limit`, `show` of a job, job files
  (`pending_limit`), and the MCP `add` / `change` tools. The slurm, pbs,
  lsf, and sge executors record the limit beside `submitted_at` in
  `job.json`; `waitForSchedulerResult` cancels a job still queued past it
  (`scancel`, `qdel`, `bkill`) and the job fails with "the scheduler did
  not start the job within its pending limit of D; rotari cancelled it",
  on no host. Contract RUN-55, `conformance/02-lifecycle/pending_limit_test.go`,
  docs (RUNNING, EXECUTORS, WORKFLOW_MANIFESTS), regenerated references,
  and `changes/unreleased/pending-limit.md`.
- **Reason:** phase 1 of the [probe-hosts executors plan](../2026-12-24-probe-hosts-executors/plan.md);
  the user chose on 2026-12-24 a public `add` option enforced by rotari's
  cancel for PBS, LSF, and SGE.
- **Plan impact:** queue validation, not `run`, refuses a limit unless the
  job has its own scheduler executor; see As built in the [plan](plan.md).
  The flag-pair fixture adds `--executor slurm` to pending-limit pairs.
