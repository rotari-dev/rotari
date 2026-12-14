# Work log: Notice a Dead Coordinator

## 2026-12-14 05:14 / 05:22 — `3de2de2b`, `294f7e16` Plan and accepted decisions

- **Change:** `3de2de2b` wrote [plan.md](plan.md) (with the separate
  [smoke-stage plan](../2026-12-14-smoke-stage/plan.md)) from the user's
  2026-12-14 report, after reading the server spawn, its SIGTERM handling,
  `internal/runwatch`, and NOT-4, NOT-6, NOT-7, and NOT-8. `294f7e16`
  recorded that the user accepted the D1–D6 recommendations.
- **Reason:** a Slurm job's end killed a `run --async` coordinator; 7 jobs
  were never submitted and `rotari` said only `interrupted`.
- **Plan impact:** warn without refusing on every interface that starts a
  coordinator, for Slurm, PBS, LSF, and SGE; record why the coordinator
  stopped; notify on SIGTERM; let inspecting commands record
  `run.interrupted` once and run only the configured `[command]`.
- **Validation:** documentation only; nothing to run. Neither commit is an
  ancestor of `main`; the accepted plan text reached `main` with `7ad8050c`.
- **Remaining:** parts A–C, recorded below.

## 2026-12-14 06:41 — `7ad8050c` Warn, explain, and notify when an allocation ends the coordinator

- **Change:**
  - Implemented on base `438ccc79` in a separate jj workspace, with the
    accepted plan restored from `294f7e16`. No neighboring smoke or
    GPU-tag plan or implementation was included.
  - Part A: `model.DetectSchedulerJob` reads the four schedulers'
    variables (and Slurm's end time). `run`/`retry` (sync and `--async`),
    MCP start, and `rotari web` startup print one warning; run `--json` and
    the MCP start result carry it as `warnings`.
  - Part B: the run's `RunCoordinator` record saves the allocation as
    `scheduler` and, on SIGTERM, the stop as `stop` (signal, time, host).
    `runview.LoadInterruption` projects stop evidence, never-submitted and
    running counts, and the recovery hint from recovery's execution
    inventory (SAFE-7). Array tasks and matrix members are expanded, and
    carried or retried executions count under the job that produced them.
    `show`, `runs`, `info`, their JSON output, the Web run page, and MCP
    summary/wait show it.
  - Part C: `cmd/rotari/coordinator_stop.go` handles SIGTERM in the
    server: it abandons dispatch without cancelling or finalizing pending
    jobs, records the stop, and delivers `run.interrupted` to the selected
    command and Webhook sections within a shared ten-second deadline.
    `show` (except `--queue`), `runs`, `jobs`, `projects`, `info`,
    `check`, `lineage`, `wait`, the next `run`/`retry`, MCP starts, and
    `rotari web` polling claim the event across processes through
    `notificationlog` `AppendOnceContext`. Only the claim's winner runs the
    saved `[command]`, outside state locks.
  - Tests: unit tests in `model`, `project`, `projectrun`, `runview`,
    `runwatch`, `webui`, and `cmd/rotari`. New conformance
    `conformance/04-coordination/coordinator_death_test.go` and
    `TestMCPWarnsAndExplainsCoordinatorInterruption`.
  - Contracts: new RUN-26 and DUR-13; NOT-4 and NOT-8 extended; status
    table updated.
  - Docs: ARCHITECTURE, EXECUTORS (start runs from a login node), INSPECT,
    NOTIFICATIONS, MCP, and PYTHON_CLIENT.
- **Reason:** plan parts A–C under decisions D1–D6.
- **Plan impact:** all three parts done. Decisions made during
  implementation:
  - MCP reads, previews, queue-only `show`, and recorded-only
    `status --json` stay observational and do not claim or notify.
  - Readers never send Webhooks.
  - A `[command]` configured after a run started does not apply to that
    run.
  - Heartbeat age stays a warning, not proof that the coordinator died.
  - Stop evidence explains the interruption but never authorizes recovery.
  - What counts as an interrupted run is unchanged.
- **Validation:**
  - Before the fix, the new conformance tests failed for the reported
    reasons:
    - allocation starts had no warning;
    - SIGTERM left no stop record;
    - the first reader after SIGKILL ran no command.
  - After the fix, these passed:
    - `TestSchedulerAllocationWarnsBeforeRun` (all four schedulers and
      none; stderr and JSON);
    - `TestSchedulerAllocationWarnsBeforeWebStartup`;
    - `TestCoordinatorSIGTERMExplainsInterruptedRun` (views, `unlock`, and
      a RUN-12 rerun);
    - `TestReaderReportsKilledCoordinatorOnce` (each first CLI detector
      runs the command once; later `rotari web` does not repeat it);
    - `TestCoordinatorNotificationHasTenSecondDeadline` (a 60 s command was
      killed and the coordinator exited in about 9.4 s without submitting
      pending jobs);
    - `TestMCPWarnsAndExplainsCoordinatorInterruption`.
  - Affected packages passed, including unit coverage of:
    - saved settings and working directory;
    - channel filters;
    - concurrent claims;
    - unknown, undispatched, and carried-attempt counts;
    - escaped Web rendering.
  - The first `go test ./conformance` failed
    `TestReadCountsStayBounded/show_one_job`: `project/meta.json` was read
    4 times against a bound of 3. Text job views now reuse the run phase
    already read (`showJobAttemptInPhase`). No bound or recovery assertion
    was relaxed. After that change, `go test ./conformance` passed.
  - Full `scripts/check.sh` passed: vet, Web type checking, all tests, and
    all race tests. Web checks used the default checkout's Node
    dependencies.
  - `pre-commit` found no Git root in the secondary jj workspace. The
    applicable checks were run directly, and all passed:
    - gofmt;
    - Prettier;
    - the pinned `pre-commit-hooks` 6.0.0 whitespace and end-of-file
      hooks;
    - the 500 KiB file-size limit.

    No YAML, Python, or shell files changed, so their hooks did not apply.
- **Remaining:**
  - Scheduler environments were synthetic. No live allocation or host-loss
    experiment was run.
  - Delivery is at most once. A crash between the claim and delivery loses
    the notice.
  - The claim expires with the ten-day notification retention.
  - Repeated readers may repeat bounded execution probes before they find
    an existing claim. This was not optimized.
  - No `ISSUES.md` entries.
