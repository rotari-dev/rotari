# Check declared outputs by searching their patterns

Created 2026-12-16.

Status: done.

## Purpose

Per-job `require_written` and `expect_written` declarations (RUN-33) are
judged against the attempt's `written.txt`: the listing of every file newer
than the attempt's marker in the job's watched directories, cut at
`state.WrittenLimit` (10,000) lines. Two user-reported problems follow from
that reuse of the `--watch-dir` listing:

- A pattern with no directory, such as `summary.csv`, would need the whole
  working directory walked, so the run refuses it unless a covering
  `--watch-dir .` (MCP `watch_dirs`) is given. Users read this as "the
  pattern does not work without a directory".
- A job that writes more than 10,000 files in a watched directory gets a
  cut listing, and every required pattern then fails as `missing_written`,
  even when the declared file was written. Reproduced: 10,050 files in
  `out/`, then `out/target.txt`, failed with `the job wrote more than 10000
  files; only the first 10000 were checked`.

Checking a declared file should look at the files the pattern can match, not
at a listing of everything the job wrote.

## Scope

- The job's wrapper searches each declared pattern after the attempt ends,
  however it ends, as it lists watched directories now, and records the
  files that match in the attempt's `declared-written.txt`.
- `written.Judge` judges declarations from that file. A pattern with no
  directory needs no `--watch-dir`, and the 10,000-line cut of `written.txt`
  no longer affects declarations.
- The run, its preview, and the MCP preview/start stop refusing a pattern
  with no directory.

## Non-goals

- `--watch-dir`, `written.txt`, its 10,000-line cut, overwrite warnings
  (RUN-25), and the run-level `--expect-written` warning (RUN-32) are
  unchanged. Run-level `--expect-written` still needs `--watch-dir`.
- Declarations still add their literal directory to the job's watched
  directories, so overwrite warnings and `Written files:` keep covering them.
  A pattern with no directory still adds nothing, so the working directory is
  never walked for them.
- No add-time warning or strict option for dependencies; that is a separate
  plan.

## Decisions

### D1. One search per expanded alternative, computed in Go

`written` turns each expanded pattern (after `ExpandDeclarations` with the
job directory, as `prepareOutputWatches` expands it today) and each of its
`{a,b}` alternatives into a search: a start directory, a depth, and a `find
-path` filter, passed to the wrapper in a new job variable,
`ROTARI_OUTPUT_SEARCHES`, three lines per search.

- The start directory is the pattern's leading segments that have no glob
  character, unescaped; relative ones are under the job's working directory,
  as watched directories are.
- Without `**`, the depth is the number of remaining segments, used as both
  `-mindepth` and `-maxdepth`, and the filter is `./` plus those segments.
  A path at exactly that depth has as many slashes as the filter, so `find`'s
  `*`, which can match `/`, cannot cross one, and the filter matches exactly
  what `pathglob.Match` matches. `[^` is written as `[!`, the POSIX form.
- With `**`, the depth is open, at least the number of other segments, and
  the filter is a superset: the segments before the first `**` followed by
  `*`, and `-name` with the last segment when it is not `**`. Go matches the
  results exactly.
- `summary.csv` is therefore a search of the working directory at depth 1:
  no walk below it.

### D2. The wrapper records at most 10,000 files per search

For each search, the wrapper writes a header line `>N` (N is the pattern's
index in `Declared.Patterns()` order), then up to `WrittenLimit + 1` regular
files newer than the marker that match, as absolute paths. A search that
prints more than the limit is cut there. Only files that match the pattern,
or the `**` superset, count, so the cut is reached only when more than
10,000 files match one pattern. The marker is now made when the job has
watched directories or searches.

### D3. Judging

`Judge` reads `declared-written.txt` when the job had searches. A pattern
matches when any recorded path matches it, with the same working-directory
and symlink alias handling as `CheckExpected` (shared, not copied). A
pattern with no match whose search was cut is an error, `more than 10000
files match PATTERN; only the first 10000 were checked`, which fails the
required patterns as an incomplete listing does today. A missing file (the
attempt never reached the wrapper's end) is the same error as a missing
`written.txt` is now. An attempt judged by this binary whose wrapper predates
the searches (no `declared-written.txt`, and the job's variables have no
searches) is judged from `written.txt`, as before.

### D4. No refusal for patterns with no directory

`checkCoveredDeclarations` and its callers in `PlanRun` and
`prepareOutputWatches` go. MCP tool descriptions, `docs/RUNNING.md`,
`docs/MCP.md`, RUN-25, RUN-33, and MCP-17 drop the requirement. Conformance
tests that asserted the refusal now assert the run succeeds without a
watched directory; MCP-17 keeps checking that `watch_dirs` reaches the run.

## Interfaces

- CLI `run`/`retry`, their `--dry-run` previews, smoke trials, MCP `run`,
  `retry`, `rotari_preview_run`, `rotari_start_run`, and Web starts all go
  through `PlanRun` and `prepareOutputWatches`, so one change covers them.
- `rotari env` lists `ROTARI_OUTPUT_SEARCHES` with the other job variables.
- Executors: local and scheduler executors run the same wrapper. SSH jobs
  with declarations are still refused.

## Tests

- Unit: search construction (depth, filter, `**`, escapes, `[^`, absolute,
  start directory with glob characters), reading `declared-written.txt`
  (cut, missing), and `Judge` choosing the search file.
- Conformance (RUN-33):
  - a required `summary.csv` written by the job passes without
    `--watch-dir`, and one not written fails as `missing_written`;
  - a job writing more than 10,000 files beside its required file passes;
  - existing tests that asserted the refusal are changed to assert success
    (`TestRunChecksOutputDeclarationsOfTheJobsItExecutesOnly`,
    `TestOutputPatternVariablesAreRefusedOrExpandedBeforeAcceptance`,
    `TestMCPRunWatchDirsCoverRootLevelOutputs`).
- `go test` of `internal/written`, `internal/projectrun`, `internal/executor`,
  `internal/mcp`, `cmd/rotari`, then `go test ./conformance`, then
  `scripts/check.sh`.

## Status

Implemented as planned, with two additions found while implementing:

- `$ROTARI_JOB_DIR` names each attempt's own directory
  (`JOB_DIR/attempts/ATTEMPT_ID`), unknown when the run prepares its jobs.
  The searches leave a pattern that starts with it to the wrapper, which
  searches from the attempt's directory (base `job`). A pattern that names it
  anywhere else cannot be searched and is refused before the run is
  accepted, by the same `written.OutputSearches` call that `PlanRun` and
  `prepareOutputWatches` make.
- The run-level `--expect-written` check, which shares `Judge`'s verdict
  shape, now calls `JudgeWatched`, which reads `written.txt`, since its
  patterns are not searched.

`ROTARI_OUTPUT_SEARCHES` is wrapper-only: the wrapper keeps it in a shell
variable and unsets it, and `env -i` commands (`--env-mode none`, local and
scheduler) leave it out.

Remaining: none planned. The dependency strict option is a separate plan.
