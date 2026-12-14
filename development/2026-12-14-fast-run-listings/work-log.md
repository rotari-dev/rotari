# Work log: Fast Run Listings Without Execution Probes

The plan is [plan.md](plan.md).

## 2026-12-14 19:44:11 +09:00 - `c2bcd8f0`

- **Change:** Split recorded interruption notices from execution assessments
  in `runview`. Aggregate CLI/Web lists and passive notification recording
  use the notice path. Unassessed counts are omitted, while detailed
  `show`, `info`, Web run details, and recovery retain fresh assessments.
  Added CLI-40 coverage and updated DUR-13, NOT-4, and user documentation.
- **Reason:** The old listing and notification paths queried schedulers for
  every interrupted run, delaying even simple listings.
- **Plan impact:** Completed the shared implementation and regression work.
  Replaced the proposed repeat of live-state timing with isolated
  zero-probe verification: passive live readers can invoke saved hooks and
  are not strictly read-only. No installed binary or running experiment was
  changed.
- **Validation:** The original fake-scheduler regression failed after
  recording two probes. The fixed regression passes with zero probes from
  CLI listings, passive notification observation, and Web project/activity
  requests. A 30-day-old interrupted run remains in both Web responses;
  JSON omits unassessed counts, and detailed `info` still records probes.
  Interruption explanation, once-only delivery, and recovery tests passed.
  Affected package tests, contract/doclink checks, and changed-file
  pre-commit passed. `GOMAXPROCS=4 scripts/check.sh` exited zero with
  `==> all checks passed`, including vet, Web typecheck, all Go tests, and
  all race tests.
- **Remaining:** No implementation work. The user's requested push and CI
  monitoring follow this completion record.
