# Plan: Identify the saved run and the queue it leaves untouched

Created: 2026-12-18
Status: done. Implemented 2026-12-18. Selection and queue consumption are unchanged.
See the [work log](work-log.md) for validation.

## Problem

In E-531 a queue had been repaired with `change`, but `retry --run-id R`
would have retried the old definitions. This does not necessarily rerun
every job: the retry selection still applies, **to R**. In contrast, plain
`retry` uses a non-empty queue. [RUN-13 and RUN-14](../../contracts/02-run-lifecycle-and-execution.md)
protect the next queue and report the opposite case (source jobs omitted
by a queue). Neither is a reason to merge two sets of definitions.

## Decision

Show one informational line when `run` or `retry` takes a same-project
saved snapshot instead of a non-empty next queue. Use the effective source
policy, including `latest` and a run ID supplied by the environment. A
non-empty queue is sufficient: it might be an unrelated batch or an
identical copy, so say **not used**, not **changes detected**. Do not
compare fingerprints: scheduling edits can matter even when they match.

> Using saved run A. The 3 queued jobs and their edits will stay in the queue and won't be used for this run.

Use the resolved run ID, not the literal `latest`. Keeping the next batch
ready while retrying an earlier one is [intentional](../2026-10-05-work-during-runs/plan.md).
Do not prompt, label this a warning, suggest dropping `--run-id`, or change
which jobs run.

After a successful `change --run-id R` (or `change -r R`), keep the
restoration count and per-job changes, then print this line once:

> Only the queue was changed. The saved run is unchanged.

The run is the source, not the edit target. Omit this confirmation for
ordinary queue edits, `--dry-run`, `--quiet` and failed edits.

## Implementation and acceptance

1. In [PlanRun](../../internal/projectrun/plan.go), use the pre-snapshot
   job count (expanded as in [change](../../internal/queueops/change.go))
   and `SourceCopyRun` under the project lock. Exclude a
   foreign project, an empty queue and automatic `SourceCopyIfEmpty`.
   Carry the count alongside the resolved source ID, separate from
   warnings and the opposite `UsedQueueWithSource` / `OmittedSourceJobs`
   case. Keep the RUN-23 no-match error unchanged.
2. Verify [CLI preview and receipt](../../cmd/rotari/run_command.go),
   [supervisor acceptance](../../internal/supervisor/run.go), both MCP
   profiles and Python convey the same facts, including async starts.
   Render once per text response, with singular wording for one job.
   Keep JSON structured, with no text prepended. No additional Web start path.
3. Extend [RUN-13 tests](../../conformance/02-lifecycle/lifecycle_test.go)
   with a job that fails in R but succeeds after a queue edit. Preview
   and start from R: identify R and the queued job count, execute the old
   command and leave the queue byte-identical. Then retry without R:
   execute the edit, consume the queue
   and keep successful siblings carried. Cover an older run, `latest`,
   unrelated queued jobs, empty queue, no match and MCP preview/start.
4. Add the confirmation to the [change command](../../cmd/rotari/change.go)
   before [guarded output](../../cmd/rotari/guard.go) so `revision=` stays
   last. Extend [CLI-7 tests](../../conformance/03-interfaces/guard_test.go)
   to cover a multi-job edit, the exclusions above and an unchanged saved
   snapshot. Keep `remove` output unchanged.
5. In [recovery guidance](../../docs/RECOVERING.md) distinguish restoring
   a run with `change --run-id` (replaces the queue) from starting with
   `retry --run-id` (bypasses it). Include the evaluation-only case:
   `change -p P -j JOB --clear-require-written` on a staged job, then
   `retry -p P --dry-run` without a run ID. This edits the definition for
   the new run, not the original or an automatic retry inside a run.
   Update CLI-7 and RUN-13 coverage, [MCP guidance](../../docs/MCP.md) and release notes.

## Recovery examples checked during planning

These work today within one project. Start with an **empty next queue**,
no inherited run selector and a settled source. Check the preview before
starting. Neither example needs a dependency across live runs.

- Partial replacement (E-557, E-364): `rotari copy -p P -r R --success`,
  add the replacement training job, then add the aggregate with
  `--depends-on` for both the copied and new jobs. Use `rotari retry -p P`
  without `-r`, not an unfiltered `run`. In a local trial with successful
  `a` and failed `b`, the preview said `would execute 2 of 3 job(s),
  carrying 1 result(s)`. The execution log across both runs was `a`, `b`
  (replacement), `aggregate`; `a` did not execute twice. This carries
  results, not files. The aggregate must still be able to read the outputs.
- Evaluation only: `rotari change -p P -r R -j JOB --clear-require-written`
  restores the batch and edits just that job. The trial failed first on a
  missing `summary.json`, then passed with `rotari retry -p P` without
  re-adding it. If the queue is already staged, omit `-r R` on `change`
  to keep the other edits. This is not a one-attempt exemption: a future
  copy of the edited definition will also lack the requirement.
