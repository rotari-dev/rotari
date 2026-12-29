# Release note fragments

Each change users can see adds one file to `changes/unreleased/` in the same
commit. At release time the fragments become that version's section of
[docs/CHANGELOG.md](../docs/CHANGELOG.md), and the release workflow publishes
the section as the GitHub release's notes.

## Writing a fragment

Name it after the change, in lowercase letters, digits, and `-`:
`changes/unreleased/tableview-keeps-layout.md`.

```markdown
---
kind: added
interfaces: [cli, web]
---
`rotari tableview` keeps the column layout between sessions.
```

- `kind` (required): `breaking`, `added`, `changed`, or `fixed`.
- `interfaces` (optional): any of `cli`, `server`, `web`, `python`, `mcp`.
- The text: Markdown written for users, saying what they will notice, not how
  it was done; at most 1000 characters. No control characters.

Tests, CI, refactoring, and internal documentation add no fragment.
`python3 scripts/release_notes.py check` checks every fragment, as CI does.

## Releasing

Before pushing a `vX.Y.Z` tag:

```sh
python3 scripts/release_notes.py collect vX.Y.Z   # writes the section, removes the fragments
python3 scripts/release_notes.py extract vX.Y.Z   # shows what the release will say
```

Commit the result, and tag that commit. `collect` refuses a version that is not
`vX.Y.Z`, not newer than the newest in the changelog, or with no fragments; it
changes nothing when it refuses.

### Checking the documentation with an AI chat

Optional, for a release that changes how rotari is used, not for every release:
ask the documentation site's chat about ten questions a user of the changed
features would ask, and check the answers against `rotari COMMAND --help` or a
run in a throwaway state directory. A wrong answer often means that a page is
wrong, or that readers do not reach the right one. Ask twice where the answer
matters, since answers vary. The chat reads a push some 5 to 20 minutes later.
The [first trial](../development/2026-12-30-docs-chat-check/plan.md) has the
method, the questions, and what it found.
