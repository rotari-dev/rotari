# Work log: Table viewer and apps in tabs of the Web UI

## 2026-12-26 05:46 (c85e1dc5b): the page of tabs

- **Change:** `/_views/` in `internal/webui` (`view_tabs.*`, `web_views.js`), the
  Settings choice, links to viewers and apps, the terminal window's opener, the login
  page's framing, WEB-98 with its tests, and the documents.
- **Reason:** viewers and apps opened as separate browser tabs, away from their run.
- **Plan impact:** all of the plan. After the user tried it, tabs got borders, a hover
  colour, and icons, and the `+` menu got **Stop**.
- **Validation:** `go vet`, the type check, pre-commit on the changed files, and the full
  Go tests, with and without `-race`, with Chrome for the browser tests: all passed. The
  look was checked in screenshots, light and dark, with stand-in apps.
- **Remaining:** the real apps (TensorBoard, Jupyter, and the others) were not tried in a
  tab, for framing or for their icons.

## 2026-12-26 06:02 (5b6db8098): the `+` menu

- **Change:** empty parts are left out, the headings are shorter, and closed tabs can be
  removed, one or all.
- **Reason:** with no app running, the user could not tell what "Running apps" meant or
  whether a closed Table viewer belonged there.
- **Plan impact:** the decision on closing a tab says what the menu lists.
- **Validation:** `internal/webui`, `cmd/rotari`, `conformance`, `conformance/05-web`,
  `archtest`, and `doclinks` passed.
- **Remaining:** none.

## 2026-12-26 06:18 (4b7130eda): a right-click menu

- **Change:** a menu for each tab: reload, open in a browser tab, stop the app with or
  without closing the tab, and close it, the others, or those to its right.
- **Reason:** the user asked for one.
- **Plan impact:** one new decision.
- **Validation:** the same packages passed, the two large ones in parts run at the same
  time. One part reached its ten-minute limit because
  `TestStoredValuesStayTextInBrowser` alone took 555 s; the seven tests it had not
  finished passed when run again. Three tests of real apps were skipped, as they need the
  apps installed.
- **Remaining:** no test opens the menu with the keyboard's menu key or moves in it with
  the arrow keys.

## 2026-12-26 07:34 (a62913733): the published demo in tabs

- **Change:** `--static-demo` writes `_views/` and a Table viewer snapshot of each
  exported table; `web_views.js` and `view_tabs.js` work below a directory of a server;
  the generator makes the evaluation table an artifact of a demo job and turns
  `tableview/` into a link (`scripts/demo_tableview_link.py`).
- **Reason:** the user asked for the Table viewer demo to be a tab of the web demo, as one.
- **Plan impact:** the published demo is no longer a non-goal.
- **Validation:** `TestStaticDemoOpensTablesInTabs` and the related tests of
  `internal/webui` and `conformance/05-web` passed. The generated demo, served under
  `/rotari/`, was used in Chrome: the former address, a table opened from Artifacts, and
  moving to Home with the table left open.
- **Remaining:** the demo on GitHub Pages changes with the next push to it, and was not
  checked there.

## 2026-12-26 08:20 (80e9ebcba): no separate Table viewer demo

- **Change:** the page at `tableview/`, its script, the README badge, and the guide's link
  are removed; the guide says where the web demo has a table.
- **Reason:** the user no longer wants the separate page.
- **Plan impact:** the former address is not kept.
- **Validation:** the demo was generated again and has the snapshots but no page at
  `tableview/`; `doclinks` and the README check passed.
- **Remaining:** links to the former address in published versions no longer work.
