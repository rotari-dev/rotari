# Plan: Reliable Run Acceptance and Failure Evidence

Created: 2026-12-15
Status: done. Complete. The triggering fix is `5b10c874`. The follow-up work was
split on 2026-12-15 into one plan per feature (listed below), and every plan
listed here was implemented the same day and merged into `main`; see each
plan's work log. This file is an index and keeps the history of the original
fix in [work-log.md](work-log.md).

## Purpose

Make the run-acceptance boundary reliable and diagnosable. A run must not be
accepted and then refused by a second, inconsistent validation pass; if an
operational failure happens after acceptance, users must see its reason.

The triggering bug, a left-out job with a root-level output pattern stopping
an accepted run, is fixed in `5b10c874` (RUN-33): `Execute` checks output
watches only for the jobs it executes, and the supervisor's runner writes
its errors to `server.log`.

## Follow-up plans

Each can be decided and landed on its own. Suggested order:

1. [Record why an accepted run stopped](../2026-12-15-run-failure-record/plan.md):
   the user-visible gap (a failed run looks `incomplete`/`pending` and
   async/MCP/Web starts report success). Its findings show that no error
   `Execute` returns leaves submission uncertain, which makes this smaller
   than first planned.
2. [One expansion of declared output patterns](../2026-12-15-declared-output-expansion/plan.md):
   four expansion sites with four variable sets; asks whether `Execute`
   should consume the plan `PlanRun` accepted instead of re-planning.
3. [`watch_dirs` on MCP run and preview](../2026-12-15-mcp-watch-dirs/plan.md):
   small, independent.
4. [Keep the run supervisor's warnings where users look](../2026-12-15-supervisor-diagnostics/plan.md):
   proposes reusing the per-run `progress.jsonl` rather than a new run log;
   also covers the coordinator's lost notification warnings.

The original Phase 5 (contracts, docs, validation) is now part of each plan.

## Other plans from the 2026-12-15 review

A review of the changes since v0.1.36 on the same day produced these plans;
the bugs behind them are in [ISSUES.md](../ISSUES.md):

- [Web control request guard](../2026-12-15-web-control-guard/plan.md) —
  security; recommended before anything else.
- [Notification delivery](../2026-12-15-notification-delivery/plan.md)
- [Attempt status text from jobstatus](../2026-12-15-attempt-status-text/plan.md)
- [Shared attempt measurement](../2026-12-15-usage-attempt-measurement/plan.md)
- [MCP tool arguments](../2026-12-15-mcp-tool-arguments/plan.md)

## Changes from the original single plan

- Split per feature, following the project's one-plan-per-feature practice.
- Phase 3's three-way classification of `Execute` failures (submission
  impossible / completed / may have happened) was dropped: every error
  return of `Execute` happens either before the dispatcher exists or after
  every dispatched job has a final result; uncertain submission comes only
  from an interrupted coordinator, which RUN-12 and `unlock` already handle.
- Phase 1 gained the fourth expansion site, collision declarations
  (`written.DeclarationsFromJobs`), which hard-codes `ROTARI_ARRAY_TASK_ID`
  and does not expand the job-directory variable.
- Phase 4 now proposes the existing `progress.jsonl` instead of a new
  per-run diagnostic log.
