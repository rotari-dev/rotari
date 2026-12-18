# Work log: Slurm out-of-memory evidence

## 2026-12-18 17:14 +09:00 — `70b7c0b3` Improve queue editing, lineage, MCP and Slurm diagnostics

- **Change:** Added bounded completion-time `sacct` memory evidence, exact
  allocation/step parsing, structured OOM diagnosis, and CLI, lineage, JSON,
  Web, MCP, and retry-filter coverage.
- **Reason:** Some Slurm OOM failures have no diagnostic output; the useful
  state and memory figures are available only in scheduler accounting.
- **Plan impact:** Confirmed OOM from accounting state, not exit 137 or RSS
  alone; compare peak and requested memory only for supported per-node values.
  Preserve the scheduler's recorded outcome.
- **Validation:** `scripts/check.sh`, `go test ./conformance`, focused
  executor and diagnosis tests, changed-file pre-commit hooks, and Python
  object API tests passed.
- **Remaining:** None.
