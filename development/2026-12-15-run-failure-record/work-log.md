# Work History: Run Failure Record

See [plan.md](plan.md) for current scope and status.

## Record why an accepted run failed and finish it

**Commits:** 2026-12-15 18:50:14 `f4dc1a58`.

**Change:** `projectrun.Execute` now records a failure after acceptance:
`summary.json` gets exit code 1, status `failed`, and the optional run-level
`error` (bounded, control characters removed via `jobstatus.SanitizeText`);
each job it was to execute and never started gets a `not_started` final
result. `Runner.Run` returns an `ExecutionError`; the supervisor journals
it as an `error`-level progress event (`model.ProgressEvent.Level`,
`server.Response.Level`) and the smoke runner leaves such a trial unjudged.
`jobstatus.ResolveJob` reads `not started` jobs as unfinished. `run`,
`wait`, `show`, `status`, `lineage`, the machine JSON, MCP, the Web run page,
and `bug-report` show the error. Contract RUN-35 (and RUN-12 note);
`docs/INSPECT.md`, `docs/PYTHON_CLIENT.md`.

**Reason:** D1–D5: a run that failed after acceptance looked unfinished,
and its starter reported success.

**Plan impact:** All phases implemented; D1–D5 adopted as recommended.

**Validation:** `go test` of `internal/projectrun`, `supervisor`,
`jobstatus`, `runview`, `runlineage`, `model`, `state`, `web`, `bugreport`,
`mcp`, `server`, `cmd/rotari`, `internal/webui` (with `NODE_PATH`), `tsc`
on `internal/webui`, `archtest`, and conformance `./conformance`,
`02-lifecycle`, `03-interfaces`, pair packages: pass.
`TestAcceptedRunFailureIsRecorded` (then triggered by a working directory
named `w[x`) failed on the pre-change revision (scratch workspace at
`main`) and passed after. Headless-browser checks and pre-commit were not
available.

**Remaining:** None for this plan; the trigger was replaced below.

## Fault-injection trigger and the accepted-plan triggers

**Commits:** 2026-12-15 19:03:01 `a92fcc3e`; 2026-12-15 19:37:18 `a974fc80`.

**Change:** Once declared outputs were expanded before acceptance
(`a92fcc3e`), no input reached a failure after acceptance, so
`TestAcceptedRunFailureIsRecorded` runs a binary built with the
`rotari_fault_injection` tag (`internal/projectrun/fault_injection.go`,
`support.BuildFaultInjectionRotari`, `ROTARI_FAULT_EXECUTE`). With the
accepted plan (`a974fc80`), the unit triggers became a missing
`accepted_plan.json`, and a run that fails before reading its plan marks
every job it took `not started`.

**Reason:** Keep RUN-35 covered through the binary and in unit tests after
the bugs that triggered it were fixed.

**Plan impact:** Implementation note "Conformance injection" updated.

**Validation:** `go test ./internal/... ./cmd/... ./conformance/...` with
`NODE_PATH` set: pass (after `a974fc80`).

**Remaining:** None.
