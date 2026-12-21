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
