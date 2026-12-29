---
name: release
description: "Use when preparing or publishing a rotari release: collecting the release note fragments into docs/CHANGELOG.md, optionally checking the documentation with an AI chat, tagging vX.Y.Z, and confirming what the release workflow published."
---

# Releasing rotari

Pushing a `vX.Y.Z` tag publishes binaries, wheels, the container image, and the
Homebrew formula. It cannot be taken back cleanly, so the user approves the
version and the notes first (step 5).

1. Run `jj git fetch` and `jj status`, and list `main@origin..main`. Tell the
   user about unpushed commits, including other threads' ones: the release
   takes all of `main`. Check that CI passed for the commit to release
   (`watch-ci` skill).
2. Read `changes/unreleased/` and the newest version in `docs/CHANGELOG.md`.
   Propose the next version if the user did not give one.
3. If the release changes how rotari is used, offer the
   [documentation check](#checking-the-documentation-with-an-ai-chat). Fix what
   it finds before going on.
4. Collect the notes and look at the result:

   ```sh
   python3 scripts/release_notes.py collect vX.Y.Z   # writes the section, removes the fragments
   python3 scripts/release_notes.py extract vX.Y.Z   # shows what the release will say
   ```

   `collect` refuses a version that is not `vX.Y.Z`, not newer than the newest
   in the changelog, or with no fragments; it changes nothing when it refuses.
5. Show the user the version and the notes, and ask whether to publish. Do not
   commit, tag, or push the release before they agree.
6. Commit as `Release vX.Y.Z`, move `main`, and push it (`jj-workflow` skill).
   Wait for CI on that commit.
7. Tag that commit, naming it. Never tag `@`: it is an empty commit.

   ```sh
   jj tag set vX.Y.Z -r RELEASE_COMMIT
   jj git push --tag vX.Y.Z
   ```

8. Follow the Release workflow to its end, then check that
   `gh release view vX.Y.Z` shows the notes and the files. Report each job that
   failed: the container and Homebrew jobs run after the release is public, so
   it can be out with one of them missing. Do not move or reuse a pushed tag;
   ask the user, and fix it in a new version.

## Checking the documentation with an AI chat

Optional, for a release that changes how rotari is used, not for every release.

1. From the fragments, write about ten questions that a user of the changed
   features would ask.
2. Ask the chat on the documentation site. It reads a push some 5 to 20 minutes
   later. Ask twice where the answer matters, since answers vary.
3. Check the answers against `rotari COMMAND --help` or a run in a throwaway
   state directory, not only against the guides: they can be what is wrong.
4. A wrong answer often means that a page is wrong, or that readers do not reach
   the right one. Fix the page, or point to it from the pages read first.

The [first trial](../../../development/2026-12-30-docs-chat-check/plan.md) has
the way to ask from a script, the questions, and what it found.
