# Plan: Release notes on GitHub, linked from rotari

Created: 2026-12-16
Status: done. All steps done (`ad037b2c`, `627cd170`, `0d015c80`); untried until the first release; see the [work log](work-log.md). The user asked for release notes, which rotari has not written so far, to be
published somewhere on GitHub, and for the Web interface to link to them.

## Goal

Each tagged release carries notes a user can read: what was added, changed, fixed, or broke. A running rotari
points to the notes of its own version, from the Web UI's Settings menu and from `rotari version`.

## Existing implementation

- **Releases are published, with empty notes:** a `v*` tag runs [release.yml](../../.github/workflows/release.yml),
  whose `release` job runs `gh release create --generate-notes`. Changes reach `main` without pull requests, so
  the generated body is only the "Full Changelog" compare link (as on v0.1.36).
- **The Web UI links to the latest release only:** Settings → **Check for updates** asks
  [internal/updatecheck](../../internal/updatecheck/updatecheck.go) for GitHub's latest release and, when newer,
  shows a "Release notes" link to its `html_url` ([web_shell.js](../../internal/webui/assets/web_shell.js)).
  Nothing links to the notes of the running version.
- **The version:** `versionString()` in [version.go](../../cmd/rotari/version.go) prints `rotari vX.Y.Z` for a
  release build (`-X main.version=$GITHUB_REF_NAME`), or `rotari dev (commit)` otherwise. The Settings menu shows
  the same string (`webui.Options.About`, WEB-37); its conformance test takes `rotari version`'s whole stdout as
  that string.
- **Concurrent threads:** many jj workspaces work on `main` at once, so one shared `## Unreleased` section would
  conflict in nearly every rebase.

## Proposals

1. **One fragment per user-visible change:** `changes/unreleased/<slug>.md`, with a small header and a body of
   one to three lines written for users:
   ```markdown
   ---
   kind: added
   interfaces: [cli, web]
   ---
   `rotari tableview` keeps the column layout between sessions.
   ```
   `kind` is one of breaking, added, changed, fixed; `interfaces`, optional, any of cli, server, web, python,
   mcp. New files never conflict between workspaces. AGENTS.md and the behavior-change skill gain the rule: a change
   users can see adds a fragment in the same commit. Internal changes (tests, CI, refactors) add none.
2. **`scripts/release_notes.py`** (standard library only):
   - `check`: every fragment has a known `kind`, known `interfaces`, a nonempty body of at most 1000 characters,
     and no control or bidirectional-override characters, and nothing else sits in the directory but `.gitkeep`;
     run in CI ([ci.yml](../../.github/workflows/ci.yml)), with unit tests beside the script.
   - `collect vX.Y.Z`: refuses a version that is not `vX.Y.Z`, already in the changelog, or with no fragments;
     otherwise writes `## vX.Y.Z — YYYY-MM-DD` at the top of `docs/CHANGELOG.md`, grouped Breaking / Added /
     Changed / Fixed, and deletes the fragments. Committed before the tag is pushed.
   - `extract vX.Y.Z`: prints that version's section; fails when the section is missing or empty.
3. **Publishing:** the `release` job checks out the tag and runs
   `scripts/release_notes.py extract "$GITHUB_REF_NAME" > notes.md`, then
   `gh release create ... --notes-file notes.md --generate-notes`; `gh` puts the given notes before the generated
   compare link. A tag without its section fails the release rather than publishing empty notes.
   `docs/CHANGELOG.md` joins the mkdocs nav (User guide → Changelog), so Pages carries the full history.
4. **The link, defined once:** `updatecheck.ReleaseNotesURL(version) (string, bool)` returns
   `https://github.com/rotari-dev/rotari/releases/tag/<version>` for a release version (`vX.Y.Z`, as
   `parseVersion` reads it, the existing tag-length limit applied), and false for `dev` or anything else. The
   repository stays the same constant as `DefaultURL`. `ROTARI_UPDATE_CHECK_URL` does not change it: that variable
   names an endpoint, not a release page.
5. **Settings menu:** under the version line, a "Release notes" link from proposal 4, opened in a new tab; none for
   a dev build; none in a static export, which has no About section. No request is made: the link is built on the
   server from the version. The Check for updates link stays as it is (the latest release's page).
6. **`rotari version`:** prints the link on a second line only for a release build:
   ```
   rotari v0.1.37
   Release notes: https://github.com/rotari-dev/rotari/releases/tag/v0.1.37
   ```
   The first line stays the same. The Python client and MCP have no version call, so neither changes.

## Decided

- 2026-12-16: fragments (proposal 1), not one hand-edited `CHANGELOG.md`.
- 2026-12-16: the link in the Settings menu and in `rotari version` (proposals 5 and 6). It is only a link.
- 2026-12-16: no notes for v0.1.0 to v0.1.36; the history starts at the first release after this work.

## Contracts and documentation

- WEB-37 and [05-web-assets-and-static-export.md](../../contracts/05-web-assets-and-static-export.md): the Settings
  menu also links a release build's notes, and its version is the first line `rotari version` prints.
  `TestSettingsSayWhichRotariServes` compares with that first line, and checks the link for a release version and
  its absence for a dev build (unit test; the conformance binary is a dev build).
- A CLI contract row for `rotari version`'s second line, if the CLI contracts cover `version`; checked when
  implementing.
- [WEB.md](../../docs/WEB.md) Settings paragraph, [CLI_REFERENCE.md](../../docs/CLI_REFERENCE.md) through its
  generator, and a short "Release notes" section in `docs/CHANGELOG.md` itself for contributors.

## Steps

1. `scripts/release_notes.py` with `check`, `collect`, `extract`, its tests, the CI check, an empty
   `changes/unreleased/`, `changes/README.md` explaining the format and the release steps, and
   `docs/CHANGELOG.md` in the nav.
2. release.yml uses `extract`; AGENTS.md and the behavior-change skill gain the fragment rule.
3. `updatecheck.ReleaseNotesURL`, the Settings link, the `rotari version` line, contracts, tests, docs. This step
   adds its own fragment, so the first release after it has notes.
