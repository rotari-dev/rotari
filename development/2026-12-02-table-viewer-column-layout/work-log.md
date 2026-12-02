# Work History: Hide and Reorder a Table Viewer's Columns

See [plan.md](plan.md) for current scope and status.

## Column layout

**Commits:** 2026-12-02 12:55:30 `4140cbc6`.

**Change:** `internal/webui/assets/table_view.js` adds `view.cols`, kept in
the fragment as `cols` and cleared with `open_cols` on a new separator or
listing, and `shownColumns()`, which `renderTable`, `describeHead`,
`firstFileColumn`, `markCurrentRow`, `moveColumn`, and `rowOpenFiles` now use
in place of every column. Headers get a `×` (drawn by `table_view.css`) and a
pointer-event drag with a drop mark; the toolbars of delimited, JSON Lines,
and directory sources get a **Columns** menu with show/hide boxes, move
earlier/later buttons, **Show all**, and **Reset**. Added contract WEB-66 and
`conformance/05-web/table_view_columns_test.go`, the jsdom test
`TestTableViewArrangesColumnsInBrowser`, a layout check in
`TestStaticTableViewInBrowser`, a **Columns** item in `docs/WEB.md`, and a
WEB-30 note that the frame starts on the first shown file.

**Reason:** The user asked for a way to hide and reorder columns, by dragging,
and chose on 2026-12-02: `×` plus a Columns menu, display only, and hidden
columns not opening with **Open row**.

**Plan impact:** All of the plan's scope is in. Settled while implementing:
**Reset** alongside **Show all**; a column shown again goes before the first
shown column that follows it in the source; a hidden framed column restarts on
the row's first shown file rather than the nearest column; the menu keeps focus
on the control used and ignores its own re-rendered clicks when closing on an
outside click (a check that fails without that fix was confirmed).
`TestStaticTableViewInBrowser` required every toolbar input in a snapshot to be
disabled; it now exempts the Columns menu, since the layout is display only and
works in snapshots, and checks that it does.

**Validation:** In a separate workspace: `go vet ./...` and `tsc` passed;
Prettier 3.9.8 (the repo pins v4.0.0-alpha.8 through pre-commit, which is not
installed here) and `gofmt` were run on the changed files. `go test ./...` and
`go test -race ./...`, confined to 8 CPUs at nice 19 with a load average near
50, passed except `conformance/03-interfaces`, `pairedits`, and
`pairjobcontrol` timing out at 10 minutes and `TestWebRecordsInterruptedRunsOnce`
failing its temp-directory cleanup; all of `conformance/03-interfaces/...`
then passed alone and the web test passed three times alone (recorded in
`ISSUES.md`). `TestContractStatus` passed. `scripts/check.sh` and `pre-commit`
did not run, since npm and pre-commit do not work on this machine. No real
browser was used.

**Remaining:** Trying a header drag, the drop mark, and the hover `×` in a real
browser.
