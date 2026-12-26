# rotari guide failures: failed runs, unknown outcomes, and reruns

Read this when a run failed, the CLI exited `3` or `4`, a job's state is
`unknown`, or a job seems stuck waiting in the scheduler.

## CLI exit codes

For JSON `run` and `wait`, distinguish the CLI exit code from each job's
`attempts[].exit_code`: CLI `0` means accepted asynchronously or completed
successfully, `1` means confirmed failure or cancellation, `2` means fix
the invocation, `3` means a retryable submission failure, and `4` means
the outcome is unknown. A job's own exit code `3` is not CLI code `3`.

Retry only after a submission failure is confirmed and its cause is fixed.
For CLI code `4` or state `unknown`, do not automatically resubmit. A null
`slurm_job_id` alone does not prove Slurm did not accept the job; async
acceptance can precede scheduler allocation. Inspect `evidence`; if a
Slurm ID and scheduler access are available, verify it with `squeue`/`sacct`.
Otherwise, give the saved evidence to the user or cluster operator and ask
them to verify before resubmitting.

## Waiting jobs and limits

`rotari status --json` lists recorded runs in the resolved basedir. It is
read-only and does not query a scheduler or clean stale locks.
`rotari status -r RUN_ID --json` narrows that list. Check
`concurrency.executors` for the saved limits and their sources,
`concurrency.arrays` for task limits, and `waits` before raising a limit
or submitting more: a job waiting in Slurm has already been submitted.
`waits.executors.NAME` gives `occupied` slots against `limit`, and
`waits.by_kind` counts waits: `rotari_limit` means rotari's own limit is
full, so a higher limit lets more start; a job's wait such as
`global total limit (50/50)` names a limit shared with other runs, whose
counts are in `limits`, and only the user should raise it; `scheduler_capacity` (busy
partition) and `scheduler_account_limit` (the cluster's per-user or QOS
limit) mean more jobs would only queue longer; `scheduler_blocked` needs a
change, such as a smaller request or a released hold. Each attempt's
`wait` has its `kind`, the scheduler's own `scheduler_reason`, and
`observed_at`, the last poll that recorded it.

## Finding the cause

Read summaries before logs. `rotari lineage RUN_ID` prints a run's counts
and its failures grouped by cause, each with the jobs, an example line, the
command that shows one job, and a suggested fix. It stays short however
many jobs fail; `show` tables and `--failed-logs` grow with the run. Take
an attempt ID from `failures[].example.attempt_id` in
`rotari lineage RUN_ID --json`, then:

- `rotari show -j ATTEMPT_ID --report` prints a Markdown report with the
  command, status, diagnosis, and the log lines around the diagnosis
  evidence.
- `rotari show -j ATTEMPT_ID --artifacts` lists the files and directories
  the job's command, scripts, and configuration name, with whether each
  exists now.
- Read logs through `show` with `--no-pager`, such as
  `rotari show -j ATTEMPT_ID --logs --no-pager`, not the state directory.

Failures of kind `unreadable_path` come from a node that could not read the
job's working directory or a `--require-readable` path; the command never
ran. Their group lists the hosts; rerun with the scheduler told to avoid
them, such as Slurm's `--executor-option=--exclude=NODE`, or, for jobs
that have executor options of their own, which a retry's `--executor-option`
does not reach, `change --set-executor-option=--exclude=NODE`. Take NODE
from the group's suggestion, which gives Slurm's name for the node; a
fully qualified hostname from the host list is rejected by sbatch.

A job that ran far longer than expected, or slower on one node, may have
started where it could not use its GPUs or scratch space. Add it with
`--require-gpus 1 --require-free /scratch=50G`, or change a queued job
with `change --require-gpus 1`, so its wrapper runs `rotari probe` on the
node first and stops there at once; such failures have kind
`unmet_requirement` and are grouped by host like the ones above (`rotari
probe` in front of the command does the same check in the job's own
script). `rotari probe` alone, submitted as a job, reports what a node
gives. An error ending `, the same on every node)` is a shortfall no node
fixes: the job's allocation has fewer GPUs than `--require-gpus` (request
more in the executor options) or a shared file system lacks the space; do
not exclude nodes for it.

A failure of kind `budget` (`not started: budget: …`) never ran: a usage
budget is used up or cannot be checked. A retry fails the same way until
the user raises it; report it with what `rotari status` shows under
`Budgets:` and stop, rather than retrying or editing the budget.

To see whether a node has failed jobs in other runs and projects too, run
`rotari host-report --json` (`--since 7d` by default). Each host lists its
failures by cause, its newest failures (`recent_failures`, with the node's
load and memory at that time as `node_at_finish`), the runs whose Failures by node flagged it with the
Slurm `exclude_option`, `last_succeeded`, and the node facts of its newest
probe report. It is what your jobs saw when they ran there, not the node's
state now: a success after the newest flag suggests the node has recovered.
To learn its state now, run the host's `probe_target.command` (`lineage`
prints the same as `probe:`): it submits one short job to that node, which
checks what the failed jobs needed. A target with `host_unconfirmed` has no
command: only the hostname is known, not the name its executor uses. Then `rotari wait` for the run it names
and read the host's `probe.checked`. A pass covers only those checks:
`probe_target.not_checked` (`not checked:` in text) names the causes of the
failures that it does not look at, which may still be there. `gpu_fault`
(`GPU fault in the log of job` in text) quotes a flagged host's job whose log
shows a GPU or driver fault, even where its recorded cause is another, such
as a missing command; report it to the user with the node's name.

## Rerunning

Fix the cause, then preview the rerun of failed and unfinished jobs and
start exactly that, taking revision from the versioned JSON preview:

```sh
rotari retry --dry-run --json
rotari retry --async --if-revision REVISION --json
rotari wait NEW_RUN_ID --json
rotari lineage RUN_ID NEW_RUN_ID
```

To rerun failed jobs with one executor option changed, such as more memory
after failures of kind `oom`, set it before the preview:
`rotari change -r RUN_ID --stage STAGE --set-executor-option=--mem=56G`
(or `-j JOB_ID`, or `--all`). It replaces the jobs' own `--mem=...` and
keeps their other options; the jobs keep their results, so the retry runs
only the failed and unfinished ones and the queue keeps the new value. A job
without executor options of its own is refused, since it takes the run's:
pass `--executor-option=--mem=56G` to `retry` for those instead. `retry` has
no per-job override of a job's own options.

`retry` keeps a queue changed with `change -r`; it copies the last run only
into an empty queue. The revision covers the jobs the preview lists, so
repeat the preview's options exactly: a start that would execute other jobs
is refused. A selection that matches no job is refused too, listing the
jobs' results and their `--filter-failure-cause` values.
`run --run-id` and `retry --run-id` start from the saved run's snapshot and
leave the next queue untouched. `lineage RUN_ID NEW_RUN_ID` shows what the
retry fixed, what still fails, whether the cause changed, and whether the
code changed (Source: the git or jj revision each run used).

While the run is still active, `resubmit -r RUN_ID -j JOB_ID` runs a failed
or cancelled job again in that run, and `--cancel` first stops one that is
still running, such as a stuck job. With `--executor-option=OPT`, a job
whose next attempt has not been submitted yet is `updated` in place: its
submission carries OPT after its own options, with no stop or extra
attempt; submitted jobs are skipped unless `--cancel` is given. Preview
with `resubmit --dry-run` before stopping jobs. The queue stays unchanged.
After the run, use `retry -r RUN_ID --use-resubmit-options --dry-run` to
check which jobs will keep additions such as node exclusions. Remove
`--dry-run` to start that retry. `change`
edits only the queue for the next run, and prints that `resubmit` command
when a run is active. To change many jobs at once, read
`rotari guide manifests`.
