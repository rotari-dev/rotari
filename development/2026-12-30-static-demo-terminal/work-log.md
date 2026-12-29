# Work log

## Recorded shells in the demo's terminal

- **Commit:** `e4a83262`, 2026-12-30 02:14:29.000 +09:00
- **Change:** `internal/webui/static_demo_terminal.go` runs the shells of the hidden
  `--static-demo-terminal` in a `terminal.Keeper` and records what they print and the
  live handler's answers; `web_static_terminal.js` answers `web_shell.js` from them on
  every page, Recent jobs included. `scripts/generate-static-web.sh` gives two shells.
- **Reason:** the user asked whether the demo could show the terminal, without running
  anything in it.
- **Plan impact:** the first version is complete. Settled while building: the shells'
  `PAGER` is `cat`, since `show --failed-logs` otherwise waits in `less` and the export
  fails for want of a prompt; the training shell works in a copy of the workspace, since
  its script writes to files the export copies.
- **Validation:** all tests of `internal/webui`, `cmd/rotari`, `internal/terminal`, and
  `conformance/05-web` (with Chrome 159) passed on Linux before the change was rebased
  onto a newer `main`; the new tests passed again after a rebase, and the race detector
  passed on the static demo's. `go vet` and the type check passed. The generated demo was
  opened in Chrome below a path. Not run: the other packages' tests, macOS, and Pages.
- **Remaining:** None required. Explorer and links in output are possible follow-ups.
