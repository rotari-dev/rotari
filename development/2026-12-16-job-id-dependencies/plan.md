# Plan: Dependencies by Job ID, Resolved Once to a Graph of Job IDs

Created: 2026-12-16
Status: done. Implemented 2026-12-16 (phases 1–4). The user chose option B
(accept names and job IDs; resolve the dependency graph to job IDs in one
place) and accepted the recommendation for D1–D7 on 2026-12-16. See
[Implementation notes](#implementation-notes) for where the result differs
from the text below, and the [work log](work-log.md).

## Problem

`--depends-on` and `--depends-on-finished` (CLI `add` / `change`, MCP `add`,
the Web change form, the Python client, workflow manifests) accept only
names: a job name, a stage name, an array name (all its tasks, RUN-7), or a
matrix name (all its members). A job ID is refused with `depends on unknown
job "…"` ([dependencies.go](../../internal/model/dependencies.go)
`ValidateDependencies`).

So a job without a name cannot be a prerequisite except through a stage. An
MCP agent gets job IDs back from `add` (`Added job IDs: …`) but has to invent
and track names to chain jobs, or forget to and run them concurrently; the
[December experiment feedback](../2026-12-11-experiment-feedback/plan.md)
(item 5) records two jobs that corrupted shared data because `--depends-on`
was left out.

The name-to-job resolution is also spread over several readers, each with
its own map from names:

| Reader | What it does with names |
| --- | --- |
| `QueueToJobs` ([model.go](../../internal/model/model.go)) | expands stage, matrix, and array names to member names; gives an unnamed stage member its ID as name; task dependencies append counterpart names |
| `ValidateDependencies`, `DependenciesReady` ([dependencies.go](../../internal/model/dependencies.go)) | unknown, self, cycle checks; readiness via `jobsByName` |
| `ExecuteJobs` ([engine.go](../../internal/run/engine.go)), `projectrun.Execute` ([execute.go](../../internal/projectrun/execute.go)) | `jobsByName[dependency].ID` for executor dependencies and blocking |
| `expandDownstream` ([rerun.go](../../internal/run/rerun.go)) | dependents of an executing job, by name |
| `runview` wait reasons ([wait.go](../../internal/runview/wait.go)) | `byName[spec.Name] = spec.ID` |
| `queueops` remove and rename guards ([remove.go](../../internal/queueops/remove.go), [change.go](../../internal/queueops/change.go) `validateRename`) | refuse removing or renaming a referenced name |
| `queueedit.Copy`, `checkOmittedDependencies` ([copy.go](../../internal/queueedit/copy.go)) | keep or drop references by name; reassigns a colliding job ID |
| `workflow` export / `Compile` ([export.go](../../internal/workflow/export.go), [manifest.go](../../internal/workflow/manifest.go)) | copies references as written; `Compile` assigns new IDs |
| Display: `show` ([show.go](../../cmd/rotari/show.go)), Web loader, report, lineage | print `DependsOn` as written or as expanded |

## Facts the design depends on (checked 2026-12-16 on `main` at `7d0c6577`)

- A job ID is 9 random hex characters (`makeJobID`,
  [main.go](../../cmd/rotari/main.go)); an array task's ID is `ID-N`.
- IDs are kept by run snapshots and retries. `copy` keeps the source ID
  unless it collides with a job already in the destination (`--append`),
  then assigns a new one. Workflow import (`Compile`) always assigns new IDs.
- Job, stage, and matrix names have no format rule, so a name can look like
  a job ID.
- An attempt's `job.json` stores the `JobSpec`, including the expanded
  `depends_on`; old attempts must still read.

## Design

**Storage stays as written.** `QueuedCommand.DependsOn` /
`DependsOnFinished` hold what the user wrote: a name or a job ID. No
migration; old queues and snapshots contain only names and keep working.

**One resolver.** `model` gains one unexported resolver, called from
`QueueToJobs`, that turns every reference of every job (after stage, matrix,
array, and task-dependency expansion) into the IDs of the `JobSpec`s it
stands for:

- a job, stage, matrix, or array name: as today;
- a plain job's ID: that job;
- an array's ID: all its tasks (as its name does, RUN-7);
- a matrix member's ID: that member only.

The result goes in new `JobSpec` fields (for example `Prerequisites` and
`FinishedPrerequisites`, `json:"-"` so `job.json` does not change). The
readers in the table above that decide behavior (validation, readiness, the
engine, rerun expansion, wait reasons) switch to these fields and drop their
own name maps. `DependsOn` in `JobSpec` keeps its present meaning for
display. `ValidateDependencies` works on IDs, so its unknown, self, and cycle
errors cover ID references too.

This also removes four separate `name → ID` maps, which is the main
refactoring gain.

## Decisions to confirm

- **D1. Ambiguity.** A name (job, stage, matrix) equal to any job ID in the
  same queue is refused at `add`, `change`, `copy`, and `import`, whether or
  not it is referenced, so a reference never has two readings. Checked in
  `ValidateStageNames` beside the existing name-namespace checks. A newly
  generated ID that equals an existing name is regenerated. *Recommended.*
  (Alternative: refuse only a referenced value that matches both; smaller
  check, but a later add can make an existing reference ambiguous.)
- **D2. Array task IDs.** `--depends-on abc123def-3` (one task) is refused
  with a hint to `--depends-on-task`, which already gives per-task waiting.
  *Recommended for this plan*; a single-task dependency can be a later plan.
- **D3. Task dependencies.** `--depends-on-task` / `--depends-on-task-finished`
  stay name-only. Their counterpart matching is by array and matrix
  structure, and an ID would only replace the name of the whole array or
  matrix. *Recommended*; accepting IDs there could follow if asked.
- **D4. Copy.** When `copy` reassigns a colliding ID, references to the old
  ID among the copied jobs are rewritten to the new one.
  `checkOmittedDependencies` treats an ID reference to an omitted job as it
  treats a name reference (the same carry-or-refuse rule).
- **D5. Workflow export.** An ID reference is exported as the target's name
  when the target has one; an unnamed target makes export fail with a
  message that names the job and says to give it `--job-name`. Import keeps
  rejecting unknown names as today. *Recommended* over exporting raw IDs,
  which `Compile` would invalidate.
- **D6. Remove and rename.** Removing a job referenced by ID is refused, as
  for names. Renaming a job referenced only by ID is allowed (the ID
  reference does not change); renaming one referenced by name stays refused.
- **D7. Display.** `show`, the Web UI, report, and lineage print references
  as written (an ID stays an ID). The `show` job detail and the Web job panel
  add the target's name after an ID when it has one (`abc123def (prepare)`).
  *Recommended*; tables keep the raw value to stay narrow.

## Interfaces

- **CLI:** `add` and `change` `--depends-on`, `--depends-on-finished`
  (help: `NAME or JOB_ID`); `remove` / `change --job-name` guards; `copy`;
  `export` / `import`; `show` display.
- **MCP:** `add` `depends_on`, `depends_on_finished` get a schema
  description saying a job ID from an earlier `add` is accepted; the
  [MCP guide](../../docs/MCP.md) example can chain by returned ID.
- **Web UI/API:** the change form passes the values through
  (`webui.go`); the job panel display (D7).
- **Python client:** `add(..., depends_on=...)` passes values through;
  docstring and [python-api.md](../../docs/python-api.md).
- **Executors:** none directly; the engine already passes scheduler IDs.

## Phases

1. **Resolver and graph by ID.** Add the resolver and the resolved fields;
   move `ValidateDependencies`, `DependenciesReady`, `ExecuteJobs`,
   `projectrun.Execute`, `expandDownstream`, and `runview` wait reasons to
   them. No behavior change yet: names only. Existing tests must pass
   unchanged.
2. **Accept IDs.** Resolver accepts job IDs (D2 refusal for task IDs); D1
   namespace check; remove and rename guards (D6); copy remap (D4); export
   (D5); display (D7).
3. **Interfaces and docs.** CLI help, MCP schema descriptions, Python
   docstring; [RUNNING.md](../../docs/RUNNING.md#dependencies-and-stages),
   [CONCEPTS.md](../../docs/CONCEPTS.md), [MCP.md](../../docs/MCP.md),
   [python-api.md](../../docs/python-api.md), and the generated CLI
   reference.
4. **Contract and conformance.** New RUN-37 beside RUN-7 in
   [contracts/02-run-lifecycle-and-execution.md](../../contracts/02-run-lifecycle-and-execution.md)
   and the status table: "`--depends-on` and `--depends-on-finished` accept a
   job ID in the queue as well as a name: a plain job's or matrix member's ID
   stands for that job, an array's ID for all its tasks; an array task's ID
   and a name equal to a job ID are refused; the reference survives a rename
   and a colliding `copy`."

## Tests

- Unit (`model`): resolver table over plain, array, matrix member, stage
  member, unnamed job; ID and name references mixed; unknown ID; self
  reference by ID; cycle through one name and one ID; task ID refused;
  name equal to an ID refused.
- Unit (`queueedit`): copy with a colliding ID rewrites references; omitted
  ID-referenced prerequisite follows the existing rule.
- Unit (`workflow`): export of an ID reference to a named and to an unnamed
  job.
- Conformance (RUN-37), one table test through the binary: an unnamed
  prerequisite referenced by ID blocks its dependent when it fails and lets
  it run when it succeeds, for `--depends-on` and `--depends-on-finished`;
  array ID waits for every task; matrix member ID waits only for that
  member; rerun of the prerequisite (`run -j ID`) reruns the dependent;
  rename of the target keeps the dependency; `remove` of the target is
  refused. One MCP case: `add` twice, the second `depends_on` the first's
  returned ID.
- `go test ./conformance`, then `scripts/check.sh`.

## Non-goals

- Dependencies on a single array task by ID (D2).
- Job IDs in `--depends-on-task` (D3).
- References to jobs of another project or run.

## Implementation notes

- **D1 narrowed.** A job named as its own ID is accepted: both readings name
  the same job, and test fixtures (and possibly users) do this. Refused: a
  job, stage, or matrix name that is the ID of another job or of an array
  task. `copy` can still produce such a name when it gives a copied job a new
  ID and another copied job is named as the old one; validation refuses that
  copy, as it refuses any copy that leaves an invalid queue.
- **D1 regeneration** is in `add` only (`newUnusedJobID`, bounded to 100
  attempts, then an error). `copy` and `import` rely on validation; with
  9 random hex characters a collision with a name is not expected.
- **The resolver is exported** as `model.ResolvePrerequisites`, so engine
  tests that build `JobSpec`s by hand resolve them as `QueueToJobs` does.
  `ExecuteJobs` no longer takes a name map. `model.DependenciesReady`, which
  had no production caller, was removed with its two tests.
- **D7 on the Web:** the Web UI shows dependencies only in table columns and
  in the editable queue field, both raw, so it has no change. The `show JOB`
  details (queue and run) add the name after an ID.

