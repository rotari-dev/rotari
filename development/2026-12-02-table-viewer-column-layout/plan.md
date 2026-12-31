# Plan: Hide and Reorder a Table Viewer's Columns

Created: 2026-12-02
Status: done. Implemented; see [work-log.md](work-log.md). A drag in a real browser
has not been tried (see Remaining work).
Remaining: a drag in a real browser.
Related: [row navigation](../2026-11-05-table-viewer-row-navigation/plan.md)
(`←` `→` follow the layout), [export rows](../2026-11-05-table-viewer-export-rows/plan.md)
(unchanged by this plan).

## Purpose

A wide table, such as an evaluation manifest with ids, paths, scores, and
notes, puts the columns being compared far apart, and columns that do not
matter for the task take the space. Let a user hide columns and drag the rest
into the order they want, and keep that layout in the URL like the rest of
the view.

## Scope

1. A **Columns** menu in the toolbar lists every column with a checkbox to
   show or hide it, **Show all**, and **Reset** (every column in the file's
   order). The toolbar says how many are hidden.
2. Each column header has a `×` that hides it.
3. Dragging a header moves the column; a mark shows where it will land.
4. The layout is kept in the fragment as `cols`, so a reload or a shared link
   shows it.
5. Everything that walks the columns on screen follows the layout: the header,
   the cells, Describe's rows, `←` `→`, and the panes **Open row** lays out.
6. It works for every source the table shows: delimited files, JSON Lines,
   directory **Files** and **Group by stem**, and static snapshots.

## Non-goals

- Changing **Export rows**. It keeps writing every column in the source's
  order (WEB-31), so JSON Lines keeps its original lines. The user chose this
  on 2026-12-02.
- Hiding or reordering rows. The user asked about columns.
- Column widths, pinning a column, or remembering a layout per file beyond
  the URL.
- Any server or API change. The layout is display only.
- The CLI and the Python client: they have no Table viewer.

## Decisions

The user chose on 2026-12-02:

- **Hide with `×`, restore from Columns.** A header's `×` hides at once; the
  Columns menu brings a column back, or all of them with **Show all**. Hidden
  columns leave no trace in the table itself.
- **Display only.** Export, filters, and sort still see every column.
- **A hidden column does not open with the row.** Its header checkbox is hidden
  with it, so **Open row** opens what the user sees. Panes are laid out in the
  displayed order. `open_cols` keeps its meaning (which columns may open) and
  is not changed by hiding, so showing the column again restores its choice.

Proposed with the plan; the user said to go ahead on 2026-12-02:

- **Fragment form.** `cols=2,0,1` lists the shown columns in displayed order
  by their position in the source; a column not listed is hidden. No `cols`
  means every column in source order. Positions that are not whole numbers,
  repeat, or are past the last column are dropped, as `open_cols` already does
  with values from a shared link.
- **The last shown column cannot be hidden.** Its `×` and checkbox are
  disabled, so the table never has only the `#` column.
- **New columns reset the layout.** A new separator or directory listing makes
  other columns, so `cols` is cleared with filters, sort, and `open_cols`
  (`changeSeparator`, `changeListing`). Turning the header row on or off keeps
  the same columns and keeps the layout.
- **Filters and sort on a hidden column stay.** The filter bar lists every
  column, and a filter on a hidden column keeps applying. The Columns menu
  shows `▲` or `▼` beside a hidden sorted column, so the order is explained.
- **Drag with pointer events, not HTML5 drag and drop.** Pane tabs already use
  HTML5 drag and drop, and panes accept drops; a column must never land in a
  pane. Pointer events also let jsdom tests drive the drag. A press that moves
  less than 4 px is a click, so the sort button still sorts, as a click on an
  audio plot still seeks.
- **Keyboard alternative.** Each entry in the Columns menu has move-up and
  move-down buttons, so the order can be changed without a pointer.
- **`←` `→`** move through the shown columns in displayed order. A framed cell
  in a column that becomes hidden starts again on the row's first shown file,
  as a new current row's frame does.

Settled while implementing:

- **A column shown again** goes before the first shown column that follows it
  in the source, or last. With the source order kept, that is its own place.
- **Reset** joins **Show all**: Show all keeps the shown columns' order, and
  Reset is the only way back to the file's order without dragging.
- **The `×` is drawn by the stylesheet**, with an `aria-label`, so a header's
  text stays the column's name for tests and copying.
- **The menu keeps focus** on the control that moved a column, or the nearest
  one still enabled, so keys can go on moving it. A click outside closes it; a
  click on its own controls, which render it again, does not.

## Approach

All changes are in `internal/webui/assets/table_view.js` and
`table_view.css`, plus tests and documents.

1. Add `view.cols` (array of positions or `null`), read and written in
   `readView` / `writeView`, cleared where `openCols` is cleared.
2. Add one function, `shownColumns()`, that returns the positions to show in
   order from `view.cols` and the current `rows.columns`. `renderTable`,
   `describeHead`, `moveColumn`, `markCurrentRow`, and `rowOpenFiles` use it
   in place of `rows.columns.map((_, index) => index)`. Cells keep
   `data-column` set to the source position, so filters, sort, and row files
   are unchanged.
3. `renderTable` adds the `×` to each header and the pointer handlers for
   dragging; a drop rewrites `view.cols`, calls `writeView`, and re-renders.
4. `renderToolbar` adds the Columns menu (a `<details>` popover, like other
   toolbar menus if one exists, otherwise a button and a list).
5. `colSpan` of the empty-table and Describe notice rows uses the shown count.

## Tests and validation

- `internal/webui/table_view_test.go`, in jsdom: hide by `×`, restore from
  Columns and **Show all**, last column cannot be hidden, drag reorders and a
  short press still sorts, `cols` round-trips through the fragment and a bad
  value is dropped, separator change clears it, `←` `→` skip hidden columns,
  Describe follows, **Open row** skips hidden columns and lays out panes in
  displayed order, a directory listing and a static snapshot both work.
- Export still writes every column in source order with a layout set (a check
  added to the existing export link test).
- Conformance: a new contract, WEB-66, for the layout's promises (hidden and
  reordered for display, kept in the URL, followed by `←` `→`, Describe, and
  **Open row**, not by export or filters), with a jsdom test in
  `conformance/05-web/table_view_columns_test.go`, and the status table in
  `contracts/README.md` updated.
- Chrome: one real drag in the browser test suite, since jsdom does not lay
  out the headers. Run per the local toolchain notes; say so if it cannot run.
- Documents: the **Viewing tables** list in `docs/WEB.md` (hide, drag, Columns
  menu, export writes every column).

## Remaining work

- Try a header drag, the drop mark, and the `×` on hover in a real browser.
  jsdom lays nothing out, so the tests set header boxes themselves, and no
  Chrome test was added: none runs on this machine.
