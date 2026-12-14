# Plan: Expected-Written Warnings for Ordinary Runs

Created: 2026-12-14
Status: Implemented across CLI, server, saved results, Web/API, notifications,
and Python options. Focused tests pass; final validation and delivery are
in progress.

## Problem

A job can exit zero after following a stale skip marker without writing its
expected output. `--watch-dir` records changed files, but only smoke runs
currently compare those records against expected patterns. Existing output
files must not make a new attempt appear to have written them.

## Decisions

- Add repeatable `run`/`retry --expect-written PATTERN`, with the usual
  command configuration and Python CLI-option support. Patterns apply to
  each executed job in that run, relative to its working directory or
  absolute, as smoke patterns do.
- Require non-empty `--watch-dir` configuration and valid glob patterns.
  Reject unsupported SSH execution rather than silently skipping a requested
  check. Validate before starting work, including dry runs.
- Warn on a successful executed job whose final attempt did not write a file
  matching every pattern. Persist missing patterns and any inability to
  inspect the listing. Do not change exit codes, success status, dependency
  release, retry selection, or job fingerprints.
- Do not re-evaluate carried results as new attempts. Failed/cancelled or
  never-started jobs retain their existing outcome handling.
- Move the existing expected-written matching into `internal/written` and
  use it from both smoke verdicts and real-run warnings. Keep smoke pass/fail
  semantics unchanged. A smoke invocation may also use the warning option;
  `[smoke].expect_written` remains the separate gate for `--then-run`.
- Expose structured warnings through saved results, CLI progress and `show`,
  Web job results/API, and notification fields. Preserve them in carried
  results. Web/MCP start forms do not acquire unrelated new controls.
- Document that mtime-based directory watching is not process-level write
  attribution. Concurrent jobs need separate working directories or
  job-specific matching paths. Cached/no-output jobs remain unaffected
  unless the user opts in.

## Variants and validation

- Written, missing, and stale existing files; relative and absolute patterns,
  recursive globs, alternatives, malformed patterns, unreadable/missing or
  truncated listings, and symlinked working directories.
- Plain jobs, array tasks and matrix members; final successful retry,
  failure/cancellation, carried results, older attempts, and async execution.
- CLI/config/Python option propagation; shared supervisor validation;
  CLI/JSON/Web/notifications agree while the job remains successful.
- Existing smoke conformance continues to distinguish warnings from its
  strict pass gate. Unsupported executor and missing-watch-directory errors
  must not consume queued work.
- Add contract coverage, update running/inspection/Web/notification/Python
  documentation and generated flag/schema references, including pair samples
  and inventory fingerprints.

## Completion

Run focused tests, affected packages, conformance, typecheck and formatting,
then the shared full repository check. Record the completed commit and actual
results in `work-log.md`. Do not modify running experiments. The user
subsequently requested commit, push, and CI monitoring after all four feedback
improvements are complete.
