# Plan: Task-to-Task Dependencies Between Arrays

Created: 2026-12-09
Status: Proposed; implementation not started

Last of the six plans from the 2026-12-09 Slurm GPU feedback; see
[array concurrency](../2026-12-09-array-concurrency/plan.md) for the list.
Placed last because the user's final recipe (150 GSS tasks feeding 20 ASR
tasks, each ASR task reading several GSS groups) needs the whole GSS array
anyway; this plan matters for pipelines whose stages split the same way.

## Problem

When two arrays split the work identically, task `i` of the second only
needs task `i` of the first. Today a dependency on an array waits for all of
its tasks: "A named array job's name in a dependency stands for all of its
tasks" (RUN-7, [docs/RUNNING.md](../../docs/RUNNING.md#dependencies-and-stages)).
One slow task at the end of the first array therefore holds back every task
of the second.

## Purpose and scope

Let an array depend on another array task by task: task `i` of the dependent
starts when task `i` of the prerequisite has succeeded (or finished, for the
"finished" variant).

### Non-goals

- Arbitrary N:M mappings (task 5 depends on tasks 10-19). They can be
  expressed later as a mapping file; the 1:1 case comes first.
- Using scheduler-side dependencies (Slurm `aftercorr`). rotari decides
  readiness itself today and keeps doing so; see decision 4 for the effect
  on native array submission.

## Proposed interface

- `rotari add --array 0-149 --depends-on-task gss ./asr.sh`
  and `--depends-on-task-finished gss` (the `--depends-on-finished`
  counterpart). Repeatable; can be combined with plain `--depends-on`.
- `change --depends-on-task` / `--clear-depends-on-task`; manifests
  `depends_on_task` / `depends_on_task_finished`; `export` writes them.
- `show` lists the prerequisite as `gss[i]` for each task (wide view
  expands it), the array row as `task:gss`; the same in `show --json` and
  `/api/run`.

## Decisions to make

1. **Matching task IDs.** Proposed: the prerequisite must be an array with
   exactly the same task ID set; anything else is an error when the job is
   added or changed and again when a run starts (the prerequisite may have
   been changed since). No silent "missing tasks are satisfied".
2. **Matrix arrays.** If both jobs are matrices of arrays, pair task `i` of
   matrix member `m` with task `i` of the member with the same matrix
   values; reject when the matrices differ. Keep this rule in the queue
   model, not in each command.
3. **Failure propagation.** If prerequisite task `i` fails finally (after
   retries, and after any [conditional retry](../2026-12-09-conditional-retry/plan.md)
   rule), only dependent task `i` is blocked; the other tasks continue.
4. **Native array submission.** Dependent tasks become ready one at a time,
   so the dispatcher's "tasks that are ready together go as one native
   array" rarely applies and each task would be one `sbatch`. Options:
   - (a) accept individual submissions (the submission interval and
     `--batch-concurrency` already protect the scheduler);
   - (b) gather tasks that become ready within a short window (for example
     5 s) into one sparse native array where the executor supports sparse
     arrays.
   Proposed: (a) first, measure `sbatch` load with 150 tasks, add (b) only if
   needed.
5. **Reruns and selection.** A filtered rerun (`run --failed`, `retry`,
   `--partial-array`) that re-executes prerequisite task `i` also
   re-executes dependent task `i`, as `--depends-on-finished` dependents
   already are re-executed; a carried prerequisite task satisfies its
   dependent task. `copy` of a subset keeps the pairing only if both sides
   keep the same task IDs, and otherwise rewrites or removes the dependency
   with the rule `copy` already uses for removed prerequisites. These
   selection rules belong to `internal/jobfilter` / `queueedit`, used by
   `show`, `copy`, `run`, and `retry` alike (project invariant).
6. **Per-array concurrency.** With
   [array concurrency](../2026-12-09-array-concurrency/plan.md), the
   dependent's limit gates its ready tasks as usual; no interaction beyond
   the shared gate.

## Variants to cover

Array → array (same IDs, sparse IDs), matrix of arrays, mixed with plain
`--depends-on` and stages, `--depends-on-task-finished`; prerequisite task
retried, cancelled, resubmitted
([cancel and resubmit](../2026-12-09-cancel-and-resubmit/plan.md): not
final, so the dependent keeps waiting); carried prerequisite tasks; local
and scheduler executors; queue view vs run view of dependencies.

## Contracts and documentation

- New RUN contract beside RUN-7: "With `--depends-on-task`, dependent task
  `i` waits only for prerequisite task `i`; a final failure of task `i`
  blocks only dependent task `i`." Conformance with the local executor:
  prerequisite task 0 sleeps, task 1 does not; dependent task 1 must start
  before prerequisite task 0 finishes.
- Docs: [RUNNING.md](../../docs/RUNNING.md#dependencies-and-stages),
  [RECOVERING.md](../../docs/RECOVERING.md) (rerun rules),
  [WORKFLOW_MANIFESTS.md](../../docs/WORKFLOW_MANIFESTS.md), CLI reference.

## Implementation phases

1. Queue model, validation (decisions 1-2), CLI, manifests, export.
2. Engine readiness and blocking per task (decision 3).
3. Rerun/carry/copy rules (decision 5) with selection tests.
4. Views and docs; measure submission load (decision 4).

## Tests and validation

- Unit: validation errors for mismatched IDs and matrices; readiness per
  task; blocking per task.
- Selection: filtered reruns re-execute pairs; copy subsets.
- Conformance as above.
