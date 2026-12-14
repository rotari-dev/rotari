# GPU time by tag work log

## Historical duration estimates

**Commit:** `a4adbcca` — 2026-12-14 12:12:09 +0900

- **Change:** Added a shared successful-history duration estimator for run
  previews and `usage --by script --estimate`. CLI text/JSON and MCP previews
  report per-job estimates and an informational concurrency-based total.
  Added RUN-26 and CLI-39 conformance coverage, CLI metadata, generated
  references, and user documentation.
- **Reason:** Complete stage 4 of the GPU-time plan with historical estimates
  that help compare experiments without affecting scheduling or run outcomes.
- **Plan impact:** Stage 4 is complete. Matching prefers an identical
  fingerprint, then compatible shared environment/matrix values for the same
  script, then the same script. Estimate history is independent of `--since`.
- **Validation:** `go test ./conformance/...` passed with `NODE_PATH` set to the
  shared checkout's `node_modules`. `scripts/check.sh` passed, including
  `go vet`, Web typecheck, `go test ./...`, and `go test -race ./...`. Python
  tests passed (69 passed, 3 skipped); Ruff 0.17.1, generated CLI/reference,
  Python API, README sync, MkDocs helper tests, and `mkdocs build --strict`
  passed. The generated Python CLI matched the schema. `pre-commit` was
  unavailable; `gofmt -l` reported no files.
- **Remaining:** None.
