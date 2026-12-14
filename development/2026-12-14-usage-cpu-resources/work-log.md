# Work log: CPU and Resource Metrics in Usage

The plan is [plan.md](plan.md). Entries are added after each commit exists.

## 2026-12-14 18:17 +09:00 — `44246650` Add CPU resource metrics to usage

- **Change:** Added allocated CPU counts and CPU core-hours to attempt
  recording, CLI and API reporting, and the Web Usage chart. Added scheduler
  detection and `--assume-cpus` fallback handling, job-definition and workflow
  manifest support, contract/conformance coverage, generated references, and
  user documentation.
- **Reason:** The Usage report should cover CPU-heavy work as well as GPU
  workloads, while distinguishing allocated CPU capacity from process
  utilization and retaining unknown allocations as unknown.
- **Plan impact:** Completed the implementation and validation milestones.
  CLI flag-pair inventory and effect-witness coverage were updated for the new
  options.
- **Validation:** The focused CLI pair inventory, sample, and edit-observability
  tests passed. `scripts/check.sh` passed, including `go vet`, TypeScript
  typecheck, all Go tests, and race tests. Changed-file pre-commit checks
  passed. Python client tests (57 passed, 1 skipped), generated-reference
  checks, and strict MkDocs build also passed.
- **Remaining:** None.
