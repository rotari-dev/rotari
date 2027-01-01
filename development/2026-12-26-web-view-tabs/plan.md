# Plan: Table viewer and apps in tabs of the Web UI

Created: 2026-12-26
Status: done. Implemented; see [Validation](#validation) for what was checked.

## Purpose

The Table viewer and launched apps opened as separate browser tabs, which are hard to
keep together with the run they came from. Show them as tabs inside one Web UI page.

## Decisions

- **An outer page, `/_views/`, with one iframe per tab.** Every rotari link loads a new
  page, so a viewer placed inside a rotari page would be reloaded at each step. In the
  outer page, the rotari page is itself a tab and moves on its own.
- **Entered by the first view opened.** A plain click on a viewer or app link in a
  top-level page goes to the outer page, with that page as its first tab. Nobody who
  opens no view sees it. That one step reloads the page, as any link does.
- **The browser's own ways stay.** Ctrl/Cmd/Shift/middle click open a browser tab, and
  Settings can make that the default.
- **Closing a tab does not stop its app**, as closing a browser tab did not. The page in
  it may ask first (`beforeunload`).
  The `+` menu lists running apps, which can be stopped there, apart from closed tabs,
  which can be opened again or removed. A Table viewer is not an app: nothing of it runs on.
- **A tab's right-click menu** acts on that tab without showing it.
- **Pointing at a tab shows a card** (added 2027-01-01) with its picture and where and when
  it was opened. The picture is the tab's own iframe, scaled down by CSS. A drawn
  screenshot would need a library and cannot be made of a port's page, which is another
  site's; a second iframe would load the page again.
- **Tabs are dragged with pointer events** (added 2027-01-01), which a captured pointer
  keeps coming over the iframes. The rotari page stays first, since it is the page the
  others were opened from. Only the tabs move: an iframe moved in the document would load
  again. Dragging a tab out to a window of its own is not offered; **Open in a new browser
  tab** is there for that.
- **A page in a browser tab comes in by its address** (added 2027-01-01), dropped on the bar
  or pasted in the `+` menu. A browser does not give a page the browser tab dragged over it,
  nor a way to adopt one with its state, so the page loads again and the browser tab stays.
  A button on each page to send itself over (`BroadcastChannel`) was not chosen: apps would
  not have it, and a browser may refuse to close the tab left behind.
- **An app's tab has the app's own icon**, taken from its page, only from this server or a
  `data:` address.
- **Tabs belong to the browser tab** (`sessionStorage`), and the address names the page,
  so a reload restores them. A restored tab loads when first shown.
- **Windows are opened by the outer page**, so that reloading it does not look, to the
  terminal's window, like its page closing.

## Non-goals

- Side-by-side panes. They can be added inside the outer page later.
- A terminal shared by all tabs. It stays in the rotari tab.
- The standalone `rotari tableview`, and static exports other than the published demo.

## The published demo

The demo had the Table viewer as a separate page, `tableview/`, which nothing in it
linked to. `--static-demo` now writes a snapshot of each exported table under
`tableview/N/` and the page of tabs under `_views/`, and the Artifacts view links the
snapshots. The evaluation table with WAV files is an artifact of a demo job. The separate
page and the links to it are removed. The README's web demo link opens Home with that table
in a tab behind it (`show=page`). Both are for the demo only: an ordinary export is
unchanged, and views opened from disk (`file:`) stay browser tabs, as a page there may not
look into another.

The demo also has TensorBoard in a tab, asked for by the user on 2026-12-29.
`scripts/demo_tensorboard.py` runs the real one on sample logs and saves its page and its
answers. A static server gives the `GET` answers from files; a script added to the page
turns its few `POST` requests into `GET`s of recorded files. Only the Time Series page is
recorded, so TensorBoard is started with that plugin alone. The hidden
`--static-demo-apps` copies the recording to `apps/N/` and puts its link on the artifact
it is for, and the README's link opens it as a third tab, so `/_views/` takes several
`open` and `name` pairs. The TensorBoard version is pinned in `pages.yml`, since another
may ask for other data. A drawing of our own in TensorBoard's place was not considered
further: it would not show what launching it gives.

## Validation

Handler and jsdom tests, and `TestViewTabsInBrowser` in headless Chrome. Which of the
built-in apps refuse to be framed was not checked with the real apps; one that does is
reported in the tab, with the link to open it in a browser tab.
