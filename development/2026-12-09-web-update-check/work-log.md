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
