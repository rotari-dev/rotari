# Work log: Machine-readable job and run outcomes

Reconstructed on 2026-12-11 after the local implementation. Times below are
commit timestamps (UTC+09:00). The [plan](plan.md) describes the scope;
the entries below distinguish development snapshots from the delivery commit.

## 2026-12-11 00:34:15 — `149d2ffc8dd3`: capture IDs at allocation and acceptance

- **Change and reason:** the queue edit returns the commands it allocated, so
  `add --json` can report IDs for just this edit, including matrix members and
  array tasks, without rereading the queue. `run` and `retry` gained JSON
  previews; an async start reports acceptance, while a synchronous start
  follows the run to completion.
- **Validation and remaining work:** focused submission tests and isolated
  binary checks passed in the submission workspace. The combined CLI-32 tests
  initially failed on the read-side workspace where `add` and `run` did not
  yet recognize `--json`. End-to-end verification followed at integration.

## 2026-12-11 00:37:43 / 00:39:03 — preserve the difference between absence and failure

- **Integration base, `1d5fcd60e376` (00:37:43):** a concurrent change made a
  failed queue query keep waiting rather than treating it as an empty queue.
  The integration preserved that behavior. The original outage is recorded
  in [development issues](../ISSUES.md) under “Running Slurm jobs were failed
  during a scheduler outage.”
- **Scheduler snapshot, `88fbd6a7725e` (00:39:03):** recorded per-attempt
  Slurm identity, queue/accounting observations and wrapper exit. Distinguished
  missing submission tools, definitive rejection, and ambiguous submission.
  A terminal queue state can establish failure without proving a process exit
  code. A job that merely disappeared is not a confirmed failure.
- **Validation and remaining work:** fake-scheduler regressions exercised
  tracking loss, queue outage and recovery, and terminal evidence. After both
  changes were combined, the outage and missing-evidence cases passed together.
  No live Slurm cluster was used. The remaining step was to project these
  distinctions through the CLI and Python client.

## 2026-12-11 00:57:05 — `b082f0cfc181`: verify the public interface

- **Change:** integrated the two development snapshots on the queue-outage
  base in an isolated workspace. Added the shared [JSON projection](../../cmd/rotari/machine_json.go),
  [read-only inventory](../../cmd/rotari/status.go), contract CLI-32, generated
  references and Python receipt decoding. A regression test caught Python
  reading `job_id=` from a quoted command argument instead of the JSON field.
- **Contract checks:** `TestMachineSubmissionAndStatus` followed an allocated
  job through async acceptance and all four read commands. A job exit of `3`
  produced wait exit `1`; `TestMachineSubmitUnavailable` observed exit `3`
  for missing `sbatch` both on `run` and a subsequent `wait`.
  `TestMachineUnknownEvidence` observed wait exit `4`, retained the Slurm
  array task ID, distinguished empty `squeue` from failed `sacct`, and
  verified `status` left a stale lock in place.
- **Compatibility:** updated the flag-pair tests to check versioned usage
  errors and verify returned revisions against actual state before comparing
  receipts. `go test ./conformance`, the flag-pair packages, generated-doc
  checks, and pre-commit hooks passed. All 68 Python tests passed with
  `ROTARI_TEST_BINARY` set to the local build.
- **Full check:** `scripts/check.sh` passed `go vet` and the Web type check,
  then exited nonzero in the normal Go suite: `TestWebLaunchServesServices`
  timed out awaiting an HTTP response and two `TestPositionalArguments` cases
  timed out starting their fixture runs. The failing cases and then both
  entire packages passed on rerun with reduced parallelism:

  ```sh
  TMPDIR=/tmp GOMAXPROCS=4 go test -timeout 15m -p=1 -parallel=2 \
    ./conformance/05-web ./conformance/06-selectors
  ```

- **Remaining:** targeted race tests for the changed receipt, evidence and
  submission paths passed. The full race suite did **not** run; the package
  reruns are not a green end-to-end `scripts/check.sh`. The implementation
  was recorded on local bookmark `machine-output-v1-5664`; it was not merged
  to `main`, pushed, or released. See the [deferred scope](plan.md#verification-and-remaining-scope)
  before extending the interface.

## 2026-12-11 02:01:58 +09:00 — `c6c5f3a8`: align agent guidance with JSON receipts

- **Change and reason:** [`rotari guide`](../../cmd/rotari/assets/agent_guide.md)
  now recommends versioned JSON for handing off job, run, attempt, and
  revision IDs, and for state/exit-code decisions; concise text remains the
  recommended format for diagnosis. It clarifies that async acceptance is
  not scheduler acceptance, distinguishes CLI exit codes from job exit
  codes, recommends `status --json` for session recovery, and warns against
  automatic resubmission when an outcome is unknown. The example uses JSON
  receipts from `add`, `run`, `lineage`, and `retry`.
- **Plan impact:** the original agent guidance lag is addressed. A blind
  synthetic trial correctly distinguished unknown outcome (no retry), job
  exit 3 from CLI exit 3, and a known missing-`sbatch` submission failure.
  The trial exposed ambiguity about verifying the scheduler; the guide now
  directs agents to query `squeue`/`sacct` when possible, or ask the user or
  cluster operator before resubmitting. This was an instruction trial, not a
  real scheduler run.
- **Validation:** final `go test ./cmd/rotari -run 'TestAgentGuide' -v`,
  `go test ./cmd/rotari`, `go test ./conformance`, and
  `go run ./cmd/rotari guide` output checks passed. `scripts/check.sh` passed
  `go vet`, Web typecheck, all normal Go tests, and all race Go tests.
  `pre-commit` could not run because it is not installed (`command not
  found`); no dependency was added for this documentation and test change.
- **Remaining:** no further work for the guide update. Broader deferred
  interface items remain as listed in the [plan](plan.md#verification-and-remaining-scope).

## 2026-12-11 18:36 +09:00 — `15f5ac67`: merge into `main`

- **Change and reason:** the user asked to integrate this stack while
  answering feedback item 4 of the
  [experiment feedback](../2026-12-11-experiment-feedback/plan.md). Merge
  commit of `main` at `c613164c` and this stack at `kntorzup`; 19 files
  conflicted. `main` had meanwhile gained DUR-12 (unknown outcomes for every
  scheduler, `--unknown` selection, `--failed` and automatic retry excluding
  them), CLI-32 (`wait --any`), CLI-33, and RUN-23 (a selection that
  executes no job is refused).
- **Reconciliation decisions:**
  - Unknown outcomes keep main's DUR-12 semantics; this stack's
    `KnownExitCode` (`exit_code: null`), `SubmissionFailure`, Slurm
    evidence, and JSON exit codes (4 for an unknown or missing result) are
    kept. `model.IncludeTaskOutcome` combines an array's tasks: a known
    failure wins, then an unknown task makes the array unknown.
  - This stack's contract was renumbered from CLI-32 to **CLI-34** in
    `contracts/README.md`, `contracts/03`, the conformance test, and
    [plan.md](plan.md); entries above that say CLI-32 are history.
  - `wait --json` kept a timed-out target's exit code 4; main's timeout
    branch had skipped it (`TestWaitProgressModes/json`).
  - `jobstatus.Attempt.OutcomeUnknown` reads a wrapper `status.json` whose
    phase is `unknown`, as Slurm accounting writes it, as unknown, so it no
    longer clears the summary's recorded tracking loss.
  - The `Scheduler submission failed` diagnosis also matches this stack's
    `"sbatch" is not installed on this host` hint, which had made a missing
    `sbatch` read as `Command or executable not found` (COORD-8).
  - Conformance: DUR-12's fixture now removes the attempt's `status` file
    and leaves the wrapper `running`, as a lost job does; with the file in
    place this stack correctly prefers it as proof. Flag-pair previews accept
    the JSON rejection code 4 (`support.PairRejectionCode`) for a selection
    that matches no job (RUN-23).
- **Validation:** `go test ./...` (including all conformance packages),
  `PYTHONPATH=python python -m pytest python/tests` (67 passed, 2 skipped),
  the CLI reference, Python API docs, README, and Python CLI metadata
  checks, pre-commit on the 85 changed files, and `scripts/check.sh`
  (`go vet`, typecheck, `go test`, `go test -race`) passed.
- **Remaining:** not pushed. Workspaces `machine-scheduler-5664` and
  `machine-submit-5664` hold two changes outside this stack; they were not
  merged. The deferred items in the [plan](plan.md#verification-and-remaining-scope)
  remain.
