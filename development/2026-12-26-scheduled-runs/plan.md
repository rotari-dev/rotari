# Plan: Scheduled runs

Created: 2026-12-26 (before implementation)
Status: On hold. The user asked for the plan only and will decide later;
nothing is implemented, and no decision below marked "proposed" is agreed.

Update 2026-12-29: the user rejected cron as the way to run periodic work, so
"Who starts a due run" below must be rewritten before this is taken up.
`rotari web` runs it, through what
[periodic tasks](../2026-12-29-periodic-tasks/plan.md) shares.

## Purpose

Run a job definition at an interval, such as a nightly evaluation, without
the user starting it. Rotari already does this for one kind of job, its own
host probes ([scheduled node probes](../2026-12-23-scheduled-node-probes/plan.md)).
Their timing, skipping, retry, and locking do not depend on probes.

There was no concrete use when this was written. Without one, the first
version risks being cron with more to configure. Before starting, name one
real job to schedule and check the proposals against it.

## Who starts a due run

`rotari web` runs the probe schedules. That suits probes: they refresh what
its own pages show, and a gap while it is stopped costs little. It does not
suit users' jobs. `rotari web` is a viewer that people stop and restart, and
stopping it would silently stop the experiments.

| Option | For | Against |
| --- | --- | --- |
| Only `rotari web` starts due runs | nothing to set up | stopping the viewer stops the schedule |
| A resident scheduler of its own | a clear role | another resident program, which the user does not want |
| **A command that starts what is due and exits (proposed)** | nothing resident; anything can call it | reliable use needs one cron or systemd timer line |

Proposed: the command, here called `rotari schedule run-due`, is the feature,
and its callers are interchangeable.

- `rotari web` does the same pass every minute while it runs, with
  `--allow-exec`, so casual use needs no setup.
- For schedules that must not depend on the Web UI, one crontab line calls
  the command every few minutes. Cron only wakes it: the interval, skipping,
  and history stay in rotari, and one line serves every schedule.
- Both may be used together. A pass decides and submits under a lock, as the
  probe scheduler does, so a round is never submitted twice.

The started run has its own coordinator (`run --async`), so it does not
depend on the caller staying alive.

Because a schedule can still stop unnoticed, the Web UI and a listing command
show when due runs were last looked for, and which schedules are overdue.

## Scope of the first version (proposed)

- Run one job definition file (what `rotari export` writes and `import`
  reads) at an interval.
- A schedules file of its own, not `probe-hosts.toml`, read only under the
  same rule: a regular file the user owns that no one else can write.
- `rotari schedule`: list, run what is due, and preview it with `--dry-run`.
- The Web UI lists schedules with last, next, skipped, failed, and overdue
  rounds, and turns them on and off.

## Later, if wanted

- Compare a round with the previous one and notify only on a change. This is
  what would add most over cron.
- Create and edit schedules from the Web UI, MCP, and the Python client.

## Non-goals

- Event triggers, chains of runs, and backfill of missed rounds.
- Conditional workflow logic; rotari does not become a workflow engine
  ([tool comparison](../../docs/TOOL_COMPARISON.md#workflow-engines)).

## Proposed decisions

- **Permission:** `--allow-exec` covers the passes `rotari web` makes. No new
  option.
- **Environment and working directory:** each schedule states both, and is
  refused without them. Otherwise a run would take those of whoever called
  the command: a shell, `rotari web`, or cron's nearly empty environment.
- **Project:** each schedule runs in a project used for nothing else.
  Importing replaces a project's queue, so sharing one with interactive work
  could lose queued jobs. A round is refused, not merged, when the queue
  holds jobs the schedule did not put there.
- **Previous round not finished:** the due round is skipped with its reason.
  An interrupted previous round does the same until it is continued or
  unlocked, so it must also send a notification; otherwise the schedule
  stays stopped with no sign outside the Web UI.
- **Missed time:** after a gap, one round starts; the rest are not made up.
- **Failure to submit:** recorded and tried again later, as for probes. A
  host without the scheduler's commands records nothing and leaves the round
  due.
- **Runaway use:** usage budgets
  ([plan](../2026-12-24-usage-budgets/plan.md)) apply to scheduled runs as to
  any other.

## Open questions

- What is the first real job, and does cron alone already serve it?
- Is the job definition read again at each round, or fixed when the schedule
  is made? Reading it again picks up edits, including half-finished ones.
- Intervals only, or also times of day ("every night at 2")? Probes have
  intervals only; a nightly job wants a time and a time zone.
- How many past runs to keep, and does the schedule delete older ones? The
  default should delete nothing.
- One schedules file per state directory, as probes have, or one per user?
  The cron line must know which state directories to look at.
- Should probe schedules also be submitted by the command, so that they too
  can run without `rotari web`?
- Command and file names.

## Implementation outline

1. Move the timing, records, and locking of
   [`internal/probehosts/scheduler.go`](../../internal/probehosts/scheduler.go)
   into a package that knows nothing of probes, with no change in behavior.
2. The schedules file, `rotari schedule`, and its contract.
3. The pass in `rotari web`, the Web UI list, and the overdue mark.
4. Guides: a crontab and a systemd timer example, and corrections to
   `docs/TOOL_COMPARISON.md` and `docs/FAQ.md`, which say that rotari does
   not run users' jobs on a schedule.

## Tests and validation for completion

- Unit tests of due times with a fixed clock, including a gap and, if times
  of day are supported, daylight-saving changes.
- Conformance through the binary: a due, an early, a skipped, and a failed
  round; two callers at once submit one round; a missing environment or
  working directory is refused; another user's file is refused; a queue with
  other jobs is left untouched.
- The probe schedule tests pass unchanged after step 1.
- A real Slurm check started from cron, whose environment differs most from
  a login shell's.
