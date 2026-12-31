# Plan: Fit list tables to the terminal

Created: 2026-12-22
Status: done. Implemented 2026-12-22 (CLI-59); decided with the user on 2026-12-22. See work-log.md.

## Purpose

Resolve "Some list tables are still wider than a terminal"
([cmd/rotari/table.go](../../cmd/rotari/table.go)). The `show` run table is
still wide from FINISHED (23 columns), HOSTS (26), COMMAND (60) and job
names; `jobs` from 40-column attempt IDs; `runs` and `projects` from whole
BASEDIR paths.

## Decision

When stdout is a terminal and `--wide` is not given, fit the table to the
terminal width by shrinking columns in this order until it fits:

1. COMMAND, truncated with `…`;
2. FINISHED, shortened to the time for today and the date otherwise;
3. HOSTS, folded to `-` when every job has the same hosts or none;
4. JOB NAME, truncated with `…`.

`--wide` and output that is not a terminal (pipes, files, scripts) keep
today's full table. In `runs` and `projects`, BASEDIR is shown with `~` for
the home directory; the `show -b` hint keeps the full path.

## Approach

- Find how table.go already folds shared columns and where `--wide` is
  handled; add one width-fitting step after the columns are built, driven
  by the terminal width (an existing terminal-size helper if there is one).
- Keep every row's ID columns whole: IDs are what users copy.
- Apply to `show` (run and queue tables), `jobs`, `runs`, `projects`.

## Validation

- Unit tests of the fitting order at several widths, and that `--wide` and
  non-terminal output are unchanged (existing golden outputs keep passing).
- Docs where the tables and `--wide` are described; fragment.

## Remaining

None.
