# GPU time by tag work log

## Historical duration estimates

**Commit:** `a4adbcca` — 2026-12-14 12:12:09 +0900

- **Change:** Added a shared successful-history duration estimator for run
  previews and `usage --by script --estimate`. CLI text/JSON and MCP previews
  report per-job estimates and an informational concurrency-based total.
  Added RUN-31 and CLI-39 conformance coverage, CLI metadata, generated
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

## Local `main` integration

**Commit:** `a13dda8f` — 2026-12-14 15:00:02 +0900

- **Change:** Integrated the GPU time and duration estimate work with the
  newer scheduler-warning and smoke-run work on `main`. Kept the estimate
  contract as RUN-31, reconciled CLI flag-pair inventory fingerprints, and
  added estimate parity assertions for CLI and MCP smoke previews.
- **Reason:** Bring the completed plan onto the local `main` bookmark without
  losing the work that had advanced there independently.
- **Plan impact:** Stage 4 is complete and integrated into local `main`. No
  push was requested.
- **Validation:** Focused flag-pair and historical-estimate conformance tests
  passed; `go test -timeout 15m ./conformance` passed; `scripts/check.sh`
  passed with Web typecheck, all Go tests, and race tests. Generated CLI,
  Python API, README, and MkDocs helper checks passed. `gofmt` and trailing
  whitespace checks passed. `pre-commit` was unavailable, and
  `mkdocs build --strict` could not run because MkDocs was not installed and
  this environment has no `pip`/`ensurepip`.
- **Remaining:** None.
