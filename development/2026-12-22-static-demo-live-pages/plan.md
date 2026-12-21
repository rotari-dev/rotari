# Live-only pages in the static web demo

Created 2026-12-22.

## Purpose

The published demo (`scripts/generate-static-web.sh`, deployed by
`.github/workflows/pages.yml`) is a `rotari web --static-dir` export. Most of
what the Web UI gained recently is computed by the live server, so the demo
does not show it. The user wants visitors to get a feel for these pages;
exact behavior for every choice is not needed.

The demo's data was extended first (commit 3e146251: an active run with a
Waiting card, an interrupted run, smoke runs, a missing-write warning). This
plan covers the pages that need the server.

## What the static export lacks

The static fetch shim (`assets/web_static_bootstrap.js`) answers `state`,
`activity`, `log`, `report`, `config`, `config-targets`, `artifacts`,
`artifact-*`, `output-word-cloud`, and `launchers`. Every other request gets
`403`, and the sidebar hides Home, History search, and Usage when
`rewriteStaticLinks` exists. Read-only `GET` endpoints the pages call
that get no answer:

| Endpoint | What goes missing |
| --- | --- |
| `/api/server`, `/api/basedirs`, `/api/projects` | Home |
| `/api/usage`, `/api/project` | Usage page, run-page usage link target |
| `/api/queue-estimates` | duration estimates on the queue |
| `/api/history-search`, `-options`, `-diagnoses` | History search |
| `/api/stickies` | stickies (an export has none) |
| `/api/notifications`, `/api/notification-config` | the inbox |
| `/api/run` | not needed: the static state already has every run in full |
| `/api/log-links` | links in logs (not recorded; a POST) |

Writes (job control, resubmit, recover, config saves, terminal, launching)
stay out of scope: they would need simulated results (option C of the
discussion, not chosen).

## Approach: record the live server's answers at export time

1. **Record.** During the export, call the read-only live handler in process
   (`AllowControl: false`, `httptest`) for a fixed list of requests, and keep
   each answer (status, content type, body) under a key built from the
   `/api/` path and the query sorted by name, without the parameters a page
   computes from the time (`from`, `to`) or `refresh`. The list is built from the exported state: one entry
   per page view the JS makes on first load (Home, Usage with its default
   choices and each project and run, each queue's estimates, the inbox, all
   stickies), plus a few chosen alternatives (Usage over 7 and 90 days, and
   by job name or run ID).
2. **Replay.** The shim looks a request up in the recordings before its
   current fallthrough. A `GET` that was not recorded answers `404` with
   "Not recorded in this demo; the rotari web server answers this.", so a page
   says why instead of showing a wrong answer. Writes keep the read-only
   `403`.
3. **Pages.** A demo is laid out as the live server is: Home at the root,
   All projects at `projects/`, and Usage at `usage/`. The Home and Usage
   links, project and run Usage links, estimates, stickies, and the inbox
   show when the page has recordings (`staticWithoutServer` in
   `web_app_core.js`). `staticRootPath` learns `projects` and `usage` as it
   knows `search` and `activity`.
4. **Demo data.** The generator adds stickies on Home (also sent to the
   inbox), a project, and a run; the runs' own notifications fill the inbox.
   It uses a master directory of its own, so neither the demo's runs nor its
   state directory are registered with the user's.

Recording through the real handlers keeps the demo in step with the server:
a page that changes its API changes its recording, and nothing is
hand-written.

## Decisions

- **D1: how the recordings are switched on.** The user chose (a) on
  2026-12-22.
  - *(a) Demo-only, hidden option (chosen).* A `--static-demo` flag on
    `rotari web`, accepted only with `--static-dir`, left out of `--help`,
    the CLI reference, and the Python client. It is defined on the flag set
    only, without an entry in `cliCommandSpecs`, which help, the schema,
    completion, config, and the environment all come from, so no hidden-flag
    support was needed. No contract, user-document, or release-note change,
    because `--static-dir` behaves as before.
  - *(b) Part of every static export.* `--static-dir` always records these
    pages. Users sharing a snapshot gain Home, Usage, and estimates too, but
    History search with only fixed example queries makes little sense for
    them, and the export grows. Needs WEB contract, `docs/WEB.md` (Static
    export), release note, and conformance updates.
- **D2.** Unrecorded requests fail visibly (`404` with the reason), never
  with an empty success, per AGENTS.md.
- **D3.** Recordings use the same redaction as the rest of the export
  (config redaction, no notification `argv` or Webhook URL; NOT-11).

## Validation

- Go test: an export with recordings answers each listed request with the
  live handler's body, and a write still gets `403`.
- jsdom test (as `conformance/05-web/static_pages_test.go` renders pages):
  Home, Usage, History search, a queue with estimates, and an interrupted
  run page render their content from the recordings, and loading them
  makes no request that falls through to "not recorded".
- Run `scripts/generate-static-web.sh` and render the new pages.
- `scripts/check.sh` (Go, JS typecheck).

- **D4.** History search is not recorded: it is a free-form query builder,
  and answering only fixed example searches needs example-search UI of its
  own. Its sidebar link stays hidden in the demo. Possible follow-up.
- **D5.** The recordings are written once, to `static-recorded.js` at the
  export root, which each page loads by a relative `<script src>`: the rest
  of the bootstrap is inlined into every page (1.8 MB each in the demo), and
  the recordings (about 1.3 MB) would double that.
- **D6.** The demo's root is Home and All projects is `projects/`, as on the
  live server; a plain export keeps All projects at its root.

## Status

Implemented: `--static-demo`, `internal/webui/static_demo.go`, the shim and
page gates, the generator's stickies and own master directory. Remaining:
History search (D4).
