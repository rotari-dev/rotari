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

At release time, `python3 scripts/release_notes.py collect vX.Y.Z` turns the
fragments into the changelog's section, and pushing the tag publishes it. The
steps are in the [release skill](../.claude/skills/release/SKILL.md).
