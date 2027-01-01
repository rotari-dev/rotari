# rotari guide reporting: notes, pages of results, and sticky notes

Read this when you have read a run's results and leave them for the people
and agents who come later, or want to leave a word for the person who opens
the Web UI next.

## Notes

Start each run or retry with `--note "why this run"`, such as what you
changed and what you expect. When you have read the results, add what they
showed: `rotari notes add --page RUN_ID "what you concluded"`, or
`--page ATTEMPT_ID` for one job.

What spans several runs goes on the project's page, with a title:
`rotari notes add -p PROJECT --title "LR sweep" "..."`. Keep one such note
current rather than adding another each time: `rotari notes update ID "..."`
replaces its text and keeps what it said before, `rotari notes append ID
"..."` adds a line, and `rotari notes list` shows the IDs. Read a note with
`rotari notes show ID` before you replace it, since someone may have edited
it. In the Web UI, each page's **Notes** button opens its notes.

In the concluding run note, gather the results you read (metrics, output
files) into a Markdown table with one row per job name, passed as one
argument such as `"$(cat results.md)"`: rotari cannot tell which log line or
file is a result. To compare what each job printed last, such as a sweep's
metrics, use `rotari show -r RUN_ID --logs --tail N --no-pager`.

The run report (`show RUN_ID --report`, the Web `Report` button) renders
notes as Markdown beside its own table of jobs. `rotari lineage -p PROJECT`
lists each run's first note and whether its code changed.

## Pages of results

A note's text holds 4000 characters and no images. When the results need
figures, several tables, or several pages, write files and let a note hold
them. The user opens them with the page's **Notes** button, so nobody has to
look for a file. Use the first of these that is enough:

1. Text in the note: a conclusion and one table.
2. Files, copied into the note: a report with figures, or a directory of
   pages. Scripts in HTML run, so a plot that zooms or a table that sorts
   needs no server.
3. An app: only when a page must compute or read something while it is open,
   such as a query over results too large to put in a page.

What is kept at a tracker already, such as W&B, needs only `--url URL`.

### Write the files

Build them in a directory of their own, outside the jobs' outputs:

```
results/
  index.md        the conclusion first, then the table that shows it
  lr-0.1.md       one page for each thing worth a page
  loss.png
```

- Open with what was concluded and how sure it is. Then say what was
  compared, give the numbers with one row per job name, and name the
  RUN_IDs they came from, so that a reader can check them.
- The directory opens at `index.html` or `index.md`. Link pages and images
  by relative paths (`[details](lr-0.1.md)`, `![loss](loss.png)`), not by
  absolute paths or addresses that start with `/`.
- HTML loads nothing from the network: put scripts, styles, and fonts in the
  directory or in the page. For Plotly, write
  `figure.write_html(path, include_plotlyjs=True)`.
- At most 2000 files and 50 MiB. Leave checkpoints and large data where they
  are and name their path.
- Everyone who can open the Web UI can read the files: leave out tokens and
  passwords.

### Put them in a note, and keep it current

```sh
rotari notes add -p PROJECT --title "LR sweep" --from results/ --json "0.1 wins"
```

Use `-p PROJECT` for what spans runs, or `--page RUN_ID` for one run. Each
entry of `warnings` in the answer is something that will not show: fix it and
update the note. Keep the note's ID (`note.id`).

The note holds a copy, so a change of the files does not reach it. After
more runs, change the files and run
`rotari notes update ID --from results/ "what is new"`; the earlier pages stay
as an earlier revision. Do not add a second note for the same subject. Before
you update pages that you do not have, take them from the directory that
`rotari notes show ID` prints, copied elsewhere: never edit them there.

Then tell the user the note's title and its page. To leave word for
whoever opens the Web UI next, add a sticky note too (below).

### An app

An app is a program in any language that serves pages over HTTP. It must
listen on `127.0.0.1` at the port in the environment variable
`ROTARI_LAUNCHER_PORT`, answer `/` within a minute, and link to its own pages by
relative addresses, without a leading `/`.

Try it before you put it in a note, and stop it afterwards:

```sh
port=$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')
(cd explorer && ROTARI_LAUNCHER_PORT=$port exec python3 app.py) &
sleep 2; curl -fsS --max-time 10 http://127.0.0.1:$port/; kill $!
```

Then put its directory and command in a note:

```sh
rotari notes add -p PROJECT --title "Explorer" --app explorer/ -- python3 app.py
```

You cannot start it for the user, and should not try: they read the command in
the Web UI and press **Start app**. Keep the command short enough to read and
say in the note what it does. It runs with the `PATH` of `rotari web`, so name
the interpreter of a virtual environment by its path. Words are passed as
written; for `$VARIABLES`, use `-- sh -c '...'`. A warning says when the
Web UI will refuse it, such as when other users can write the directory; tell
the user instead of changing permissions yourself. An app is not copied, so
keep its directory where it is, and use files for what must not change.

## Sticky notes

For a word to the person who opens the Web UI next, rather than a record of
a run (a question, or what to look at first), put a sticky note on a page:
`rotari stickies add -p PROJECT "..."` puts it on the project's page, and
`--page project/PROJECT/run/RUN_ID` on a run's page; with neither a project
nor `--page` it goes on the home page. Add `--notify` when the person
should also see an inbox notification. `rotari stickies list` lists the
notes on every page, with their IDs, including those left for you; to
answer or follow up on one, `rotari stickies append ID "..."` adds a line to
it rather than a new note beside it.
