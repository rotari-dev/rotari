# Plan: Conditional Retries

Created: 2026-12-09
Status: done. Implemented 2026-12-09 (`b6b4599a`); design decided 2026-12-09 (the user accepted the proposed interface and every proposed decision). See [work-log.md](work-log.md).

Third of the six plans from the 2026-12-09 Slurm GPU feedback; see
[array concurrency](../2026-12-09-array-concurrency/plan.md) for the list.

## Problem

With `run --retry 1`, every failure was retried once, including failures
that fail the same way every time (bad input, a missing file, a code bug).
Those retries spent GPU hours for nothing. rotari already classifies
failures, but retry decisions do not use the classification:

- `ShouldRetry` in
  [internal/projectrun/execute.go](../../internal/projectrun/execute.go)
  refuses only explicitly cancelled jobs (CAN-4); every other failure is
  retried while the limit allows.
- Failure kinds (`timeout`, `oom`, `signal`, `error`, `cancelled`,
  `blocked`; [internal/model/failure_kind.go](../../internal/model/failure_kind.go))
  and failure causes from diagnosis rules (such as
  `cuda-gpu-memory-exhausted`) exist and are selectable with
  `--filter-exit-code`, `--filter-failure-kind`, `--filter-failure-cause`.
- Diagnosis runs in `FinalResult`, after the retry decision, so the result
  `ShouldRetry` sees has no diagnosis yet.

## Purpose and scope

Let a job or run say which failures to retry and which to stop on, using the
same conditions the filters already understand. Without the new options,
behavior is unchanged: every failure except a cancel is retried.

### Non-goals

- Guessing which failures are transient. rotari does not change the default;
  the user states the rule.
- Different retry limits per cause (one limit; conditions only gate it).
- Retrying cancels; that is
  [cancel and resubmit](../2026-12-09-cancel-and-resubmit/plan.md).

## Interface (decided)

Two repeatable options, on `add`/`change` (per job) and `run`/`retry` (run
default, replaced per job as `--retry` is):

- `--retry-on CONDITION`: retry only failures matching one of these;
- `--no-retry-on CONDITION`: never retry failures matching one of these;
  checked first.

`CONDITION` is `exit:N[,N...]`, `kind:KIND`, or `cause:NAME`, with the same
values and validation as `--filter-exit-code`, `--filter-failure-kind`, and
`--filter-failure-cause`. Unknown kinds or causes are errors, not ignored.
`change --clear-retry-on` removes both lists. Manifests: `retry_on` and
`no_retry_on` lists; `export` writes them back.

Typical uses:

```sh
# The script exits 3 for bad input: do not retry it.
rotari add --retry 2 --no-retry-on exit:3 ./asr.sh
# Retry only node trouble and timeouts.
rotari run --retry 1 --retry-on kind:signal --retry-on kind:timeout \
  --retry-on cause:cuda-error
```

The docs should recommend exit codes the job controls (deterministic) over
causes from log diagnosis (heuristic), and say that a `cause:` condition
depends on the diagnosis rules of the rotari version that runs the job.

## Decisions

Decided 2026-12-09: the user accepted each item as proposed.

1. **One matcher.** The conditions are the result conditions of
   `jobfilter.Filter` (`matchesResult`). Expose a narrow function from
   `internal/jobfilter` (for example `RetryRule.Allows(result)`) built on the
   same code, so retry and selection cannot disagree about what `kind:oom`
   means. Do not export `matchesResult` itself.
2. **Diagnose before deciding.** Move (or duplicate as a pure call) the
   diagnosis of a failed attempt ahead of `ShouldRetry`, so `cause:` and
   log-derived kinds (an OOM seen only in the log) are available. The final
   result keeps the same diagnosis; it must not be computed twice with
   different rules.
3. **Recording why a retry was skipped.** When a rule stops a retry, record
   it on the final result (for example `retry_skipped: "no-retry-on exit:3"`)
   and show it in `show JOB`, `show --json`, `/api/run`, and the run summary.
   Without it, "the run did not retry" looks like a bug.
4. **`--depends-on-finished` waiters.** A dependent currently waits while a
   failed prerequisite "still has `run --retry` attempts left". With rules,
   "attempts left" must also mean "the rule allows a retry", or dependents
   wait on a retry that never happens. Use the same function.
5. **`wait --until-failure` (RUN-6)** returns at a final failure; a failure
   stopped by a rule is final at once.

## Variants to cover

Plain jobs, array tasks (rules are per array job and apply to each task),
matrix members (inherit from the matrix job); run default vs job override;
`retry -1` (unlimited) with `--retry-on`; carried results (not retried, no
change); local and scheduler executors (diagnosis reads the attempt's log,
which for remote executors may not be readable: then `cause:` cannot match,
and the decision must say so in `retry_skipped` / a warning rather than
silently treating it as "no match").

## Contracts and documentation

- RUN-2 gains a sibling: "`--no-retry-on` stops retries of matching
  failures and `--retry-on` limits them to matching ones; the final result
  records the rule that stopped a retry." Conformance tests with the local
  executor: a job exiting 3 with `--retry 2 --no-retry-on exit:3` runs once;
  a job exiting 1 with `--retry-on exit:2` runs once; one exiting 2 runs
  three times.
- Docs: [RUNNING.md](../../docs/RUNNING.md#automatic-retries),
  [WORKFLOW_MANIFESTS.md](../../docs/WORKFLOW_MANIFESTS.md), CLI reference,
  FAQ "How do I avoid retrying failures that will fail again?".

## Implementation phases

1. Model and validation (`QueuedCommand`, `JobSpec`, run options), CLI,
   manifests, export, `copy` keeps the rules.
2. `internal/jobfilter` retry rule + tests sharing the filter's cases.
3. Engine: diagnose-before-decide, rule check in `ShouldRetry`, the
   `--depends-on-finished` "attempts left" check, `retry_skipped` record.
4. Views (CLI, JSON, Web) and docs.

## Tests and validation

- Unit: every condition form, precedence of `--no-retry-on`, job override of
  run default, unreadable log with `cause:`.
- Engine: dependents of a rule-stopped prerequisite start immediately.
- Conformance tests above.
