# Work log: Lineage summaries before notes

## 2026-12-18 17:14 +09:00 — `70b7c0b3` Improve queue editing, lineage, MCP and Slurm diagnostics

- **Change:** Moved run notes after the summary, diagnoses, failure groups,
  node counts, and origins; moved comparison notes after the job and definition
  sections. Added renderer and conformance regressions.
- **Reason:** Long notes must not push the useful lineage summary out of the
  visible beginning of the output.
- **Plan impact:** Preserved the complete notes and left JSON and stored
  results unchanged.
- **Validation:** `scripts/check.sh`, `go test ./conformance`, changed-file
  pre-commit hooks, and focused lineage tests passed.
- **Remaining:** None.
