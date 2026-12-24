# Work log: say how rotari was installed

## Install source and go install version — `96667794` (2026-12-24 17:16:31 +09:00)

- **Change:** `rotari version` prints `Installed from:` (`cmd/rotari/version.go`);
  the release workflow, now building the wheel's binary separately, and the
  Dockerfile stamp `main.installSource`. A `go install MODULE@VERSION` build takes
  its module version. Contract CLI-66 and its conformance test; CLI reference, FAQ
  (how to update each install), Getting Started; two release note fragments.
- **Reason:** The plan: the way to update rotari depends on how it was installed.
- **Plan impact:** Everything in this repository is done.
- **Validation:** `go vet`, the Web UI type check, fragments, `go test` and
  `go test -race` over all packages, and the Python tests pass. A real
  `go install` at a made-up v0.1.99 through a local module proxy printed that version
  and `go install`; builds with the workflow's release and pip flags printed theirs.
  The release workflow and the image build were not run.
- **Remaining:** None. The Homebrew formula was changed as planned in
  rotari-dev/homebrew-tap `1eeb694`; it was not built with `brew`.

## Install source in bug reports — `6dfeb57c` (2026-12-24 17:51:58 +09:00)

- **Change:** `rotari bug-report` gives `Installed from:` after the version
  (`internal/bugreport`, `cmd/rotari/bug_report.go`), as `rotari version` does.
  Contracts CLI-26 and CLI-66, the CLI-66 conformance test, FAQ, and the unreleased
  fragment.
- **Reason:** The user asked for it: builds of one version differ by distribution.
- **Plan impact:** Moves bug reports out of the plan's non-goals.
- **Validation:** `go vet`, the Web UI type check, `go test`, and `go test -race`
  over all packages passed before the rebase onto `4e18fbfc`, which changed none of
  the same files; `go vet` and the related tests passed again after it.
- **Remaining:** None.

## Install source in the Web UI — `f8c3e105` (2026-12-24 23:07:35 +09:00)

- **Change:** The Settings menu, Home's This server, and `GET /api/server`
  (`install_source`) say what the serving rotari was installed from
  (`webui.About.InstallSource`). Contracts WEB-37 and WEB-90 with their conformance
  tests, WEB.md, FAQ, and the unreleased fragment.
- **Reason:** The user asked for it beside the version in Settings; Home and the API
  show the same facts.
- **Plan impact:** Moves the Web UI out of the plan's non-goals.
- **Validation:** `go vet`, the Web UI type check, generated file checks, `go test`,
  and `go test -race` over all packages pass. The conformance test serves a build
  stamped for pip and reads both Settings menus, the API, and Home in JSDOM. Not seen
  in a real browser.
- **Remaining:** None.
