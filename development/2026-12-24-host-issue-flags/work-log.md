# Work log: host flags that follow the evidence

## 2026-12-24 20:26 +09:00 — Phase 1 (634de316)

- **Change:** `NodeFailures` no longer counts a quick failure whose cause and
  exit code also failed a job on a working host, one with a success or a run
  past 60 seconds. A Slurm startup failure without logs always counts. CLI-48,
  `TestFailuresByNodeLeaveOutTheJobsOwnFailures`, `docs/INSPECT.md`, and
  `changes/unreleased/node-suggestion-own-failures.md`.
- **Reason:** phase 1 of the [plan](plan.md).
- **Plan impact:** the first rule compared with any other host. The user
  pointed out that several bad nodes can share a cause, so it compares only
  with working hosts.
- **Validation:** a 90-day report of real use went from 12 flags to 3
  (`ks201`, `kg2301`, `ks610`). The full suite, plain and `-race`, passed on
  bc44202b.
- **Remaining:** decisions B–D; phases 2 and 3.
