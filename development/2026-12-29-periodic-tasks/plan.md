# Plan: One place for periodic work in `rotari web`

Created: 2026-12-29 (before implementation)
Status: done. Implemented 2026-12-29; step 2, continuation, under
[its own plan](../2026-12-29-remote-continue/plan.md).

## Purpose

`rotari web` already submits scheduled host probes
([plan](../2026-12-23-scheduled-node-probes/plan.md)). Continuing interrupted
runs ([plan](../2026-12-29-remote-continue/plan.md)) is the second kind of
periodic work, and [the user's own commands](../2026-12-26-scheduled-runs/plan.md),
planned only, would be a third. Take the part they share out of `internal/probehosts`
and show all periodic work in one place, instead of building it again per kind.

## Decided

- `rotari web` runs periodic work. No new resident program, and no cron: the
  user wants it managed inside rotari, in one place.
- The shared part is extracted from two real kinds, probes and continuation.
  Nothing is added only for scheduled runs.

- `rotari web` is where periodic work runs, not what it is. The scheduler
  knows nothing of pages or HTTP, and a hidden command, `rotari __scheduler`,
  runs the same one without the Web UI. Like `__server`, it is left out of
  help, completion, the schema, and the guides. It keeps the two apart, lets
  tests run the scheduler alone, and is what a public `rotari scheduler`
  would become if sharing a process with the Web UI proves a problem.

## What is shared

From [`scheduler.go`](../../internal/probehosts/scheduler.go):

| Shared | Stays with each kind |
| --- | --- |
| the one-minute loop and a pass on request | its settings file and form |
| when a task is due, and when it is next | what a round does |
| the record of the last round, error, and skip | whether the previous round blocks this one |
| retry 10 minutes after an error | where records are kept, and which lock guards a round |
| the problem found in the last pass, shown but not recorded | what a round's result says |

Records and locks stay with each kind because their owners differ: a state
directory's `probe-hosts` project for probes, this machine's master directory
for continuation.

## Steps

1. Move the shared part to a package of its own (proposed:
   `internal/periodic`) that knows nothing of probes. No change in behavior:
   `probe-hosts.toml`, `schedules.json`, `/api/probe-hosts`, and WEB-96 stay as
   they are; of their tests, only the line that hands the scheduler to the Web
   server changes.
   `rotari web` runs it in its own process, as now; `rotari __scheduler` runs
   it in the foreground until SIGINT or SIGTERM. Both may run at once: the
   locks that keep two servers from submitting one round cover this too.
2. Build continuation on it.
3. Add a Web UI page, in the sidebar's Views, listing every periodic task of
   either kind: on or off, what it does and to what, interval, last round and
   its result, next round, error, and when the server last looked. One Add
   button asks for the kind, then shows that kind's fields.

Decided 2026-12-29: the probe schedules move to that page from the Host report
page, which keeps only a link, so periodic work is managed in one place. The
page is built with the probes first, before step 2.

## The page

Proposed name: **Scheduled**, at `/scheduled/`, live server only.

```text
Scheduled                               last looked: 1 min ago   [+ Add]

 On/off  What                          Every  Last round        Next
 [ON ]   Continue interrupted runs     5m     3m ago, nothing   in 2m
         cluster-a                                 to do
 [ON ]   Probe nodes: gpu-nodes        6h     2h ago, run ...   in 4h
         partition gpu
 [OFF]   Probe nodes: cpu-nodes        6h     3d ago, run ...   -
         partition cpu
 [ON ]   Continue interrupted runs     5m     ! cannot ssh      in 2m
         cluster-b
```

- A row opens to its details: recent results, the full error, edit, delete.
- The sidebar link is marked while a task that is on has an error, so a
  failure is seen without opening the page.
- A server that runs no periodic work (`--allow-exec=false`) lists the tasks
  and says that none runs, as the probe section does now.

Moving the probes changes where they are shown, not how they work: the form,
the save rules, `/api/probe-hosts`, and `probe-hosts.toml` stay. The section
followed the Host report page's state directory choice; the new page has none
and lists every state directory in one table, with a column that names it. **Probe now** stays on the Host report page: it is
one probe on request, not periodic work.

To change with it: WEB-95 and WEB-96 and their page tests, `docs/WEB.md`,
`docs/RUNNING.md` (Scheduled probes), and the hint `rotari config
--probe-hosts` prints, all of which name the Host report page.

## Non-goals

- One settings file or one form for every kind.
- Times of day, time zones, and making up missed rounds.
- Running users' jobs on a schedule.

## Known limit

Nothing periodic happens while `rotari web` is stopped or its machine sleeps.
This must not go unnoticed: the page shows when it last looked, and stopping
the server from its terminal or the Web UI says how many tasks that are on
stop with it, and that Ctrl-D or `--detach` keeps them running.

## Validation

- Unit tests of the shared package with a fixed clock: due, early, error and
  retry, skip, restart.
- Existing probe unit and conformance tests after step 1, unmodified but for
  that line; the page tests follow the list to its new page.
- Conformance: `rotari __scheduler` submits a due probe round with no Web UI
  running; beside a `rotari web`, a round is submitted once; help, completion,
  and the schema do not name it.
- A page test with one probe schedule and one continuation target.
