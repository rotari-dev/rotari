# Plan: Show what a commit changed, in the Web UI

Created: 2027-01-02 (before implementation)
Status: done.

Builds on [links to commits](../2027-01-01-commit-links/plan.md) and changes where a commit ID leads.

## Purpose

A commit ID links to GitHub or GitLab only when a remote has the commit. The commits of a
running experiment are mostly not pushed, and a jj commit is usually rewritten before it is, so
the version that ran is on no website. The repository on the server's host has it. Show it from there.

## Decisions

- **A commit ID always opens the commit in the page**: its description, author, time, and the
  changed files with their diffs. It does so whether or not the commit is pushed, and whatever its host is.
- **The website becomes a separate `↗` beside the ID**, there only when the link is known, as
  decided for commit links: same question, same Settings. In the Runs table, which is narrow,
  there is no `↗`. The opened commit's heading has the link in words everywhere, or says why there is none.
- **For a rewritten jj commit, the ID opens the version that ran** and `↗` the pushed version, as its text says.
- **Only commits of the project are shown**: those its runs recorded, those Source history
  lists, and one that a named attempt recorded. The request names a project and a commit, not a
  path. Another commit of the repository is refused.
- **A merge is shown against its first parent in git**, and against the merge of its parents in
  jj, as `jj diff` does. The page says which.
- **The output is limited, and says so.** Every file is listed with its counts up to 1000 files; the
  lines shown end at 2000 for a file and 10000 in all, and a line at 2000 bytes. The rest is
  counted, not kept in memory.
- **Uncommitted git changes stay unknown**, and the panel says so for a run that had them.
- **Who sees it:** everyone who can open the live page, which already shows logs and
  descriptions. A static export has no diffs and no buttons.

## Rejected

- Linking to klaus, cgit, or gitweb: another server to install and keep running, and a setting
  that maps repositories to its addresses.
- A browser of the repository's files: the question is what a run's code changed. An editor or
  the website answers the rest.
- A diff between two runs' commits: useful, but another feature with its own choice of pair.

## Implementation

1. `internal/sourcerev/show.go`: `ReadCommit(ctx, root, vcs, id)` reads the description and
   streams the git-format diff of `git diff-tree` or `jj diff --git` through one parser, with the
   limits. The same rules as `ReadHistory`, and no external diff program or text conversion.
2. `internal/webui/source_commit.go`: `GET /api/source-commit`, which finds the commit's
   repository in the records, and answers the commit with its page on the website.
3. `web_app_commit_view.js`: the dialog. `web_app_commit_links.js`: IDs as buttons, and `↗`.
4. Contract, `docs/WEB.md`, `docs/ARCHITECTURE.md`, and a release note fragment.

## Validation

- Unit tests with real git and jj repositories: root commit, rename, mode, binary, odd file names, a
  merge, a rewritten jj commit, the limits, and a configured diff program that must not run.
- A page test of the buttons, `↗`, the dialog, escaping, and errors.
- A conformance test: a recorded commit, another commit refused, the export without diffs.
- A look in Chrome, light and dark.

## As built

- **Departures:** the opened commit also asks what website an unknown host is, as Source history
  does, since a run page has no Source history. Files are drawn open up to 1500 lines in all, and the others when opened.
- **Validation:** passed on macOS: `TestReadGitCommit`, `TestReadJJCommit`, `TestDiffReaderLimits`, and the
  other `internal/sourcerev` tests of histories and remotes; `TestWebCommitViewInPage`,
  `TestWebCommitLinksInPage`, and the page tests of the source graph and the runs table;
  `TestWebSourceCommitShowsWhatItChanged` and the other conformance tests of sources; `internal/archtest` and `internal/web`;
  the type check. Looked at in Chrome with a git repository, light, dark, and 390 px wide. Not run: the full test
  suites, by the user's wish. Not looked at in a browser: a jj repository, and a very long diff.
- **Remaining:** none.
