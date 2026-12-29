# Plan: Run your own command at an interval

Created: 2026-12-26 (before implementation)
Status: Rewritten 2026-12-29 at the user's request; plan only, nothing is
implemented. "Decided" holds what the user has agreed to; everything under
"Proposed" is still to be agreed.

## Purpose

`rotari web` runs two kinds of periodic work, both rotari's own: node probes
and the continuation of a cluster's runs. Let the user add a third kind, a
command of their own, such as a nightly evaluation, so that periodic work is
managed in one place and needs no cron.

The shared part exists: [`internal/periodic`](../../internal/periodic/) holds
the due times, the retry after an error, and the loop
([plan](../2026-12-29-periodic-tasks/plan.md)). This plan adds a kind to it
and shares more between that kind and the probes.

## Decided

- `rotari web` runs it. No cron, and no new resident program.
- It appears on the **Scheduled** page with the other kinds.

The first version of this plan proposed a command for cron to call. The user
rejected cron on 2026-12-29.

## How it is used (proposed)

On the Scheduled page, a third section, **Your commands**, with **Add
command**:

```text
Name       nightly-eval
Command    python eval.py --latest
Directory  /data/me/project
When       (o) every day at [02:00]   ( ) every [6h]
Run on     local | Slurm | ...        options [--gres=gpu:1]
```

```text
On    Command                   When             Last round             Next
[ON ] nightly-eval              every day 02:00  today 02:00, success  tomorrow 02:00
      python eval.py --latest
```

Each round is an ordinary run of a project named after the task, with that one
command as its job. Its log, history, usage, notifications, and diagnosis
therefore work as for any run, and the last round links to it. A command that
needs several jobs can be a script that starts them.

## Proposed

- **One command, one job.** Not a job-definition file, which is what `import`
  reads: it needs a file to be written and kept up to date before anything can
  be scheduled. It can be added later as another choice beside the command.
- **Daily at a time, or an interval.** An interval alone drifts with every
  restart, and "at night" is what is most often wanted. The time is that of
  the server's host. No weekdays, months, or cron expressions.
- **Missed rounds:** if the server was stopped or asleep at the time, one round
  starts when it is back, however many were missed.
- **Previous round still going:** the due round is skipped with the reason
  shown, as for probes. After an interrupted one, rounds stay skipped until it
  is continued or unlocked; the sidebar's mark says so.
- **Environment:** that of `rotari web`, since the server submits the job. The
  form says so, and that a conda environment is best named in the command, such
  as `conda run -n myenv python eval.py`.
- **Failures:** a command that fails is a failed run, reported by the
  notifications already set up. Failing to submit is an error of the task,
  tried again 10 minutes later.
- **Old runs** are never deleted by rotari. The shortest interval is 10
  minutes, as for probes.
- **Kept in** `schedules.toml` of a state directory, under the rules of
  `probe-hosts.toml`: a regular file the user owns that no one else can write,
  saved by revision. As with probes, the lock lies beside the runs, so two
  servers that see one state directory submit a round once.
- **Its project** holds nothing else. A round is refused, never merged, when
  the queue has jobs of the user's.

### Who may add one

Launching runs only commands registered in a file on the host, but this form
takes any command. A server started with `--allow-terminal=false` must not gain
a way to run arbitrary commands from the browser. So:

| | Needs |
| --- | --- |
| running what is in the file | `--allow-exec`, as the other kinds |
| adding or editing on the page | `--allow-terminal` too, which already gives a shell |

Without the terminal the page lists the tasks, and turns one on or off, and
says that the file is edited by hand.

## Steps

1. **Share what a round that is a run needs.** Probes and commands both keep
   records in a project, decide again under a lock, skip while the previous run
   is active, and leave a round due when this host lacks the scheduler's
   commands. That part of
   [`probehosts/scheduler.go`](../../internal/probehosts/scheduler.go) moves out
   of the package. Continuation starts no run and stays as it is. No change in
   behavior; the probe tests pass unmodified.
2. **A time of day** in `internal/periodic`, next to the interval.
3. **The kind:** its file, a template from `rotari config`, submission, and
   the API.
4. **The section on the Scheduled page**, with what it is for, as the other
   two have.
5. **Contract and guides:** a WEB contract; `docs/WEB.md`, `docs/RUNNING.md`,
   `docs/SECURITY.md`; and `docs/FAQ.md` and `docs/TOOL_COMPARISON.md`, which
   say that rotari does not start users' jobs on a schedule.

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
- One settings file or one form for every kind.

## Later, if wanted

- A job-definition file instead of one command.
- A CLI command, MCP tool, and Python method to list and edit tasks.
- Comparing a round with the previous one, and notifying only on a change.

## Open

- A real command to try it with. None has been named yet, and the choices
  above, one command and a daily time first of all, should be checked against
  it before step 1.

## Validation

- Unit tests with a fixed clock: due, early, missed several times, and a time
  of day across both daylight-saving changes.
- Conformance through the binary: a round that is due, early, skipped, and not
  submittable; two servers submit one round; another user's file is refused; a
  queue with other jobs is left untouched; a page without the terminal cannot
  add or edit a command.
- The probe tests, unmodified after step 1.
- A page test of the form and list, and a look in a real browser.
