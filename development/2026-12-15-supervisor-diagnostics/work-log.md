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
