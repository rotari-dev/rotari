# Work History: Supervisor Diagnostics

See [plan.md](plan.md) for current scope and status.

## Journal a run's own warnings

**Commits:** 2026-12-15 19:17:49 `98af8ea3`.

**Change:** `projectrun.Runner.Warnf` carries the runner's warnings;
the supervisor's `progressStream` journals them in `progress.jsonl` as
`warning`-level events and forwards them to an attached client, falls back
to `server.log` without a journal, logs one warning-count line per run, and
logs a panic in the run goroutine with its stack before re-panicking.
`state.AppendRunWarning`, `state.WarningEvent`, `state.ReadRunWarnings`,
`runview.RunWarnings`. Readers: run progress printer (also `--quiet`),
`run`/`wait` completion, `show`, machine JSON `run_warnings`, MCP
`rotari_run_summary` and Web `/api/run` `warnings` (run page fact),
`bug-report`. Contract RUN-36, CLI server-log and quiet notes,
`docs/INSPECT.md`, `docs/PYTHON_CLIENT.md`. Fault-injection
`ROTARI_FAULT_WARNING` for conformance.

**Reason:** D1–D4: the supervisor discarded its runner's warnings.

**Plan impact:** Phases 1, 3, 4, 5 done; phase 2 (notification warnings)
left to the notification track, which uses `state.AppendRunWarning`.

**Validation:** `go test ./internal/... ./cmd/...` (with `NODE_PATH`),
`./conformance/ ./conformance/02-lifecycle/ ./conformance/03-interfaces/`,
`tsc -p internal/webui/tsconfig.json`, `go vet`: pass. New tests
(`TestRunWarningsAreJournaledAndCounted`,
`TestRunWarningsGoToServerLogWithoutAJournal`,
`TestSupervisorPanicIsLoggedWithItsRun`,
`TestAppendRunWarningJournalsOnlyIntoAStartedJournal`,
`TestRunWarningsReachEveryInterface`) use new APIs, so they were not run
against the pre-change code. The Web fact was not checked in a browser.

**Remaining:** Executor-level lines (`executor.NewRegistry`'s `logf`) are
not per run and still discarded by the supervisor; panics in dispatcher
goroutines are not covered.

## 2026-12-15 19:42 — `8c64e4aa` Integration merge: notification warnings reach the run journal

- **Change:** In the merge of the run-pipeline track into `main`,
  `internal/notifydelivery/warn.go` (`Warn`, from the notification delivery
  plan) now also appends each delivery warning to the run's
  `progress.jsonl` through the new `state.AppendRunDirWarning` (a
  run-directory form of `AppendRunWarning`). NOT-8's contract text and row,
  and `docs/NOTIFICATIONS.md`, say so. Added
  `TestWarnJournalsTheWarningOfARunWithAJournal` and
  `TestWarnWithoutAJournalKeepsTheCommandLog`.
- **Reason:** Phase 2 of this plan; the two tracks were implemented in
  parallel, so neither could do it alone.
- **Plan impact:** Completes phase 2 and the plan.
- **Validation:** `go test ./internal/notifydelivery ./internal/state`
  passed; then the full `scripts/check.sh` (go vet, Web UI type check,
  `go test`, `go test -race`) passed on the integrated tree, confined to 16
  CPUs at nice 19.
- **Remaining:** Executor-level log lines and dispatcher-goroutine panics
  are still not kept (Open in `development/ISSUES.md`).
