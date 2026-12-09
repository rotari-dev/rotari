# Work log: Web UI Update Check

## 2026-12-09 15:25 — `1617801c` Plan a Web UI update check

- **Change:** added [plan.md](plan.md).
- **Reason:** the user asked for a way to see from the Web UI that a newer
  rotari has been released, and chose option A (check only when a button is
  clicked) and a notice only (no download or install).
- **Plan impact:** none; this is the plan.
- **Validation:** none needed (document only).
- **Remaining:** implementation.

## 2026-12-09 15:58 — `e697178c` Check for a newer rotari release from the Web UI's Settings menu

- **Change:** new package `internal/updatecheck` (`New`, `Checker.Check`):
  asks `https://api.github.com/repos/rotari-dev/rotari/releases/latest`, or
  `ROTARI_UPDATE_CHECK_URL`, with a 10-second timeout, Go's proxy handling,
  and `User-Agent: rotari/VERSION`; reads at most 1 MiB, accepts only a
  `vMAJOR.MINOR.PATCH` tag (64 bytes at most) and an http or https page
  address; compares numerically (a pre-release counts as earlier) and
  answers `update_available`, `up_to_date`, or `unknown_current` (a `dev` or
  otherwise unparsable build). Successful answers are kept for ten minutes,
  concurrent checks share one request, failures are not kept; a rate-limit
  reply says so. `internal/webui`: `Options.UpdateCheck`, `GET
  /_server/update-check` (`update_check.go`; 404 without a check, 405 for
  other methods, 502 `{"error": ...}` on failure, `Cache-Control: no-store`,
  read-only servers answer too), and **Check for updates** in the About
  section (`updateCheckHTML`, shown only when the server has a check).
  `web_shell.js` `checkForUpdates` writes the answer as text with a
  `Release notes` link (`target=_blank`, `rel="noopener noreferrer"`).
  `cmd/rotari/web.go` builds the checker after the static-export branch and
  refuses a bad `ROTARI_UPDATE_CHECK_URL` before serving; the variable is in
  `environment.go`, so `rotari env`, the generated environment table, and
  the Python CLI metadata list it. Contract WEB-67; archtest boundary for
  `internal/updatecheck`; docs: WEB (Settings), FAQ ("How do I know a new
  rotari has been released?"), ARCHITECTURE package table. Conformance
  harness: `support.BuildReleaseRotari` and `Env.UseBinary`, to run a binary
  built as a release version.
- **Reason:** plan "Design".
- **Plan impact:** recorded under "Decided during implementation": the route
  is `/_server/update-check` (beside `/_server/shutdown`), because `/api/`
  routes also answer under every basedir's mount; `ROTARI_UPDATE_CHECK_URL`
  is a documented variable rather than a test-only hook, so the release page
  link is accepted as any http or https address; every live server offers
  the button, also with a non-loopback `--host`.
- **Validation:** `go vet ./...`; `go test -timeout 15m ./...` (61 packages
  ok, confined to 8 CPUs) before rebasing onto `ae9e1e03`; after the rebase,
  `go test ./conformance/ ./internal/updatecheck ./internal/archtest
  ./internal/doclinks`, `TestUpdateCheckRoute`, `TestTerminalPanel`,
  `TestSettingsSayWhichRotariServes`, and `TestWebUpdateCheck` passed;
  `go test -race ./internal/updatecheck` passed; `tsc -p
  internal/webui/tsconfig.json` passed. Prettier 3.9.8 from `node_modules`
  reports only differences in `web_shell.js` that `main` already had (the
  pinned pre-commit hook is not installed here).
- **Remaining:** the full `go test -race ./...` from `scripts/check.sh` was
  not run (`npm` does not work here, so `check.sh` stops at its typecheck
  step; the steps were run by hand instead).

## 2026-12-09 16:23 — `4acb8562` Format the generated Python CLI metadata as CI's ruff does

- **Change:** rewrapped the `tableview` description in
  `python/rotari/generated_cli.py` as `ruff format` writes it.
- **Reason:** the Python workflow's generated-file check failed on
  `83820e0f`. When regenerating the file for `ROTARI_UPDATE_CHECK_URL`, the
  local ruff had already produced this wrapping, and it was reverted on the
  wrong assumption that the committed form was CI's; the description came
  in with `9e2efb11`, so the check was probably failing before this plan's
  push (not confirmed: `gh` could not reach GitHub, failing TLS verification).
- **Plan impact:** none.
- **Validation:** the workflow's steps run locally (`rotari schema --json`,
  `generate_python_cli.py`, `ruff check --fix`, `ruff format`, `diff -u`)
  report no difference; the Python workflow passed on `4acb8562`.
- **Remaining:** none.

## 2026-12-09 16:54 — `2ba651cf` Count only the path buttons in the Settings menu's picture check

- **Change:** `TestTerminalPanelInBrowser` measures the pictures of the
  buttons in `.settings-about-path` (copy and send), not of every button in
  `.settings-about`.
- **Reason:** CI on `4acb8562` failed `TestTerminalPanelInBrowser` in Go CI
  (ubuntu, macOS, race), Scheduler integration (sge), and SonarCloud with
  `Cannot read properties of null (reading 'getBoundingClientRect')`: Check
  for updates is a text button without an `svg`. The test needs Chrome,
  which is not installed here, so the local runs skipped it.
- **Plan impact:** none. Browser tests that select Settings buttons were
  searched for; this was the only one counting every About button.
- **Validation:** `go vet ./conformance/05-web`; the browser test itself
  runs only in CI.
- **Remaining:** CI on this commit.

## 2026-12-09 17:03 — `1ea05c97d9a1` Name a network's sign-in page when checking for updates

- **Change:** `internal/updatecheck` follows redirects only within the
  endpoint's scheme and host (at most five); a redirect elsewhere fails with
  `HOST redirected the request to SCHEME://HOST/PATH; a network sign-in page
  or proxy may be answering in its place`, the target cut to 200 bytes,
  without its query and control characters. A `text/html` or
  `application/xhtml+xml` answer fails as `HOST answered with text/html, not
  a release in JSON; ...`. Test `TestCheckNamesASignInPage`; WEB-67 note and
  docs/WEB.md say so.
- **Reason:** the user's Check for updates said `the answer from
  api.github.com is not a release: invalid character '<' looking for
  beginning of value`. On this network `https_proxy` (lowercase,
  `proxy.ds...`) gets a 302 from a firewall to its sign-in page
  (`https://10.53.240.81:6082/php/uid.php?...&token=...`), whose HTML the
  client followed and tried to read as JSON; `HTTPS_PROXY` (uppercase,
  `proxy-k...`), which Go prefers, reaches GitHub. The redirect's query
  holds a token, so it is never shown.
- **Plan impact:** none; the failure is still an error, now naming its
  cause.
- **Validation:** `go test -race ./internal/updatecheck`; a release build
  (`-X main.version=v0.1.33`) of `rotari web` answered `update_available`
  through `HTTPS_PROXY`, and with `HTTPS_PROXY`/`HTTP_PROXY` unset answered
  502 `api.github.com redirected the request to
  https://10.53.240.81:6082/php/uid.php; ...`.
- **Remaining:** none.
