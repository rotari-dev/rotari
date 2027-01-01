# Plan: Link commits to their page on the repository's website

Created: 2027-01-01 (before implementation)
Status: done.

Builds on [runs beside the commits they ran from](../2027-01-01-run-commit-graph/plan.md).

## Purpose

The Web UI shows commit and change IDs, and seeing what such a commit changed needs a
terminal. Where the repository has a website that shows the commit, link the ID to it.

## Decisions

- **Where:** the project page's Source column and Source history, and the run page's Source and
  the source warning of an attempt, as far as the commit is among those the project's runs
  recorded. Only the Web UI changes; the CLI prints no URLs.
- **The address comes from the repository's remotes**, read where the run recorded the
  repository: `origin` first, then the others by name. `https`, `http`, `ssh`, `git`, and
  `HOST:PATH` addresses give a host and a path. User names, passwords, and queries in them are
  dropped before anything is answered. A local path has no website.
- **Only a commit that a remote has gets a link.** A remote has it when one of the repository's
  remote-tracking branches contains it. This asks no network, so it is as of the last fetch or
  push. Any other commit has no link, and its tooltip says so, rather than leading to a 404.
- **A rewritten jj commit links to its change's published version.** The commit jj recorded
  is usually rewritten before it is pushed, so its own ID is on no remote. The tooltip says that the page is of another
  version, which may differ from what ran.
- **Uncommitted git changes keep the link**, and the tooltip says the commit does not hold them.
- **The website's form is known or chosen, never guessed.** `github.com` and `gitlab.com` are
  known. For another host, Source history asks: GitHub, GitLab, or no links. A host name that
  contains `github` or `gitlab` only puts that answer first.
- **The choice stays in the browser** (`localStorage`), per host and for all projects, as the
  editor's does. The Settings menu lists the chosen hosts and changes them. No configuration
  file: the choice changes only where a link leads, and each viewer can answer it in one click.
- **A static export has no links**, and its host names stay unpublished.

Addresses: `SCHEME://HOST/PATH/commit/ID` for GitHub, which Gitea and Forgejo also use, and
`SCHEME://HOST/PATH/-/commit/ID` for GitLab.

## Rejected

- Building a link for every commit and letting the website answer 404: most jj commits would.
- Asking the website whether it has the commit: it needs the network and often a login, and
  tells the site which commits were run.
- A host table in `config.toml`: more to learn than one click, for a choice of display only.

## Implementation

1. `internal/sourcerev/published.go`: `ReadPublished(ctx, root, vcs, ids)` returns, for each
   commit, the remote's website address and the commit to show, or that no remote has it. Same
   rules as `ReadHistory`: no write, no fetch, no program named by the configuration, IDs checked.
2. `internal/webui/source_links.go`: `GET /api/source-links?project_name=` answers the
   recorded commits' pages. `/api/source-graph` adds those of the commits it draws.
3. `web_app_commit_links.js`: marks each shown commit ID and turns it into a link in place once
   its page is known, so a redraw loses nothing typed; the question; the Settings entries.
4. Contract, `docs/WEB.md`, `docs/ARCHITECTURE.md`, and a release note fragment.

## Validation

- Unit tests with real git and jj repositories: pushed, unpushed, rewritten and then pushed,
  several remotes, a missing commit; a table of remote addresses including credentials.
- A page test of the links, the question, the kept choice, and the tooltips.
- A conformance test of the endpoint and of the static export.
- A look in Chrome.

## Limits

- An SSH host that is an alias in `~/.ssh/config`, or a website on another host or port than
  SSH, gives a wrong address. The viewer can turn such a host's links off.
- A remote whose branches are fetched to somewhere other than `refs/remotes/NAME/` looks as if
  it had no commit.

## As built

- **Departures:** none in the decisions. Two things the plan did not settle:
  - Links have no limit on the number of commits, unlike the graph's 500, so that an old run's page has its
    link too; commands are asked about 500 commits at a time.
  - An attempt that started from a commit no run of the project recorded has its ID without a link.
- **Validation:** passed on macOS: `TestRemoteWebsite`, `TestReadPublishedGit`, `TestReadPublishedJJ`, and the
  `ReadHistory` tests; `TestWebCommitLinksInPage` and the page tests of the source graph and the runs table;
  `TestWebSourceLinksNameTheRemotesPage` and the other conformance tests of sources; `internal/archtest` and
  `internal/web`; the type check. Looked at in Chrome with a git repository that has a GitHub remote and one on an
  unknown host, which showed that a run page's Source, outside `#app`, got no link; fixed and tested. Not run: the
  full test suites, by the user's wish. No link was followed to a real website.
- **Remaining:** none.
