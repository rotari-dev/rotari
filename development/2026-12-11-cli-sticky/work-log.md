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

## 2026-12-11 01:55 — `3f6eacd2` Use explicit `stickies list` and `stickies add`

- Replaced the singular write command and the bare list command with two
  explicit subcommands. `add` defaults to the named project's page, or `/`
  without a project name. `list` reads the selected basedir, ordered by
  page key and then by stored order within each page.

## 2026-12-11 02:24 — `4db5d8b6` Add an optional inbox message for a sticky

- **Change:**
  - `rotari stickies add --notify` writes the sticky note, then writes a
    separate message record under the master notification log. The message
    appears in the live inbox and `rotari notifications` without a synthetic
    run ID or Webhook delivery.
  - The message shares the basedir's unread cursor and 10-day retention;
    browser desktop display follows the existing toggle and permission.
    If inbox writing fails after the sticky is saved, the command exits with
    an explicit partial-success error.
  - Added WEB-69, extended NOT-3, conformance and unit tests, CLI schema and
    flag inventory, and updated the CLI reference, notification guide,
    architecture notes, agent guide, and plan.
- **Reason:** The user approved an explicit opt-in for notifying a person
  when the sticky is intended as a message rather than a note to discover
  later.
- **Plan impact:** implements decision 7.
- **Validation:**
  - Passed: `go test ./internal/notification ./internal/notificationlog
    ./cmd/rotari -count=1`; the WEB-68 and WEB-69 conformance tests;
    `TestContractStatus`; CLI golden and flag-pair inventory/precedence tests.
  - Not run: the full conformance suite and the final `scripts/check.sh`,
    so the user can try the committed change before broader checks.
  - The Python CLI generator/check could not be run because the Python
    environment tools are unavailable; its generated metadata and the
    matching CLI reference row were updated manually.
- **Remaining:** Run the full suite and checks after the user has tried the
  change; do not move `main` or push without approval.

## 2026-12-11 — Integrate into `main` and verify generated files

- Merged the sticky commits with the intervening scheduler changes at
  `027cfec2` and pushed `main` at the user's request.
- Reproduced a byte-for-byte mismatch in the generated Python CLI metadata:
  the `--notify` description was wrapped differently. Regenerated it from
  `rotari schema --json` with the generator and Ruff version used by CI. The
  generated file now matches; the option and its description are unchanged.
- Python client tests: 66 passed, 2 skipped. The CLI reference, Python API
  documentation, and README sync checks also passed.
