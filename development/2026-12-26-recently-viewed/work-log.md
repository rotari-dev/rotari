# Work log: recently viewed pages

## 2026-12-26 06:41:52 +0900 — `9841b79c` — Recently viewed in the sidebar

- **Change:** `web_app_recent_views.js`, shared by the application pages and
  Recent jobs; its section in both templates and `web_shell.css`; WEB-99, its
  conformance test, `docs/WEB.md`, `docs/ARCHITECTURE.md`, and a release note.
  `TestWebHTMLRendersState` now expects the section between Host report and
  Registered basedirs.
- **Reason:** the user found it hard to get back to the run just open after
  looking at History search or another page.
- **Plan impact:** the plan is implemented. The section is a `div`, since the
  page styles draw a `section` as a card, seen only in a real browser.
- **Validation:** `go vet`, the type check, and `go test` of every package, with
  and without `-race`, on `d47ebe15`; all of `internal/webui` and
  `conformance/05-web`, with its browser tests in headless Chrome, on `7c0034ed`;
  `go vet`, `conformance`, and the Web page tests on `e7206841`, which changed no
  Web UI file. Screenshots of History search and Recent jobs were looked at on
  `d47ebe15`. pre-commit does not run in a jj workspace, so prettier and gofmt
  were run directly.
- **Remaining:** bookmarks, to be decided separately.
