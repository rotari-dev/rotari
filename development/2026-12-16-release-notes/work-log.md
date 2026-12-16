# Work log: Release notes on GitHub, linked from rotari

## Step 1: fragments and the changelog

**Commits:** 2026-12-16 17:38:09 `ad037b2c`.

**Change:** [scripts/release_notes.py](../../scripts/release_notes.py) (standard library only) has `check`,
`collect vX.Y.Z [--date]`, and `extract vX.Y.Z`. Fragments live in `changes/unreleased/` (kept by `.gitkeep`;
any other file not named like `some-change.md` is an error, as is a missing directory), with a `kind` and optional
`interfaces` header. `collect` groups them Breaking / Added / Changed / Fixed under `## vX.Y.Z — YYYY-MM-DD` at the
top of [docs/CHANGELOG.md](../../docs/CHANGELOG.md), body lines indented under their bullet (so a `## ` line in a
body cannot end the section), and only then removes the fragments; every refusal (bad version or date, not newer
than the newest, already present, no fragments, a bad fragment) changes nothing. `extract` prints a section without
its heading, and fails when it is missing or empty. A changelog heading other than `## vX.Y.Z — YYYY-MM-DD` is an
error. [changes/README.md](../../changes/README.md) is the contributor guide. CI's go job (Linux) runs the tests
and `check`; so does [scripts/check.sh](../../scripts/check.sh). The changelog is in the mkdocs nav after FAQ.

**Reason:** [The plan](plan.md#decided). The user agreed on 2026-12-16.

**Plan impact:** `interfaces` became optional (a change may concern installation only). Versions are `vX.Y.Z`
only, so a pre-release tag would fail `extract` once step 2 uses it.

**Validation:** `python3 -m unittest discover -s scripts -p test_release_notes.py` (16 tests) passed;
`release_notes.py check` passes on the empty directory and `extract v0.1.37` refuses with its hint. mkdocs is not
installed here, so the nav entry is first built by the Pages workflow.

**Remaining:** Steps 2 and 3.

## Step 2: publishing, and the rule for contributors

**Commits:** 2026-12-16 17:38:58 `627cd170`.

**Change:** [release.yml](../../.github/workflows/release.yml) has a `notes` job, which starts alongside the build
matrix: it checks out the tag, runs `release_notes.py extract "$GITHUB_REF_NAME"`, and uploads the result. The
`release` job needs it and the builds, downloads it, and passes it to `gh release create --notes-file` beside
`--generate-notes`, which `gh` appends after the given notes (its help: "Additional release notes can be prepended").
A tag without its section fails `notes`, so nothing is published. [AGENTS.md](../../AGENTS.md) (Contracts and
documentation) and the [behavior-change skill](../../.claude/skills/behavior-change/SKILL.md) step 2 ask a
user-visible change for a fragment.

**Reason:** [The plan](plan.md#decided). The user agreed on 2026-12-16.

**Plan impact:** None.

**Validation:** The workflow parses as YAML. Not run: it runs only on a pushed tag. The first release after this
is its first test; push the tag only after `collect` is committed.

**Remaining:** Step 3.
