# Work log: Safe per-job environment edits

## 2026-12-18 17:14 +09:00 — `70b7c0b3` Improve queue editing, lineage, MCP and Slurm diagnostics

- **Change:** Added `change --set-env` with shared queue validation and
  Web/Python support; kept replacement warnings and updated CLI references,
  flag inventory, and conformance coverage.
- **Reason:** Callers adding one environment value should not have to replace
  the whole stored environment and risk dropping unrelated keys.
- **Plan impact:** Kept `--env` replacement compatible; added an explicit
  merge path that preserves untouched values, arrays, and matrix axes.
- **Validation:** `scripts/check.sh`, `go test ./conformance`, changed-file
  pre-commit hooks, and the Python object API tests passed.
- **Remaining:** None.
