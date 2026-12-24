# Plan: say how rotari was installed

Created: 2026-12-24 (before implementation)
Status: Done 2026-12-24, the Homebrew formula included
(rotari-dev/homebrew-tap `1eeb694`).

## Purpose

The way to update rotari depends on how it was installed, and nothing records that.
`rotari version` should say it. A `go install MODULE@VERSION` build should also report
its version, not `rotari dev`.

## Decisions

- **The build stamps it** (`-X main.installSource`), not a marker file beside the
  binary, which a move or overwrite would leave wrong. It says what the binary was
  built for, not where the file is.
- **Sources:** `release` (install.sh and manual downloads, which share a binary),
  `pip`, `homebrew`, `docker`. The wheel's binary was a copy of the release binary, so
  the release workflow builds it separately.
- **`go install`** has no linker flags: it is a module version without `vcs.revision`.
- **No guess:** a versioned build without a known source says `unknown`. A local build
  keeps its one line, which names the commit (WEB-37).

## Homebrew formula (rotari-dev/homebrew-tap)

Stamp `-X main.version=v#{version} -X main.installSource=homebrew`. The formula
stamped the version without `v`, so its builds had no release notes link.

## Non-goals

- `rotari update --check` and replacing the binary: separate plans.

Bug reports and the Web UI (Settings, Home, `/api/server`) were non-goals at first and
were added on 2026-12-24 at the user's request.

## Validation

Unit and conformance tests (CLI-66), and a real `go install` of the module at a
version through a local module proxy.
