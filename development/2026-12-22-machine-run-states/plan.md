# Plan: Machine run states that say what the run is doing

Created: 2026-12-22
Status: done. Implemented on 2026-12-22; decided with the user on 2026-12-22.

## Purpose

Resolve the ISSUES.md item "`status` can read a run that just finished as
`unknown`". `machineRun` ([cmd/rotari/machine_json.go](../../cmd/rotari/machine_json.go))
reads the run snapshot before `project.InspectWithoutCleanup`, the reverse of
what `project.PhaseFrom` requires, so a run that finishes between the two
reads has neither a summary nor a lock and reads `incomplete` / `unknown`.
The machine `state` also maps several known situations to `unknown` or to a
state its exit code contradicts.

## Decisions

1. **Read order (bug fix).** Inspect the run lock first, then load the run
   snapshot, as `PhaseFrom` requires. No decision needed.
2. **Interrupted run.** `state: "interrupted"` instead of `unknown`, and
   `status --json` carries `interruption` as `show --json` does (status
   passes `assessInterruption`).
3. **`wait --json` timeout.** `state` is the run's real state (`running`),
   with a separate `timed_out: true`. Exit codes stay as they are (`--json`
   4, human `wait` 1) and are documented.
4. **Smoke run whose checks failed.** `state: "failed"`, agreeing with its
   `cli_exit_code` 1, instead of `succeeded`.

## Approach

- Swap the reads in `machineRun`; add a regression test that finishes a run
  between the two reads (a test hook or a fixture that writes the summary
  and removes the lock in between).
- Extend `machineState` with the `interrupted` lifecycle; read the smoke
  record's verdict when the run itself succeeded.
- Add `timed_out` to `wait --json` output in [cmd/rotari/wait.go](../../cmd/rotari/wait.go).
- Check every consumer of the machine `state` enum: Python client
  ([python/rotari](../../python/rotari)), MCP results, docs of the JSON
  schema, and `machineSchemaVersion` (a new enum value is additive; decide
  whether to bump).

## Validation

- Unit tests for the read order, `machineState`, smoke failure, and timeout.
- Conformance rows for `status --json` of an interrupted run, `wait --json`
  timeout, and a failed smoke run; update the contract and README table.
- Docs: the machine-readable output section, CLI reference if flags change,
  release-note fragment.

## Remaining

Nothing beyond the item.
