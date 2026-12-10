# Plan: Put a sticky note from the CLI

Created: 2026-12-11 (written after the implementation; see
[work-log.md](work-log.md))
Status: Implemented

Follows [Sticky notes](../2026-11-18-sticky-notes/plan.md), which made
stickies a Web UI feature that the CLI can only read (`rotari stickies`,
WEB-62).

## Problem

An agent (or a script) running rotari often has something to tell the person
who will open the Web UI next: "lr lowered after divergence, resubmitted",
"run 3 is a smoke test, ignore it". Run notes (`rotari note`) are part of a
run's history and need an attempt ID; stickies are the right place for loose
remarks on a page, but nothing outside a browser can put one.

There is also a data-loss issue that any second writer exposes: a Web save
(`POST /api/stickies`) replaces the page's whole note list with the browser's
copy, so a note written by anyone else after the browser loaded the page is
dropped silently at the next drag, edit, or colour change.

## Decisions

1. **Command name `rotari sticky [--page PAGE] TEXT`.** Plural nouns list
   (`runs`, `jobs`, `projects`, `stickies`) and the singular `note` writes, so
   the writer is the singular `sticky`, and `stickies` stays read-only and
   unchanged. `rotari stickies add` was rejected: it makes the reader and the
   writer asymmetric (a bare noun lists, a subcommand writes).
2. **Page defaults to `/`** (the home page); `--page` takes the Web UI page
   key (`/`, `jobs`, `project/NAME`, `project/NAME/run/RUN_ID`). Keys stay
   arbitrary strings, as in the original plan. Multiple TEXT arguments are
   joined with spaces; empty text and an empty `--page` are errors.
3. **The CLI only appends.** It never edits, moves, or deletes; a person does
   that in the browser. The note gets a random ID, the next colour in
   rotation, a staggered position near the top left, and `created_at`.
4. **Web saves keep notes the browser has not seen.** A save may carry
   `seen`, the IDs the browser loaded or created on that page. Stored notes
   that are neither in `notes` nor in `seen` are kept (after the browser's
   notes). Without `seen` the request replaces the page as before, so old
   clients and WEB-62 behaviour are unchanged. The response returns the saved
   page, and the browser shows notes that arrived; there is no polling, so a
   note put while the page is open appears at the next save or reload.
5. **Agents are told about it** in the agent guide as a way to leave
   information for a person, next to `rotari note`.

## Non-goals

- Editing or deleting stickies from the CLI.
- Live updates of an open page.
- Promoting a sticky to a run note.

## Implementation

- `internal/stickies`: `Add` and `SaveSeen` on a shared locked
  read-validate-write helper used by `Save`.
- `internal/webui`: `seen` on `POST /api/stickies`; the response carries the
  saved notes. `web_app_stickies.js` tracks seen IDs per page and sends them.
- `cmd/rotari`: `sticky` spec and `cmdSticky`; the `stickies --page` help
  example corrected from `projects/NAME` to the real page keys.
- Contract WEB-68, conformance test, golden help/schema, flag-pair
  inventory, generated Python CLI, CLI reference, `docs/WEB.md`,
  `docs/ARCHITECTURE.md`, agent guide.

## Tests and validation

- Unit: `Add` keeps existing notes and rejects empty text; `SaveSeen` keeps
  unseen notes; the API keeps unseen notes; jsdom test that the browser keeps
  and shows a note added elsewhere.
- Conformance WEB-68: a note put by `rotari sticky` survives a Web save that
  sends `seen`, and `rotari stickies` lists it.
- `go test ./conformance`, the affected packages, `npm run typecheck`, the
  docs sync checks, and `scripts/check.sh`.

## Status

Implemented; see [work-log.md](work-log.md) for the commit and validation.
