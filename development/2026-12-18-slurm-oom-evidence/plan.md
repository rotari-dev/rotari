# Plan: Explain Slurm memory failures without an error in the log

Created: 2026-12-18
Status: done. Implemented and validated 2026-12-18.

## Gap

In E-548, E-549 and E-568 the useful evidence was in `sacct`, not the
output. [Slurm memory limit exceeded](../../internal/diagnose/default_rules.go)
already matches `out_of_memory` when accounting supplied the error.
But a [finished wrapper](../../internal/executor/scheduler_shared.go)
can return before accounting is queried, and the current
[allocation query](../../internal/executor/slurm.go) excludes steps and asks
for neither `MaxRSS` nor `ReqMem`. Check both paths; the reports alone
do not establish which one ran. Exit 137 means a kill is possible, not
that an OOM occurred.

## Decisions

1. Preserve the normal result query and wrapper precedence. For a failed
   Slurm attempt with exit 137 or an accounting OOM, collect supplemental
   evidence at completion, before diagnosis. Cover both wrapper return
   sites and accounting completion once, never query from `lineage`,
   `show` or passive lists. Skip success and explicit cancellation. Use
   the existing scheduler rate limit and a short bounded deadline, with
   at most one retry for delayed accounting. No new polling service.
2. Request parsable `JobID,State,MaxRSS,ReqMem` **including steps**.
   Match the exact allocation or array task and its own steps, not a
   prefix, sibling or parent array. Keep the allocation state and request;
   record a step OOM with its step ID even if the allocation says `FAILED`.
   Take the largest valid step RSS after unit conversion, never sum peaks.
   Record its source. Missing, ambiguous or unsupported fields are unknown,
   not zero. Record a bounded lookup error without changing the job's
   status, exit code, error or authoritative source (DUR-10/11).
3. Extend [SlurmEvidence](../../internal/model/scheduler.go) with optional
   fields. Preserve them through the [scheduler snapshot](../../internal/executor/scheduler_status.go),
   result, [jobstatus](../../internal/jobstatus/job.go) and carried attempts.
   Old runs stay readable without querying the cluster or rewriting history.
4. Feed confirmed `OUT_OF_MEMORY` into the existing diagnosis, ahead of
   generic `Process killed`, without fabricating a log line. Share the
   input between [saved analysis](../../internal/diagnose/analysis.go) and
   [current-rule selection](../../internal/diagnose/rules.go). Preserve
   [recorded cause precedence](../../internal/model/failure_cause.go) and
   distinguish an empty log from a log read error. Check the resulting
   `oom` kind and cause in filters and conditional retry, not just display.
5. Show the state, peak and request in job detail and the representative
   evidence in [failure groups](../../internal/runlineage/failures.go).
   Example: `OUT_OF_MEMORY; MaxRSS 50.1 GiB > ReqMem 48 GiB` for a
   comparable single-task, single-node request. Compare unrounded values.
   `MaxRSS` is not total cgroup usage. With per-CPU requests, multiple
   nodes/tasks or unknown units, label scopes and omit `>` unless the
   comparison is justified. Never infer or rule out OOM from RSS alone.

## Acceptance

- Fake `sacct` fixtures: wrapper 137 and ordinary log lines; no wrapper
  and terminal OOM; allocation `FAILED` with `.batch` OOM; mixed array
  tasks; delayed, missing or malformed accounting; CPU/node suffixes;
  cancellation and a non-OOM 137. Assert query bounds and no lookups on
  success, repeated reads or carried jobs. Retain original terminal facts.
- Extend [executor tests](../../internal/executor/slurm_test.go),
  [diagnosis tests](../../internal/diagnose/rules_test.go) and CLI-4
  conformance. Verify the same cause and evidence in `show`, `lineage`,
  JSON, MCP and Web summaries, plus Python pass-through. State alone must
  suffice when memory counters are absent. No automatic resource changes.
- Update [inspection](../../docs/INSPECT.md), [recovery](../../docs/RECOVERING.md),
  scheduler and diagnosis contracts, conformance inventory and release notes.

## Implementation

The completion hook requests parsable `JobID,State,MaxRSS,ReqMem` evidence
for failed Slurm attempts with exit 137 or an accounting OOM, uses the
existing query gate and bounded command deadline, and makes one short retry
for delayed rows. Parsing matches the exact allocation or array task and its
steps; unsupported counters stay unknown. A confirmed allocation or step
`OUT_OF_MEMORY` state produces the existing Slurm OOM diagnosis even without
logs, while exit 137 or RSS alone does not. A `MaxRSS > ReqMem` comparison is
limited to supported values with an explicit per-node request.

The structured evidence and diagnosis are visible in job details, failure
groups, JSON, Web and MCP output. Current diagnosis filtering and OOM-kind
retry selection use the same evidence; old run reads do not query Slurm.
Focused executor, diagnosis, and conformance tests pass. `scripts/check.sh`
passes, including the repository race suite.
