# Work log: log a dispatcher goroutine's panic with its run

## 2026-12-22 09:32:00 +09:00 — `ac4d801f` Log a dispatcher goroutine's panic with its run

- **Change:** `internal/run/dispatch.go` runs the lane, native-array, and
  wait goroutines through `guarded`. It hands a recovered panic and
  `debug.Stack()` to the new `BatchLaneCallbacks.Panicked`, then panics
  again, so the process still crashes as before. `projectrun.Runner.Panicked`
  carries the callback to `execute.go`. The supervisor
  (`internal/supervisor/run.go`) sets it to write `run RUN_ID: supervisor
  panic in a dispatcher goroutine: VALUE` and the stack to `server.log`.
  Test: `TestDispatcherGoroutinePanicsReachTheRun` in
  `internal/run/panic_test.go` (submit, submit array, wait). The contract
  bullet on `server.log` in `contracts/03-server-and-command-interfaces.md`
  names it. Release note: `changes/unreleased/dispatcher-panic-log.md`. The
  ISSUES.md item moved to Resolved.
- **Reason:** the [plan](plan.md). A panic there killed the supervisor with
  only Go's default trace on stderr, which no run record kept.
- **Plan impact:** done as planned. The panic still ends the process;
  turning it into a run failure was not asked for.
- **Validation:** before the fix, the test crashed the test binary with
  `panic: submit exploded`. After it, the test and `go test ./internal/run
  ./internal/projectrun ./internal/supervisor` passed. The full
  `scripts/check.sh` runs on the integrated line.
- **Remaining:** none.
