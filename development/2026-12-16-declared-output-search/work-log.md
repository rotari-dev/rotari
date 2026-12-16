# Work History: Check Declared Outputs by Searching Their Patterns

See [plan.md](plan.md) for current scope and status.

## Searches in the wrapper, judged from declared-written.txt

**Commits:** 2026-12-16 14:52:37 `d69757bb`.

**Change:** New `internal/written/search.go`: `OutputSearches` turns a job's
expanded declarations (expanded with an empty job directory) into seven
lines per `{a,b}` alternative: pattern index, base (`work`, `root`, or `job`
for a pattern starting with `$ROTARI_JOB_DIR`), start directory (the leading
segments with no glob character, unescaped), minimum and maximum depth, and
`find -path` / `-name` filters (`[^` written as `[!`). Without `**`, the
depth is exact, so `find`'s `*` cannot cross a `/` and the filter matches
what `pathglob.Match` does; with `**`, the depth is open and the filters are
a superset that Go narrows. `readSearchListing` reads the result, noting
searches cut past `state.WrittenLimit`. `expected.go`: the matching part of
`CheckExpected` became `missingFrom`, shared by `CheckExpected` and the new
`CheckSearched`, which falls back to `written.txt` when there is no
`declared-written.txt`. `expand.go`: `Judge` uses `CheckSearched`; the new
`JudgeWatched` serves the run-level `--expect-written` check in
`projectrun/written.go`. `internal/executor/wrapper.go`: `record_written`
also runs the searches (`OutputSearchesVariable`, kept in a shell variable
and unset before the command) into `state.DeclaredWrittenFileName`, and the
marker is made when there are watched directories or searches; `env -i`
commands leave the variable out (`wrapper.go`, `scheduler_shared.go`).
`model.JobSpec.OutputSearches` carries the searches from
`prepareOutputWatches` to `run.PrepareJobEnvironments`.
`checkCoveredDeclarations` and its calls in `PlanRun` and
`prepareOutputWatches` were removed; both now call `OutputSearches`, which
refuses `$ROTARI_JOB_DIR` other than at a pattern's start. `rotari env`
lists the variable (regenerated `docs/ENVIRONMENT_VARIABLES.md` and
`python/rotari/generated_cli.py`, the latter formatted with ruff). MCP
`watch_dirs` and `run` descriptions, `docs/RUNNING.md`, `docs/MCP.md`,
`docs/WORKFLOW_MANIFESTS.md`, `docs/ARCHITECTURE.md`, contracts RUN-33 and
MCP-17 and their status rows.

Tests: `TestOutputSearchesBoundEachPatternsWalk`,
`TestCheckSearchedJudgesTheFilesFoundForEachPattern`,
`TestJudgeReadsSearchesAndJudgeWatchedTheListing` (written);
`TestWrapperSearchesFindWhatThePatternsMatch` (executor: the files found
over near-miss fixtures equal `pathglob.Match`'s, a file older than the
attempt is not found, the command does not see the variable);
`TestPrepareOutputWatchesDerivesDirectoriesAndSearches` and
`TestPlanRunAcceptsRootLevelOutputsAndRefusesUnsearchablePatterns`
(projectrun), replacing tests that asserted the refusal;
`TestRunToolsPassWatchDirs` (mcp) now expects the preview to pass.
Conformance: new `TestDeclaredOutputsAreSearchedByTheirPatterns` (RUN-33);
`TestRunChecksOutputDeclarationsOfTheJobsItExecutesOnly` now leaves out a
job whose pattern names `$PWD`; `TestOutputPatternVariablesAreRefusedOrExpandedBeforeAcceptance`
expects `$OUT/x.txt` with `OUT=.` to run without `--watch-dir` and refuses
`$ROTARI_JOB_DIR` inside a pattern; `TestMCPRunWatchDirsCoverRootLevelOutputs`
became `TestMCPRunWatchDirsReachTheRun`.

**Reason:** User feedback on 2026-12-16: `require_written` "does not work
without a directory in front, and only looks at the first 10,000 files".
The user chose to fix the check itself rather than warn at `add`.

**Plan impact:** All of the plan done. Added during implementation:
`$ROTARI_JOB_DIR` searched by the wrapper (base `job`) and refused other
than at a pattern's start; `JudgeWatched` for the run-level check.

**Validation:** Before the change, with a binary built from `57d24836`:
`add --require-written root.txt` was refused by `run` (`has no directory
prefix`), and a job writing 10,050 files then `out/target.txt` failed as
`missing_written (... only the first 10000 were checked)`. After: both
succeed, a missing root-level file fails, a stale pre-existing file is not
counted, and a `**` expectation that was not met is reported in
`missing_written`. `go vet ./...` and `go test -timeout 15m ./...` (go1.25.8,
with `NODE_PATH`): pass, 68 packages. `go test -race` on `internal/written`,
`internal/projectrun`, `internal/run`, `internal/executor`: pass. The full
`go test -race ./...` and `npm run typecheck` (npm is broken on this
machine; no TypeScript changed) were not run. `gofmt -l` clean on changed
files; pre-commit is not installed.

**Remaining:** None for this plan. The add-time dependency warning and
strict option is a separate plan, not yet written.
