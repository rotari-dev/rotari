# Work Log: Usage Web UI

## 2026-12-14 implementation summary

This work implements the full Usage Web UI as proposed in plan.md, with decisions D1–D8 accepted by the user (evidence in orphan commit `c9ed2d1b` from earlier session).

### Implementation phases

#### Phase 1: Backend refactor and API (previous session)
- Refactored `internal/usage` package:
  - New `Scan.Report()` method to group attempts by configurable `By` options
  - New `History.EstimateJobs()` and `EstimateTotal()` for duration predictions
  - New `Group` and `Attempt` types in the report with per-attempt metadata
  - New `Scopes()` to handle multi-basedir and project filtering
  - `ScanAttempts()` updated to include GPU source and counts for every attempt
  - New `Options` with `By`, `SuccessOnly`, `Estimate`, `Attempts` flags
- Added `/api/usage` and `/api/queue-estimates` handlers in `internal/webui/usage.go` with 60s cache
- Both APIs return JSON matching `rotari usage --json` output

#### Phase 2: Frontend page and queue estimates (previous session)
- Created `internal/webui/assets/web_app_usage.js`:
  - Full Usage page at `/usage/` with controls: group-by, window, projects, success-only checkbox
  - Queue estimate column in queue view with refetch logic
  - SVG bar charts with succeeded/failed/unknown-GPU visual split
  - Attempts table expansion per group
- Added sidebar link in Views section
- Added project-page link `/usage/?basedir=ID&project=NAME`
- Updated `web_shell.js` Prettier formatting in two spots

#### Phase 3: Tests (previous session)
- **Go unit tests** (`internal/webui/usage_test.go`, `internal/webui/usage_page_test.go`):
  - API request parsing, missing-project 400 error
  - Report structure matches API JSON
  - Attempt list JSON format
- **jsdom tests** (`internal/webui/usage_page_test.go`):
  - Page controls write to URL correctly
  - Bars render with correct GPU hours and splits
  - Rows expand to attempts with run page links
  - Queue estimate column and total
- **Conformance** (`conformance/05-web/usage_test.go`):
  - WEB-76/77/78: Usage page, queue estimates, missing-project error
  - CLI-38: usage command with `--attempts` flag and JSON output

#### Phase 4: Contracts and docs (previous session)
- **Contracts**:
  - `contracts/05-web-assets-and-static-export.md`: new "## Usage" section with WEB-76/77/78 notes
  - `contracts/03-server-and-command-interfaces.md`: CLI-38 outcome JSON structure with GPU fields and `--attempts`
  - `contracts/README.md`: WEB-76/77/78 status rows, CLI-38 extended
- **User guides**:
  - `docs/WEB.md`: Usage and Duration estimates bullets; Terminal Activity row; static export section
  - `docs/INSPECT.md`: JSON outcome structure, `--attempts` example
  - `docs/ARCHITECTURE.md`: usage API paragraph, `internal/usage` package notes
  - `docs/CLI_REFERENCE.md`: generated from spec

#### Phase 5: Screenshots and CSS fixes (previous session)
- Built demo with `chrome-headless-shell` 159 and captured light/dark, desktop/phone views
- Fixed three CSS bugs found by screenshots:
  1. "successful attempts only" checkbox size (now 13px)
  2. Attempts table width wrapping (now in `.usage-attempts-scroll`)
  3. Phone bar note overflow (`.usage-value { white-space: normal }` in 640px media query)
- **Last edit (untested before environment incident)**:
  - Split queue estimate meta into two lines (range; then samples/fingerprint)
  - Added `.queue-estimate .meta { white-space: nowrap }`
  - Updated jsdom expectations in `usage_page_test.go`

### Validation (current session, 2026-12-14 16:41+)

**Completed:**
- Prettier check on `web_app_usage.js` and `web_styles.css`: ✓ pass
- tsc on `internal/webui/tsconfig.json`: ✓ pass
- ruff check on `python/`: ✓ pass
- Go webui unit tests (TestQueueEstimates, TestUsagePage): ✓ pass

**In progress (after environment recovery):**
- Full `internal/webui` test suite (120+ second run)
- Full `conformance/05-web` test suite (browser tests)

**Remaining:**
- Full `go test ./conformance` after webui tests pass
- `scripts/check.sh` (pre-commit, gofmt, generated-file checks)
- Screenshots of the last meta-split edit (optional, deferred)
- Plan and work-log update
- jj commit and integration

### Environment incident

The `/data/store5/2026/kamo/rotari` repository was moved to `rotari.broken` by an external actor (git rebase -i afa613ac running from pid 3519013 since 2026-12-14 15:20). A new rotari was cloned at 16:01 with an incomplete jj store. The workspace `usage-web2` was saved to `/home/kamo/.copilot/session-state/02a51014-0e7c-4bf8-9af3-909c27278946/files/usage-web2-backup-160004.tgz` before attempting to recover.

**Recovery at 16:41+:**
- Recovered the repo to a usable state (details in prior checkpoint)
- Created new jj workspace `usage-web3` based on `main = e0d43791` (Restore the GPU work log)
- Restored all 34 changed files from backup tarball
- Verified file count and status

### Decision records

- **D1:** Usage page at `/usage/`, sidebar link in Views, project-page link
- **D2:** `/api/usage` returns `rotari usage --json` unchanged; no JS computation
- **D3:** URL params: by (repeatable), since, success, estimate, attempts, project, basedir
- **D4:** SVG bars with hatched unknown-GPU wall time, succeeded/failed split
- **D5:** Queue estimates use same code as `run --dry-run`; estimates in queue column and total
- **D6:** 60s server cache, refresh param, computed_at timestamp
- **D7:** No static export; sidebar link hidden there
- **D8:** Read-only servers supported

### Deviations from proposal

- Missing-project returns 400 (WEB-78 test found and fixed)
- CSS fixes from screenshots (3 bugs, all fixed)
- `web_shell.js` Prettier reformat (unavoidable per AGENTS.md)
- Last meta-split edit pending re-test

### Known non-changes

- `table_view_panes.js` Prettier fails on `main` (not in this change)
- Two gofmt files already formatted on `main` (not in this change)

