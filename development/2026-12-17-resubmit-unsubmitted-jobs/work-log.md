# Work log: New executor options for an active run's unsubmitted jobs

## Step 1: plan

**Commits:** 2026-12-17 10:49:38 `827ccde9`.

**Change:** [plan.md](plan.md) written.

**Reason:** A user fixed queued Slurm jobs' partition by hand one at a time,
while jobs of the same run not yet submitted still went out with the old
`--partition`.

**Plan impact:** `resubmit --executor-option` is the interface. A job not
submitted yet is updated in place, without a stop or an extra attempt, and
`change` warns with the resubmit command.

**Validation:** Documentation only; none needed.

**Remaining:** Step 2.

## Step 2: updating jobs not submitted yet

**Commits:** 2026-12-17 12:23:33 `92adf666`.

**Change:** The engine and dispatcher
([internal/run/engine.go](../../internal/run/engine.go),
[internal/run/dispatch.go](../../internal/run/dispatch.go)) take new
executor options for a job still waiting for dependencies, a retry delay, or
a slot. [internal/projectrun/resubmit.go](../../internal/projectrun/resubmit.go)
and [internal/jobcontrol/resubmit.go](../../internal/jobcontrol/resubmit.go)
report such jobs as `updated`.
[internal/queueops/active_run_note.go](../../internal/queueops/active_run_note.go)
makes `change` warn, naming those jobs. The Web Resubmit dialog
([internal/webui/assets/web_app_actions.js](../../internal/webui/assets/web_app_actions.js))
and the Python client follow. Contracts RUN-40, RUN-41, and WEB-86 (CAN-11
and CAN-12 adjusted), conformance
[conformance/02-lifecycle/resubmit_test.go](../../conformance/02-lifecycle/resubmit_test.go),
docs (FAQ, PYTHON_CLIENT, RECOVERING, WEB, ARCHITECTURE), the guide, and a
release note.

**Reason:** [The plan](plan.md#decisions).

**Plan impact:** Done as planned.

**Validation:** On this commit, rebased onto `36fd4469` (no default
concurrency), these passed:
- `go build ./...` and `go vet`;
- the unit tests (with `NODE_PATH`);
- conformance 02-lifecycle, 03-interfaces, and 05-web;
- pre-commit on the changed files.

The generated CLI and Python views were regenerated and did not change. On
`0df8b1fc`, which builds on this change, `go test ./cmd/... ./internal/...`
and `go test ./conformance/...` passed.

**Remaining:** Entries in [ISSUES.md](../ISSUES.md):
- Job control reads retry-delay and blocked jobs with the wrong state.
- `resubmit`'s skip reasons are worded for running jobs.
- The Web preview treats a `waiting (recorded)` job as resubmittable.
