# Plan: Continue interrupted runs of a cluster from the local `rotari web`

Created: 2026-12-29 (before implementation)
Status: done. Implemented 2026-12-29, except the check by hand on a real cluster.
See the [work log](work-log.md) and "Settled while building". Depends on
[periodic tasks](../2026-12-29-periodic-tasks/plan.md), step 1.
Remaining: the check by hand on a real cluster.

## Purpose

A login node may end long-lived processes, the run's supervisor among them.
`rotari continue` recovers the run, but someone must notice and know the
command. The user's local `rotari web` should do it for them, with no `rotari
web` and no cron on the cluster.

```text
local: rotari web --every few minutes, ssh--> cluster: rotari continue, exits
                                                        `-> new supervisor
```

`continue` runs on the cluster because only the supervisor's own host can tell
whether it is alive, and the new supervisor starts there.

## What is built

1. **A pass on the cluster.** A form of `rotari continue` (name open) that
   looks at every interrupted run in the master directory's coordinator list,
   continues those `AssessContinuation` allows, and exits. It prints one JSON
   result per run: continued, or refused with the existing refusal code. It
   never passes `--assume-stopped`.
2. **Targets on the local side.** Each has a name, an ssh destination, the
   remote `rotari` path, an interval (default 5 minutes), and on/off, in a user
   file read under the `launchers.toml` ownership rule.
3. **The periodic task**, with `--allow-exec`: run the pass over ssh with
   `BatchMode=yes` and a time limit, and record the result. An ssh failure is
   "could not check", never "no interrupted runs".
4. **Web UI**, on the shared page of the periodic tasks plan: targets, on/off, last check, runs continued, and runs refused
   with the reason and the command that resolves it.

Two passes at once cannot both take a run: the existing recovery revision and
ownership generation are checked under the project state lock.

## The environment

Runs started from the CLI default to environment `ALL`. The run keeps only
keyed digests of the values
([`recovery_state.go`](../../internal/projectrun/recovery_state.go)), and
`continue` uses the environment of the shell it is typed in, refusing when it
differs. A person can prepare that shell; an ssh command cannot, and usually
has another `PATH` and no active conda environment.

So `run` and `retry` get an option that saves the environment, `--save-env`.
Decided 2026-12-29: off by default, also settable once in a config.

- The values are written to a file in the run directory that only the user can
  read, and removed when the run is finalized. They may include secrets, which
  is why it is off by default.
- `continue` restores them, by hand as well as automatically, so it no longer
  depends on the shell it is typed in.
- It says nothing about continuing automatically. Whether that happens is the
  target's on/off in the local `rotari web`, and it takes every run `continue`
  allows: one with a saved environment, or one whose environment matches.
  Others are listed with the reason and left alone.

- Because it must be on before the run starts, `continue` names it when it
  refuses a changed environment, and so does the page that adds a target.

Not chosen: on by default, since secrets would reach disk, and its backups,
without the user knowing; leaving out names that look secret, since runs that
need such a variable could then not be continued; and accepting a changed environment automatically, since later jobs
could silently use another Python or library.

Settled while building: the login session's variables that the comparison
leaves out are not restored either. `ROTARI_MASTERDIR`, `XDG_STATE_HOME`, and
`HOME` are still compared, not restored, since the process that takes over has
already registered under its own; the pass must run with the run's master
directory. The assessment runs the scheduler's commands in the saved
environment, since an ssh command may not have `squeue` on its `PATH`.

## Settled while building

- The pass is `rotari continue --all`. It looks at the registered state
  directories, not the coordinator list: that list drops a run once its
  interruption has been reported.
- The targets are `[[cluster]]`s of `clusters.toml` in the global config
  directory. They also take `masterdir`, for runs that use another master
  directory than the ssh session's.
- A run the user was cancelling when its supervisor stopped is left alone too.
- A run whose supervisor is on another host does not look interrupted from
  here. The pass reports it, naming that host, once its heartbeat is stale.
- A cluster that could not be checked is tried again after 10 minutes, as
  other periodic tasks are, not after its own interval.

## Other rules

- **Repeated stops:** after 3 continuations of one run within an hour, stop
  trying and say so. This also covers a site that ends the new supervisor when
  ssh logs out.
- **Runs the user stopped:** `cancel` finalizes a run, so it is never picked
  up. A supervisor ended by SIGTERM is continued: a site's kill looks the same
  as the user's.
- **Several login nodes behind one name:** a run whose supervisor was on
  another host is refused, naming that host. The user adds that host as a
  target.
- **Contract:** DUR-4 says supervisors are not automatically restarted. It
  gains this one exception, for targets the user turned on.
- **Site rules:** the guide says not to use this where long-lived processes
  are forbidden.

## Limits

- The local machine must be awake and able to ssh without a prompt.
- Active jobs of the SSH executor are refused, as `continue` refuses them now.

## Non-goals

- Viewing the cluster's Web UI from the local one (`rotari web --remote`).
- Running the supervisor locally.
- Failover to another login node.

## Validation

- Unit: the limit on repeated stops; environment saved, restored, and removed.
- Conformance over the loopback sshd that the SSH executor tests use: a killed
  supervisor is continued and the run finishes without resubmitting active
  jobs; a live one is left alone; a run whose environment differs and was not saved
  is left alone; an unreachable host is reported as such; two passes continue a run once.
- By hand: a real Slurm cluster, including one whose login shell differs from
  its ssh shell.
