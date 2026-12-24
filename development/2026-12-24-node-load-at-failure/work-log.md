# Work log: a node's load and free memory beside a failure

## 2026-12-24 — Phases 1–3

- **Change:** the job wrapper records its node's load averages, online CPUs,
  and available and total memory at the start and end of each attempt
  (`node_at_start`, `node_at_finish`). `show -j` prints them for a failed
  attempt, the Web run page under its hosts; `show --json` and `/api/run` give
  them for each. `lineage` gives a suggested host's `highest_load`, and
  `rotari probe` reports `node`. RES-42, CLI-48, `docs/INSPECT.md`,
  `docs/WEB.md`, and `changes/unreleased/node-load-at-failure.md`.
- **Reason:** all phases of the [plan](plan.md). The user was away and asked
  to go as far as possible, so decisions A–C follow the proposals.
- **Plan impact:** the online CPUs come from `/proc/stat`, so one `awk` reads
  everything. The one-minute average picks a host's highest load.
- **Validation:** `TestWrapperRecordsItsNodesLoad` covers success, failure,
  timeout, cancellation, a failed check, and missing or malformed files.
  Over 200 local wrapper runs each, the median went from 9.2 to 14.1 ms.
- **Remaining:** the user's word on decisions A–C, and one real Slurm job that
  fails on purpose, with the user's approval.

## 2026-12-24 — Checked on Slurm, in `main`

- **Change:** none to the code; the user confirmed decisions A–C and e5e5698f
  went into `main`.
- **Validation:** a one-GPU Slurm job that exits 3 ran on `ks000`. Its
  `status.json` has both values, and `show -j` and the Web run page showed the
  load (2.9, 56 CPUs) and the available memory (291.0 of 377.7 GiB). A
  `rotari probe` job there reported `node` too.
- **Remaining:** nothing.
