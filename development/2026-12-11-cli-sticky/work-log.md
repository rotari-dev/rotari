# Work log: Put a sticky note from the CLI

## 2026-12-11 01:25 — `7c86f87b` Put a sticky from the CLI; keep unseen notes on Web saves

- **Change:**
  - `rotari sticky [--page PAGE] TEXT` (`cmd/rotari/stickies.go`
    `cmdSticky`, spec in `cli_spec.go`) puts a note on a Web UI page:
    `--page` defaults to `/`, TEXT arguments are joined with spaces, and
    empty text or page is an error.
  - `internal/stickies`: `Add` (random ID, colour rotation, staggered
    position, `created_at`) and `SaveSeen`, both built on the locked
    read-validate-write helper that `Save` now uses too.
  - `POST /api/stickies` accepts `seen`, keeps stored notes the browser
    has not seen, and returns the saved notes.
    `web_app_stickies.js` tracks the seen IDs per page, sends them, and
    shows notes that arrived. This includes deleting from the Stickies
    menu on another page.
  - The `stickies --page` help example is corrected from `projects/NAME`
    to the real page keys.
  - Contract WEB-68 (paragraph and status row), and a WEB-62 cross
    reference.
  - Tests: conformance `TestCLIStickyIsKeptByWebSaves`, unit tests for
    `Add`, `SaveSeen`, and the API, and a jsdom browser test.
  - Regenerated: golden help and schema, flag-pair inventory (`sticky`,
    3 pairs), the coverage doc's deferred table, the generated Python CLI,
    and `docs/CLI_REFERENCE.md`.
  - Docs: `docs/WEB.md`, `docs/ARCHITECTURE.md`, and the agent guide.
- **Reason:** plan decisions 1-5. Agents had no way to leave a loose remark
  for a person on a page. A Web save replaced the page and dropped any note
  written by another client.
- **Plan impact:** all decisions implemented. The plan was written after the
  implementation.
- **Validation:**
  - Passed:
    - `go test ./internal/stickies`
    - `go test ./internal/webui -run Stickies -v` (6 tests, including
      jsdom)
    - `go test ./conformance`, plus a `-v` run of
      `TestCLIStickyIsKeptByWebSaves` and the Golden and
      FlagPairInventory tests
    - `npx tsc -p internal/webui/tsconfig.json`
    - `generate_cli_reference.py --check`,
      `generate_python_api_docs.py --check`, `sync_readme.py --check`
    - A manual `rotari sticky` / `rotari stickies` run, including error
      exits
  - Not confirmed at commit time:
    - The full `go test ./internal/webui ./cmd/rotari ./internal/archtest`
      run was still in progress.
    - `scripts/check.sh` was not run.
    - The Prettier check for `web_app_stickies.js` was not run under
      pre-commit, which cannot run in a jj-only workspace. `main`'s copy
      of the file also fails `prettier --check` with the repository's
      Prettier 3.9.8, so the file was left in its existing style.
- **Remaining:**
  - Finish the validation above.
  - The Prettier version mismatch: `package.json` pins 3.9.8, the
    pre-commit hook uses the v4 alpha mirror, and three assets already fail
    3.9.8.
