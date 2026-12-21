# Work log: Recent jobs across state directories, chosen by state

## 2026-12-21 23:36 +09:00 — `c8d22f57` Make Recent jobs one page across state directories, chosen by state

- **Change:** `internal/joblist` gained `CollectAcross` (every given state
  directory, an unreadable one returned as a `Problem` while the rest is
  listed), `StateGroup` / `ParseGroups` / `Select` (state groups running,
  failed, succeeded, other, with `--failed` and the like still decided by
  `jobfilter.Filter.Selects`), and `AnnotateFailures` (a failed row's cause
  from `runlineage.Failure`, and its job followed through the project's
  later runs in `runview.RunsByStart` order with `runlineage.Latest`).
  `rotari jobs` uses them instead of its own `collectJobsAcrossBaseDirs` and
  `filterJobs`, and gained `--show GROUPS`, `failure_cause` / `followup` in
  `--json`, and CAUSE / SINCE in a table of failed jobs alone (CLI-56). The
  Web Recent jobs page (`serveRecentJobs`, `jobs_page.go`) lists every
  registered state directory or one (`basedir`), state groups (`show`),
  failed jobs grouped by cause (`group=cause`), Cause and Since columns,
  problems above the table, and the equivalent `rotari jobs` command; the
  range bar draws the chosen state directories' runs and keeps the choices
  (WEB-93, WEB-23 updated). Recent jobs moved to the sidebar's Views, both
  in the server-rendered page and the application sidebar; per-basedir
  links were removed and `/_basedir/ID/jobs/` redirects to
  `/jobs/?basedir=ID`; Home links to the page with that directory chosen.
  Docs: WEB.md, INSPECT.md, ARCHITECTURE.md, generated CLI reference, Python
  API and CLI schema, golden schema; release note.
- **Reason:** the user's decisions D1–D6 on 2026-12-21, and their later
  request to drop the per-state-directory Recent jobs pages and keep the
  dragged range bar on the one page.
- **Plan impact:** all of D1–D6 implemented. D4 took a new option, `--show`,
  because `--running --failed` narrow together and cannot express "running
  or failed". A carried failure counts as still failing, not failed again.
  The shelved Failures draft (`rotari-web-failures`) is superseded; its
  follow-up rule and start-order fix carried over.
- **Validation:** `scripts/check.sh` (vet, Web type check, release
  notes, all Go packages including conformance, and `go test -race`)
  passed before the rebase onto `ddadcc10`; an earlier run had failed only
  on the golden CLI schema, updated for `--show`. After the rebase, the
  joblist, archtest, conformance root, `cmd/rotari`, Web package, and the
  Recent jobs, `jobs`, and flag-pair conformance tests passed again. New
  tests: `TestAnnotateFailuresGivesCauseAndFollowup` (start order, carried,
  unreadable run), `TestCollectAcrossReportsUnreadableBaseDir`,
  `TestSelectByStateGroup`, `TestParseJobsFilter`,
  `TestJobsPageAcrossBasedirsShowsCauseAndFollowup`,
  `TestJobsFiltersInBrowser`, and the conformance tests
  `TestJobsShowsStateGroupsAndFailureCauses` and
  `TestRecentJobsListsEveryBasedirByState`, which caught the default
  window failing on an unreadable state directory. A live server on a
  scratch master directory with two state directories served the page,
  the cause groups, and the redirect as expected. The page was not looked
  at in a real browser.
- **Remaining:** sticky notes left on a state directory's own `jobs` page
  are no longer shown on a page (recorded in `development/ISSUES.md`).
  Follow-ups load every later run of a project with a failed row, which
  can be slow for a failure far back in a busy project; not measured.

## 2026-12-22 04:32 +09:00 — `abec2bcc` Read run summary heads without their results, and state directories concurrently

- **Change:** `state.LoadRunSummaryHead` streams the summary and stops
  before its `results`, which `RunSummary` writes last
  (`TestRunSummaryWritesResultsLast` pins the order); `CollectAcross` reads
  the state directories concurrently.
- **Reason:** the user found Recent jobs spinning with nothing shown on
  their state (49 state directories). A CPU profile showed JSON decoding
  of `summary.json` files of 2–10 MB, from 13-job runs whose results list
  366 written-file overlaps each.
- **Plan impact:** none to the decisions; the listing's cost moved off run
  heads. The summaries' size is a separate issue, in `development/ISSUES.md`.
- **Validation:** on that state, `rotari jobs` went from 4.2 s to 1.2 s and
  `/jobs/` from 5.4 s to 2.0 s (4.3 MB of HTML for 1,170 rows remains).
  State, joblist, runlist, usage, jobstatus, runwatch, runview, `cmd/rotari`,
  Web package, conformance root, and 03-interfaces passed; no full
  `scripts/check.sh` for this commit alone (it ran with the next one).
- **Remaining:** runs inside the window still decode their full summaries,
  as `AnnotateFailures` does again through `runview.LoadRun`.

## 2026-12-22 05:12 +09:00 — `fa9b9451` Give Recent jobs an icon, show basedir icons in its picker, and list projects under each basedir

- **Change:** Recent jobs has an icon among the Views. Its state directory
  choice is a menu of radio buttons showing each state directory's icon,
  closed by Escape or a click outside. The sidebar's basedir entries list
  their projects directly; the All projects row under each is gone, and the
  basedir row carries that page's sticky dot and terminal-shell mark. The
  root project list of a page without registered basedirs keeps its row.
- **Reason:** the user's requests on 2026-12-22: an icon for Recent jobs,
  basedir icons in its dropdown (a native select cannot show them), and no
  All projects row, since the basedir's own link opens that page.
- **Plan impact:** none to D1–D6; the WEB-23-area sidebar note in contract 05
  now describes the flat list.
- **Validation:** `scripts/check.sh` failed twice only on the known
  `TestRemoveRacingClaimsNeverClaimsTwice` flake (2 of 10 runs fail on
  `f4f6bf26` too); every other step passed, and `go test -race ./...`,
  run separately, passed. After rebasing onto `6d16b748`, the Web package
  and 05-web conformance passed again. A scratch server on the user's state
  served the picker with icons; not looked at in a real browser.
- **Remaining:** none.

## 2026-12-22 06:23 +09:00 — `72e7ab03` Open Recent jobs at once and load its rows after it, without the rotari jobs line

- **Change:** the live page answers without its rows, showing the shared
  loading mark where they go, and fetches them from `/jobs/rows` with the
  same query (the rows alone; the same 400s); a failure says why in their
  place, and the terminal panel adds its send buttons when they arrive
  (`rotari-jobs-rows`). A static export keeps its rows in the page. The
  `.page-loading` styles moved to `web_shell.css`, which both page kinds
  load. The "In a terminal: rotari jobs …" line is gone, with `jobsCommand`.
- **Reason:** the user saw the terminal panel vanish and come back on
  opening the page: the old page stayed for the ~2 s the rows took, and
  the new one had no panel until it finished parsing. They suggested the
  loading mark the other pages show, and asked to drop the command line.
  Starting the panel early from a mid-page event was tried first and
  dropped for this.
- **Plan impact:** WEB-93 now says the page loads its rows from
  `/jobs/rows`; conformance reads them through `support.Env.RecentJobs`.
- **Validation:** on the user's state the page answers in 0.18 s and its
  rows in 1.8 s. `scripts/check.sh` passed in full; after rebasing onto
  `26be05e0` the Web package and 05-web passed again, and after the
  rebase onto `f3438159` (run-page cancel changes) the build and the Web
  jobs, sidebar, and cancel tests. New `TestJobsPageLoadsItsRowsInBrowser`.
  Not looked at in a real browser.
- **Remaining:** the page frame is still about 1 MB with 49 state
  directories' sidebar entries.
