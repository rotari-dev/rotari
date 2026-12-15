# Work log: `jobstatus` Owns an Attempt's Outcome Text and Finality

The plan is [plan.md](plan.md).

## Outcome, finality, and diagnosis rules in `jobstatus`

Commit: `d29bf7bb` (2026-12-15 18:45:43 +09:00).

**Change:**

- `internal/jobstatus`: added `Job.Outcome` (typed `Outcome` with `Text`,
  `Tone`, `RecordedOnlyByRun`) derived from `Job.Result`, and
  `Job.Final() (bool, error)` backed by one `stat` of `final_result.json` in
  `ReadAttempt`. `DetailResult` also carries the saved record's `error`.
  Status-line text is one line, control characters replaced, cut after 500
  characters.
- `cmd/rotari/show.go`: `show -j` renders `Outcome` for `Status:`, the
  missing-log reason, and the Attempts-table override; `--logs` /
  `--failed-logs` headers and missing-log reasons use it too; human
  `Written files:` reads `Job.Result`.
- `internal/runview` (`LoadRun`, `WaitSnapshot`) and `internal/web/loader.go`
  (`final` only) use `Job.Final`; `LoadRun` takes result and diagnoses from
  `DetailResult`.
- Tests: `internal/jobstatus/outcome_test.go` (every source; plain, summary,
  carried, accepted, blocked, older attempt, resubmitted attempt, submission
  failure, output-check variants, `Final`), `TestLoadRunMarksFinalResultsOfAnActiveRun`
  extended; conformance `TestShowJobStatusFollowsTheResolvedOutcome` (plain,
  older attempt, array task, matrix member; active and finished run),
  `TestShowExplainsASchedulerSubmissionFailure` (fake failing `sbatch`;
  `show -j` and `--failed-logs`), and lineage/Web diagnosis counts in
  `TestDiagnosisBeforeRunFinishes`.
- Contracts CLI-36, RUN-33, DUR-5 notes and status rows; `docs/INSPECT.md`,
  `docs/ARCHITECTURE.md`.

**Reason:** the two ISSUES entries reproduced in review: `show -j` printed a
green `finished (exit code 0)` for an output-check failure and lost a failed
submission's reason; lineage and MCP failure groups read pre-summary
diagnoses with their own copy of the rule.

**Plan impact:** D1–D3 implemented (recommendations adopted when the user
asked to implement all plans). Refinement: `DetailResult` carries the saved
`error` so failure groups keep a cancellation cause before the summary;
`show --json` and the Web API show that error before the summary as after it.
`--logs` headers were a sibling path of the same bug and also changed.

**Validation:**

- Before the fix (pre-change binary and tests on `main`):
  `TestShowJobStatusFollowsTheResolvedOutcome`,
  `TestShowExplainsASchedulerSubmissionFailure`, the extended
  `TestDiagnosisBeforeRunFinishes`, and the extended
  `TestLoadRunMarksFinalResultsOfAnActiveRun` failed for the reported reasons.
  Both bugs were also reproduced by hand with the pre-change binary.
- After: `go test ./internal/jobstatus ./internal/runview ./internal/runlineage
  ./internal/web ./internal/mcp ./internal/workflowstate ./cmd/rotari
  ./internal/webui ./internal/doclinks` passed; `go test ./conformance
  ./conformance/02-lifecycle/... ./conformance/03-interfaces/...
  ./conformance/04-coordination/... ./conformance/05-web/...` passed except
  `TestWebDetachRunsInTheBackground` once under machine load, which passed 3
  of 3 reruns alone (terminal WebSocket timing, unrelated).
- Not run: `scripts/check.sh` (left to integration), pre-commit (not
  installed), browser tests (no headless browser).

**Remaining:** None for this plan. `rotari bug-report` check not run.
