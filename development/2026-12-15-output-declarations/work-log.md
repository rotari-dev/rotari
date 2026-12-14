# Work log: Per-Job Output Declarations

The plan is [plan.md](plan.md).

## Required output enforcement and collision warnings

Commit: `96b3431d` (2026-12-15 02:12:15 +09:00).

**Change:**

- Added per-job `--expect-written` warnings and `--require-written` failures,
  including declaration-based watched directories and per-attempt
  `output_check.json` records.
- Routed required-output failures through retries, dependencies, shared status
  resolution, CLI/Web/MCP displays, smoke verdicts, and notifications.
- Added non-blocking collision warnings for queue edits, imports, checks, run
  previews/starts, and MCP.
- Updated contracts, user guides, Python/CLI generated references, schema
  goldens, and CLI flag-pair coverage.

**Reason:** E-189 succeeded without producing declared outputs, while E-115/116
overwrote outputs from E-72/73. The user approved per-job required-output
enforcement and preflight collision warnings; a resident coordinator remained
out of scope.

**Plan impact:** D1–D9 implemented. RUN-33, RUN-34, and CLI-41 are covered in
the contract status table and conformance tests.

**Validation:**

- `go test ./conformance/...` passed.
- `scripts/check.sh` passed `go vet`, Web UI typecheck, all Go tests, and all
  Go race tests (`==> all checks passed`).
- `uv --system-certs tool run pre-commit run --files $(jj diff --name-only)`
  passed all applicable hooks.
- Python validation passed: Ruff check/format, 71 tests passed and 3 skipped,
  generated documentation/README checks, the MkDocs build and output test.
- CLI schema golden output and its test passed.

**Remaining:** push the implementation and monitor CI as requested.
