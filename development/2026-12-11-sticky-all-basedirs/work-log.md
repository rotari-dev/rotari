# Work log: Sticky notes across basedirs

The plan is [plan.md](plan.md).

## 2026-12-11 03:59 — `43e220e9` Count, list, and mark sticky notes across basedirs

- **Change:**
  - `internal/webui/stickies.go` (new): `serveAllBasedirStickies` answers
    `GET /api/stickies?all_basedirs=1` with every basedir from
    `basedirEntries`, each with its pages or `error`. The handler in
    `webui.go` parses `all_basedirs` with `strconv.ParseBool`; an invalid
    value, `page` with it, or an empty `q` is 400.
  - `web_app_stickies.js`: one cross-basedir list loaded at start, on focus,
    and every 10 seconds; the `Stickies (N)` count; the list of every
    basedir's notes with basedir labels and error rows; deletion from the
    note's own basedir; sidebar marks resolved per link
    (`stickySidebarTarget`), with `/` never a parent; hide kept by
    `[basedir ID, page]`. The Recent jobs page gets `registeredBasedirs`
    (`assets.go`, `jobs_page_controls.js`).
  - `cmd/rotari/stickies.go`: `--all-basedirs` (`listStickiesOfAllBaseDirs`)
    with text and JSON output, a missing-basedir warning, exit 1 for an
    unreadable basedir, and an error with a command-line `--basedir`.
  - Tests: `TestStickiesAPIListsEveryBasedir` and
    `TestStickiesBrowserCoversEveryBasedir` (jsdom) in
    `internal/webui/stickies_test.go`; the existing jsdom stubs answer the
    new API. Conformance `TestStickiesOfEveryBasedirAreListedTogether`
    covers WEB-70. Flag-pair fingerprint, schema golden,
    `generated_cli.py`, and `CLI_REFERENCE.md` updated.
  - Documents: WEB-70 note and status row; WEB-62 now points to it; the
    missing-basedir note in `01-resolution-and-config.md`; `docs/WEB.md`;
    `docs/ARCHITECTURE.md`.
- **Reason:** the user's report that other basedirs' stickies vanished when
  moving basedirs, the asymmetric mark on the server basedir's row
  (plan, Problem 1), and the requested cross-basedir count, list, marks,
  and CLI option.
- **Plan impact:** decisions 1–6 implemented. The one-basedir default of
  `rotari stickies list` from the CLI sticky plan is kept.
- **Validation:**
  - Before rebasing onto `7f80a0aa`:
    `NODE_PATH=… go test ./internal/webui/ -run Stick -v` (8 passed);
    `go test ./internal/webui/ ./cmd/rotari/ ./internal/stickies/` (ok);
    `go test ./conformance/...`, where `TestGoldenOutputs/schema` failed
    until the golden was updated, and `TestWebLaunchServesServices` failed
    once with `another process listens on [::]:38135` and passed alone with
    `-count=3` (recorded in `ISSUES.md`).
  - After the rebase: the generated `generated_cli.py` and
    `CLI_REFERENCE.md` were unchanged on regeneration; `TestGoldenOutputs`,
    `TestContractStatus`, and `TestCLIFlagPairInventory` passed; the steps of
    `scripts/check.sh` run by hand (the workspace has no `node_modules`):
    `go vet ./...`, `tsc -p internal/webui/tsconfig.json`, and
    `go test -timeout 15m ./...` passed. `go test -race -timeout 15m ./...`
    was still running when the commit was pushed.
  - The pre-commit hooks' checks run by hand on the changed files, because
    pre-commit needs a Git directory: whitespace and end of file, `gofmt -l`,
    prettier 3.9.8 `--check`, `ruff check` and `ruff format --check`.
  - Manual: `rotari stickies list --all-basedirs` (text, `--json`, `-b`,
    `ROTARI_BASEDIR`, `--search`, `--page`, an unreadable and a missing
    basedir) and headless Chrome on two isolated basedirs, before and after:
    the server basedir's row no longer carries the other basedir's note,
    each basedir's row carries only its home notes, and both pages show
    `Stickies (N)` and the same list.
- **Remaining:** None for this plan. The launch port race is in
  `ISSUES.md`.
