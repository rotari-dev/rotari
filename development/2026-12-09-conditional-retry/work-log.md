# Work log: Conditional Retries

## 2026-12-09 05:43 — `b6b4599a` Retry only the failures that conditions allow

- **Change:** `--retry-on` / `--no-retry-on` (repeatable) on `add`, `change`
  (with `--clear-retry-on`), `run`, and `retry`; manifest `retry_on` /
  `no_retry_on`, written back by `export` and the export template.
  `QueuedCommand` / `JobSpec` gained `RetryOn` / `NoRetryOn`, `JobResult`
  gained `RetrySkipped`. `jobfilter.RetryRule` (new `retry_rule.go`) parses
  and checks conditions and decides on a result with the filter's
  `matchesResult`; `RetryRuleFor` gives a job's own lists precedence over the
  run's. The run's lists travel in `server.Request` → `projectrun.Options`
  and are checked again by the supervisor. The engine's `ShouldRetry` hook
  now returns the result it decided on, which `FinalResult` receives;
  `Runner.decideRetry` diagnoses first when a kind or cause condition needs
  it, records `retry_skipped`, and logs a warning when an undecidable
  condition still lets a retry go. `show JOB` prints `Retry skipped:`; the
  retry policy line and `SpecChanges` include the conditions; the Web run
  page shows "not retried: …" under the exit code. Contract RUN-21. Docs:
  RUNNING ("Retrying only some failures"), WORKFLOW_MANIFESTS, FAQ, generated
  CLI reference, environment variables, Python API and CLI.
- **Reason:** plan interface and decisions 1-5.
- **Plan impact:** a kind condition, not only a cause, can depend on the
  diagnosis (diagnoses carry kinds), so both are undecided when the log is
  unreadable and the recorded facts do not match. An undecided `--retry-on`
  stops the retry and says so in `retry_skipped`; an undecided
  `--no-retry-on` lets the retry go with a run-log warning (the plan's
  "rather than silently treating it as no match"). Cause values are checked
  as `--filter-failure-cause` checks them (a non-empty cause ID), not
  against the current rule names. `--clear-retry` keeps its meaning (limit
  and delays); conditions have their own clear option.
- **Validation:** `go test ./internal/... ./cmd/...` passed;
  `go test -timeout 20m ./conformance/...` passed after the flag inventory
  fingerprints, the pair-edit and pair-run samples, the golden schema, and
  the coverage counts were updated; new `TestRetryConditionsGateRetries`.
- **Remaining:** none for this plan.
