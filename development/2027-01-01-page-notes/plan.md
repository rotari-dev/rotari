# Plan: Notes on every page, as pages an agent writes

Created: 2027-01-01
Status: done. All four phases are implemented.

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

Phase 2, 2027-01-02. Contract: WEB-115.

- **The frame's requests carry no session cookie.** Tried in Chrome and Firefox with a `SameSite=Strict` cookie: the
  frame's own page came with it, and its images, styles, fonts, modules, and `fetch` without it. So files have
  addresses with a ticket, as this plan expected. Safari was not tried.
- **Nothing is loaded from the network.** Plots that take their library from a CDN then show nothing, so `add` and
  `update` warn of it. An allowed origin would let a page written by an agent send out what it holds.
- **`localStorage` throws in such a frame**, which stops the scripts of MkDocs Material, so pages get one in memory.
- A document is named by a digest of its files. Nothing removes an old one, as no revision is ever removed.
- The documents of a run are in its directory beside those of its jobs, so every place that lists jobs by directory
  goes through `state.IsJobDirEntry`. Without it, `unlock` refused to repair a run that had a document.
- The agent MCP profile takes files by their text, not by a path, since it shows and takes no path of the host.
- Tables are shown by the note's page itself, not by the Table viewer, which opens artifacts.
- The Web UI edits a note's title and text and adds no document.

Phase 3, 2027-01-02. Contract: WEB-116.

- **The proxy removes the launch's path for every app.** An app then needs only its port and relative links. Serving
  under `ROTARI_LAUNCHER_BASE_PATH` would have asked each one to know of it.
- **A start names the revision that was shown.** Revisions are never rewritten, so this binds the button to the command
  above it. Characters that hide or reorder text are refused when an app is put in a note and again when it starts.
- **The trust check covers the notes file, the directory, and the files there that the command names**, not all that
  the app reads: a walk of a directory of results could take long, and a program elsewhere, such as Homebrew's, is often
  writable by a group. A launched command's program is not checked either.
- An app's pages are not sandboxed as a document's are. In a sandbox they would hold no session, which the launcher's
  proxy needs, and the person has already let the program run as them.
- The launcher reused a running launch by name, target, and directory. It now also compares the command, since a note's
  can change under the same title.
- With `--app`, TEXT and ID come before `--`, so the MCP tools and the Python client cannot protect them with `--`; a
  value that starts with `-` gets a space first (MCP-15).
- The agent MCP profile registers no app, since it takes no path of the host.

Phase 4, 2027-01-02.

- `rotari guide reporting` already said how to use notes, so the pages went into that topic rather than a new one.
- It gives an order of forms, text, then files, then an app, since an agent told only what is possible would reach for
  the largest.
- Its commands were followed as written in an empty state directory. The port it first named was taken on that host and
  its `curl` hung, so it now asks for a free one. No agent has been tried with it yet.

## Not planned

- Documents in a static export, which names them. A published report would need its files copied and the sandbox
  set by the page alone.
- Search inside documents.

- Notes in a static export, other than a run's, which it already holds.
- An inbox message with a note (`stickies add --notify` has one). Reconsider with phase 2.
