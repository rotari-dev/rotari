# Work log: Saved runs and the next queue

## 2026-12-18 15:17 — `5e951f99` Make the source of a rerun visible

- **Change:** `projectrun` counts the jobs in the queue a same-project
  saved snapshot bypasses, without expanding its dependency graph. The
  supervisor sends that count and the resolved source to the CLI at
  acceptance. Previews, foreground and async receipts and both MCP profiles
  expose the same information. `change -r` confirms the edit target once.
  Updated RUN-13, CLI-7, recovery, MCP and Python guidance and release notes.
- **Reason:** An explicit run ID after a queue repair selects the original
  definitions. It is also legitimate to keep an unrelated next batch ready.
- **Plan impact:** Both notices are informational. No comparison of job
  definitions, new confirmation prompt or change to selection or persistence.
- **Validation:** The CLI and agent MCP regression cases failed before the
  change and passed afterwards. The CLI-profile listener test, affected Go
  packages, contract inventory, pre-commit and `scripts/check.sh` (including
  race tests) passed. After rebasing onto a concurrent MCP change, repeated
  MCP and CLI tests with and without `-race` and ran `go vet ./internal/mcp`.
  Isolated Python trials checked new and source IDs, synchronous and async
  receipts, `ROTARI_RUN_ID`, smoke and cross-project starts, and that only
  a plain retry consumed the edited queue.
- **Remaining:** None.
