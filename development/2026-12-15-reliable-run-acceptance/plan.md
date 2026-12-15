# Plan: Reliable Run Acceptance and Failure Evidence

Created: 2026-12-15

## Purpose

Make the run-acceptance boundary reliable and diagnosable. A run must not be
accepted and then refused by a second, inconsistent validation pass; if an
operational failure happens after acceptance, users must see its reason and
whether any job may already have been submitted.

The triggering left-out-job bug is fixed in commit `5b10c874`. Follow-up
reproductions exposed related gaps in output-pattern expansion, run-level
failure records, supervisor diagnostics, and MCP output watching. This plan
covers those related gaps as one reliability effort.

## Scope

- Make declared-output expansion, validation, and watch-directory planning
  consistent between pre-acceptance planning and execution.
- Preserve the documented expansion variables and ensure unsupported or
  unresolved references cannot silently change meaning after acceptance.
- Let MCP callers request watched directories for run and preview operations,
  so MCP jobs with root-level output declarations can be run intentionally.
- Make post-acceptance failures durable and visible through run projections,
  without representing possibly submitted work as safely retryable.
- Preserve runner diagnostics in a per-run log, including warnings and
  unexpected supervisor failures, without allowing job output to crowd out
  the shared `server.log`.
- Update contracts, documentation, bug-report evidence, and conformance tests
  for the changed behavior.

## Constraints and decisions

- `PlanRun` and `Execute` must use one canonical declared-output rule. Prefer
  carrying the planned, expanded declarations into the run snapshot over
  independently rebuilding them after `Begin`.
- Keep output-pattern variable expansion explicit and limited to the
  documented job variables. Do not expand arbitrary supervisor environment
  variables such as `PWD` during post-job checking.
- MCP should accept optional `watch_dirs` on both run and preview operations.
  Keep the existing behavior when the field is omitted; do not make MCP `add`
  reject jobs that may be run later from the CLI.
- A failure before any job can be submitted may be recorded as a known
  run-level failure. If submission may have occurred, preserve an unknown or
  interrupted state and the failure evidence; never infer that retrying is
  safe or that no scheduler job exists.
- Keep lifecycle/request events in the bounded basedir `server.log`. Use a
  per-run diagnostic log for runner warnings, job-failure lines, notification
  warnings, and uncaught supervisor diagnostics.
- Do not change scheduler retry policy or job-result resolution except where
  needed to display the new run-level evidence safely.

## Phases

1. **Unify declared-output planning**
   - Add a shared, typed representation of expanded expected/required
     patterns and the directories they require.
   - Use it in pre-acceptance planning, persisted run inputs, watch setup, and
     final output checking.
   - Cover root-level patterns, `$OUT=.` expansion, `$PWD`, arrays, matrix
     members, job-directory variables, and selected versus left-out jobs.
   - Require deterministic invalid declarations to fail before `Begin`.

2. **Expose MCP watch directories**
   - Add optional `watch_dirs` to MCP run and run-preview inputs and pass it
     through the existing request/preview paths.
   - Preserve the no-watch behavior when omitted and validate the directories
     at the shared boundary.
   - Add MCP conformance coverage for a root-level required output with and
     without a covering directory.

3. **Record post-acceptance failures safely**
   - Classify `Execute` failures by whether job submission is impossible,
     completed, or may have happened.
   - Persist a versioned run-level diagnostic with the failure stage, reason,
     and available submission evidence. Do not fabricate job results.
   - Resolve that evidence through the shared `internal/jobstatus` path and
     expose it through `show`, `status`, `wait`, CLI JSON, MCP, Web, Python,
     and `bug-report` where each interface presents run state.
   - Preserve RUN-12 behavior for genuinely interrupted runs without summary,
     and ensure retry cannot mistakenly treat uncertain work as safely
     unstarted.

4. **Preserve supervisor diagnostics**
   - Route `Runner.Logf` and `Runner.Errorf` and notification warnings to a
     per-run log; keep startup and supervisor lifecycle events in
     `server.log`.
   - Capture unexpected supervisor termination diagnostics in the per-run
     log without redirecting job stdout/stderr into it.
   - Include the relevant run log in `bug-report`, with existing redaction
     and size limits.

5. **Contracts, docs, and validation**
   - Update RUN-25/RUN-33 and the run lifecycle/server interface contracts;
     add new contract IDs only for new durable promises and keep the status
     table synchronized.
   - Update `docs/RUNNING.md`, `docs/MCP.md`, and bug-report documentation as
     applicable.
   - Add binary-level conformance tests for sync/async CLI, MCP, and Web
     projections, plus focused package tests for uncertain submission and
     log capture.
   - Run focused tests, affected packages, `go test ./conformance/...`,
     pre-commit for changed files, and `scripts/check.sh`.

## Completion criteria

- A deterministic output-declaration error is refused before acceptance.
- A valid MCP run can supply a covering watch directory and complete the
  declared-output check.
- Every accepted run that terminates abnormally has durable, user-visible
  evidence of the cause and whether job submission is known or uncertain.
- No interface presents uncertain work as safely retryable or silently
  successful.
- Supervisor warnings and unexpected failures are available in the
  run-specific diagnostic log and bug-report bundle, while `server.log`
  remains bounded and useful.
- Contracts, conformance coverage, and user documentation agree on these
  behaviors.

## Status

- **Completed:** the reported left-out-job check was limited to executed jobs,
  supervisor run errors are written to `server.log`, and RUN-33 coverage and
  documentation were updated in `5b10c874`.
- **Remaining:** Phases 1–5 above. The variable-expansion reproduction and
  discarded-runner-diagnostics findings are recorded in
  [`../ISSUES.md`](../ISSUES.md).
- See [`work-log.md`](./work-log.md) for the related commit and validation.
