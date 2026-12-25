# Plan: Table viewer and apps in tabs of the Web UI

Created: 2026-12-26
Status: Implemented; see [Validation](#validation) for what was checked.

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
- **An app's tab has the app's own icon**, taken from its page, only from this server or a
  `data:` address.
- **Tabs belong to the browser tab** (`sessionStorage`), and the address names the page,
  so a reload restores them. A restored tab loads when first shown.
- **Windows are opened by the outer page**, so that reloading it does not look, to the
  terminal's window, like its page closing.

## Non-goals

- Side-by-side panes. They can be added inside the outer page later.
- A terminal shared by all tabs. It stays in the rotari tab.
- Static exports and the standalone `rotari tableview`.

## Validation

Handler and jsdom tests, and `TestViewTabsInBrowser` in headless Chrome. Which of the
built-in apps refuse to be framed was not checked with the real apps; one that does is
reported in the tab, with the link to open it in a browser tab.
