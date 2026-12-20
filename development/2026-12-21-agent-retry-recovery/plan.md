# Safe retries and experiment recovery across agent sessions

Created 2026-12-21. Status: implemented through the phase 4 **manual CLI
pilot**. See the [work log](work-log.md) for commits and validation and
[Recover only missing evaluations](../../docs/RECOVERING.md#recover-only-missing-evaluations)
for the goal format and approval procedure.

1. Restored origins follow the selected settled results. CLI and MCP
   previews expose the producing attempts and bind them to the revision.
2. A command replacement mixed with edits requires `--`. The operator
   withdrew the cancellation report; `lineage --latest` was correct.
3. Guarded async starts can recover a lost reply. Independent experiment
   plans also respect existing reservations in the same project.
4. `rotari experiment` verifies outputs and submits only reviewed missing
   evaluations. This is not automatic reconciliation or site authorization.

The E-735 request pair, the site's service restart, the actual evaluation
format and operator rules still need field evidence. No real GPU jobs
were submitted to validate this pilot.

## Goal

An agent taking over an experiment should be able to explain which work
will run, which results will be reused, and why, without reading internal
JSON files or reconstructing the previous chat. Two agents trying to
recover the same work should not submit it twice.

Keep three questions separate:

1. **What happened to this attempt?** Preserve its exit, cancellation,
   output checks and diagnosis, even if a later attempt succeeds.
2. **What would this retry carry?** Resolve the result from the selected
   snapshot or queue, not from the newest success anywhere in the lineage.
3. **Is the experiment's goal met?** A verified artifact may satisfy the
   goal even if the producing process later failed. Conversely, a successful
   process or an existing file alone need not satisfy it.

Keep the useful parts of the overnight workflow: failure groups, early
failures by node, suggested fixes, readable state, dry runs and revision
guards. Build on the [lineage work](../2026-12-19-agent-feedback-lineage/plan.md)
and [saved-run and queue distinction](../2026-12-18-saved-run-queue-warning/plan.md).
The first fixes must not wait for a new experiment model.

## 1. Restore the requested results and show the actual plan

### Incident evidence (operator review, December 21)

- **cap-e671:** In `20261220-092854-4294b2c6`, eight jobs finished before
  the 18:46 cancellation. Slurm recorded `COMPLETED 0:0` and rotari recorded
  `finished`, exit 0. Only `3bc7c3cd2` and `c0bbb412c` were cancelled.
  At 18:48 `lineage --latest` correctly counted **10 successes**: two
  earlier successes plus these eight.
- After `change -r 20261220-092854-4294b2c6 -j 3bc7c3cd2 ...`, the operator
  retried the two cancelled jobs and `24b2a5c08`. The preview correctly
  counted **10 carried jobs**, but eight had stale origins. For example,
  the queue and `20261220-094901-8c5c7d6f`'s `carried.json` pointed to
  `att_20261219-040352-0aa30534-b39c148f6-0` (exit 137) instead of
  `att_20261220-092854-4294b2c6-b39c148f6-0` (exit 0).
- **cap-e687:** After `20261220-092855-e75a7e4b`, the next run
  `20261220-094902-50ea2ebc` carried `fd437c714` and `7729b2828` from
  attempt 1 of `20261219-071954-7bfcf206` (exit 137). E-676 remains a
  similar report without an attempt-level trace.

The counts answer different questions. Compare the producing attempt and
verdict **per job**, not just the number of results.

### Minimal reproduction before the fix

The stale result does not require Slurm or cancellation:

| Step | A | B |
| --- | --- | --- |
| R1 | exits 137 | succeeds |
| R2: retry only A | succeeds | carried from R1 |
| `change -r R2 --job-name B --tag check=1`, then `retry --job-name B --dry-run --json` | not listed; `carried: 1`, `source_run_id: R2` | selected |
| Apply that retry before the fix | **failed, carried from R1** | succeeds |
| Apply that retry after the fix | **success, carried from R2** | succeeds |
| Control: `copy -r R2` into an empty queue, same edit without `-r`, same retry | **success, carried from R2** | succeeds |

Direct `retry -r R2 --job-name B` also keeps A's success but does not use
queue edits. On older versions, use the control when edits are needed.

### Restore semantics

Previously, [restoreSnapshot](../../internal/queueops/change.go) read the
commands that entered R2 and cleared status marks, leaving A's incoming R1
origin. [Retry planning](../../internal/run/rerun.go) correctly followed
that origin. The fix changes restoration, not the precedence of pinned
results. A completed cancellation leaves a finished run with a summary
([CAN-2](../../contracts/02-run-lifecycle-and-execution.md)), unlike an
interrupted run that might still have live jobs.

- Share the result and task-origin resolution of [copy](../../internal/queueops/copy.go)
  when `change -r` or [remove -r](../../internal/queueops/remove.go) restores
  a snapshot. Keep the requested definitions, IDs, dependency edges and
  queue replacement semantics. Restore and edit atomically; an invalid
  edit must leave the previous queue intact.
- Use R2's resolved result for work R2 executed. For work R2 carried,
  retain the link to the producing attempt. A job with no result in R2
  must not silently regain an older result. Preserve the effective verdict
  of an accepted or marked result separately from its original exit.
- Ordinary edits of an existing queue must still preserve explicit origins,
  including imported or pinned older attempts. Do not rebase other queued
  jobs on the latest run or change how a saved-run retry bypasses the queue.

### Preview and guard

Derive one ordered set of rows from the final [run plan](../../internal/projectrun/plan.go),
after dependency expansion and array selection. Keep the integer `carried`
and add `carried_jobs` to CLI JSON and MCP previews. Example for the fixed
case (illustrative IDs):

```json
{
  "source_run_id": "R2",
  "carried": 1,
  "carried_jobs": [
    {
      "job_id": "A", "job_name": "train",
      "run_id": "R2", "source_job_id": "A", "attempt_id": "A2",
      "status": "success", "exit_code": 0
    }
  ]
}
```

`run_id` identifies the producer, not necessarily `source_run_id`. Show
the effective status and distinguish explicit acceptance from process
success. Represent absent attempt evidence explicitly, never as exit 0.
In text, summarize by status and call out every non-success with its source.
Bounded MCP responses must indicate omissions and provide a way to inspect
all rows. Do not include command arguments or environment values.

Extend [PlanRevision](../../internal/projectrun/plan_revision.go) beyond
the carried ID set to cover the source and verdict shown per job. Reject
a changed plan before consuming the queue or submitting work, even when
the counts and IDs match. A revision prevents a stale apply; it does not
prevent a second agent from independently planning the same work.

**Exit criteria:** turn the table into a failing binary regression before
the fix. Also reverse A's outcomes so a newer failure cannot be hidden by
an older success. Check a carried chain, marks, no attempt, explicit pins,
matrix members, partial and whole arrays, and rerun dependents. Compare
preview rows with the accepted plan and persisted results, including on
the next retry. Exercise both MCP profiles and all restore callers.

## 2. Verify cancellation and prevent accidental command replacement

**Cancellation report withdrawn.** The cap-e671 evidence above requires
no change to cancellation or [CLI-50 matching](../../internal/runlineage/latest.go).
The [local regression](../../conformance/02-lifecycle/retry_provenance_test.go)
`TestChangeRestoreKeepsSuccessBeforeRunCancellation` carries one earlier
success, replaces an exit 137 with a success, then cancels a running
dependent. Before the fix, the success count was correct but `change -r`
restored the failed attempt. With the fix, the restored origin, retry
preview and saved carried results retain the correct producing attempts.

**Command replacement: reproduced for a single job.** An unquoted
`--set-executor-option=$EX` split into an option and a new command. Even
a trailing `--dry-run` became part of that command and the edit took effect.
The reported 13 edits were not reproduced as one bulk edit; `--all` refused.

- A replacement command combined
  with other edits must follow `--`. Ambiguous input is rejected before
  restoring or writing the queue; an explicit separator still permits
  combined edits, while command-only replacement stays compatible. The
  conformance test reproduces split words plus trailing `--dry-run` using
  the real CLI and verifies the queue is byte-for-byte unchanged.
- Keep [MCP change](../2026-12-19-executor-option-edits/plan.md) narrow:
  structured fields, one job, no implicit command replacement. Test quoted
  values, split words, trailing guard flags and explicit `--` through the
  real CLI. Verify rejected requests leave the queue byte-for-byte unchanged.

## 3. Recover existing work before admitting new work

**E-735:** two chats reportedly retried the same experiment. Reconstruct
both requests, their source snapshots, selected jobs, revisions, start
times and scheduler IDs. Distinguish replay of one accepted request from
two fresh requests with overlapping work.

**Local behavior checked; incident still unidentified.** The passing
[`TestCompetingStartsConsumeTheQueueOnce`](../../conformance/02-lifecycle/concurrent_runs_test.go)
launches four queue-based starts at once: exactly one consumes the queue.
In contrast,
[`TestConcurrentSavedJobsKeepControlRunScoped`](../../conformance/02-lifecycle/concurrent_runs_test.go)
starts the same saved-run snapshot twice in one project; both runs are
accepted and execute their own attempts. This is supported concurrency, not
proof of what the two chats did. The run-start
[protocol](../../internal/server/protocol.go) has no request ID; the
existing [`request_id`](../../internal/model/resubmit.go) belongs to
resubmit records, not run acceptance.

- If one accepted start was repeated after its reply was lost, make the
  same guarded request return the original run. **Implemented:**
  an async `run`/`retry` uses its existing `if_revision` as the idempotency
  key and records a fingerprint of the request; an exact replay returns
  the recorded run, while changed inputs at that revision are refused. See
  RUN-49 and the CLI/MCP conformance tests.
- Two fresh ordinary previews may intentionally start overlapping work.
  A project-wide lock would break [independent runs](../2026-12-11-concurrent-project-runs/plan.md).
  **Implemented only for experiment plans:** reserve target name and
  three content digests, plus the summary path, in the accepted plan
  under the project lock. Monitor a matching reservation. Hold a
  conflicting identity, job ID or output, including an ordinary open
  run's matching declared outputs. Allow unrelated evaluations to proceed.
  For an intentional parallel replicate, use a separate target, job and
  output. After settlement, archive the old summary and preview again
  before deliberately repeating an evaluation. Never force a reservation
  out of the way just because a chat stopped responding.
- A chat disconnect or expired lease is not evidence that a scheduler job
  stopped. If submission may have succeeded but its ID was not recorded,
  hold the work for reconciliation rather than resubmitting it.

**Coordinator loss, December 19-20:** listener restart is a reported
correlation, not an established cause. Local listener-exit and takeover
tests passed. Reproduce the actual service restart separately from killing
only the listener. Record process ownership, coordinator generation, stop
evidence and surviving Slurm jobs. Prefer [continue](../2026-12-19-coordinator-adoption/plan.md)
on the same run when its preview allows takeover. Do not automate
`unlock` followed by `retry` when execution is uncertain.

**Local checks:** two CLI clients raced one guarded start and discarded
one reply. Killing the coordinator after fake Slurm accepted the job but
before its ID was recorded left one submission; takeover was refused and
replay recovered the same run. With IDs recorded, interrupted reservations
stayed held until takeover and cancellation. These tests do not establish
which case occurred at the site.

## 4. Pilot a read-only experiment plan, then one guarded apply

Use E-671 as a fixture. Declare 13 evaluation targets, the required
checkpoint `ckpt_120000`, input and evaluation versions, and expected
outputs. Treat `mem=64G` as a resource request for new work, not a reason
to invalidate a correct evaluation. The experiment must declare the
training/evaluation boundary; rotari must not infer it from shell text.

Decisions verified in the synthetic fixture, not counts from the incident:

| Decision | Targets | Evidence |
| --- | ---: | --- |
| Reuse | 9 | Matching inputs and verified complete evaluations |
| Monitor | 2 | Matching Slurm jobs are still active |
| Evaluate only | 1 | Verified checkpoint, missing evaluation |
| Hold | 1 | Summary exists but checkpoint identity is unknown |

The experiment defines validity: input identities, checkpoint identity,
evaluation code/configuration, required fields and completion evidence.
Record the validator version, evidence and producing attempt when known.
Do not treat a matching path, job fingerprint or parseable JSON as proof.
Reject partial, stale or mismatched results. Never rewrite a failed attempt
as successful merely because a usable artifact survived.

Keep [require_written](../2026-12-15-output-declarations/plan.md) about
this attempt's writes. An existing marker failed the local check; a newly
written marker passed. For evaluation-only branches, update a completion
marker only after validating the evaluation, or declare separate stage
outputs. Artifact reuse is a separate, opt-in decision.

**Pilot result:** [TestExperimentRecovery](../../conformance/02-lifecycle/experiment_test.go)
compares two identical previews and the expected decision for each target.
The approved plan ran only `eval-11`. A changed shared limit, checkpoint,
summary, reservation or edited approval invalidated the plan. Exact replay
returned the accepted run and a verified goal needed no run. Ordinary
retry's no-match behavior is unchanged.

The `evaluation-v1` validator requires a complete summary with a numeric
score, target and the three SHA-256 digests. Operators must check that the
saved `--stage evaluate` job really consumes those files and that no other
writer can change them. Only plain independent jobs with a dedicated
required summary are eligible. The new command is available through the
CLI (including Python's command interface), not a new MCP or Web action.

## Admission, rollout and limits

Before enabling automated apply, translate the relevant operator rules
(including R-53/R-54 after review) into explicit checks. Separate permission
to retry a project, protection of user-owned runs and resource ceilings.
Use trusted caller and ownership records, not agent-supplied labels. If
identity cannot be established, require operator approval. Reuse
[shared concurrency limits](../2026-12-17-shared-concurrency-limits/plan.md)
for constraints such as 50 concurrent jobs in a declared 24 GB class;
verify classification rather than trusting an optional tag. Explain each
denial at preview, enforce it at apply and record the decision.

Ship each behavior change with focused regression and conformance tests,
updated [contracts](../../contracts/README.md), user and agent recovery
guidance and a release fragment. Check CLI text/JSON, both MCP profiles,
Web/API and Python where the operation exists. Run an isolated two-session
trial before using real GPU jobs. Measure duplicate submissions, unnecessary
reruns and manual recovery steps against the incident replay.

No Kubernetes migration, mandatory resident controller, general policy
engine or unbounded retry loop. Consider continuous reconciliation only
after one-shot recovery is reliable and has explicit stop conditions,
approval rules and attempt/GPU-time budgets.
