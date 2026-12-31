# Plan: Workflow definitions with triggers

Created: 2027-01-01 (before implementation)
Status: done. All seven steps are implemented.
Remaining: the static demo has not been built whole, and the scan of projects
has not been measured on a network file system.

Builds on the [scheduled queues](../2026-12-26-scheduled-runs/plan.md).

## Purpose

Rotari may later need what workflow engines have, such as starting a run when
something happens. Give scheduled queues a file format and a place that can
grow into that, without building it now.

Scheduled queues are not in a release yet (v0.1.42 is the latest), so their
files can still change without a migration. After a release they cannot.

## Today

A schedule is spread over a state directory:

| What | Where |
| --- | --- |
| Name, time, directory, on or off, source project | `schedules.toml` |
| Jobs | `schedules/NAME.yaml`, a version 1 manifest |
| Last round, errors, skips | `projects/NAME/schedules.json` |

Another way to start a run would need another file of this kind.

## The model

| | Role | Lasts |
| --- | --- | --- |
| Workflow definition (new) | Jobs, and what starts them | Until deleted |
| Queue | Draft of the next run | Until a run takes it |
| Run | Record of one execution | Unchanged once made |

A definition belongs to a project. When a trigger fires, a run is made from
the definition. Schedules are the first kind of trigger.

**The queue is not extended.** A run empties it, while a schedule must stay.
A queue with a schedule would leave open whether a run empties it, whether
`add` and `copy` change later rounds, and where to prepare a run by hand.

## Format

`projects/NAME/workflow.yaml`:

```yaml
version: 2
directory: /home/me/exp
triggers:
  - schedule: {at: "02:00"}      # or {interval: 6h}
jobs:
  - name: eval
    command: [python, eval.py]
```

- `jobs` is exactly that of a version 1 manifest, read by the same code.
- `directory` is the absolute path the jobs run in, as now.
- `triggers` is a list. Each entry has one key, its kind, with that kind's
  settings. **Any one of them starts a run.** A condition such as "both A and
  B finished" would be a kind of its own.
- For now exactly one trigger is accepted, and `schedule` is the only kind.
  More than one, an unknown kind, or an unknown key is an error that names it.
- `workflows` is reserved for several named definitions in one project, and
  refused until then.

`triggers` was chosen over `on`, which YAML 1.1 readers such as PyYAML take
for `true`; over `schedule`, which leaves no place for events; and over
`when`, which reads as a condition on a job.

Version 1 stays what `rotari export` writes and `rotari import` reads.
`import` refuses version 2 and says why: putting its jobs in the queue would
silently drop the triggers.

## Decided with the user

- The definition is YAML, extends the workflow manifest, and belongs to a
  project.
- The key is `triggers`.
- The Scheduled page gathers the schedules of all projects.
- Only the groundwork is built now.

## Proposed

Each of these can still be changed.

- **Each schedule keeps a project of its own.** Rounds in the project the user
  works in would change which run is the latest, which `retry` and `show` take
  by default, and would share its queue.
- **On or off is state, not definition.** It moves out of the file, so the
  switch on the page never rewrites the YAML. The source project (`from`),
  which only **Edit jobs** uses, moves with it. Both go in
  `projects/NAME/workflow-state.json`. A missing file means on, so a
  definition written by hand runs; an unreadable one is reported and starts
  nothing.
- **Changing the time on the page edits only that value** and keeps comments.
  The YAML library keeps comments but not blank lines, and evens out the
  indentation. Should a comment be lost after all, the page asks first.
- **`schedules.json` stays as it is.** With one trigger, one record per
  project is enough. Several triggers will need a record each, and so a stable
  name each.
- **Probes and clusters keep their files.** They are rotari's own work, not
  the user's workflows. They stay on the Scheduled page.
- **No migration.** `schedules.toml` was never released. The page and server
  log say when one is left over, so that schedules made with a development
  build do not stop unnoticed.

## `rotari run` and a later command

`rotari run` always starts one run now. It does not become a registration when
a schedule is present: it waits and returns the result as its exit code, and
scripts and the Python client rely on that.

Later, not in this plan:

- `rotari schedule -p PROJECT FILE` (name open) to install a definition;
- `rotari run` with an option that starts an installed definition by hand.

Until then a definition is made with **Schedule…** or written by hand.

## Implementation

1. **Format.** In `internal/workflow`, read and write version 2, sharing the
   job parsing and checks of version 1. `import` refuses version 2.
2. **Storage.** `internal/queueschedule` reads and writes one definition per
   project in place of `schedules.toml` and `schedules/`. The rules of
   `schedulefile.Read` stay: a regular file that the user owns and no one else
   can write.
3. **Passing.** `Kind.Pass` looks for definitions in the projects of each state
   directory, instead of reading one file. This runs every minute:
   5000 projects without a definition take about 24 ms on a local disk. A
   network file system has not been measured. One broken
   definition must not stop the others.
4. **Web.** `/api/schedules` and the Scheduled page keep their behavior. Errors
   are shown for the project they belong to. **Delete** removes the definition
   and its state, and keeps the project and its runs.
5. **Deleting a project** now deletes its definition too, so its schedule
   ends. The confirmation says so.
6. **Contracts and documents.** WEB-105 and the manifest contracts;
   `docs/RUNNING.md`, `docs/WORKFLOW_MANIFESTS.md`, `docs/CONCEPTS.md`,
   `docs/ARCHITECTURE.md`; the static demo in `scripts/generate-static-web.sh`;
   and the unreleased note on scheduled queues.
7. **The project page.** Show and manage the project's schedule there, as
   below. This comes last, once the storage and API have settled.

Steps 1 to 6 should be in the release that first has scheduled queues. Step 7
changes no file format, so it can follow in a later one.

### The project page

The definition belongs to a project, so its page is where to look for it. Today
the page of a schedule's project shows only its runs and an empty queue, and
nothing says that it runs on a schedule.

A **Schedule** section above the queue, only in a project with a definition:

```text
Schedule   [ON ]  every day 02:00   Edit   Edit jobs   Delete
Next round tomorrow 02:00 · Last round today 02:00, success
Jobs (5)   eval, summarize, ...
```

- It shows what the Scheduled page's row does, with the full error or the
  reason a round was skipped, the directory, and the jobs of the definition.
- It has the same actions, through the same API and the same code as the
  Scheduled page, so that the two cannot differ. They need the same
  permissions; without job control the section is read-only.
- The jobs are labeled as those of each round, apart from the queue, which
  stays the draft of one run.
- A row of the Scheduled page links to it, and the section links back.
- A project whose queue was scheduled links to the schedules made from it.
- **Schedule…** stays above the queue of other projects. In a schedule's own
  project, jobs left in the queue keep rounds from starting, so the section
  says so.
- A static export shows the section without actions, if it has the data.

The section does not show the YAML; `/api/schedules` gives its path.

## Non-goals

- Event triggers, several triggers, and several workflows in a project.
- Cron expressions, conditions, expressions, and passing values from an event
  to jobs.
- A command, MCP tool, or Python method for definitions.
- Running schedules without `rotari web`.

## What events would add

Recorded so that the format does not rule them out. None is designed here.

```yaml
triggers:
  - run_finished: {project: train, result: success}
```

- **Once per event:** a record of the events already handled, kept across
  restarts and shared by servers on one state directory. The schedule's lock
  and record do this for times only.
- **Events while busy or stopped:** a schedule skips a round while the last one
  runs, and makes up one missed round. An event may have to wait or be kept
  instead, so each kind may need its own rule.
- **Loops:** two projects could start each other forever.
- **Several workflows:** `show`, `retry`, and `latest` would have to choose
  among the runs of different workflows.

## Validation

- Unit tests: version 2 read and written; each refused form named in its
  error; version 1 unchanged; comments kept when the time changes.
- Conformance through the binary: the existing WEB-105 tests, changed only
  where they write the files; a definition written by hand runs; one that is
  broken or writable by others is reported while another project's still runs;
  `import` refuses version 2 and leaves the queue alone; deleting the project
  ends its schedule.
- The page tests, and a look in a real browser. For the project page: with and
  without a definition, turned off, broken, skipped, and read-only; and a
  change made there shows on the Scheduled page.
- The static demo is built, since an unknown key in its schedule has broken it
  before (`9efcc46e`).

## Open questions

- The name of the later command.

## As built

**Departures**

- **Comments:** the page keeps comments when it changes the time, but the YAML
  library drops blank lines and evens out the indentation. **Schedule…** over an
  existing schedule rewrites the file, so it asks before dropping comments.
- **A broken definition** cannot be turned on or off, moved, or replaced while
  its state is unreadable: whether it was off is not guessed. It can be deleted.
- **A definition may be written into any project,** also one in use. The guide
  advises a project of its own; only **Schedule…** insists on one.
- **The project page** has the section only while there is something to show, so
  projects without a schedule are drawn as before. When the schedules cannot be
  read, only a section already there says so. It does not show the YAML;
  `/api/schedules` gives its path.
- **Export:** `rotari export` does not give definitions, as proposed.
- **A leftover `schedules.toml`** is reported by path on the page and in the
  scheduler's log.

**Validation**

On macOS, on the change rebased onto `913da5af`, beside other test runs:

- Every package outside `conformance/`, and `conformance/05-web`, was run plainly
  and with `-race`. No data race was reported. Three tests failed once each:
  `TestManagerReusesOnlyLiveMatchingLaunches`, which fails on `main` too;
  `TestWrapperListsWrittenFilesWhenCancelledOrTimedOut`, both in
  [ISSUES.md](../ISSUES.md); and `TestWebJobLogAddresses`, whose temporary
  directory could not be removed, and which passed four times when repeated.
- `conformance`, `01-resolution`, `02-lifecycle`, and `03-interfaces` passed
  plainly. The flag-pair packages, `04-coordination`, `06-selectors`, and
  `-race` for conformance other than `05-web` had not finished at the commit.
- The page tests ran on Node 23.7 with a stand-in for
  `zlib.createZstdDecompress`, which it lacks and jsdom's dependency expects.
- The project and Scheduled pages were looked at in Chrome.

**Remaining**

- The static demo's script needs GNU `date` and TensorBoard. Only its changed
  part was run, on macOS: both schedules were read and the first round ran.
- Only a local disk was measured: about 24 ms for 5000 projects without a
  definition.
- [ISSUES.md](../ISSUES.md) has a flaky launcher test found on the way.
