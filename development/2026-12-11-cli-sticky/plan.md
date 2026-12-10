# Plan: Put a sticky note from the CLI

Created: 2026-12-11, **after implementation**. This records the decisions of
the work; it was not a plan approved before coding. The command names
(decision 1) and the defaults of `add` and `list` (decisions 2 and 3) were
confirmed with the user after a first version had been committed.
Status: implemented locally, not released. See the [work log](work-log.md)
for what was actually tested.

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

1. **Commands `rotari stickies list` and `rotari stickies add [-p NAME]
   [--page PAGE] TEXT`**, subcommands of one command as `rotari server status|list|shutdown`
   are, so reading and writing are spelled alike. `rotari stickies` without a
   subcommand prints its usage and exits 1, as `rotari server` does; this
   changes the bare `rotari stickies` of WEB-62, which listed. Rejected:
   - bare `rotari stickies` to list and `rotari stickies add` to write: the
     reader and the writer have different shapes;
   - `rotari sticky TEXT` to write beside `rotari stickies` to read (after
     `note` writes, `runs` lists): one letter apart, the two are easy to
     confuse. This was implemented first (`7c86f87b`) and replaced.
   The flags are the command's, shared by both subcommands; `--search` and
   `--json` are refused by `add`, and `-p` by `list`.
2. **`add` puts the note on the project's page by default.** Without
   `--page`, the page is `project/NAME` when a project name is given by `-p`,
   `ROTARI_PROJECT_NAME`, or a config, and `/` (the home page) otherwise. An
   agent works in a project, and a note on the home page is missed by the
   person looking at that project. The basedir's only project is not guessed,
   unlike `ResolveProjectName`: a note on a guessed page is worse than one on
   the home page. `--page` takes any Web UI page key (`/`, `jobs`,
   `project/NAME`, `project/NAME/run/RUN_ID`); keys stay arbitrary strings, as
   in the original plan. Multiple TEXT arguments are joined with spaces; empty
   text, an empty `--page`, and an invalid project name are errors.
3. **`list` reads one basedir**, resolved like other commands (`--basedir`,
   `ROTARI_BASEDIR`, workspace config, `./.rotari-state`, the XDG/home state
   directory), and prints every page's notes, or one page's with `--page`.
   It does not gather the notes of every known basedir as `runs` and `jobs`
   do, and has no output limit; the store bounds it (100 notes a page, 1000
   pages, 4000 characters a note).
4. **The CLI only appends.** It never edits, moves, or deletes; a person does
   that in the browser. The note gets a random ID, the next colour in
   rotation, a staggered position near the top left, and `created_at`.
5. **Web saves keep notes the browser has not seen.** A save may carry
   `seen`, the IDs the browser loaded or created on that page. Stored notes
   that are neither in `notes` nor in `seen` are kept (after the browser's
   notes). Without `seen` the request replaces the page as before, so old
   clients and WEB-62 behaviour are unchanged. The response returns the saved
   page, and the browser shows notes that arrived; there is no polling, so a
   note put while the page is open appears at the next save or reload.
6. **Agents are told about it** in the agent guide as a way to leave
   information for a person, next to `rotari note`.
7. **`add --notify` is an explicit second action.** It writes the sticky
   first, then adds a separate inbox message containing its page and text.
   The inbox message is not a fake run and is never sent to the Webhook; it
   follows the shared per-basedir unread cursor and 10-day retention. `-p`
   associates it with a project, while no project name makes it basedir-level.
   The browser's existing desktop-notification toggle and permission apply.
   If the inbox write fails, `add` reports that the sticky remains saved and
   exits non-zero; it does not pretend the two stores are atomic.

## Non-goals

- Editing or deleting stickies from the CLI.
- Live updates of an open page.
- Promoting a sticky to a run note.

## Implementation

- `internal/stickies`: `Add` and `SaveSeen` on a shared locked
  read-validate-write helper used by `Save`.
- `internal/webui`: `seen` on `POST /api/stickies`; the response carries the
  saved notes. `web_app_stickies.js` tracks seen IDs per page and sends them.
- `cmd/rotari`: `stickies` spec with `list` and `add` subcommands
  (`cmdStickies`, `cmdStickiesList`, `cmdStickiesAdd`); the `--page` help
  example corrected from `projects/NAME` to the real page keys.
- Contract WEB-68, conformance test, golden help/schema, flag-pair
  inventory, generated Python CLI, CLI reference, `docs/WEB.md`,
  `docs/ARCHITECTURE.md`, agent guide.
- Contract WEB-69, `--notify`, independent inbox records in
  `internal/notificationlog`, rendering shared by the Web inbox and
  `rotari notifications`, and notification documentation.

## Tests and validation

- Unit: `Add` keeps existing notes and rejects empty text; `SaveSeen` keeps
  unseen notes; the API keeps unseen notes; jsdom test that the browser keeps
  and shows a note added elsewhere.
- Conformance WEB-68: a note put by `rotari stickies add` survives a Web save
  that sends `seen`, and `rotari stickies list` lists it; `-p` and
  `ROTARI_PROJECT_NAME` pick the project's page and `--page` wins over them;
  bare `rotari stickies`, `add` with a `list` option, `list -p`, and an
  invalid project name are refused. Option precedence (config, environment)
  is checked for both subcommands. WEB-62 tests
  use `stickies list`.
- Conformance WEB-69: `add --notify` creates one unread entry in the Web inbox
  and `rotari notifications --unread --json`; an inbox write failure reports
  that the sticky note remains. Notification and record unit tests cover
  separate message rendering and its body limit.
- `go test ./conformance`, the affected packages, `npm run typecheck`, the
  docs sync checks, and `scripts/check.sh`.

## Status

Implemented; see [work-log.md](work-log.md) for the commit and validation.
