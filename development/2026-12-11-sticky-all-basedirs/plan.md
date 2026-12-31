# Plan: Sticky notes across basedirs

Created: 2026-12-11
Status: done. Implemented (see [work-log.md](work-log.md))

## Problem

On 2026-12-11 the user reported that, in the Web UI, moving to another
basedir seemed to hide the sticky notes of the other basedirs. Stickies were
per basedir (WEB-62): a page loaded only the notes of the basedir it was
mounted on, and the sidebar marked only links into that basedir. Two bugs made
this confusing:

1. **Marks on the wrong basedir.** `stickySidebarKey` read every link without
   a `/_basedir/ID` prefix as a page of the mounted basedir, but the server's
   own basedir is linked without a prefix (`basedirURL` gives the current
   basedir no prefix). On another basedir's pages, that basedir's home-page
   note therefore marked the server basedir's row too, while from the server
   basedir's pages no link into another basedir was ever marked. The user saw
   the server basedir's row marked from other basedirs and asked whether this
   asymmetry was intended; it was not, and contradicted WEB-62.
2. **Hide was per page key only.** "Hide on this page" was kept by page key,
   so hiding `/` in one basedir hid `/` in every basedir.

The user asked for:

- the Stickies count in the top bar to cover every basedir;
- the Stickies menu to list every basedir's notes;
- sidebar marks for every basedir, including a mark on a collapsed basedir's
  row for notes on its home page, but none for notes on its projects while it
  is collapsed;
- a cross-basedir option for `rotari stickies list`.

## Decisions

1. **One API call for every basedir.** `GET /api/stickies?all_basedirs=1`
   answers every basedir the sidebar lists (`basedirEntries`), from any
   mount, each with its sidebar fields and pages, or with `error` when its
   notes cannot be read. The answer stays 200 so one bad basedir does not
   hide the others. `q` filters every basedir; `page` with `all_basedirs` is
   400, and so is a value `strconv.ParseBool` rejects.
2. **Links name their basedir.** The client resolves each sidebar link to a
   basedir: the `/_basedir/ID` prefix when present; for an unprefixed link,
   the server's current basedir when the link is a `basedir-switch` (or the
   page has no `applyBasedirLinks`, as on Recent jobs), and the page's own
   basedir otherwise. Marks come from that basedir's notes.
3. **Collapsed rows show home notes only.** A basedir's row links to its home
   page `/`, which gets the dot of its own notes. `/` is never a parent, so
   project and run notes do not bubble up to the row.
4. **Hide is per basedir and page.** The browser keeps `[basedir ID, page]`
   pairs under a new key; hides kept by page alone are dropped.
5. **Counts and lists refresh.** The page reloads the cross-basedir list at
   start, on focus, and every 10 seconds. The count reads `Stickies (N)`,
   `Stickies (N+?)` when a basedir could not be read, and `Stickies (?)` when
   the list could not be loaded.
6. **CLI opt-in.** `rotari stickies list` still reads one basedir by default,
   as decided in [the CLI sticky plan](../2026-12-11-cli-sticky/plan.md).
   `--all-basedirs` reads the registered basedirs and the default one, like
   `rotari jobs`, and groups the output under `### PATH`; `--json` prints
   `{"basedirs": [...]}`. A command-line `--basedir` with it is an error; an
   unreadable basedir is reported and the command exits 1 after listing the
   others.

## Non-goals

- Aggregate marks for project notes on a collapsed basedir's row (the user
  asked for none for now).
- Moving notes between basedirs.
