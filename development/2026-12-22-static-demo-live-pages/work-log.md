# Work log: live-only pages in the static web demo

## 2026-12-22 06:39 +0900 — 3e1462510: demo states for the run pages

- **Change:** `scripts/generate-static-web.sh` adds an active run
  (`nightly`: three array tasks held by `--local-concurrency 2`, one job
  waiting on a dependency), an interrupted run (`resume`: its coordinator
  and jobs killed with `SIGKILL`), a failing then passing smoke run with
  `--then-run` (`eval`), and a run-level `--expect-written` warning on the
  `artifacts` run. An exit trap cancels the active run, waits for its
  coordinator, and kills what is left of the interrupted one before the work
  directory goes.
- **Reason:** option A of the discussion: the demo had only finished runs,
  so the Waiting card, a running run's controls, Recover…, smoke verdicts,
  and missing-write warnings never appeared.
- **Plan impact:** prerequisite of this plan; it gives the recordings an
  active and an interrupted run to show.
- **Validation:** the generator ran to exit 0 repeatedly, with a kept and a
  temporary work directory, with no `sleep 600` left behind; the run pages
  rendered in jsdom showed the Waiting card (`3 rotari limit · 1
  dependency`, `local 2/2 slots`), smoke `FAIL … wrote nothing matching:
  results/scores.csv` and `PASS`, `⚠ wrote nothing matching:
  results/eval.csv`, and the interrupted run with its `rotari continue`
  commands on the project page.
- **Remaining:** the run then still registered its state directory in the
  user's master directory; fixed in the next entry.

## 2026-12-22 07:44 +0900 — 9ed57c44b: recorded live pages

- **Change:** `internal/webui/static_demo.go` (request list, recording
  through the read-only `baseHandler`, keys, `static-recorded.js`),
  `generateStaticWeb` (records before replacing the export, writes each page
  through `writePage`, demo pages `projects/` and `usage/`),
  `Options.StaticDemo`; `web_static_bootstrap.js` (lookup, stickies by page,
  404 for unrecorded reads, `staticRootPath`); gates in `web_app_core.js`
  (`staticWithoutServer`), `web_app_usage.js`, `web_app_notifications.js`,
  `web_app_stickies.js`; `web_globals.d.ts`; the hidden
  `rotari web --static-demo` in `cmd/rotari/web.go`, which also opens the
  master directory's notification log; the generator uses it, adds three
  stickies, and sets `ROTARI_MASTERDIR` to its work directory.
  `docs/ARCHITECTURE.md` and `scripts/README.md` describe it.
- **Reason:** option B, with D1 (a) chosen by the user.
- **Plan impact:** D1 decided; D4 (History search deferred), D5 (one
  recordings file), and D6 (live layout) recorded.
- **Validation:** `scripts/check.sh` (vet, typecheck, release notes,
  `go test`, `go test -race`) passed before the rebase onto `main`; after
  it, `go vet`, `tsc`, and `go test` of `internal/webui`, `cmd/rotari`, and
  `conformance/05-web` passed. New tests: `TestStaticDemoRecordsLivePages`,
  `TestStaticDemoFailsWhenARecordingFails`, `TestStaticRecordingKey`,
  `TestStaticDemoPagesInBrowser`, `TestWebStaticDemoFlag`. The first full
  check found that the Recent jobs page and notification tests load
  `web_app_stickies.js` and `web_app_notifications.js` without
  `web_app_core.js`; those files now check for themselves. The generator ran
  to exit 0 and left the user's basedir registry unchanged (49 entries);
  Home, All projects, Usage, a queue with estimates, and run pages rendered
  in jsdom with no failed request.
- **Remaining:** History search (D4). Usage shows 0.0 h for the demo's
  seconds-long jobs.

## 2026-12-22 12:14 +0900 — 4691506c6: Recent jobs page Views in a demo

- **Change:** `jobsView.demo`, set by `generateStaticWeb` for a demo; a
  demo's Recent jobs page links Home at the export's root, shows Usage
  (`__ROTARI_JOBS_USAGE__` in `jobs_template.html`), and links All projects
  at `projects/` from the sidebar and the basedir crumb.
  `TestStaticDemoRecordsLivePages` leaves `computed_at` out of its usage
  comparison.
- **Reason:** the user found that opening Recent jobs in the demo dropped
  Home and Usage from the sidebar. The server writes that page whole, so the
  sidebar gates of `web_app_core.js` never reached it. The usage comparison
  failed once in a full `go test ./internal/webui/` when the recording and
  the comparison fell in different seconds.
- **Plan impact:** none; D6 (live layout) now covers Recent jobs too.
- **Validation:** `TestStaticDemoPagesInBrowser` checks the demo's Recent
  jobs Views; `TestStaticDemoRecordsLivePages` checks that a plain export's
  page links neither. `go test ./internal/webui/` passed (the failing first
  run is the comparison above), the demo tests passed three times in a row,
  and `go vet`, `tsc`, and `go test` of `conformance/05-web` and
  `cmd/rotari` (`Web|Jobs|Static`) passed.
- **Remaining:** History search (D4).

## 2026-12-23 14:10 +0900 — e63b71bbc: example History searches (D4)

- **Change:** `staticDemoSearch`, `readStaticDemoSearches`,
  `recordStaticDemoSearch`, and `staticRecordingBodyKey` in
  `internal/webui/static_demo.go`; `Options.StaticDemoSearches` and the
  hidden `rotari web --static-demo-searches`; the recordings file also sets
  `window.__ROTARI_STATIC_SEARCH_EXAMPLES__`. The shim answers a History
  search POST from the recordings by `staticRecordingBodyKey`, and an
  unrecorded one with "Not recorded in this demo". `web_app_search.js` has
  `staticWithoutSearch`, the example buttons, and `historySearchFillForm`;
  the app's and Recent jobs' sidebars show History search in a demo with
  examples. The generator writes four examples: failed jobs, exit code 137,
  failed large-model sweep members, and a fuzzy run-name search.
- **Reason:** the user asked for History search in the demo and chose
  recorded example searches (2026-12-23).
- **Plan impact:** D4 decided and rewritten; Status updated.
- **Validation:** `scripts/check.sh` passed. New tests:
  `TestStaticRecordingBodyKey`, `TestStaticDemoRecordsExampleSearches`
  (two recorded pages of 51 runs), `TestStaticDemoRejectsExampleSearches`,
  the History search part of `TestStaticDemoPagesInBrowser` (a word with
  `<&>`, so the Go and JS keys must agree; leaving the JS key unsorted fails
  it), and the `--static-demo-searches` cases of `TestWebStaticDemoFlag`.
  The generator ran to exit 0 with the user's basedir registry unchanged;
  in jsdom each example gave 13, 1, 6, and 3 results with no failed
  request. A first generator run failed on an example that found nothing,
  as intended; its job-ID word was replaced by a job-name word.
- **Remaining:** none.

## 2026-12-23 17:37 +0900 — 7a690a7a2: Static demo banner (D7)

- **Change:** `staticDemoBanner` in `internal/webui/assets.go` fills the new
  `__ROTARI_DEMO_BANNER__` slot at the top of the body of `web_template.html`
  (from `livePage.demo`, set by the export when `--static-demo` is given)
  and `jobs_template.html` (from `jobsView.demo`). `web_shell.css` keeps
  the strip sticky at the top and moves the sticky sidebar (wider than
  760px) and topbar below it. `webHTMLWithStaticBootstrap` was removed; the
  export calls `webPage` directly.
- **Reason:** the user asked that the demo say plainly that it is one, and
  chose a strip across the top over a sidebar badge (2026-12-23).
- **Plan impact:** D7 added; Status updated.
- **Validation:** `scripts/check.sh` passed before the rebases onto
  f6f6a78d7 and f131b159d (a plan-only change); `TestStaticDemo|TestWebStatic`
  passed after the first.
  `TestStaticDemoRecordsLivePages` now checks that each demo page, Recent
  jobs included, opens its body with the banner and that no plain-export
  page has it; dropping the slot from `jobs_template.html` fails it. The
  layout was not checked in a browser: no Chrome here.
- **Remaining:** look at the banner on the deployed demo.
