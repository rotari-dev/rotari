# Work log: Resubmit Jobs Within the Active Run

## 2026-12-09 11:14 — `60428115` Resubmit jobs within the active run

- **Change:** new `rotari resubmit` (job, attempt, or array IDs,
  `--job-name`, `--stage`, `--matrix`, `--filter-*` with `--yes`,
  `--cancel`, repeated `--executor-option`). `jobcontrol.Controller.Resubmit`
  expands the selection, writes a request under the run's
  `resubmit/requests/`, and waits (2 minutes, while the run holds the lock)
  for the answer under `resubmit/responses/`; it stops the jobs the run
  accepted for a stop through `CancelJobs`, and fails, naming `rotari retry`
  (and `rotari change` for options), when there is no active run, the run
  ends unanswered, or nothing was resubmitted. The run's resubmit service
  (`internal/projectrun/resubmit.go`) polls for requests, skips local jobs
  when options are given, forwards the rest to the engine
  (`EngineOptions.Resubmits`), keeps the added options in
  `resubmit-options.json` (appended by the dispatcher through
  `DispatchOptions.ExtraExecutorOptions`), marks a stopped attempt with the
  `resubmitted` marker, appends each request and stop to `resubmits.jsonl`,
  and refuses requests left when the engine has ended. The engine reopens
  final failures (dependents blocked by them wait again;
  `--depends-on-finished` dependents run again), stops and requeues
  in-flight jobs with `--cancel`, gives unstarted jobs the options
  (`waiting`), and counts retries as attempts minus resubmitted ones.
  `jobstatus` reads the marker: the stopped attempt displays `resubmitted`.
  `show JOB` prints `Resubmit options:`; `show --json` and the Web job carry
  `resubmit_executor_options`; the run page's options column shows them.
  Web: `POST /api/resubmit` (control mode; options checked for length and
  control characters), a **Resubmit selected** toolbar button, a per-row
  **Resubmit** button, and a dialog with the will-resubmit / skipped lists,
  executor options (one per line), and **Stop running jobs first** (button
  **Stop and resubmit**). Python: `Rotari.resubmit()` and `Job.resubmit()`.
  Native arrays: tasks whose effective options differ are never submitted
  in one array. Contracts CAN-10 to CAN-14, CAN-4 wording. Docs: RECOVERING
  ("Resubmit jobs of the active run", the bad-node recipe), WEB, FAQ,
  PYTHON_CLIENT, ARCHITECTURE, generated CLI reference, environment
  variables, Python API.
- **Reason:** plan interface, decisions 1-9, and the Web UI design.
- **Plan impact:**
  - `--wait` is not implemented; the command returns once the run has
    answered (and stops have been requested).
  - Result filters such as `--filter-failure-kind` are not offered on
    `resubmit`; its filters are the job-control ones, with
    `--filter-state running|pending|finished`. The plan's example
    `--filter-failure-kind cancelled` becomes explicit IDs or
    `--filter-state finished`.
  - Stop intents (which job a `--cancel` request is stopping) live in the
    engine's memory, so a supervisor restart between the stop and the end
    of the stopped attempt loses the resubmission; the added options are
    file-backed and survive.
  - `--cancel` is command-line only, like `--yes`, so a config or
    environment default cannot make every resubmit stop running jobs.
  - The Resubmit buttons are hidden in the static export but, like Cancel
    and Suspend, shown in read-only mode, where the server refuses the
    request; the page has no read-only flag yet.
  - The flag-pair harness lists `resubmit`'s 210 pairs as deferred, with
    the adapter it needs in the coverage document.
  - Found while testing: `answer` held the service lock while waiting for
    the engine, which calls `resubmitting` (taking the lock) when options
    are given — a deadlock caught by the fake-`sbatch` conformance test,
    fixed, with `TestResubmitServiceKeepsTheOptionsOfAcceptedJobs`.
  - Recorded in ISSUES: a blocked job reads as `unknown` while its run is
    active (pre-existing, shared status chain).
- **Validation:** `go test` of every non-conformance package and
  `go test -timeout 30m ./conformance/...` passed (jsdom tests with the
  VS Code server's node); `go vet ./...`, the Web typecheck, Prettier,
  ruff, and the Python tests (65 passed) passed. New
  `TestResubmitStopsAndRerunsARunningJob`,
  `TestResubmitUnblocksTheDependentsOfAFailedJob`,
  `TestResubmitOptionsApplyToLaterAttemptsInTheRun`,
  `TestResubmitNeedsTheActiveRun`, `TestRunResubmitDialogSendsTheSelectedJobs`,
  `TestWebResubmitValidatesRequest`, and unit tests in jobcontrol, state,
  projectrun, and run.
- **Remaining:** `--wait`; durable stop intents; the flag-pair adapter;
  hiding control buttons in read-only mode (all optional follow-ups).
