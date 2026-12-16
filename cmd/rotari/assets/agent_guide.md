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

`rotari init [BASEDIR [PROJECT]]` writes cwd `.rotari.toml` and creates its
empty, registered basedir, but no project; it does not overwrite existing
settings, and refuses a BASEDIR that is a non-empty directory other than a
basedir. BASEDIR must be relative. PROJECT defaults to the current
directory's name; `init` prints both.
Workspace files are not inherited from parents. Ordinary command config merges
global → workspace → basedir → project, while `--config FILE` replaces that
discovery. CLI/environment overrides win, but runs snapshot only merged file
values. Notifications select one project/basedir/global file without merging.
Options that every `add` would repeat, such as the executor and its
scheduler options, belong in the `[add]` section that `init` wrote: uncomment
`executor = "slurm"` and `executor-option = ["--partition=gpu", "--gres=gpu:1"]`
there rather than adding a second `[add]`, which fails to parse. Do not put
them at the top level, where `change` reads them too and replaces the options
of each job it changes. `add --executor-option` adds to the configured values;
`change --executor-option` replaces one job's. `add --help` shows the defaults.
For disposable trials, set `ROTARI_MASTERDIR` and `XDG_STATE_HOME` to dedicated
temporary directories for every `rotari` invocation; this keeps scratch
projects and removed basedirs out of the normal registry. Use
`rotari gc --dry-run` to inspect stale entries before removing them.

## Rules

- Keep independent experiments on the same theme in one project when useful:
  ordinary `add` then `run --async --json` can start another run beside a long one.
  Each run's jobs stay fixed; additions go to the shared next queue, not the
  active run. Agents share that queue, and limits are per run. Use distinct
  output paths when jobs could overwrite each other. An interrupted sibling
  does not block unrelated work, but recover it before reusing its results.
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
  or clean stale locks. `rotari status -r RUN_ID --json` narrows that list.
  Check `concurrency.executors` for the saved limits and their sources,
  `concurrency.arrays` for task limits, and `waits` before raising a limit
  or submitting more: a job waiting in Slurm has already been submitted.
  `waits.executors.NAME` gives `occupied` slots against `limit`, and
  `waits.by_kind` counts waits: `rotari_limit` means rotari's own limit is
  full, so a higher limit lets more start; `scheduler_capacity` (busy
  partition) and `scheduler_account_limit` (the cluster's per-user or QOS
  limit) mean more jobs would only queue longer; `scheduler_blocked` needs a
  change, such as a smaller request or a released hold. Each attempt's
  `wait` has its `kind`, the scheduler's own `scheduler_reason`, and
  `observed_at`, the last poll that recorded it.
- Start runs with `rotari run --async --json`, retain the returned `run_id`,
  then block on `rotari wait RUN_ID --json`. Name the run or project (the
  name `init` printed or `rotari show` reports): like a shell's `wait`,
  `rotari wait` without one follows only runs started from the same shell,
  and each tool call usually runs in a new shell. To
  preview a run first, give the same command `--dry-run` in place of
  `--async`, which it cannot be combined with, and add `--json`; check
  `schema_version` and retain its `revision`, then start it with
  `--async --if-revision REVISION`. If a tool-call timeout kills a
  synchronous `rotari run` or `wait`, the run detaches and continues by
  default (`--disconnect-action cancel` or `ROTARI_DISCONNECT_ACTION=cancel`
  cancels instead); find the run with `rotari status --json` if needed and run
  `rotari wait RUN_ID --json` again to reattach. Without `--json`, wait exits
  with the run's exit code.
  A project wait snapshots all currently active runs, excluding later starts.
  Use `wait --run-id RUN_ID` to wait for only your run. For controls, use
  `-r/--run-id` or positional run IDs, such as `cancel -r RUN_ID` or
  `resubmit -r RUN_ID -j JOB_ID --cancel`; an explicit project does not disambiguate
  a job ID repeated in several runs, and `--yes` does not select more runs.
  `wait --until-failure` also returns as soon as a job fails with no retry
  left, so a long run's first failure can be fixed early.
- A run's coordinator keeps running on the host that started it, even with
  `--async`. If you reach the cluster only through short jobs, such as from
  a sandbox that submits Slurm jobs, a run started inside one stops when
  that job ends: read `rotari guide short-jobs` and start runs through a
  resident `rotari mcp --listen` instead.
- To wait on runs of several projects, even in other repositories, name them
  all in one `rotari wait A B C` instead of backgrounding one `wait` each or
  watching result files; it returns when all have ended. With `rotari wait
  --any A B C`, it returns as soon as one ends, reports that run, and prints
  a `rotari wait --any` command for the runs still running, so you can start
  the next run, then wait on the rest. Name only projects you are still
  waiting on: a project with no active run returns its last result at once.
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
- For a word to the person who opens the Web UI next, rather than a record of
  a run (a question, or what to look at first), put a sticky note on a page:
  `rotari stickies add -p PROJECT "..."` puts it on the project's page, and
  `--page project/PROJECT/run/RUN_ID` on a run's page; with neither a
  project nor `--page` it goes on the home page. Add `--notify` when the person
  should also see an inbox notification. `rotari stickies list` lists the notes
  on every page, with their IDs, including those left for you; to answer or
  follow up on one, `rotari stickies append ID "..."` adds a line to it rather
  than a new note beside it.
- Make a step that several jobs share, such as preparing a dataset or
  downloading a model, its own job, and name it in their `--depends-on`. It
  then runs once, the jobs start after it succeeds, and a retry carries its
  result instead of preparing it again. Jobs that each prepare a missing
  shared file can start together and write it at once, which corrupts it:

  ```sh
  rotari add --job-name prep-data -- python prepare.py --out data/train
  rotari add --job-name train --depends-on prep-data --matrix LR=0.1,0.01 \
    -- sh -c 'python train.py --data data/train --lr "$LR"'
  ```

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
  other jobs is refused. A selection that matches no job is refused too,
  listing the jobs' results and their `--filter-failure-cause` values.
  A `run` or `retry` preview also lists, in `uncommitted_files`, scripts
  the jobs run that are untracked, ignored, or modified in version
  control: the run records only the commit, so the record would not show
  that code. Check that each listed file is the code you mean to run, and
  tell the user before starting.
  `rotari check` prints the project's revision alone.
- Do not rely on prompts. `copy` into a non-empty queue needs `--append` or
  `--overwrite`. `run --run-id` and `retry --run-id` start from the saved
  run's snapshot and leave the next queue untouched.
- In a workspace, commands use its `.rotari.toml` project, so omit
  `--project-name/-p`; `rotari show` prints the Base directory, Project, and
  Config it resolved. Pass `-p` (or `ROTARI_PROJECT_NAME`) only for another
  project or outside a workspace: `add -p NAME` and `import FILE NAME`
  create a missing project, and warn when a config names a different one,
  which commands without `-p` keep using. A project in another state directory is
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
- To act as soon as a run ends instead of polling, the user can put a
  `[command]` section in `notifications.toml` (see NOTIFICATIONS.md): the
  run's coordinator then runs that program when the run ends, and a rotari
  command that finds the coordinator killed runs it for `run.interrupted`.
  An agent should not add one on its own: it runs a program for every run in
  its scope.
- `run.unresponsive` means only that a coordinator on another host stopped
  writing its heartbeat: its death is not established. Check as its message
  says (`ssh HOST ps -p PID`, `squeue -j JOB`) and ask the user; do not run
  `rotari unlock` or resubmit its jobs on that notice alone, which could run
  them twice. `run.responsive` follows when the heartbeat moves again.
- A variable that decides what an experiment is, such as a step count, should
  have no default in the script: read it with `os.environ["STEPS"]` or
  `: "${STEPS:?}"`, so a job added without its `--env` fails at once instead
  of running the wrong experiment. `add` also warns when a job does not set a
  variable the previous job of the same script set with `--env`; treat that
  warning as a likely mistake.
- Build output file names from the experiment's ID, read from `--env`, never
  from a constant in the script, so a new experiment cannot overwrite an old
  one's results. Run with `--watch-dir results` (or `watch-dir` in
  `.rotari.toml`) for the project's results directory: rotari then records
  the files each job wrote and warns when a job overwrote another job's files.
  Declare each job's output with `--require-written`, for example
  `--require-written 'results/$EXP_ID/summary.json'`, so an empty successful
  run fails before dependent jobs consume its result.

## Typical loop

Outside a workspace, or for a project other than the workspace's, name the
project as below; in a workspace whose project is `sweep`, drop `-p sweep`.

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
