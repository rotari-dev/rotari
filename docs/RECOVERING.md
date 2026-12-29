# Recovering failed runs

<iframe src="https://www.youtube-nocookie.com/embed/l0IVMpNbphs" title="See why runs failed, and rerun only what failed" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

When a run ends with failed or unfinished jobs, start a new run that executes
only those jobs again. Successful jobs are not executed again; their results
and output carry forward to the new run. If you add jobs with a script and
want to run that script again instead, see
[Rerunning a job-generating script](#rerunning-a-job-generating-script).

Automatic retries within a run are a separate feature: `run --retry N` and
`add --retry N` make additional attempts before that run finishes; see
[Automatic retries](RUNNING.md#automatic-retries). To run a job again while
its run is still going, such as one stuck on a bad node, see
[Resubmit jobs of the active run](#resubmit-jobs-of-the-active-run).

## Continue an interrupted run

When the coordinator stopped but the run still has recoverable work, keep
the same run ID, attempts, and history with `rotari continue` instead of
starting a replacement run:

```sh
rotari continue -p sweep --run-id RUN_ID --dry-run
rotari continue -p sweep --run-id RUN_ID
```

For a registered run, the ID alone locates the project and state directory:
`rotari continue RUN_ID --dry-run` also works. After a reboot, local jobs that
were running do not start again, with `continue` or with a plain `retry`: rerun
them [by their job IDs](#jobs-that-a-reboot-stopped). The read-only preview shows
results kept, completed attempts to import,
active jobs to monitor without resubmitting, and never-submitted jobs to
dispatch. A live coordinator always prevents takeover. If its state is
unknown, continue only after independently confirming it stopped, then add
`--assume-stopped`. A changed coordinator environment requires reviewing the
named variable differences and passing `--accept-environment-change`.

To continue from any shell, such as a new login without your conda environment
activated, start runs with `--save-env`:

```sh
rotari run -p sweep --save-env
```

`continue` then restores the environment the run started in. To always do so,
put `save-env = true` at the top of a config, which both `run` and `retry`
read. It is off by default because the values, which may include secrets such as API keys, are
written to a file in the run's directory. Only you can read that file, the Web
UI does not show it, and it is removed when the run finishes or is unlocked. It
must be on before the run starts. Variables of the login session, such as
`SSH_CONNECTION`, are not restored; `HOME`, `XDG_STATE_HOME`, and
`ROTARI_MASTERDIR` must still match.

### Continue every interrupted run

```sh
rotari continue --all --dry-run
rotari continue --all
```

`--all` looks at every state directory you have used on this host, continues
in the background each interrupted run that needs neither `--assume-stopped`
nor `--accept-environment-change`, and says why it leaves the others. A run it
finds already continued three times within the last hour is left, since
something keeps ending its supervisor; you can still continue it by its ID.

### Continue runs of a cluster automatically

Some clusters end long-lived processes on their login nodes, the supervisor of
your run among them. The jobs keep running, but the next ones are not
submitted until someone runs `rotari continue`. `rotari web` on your own
machine can do that for you:

1. On the cluster, start runs with `--save-env`, or put `save-env = true` in a
   config there. Without it, a run whose environment differs from what ssh
   gives is left alone.
2. On your machine, check that `ssh HOST` logs in without asking anything.
3. In `rotari web` on your machine, open **Scheduled**, choose **Add
   cluster**, and give the host. If ssh does not find `rotari` there, give its
   path, such as `~/.local/bin/rotari`.

Every 5 minutes the server logs in, runs `rotari continue --all`, and logs
out. The cluster needs neither `rotari web` nor cron. The page shows when it
last looked, which runs it continued, and which it left and why. An
unreachable cluster is shown as an error and tried again 10 minutes later.

- It works only while `rotari web` runs and your machine is awake;
  `rotari web --detach` keeps it running.
- A supervisor can be judged only on its own host. If one name leads to
  several login nodes, give a node's own name, and add each node you use.
- Runs you cancelled are not continued. A supervisor you ended yourself is,
  since it looks the same as one the site ended.
- Do not use it where the site forbids long-lived processes.

The clusters are kept in `clusters.toml` in the global config directory
(`~/.config/rotari`), which you can also write by hand:

```toml
[[cluster]]
name = "gpu-cluster"
host = "login1"                   # what you type after ssh
rotari = "~/.local/bin/rotari"    # default "rotari"
interval = "5m"
```

### Jobs that a reboot stopped

`continue` does not run a started job again. If a reboot of the host also
stopped its local jobs, `continue` runs the jobs that had not started, and
records each stopped one as `unknown`, because nothing recorded how it ended.
Jobs that depend on it are blocked.

`retry` leaves `unknown` jobs out, so that work that may have finished is not
done twice. Check the job's log and outputs, then rerun it by its ID; the jobs
that depend on it run too:

```sh
rotari show -p sweep                 # find jobs with status unknown
rotari retry -p sweep -j JOB_ID
```

### What continuing refuses

Continuation refuses work whose status is unknown or whose executor cannot
be safely reattached, including active SSH jobs. In that case, use
`rotari unlock` and then `rotari retry --run-id RUN_ID` only after checking
the remaining jobs. The Web UI's **Recover…** dialog offers continuation
when its preview allows it and otherwise shows the explicit release flow;
the Python client provides `continue_run(...)`. With the default MCP
listener, preview with `rotari mcp --call continue --arguments '{"run_id":"RUN_ID","dry_run":true}'`.
See [MCP tools](MCP.md#cli-tools) for applying the takeover on the listener's host.

## Rerun failed jobs

```sh
rotari show -p sweep --failed-logs   # see why jobs failed
rotari retry -p sweep                # rerun failed and unfinished jobs
```

`retry` starts a new run in which failed and unfinished jobs execute again and
successful jobs carry forward their result. Carried-forward jobs are not
executed, but they appear on the new run with a link to their original
output, so the whole run can be inspected in one place.

`retry` starts from the latest run when the queue is empty. When the queue
holds jobs, such as ones edited with `change`, it uses those instead and
does not silently add the latest run's failures. The preview and run report
the latest run's failed or unfinished jobs that are not represented in the
queue, with a `copy --failed --unfinished --append` command to include them.
When `change -r RUN` or `remove -r RUN` restores a finished or ended run,
its queue records the results resolved in that run rather than the older
origins the run itself inherited. Active or interrupted runs may still
change, so their partial results are not rebased. Check the `carried_jobs`
list in `rotari retry --dry-run --json` to see each carried job's status and
producing attempt before starting.

Use `change --set-env KEY=VALUE` to add or replace one variable without
changing the others. Repeat it for multiple variables. The existing
`change --env KEY=VALUE` still replaces the whole environment, so repeat
every variable to keep; `--set-env` cannot override a matrix dimension.

## Edit jobs before rerunning

`copy` puts a run's jobs back into the queue without running them, so that
`change` can edit them first:

```sh
rotari copy                                   # the latest run; copy -r RUN_ID for another
rotari change --job-name train --executor-option="-p gpu"
rotari change --job-name train ./train-v2.sh
rotari change --job-name train --status unfinished
rotari retry
```

An edited job keeps its previous result, even when its command, environment,
or working directory changes, so `retry` would not run an edited job that
succeeded before. Mark it with `change --status unfinished` to make it run
again.

`change` edits one job (`--job-id/-j`, `--job-name`) or many (`--stage`,
`--matrix`, `--all`); an array job is changed as a whole. `copy` keeps job IDs
(unless they collide with queued ones) and dependencies, can restore only some jobs with the same selectors as
`retry`, and asks before replacing a non-empty queue (`--append` adds,
`--overwrite` replaces). See the [CLI reference](CLI_REFERENCE.md) for every
option. In contrast, `retry --run-id RUN_ID` builds the new run directly from
that saved run's snapshot and leaves the next queue untouched; `--overwrite`
is not accepted by `run` or `retry`.

**Use `--run-id` on `change` to restore a batch, not on the subsequent
`retry` to run your edits.** `change -r RUN_ID` replaces the entire queue
before editing the selected jobs: the queue then holds all of that run's
jobs, successful ones included. It confirms `Only the queue was changed: it
now holds all of that run's jobs, successful ones included. The saved run is
unchanged.` An edit of an empty queue without `-r` fails and says what `-r`
would restore. If the batch is already queued, omit `-r`
on `change` too, so you keep your other edits.

For example, if a failed training job will only evaluate a model this time
and will no longer write a required summary, edit its queued definition:

```sh
rotari change -p sweep -j JOB_ID --clear-require-written
rotari retry -p sweep --dry-run
rotari retry -p sweep
```

This clears all required output patterns for that job in the new run,
not just for one attempt. If `ROTARI_RUN_ID` is set, unset it first:
it supplies `--run-id` when omitted.

To rerun a saved batch **without using the next queue**, use `run -r RUN_ID`
or `retry -r RUN_ID`. If the same project has queued jobs, the preview and
start say which run is used and how many jobs stay queued, even if their
IDs match. For example:

```text
Using saved run 20260927-101500-1a2b3c4d. The 3 queued jobs and their edits will stay in the queue and won't be used for this run.
```

With `--json`, look for `source_run_id` and `bypassed_queue_jobs` (array
tasks count separately). `run_id` still identifies the newly started run.

For a reviewable edit kept in a file, export the run as a
[workflow manifest](WORKFLOW_MANIFESTS.md), edit it, and import it.

### Change one executor option

`change --executor-option` replaces a job's whole list of executor options.
To change only one, such as the memory of jobs that ran out of it, give
`--set-executor-option` one `--NAME=VALUE` word:

```sh
rotari change -p sweep -r RUN_ID --stage train --set-executor-option=--mem=56G
rotari retry -p sweep
```

Each of a job's own options that gives `--mem` a value with `=` is replaced
where it stands, so `--mem=32G --gres=gpu:1` becomes
`--mem=56G --gres=gpu:1`, and a job whose options do not give `--mem` gets it
appended; the jobs' other options stay. Repeat the flag to set several
options. The edited jobs keep their previous results, so `retry` runs the
failed and unfinished ones again with the new option and carries the rest,
and the queue keeps the option for later runs. `-r RUN_ID` first restores
that run's jobs into the queue, as above; omit it when they are already
queued. `retry` has no option that overrides one job's own options for a
single run: edit the jobs with `change`, as here.

`--set-executor-option` matches only the long `--NAME=VALUE` form, as
`sbatch` takes it; for another form, such as `-p gpu` or PBS's
`-l mem=8gb`, replace the whole list with `--executor-option`. It changes
nothing and fails for:

- a job without executor options of its own. It takes the run's, from `run`
  or `retry --executor-option` or `[run] executor-option`, so pass the
  option to `retry --executor-option` instead, or give the job its whole list
  with `change --executor-option`;
- a job whose options give the name without `=`, such as `--mem 32G`, since
  the next word could be its value or another option.

It cannot be combined with `--executor-option`, `--clear-executor-options`,
or `--profile`.

## Resubmit jobs of the active run

`retry` waits until the run has finished. To run some of its jobs again
right away, in the same run, resubmit them:

```sh
rotari resubmit -p sweep JOB_ID                 # a failed or cancelled job
rotari resubmit -p sweep --cancel JOB_ID        # stop a running job, then run it again
rotari resubmit -p sweep --cancel --executor-option=--exclude=gpu12 JOB_ID
rotari resubmit -p sweep --executor-option=--partition=long JOB_ID   # a job not submitted yet
```

To check a node exclusion before stopping anything, ask the active run:

```sh
rotari resubmit -r RUN_ID --dry-run --cancel --executor-option=--exclude=ks600 JOB_ID
```

The preview lists each action or skip reason. For jobs that would take
the request it shows the command, executor and options in submission order:
the job's own options (or its defaults), earlier resubmit additions, then
the new ones. Even with `--cancel` it stops nothing and saves no options.
Filtered previews need no `--yes`. Remove `--dry-run` to apply the request;
the run checks again because jobs may have progressed in the meantime.

Each resubmitted job gets a new attempt in the same run:

- A failed or cancelled job runs again, and the jobs it blocked wait for
  its new result instead of staying blocked. The run's result follows the
  new attempt.
- A running job, or one that has not started yet, is skipped unless you
  pass `--cancel`, or `--executor-option` for a job not submitted yet (see
  [below](#change-the-options-of-jobs-not-submitted-yet)). With `--cancel`,
  the job is stopped and runs again. Its stopped
  attempt reads as `resubmitted`, not `cancelled`. A job that succeeds
  before the stop reaches it keeps its success.
- A resubmitted attempt does not count against `--retry`.
- `--executor-option` adds options to the job's later attempts in this run.
  `show JOB` lists them as `Resubmit options:`. Neither the saved job
  definitions nor the next queue change. Jobs on the local executor take
  no executor options and are skipped when options are given.

`resubmit` selects jobs like `cancel` does: job, attempt, or array IDs,
`--job-name`, `--stage`, `--matrix`, and `--filter-*` options. Skipped jobs
are listed with the reason, such as a job that succeeded, or one blocked by
a failed dependency, where you resubmit the failed dependency instead.
When nothing was resubmitted or updated, it exits 1.

`resubmit` acts only on the selected active run. With concurrent runs, use
`rotari resubmit RUN_ID JOB_ID --cancel` to disambiguate a repeated job.
Once that run has ended,
it fails and prints the `rotari retry` command to use instead. Each non-preview
request, and what it did to each job, is recorded in the run's
`resubmits.jsonl`. In the Web UI, select jobs on the run page and choose
**Resubmit selected**, or use a job row's **Resubmit** button (see
[Web UI](WEB.md#what-you-can-do)).

### Keep a resubmit exclusion on retry

By default, a retry from a saved run **does not reuse** options added by
`resubmit`. It warns about the affected jobs. To keep additions such as
`--exclude=ks600` once the run has finished:

```sh
rotari retry -r RUN_ID --use-resubmit-options --dry-run
rotari retry -r RUN_ID --use-resubmit-options
```

Check `resubmit_executor_options` on each job in the preview. Only jobs
that execute get their own saved additions, including individual array
tasks. They follow the new run's normal options; this does not restore
other run-level settings. The new run saves the additions separately too.

`-r RUN_ID` bypasses the next queue, including any edits in it. Without
`-r`, the flag works for `retry` only when the queue is empty. It also works
with `run -r RUN_ID`. It fails for a different destination project, a smoke
run or a selection with no saved additions to apply.

To edit the next queue instead, review the `rotari change` commands printed
by `resubmit`. They include the job's own options and the additions from
that request, not inherited defaults or earlier requests. They replace the
job's option list and apply to **all** tasks of an array. When the queue is
empty the first command restores the saved batch. Retry the edited queue
**without** `-r`.

### Change the options of jobs not submitted yet

With `--executor-option`, a job whose next attempt has not been submitted
to its executor yet is `updated` instead: it keeps its place, is not
stopped, and gets no extra attempt, and its next submission carries the
new options. This covers jobs waiting for their dependencies, for a free
slot (such as `--batch-concurrency`), or out a retry delay, with or
without `--cancel`. For example, to move the run's remaining jobs to
another Slurm partition:

```sh
rotari resubmit -p sweep --executor-option=--partition=long --stage train
```

```text
Resubmit requested
  Project: sweep
  Run: 20260927-101500-1a2b3c4d
  train-3: updated: not submitted yet; its next attempt takes the new options
  train-4: updated: not submitted yet; its next attempt takes the new options
  train-2: skipped: it has been submitted to its executor; add --cancel to stop it and run it again with the new options; while it is pending in Slurm, scontrol update JobId=4711 can change it in place
```

The options are appended to the job's own. For a repeated option such as
Slurm's `--partition` or `--exclude`, `sbatch` uses the last value, so the
new one wins; an option of the job that you do not repeat stays. Later
attempts of the job in this run, such as its retries, take them too.
Jobs already submitted are skipped unless you pass `--cancel`, which stops
them and runs them again; a job pending in Slurm can instead be changed in
place with `scontrol update`. The command exits 1 only when no selected job
was resubmitted or updated. Without `--executor-option`, `--cancel` reports
a job not submitted yet as `waiting` for its next attempt.

`change` edits the queue for the next run, never the active one. When it
changes the executor options of jobs that an active run has not finished,
it says so on stderr and prints the `rotari resubmit` command that gives
the run's jobs the new options:

```text
$ rotari change -p sweep --run-id 20260927-101500-1a2b3c4d --stage train --executor-option=--partition=long
warning: active run 20260927-101500-1a2b3c4d keeps the executor options its jobs started with; change edits the queue for the next run. To give the new options to the run's jobs that have not been submitted yet, including those waiting out a retry delay, run:
  rotari resubmit -b /home/me/.rotari -p sweep --run-id 20260927-101500-1a2b3c4d --executor-option=--partition=long train-2 train-3 train-4
...
```

It names every unfinished job rather than filtering by state, so jobs
waiting out a retry delay are included and jobs already submitted are
listed but skipped. For `--set-executor-option`, the command gives only the
options set, which `sbatch` takes over the job's own value because they come
last. A change of executor, or of options to none, cannot be
applied to the active run; `change` says so instead.

## Rerun failed jobs while the project is running

A project can run several batches concurrently. To retry a settled earlier
run beside active runs, keep the same project:

```sh
rotari retry -p sweep --run-id SETTLED_RUN_ID --async
```

This leaves the shared next queue untouched. Without an explicit source,
`retry` keeps queue priority and falls back to the newest-started settled run
only when the queue is empty. Active sources are rejected; an interrupted
source must be recovered first, even though unrelated starts are allowed.
When the project has no settled run yet, `retry` and `copy` name the newest
run instead: still running, with the `rotari wait` command, or interrupted,
with the `continue` and `unlock` commands that recover it. For
a failed job of an interrupted run whose other jobs still run, see
[Interrupted coordinators](INSPECT.md#interrupted-coordinators).

Before starting another retry, check `rotari retry -r RUN_ID --dry-run`.
If another active run in this project is already rerunning the same job
from that saved run, the preview and start warn, for example:

```text
warning: run B is already rerunning job 123 from run A (rotari show -r B)
```

Inspect run B first. If it is doing the work you wanted, follow it with
`rotari wait -r B` instead of starting another run. The warning does **not**
block a second start. It also applies to `run` and to queued copies that
retain their source. It compares source run and job IDs, not commands or
output paths. It includes jobs waiting to start or retry, but skips carried
results and jobs that already have a final result, even if other jobs in B
are still running. Array tasks are checked individually.

An [interrupted](INSPECT.md#interrupted-coordinators) run that has not been
unlocked is checked too, because its jobs may still be running without a
coordinator:

```text
warning: interrupted run B may still be rerunning job 123 from run A (rotari continue -r B --dry-run)
```

Preview `rotari continue -r B --dry-run` first: continuing B takes the job
over instead of submitting it again. Jobs of B that were never dispatched
are not named.

Use another project only when you want a separate queue and history:

```sh
rotari retry -p sweep --to-project sweep-fix
```

`--to-project` creates the project if needed and starts the run there from
the latest finished run of `sweep`, or from `-r RUN_ID`. The options that
choose which jobs rerun select from that run as usual, and only the selected
jobs go to the new project: all of them execute, nothing carries forward,
and a job that depends on them runs only if it is selected too. Neither
project's queue changes. The new project's history starts with this run;
the source run stays in `sweep`.

To edit the jobs first, copy them into the other project's queue instead,
then run it:

```sh
rotari copy -p sweep --failed --unfinished --to-project sweep-fix
rotari change -p sweep-fix --job-name train ./train-v2.sh
rotari run -p sweep-fix
```

The copies keep their commands, settings, and job IDs, but not their link to
the source run. They are marked unfinished, so `run` and `retry` in the new
project execute every copied job. As with any copy, a dependency on a
prerequisite that succeeded and was left out is removed.

## Choosing which jobs rerun

By default `retry` reruns failed and unfinished jobs. These options choose
something else. Jobs that depend on a rerun job run again too; every other job
carries forward its result, or stays unfinished if it has none.

| Option | Reruns |
| --- | --- |
| (none) | Failed and unfinished jobs. |
| `--failed` | Only jobs that finished with a non-zero exit code. |
| `--unfinished` | Only jobs without a completed result. |
| `--success` | Only jobs that finished with exit code zero. |
| `-j JOB_ID`, `--job-name NAME` | That job, whatever its result. |
| `--stage STAGE`, `--matrix NAME` | Failed and unfinished jobs in that stage or matrix. |
| `--filter-not-stage`, `--filter-not-matrix` | Failed and unfinished jobs outside that stage or matrix. |

```sh
rotari retry -p sweep --stage train
rotari retry -p sweep --filter-not-stage report
rotari retry -p sweep -j JOB_ID
rotari retry -p sweep --dry-run      # list the jobs it would execute
```

The result options (`--failed`, `--unfinished`, `--success`) may be combined;
`--stage`, `--matrix`, and the other `--filter-*` options narrow them. A job
named with `-j` or `--job-name` cannot be combined with any of them. `--help`
lists every filter under "Filters", and
[contracts/06-selectors.md](../contracts/06-selectors.md#filters) gives the
full rules.

When the options select no job, `retry` and `run` start nothing and exit 1,
as does `--dry-run`. This is also what a plain `retry` does after every job
succeeded. `copy` fails the same way. The error counts the jobs by result and
lists their failures by the value `--filter-failure-cause` takes, so a
mistyped cause shows the right one:

```text
run 20260101-120000-abcd1234 has no jobs matching selection
its 40 jobs: 37 succeeded, 3 failed
failures by --filter-failure-cause:
  2 'Python exception'
  1 'timeout'
```

For a failed Slurm job, `show` and `lineage` can include the accounting
`OUT_OF_MEMORY` state and available peak/requested memory. Exit 137 alone is
not enough to conclude that memory ran out. After adjusting the job or its
memory request, preview just the out-of-memory jobs with:

```sh
rotari retry -p sweep --filter-failure-kind oom --dry-run
```

For an array job, only the matching tasks rerun; `--partial-array=false`
reruns every task of an array when any task matches. With
[`--depends-on-task`](RUNNING.md#task-to-task-dependencies), a rerun task
reruns only the tasks that depend on it, and a carried counterpart satisfies
its dependents. `copy` keeps a task dependency when it copies the same tasks
of both jobs; it drops one whose counterparts are all left out (they must
have succeeded, or finished for `--depends-on-task-finished`); a matrix
member left without its matrix waits for its copied counterparts by name;
and arrays whose copied tasks no longer match are refused.

`-r RUN_ID` starts from a saved run instead of the latest one. It uses that
run's snapshot directly and leaves the next queue untouched. The same applies
to a result selection on an empty queue.

`run` takes the same options. `retry` is `run --failed --unfinished` when no
other selection is given; `run` without one executes the whole queue.
`run --failed` on an empty queue builds its snapshot from the latest run, as
`retry` does, without writing that snapshot into the next queue.

To guard a rerun against concurrent edits, see
[Previewing and guarding changes](#previewing-and-guarding-changes).

## Finding a faulty node

When the same failure keeps coming back, check whether it comes from one
host. Each failure group in `show` counts its jobs by host:

```text
  6 jobs CUDA/GPU memory exhausted (exit 1): asr[3,7,11,12,15,18]
    hosts: gpu12 ×5, gpu07 ×1
```

`show JOB` lists every attempt with its own hosts, so a task that failed on
`gpu12` and then succeeded elsewhere still shows `gpu12`. To rerun the jobs
that failed there while keeping the scheduler away from that node, copy
them into the queue by host and set an executor option, such as Slurm's
`--exclude`:

```sh
rotari show -p asr --filter-host gpu12 --failed
rotari copy -p asr --failed --filter-host gpu12
rotari change -p asr --all --set-executor-option=--exclude=gpu12
rotari retry -p asr
```

`change` selects jobs by their definitions, not their results, so `copy`
does the selection. `--set-executor-option` replaces an `--exclude` the jobs
already have, so name every node to keep away from, such as
`--exclude=gpu07,gpu12`. For jobs without executor options of their own, pass
`--executor-option=--exclude=gpu12` to `retry` instead.

`rotari jobs --format '%n %s %h'` gives the host of each job across
projects. `rotari lineage RUN_ID` counts the run's failures by node and
points out a node where jobs failed within a minute while other nodes ran
them; see [Filtering jobs and inspecting failures](INSPECT.md#filtering-jobs-and-inspecting-failures).

A node that cannot see a shared file system fails every job placed on it,
often with errors that do not name the file system. `add --require-readable
PATH` makes each attempt check, on the node before its command starts, that
`PATH` can be read; the job's working directory is always checked. A failed
check is recorded with its host as the failure kind `unreadable_path`, for
example `required path not readable on node07: /shared/data`, and
`rotari lineage RUN` lists those hosts with the `--exclude` option to avoid
them. See
[Checking paths on the node before a job starts](RUNNING.md#checking-paths-on-the-node-before-a-job-starts).

When a job is stuck on a bad node while its run is still going, stop it and
send it elsewhere without waiting for the run to end:

```sh
rotari resubmit -p asr --cancel --executor-option=--exclude=gpu12 JOB_ID
```

See [Resubmit jobs of the active run](#resubmit-jobs-of-the-active-run).

## How results carry forward

Each job in the queue that came from an earlier run records an `Origin`: the
source run, job, and (when available) attempt. `copy` records it when it
copies a job; `--match-by` creates it for a job it matches. When the run
starts, the selection looks up each job's result through its `Origin`:
selected jobs execute, other finished jobs carry their result forward, and
jobs without a result stay unfinished.

```mermaid
flowchart LR
  subgraph SavedRun["Saved run RUN_ID"]
    SourceA["A · job-a"]
    SourceB["B · job-b"]
    SourceC["C · job-c"]
  end

  CopyCmd["rotari copy RUN_ID"]

  subgraph CurrentQueue["Copied queue"]
    CopiedA["A · job-a*"]
    OriginA["origin<br/>RUN_ID/job-a<br/>attempt-a"]
    StatusA["success"]
    CopiedB["B · job-b*"]
    OriginB["origin<br/>RUN_ID/job-b<br/>attempt-b"]
    StatusB["failed"]
    CopiedC["C · job-c*"]
    OriginC["origin<br/>RUN_ID/job-c"]
    StatusC["unfinished"]
    CopiedA --> OriginA --> StatusA
    CopiedB --> OriginB --> StatusB
    CopiedC --> OriginC --> StatusC
  end

  SourceA --> CopyCmd
  SourceB --> CopyCmd
  SourceC --> CopyCmd
  CopyCmd --> CopiedA
  CopyCmd --> CopiedB
  CopyCmd --> CopiedC

  subgraph NewRun["New run"]
    RunCmd["rotari run --failed --unfinished"]
    Filter["filter"]
    RunCmd --> Filter
    Filter -->|"selected"| Execute["execute"]
    Filter -->|"done, not selected"| Carry["carry result"]
    Filter -->|"no result"| Unfinished["unfinished"]
  end
  StatusA --> RunCmd
  StatusB --> RunCmd
  StatusC --> RunCmd

  classDef source fill:#fffbeb,stroke:#d97706,color:#78350f
  classDef queue fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
  classDef origin fill:#ccfbf1,stroke:#0f766e,color:#134e4a
  classDef filter fill:#fef3c7,stroke:#d97706,color:#78350f
  classDef execute fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
  classDef carried fill:#dcfce7,stroke:#16a34a,color:#14532d
  classDef unfinished fill:#fffbeb,stroke:#d97706,color:#78350f
  classDef command fill:#e0e7ff,stroke:#4f46e5,color:#1e1b4b
  classDef success fill:#dcfce7,stroke:#16a34a,color:#14532d
  classDef failed fill:#fee2e2,stroke:#dc2626,color:#7f1d1d
  class SourceA,SourceB,SourceC source
  class CopiedA,CopiedB,CopiedC queue
  class OriginA,OriginB,OriginC origin
  class StatusA success
  class StatusB failed
  class StatusC unfinished
  class CopyCmd,RunCmd command
  class Filter filter
  class Execute execute
  class Carry carried
  class Unfinished unfinished
```

## Rerunning a job-generating script

Most recoveries start from a run, as described above, and do not need this
section. It applies when you add jobs with a script, and want to run that
script again instead of using `copy`.

### When this helps

Suppose a script adds a batch of training jobs, and some of them fail. You
fix the cause and run the same script again, perhaps after adding another
seed. Each `add` creates a new job, with a new job ID, so the queue now holds
the whole batch again. Executing all of it would repeat the jobs that already
succeeded.

`retry` avoids that. It recognizes a newly added job as the same job as one
in the project's previous run when the two have the same command and inputs,
and treats it the way it treats a copied job: an earlier success carries
forward, an earlier failure executes again, and a job with no earlier match
executes as new work. The value compared is the job's **fingerprint**; rotari
calculates it for you, and you do not have to store or pass it.

### How to use it

Add the jobs again and call `retry`. No other option is needed. For example,
seed 1 succeeds and seed 2 fails in the first run:

```sh
# First batch
rotari add -p sweep python train.py --seed 1
rotari add -p sweep python train.py --seed 2
rotari run -p sweep

# Run the generating script again, now with a third seed
rotari add -p sweep python train.py --seed 1
rotari add -p sweep python train.py --seed 2
rotari add -p sweep python train.py --seed 3
rotari retry -p sweep --dry-run      # preview: seed 2 and seed 3 execute
rotari retry -p sweep
```

The new seed 1 job matches the earlier success; it does not execute, and the
new run links to its original result and output. Seed 2 matches the earlier
failure and executes again. Seed 3 has no match and executes as new work.
This also works with a matrix-generated sweep.

Keep in mind:

* **Use `retry`, not `run`.** Matching only connects new jobs to earlier
  results; `retry` is what skips the successes. An unfiltered `run` executes
  every queued job, including the ones that match an earlier success. The
  [result options](#choosing-which-jobs-rerun) such as `--failed` work as
  usual.
* **Only the latest run is compared.** Rotari does not search older runs or
  other projects. A job left out of the new batch is not added back.
* **The same fingerprint does not mean up-to-date.** Editing `train.py` does
  not change the fingerprint of `python train.py --seed 1`; see
  [Fingerprints are not file freshness checks](#fingerprints-are-not-file-freshness-checks).
* **Copied jobs keep their own link.** A job restored with `copy`, or matched
  by job ID, keeps its link to its earlier result, even after `change` edits
  its command; fingerprints are only compared for the remaining jobs.

To keep an interrupted run and its attempt history, use
`rotari continue --run-id RUN_ID` when it has supported saved recovery state.
To start a new run from a saved job set instead of rebuilding the queue, use
`retry --run-id RUN_ID` or `copy --run-id RUN_ID`.

### What makes two fingerprints equal?

Fingerprints compare expanded execution units: one plain job, one matrix
combination, or one array task. They use only these recorded inputs:

| Included input | Comparison |
| --- | --- |
| Command and arguments | The exact argument list, including argument order. |
| Job `--env NAME=VALUE` | The final explicitly stored values, sorted by variable name; repeated names use the last value. |
| Job `--working-directory` | The explicitly stored path, with `.` and `..` cleaned lexically; it is not resolved against the caller's directory or through symlinks. |
| Matrix parameters | The expanded combination's names and values, not the whole range. |
| Array task number | The individual task number, not the whole range. |

Job IDs and names, executors and their options, timeouts, retry settings,
dependencies, stages, artifacts, and log destinations are **not** fingerprint
inputs. For example, changing only Slurm resource options still allows a
match; changing `--seed 2` to `--seed 3` does not.

Widening an array from `1-2` to `1-3` can match tasks 1 and 2 while task 3 is
new work. Adding matrix values works the same way: existing combinations can
match, and new combinations are unfinished. Result selection then determines
which matched tasks rerun; `--partial-array=false` instead reruns the whole
array if any task is selected.

### Matching modes and repeated commands

`--match-by` chooses how `run` and `retry` connect queued jobs to the previous
run. The default works for both copied and re-added jobs, so it rarely needs
to be changed.

| `--match-by` | How jobs are associated |
| --- | --- |
| `id-and-fingerprint` (default) | Preserve existing origins, match job IDs first, then match the remaining jobs by fingerprint. |
| `fingerprint` | Preserve existing origins, then compare fingerprints without using job IDs. |
| `job-id` | Preserve existing origins and match job IDs only; newly generated IDs do not match just because the command is the same. |

An ID or an existing origin identifies the earlier logical job even when its
command has changed. In particular, `--match-by fingerprint` does **not**
discard the origin of a copied job. To rerun an edited success, mark it
`change --status unfinished` or select that job explicitly.

If several remaining jobs have the same fingerprint, rotari pairs them in
queue occurrence order, but only when their counts agree on both sides. Two
identical commands can match two earlier identical commands; three cannot
match two. In the latter case, all three are new work rather than guessing
which result belongs to which job. Origins and ID matches are removed before
these remaining counts are compared. Fingerprints are recalculated for each
comparison, not stored.

### Fingerprints are not file freshness checks

**The same fingerprint does not prove the computation would produce the same
result now.** Rotari does not hash scripts, input files, output files, or
artifacts. Editing the contents of `train.py` leaves the fingerprint of
`python train.py --seed 1` unchanged. Likewise, changing the caller's directory,
inherited environment, or source repository revision does not change it. The
run's recorded source revision is evidence for inspection, not a matching key.

Use fingerprint-based retry when you intend to reuse those earlier results.
If changed code, data, or an inherited environment requires fresh results,
use an unfiltered `run` to execute the entire rebuilt queue, or explicitly
select the jobs that must run again. A recorded input such as an explicit
`--env DATA_VERSION=v2` can distinguish versions when your workflow defines
and maintains that value; rotari does not discover such changes for you.

## Previewing and guarding changes

The commands that change a project's queue or run history (`add`, `change`,
`copy`, `delete`, `import`, `remove`, and `reset`) take `--dry-run` and
`--if-revision REVISION`. `--dry-run` checks the change and prints what it
would do, prefixed with `dry run:`, and the project's revision, without
writing anything. `--if-revision` applies the change only if the project is
still at that revision, and prints the revision it produced; if anything has
written the project in between, such as another edit or a run, it fails with
`project changed since the planned revision` and changes nothing. `rotari
check` also prints the revision. Neither option is read from the environment
or a config file.

```sh
rotari remove -p sweep --dry-run JOB_ID         # prints revision=REVISION
rotari remove -p sweep --if-revision REVISION JOB_ID
```

`run` and `retry` take the same options. `--dry-run` lists the jobs the run
would execute and how many results it would carry, planned the way the run
itself is, without copying a run into the queue or starting anything.
`--if-revision` starts the run only if the queue is still at that revision
and the run would execute the same jobs: a run preview's revision is the
queue's revision, which starts with `q`, followed by a hash of its plan,
such as `revision=q7c28f3b699fcae20.59b54b04`. Give the start the same
selection options as the preview. A start that would execute other jobs, for
example because it left out a `--filter-*` option the preview had, is
refused and changes nothing; preview again with the options you mean.

A run's revision covers what the run would take, not the project's other
runs: another run of the project starting or ending leaves it valid, so a
run previewed beside an active run still starts after that run ends, and so
does the real run of `run --smoke --then-run`. An edit of the queue (`add`,
`change`, `remove`, ...) invalidates it. When the plan depends on an earlier
run, that run counts too: a `retry`, a run narrowed by a stage, matrix,
result or `--filter-*` option, a run that carries results, and a run of a
saved run. So a `retry` previewed before another run settles is refused once
that run becomes the latest; preview it again.

The two kinds of revision are not interchangeable. `rotari check` prints
both: `revision`, the project revision that edits take, and
`queue_revision`, the queue revision without a plan hash, which guards only
the queue for `run` and `retry`. Each starts one run: once a start used it,
`check` prints another. An edit's revision covers the run history
as well, so any run's start or end invalidates it. Given the other kind, a
command refuses it and names the kind it takes.

For an asynchronous start with `--if-revision`, repeating the same request
returns the run already accepted, including after it finishes. Reusing the
revision with different inputs is refused. A fresh preview is a distinct
request and can start overlapping work; this guard handles replay, not work
reservation. When a start from a saved run left the queue unchanged, a fresh
preview of the same plan prints a new revision for that reason, and a
synchronous start with the accepted revision is refused.

A `run` or `retry` preview also warns about code the run's source record
(see [Which code a run executed](INSPECT.md#which-code-a-run-executed))
would not hold. For each shell script or Python file an executed job runs
(a shell's script operand, or a `.sh` or `.py` file named in its command,
environment, or a script it runs) that is untracked, ignored, or has
uncommitted changes in git, or that the jj snapshot leaves out, the text
preview prints a line on stderr:

```text
WARNING: job train runs scripts/train.py, which is untracked in the git repository /home/me/project, so the commit the run records will not hold it; commit it to record the code the run executes
```

The warning names the file relative to its repository, including when you
entered the repository through a symlink. `--json` keeps the absolute path
as the job used it. It lists the same files in `uncommitted_files`, each
with its `path`, repository `root` and `vcs`, `state` (`untracked`, `ignored`, `modified`,
or `unknown` when the repository could not be checked, with its `error`),
and the `job_ids` that run it. The warning changes neither the plan, its
revision, nor the exit status, and a run without `--dry-run` does not check.
The check does not follow Python imports or `-m` modules, programs without
those extensions, or paths a job builds at run time, and it cannot tell
whether a committed file is the one you meant to run.

`--async` cannot be combined with `--dry-run`: a preview does not start a run
to detach from. Rotari reports the incompatible options rather than silently
ignoring `--async`.

When a preview is given `--run-name`, its summary includes `run_name=NAME`.
The preview does not reserve or persist that name.

The same selector rules apply to a `run --dry-run` preview as to execution:
result filters combine with a stage or matrix, while direct job selectors
cannot be combined with result filters or `--filter-*` conditions. A run
preview lists every task of the whole array when `--partial-array=false` is
supplied.

```sh
rotari retry -p sweep --dry-run                 # lists the jobs it would execute
rotari retry -p sweep --if-revision REVISION --async
```

A project revision identifies the project's queue and metadata files; any
write to either changes it. A queue revision identifies the queue file
alone.
