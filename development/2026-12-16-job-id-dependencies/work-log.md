# Work History: Dependencies by Job ID

See [plan.md](plan.md) for current scope and status.

## Phases 1–4: one resolver, job IDs accepted

**Commits:** 2026-12-16 01:17:24 `876e66aa`.

**Change:** `model.ResolvePrerequisites` (new
`internal/model/prerequisites.go`), called from `QueueToJobs`, resolves each
job's `DependsOn` / `DependsOnFinished` (after stage, matrix, array, and
task-dependency expansion) to `JobSpec.Prerequisites` /
`FinishedPrerequisites`: job IDs, not saved in `job.json`. A name, a plain
job's ID, or an array's ID (all tasks) resolves. `ValidateDependencies`
checks unknown, self, and cycles on that ID graph. The engine
(`ExecuteJobs`, which no longer takes a name map), `projectrun.Execute`,
`expandDownstream`, and the wait reasons in `runview` follow the resolved
IDs, which replaces four separate name-to-ID maps. `ValidateStageNames`
refuses a job, stage, or matrix name that is another job's or an array
task's ID, and a dependency on one array task. `add` regenerates an ID that
is a name in the queue (`newUnusedJobID`). `remove` refuses a job named by
ID. `copy` keeps ID references to copied jobs, follows a reassigned ID, and
applies the omitted-prerequisite rule to ID references. `export` writes an ID
reference as the job's name and refuses one to an unnamed job. `show JOB`
prints `ID (name)`. CLI help, the MCP `add` schema, the regenerated
`docs/CLI_REFERENCE.md`, `docs/python-api.md`, `python/rotari/generated_cli.py`,
and the golden schema; `docs/RUNNING.md`, `docs/MCP.md`, `docs/CONCEPTS.md`,
`docs/GETTING_STARTED.md` (README synced); contract RUN-37.
`model.DependenciesReady`, unused outside tests, was removed with its tests.

**Reason:** The user chose option B on 2026-12-16: an agent gets job IDs
from `add` and should be able to chain jobs without naming them
([experiment feedback](../2026-12-11-experiment-feedback/plan.md) item 5).

**Plan impact:** All phases done. D1 narrowed: a job named as its own ID is
accepted (see the plan's implementation notes). The Web UI needed no change
(D7).

**Validation:** `go vet ./...`, `tsc` on the Web UI, `go test ./...` and
`go test -race ./...` (go1.25.8, with `NODE_PATH`, on 8 CPUs): pass after
regenerating `conformance/testdata/golden/schema.json` (the only failure of
the first full run). Ruff and the generated-doc `--check` scripts pass.
`TestDependenciesByJobID` and `TestMCPAddDependsOnAReturnedJobID` fail on
`main` at `7d0c6577` (`depends on unknown job`) and pass after. `npm run
typecheck` and `pre-commit` could not run on this machine; `tsc` was run
directly.

**Remaining:** None planned. A dependency on a single array task by ID (D2)
and IDs in `--depends-on-task` (D3) stay out of scope.
