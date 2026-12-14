# GPU time by tag work log

## Job tags

| Commit | Commit time | Change |
| --- | --- | --- |
| `fb7c016c` | 2026-12-14 02:39:55 +0900 | Added validated tags to job definitions without changing job fingerprints. |
| `d89e59d1` | 2026-12-14 04:46:48 +0900 | Exposed tags through the CLI, Web UI/API, manifests, and notifications; preserved per-member tags when a matrix is exported. |

Tags give usage reports a grouping key without making a relabelled job count
as changed. The matrix regression test caught exports that silently gave all
members the first member's tags. Queue and saved-run round trips passed after
the fix, as did `scripts/check.sh` including race tests.

## Per-attempt GPU counts

| Commit | Commit time | Change |
| --- | --- | --- |
| `4d83ae97` | 2026-12-14 05:05:31 +0900 | Recorded the detected count and its source in attempt status. |
| `a1fea3b0` | 2026-12-14 05:14:23 +0900 | Kept malformed scheduler values from terminating the wrapper. |
| `d94386aa` | 2026-12-14 06:02:31 +0900 | Carried counts through scheduler accounting, manifests, and CLI/Web attempt views. |
| `0347f5ad` | 2026-12-14 10:49:15 +0900 | Replaced the `--gpus` override with `--assume-gpus`, used only when detection cannot establish a count. |

The final option records usage; it never reserves scheduler resources. A
detected zero wins over the fallback, while an unknown count stays unknown
without one. Jobs see `ROTARI_GPU_COUNT`; `ROTARI_ASSUMED_GPU_COUNT` is only
for the wrapper. GPU conformance, executor and SSH tests, and the full Go/Web
check passed. Slurm and PBS detection were tested with fixtures, not a live
scheduler allocation.

## Usage by tag

**Commit:** `ee0bf20b` — 2026-12-14 11:26:48 +0900

`rotari usage` groups started attempts by tag, project, script, stage, or job
name. GPU hours use recorded counts and elapsed time: failures and retries
consume time, carried results do not, and missing counts are reported
separately rather than charged as zero. CLI-38 conformance covered these
cases across registered basedirs. The full Go/Web check, Python tests and lint,
generated references, and strict docs build passed.

## Historical duration estimates

**Commit:** `a4adbcca` — 2026-12-14 12:12:09 +0900

- **Change:** Added a shared successful-history duration estimator for run
  previews and `usage --by script --estimate`. CLI text/JSON and MCP previews
  report per-job estimates and an informational concurrency-based total.
  Added conformance coverage (RUN-26 on the feature bookmark, RUN-31 on
  `main`, and CLI-39 for usage), CLI metadata, references, and user docs.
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

**Commits:** `a13dda8f` — 2026-12-14 15:00:02 +0900 (merge);
`836f760a` — 2026-12-14 15:00:32 +0900 (integration record).

- **Change:** Integrated the GPU time and duration estimate work with the
  newer scheduler-warning and smoke-run work on `main`. Kept the estimate
  contract as RUN-31, reconciled CLI flag-pair inventory fingerprints, and
  added estimate parity assertions for CLI and MCP smoke previews.
- **Reason:** Bring the completed plan onto the local `main` bookmark without
  losing the work that had advanced there independently.
- **Plan impact:** Stage 4 was complete when `836f760a` was pushed. A
  subsequent push of the independent coverage history (`f913f387`,
  2026-12-14 15:12:05 +0900) left the GPU work and this file outside
  `main`'s ancestry. Merging both tips preserves the coverage changes and
  brings all four GPU milestones and this log back onto `main`.
- **Validation:** Focused flag-pair and historical-estimate conformance tests
  passed; `go test -timeout 15m ./conformance` passed; `scripts/check.sh`
  passed with Web typecheck, all Go tests, and race tests. Generated CLI,
  Python API, README, and MkDocs helper checks passed. `gofmt` and trailing
  whitespace checks passed. `pre-commit` was unavailable, and
  `mkdocs build --strict` could not run because MkDocs was not installed and
  this environment has no `pip`/`ensurepip`.
- **Remaining:** None.
