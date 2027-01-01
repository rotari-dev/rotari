# Plan: Notes on every page, as pages an agent writes

Created: 2027-01-01
Status: active. Phase 1 is implemented.
Remaining: phases 2 to 4.

Related: [sticky notes](../2026-11-18-sticky-notes/plan.md),
[experiment reports](../2026-12-11-experiment-reports/plan.md),
[artifact launcher](../2026-10-20-artifact-launcher/plan.md),
[web pages of running jobs](../2026-12-31-job-web-pages/plan.md)

## Purpose

A user who works through an AI agent wants the agent to write a page that gathers results, and to open it from
the basedir, project, or run it is about. Notes are the nearest feature, but they are only on runs and attempts,
hold 4000 characters, show no image, and cannot be changed or removed.

The experiment reports plan asks how an agent can *produce* a report cheaply. This plan is about where a finished
page is *kept and opened*. Its non-goals (no study data model, no report generation) still hold.

## Decisions

Agreed with the user, 2027-01-01:

1. **A sticky is a word to read at a glance; a note is a page to read.** They stay two features with the same
   verbs and the same way to name a page.
2. **A note goes on any page**, as a sticky does.
3. **The interfaces may break** for the sake of symmetry. `rotari note` becomes `rotari notes add`.
4. **Content is copied in, not linked** (phase 2), so that a note still shows what was concluded after its source
   changed or went. Large data stays an artifact that the note links to. What an app reads is not copied.
5. **Earlier revisions are kept.** An update or a removal is appended, as a note always was, so the record of a
   run is never rewritten.
6. **A note may start a program** (phase 3) only under the conditions listed there.

Decided while designing:

- **`--page` names every target**: a page key, a run ID, or an attempt ID. A positional target was proposed first,
  but `notes add RUN_ID` with its text forgotten would then put the ID as a note on the home page.
- **A run's notes stay in the run directory** and go with it when it is exported, copied, or deleted. Every other
  page's notes are in the basedir, as stickies are. Listing every page therefore opens one file per run, so the
  Web UI does it only when asked and never while polling.
- **Older lines without an ID get one from their position and content**, which append-only files keep stable.
- **The Web API for stickies still saves a whole page.** It merges the drags and edits of an open page, which notes
  do not have.

## Phases

1. **Every page, one set of verbs.** `notes` and `stickies` both have `list`, `show`, `add`, `update`, `append`, and
   `remove` in the CLI, Python, and (without `show`) both MCP profiles. The Web UI has a **Notes** menu on every
   page. Markdown text only.
2. **Documents.** `--from FILE|DIR` copies a file or a directory in, entered at `index.md` or `index.html`, with
   relative links and images. This also carries the output of MkDocs, Quarto, Sphinx, and nbconvert. PDF, images,
   and tables use the artifact previews. `--url` is a link to a page elsewhere, such as W&B. A size limit applies.
   HTML may hold scripts, and on rotari's own origin they could call its API, so it is shown in a sandboxed frame
   with an opaque origin. **Try first** whether such a frame can load its images and styles while sign-in is on,
   since its requests may not carry the session cookie; if not, files need addresses with a ticket, as relayed
   ports have (WEB-101).
3. **Apps.** `--app DIR -- COMMAND` keeps a command that serves HTTP, in any language. Until now only
   `launchers.toml`, which the Web UI cannot edit, names what the Web server may run, so:
   - a command is registered from the CLI, Python, or MCP, never through the Web API;
   - starting needs `rotari web --allow-exec`, and a person who has seen the command presses the button;
   - a note whose files another OS user can write is refused (`internal/trustedfile`).
   Starting, readiness, stopping, and the proxy are the launcher's.
4. **Guide.** `rotari guide reporting` says how an agent makes a result page and updates it.

## As built

Phase 1, 2027-01-01. Contracts: RUN-16, WEB-114, WEB-71, MCP-18, MCP-19, MCP-22, MCP-23.

- `internal/pagekey` names pages for both features, `internal/notes` keeps notes, and `cmd/rotari/page_notes.go`
  holds what the two commands share. `queueops.AddNote` is gone.
- `GET /api/notes` has no `all_basedirs`, which stickies have for the sidebar's marks; notes mark no links.
- The `at` of a note became `created_at` everywhere a note is printed. The file keeps `at`, the time of each line.
- The top bar wraps in windows too narrow for its buttons. With every option of `rotari web` on, it already
  overflowed there before **Notes** was added.
- Found on the way: a page's stickies are not found by the browser when its name is not ASCII
  ([ISSUES.md](../ISSUES.md)).

## Not planned

- Notes in a static export, other than a run's, which it already holds.
- An inbox message with a note (`stickies add --notify` has one). Reconsider with phase 2.
