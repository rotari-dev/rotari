# Running jobs on a schedule

Run a project's queue every night, every few hours, or once at a time, with
`rotari web`.

## Schedule a queue

1. Fill a project's queue with `rotari add` as usual.
2. In the Web UI, open **Scheduled**, press **Schedule a queue**, and choose the
   project. Or open the project and press **Schedule…** above its queue.
3. Fill in the form:
    - **Name:** any name, such as `nightly`. The runs go into a project of this
      name, apart from the one you work in.
    - **Directory:** where the jobs run, as if you typed `rotari run` there.
    - **When:** one of the times below.
4. Keep the server running: `rotari web --detach`. Nothing runs while it is
   stopped.

| When | What runs |
| --- | --- |
| every `6h` | A round at once, then one every 6 hours; at least `10m` |
| daily at `02:00` | One round a day at that time of the machine `rotari web` runs on |
| once at `22:00` | One round the next time it is that time; then the schedule turns off |

A round is one run of all the schedule's jobs. Nothing is carried over from the
round before.

## What is kept where

Three things hold jobs, and they differ in how long they keep them:

| | What it is | Kept in | Lasts |
| --- | --- | --- | --- |
| Queue | The draft of the next run | `queue.json` | Until a run takes its jobs |
| Workflow definition | Jobs, and when and where to run them | `workflow.yaml` | Until you delete it |
| Run | The record of one execution | `runs/<run-id>/` | Unchanged once finished |

A schedule is a project with a workflow definition. It is a project of its own,
not a setting of the one whose queue you scheduled. Scheduling the queue of
project `exp` as `nightly` makes the project `nightly`, with a copy of the
jobs:

```mermaid
flowchart TB
  subgraph exp ["Project exp: where you work"]
    queue[("Queue<br/>draft of the next run")]
    runs[("Runs you started")]
  end
  subgraph nightly ["Project nightly: the schedule"]
    definition[("Workflow definition<br/>when, where, and a copy of the jobs")]
    rounds[("Runs, one for each round")]
  end
  queue -- "rotari run<br/>takes the jobs" --> runs
  queue -- "Schedule…<br/>copies the jobs" --> definition
  definition -- "rotari web, each time:<br/>copies the jobs into a new run" --> rounds
  definition -. "Edit jobs<br/>copies them back" .-> queue
```

- **Scheduling copies, running takes.** The queue of `exp` keeps its jobs when
  you schedule it, and loses them when you run it. A schedule that runs once is
  the exception: it takes them, as a run does.
- **The two are then apart.** What you add to the queue of `exp` reaches
  `nightly` only when you schedule it again under that name, which replaces
  the jobs there.
- **The queue of `nightly` is for the rounds.** Each round puts its jobs there
  for the moment it starts, so leave it empty: with other jobs in it, no round
  starts.
- **One project can have several schedules,** such as `nightly` and `weekly`,
  each a project with its own copy.

## Common tasks

### Change the jobs

Press **Edit jobs** on the schedule's row. The jobs are put back in the queue
they came from, which must be empty. Change them there, then schedule the queue
again under the same name.

### Set the time before there are jobs

An empty queue can be scheduled too. Nothing runs until you add jobs to it and
schedule it again under the same name. An empty queue never replaces a schedule
that has jobs.

### Collect jobs over the day and run them at night

1. Add jobs to a queue through the day.
2. Schedule it **once at**, for example, `22:00`. The jobs leave the queue, so
   you can collect the next ones there.
3. After the run, schedule those under the same name.

Until it has run, the jobs may be in no queue any more, so the page asks before
you replace or delete the schedule. To run both batches, give the second
another name.

### Turn off, move, or delete a schedule

The **Scheduled** page lists every schedule with its last and next round. Turn
one on or off, change its time with **Edit**, or **Delete** it, which keeps its
runs. The page of the schedule's project shows the same above its queue.
Deleting the project also ends its schedule.

### Turn off its notifications

Turn off the bell on its row. It is
[the bell of its project](NOTIFICATIONS.md#turn-notifications-off-for-a-project-or-state-directory).

## When a round does not start

The schedule's **State** says why, and the sidebar marks **Scheduled** while
one fails or is skipped.

| Cause | What happens |
| --- | --- |
| The round before is still running, or was interrupted | The round is skipped. [Continue or unlock](RECOVERING.md) an interrupted run to let the next one start. |
| `rotari web` was stopped at the time of a daily round | One round starts when it is back, however many were missed. |
| The run could not start, such as when the scheduler refuses it | It is tried again 10 minutes later. |
| The schedule has no jobs yet | Nothing runs until you schedule the queue again with some. |
| The queue of the schedule's project holds jobs | No round starts until it is empty. |
| This machine lacks the scheduler's commands | The round is left to a `rotari web` on a machine that has them. |
| `workflow.yaml` cannot be read | That schedule does not run; others go on. |

A job that fails is an ordinary failed run.

## Environment, settings, and permissions

- **Environment:** a job runs with the environment it was added with if it has
  one of its own, else with that of `rotari web`.
- **Project settings:** the `config.toml` and `notifications.toml` of the
  project you scheduled do not apply to the schedule's own project. The page
  warns when there are some, so that you can copy them.
- **Permissions:** rounds run only on a server with `--allow-exec`, which is on
  by default. Scheduling a queue from the page also needs `--allow-terminal`,
  since it runs any command as you. See
  [the security model](SECURITY.md).
- **Several servers:** servers that share a state directory start each round
  once.

## Write a workflow definition by hand

The jobs and the time are in `projects/NAME/workflow.yaml` of the state
directory. You can edit it, or write one in a new project's directory; the
server finds it within a minute:

```yaml
version: 2
directory: /home/me/exp
triggers:
  - schedule: {at: "02:00"}
jobs:
  - name: eval
    command: [python, eval.py]
```

- `version` is `2`, and the file is YAML.
- `directory` is the absolute path the jobs run in.
- `triggers` lists what starts a run. For now it takes one trigger, a
  `schedule`, in one of three forms: `{interval: 6h}`, `{at: "02:00"}`, or
  `{at: "22:00", once: true}`.
- `jobs` is as in a [workflow manifest](WORKFLOW_MANIFESTS.md), without results
  of earlier runs. With `jobs: []` nothing runs until you add some.

The file must be yours and writable by no one else. Give it a project of its
own: `retry` and `show` take the latest run, which may be a round's. Whether the
schedule is on, and the project it was made from, are in `workflow-state.json`
beside it.

The [schedule example](https://github.com/rotari-dev/rotari/blob/main/examples/schedule.sh)
writes a definition and runs its first round.

`rotari import` refuses a definition, since a queue cannot hold its triggers. To
import its jobs alone, give a copy `version: 1` without `directory` and
`triggers`.

## What else runs at set times

The **Scheduled** page lists two other kinds of task, which have their own
guides:

- [Scheduled probes](RUNNING.md#scheduled-probes) check hosts before your jobs
  reach them.
- [Continuing runs of a cluster](RECOVERING.md#continue-runs-of-a-cluster-automatically)
  picks up runs that a cluster interrupted.
