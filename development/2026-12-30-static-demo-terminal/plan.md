# Terminal in the static web demo

Created 2026-12-30. Extends
[Live-only pages in the static web demo](../2026-12-22-static-demo-live-pages/plan.md),
which left the terminal out.

## Purpose

Let a visitor of the published demo see the Web UI's terminal panel: shells in
tabs, their colors, commands marked with how they ended, folded output, split
panes, and the panel's positions. Nothing can be run, and typing says so.

## Scope

The first version, agreed with the user on 2026-12-30: two recorded shells,
splitting, and folding. Left out, and hidden rather than shown broken: starting,
ending, renaming, and moving shells, the project list and link, All shells,
Explorer, Table viewer, launching, recent directories, Ports, transcripts, Clear,
and the panel's own window. Paths and IDs in output are not links.

## Decisions

- **Record real shells through the real handlers.** The page restores a shell's
  screen from the bytes the server replays, and finds commands, folds, and the
  command kept at the top in the marks those bytes hold. So the export starts
  shells in a `terminal.Keeper`, types each command, waits for the next prompt's
  mark, and keeps the bytes. The shell list, places, and commands are the live
  handler's answers.
- **The shells are the state directory's own.** Those show on every project's page
  and on the pages of the state directory, so no page's terminal is empty. The
  demo also shows them on pages of no project, such as Activity.
- **`--static-demo-terminal FILE`**, hidden as the other demo options are: a JSON
  file with the shells' environment, and each shell's name, directory, and
  commands. The environment is exactly what the file gives, so nothing of the
  account that builds the demo is recorded by way of it.
- **One script, `static-terminal.js`, at the export's root**, loaded at the head of
  every page before `web_shell.js`, which looks for `window.staticTerminal` there.
  It stands in for `fetch` and the WebSocket. xterm.js is copied to `terminal/` and
  loaded only when the panel opens, as on the live server.
- **What the demo cannot do is refused with a reason**, never answered as if done.

## Validation

- Go: an export records the shells with their marks, loads the script on every page
  by a relative path, and fails for a bad file or a command that does not end. An
  export without the option has no terminal.
- In a browser: open, both tabs, split, fold, typing's message, another page.
- `scripts/generate-static-web.sh`, looked at in a browser.

## Status

The first version is implemented. Explorer and links in output could follow, from
recorded answers, if the user wants them.
