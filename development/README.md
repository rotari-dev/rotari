# Development Notes

This directory contains internal work tracking for issues and plans, including what was built from each plan. It complements, but does not replace, contracts, user documentation, or GitHub issues.

## Tracking issues

Use [ISSUES.md](ISSUES.md) for bugs, design concerns, and technical debt discovered during development.

- Add unresolved items under `Open`. Keep each entry concise and actionable; include the affected area, the condition or steps that reproduce it, and expected versus actual behavior when known.
- Record the root cause, relevant invariant, regression test, and affected interfaces when those details are available. Do not guess at a cause that has not been established.
- Do not use this list as a backlog for planned features or as a replacement for GitHub issues.
- When an item is fixed, remove it. The fix's commit, its regression test, and the contract keep the record. Move it to `Resolved`, in a few lines, only when something is left that they do not say: a cause not established, evidence to collect if it recurs, a known limitation, or a fix that no test or contract covers.

## Creating a plan directory

Create a dated directory for substantial, cohesive work (such as a multi-commit feature or refactoring), not for every small fix. Use a lowercase kebab-case name after the date: `development/YYYY-MM-DD-example-feature/`. When planning before implementation, use the date the plan is written, add `plan.md` as the entry point, and put the creation date near its title. Write plan content in English and include, as appropriate:

- purpose, scope, and non-goals;
- decisions and constraints;
- implementation approach or phases;
- status and remaining work, in the form below;
- tests and validation needed for completion.

Prefer a focused plan over adding a section to an unrelated plan. Link to related plans with relative Markdown links. Update the plan when implementation changes its assumptions or materially advances its status.

A plan records what was decided at the time, not current behavior. Where they differ, `contracts/` and the code take precedence. Before a substantial change, search the existing plans for earlier decisions and rejected alternatives.

### Status

Put the status in its own paragraph near the title, as one of these words followed by any text:

```text
Status: active. Phases 1 and 2 are implemented.
Remaining: phase 3, which awaits the user.
```

- `proposed`: nothing is implemented yet, agreed or not.
- `active`: partly implemented, with phases or decisions left.
- `done`: implemented. Checks or small follow-ups may be left.
- `dropped`: decided against. Say why.
- `superseded`: another plan replaces it or the rest of it. Link that plan.

Add the `Remaining:` line whenever something is left, and remove it when nothing is. `python3 scripts/list_plans.py` lists the plans by status, `--remaining` only those with work left; it fails when a plan has no valid status.

### Work started before a plan exists

If substantial work was already underway or completed before a plan was written, still create a directory for it, with a short `plan.md` that gives the purpose, the decisions made, and the `As built` section below. Use the date of the first related commit as the directory prefix. Do not create directories for small, isolated fixes that do not warrant a plan.

Example layout:

```text
development/
  README.md
  ISSUES.md
  2026-10-02-example-feature/
    plan.md
```

## Recording what was built

Record the outcome in an `As built` section at the end of `plan.md`, in the
same commit as the implementation. Do not create a `work-log.md`, and do not
make a separate commit only to record a commit's ID or time: `jj log` already
has what changed and when. Write only what the history and the diff do not
show, grouped by phase or cohesive change:

- **Departures:** where the implementation differs from the plan, and why;
  decisions made, reversed, or opened on the way.
- **Validation:** commands and checks actually run and their results, and what
  was not checked. Do not infer a pass from a test existing in the diff.
- **Remaining:** known follow-up and related `ISSUES.md` entries, or "None".

Update the plan's status in the same commit. Add a later note only for a result
that could not be known then and matters, such as a CI failure or a check on a
real cluster; include it in the next related commit when there is one.

Existing `work-log.md` files stay as history. Do not extend them; when work
continues on an older plan, add `As built` to its `plan.md`. Keep old plan
directories named for the date the work began.
