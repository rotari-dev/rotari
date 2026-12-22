# Work log: Fit list tables to the terminal

## 2026-12-22 09:45:55 +09:00 — mvpypupm "Fit list tables to the terminal width"

### Change

- `textTable` ([cmd/rotari/table.go](../../cmd/rotari/table.go)) gained a
  terminal `width`, per-column `shrink` ways (command, finish time, hosts,
  name) and `homePath`. `fit` takes the ways in the decided order one more at
  a time, so a later way is used only when the earlier ones cannot fit; of
  the ways taken it shortens FINISHED and folds HOSTS first and then
  truncates COMMAND, then the name, only as much as is still needed (no
  narrower than 12 columns or the header). ID columns have no way.
- `stdoutTableWidth` ([cmd/rotari/terminal.go](../../cmd/rotari/terminal.go))
  returns 0 unless stdout is a terminal (and not a machine invocation); the
  width comes from `TIOCGWINSZ` through `golang.org/x/sys/unix`, already a
  dependency, else `COLUMNS`.
- [cmd/rotari/text_width.go](../../cmd/rotari/text_width.go): display width
  (East Asian wide/fullwidth and emoji as two, combining marks as zero) and
  `truncateToWidth`. All table widths and padding now use it.
- Wired into `show` (run table via `runJobTable`, queue table),
  `jobs` default fields (not `--format`, which cannot take `--wide`),
  `runs` and `projects` (BASEDIR from `~`, via `homeRelativePath`, shared
  with `shortenJobsPath`).
- Contract CLI-59 (CLI-58 in the workspace; renumbered when rebased onto `main`, where CLI-58 was taken), `docs/INSPECT.md` "Fitting a terminal", fragment
  `tables-fit-terminal.md`, ISSUES Resolved entry, and a new Open item for
  `joblist.ShortenText` cutting inside multi-byte characters.

### Reason

The plan's decision: on a terminal without `--wide`, fit the tables by
COMMAND, FINISHED, HOSTS, then JOB NAME; IDs whole; BASEDIR with `~`.

### Plan impact

Interpretations made while implementing:
- HOSTS "folded to `-`" is done as the existing fold: the column moves to a
  line above the table, `Hosts: X (all listed jobs with hosts)` when some
  jobs have none, and nothing when no job has hosts.
- `jobs --format` is not fitted, since `--wide` cannot be combined with it
  and so it would have no way to print the full table.
- `~` for BASEDIR applies only on a terminal, so piped output stays as it
  was.
- Column widths count display width everywhere, which changes the padding
  only of tables with non-ASCII cells.

### Validation

- `go test ./conformance/03-interfaces -run TestListTablesFitTheTerminal`
  before the fix: failed with `line is 162 columns wide on a 90-column
  terminal` (show) and `projects on a terminal does not show the state
  directory under ~`; after: pass (show run, show queue, jobs, jobs --format,
  projects).
- `go test ./cmd/rotari -run 'TestTextTable|TestStdoutTableWidth|TestListsRuns'`:
  pass.
- `go vet ./cmd/rotari ./conformance/03-interfaces`: clean.
- `go test ./cmd/rotari ./internal/joblist`: pass.
- `go test ./conformance -run TestContract`: pass.
- `go test ./conformance/03-interfaces` (whole package): pass (300 s).
- `python3 scripts/release_notes.py check`: 47 fragments OK.
- Manual: `script -qc "stty cols N; rotari show -p fit"` at 200, 140, 110,
  90, 70 with a Japanese job name, and `jobs`, `runs`, `projects` at 80.
- All with `taskset -c 0-7`. `scripts/check.sh` not run (left to the
  coordinator).

### Remaining

- `joblist.ShortenText` cuts bytes (recorded in ISSUES Open).
- `…` is East Asian Ambiguous; it is counted as one column, as most
  terminals draw it.
