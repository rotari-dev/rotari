# Plan: Edit files in the Table viewer

Created: 2027-01-02
Status: done. Agreed on 2027-01-02, with no warning on results and with Vim keys.
Remaining: trying Japanese input (IME) and Safari by hand.
Related: [rich table view](../2026-10-30-rich-table-view/plan.md),
[Open in VS Code](../2026-11-24-open-in-vscode/plan.md),
[changing files from the Explorer](../2026-11-14-terminal-explorer-edits/plan.md)

## Purpose

Fix a few lines of a script, config, or note where it is being read, without
starting another tool. Today that takes an editor on the browser's machine, with an
SSH name, or VS Code for the Web, with a program and a download of its own.

This reverses one decision: the two related plans kept an editor out of the Web UI.
They did so to stay short of an IDE, and the line below keeps that.

## Where the line is

**The editor knows the text of the one file it has open, and nothing else.** A
feature that needs another file, the project, or an environment belongs to an IDE,
and **Open in EDITOR** stays for it.

| In | Out |
| --- | --- |
| Highlighting, search and replace, go to line, undo | Go to definition, references, types, linting |
| Completion from words in this file | Completion from the project or its packages |
| Differences from the saved file | Git |
| Multiple cursors, folding, comment toggling | Running, debugging, search across files |

## Scope

- **Edit** on a text pane of the Table viewer: source, config, Markdown, and any
  other text file the pane shows, including CSV and JSON Lines as their source text.
- The Table viewer of `rotari web`, from artifacts, a shell's directory, or the
  Explorer.

## Non-goals

- Editing cells in the table, which would have to rewrite quoting and types.
- Making, renaming, or deleting files, which the Explorer does.
- Saving automatically, drafts kept in the browser, and two people editing at once.
- `rotari tableview`, which may run without a token, and static exports.
- The Web UI's own artifact preview and log dialog. They may link here later.

## Features

| Feature | Notes |
| --- | --- |
| Save | Button and Ctrl+S / Cmd+S |
| Search and replace | With regular expressions; go to line |
| Undo and redo | Across saves |
| Multiple cursors, rectangular selection | |
| Folding, bracket matching, closing brackets | |
| Automatic indent | Takes the file's own indent: tabs, or its number of spaces |
| Toggle comment, move and copy lines | |
| Completion | Words of this file |
| Wrap lines | Kept in the browser |
| Show changes | Against the version last read or saved |
| Light and dark | The Web UI's own colours |
| Vim keys | A switch, off at first and kept in the browser; `:w` saves, `:q` is **Done** |

Tab indents, so Escape then Tab leaves the editor for keyboard users.

## Weight

Measured on 2027-01-02 with esbuild 0.28.2, minified; each row adds to the one above.

| Contents | Size | gzip |
| --- | --- | --- |
| Editing, search, history, folding | 340 KB | 110 KB |
| Closing brackets, completion | 381 KB | 123 KB |
| Python, JSON, YAML, Markdown, shell, TOML, INI, Dockerfile, diff | 676 KB | 235 KB |
| JavaScript/TypeScript, C/C++, Rust, Go, SQL, Java | 979 KB | 342 KB |
| Show changes | 1,008 KB | 352 KB |
| Vim keys | 1,132 KB | 392 KB |

1. **Loaded on the first Edit only.** Viewing costs nothing more than today.
2. **Everything in one file.** About 1.1 MB is added to the binary. The
   handlers do not compress today, so the browser receives 1.1 MB, once per page load
   at worst; it is served with a validator so that later loads are not sent again.
   Splitting languages into files would save about 0.6 MB of one local request, for
   more routes and a loader.
3. **Files up to 2 MiB**, the limit highlighting already has. A larger file shows
   **Edit** disabled, with the reason.

## Decisions

1. **CodeMirror 6**, as the user chose. MIT, one script, no worker. The live pages'
   policy already allows inline styles, which it needs; phase 1 confirms it in Chrome.
2. **The bundle is committed**, under `internal/webui/assets/vendor/`, as
   Highlight.js is, built by `npm run build:editor` with versions pinned in
   `package-lock.json`, and with the licenses beside it. esbuild becomes a
   development dependency. Building rotari still needs only Go.
3. **Reading stays as it is.** Highlight.js and paging remain for viewing. **Edit**
   replaces the pane's text with the editor at the same line, and **Done** returns.
4. **Who may save.** The rule the terminal has: `--allow-terminal`, on a connection
   the terminal accepts (`followsLinks` is the same test). Such a person can already
   write the file from the shell, so nothing widens. Job control alone is not
   enough, since it does not let anyone write files. Without it, **Edit** is not
   shown.
5. **Which files.** What the pane can read, under the same roots, resolved again at
   the save. Never a run's saved environment file, nor anything in the basedir's
   own state (`.rotari`), whose files rotari writes under its locks.
6. **A save never overwrites a change it has not seen.** Reading for edit answers the
   SHA-256 of the contents, and the save sends it back. When the file differs, the
   server answers 409 and writes nothing. The page then offers **Show changes**,
   **Reload**, and **Overwrite**, which sends the newer hash. Between the check and
   the rename another program can still write; the contract says so.
7. **Writing.** Through `fileops.Replace`: a temporary file in the same directory,
   then a rename, keeping the permission bits. A symbolic link is followed to its
   target, which is what is replaced. The rename gives the file a new inode, so a
   hard link parts from it, and an owner other than the server's user changes. Those
   two are refused, with the reason, rather than done silently.
8. **Bytes the user did not touch stay.** Only UTF-8 is edited. CRLF and a byte order
   mark are kept, as is a missing last newline. Mixed line endings are refused, as
   the editor would make them one kind.
9. **Unsaved text is not lost quietly.** The tab is marked; closing the tab or page,
   returning to reading, and moving the file to another window ask first. Moving to
   another row does not replace a tab with unsaved text; the new file opens in
   another tab.
10. **No warning on results.** An artifact of a finished run is edited as any other
    file. The user judged that people can restrain themselves (2027-01-02).

## API

Under `/tableview/`, taking the same source, `ref`, and `base` as `api/text`:

| Request | Answer |
| --- | --- |
| `GET api/edit` | `text`, `hash`, `newline`, `bom`, or why it cannot be edited |
| `PUT api/edit`, JSON of `text`, `hash`, `newline`, `bom` | the new `hash`; 409 when the file changed |

`PUT` requires `application/json`, which the handler checks itself: the control
guard's JSON rule covers `/api/` and not `/tableview/api/`. The guards for `Host` and
`Origin` already cover it. `api/info` says whether editing is offered.

## Phases

1. **Bundle and a trial.** The build script, the vendored file, and the editor on a
   live page in Chrome, checking the page policy and the size.
2. **Server.** Reading and saving, with the refusals above and their tests.
3. **Page.** Edit, Save, Done, the conflict choices, unsaved text, and the features.
4. **Contract and documents**, a conformance test, and a release note.

Each phase is one commit. Phases 1 to 3 add nothing a user sees until 3 is in.

## Variants to cover

| Dimension | Values |
| --- | --- |
| Source | artifact file, artifact directory's child, shell's directory, Explorer |
| Server | terminal on, off, on over a connection it refuses |
| File | LF, CRLF, mixed, BOM, no last newline, empty, not UTF-8, NUL, over 2 MiB |
| Path | plain, symbolic link, hard link, read-only file or directory, outside the roots, saved environment, state |
| Save | unchanged since, changed, deleted, disk refusing |
| Pane | tab, split, window of its own, row moved while unsaved |

## Contracts and documentation

A new WEB contract, with WEB-19, WEB-22, and WEB-29 reworded where they say what the
viewer does; docs/WEB.md, docs/SECURITY.md, docs/ARCHITECTURE.md, the vendored files
in contracts/05, and `changes/unreleased/`.

## Tests and validation

- Go: each row of the variants for the server, and that a refused save leaves the
  file's bytes, mode, and directory as they were.
- JSDOM: when **Edit** is offered, the conflict choices, and the unsaved questions.
- Chrome: typing, saving, search, and that the page policy reports nothing.
- Conformance: a save and a conflict through the binary, and the refusal without
  the terminal.
- By hand: Japanese input (IME), which a driven browser does not exercise, and Safari.

## As built

- **Departures:**
  - The bundle is 1,024 KB (345 KB gzip), under jj's 1 MiB limit for a new file: Rust, Go,
    Java, SQL, and XML have CodeMirror's small tokenizers instead of parsers, so they
    highlight but fold and indent less well. C#, Kotlin, Lua, Perl, R, Ruby, and Swift
    were added the same way.
  - `PUT` takes only `text` and `hash`. The server reads the line endings and byte order
    mark from the file it replaces, which the hash has just matched.
  - A file without write permission is refused, which a rename would have got around. The
    file's group is kept, for shared directories on clusters.
  - **Edit as text** was added for a table opened by itself, which has no text pane.
  - Rotari's state is recognized by its layout (`state.InProjectState`), so that it is
    refused under any basedir and not only the server's.
  - Enter never takes a completion, only Tab does, since most completions are words the
    user did not ask for. Markdown and `.txt` complete only on Ctrl+Space.
  - Vim's keys stand before CodeMirror's other keymaps. The first version had them after,
    and Escape then closed a completion instead of leaving insert mode.
  - `--allow-terminal` has been on by default since v0.1.37, so editing is too.
- **Validation:** `go vet`, the type check, pre-commit, `go test ./...` with
  `pairedits` run test by test after a timeout under load, and `go test -race` of
  `webui`, `fileops`, and `state`. `TestTableViewerEditorInBrowser` ran in Chrome on
  macOS. The race check of the other packages was left to CI.
- **Remaining:** Japanese input (IME) and Safari, by hand.
- **Follow-up:** making, renaming, moving, and deleting files, a non-goal above, was added the
  same day on request (WEB-118). It uses `internal/fileops` as the Explorer does, but names
  entries by their path inside the source, and refuses to move or delete rotari's state, which
  the Explorer does not. Moving takes a typed path; choosing a folder from a list or by
  dragging was left out. Listings, cached for up to 10 seconds, are forgotten after a change
  (`tableview.ForgetListings`).
