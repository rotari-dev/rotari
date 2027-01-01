# rotari guide reporting: notes, result tables, and sticky notes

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
