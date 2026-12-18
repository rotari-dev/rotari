# Work log: Editing single executor options

## 2026-12-19 05:22 +09:00 — `531d0e26` Add change --set-executor-option and MCP/Web single-option edits

- **Change:** Added `change --set-executor-option=--NAME=VALUE` (CLI-49),
  which replaces one long option in each selected job's own executor options
  and appends it when absent; added `set_executor_options` and `timeout` to
  the MCP `change` tool (MCP-11) and `set_executor_options` to the Web API
  `/api/change` (WEB-91). Clarified the help of `resubmit --executor-option`
  (sbatch uses the last value) and of `run --total-concurrency` /
  `--tag-concurrency` (cross-run limits live in `[concurrency.*]`), documented
  the change-then-retry flow for completed runs, and fixed the faulty-node
  example in `docs/RECOVERING.md`.
- **Reason:** Raising `--mem` required rewriting the whole option list, and
  MCP callers could not change options or timeouts at all.
- **Plan impact:** Requests 1, 2, and 5 implemented; request 3 (per-job
  override on retry) declined in favour of `change` then `retry`; request 4
  already provided by `[concurrency.project|basedir|global]`, so only help
  pointers were added.
- **Validation:** `go test` for `internal/queueops`, `internal/executor`,
  `internal/mcp`, `cmd/rotari`, and `scripts`; `go test ./conformance/...`;
  changed-file pre-commit hooks; `scripts/check.sh` (including
  `go test -race`) passed.
- **Remaining:** None.
