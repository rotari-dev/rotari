# rotari guide for coding agents

rotari queues commands per project, runs them as a batch (a run), and
keeps each run's results so failed jobs can be fixed and rerun while
successful results are carried forward.

## Workspace configuration

Before the first `rotari add` in a project, check whether a state directory
(basedir) has been chosen: `--basedir`, `ROTARI_BASEDIR`, a `basedir` in a
file `rotari config --list` shows, or an existing `./.rotari-state`. If none
has, ask the user whether to run `rotari init` in the project root instead of
using the shared default location. Tell them that state (queue, logs,
results) will be kept in `./.rotari-state`, which usually belongs in
`.gitignore`, and that `.rotari.toml` is read only from the current
directory, never its parents, so later commands must run from there. If you
cannot ask, do not run `init`: use the default location and report where the
state went.

`rotari init [BASEDIR [PROJECT]]` writes cwd `.rotari.toml` only; it does not
create state or overwrite existing settings. BASEDIR must be relative.
Workspace files are not inherited from parents. Ordinary command config merges
global → workspace → basedir → project, while `--config FILE` replaces that
discovery. CLI/environment overrides win, but runs snapshot only merged file
values. Notifications select one project/basedir/global file without merging.

## Rules

- Use versioned JSON when passing an ID or an outcome to another step; use
  concise text output to diagnose jobs. Check `schema_version` is `1`, then
  retain `job_id` (or `job_ids` for multiple commands) from `add --json` and
  `run_id` from `run --async --json`. Pass that exact run ID to
  `wait RUN_ID --json`; when a follow-up needs an attempt ID, get
  `failures[].example.attempt_id` from `lineage RUN_ID --json`. Do not recover
  IDs or revisions from the last line of human-readable output.
  `run --async` acknowledges rotari accepting the run, not Slurm accepting a
  job. JSON can include every job result, so use `lineage RUN_ID` and
  `show -j ATTEMPT_ID --report` to investigate failures rather than dumping
  a large result into the conversation.
- For JSON `run` and `wait`, distinguish the CLI exit code from each job's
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
- At the start of a new session, use `rotari status --json` to find recorded
  runs in the resolved basedir. It is read-only and does not query a scheduler
  or clean stale locks.
- Start runs with `rotari run --async --json`, retain the returned `run_id`,
  then block on `rotari wait RUN_ID --json`. Name the project or run: like a
  shell's `wait`, `rotari wait` without one follows only runs started from
  the same shell, and each tool call usually runs in a new shell. To
  preview a run first, give the same command `--dry-run` in place of
  `--async`, which it cannot be combined with, and add `--json`; check
  `schema_version` and retain its `revision`, then start it with
  `--async --if-revision REVISION`. If a tool-call timeout kills a
  synchronous `rotari run` or `wait`, the run detaches and continues by
  default (`--disconnect-action cancel` or `ROTARI_DISCONNECT_ACTION=cancel`
  cancels instead); find the run with `rotari status --json` if needed and run
  `rotari wait RUN_ID --json` again to reattach. Without `--json`, wait exits
  with the run's exit code.
  `wait --until-failure` also returns as soon as a job fails with no retry
  left, so a long run's first failure can be fixed early.
- Leave notes for the people and agents who read the runs later. Start each
  run or retry with `--note "why this run"`, such as what you changed and
  what you expect. When you have read the results, add what they showed:
  `rotari note RUN_ID "what you concluded"`, or `rotari note ATTEMPT_ID
  "..."` for one job. In the concluding run note, gather the results you
  read (metrics, output files) into a Markdown table with one row per job
  name, passed as one argument such as `"$(cat results.md)"`: rotari cannot
  tell which log line or file is a result. The run report (`show RUN_ID
  --report`, the Web `Report` button) renders notes as Markdown beside its
  own table of jobs. `rotari lineage -p PROJECT` lists each run's first note
  and whether its code changed.
- Label array tasks and sweep members: have each write its parameters to
  the label file, `echo "lr=$LR seed=$SEED" > "$ROTARI_LABEL_FILE"`, so
  `show`, failure groups, and `show --filter-label RE` tell tasks apart
  without reading their logs.
- Read summaries before logs. `rotari lineage RUN_ID` prints a run's counts
  and its failures grouped by cause, each with the jobs, an example line, the
  command that shows one job, and a suggested fix. It stays short however
  many jobs fail; `show` tables and `--failed-logs` grow with the run. To
  compare what each job printed last, such as a sweep's metrics, use
  `rotari show -r RUN_ID --logs --tail N --no-pager`; read logs through
  `show`, not the state directory.
- Verify before changing state instead of guessing:
  - `rotari check PROJECT` exits 0 only when the queued run can start.
  - `rotari import --dry-run FILE` previews which jobs a manifest executes,
    reuses, or accepts without writing the queue.
  - `rotari schema --json` lists every command and flag.
- Use `--json` for stable IDs, state, evidence, and decisions between
  commands. Use the default text output for compact summaries and diagnosis;
  JSON can include every job's full result, including passed and carried
  ones, so it grows with the run.
- Preview before changing state, then apply exactly what you previewed:
  `add`, `change`, `copy`, `delete`, `import`, `remove`, `reset`, `run`, and
  `retry` take `--dry-run`,
  which prints the change and `revision=REVISION` without writing, and
  `--if-revision REVISION`, which applies only if nothing changed the project
  since. For `run` and `retry` the revision also covers the jobs the preview
  lists, so repeat the preview's options exactly: a start that would execute
  other jobs is refused. `rotari check` prints the project's revision alone.
- Do not rely on prompts. `copy` into a non-empty queue needs `--append` or
  `--overwrite`. `run --run-id` and `retry --run-id` start from the saved
  run's snapshot and leave the next queue untouched.
- Pass `--project-name/-p` (or set `ROTARI_PROJECT_NAME`) so each command
  targets the intended project. A project in another state directory is
  named in the error, with how to select it. Use `rotari projects` to list
  projects, `rotari basedirs` to find state directories, and `rotari runs`
  to list run history; `rotari show` inspects the selected project, run, job,
  or attempt. With no selector it requires one uniquely resolved project and
  directs ambiguous cases to `rotari projects`. A command given a run ID or
  attempt ID retained from JSON, such as `show -j ATTEMPT_ID`, finds its state
  directory and project itself without `--basedir`.
- Use `--no-pager` with log views such as `show --logs`.
- `show -j ATTEMPT_ID --artifacts` lists the files and directories the job's
  command, scripts, and configuration name, with whether each exists now.
- In `add` and `change`, put rotari options before the job command and
  separate them with `--`: every argument after the command's first word goes
  to the job, so `add python train.py --timeout 30` passes `--timeout 30` to
  the script. Other commands accept options anywhere.
- Commands run without a shell, so `$LR` in an argument reaches the program
  as the two characters `$` and `LR`, and `add` warns about it. Matrix values
  and `--env` reach the job as environment variables: read them in the
  program, or run the command through a shell,
  `add --matrix LR=0.1,0.01 -- sh -c 'python train.py --lr "$LR"'`.

## Typical loop

```sh
rotari add -p sweep --job-name train --matrix LR=0.1,0.01 --json -- python train.py
rotari check sweep
# Read and retain run_id from the versioned run receipt:
rotari run -p sweep --async --json
rotari wait RUN_ID --json
# Failures grouped by cause; use the retained RUN_ID, not output-line parsing:
rotari lineage RUN_ID
# Read attempt_id from failures[].example in the versioned lineage JSON:
rotari lineage RUN_ID --json
# One job's evidence:
rotari show -j ATTEMPT_ID --report
# Fix the cause, preview the rerun of failed and unfinished jobs, then
# start exactly that, taking revision from the versioned JSON preview. retry
# keeps a queue changed with change -r; it copies the last run only into an
# empty queue:
rotari retry -p sweep --dry-run --json
rotari retry -p sweep --async --if-revision REVISION --json
rotari wait NEW_RUN_ID --json
# What the retry fixed, what still fails, whether the cause changed, and
# whether the code changed (Source: the git or jj revision each run used):
rotari lineage RUN_ID NEW_RUN_ID
```

To edit many jobs at once, export a run as a manifest, edit it, preview the
import, then import and run it. Use the retained JSON `run_id` (or find older
runs with `status --json`), not a `Run:` line from `wait`:

```sh
rotari export -p sweep -r RUN_ID > experiment.yaml
rotari import --dry-run experiment.yaml sweep
rotari import experiment.yaml sweep
rotari run -p sweep --async
```

For one failed job, `rotari show -j ATTEMPT_ID --report` prints a Markdown
report with the command, status, diagnosis, and the log lines around the
diagnosis evidence.
