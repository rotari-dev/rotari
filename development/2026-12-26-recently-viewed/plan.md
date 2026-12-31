# Plan: Recently viewed pages in the Web UI's sidebar

Created: 2026-12-26
Status: done. Implemented.

## Purpose

After opening History search, Usage, or another page, the sidebar no longer shows the
run that was open. Getting back takes the browser's Back or the basedir, project, and
run in turn. List the pages last opened, so the previous run is one click away.

## Decisions

- **In the sidebar, not a page of its own.** A separate page would add a step to the
  one thing it is for.
- **Project and run pages only.** The others always have a link under Views.
- **The page shown is left out**, so the first entry is always the previous one.
- **Named Recently viewed**, since Recent jobs lists what ran, not what was looked at.
- **Kept in the browser's `localStorage`.** What someone looked at is not shown to others
  who use the server, and the server needs no new state. It is lost with another
  address or port, which is acceptable for a short history.
- **Only basedirs the page lists.** Servers forwarded to the same local port share the
  storage; a link into a basedir this one does not have would not work.

## Non-goals

- Bookmarks (pinned pages). They must outlast a change of address, so they probably
  belong on the server, which raises who sees them, read-only servers, and removed runs.
  Decided separately, once this has been used.
- Static exports.
