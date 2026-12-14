# Work log

## 2026-12-15 06:10:29 — ca8dd900

### Change

Added shared per-attempt resource measurements, `run-id`/`job-id` usage
grouping, and run filtering to the CLI and Web API. The Web run page now
exposes selectable CPU/GPU usage columns, retry totals, carried usage, and a
run-level Usage link. The Usage page has Project and Run pickers, and
`show --json` includes the shared measurements. Updated contracts,
conformance coverage, generated references, and user documentation.

### Reason

Completes the approved plan for per-job Usage on the run page, run/job Usage
identifiers, and less manual filtering on the Usage page.

### Plan impact

Completed the implementation phases and the confirmed D1, D5, D9, and D11
decisions. `run-id` filters refuse empty and unknown IDs; no remaining
decisions or follow-up work were opened.

### Validation

- `go test ./internal/usage ./internal/web ./internal/webui ./cmd/rotari`
  passed.
- `go test ./conformance/...` passed; the later `scripts/check.sh` also passed
  the full Go suite and race suite, along with `go vet` and Web UI typecheck.
- Pre-commit passed on changed files.
- Generated CLI/Python API docs and README sync checks passed. The MkDocs
  output test and strict build passed.
- A separate mixed-state manual trial was not run; conformance and browser
  tests cover retries, carried results, unknown counts, and run-page parity.

### Remaining

None. Changes are committed locally and have not been pushed.
