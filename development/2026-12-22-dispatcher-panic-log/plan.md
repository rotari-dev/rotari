# Plan: Log a dispatcher goroutine's panic with its run

Created: 2026-12-22
Status: done. Implemented 2026-12-22; decided with the user the same day.

## Purpose

Resolve "A panic in a dispatcher goroutine is not logged with its run". A
panic in the run goroutine is logged to `server.log` with the run's ID
before it ends the supervisor; one in a lane or array goroutine
([internal/run](../../internal/run/) dispatcher) ends the supervisor with
Go's crash report only.

## Decision

Recover in the lane and array goroutines, log the panic and its stack to
`server.log` with the run's ID the way the run goroutine does, then panic
again, so the supervisor still ends as before.

## Approach

- Find the run goroutine's existing panic logging and reuse it through the
  dispatcher's options or callbacks; do not change which process ends.

## Validation

- Unit test with a panicking executor in a lane: the log receives the run
  ID and stack, and the panic still propagates.
- No user-visible behavior change besides the log: no fragment, unless the
  log line counts as documented output (check docs/OPERATIONS.md).

## Remaining

None.
