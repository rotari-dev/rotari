# Plan: Task-to-Task Dependencies for Arrays and Matrices

Created: 2026-12-09
Status: done. Implemented 2026-12-09 (`d2146ef0`); see [work-log.md](work-log.md)

Last of the six plans from the 2026-12-09 Slurm GPU feedback; see
[array concurrency](../2026-12-09-array-concurrency/plan.md) for the list.
Placed last because the user's final recipe (150 GSS tasks feeding 20 ASR
tasks, each ASR task reading several GSS groups) needs the whole GSS array
anyway and cannot use this feature; it matters for pipelines whose stages
split the same way, and for per-hyperparameter chains such as train → eval.

## Problem

A dependency on an array or a matrix waits for all of it: "a named array
job's name stands for all of its tasks, as a stage name stands for its jobs
and a matrix name for its members" (RUN-7,
[docs/RUNNING.md](../../docs/RUNNING.md#dependencies-and-stages)).

- **Arrays.** When two arrays split the work identically, task `i` of the
  second needs only task `i` of the first, yet one slow task of the first
  holds back every task of the second.
- **Matrices.** With `train` and `eval` both over `lr=0.1,0.01`,
  `eval-lr0.1` waits for `train-lr0.01` too. Today the only way around it is
  to add each `eval` member by hand with `--depends-on train-lr0.1`.

## Purpose and scope

One option, `--depends-on-task NAME`, by which each task of an array and
each member of a matrix waits only for its counterpart in `NAME` (decided
2026-12-09: one option for arrays and matrices). Here "task" means an array
task or a matrix member.

### Non-goals

- Index arithmetic or arbitrary N:M mappings between arrays (task 5 waits
  for tasks 25-29). The 150 → 20 split of the feedback is such a case; it
  keeps `--depends-on`. A mapping syntax can be planned separately if needed.
- Scheduler-side dependencies (Slurm `aftercorr`). rotari decides readiness
  itself and keeps doing so; see decision 5 for native array submission.

## Interface (decided)

```sh
# Arrays split the same way: asr[i] waits for gss[i].
rotari add --job-name gss --array 0-149 ./gss.sh
rotari add --job-name asr --array 0-149 --depends-on-task gss ./asr.sh

# Matrices: eval-lr0.1 waits for train-lr0.1 only.
rotari add --job-name train --matrix lr=0.1,0.01 ./train.sh
rotari add --job-name eval  --matrix lr=0.1,0.01 --depends-on-task train ./eval.sh
```

- `--depends-on-task NAME` (counterpart must succeed) and
  `--depends-on-task-finished NAME` (counterpart must finish, whatever its
  result). Repeatable; combinable with `--depends-on`, `--depends-on-finished`,
  and stages. A name cannot appear in both a task and a whole-job option.
- `change --depends-on-task` / `--clear-depends-on-task` (and the
  `-finished` pair); manifests `depends_on_task` /
  `depends_on_task_finished`; `export` writes them back; Python client through
  the generated CLI.
- `show` lists the dependency as `task:gss` on the array or matrix row, and
  each task's resolved counterparts (`gss[7]`, `train-lr0.1`) in the wide
  view, `show JOB`, `show --json`, and `/api/run`.

## Matching rules (decided)

The counterpart of a task is found by what the two jobs share; the rules are
implemented once in the queue model (`internal/model`, beside the existing
`QueueToJobs` expansion of RUN-7) and used by every command.

1. **Array → array:** both must be arrays with exactly the same set of task
   IDs; task `i` waits for task `i`.
2. **Matrix → matrix:** the jobs must share at least one matrix key. A
   member waits for every member of `NAME` whose values for the shared keys
   equal its own. So the sizes may differ: if `train` is `lr × seed` (4
   members) and `eval` is `lr` only (2 members), `eval-lr0.1` waits for both
   `lr=0.1` members of `train`. Every member must find at least one
   counterpart.
3. **Matrix of arrays:** both rules together: the same matrix values on the
   shared keys and the same task ID.
4. **Anything else is an error**, checked when the job is added or changed
   and again when a run starts (the prerequisite may have been changed or
   removed since): a plain job on either side, arrays with different task
   ID sets, matrices with no shared key, a member without a counterpart
   (including one left out by `--matrix-exclude`), an array on one side and
   a matrix without arrays on the other. Nothing is silently treated as
   satisfied. The error names the reason and suggests `--depends-on NAME`,
   which waits for all of `NAME`.

A per-array concurrency limit
([array concurrency](../2026-12-09-array-concurrency/plan.md)) does not
interact with matching: the dependency says which counterpart a task waits
for, the limit how many tasks run at once.

## Decisions

Decided 2026-12-09 with the user.

1. **One option for both kinds**, with the matching rules above.
2. **Validation** at add/change and at run start (rule 4).
3. **Failure propagation.** If a task's counterpart fails finally (after
   retries, and after any [conditional retry](../2026-12-09-conditional-retry/plan.md)
   rule), only that task is blocked; other tasks continue. With rule 2's
   several counterparts, one final failure among them blocks the task (for
   `--depends-on-task`), as `--depends-on` does for a stage.
4. **Reruns and selection.** A filtered rerun (`run --failed`, `retry`,
   `--partial-array`) that re-executes a counterpart also re-executes the
   tasks depending on it, as `--depends-on-finished` dependents are already
   re-executed; a carried counterpart satisfies its dependents. `copy` of a
   subset keeps the dependency only if every copied task still has its
   counterparts; otherwise it rewrites or removes the dependency with the
   rule `copy` already uses for removed prerequisites and for partial
   matrices. These selection rules belong to `internal/jobfilter` /
   `queueedit`, used by `show`, `copy`, `run`, and `retry` alike.
5. **Native array submission.** Dependent array tasks become ready one at a
   time, so the dispatcher's "tasks ready together go as one native array"
   rarely applies, and each task is one `sbatch`. Accept individual
   submissions first (the submission interval and `--batch-concurrency`
   already protect the scheduler); measure with 150 tasks; only if needed,
   gather tasks that become ready within a short window into one sparse
   native array where the executor supports it. Matrix members are
   independent jobs already; nothing changes for them.
6. **Resubmitted counterparts.** A counterpart being
   [resubmitted](../2026-12-09-cancel-and-resubmit/plan.md) is not final, so
   its dependents keep waiting; dependents it had blocked are reopened.

## Variants to cover

Array → array (contiguous and sparse IDs); matrix → matrix with the same
keys, a subset of keys, and no shared key; matrix with `--matrix-exclude`;
matrix of arrays; mixed with `--depends-on` and stages;
`--depends-on-task-finished`; counterpart retried, cancelled, resubmitted,
carried; local and scheduler executors; queue view vs run view of
dependencies; manifests and export round trip.

## Contracts and documentation

- New RUN contract beside RUN-7: "With `--depends-on-task`, an array task
  waits only for the task of the same ID, and a matrix member only for the
  members with the same values of the shared keys; a final failure blocks
  only the tasks that depend on it; unmatched jobs are rejected."
  Conformance with the local executor: (a) arrays: prerequisite task 0
  sleeps, task 1 does not; dependent task 1 must start before prerequisite
  task 0 finishes; (b) matrices: the same with `lr` members; (c) a
  mismatched pair is rejected at `add` and at `run`.
- Docs: [RUNNING.md](../../docs/RUNNING.md#dependencies-and-stages) (with
  the tables of what matches and what is rejected),
  [RECOVERING.md](../../docs/RECOVERING.md) (rerun rules),
  [WORKFLOW_MANIFESTS.md](../../docs/WORKFLOW_MANIFESTS.md), CLI reference,
  FAQ "How do I make eval-lr0.1 wait only for train-lr0.1?".

## Implementation phases

1. Queue model: matching rules and validation, CLI, manifests, export.
2. Engine readiness and blocking per task (decision 3).
3. Rerun, carry, and copy rules (decision 4) with selection tests.
4. Views and docs; measure submission load (decision 5).

## Tests and validation

- Unit: every matching rule and every rejection in rule 4; readiness and
  blocking per task, including several counterparts.
- Selection: filtered reruns re-execute dependents; copy subsets of arrays
  and matrices.
- Conformance as above.
