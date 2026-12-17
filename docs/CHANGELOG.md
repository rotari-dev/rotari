# Changelog

What changed in each rotari release, newest first. The same notes are on each
[GitHub release](https://github.com/rotari-dev/rotari/releases). Releases up to
v0.1.36 have no notes; their GitHub releases link the commits they contain.

## v0.1.37 — 2026-12-17

### Breaking

- **CLI, Web UI:** `rotari web` now has the Web terminal (`--allow-terminal`) and command
  launching (`--allow-exec`) on by default, as it already requires sign-in.
  It says so when it starts, and with a generated token, how to serve without
  authentication. Turn either off with `--allow-terminal=false` or
  `--allow-exec=false`, in the environment, or in any config;
  `--allow-control=false` and `--static-dir` turn both off. Because the
  terminal is now on, `host` and `auth-token` in a workspace, basedir, or
  project config are ignored with a warning: set them on the command line, in
  the environment, or in the global config. A detached server started by an
  earlier version runs with different options; stop it with
  `rotari web --shutdown` before starting a new one.

### Added

- **Python client:** Edit, remove and copy queued work from Python, preview a queue reset, and
  query runs, jobs, status, lineage, usage and notifications as decoded JSON.
  The client can also list projects and state directories, inspect the current
  context, and list, add or append to Web UI sticky notes.
- **CLI, Web UI:** Releases now come with notes, on GitHub and in the documentation's Changelog.
  A release build links its own notes from the Web UI's Settings menu, and
  `rotari version` prints the link on a second line.

### Changed

- **Web UI:** Job notes in the Web UI are rendered as Markdown, like run notes. Raw HTML remains escaped, and links are limited to HTTP(S).
