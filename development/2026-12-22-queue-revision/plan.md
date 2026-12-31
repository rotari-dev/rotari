# Plan: Guard a run's start by what it would run, not by sibling runs

Created: 2026-12-22
Status: done. Implemented on 2026-12-22; see [work-log.md](work-log.md).

## Purpose

Resolve "In a project with concurrent runs, a sibling run's start or end
invalidates `--if-revision` and refuses `--smoke --then-run`". `project.Revision`
([internal/project/edit.go](../../internal/project/edit.go)) hashes
`queue.json` and all of `meta.json`, which every run's `Begin`, `Finalize`
and lock removal rewrite; a run preview's plan hash
([internal/projectrun/plan_revision.go](../../internal/projectrun/plan_revision.go))
also includes the source run, which a sibling run changes. CORE-5 promises
that a preview's revision stays valid until the project's work changes.

## Decision

Split the revision by what each guard promises:

- **Queue revision** for `run`, `retry`, `--smoke --then-run` and the MCP
  preview-then-run: the queue and job definitions a run would take
  (`queue.json`), plus the plan hash. Another run starting or ending does
  not change it.
- **Project revision** (today's `project.Revision`) for edits such as
  `delete`, `change`, `remove` and recovery, which depend on the project's
  run state.
- In the plan hash, the source run counts only when the plan depends on it:
  when it carries results (whose origins are hashed already) or selects by
  earlier results. A plain queue run's plan no longer changes because a
  sibling run became the latest.

## Approach

- Add `project.QueueRevision`; have `CheckRunProjectRevision` and the run
  preview's reported revision use it. Keep `project.Revision` for edits.
- Audit every `--if-revision` consumer (CLI run/retry/smoke, supervisor
  `run.go`, MCP, Web) and `check`'s reported revision: decide per caller
  which promise it makes, and keep `delete --if-revision` on the project
  revision.
- Drop the source run from `PlanRevision` when nothing carried or selected
  depends on it.

## Validation

- Reproduce the review's case as a conformance test: `run --async` of a
  short job, then `run --smoke --then-run` (and `run --dry-run` then
  `run --if-revision`) while it finishes; both start.
- Keep the existing stale-revision tests passing: a queue edit between
  preview and start still refuses; `delete --if-revision` still refuses
  after a run.
- Contracts CORE-5 and the run preview rows, docs, fragment.

## Remaining

None known.
