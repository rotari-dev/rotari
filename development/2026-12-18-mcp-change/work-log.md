# Work log: Repair queued jobs through MCP

## 2026-12-18 17:14 +09:00 — `70b7c0b3` Improve queue editing, lineage, MCP and Slurm diagnostics

- **Change:** Added a typed CLI-profile `change` tool with preview and
  revision-guarded apply, key-only environment summaries, restore warnings,
  listener tests, and updated MCP guide and contracts.
- **Reason:** Agents should be able to repair a queued job without leaving
  the MCP workflow or re-adding the job.
- **Plan impact:** Scoped the tool to one job and supported `set_env` and
  `clear_require_written`; retained explicit restore and stale-revision
  safeguards.
- **Validation:** `scripts/check.sh`, `go test ./conformance`, changed-file
  pre-commit hooks, MCP unit tests, and listener conformance passed.
- **Remaining:** None.
