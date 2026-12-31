# Plan: Run a queue on a schedule, in one frame with probes and continuation

Created: 2026-12-26 (before implementation)
Status: done. Implemented 2026-12-29 ([work log](work-log.md)), which says where the
result differs from what is proposed here. The user agreed to the plan with a
project of its own for each schedule, and asked for a notification choice per
schedule.

## Purpose

`rotari web` runs two kinds of periodic work, both rotari's own: node probes
and the continuation of a cluster's runs. Let the user schedule their own jobs
too, and make the three one mechanism with different contents, managed in one
place and without cron.

The due times, the retry after an error, and the loop are already shared in
[`internal/periodic`](../../internal/periodic/)
([plan](../2026-12-29-periodic-tasks/plan.md)).

## Decided

- `rotari web` runs it. No cron, and no new resident program.
- It appears on the **Scheduled** page with the other kinds.
- **Several jobs, from the queue.** The user fills a project's queue as always
  and schedules it. Inside, the queue is written out once as a workflow
  manifest, and each round reuses that. An earlier version took one command in
  a form.
- **Probes and continuation move into the same frame.**

The first version of this plan proposed a command for cron to call. The user
rejected cron on 2026-12-29.

## How it is used (proposed)

A project's queue gets a **Schedule…** button:

```text
Schedule these 5 jobs
Name   nightly-eval
When   (o) every day at [02:00]   ( ) every [6h]
```

The Scheduled page then has one table for everything:

```text
On    Name          What                    When             Last round             Next
[ON ] nightly-eval  5 jobs                  every day 02:00  today 02:00, success   tomorrow 02:00
[ON ] gpu-nodes     probe partition gpu     every 6h         2h ago, 1 node failed  in 4h
[ON ] cluster-a     continue stopped runs   every 5m         3m ago, nothing to do  in 2m
```

A row opens to its details: the jobs, recent rounds, the full error, edit, and
delete.

## One frame, three contents (proposed)

| | Jobs | Probe | Continue |
| --- | --- | --- | --- |
| Shared by all | name, on/off, when, last round, next, error, skip | same | same |
| A round's work | the saved manifest | a manifest made from the nodes there are now | `rotari continue --all` over ssh |
| Recorded as | a run | a run | the outcome alone |

- **Jobs and probes submit the same way:** a manifest is imported into the
  schedule's project and run. Today probes call `add` once per node. A probe's
  manifest is made anew each round, since a saved one would miss nodes added
  later.
- **Continuation starts no run.** As a job it would leave one every 5 minutes,
  288 a day, nearly all of them saying that there was nothing to do.
- **Settings files stay apart:** `probe-hosts.toml` in a state directory and
  `clusters.toml` for the user. They belong to different places, and one file
  would break those that exist. A new `schedules.toml` holds the jobs' kind.
- **A time of day** becomes possible for all three.

## Proposed

- **A copy, not a link.** Changing the queue later does not change the
  schedule. **Edit** puts its jobs into a queue, where scheduling under the
  same name replaces it. The queue stays as it is after scheduling.
- **A project of its own**, named after the schedule, holds the rounds. In the
  original project a round would replace the queue the user is working on, and
  either would wait for the other's run.
- **Every job runs in every round.** Nothing is carried from the round before,
  unlike `rotari retry`.
- **Daily at a time, or an interval.** An interval alone drifts with every
  restart, and "at night" is what is most often wanted. The time is that of
  the server's host. No weekdays, months, or cron expressions.
- **Missed rounds:** if the server was stopped or asleep at the time, one round
  starts when it is back, however many were missed.
- **Previous round still going:** the due round is skipped with the reason
  shown, as for probes. After an interrupted one, rounds stay skipped until it
  is continued or unlocked; the sidebar's mark says so.
- **Environment:** what a manifest holds for each job, and otherwise that of
  `rotari web`, since the server submits the jobs. The dialog says so.
- **Failures:** a job that fails is a failed run, reported by the
  notifications already set up. Failing to submit is an error of the schedule,
  tried again 10 minutes later.
- **Old runs** are never deleted by rotari. The shortest interval is 10
  minutes, as for probes.
- **The files** follow the rules of `probe-hosts.toml`: regular files the user
  owns that no one else can write, saved by revision. Two servers that see one
  state directory submit a round once, by a lock beside the runs.

### Who may add one

Launching runs only commands registered in a file on the host, but a queue
holds any command. A server started with `--allow-terminal=false` must not gain
a way to run arbitrary commands from the browser. So:

| | Needs |
| --- | --- |
| running what is in the file | `--allow-exec`, as the other kinds |
| adding or editing on the page | `--allow-terminal` too, which already gives a shell |

Without the terminal the page lists the tasks, and turns one on or off, and
says that the file is edited by hand.

## Steps

1. **Submit from a manifest:** one path that imports a manifest into a
   schedule's project and runs it, under a lock, skipping while the previous
   run is active and leaving a round due when this host lacks the scheduler's
   commands. Probes move onto it from
   [`probehosts/scheduler.go`](../../internal/probehosts/scheduler.go). To
   check first: that a manifest carries all a probe job has, its tags included.
2. **A time of day** in `internal/periodic`, next to the interval.
3. **The jobs' kind:** its files, submission, and the API.
4. **The Scheduled page as one table**, with what each kind is for, and the
   queue's **Schedule…**.
5. **Contracts and guides:** a WEB contract, and WEB-95 and WEB-96;
   `docs/WEB.md`, `docs/RUNNING.md`, `docs/SECURITY.md`; and `docs/FAQ.md` and
   `docs/TOOL_COMPARISON.md`, which say that rotari does not start users' jobs
   on a schedule.

## Known limit

Nothing runs while `rotari web` is stopped or its machine sleeps. The page
shows when it last looked, stopping the server says how many tasks stop with
it, and `rotari web --detach` keeps it running. For work that must not be
missed, that is a real limit, and the form says so.

## Non-goals

- Cron expressions, event triggers, chains of tasks, and making up every
  missed round.
- Workflow logic
  ([tool comparison](../../docs/TOOL_COMPARISON.md#workflow-engines)).
- One settings file for every kind.

## Later, if wanted

- A CLI command, MCP tool, and Python method to schedule a queue.
- Comparing a round with the previous one, and notifying only on a change.

## Validation

- Unit tests with a fixed clock: due, early, missed several times, and a time
  of day across both daylight-saving changes.
- Conformance through the binary: a round that is due, early, skipped, and not
  submittable; two servers submit one round; another user's file is refused; a
  queue with other jobs is left untouched; a page without the terminal cannot
  schedule a queue.
- The probe tests after step 1, unmodified but for how a round is submitted.
- A page test of the form and list, and a look in a real browser.
