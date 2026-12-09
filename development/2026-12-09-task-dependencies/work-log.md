# Work log: Task-to-Task Dependencies for Arrays and Matrices

## 2026-12-09 12:58 — `d2146ef0` Let tasks wait only for their counterparts

- **Change:** `add --depends-on-task NAME` and `--depends-on-task-finished
  NAME` (repeatable); `change` with those and `--clear-depends-on-task` /
  `--clear-depends-on-task-finished`; manifests `depends_on_task` /
  `depends_on_task_finished`, written back by `export` (and in its
  templates); `/api/change` fields; the Python client through the generated
  CLI. The matching rules live once in
  `internal/model/task_dependencies.go`: array → array with the same task
  IDs, matrix → matrix on the shared keys (several counterparts allowed),
  matrix of arrays → both; everything else refused with a reason and the
  `--depends-on` suggestion. `QueueToJobs` adds each job's counterparts to
  its `DependsOn` / `DependsOnFinished`, so the engine's readiness and
  blocking, cycle detection, reruns (`expandDownstream`), and resubmit
  reopening treat counterparts as ordinary prerequisites; a job whose rules
  fail where nothing reports it gets an unsatisfiable dependency instead of
  none. Validation: `ValidateQueueDependencies` (change, remove, copy,
  manifests, run start); `add` checks against jobs already queued and
  accepts names added later. `remove` and rename refuse to drop a name a
  task dependency uses. `copy` (`queueedit`) checks omitted counterparts
  (succeeded, or finished), keeps the dependency when the copy still
  matches task by task, drops it when every counterpart is omitted,
  rewrites a matrix member left without its matrix to depend on its copied
  counterparts by name, and refuses arrays whose copied tasks no longer
  match. Views: `task:NAME` / `finished:task:NAME` in the declared
  (default) dependency column and the Web queue editor; resolved
  counterparts (`gss[7]`) in `show --wide`, `show JOB`, `show --json`, and
  `/api/run`; `depends_on_task` on JobSpec and the Web job. `show --json` of
  one queued job now expands the whole queue so counterparts resolve.
  Contract RUN-22. Docs: RUNNING ("Task-to-task dependencies" with the
  matching table), RECOVERING (rerun and copy rules), WORKFLOW_MANIFESTS,
  FAQ, generated CLI reference and Python API; flag-pair inventory (10,084
  pairs) and samples.
- **Reason:** plan interface, matching rules, and decisions 1-6.
- **Plan impact:**
  - Decision 5's measurement with 150 tasks was not done; dependent tasks
    are submitted one at a time, as the plan's first step accepts, and
    RUNNING says so.
  - Validation at `add` accepts a NAME not yet queued (as `--depends-on`
    does); the run start checks it.
  - A rewritten copy of a partial matrix uses `--depends-on` names, so the
    copied queue shows `train-lr0.1` rather than `task:train`.
  - `change` of part of a matrix clears its provenance, after which a task
    dependency on it is refused; the user re-adds or clears it.
- **Validation:** `go vet ./...` and `go test ./...` (conformance
  included) passed except one pair-edit case, `--depends-on-task` with
  `--depends-on-task-finished` on the same name, an explicit refusal the
  harness did not yet classify; after classifying it the pairedits package
  was rerun and passed. Web typecheck, ruff, and the Python tests (65
  passed) passed. New `TestTaskDependenciesWaitOnlyForCounterparts`
  (arrays and matrices: the dependent's second task releases the
  prerequisite's first, which would otherwise time out),
  `TestTaskDependencyFailureBlocksOnlyItsCounterparts` (blocking per task,
  refusals at add and run), model rule and rejection tests, copy tests,
  `TestPlanRerunExecutesOnlyTheTasksThatDependOnARerunTask`, and a manifest
  round trip.
- **Remaining:** measuring submission load with 150 dependent tasks on a
  real scheduler; optional gathering of tasks ready together into one
  sparse native array.
