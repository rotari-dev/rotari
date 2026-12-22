# Work log: machine run states that say what the run is doing

## 2026-12-22 09:45:32 +09:00 — `53ba51a3` Say interrupted, failed smoke, and timed-out waits in the machine run state

First committed in the `decided-1222` workspace, then rebased onto `main` (`e5d4d17b`) with the other decided items before it was integrated.

- **Change:**
  - **Read order:** `machineRun` (`cmd/rotari/machine_json.go`) now calls
    `project.InspectWithoutCleanup` before `state.LoadRunSnapshot`. A test
    hook, `machineRunBetweenReads`, runs between the two reads.
  - **Interrupted runs:** `machineState` maps the `interrupted` lifecycle to
    `interrupted`. `status` (`readStatusRun`) adds `interruption` from
    `runview.LoadInterruptionNotice`.
  - **Failed smoke runs:** `machineRunState` and `machineRunStateOf` make a
    smoke run whose checks failed `failed`. `run`/`wait`/`status` get this
    through `machineRun`; `show` run JSON, `show` job JSON, and `lineage`
    get it through `machineRunStateOf`.
  - **Timeouts:** the new `waitTimedOut` (`cmd/rotari/wait.go`) writes the
    run's `machineRun` result with `timed_out: true` and `cli_exit_code` 4.
  - **Tests:** `TestMachineRunReadsARunFinishingBetweenItsReads` (unit), and
    `TestMachineStateOfAnInterruptedRun`,
    `TestMachineWaitTimeoutKeepsTheRunsState`, and
    `TestMachineStateOfAFailedSmokeRun` (conformance,
    `machine_states_test.go`, CLI-34 and RUN-29 rows).
    `TestWaitProgressModes` now expects `running` and `timed_out`.
  - **Docs and records:**
    - CLI-34 text.
    - `docs/INSPECT.md`.
    - `docs/PYTHON_CLIENT.md`.
    - Release note `changes/unreleased/machine-run-states.md`.
    - The ISSUES.md item moved to Resolved.
- **Reason:** the [plan](plan.md). The read order was a bug. The three
  states were decided with the user on 2026-12-22.
- **Plan impact:**
  - **Interrupted runs in `status`:** the plan said `status` would pass
    `assessInterruption`. That probes each job's executor, which can mean
    querying a scheduler, and CLI-34 says `status` queries none. So
    `status` uses the notice, which says why the coordinator stopped and
    that executions were not assessed. `show --json` still assesses them.
  - **`schema_version`:** it stays 1, since `interrupted` covers runs that
    read `unknown` before.
  - **Web:** it has its own run states and is unchanged.
  - **MCP:** the `cli` profile passes the JSON through.
- **Validation:**
  - **Unit test:** before the fix it read `unknown`; after it, it passes.
  - **Conformance tests:** in a temporary workspace at `0d96707b` (`5f02b50b` after the rebase), all
    three failed (status read `unknown`); with the change, they pass.
  - **Other checks:** `go test ./cmd/rotari`, `go vet`, `TestContract`,
    and `scripts/release_notes.py check` passed.
- **Remaining:** none.
