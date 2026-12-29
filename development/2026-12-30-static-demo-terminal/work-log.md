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

## Explorer and links in the demo's terminal

- **Commit:** `0fda6533`, 2026-12-30 02:34:20.000 +09:00
- **Change:** the export also records the files of every folder below the shells'
  directories and which words of their output are links, and writes what each file opens
  in to `terminal/files/`. `web_shell.js` keeps the Explorer and links in a demo, without
  what changes, uploads, or downloads files. The training shell's commands now print paths.
- **Reason:** the user chose both of the follow-ups the first version left.
- **Plan impact:** the second version is complete. Settled while building: a folder in
  output opens in the Explorer, since the demo starts no shell; and a directory of over 500
  files and folders fails the export.
- **Validation:** all tests of `internal/webui`, `cmd/rotari`, `internal/terminal`, and
  `conformance/05-web` (with Chrome 159) passed on Linux, as did the race detector on the
  static demo's, `go vet`, and the type check. In the generated demo, opened in Chrome
  below a path, the Explorer, a table, and a link's menu worked without script errors. Not
  run: the other packages' tests, shfmt on the generator, macOS, and Pages.
- **Remaining:** None.
