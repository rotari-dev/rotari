# rotari guide waiting: several runs, early failures, and lost waits

Read this when you wait on several runs or projects, want to act on a long
run's first failure, or a tool-call timeout cut a wait short.

## One run

Start runs with `rotari run --async --json`, retain the returned `run_id`
(check `schema_version` is `1`), then block on `rotari wait RUN_ID --json`.
Name the run or project (the name `init` printed or `rotari show` reports):
like a shell's `wait`, `rotari wait` without one follows only runs started
from the same shell, and each tool call usually runs in a new shell.
Without `--json`, `wait` exits with the run's exit code.

`run --async` acknowledges rotari accepting the run, not Slurm accepting a
job.

## A wait cut short

If a tool-call timeout kills a synchronous `rotari run` or `wait`, the run
detaches and continues by default (`--disconnect-action cancel` or
`ROTARI_DISCONNECT_ACTION=cancel` cancels instead). Find the run with
`rotari status --json` if you lost its ID, and run
`rotari wait RUN_ID --json` again to reattach.

## The first failure

`wait --until-failure` also returns as soon as a job fails with no retry
left, so a long run's first failure can be read and fixed while the rest
keep running.

## Several runs

To wait on runs of several projects, even in other repositories, name them
all in one `rotari wait A B C` instead of backgrounding one `wait` each or
watching result files; it returns when all have ended. With
`rotari wait --any A B C`, it returns as soon as one ends, reports that run,
and prints a `rotari wait --any` command for the runs still running, so you
can start the next run, then wait on the rest. Name only projects you are
still waiting on: a project with no active run returns its last result at
once.

A project wait snapshots all currently active runs, excluding later starts.
Use `wait --run-id RUN_ID` to wait for only your run.

## Several runs of one project

Ordinary `add` then `run --async --json` can start another run beside a long
one. Each run's jobs stay fixed; additions go to the shared next queue, not
the active run. Agents share that queue, and limits are per run. For
controls, use `-r/--run-id` or positional run IDs, such as
`cancel -r RUN_ID` or `resubmit -r RUN_ID -j JOB_ID --cancel`; an explicit
project does not disambiguate a job ID repeated in several runs, and `--yes`
does not select more runs.

## Acting when a run ends without waiting

If the user wants something to start as soon as a run ends, without an agent
waiting, read `rotari guide notifications`.
