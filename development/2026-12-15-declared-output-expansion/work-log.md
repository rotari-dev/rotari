# Work History: Declared Output Expansion

See [plan.md](plan.md) for current scope and status.

## Stage (B): one expansion and one judgement

**Commits:** 2026-12-15 19:03:01 `a92fcc3e`.

**Change:** `written.ExpandDeclarations` (new `internal/written/expand.go`)
expands `--expect-written`/`--require-written` from the job's `--env` and
matrix variables, `$ROTARI_ARRAY_TASK_ID`, and `$ROTARI_JOB_DIR` only, and
refuses other variables; `PlanRun`, `prepareOutputWatches`,
`classifyOutputCheck` (with the attempt's directory), and
`written.DeclarationsFromJobs` use it, and `PlanRun` checks the covering
`--watch-dir` on the expanded pattern. `written.Judge` is the one judgement;
`smoke.Evaluate` reads the recorded `output_check.json`. Working and job
directories are escaped (`pathglob.QuoteMeta`, escape-aware `Expand`).
Smoke `expect_written` becomes each trial job's declaration. `add --help`
(regenerated `docs/CLI_REFERENCE.md`, `docs/python-api.md`,
`python/rotari/generated_cli.py`), `docs/RUNNING.md`, RUN-33/RUN-34.

**Reason:** D1, D2, D2b, D2c; the reproduced bugs (`--env OUT=.` accepted
then failing, `$PWD` never matching, smoke failing patterns with
variables, a `w[x` working directory failing every run).

**Plan impact:** Phases 1, 2, and 4 done; decisions adopted as recommended.
Unknown variables are refused at `PlanRun`, not `add`.

**Validation:** `go test ./internal/... ./cmd/...` (with `NODE_PATH`) and
`./conformance/ ./conformance/02-lifecycle/ ./conformance/03-interfaces/`:
pass. `TestOutputPatternVariablesAreRefusedOrExpandedBeforeAcceptance`,
`TestDeclaredOutputsInAWorkingDirectoryWithGlobCharacters`, and
`TestSmokeVerdictExpandsOutputPatternVariables` failed on the pre-change
revision and pass after. Generated-doc `--check` scripts pass.

**Remaining:** `$ROTARI_JOB_DIR` in collision warnings has unit coverage
only (no observable difference through the binary).

## Stage (A): the persisted accepted plan

**Commits:** 2026-12-15 19:37:18 `a974fc80`.

**Change:** `Start.Plan` and `accepted_plan.json` (`internal/projectrun/
accepted.go`): `Begin` keeps `PlanRun`'s queue and selection, and
`Execute` runs it without `ClassifyDefinitions`, `MatchFingerprintQueue`,
`PlanSelection`, or the collision pass. Unreadable `context.json` now fails
the run. The supervisor passes its plan. Tests that record runs directly
plan them first. CORE overview, RUN lifecycle contract text,
`docs/ARCHITECTURE.md`, `docs/INSPECT.md`.

**Reason:** D3 (decided by the user): `Execute` must consume what was
accepted.

**Plan impact:** Phase 3 done. Compatibility: a run without the file is
refused at execution and finishes failed (RUN-35), with no re-planning
fallback.

**Validation:** `go test ./internal/... ./cmd/... ./conformance/...` with
`NODE_PATH`: pass. `TestExecuteRunsThePlanAcceptedBeforeItsSourceDisappeared`
covers the source disappearing after acceptance; it was not run against the
pre-change code (it needs `Start.Plan`), where the same sequence failed with
"failed to load run summary for origin run" (the replaced test asserted it).

**Remaining:** None.
