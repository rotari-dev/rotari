# Plan: Web UI Update Check

Created: 2026-12-09
Status: done. Implemented 2026-12-09; see [work-log.md](work-log.md)

## Problem

A person using rotari through `rotari web` has no way to see from the page
that a newer release exists. They find out only by visiting the GitHub
Releases page on their own, so servers left running on shared hosts keep
serving old versions long after fixes ship.

Current state (verified 2026-12-09):

- The Settings menu ends with an About section that shows the serving
  binary's version, as `rotari version` prints it, and its path
  (`aboutSection` in [internal/webui/assets.go](../../internal/webui/assets.go),
  `webui.About` in [internal/webui/options.go](../../internal/webui/options.go),
  filled in [cmd/rotari/web.go](../../cmd/rotari/web.go)).
- Releases are published as GitHub Releases of `rotari-dev/rotari`
  (latest: v0.1.34, 2026-12-02); Python wheels and container images follow
  the same tags.
- Live pages send `connect-src 'self'`
  ([internal/webui/page_policy.go](../../internal/webui/page_policy.go),
  WEB-29), so the browser cannot ask GitHub itself.
- rotari makes no outbound request except configured webhooks.

## Purpose and scope

Let a person ask, from the live Web UI, whether a newer release exists, and
tell them so with a link to it.

### Decided (2026-12-09)

- **Only on request.** A **Check for updates** button in the About section.
  Nothing is fetched when a page opens or on a timer, and no setting turns
  that on. Shared and offline hosts make no unexpected outbound request.
- **Notice only.** The answer says whether a newer release exists and links
  to its release page. rotari does not download, install, or restart
  anything.

### Non-goals

- CLI or Python client update checks (`rotari version` stays offline).
- Release notes in the page; the link leads to them.
- Warning about version skew between the Web server, supervisors, and CLI.
- Automatic or periodic checks.

## Design

### Server

New endpoint `GET /_server/update-check` on the live server, server-wide (not
under a basedir mount, beside `/_server/shutdown`), registered next to the other server routes in
[internal/webui/webui.go](../../internal/webui/webui.go).

- The server requests
  `https://api.github.com/repos/rotari-dev/rotari/releases/latest`
  (drafts and pre-releases excluded by GitHub), with Go's default proxy
  handling (`HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY`), a 10-second timeout,
  and a generic `User-Agent` (`rotari/VERSION`), no credentials.
- It reads only `tag_name` and `html_url`. The tag must look like a release
  version (`vMAJOR.MINOR.PATCH`) and the URL must be an http or https
  URL; anything else is an error, not a result. The response body is read up
  to a fixed limit (1 MiB).
- The answer is cached in memory for 10 minutes, and concurrent requests
  share one fetch, so repeated clicks stay well inside GitHub's
  unauthenticated limit (60 requests an hour per address). Failures are not
  cached.
- Comparison is numeric on the three version parts:

  | Serving binary | Answer |
  |---|---|
  | older than latest | `update_available`, with latest version and URL |
  | same or newer | `up_to_date`, with latest version |
  | `dev` build (no release version) | `unknown_current`: says it is a development build and names the latest release |

- Errors (no network, DNS, proxy refusal, timeout, non-200 status including
  rate limiting, malformed reply) answer with HTTP 502 and a message that
  names the cause. They are never shown as "up to date".
- Read-only servers answer as well: the check changes no state. It needs
  the same access as any other page request (token when one is set).
- Static exports have no button and no endpoint.

Placement: the fetch and comparison live in a small new package
(`internal/updatecheck`), with the GitHub URL and HTTP client injectable so
tests use a local server; `internal/webui` only adds the route and the
button. The current version is already passed in through `webui.About`.

### Page

In the About section, under the version:

- A **Check for updates** button. While waiting it is disabled and reads
  "Checking…".
- Result line, as text (WEB-28):
  - "rotari v0.1.35 is available." with a link **Release notes** opening the
    release page in a new tab (`rel="noopener noreferrer"`).
  - "This is the latest release (v0.1.34)."
  - "This is a development build; the latest release is v0.1.34."
  - "Could not check for updates: CAUSE"
- The result stays until the menu is closed; checking again is allowed.

No CSP change is needed: the page talks only to its own server.

## Contracts and documentation

- New contract **WEB-67**: the live server's update check runs only on
  request, reports a newer release, the latest release, or a development
  build from GitHub's latest release, and answers fetch or validation
  failures as errors; static exports offer none. Conformance test
  `TestWebUpdateCheck` against a local fake release server, reached through
  `ROTARI_UPDATE_CHECK_URL`, with a binary built as a release version
  (`support.BuildReleaseRotari`).
- Status table row in [contracts/README.md](../../contracts/README.md) and
  the note in [contracts/05-web-assets-and-static-export.md](../../contracts/05-web-assets-and-static-export.md)
  or the server/interfaces note, whichever holds the About section.
- User docs: the Settings menu in [docs/WEB.md](../../docs/WEB.md), and a FAQ entry
  ("Does rotari contact the internet?" — only webhooks and this button).

## Tests

- `internal/updatecheck`: version parsing and comparison (older, equal,
  newer, `dev`, dev with commit suffix, malformed tags), URL validation,
  body size limit, timeout, non-200 statuses, caching and single flight,
  failure not cached.
- `internal/webui`: route answers JSON for each outcome and 502 on errors;
  static export page has no button.
- Browser test (the `conformance/05-web` Node/Chrome helper, as the
  `*InBrowser` tests use): clicking the button shows each
  result line and the link, and the link's text stays text.

## Decided during implementation (2026-12-09)

- Every live server offers the button, also with `--host` other than
  loopback (accepted with the plan): anyone who can reach the page can make
  the server ask, at most once in ten minutes once a check succeeds.
- The route is `/_server/update-check`, beside `/_server/shutdown`, not
  `/api/update-check`, since `/api/` routes also answer under each basedir's
  mount.
- `ROTARI_UPDATE_CHECK_URL` is a documented environment variable (listed by
  `rotari env`), not a test-only hook; a value that is not an http or https
  address stops `rotari web` before it serves. Because it may name any
  server, the release page link is accepted when it is an http or https
  address, not only a `https://github.com/` one.
