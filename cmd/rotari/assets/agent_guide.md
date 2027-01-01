# rotari guide for coding agents

rotari queues commands per project, runs them as a batch (a run), and
keeps each run's results so failed jobs can be fixed and rerun while
successful results are carried forward.

## Rules

These apply in every session. The topics above hold the details for
situations most sessions do not reach; the rules that name a topic still
apply when you have not read it.

- Before the first `rotari add` in a repository that has no
  `./.rotari-state` and no configured basedir, read `rotari guide setup`.
  Ask the user before running `rotari init`; if you cannot ask, do not run
  `init`: use the default location and report where the state went.
- In a workspace, commands use its `.rotari.toml` project, so omit
  `--project-name/-p`; `rotari show` prints the Base directory, Project, and
  Config it resolved. Pass `-p` only for another project or outside a
  workspace, where `add -p NAME` creates a missing project. A command given
  a run ID or attempt ID finds its state directory and project itself.
- Use versioned JSON when passing an ID or an outcome to another step; use
  concise text output to diagnose jobs. Check `schema_version` is `1`, then
  retain `job_id` (or `job_ids` for multiple commands) from `add --json` and
  `run_id` from `run --async --json`. Pass that exact run ID to
  `wait RUN_ID --json`; when a follow-up needs an attempt ID, get
  `failures[].example.attempt_id` from `lineage RUN_ID --json`. Do not recover
  IDs or revisions from the last line of human-readable output. JSON can
  include every job's full result, so it grows with the run: do not dump it
  into the conversation to investigate failures.
- For JSON `run` and `wait`, distinguish the CLI exit code from each job's
  `attempts[].exit_code`: CLI `0` means accepted asynchronously or completed
  successfully, `1` means confirmed failure or cancellation, `2` means fix
  the invocation, `3` means a retryable submission failure, and `4` means
  the outcome is unknown. A job's own exit code `3` is not CLI code `3`.
  For CLI code `4` or state `unknown`, do not automatically resubmit: jobs
  may already be running. `rotari guide failures` says how to verify.
- At the start of a new session, use `rotari status --json` to find recorded
  runs in the resolved basedir.
- Start runs with `rotari run --async --json`, retain the returned `run_id`,
  then block on `rotari wait RUN_ID --json`. Name the run or project: like a
  shell's `wait`, `rotari wait` without one follows only runs started from
  the same shell, and each tool call usually runs in a new shell. If a
  tool-call timeout kills a synchronous `rotari run` or `wait`, the run
  continues; run `rotari wait RUN_ID --json` again to reattach.
  `wait --until-failure` returns at a long run's first failure, so it can be
  fixed early. To wait on several runs or projects, read
  `rotari guide waiting`.
- A run's coordinator keeps running on the host that started it, even with
  `--async`. If you reach the cluster only through short jobs, such as from
  a sandbox that submits Slurm jobs, do not start runs inside one: read
  `rotari guide short-jobs`.
- Preview before changing state, then apply exactly what you previewed:
  `add`, `change`, `copy`, `delete`, `import`, `remove`, `reset`, `run`, and
  `retry` take `--dry-run`, which prints the change and `revision=REVISION`
  without writing, and `--if-revision REVISION`, which applies only if
  nothing changed the project since. For `run` and `retry` the revision
  also covers the jobs the preview lists, so repeat the preview's options
  exactly. `--dry-run` cannot be combined with `--async`. A `run` or `retry`
  preview lists, in `uncommitted_files`, scripts the jobs run that are
  untracked, ignored, or modified in version control: the run records only
  the commit, so check each is the code you mean and tell the user before
  starting. For retry, inspect `carried_jobs` in JSON to check each reused
  result's status and producing attempt; a missing `exit_code` means the
  attempt evidence is unavailable. If `warnings` names a run already
  rerunning the same source jobs, inspect it with `rotari show -r RUN_ID`
  before starting a duplicate; for an interrupted run, preview
  `rotari continue -r RUN_ID --dry-run` instead. The warning does not
  block the start.
  Check the preview's `environment` too. MCP defaults to `NONE`;
  inherited variables come from the server, not the connecting shell.
  Ask the user to declare `[environment]` if needed; do not edit it yourself.
  `rotari check PROJECT` exits 0 only when the queued run can start, and
  prints the project's revision, which edits take, and its queue revision,
  which a run start takes;
  `rotari import --dry-run FILE` previews a manifest; `rotari schema --json`
  lists every command and flag.
- If an MCP `rotari_start_run` response is lost, resend the exact same
  request with the same `if_revision` to get the accepted run ID. Do not
  make a new preview when recovering that request: a fresh revision is a
  distinct start and may run overlapping work.
- Do not rely on prompts. `copy` into a non-empty queue needs `--append` or
  `--overwrite`.
- Read summaries before logs. `rotari lineage RUN_ID` prints a run's counts
  and its failures grouped by cause, each with the jobs, an example line, the
  command that shows one job, and a suggested fix. Then
  `rotari show -j ATTEMPT_ID --report` gives one job's command, status,
  diagnosis, and the log lines around its evidence. Read logs through
  `show` with `--no-pager`, not the state directory.
- Each retry starts a new run with a new ID. If your records keep the ID of
  the run you started, read its jobs' current state with
  `rotari lineage --latest RUN_ID --json`: each job's newest run, job ID
  there, and status, so a job a retry fixed does not still read as failed.
- In `add` and `change`, put rotari options before the job command and
  separate them with `--`: every argument after the command's first word goes
  to the job, so `add python train.py --timeout 30` passes `--timeout 30` to
  the script. In `change`, include `--` before a replacement command when
  combining it with other edits. Quote option values that contain spaces.
  Other commands accept options anywhere.
- Commands run without a shell, so `$LR` in an argument reaches the program
  as the two characters `$` and `LR`, and `add` warns about it. Matrix values
  and `--env` reach the job as environment variables: read them in the
  program, or run the command through a shell,
  `add --matrix LR=0.1,0.01 -- sh -c 'python train.py --lr "$LR"'`.
- Give every experiment's output files distinct paths, built from an ID the
  job reads from `--env`, and make a step that several jobs share, such as
  preparing a dataset, its own job named in their `--depends-on`: jobs that
  write the same file at once corrupt it, and a later experiment overwrites
  an earlier one's results. `rotari guide experiment-design` has the rest.
- When a job needs GPUs or scratch space on a node, add it with
  `--require-gpus N` or `--require-free DIR=SIZE` (`change` takes them for a
  queued job): its wrapper runs `rotari probe` on the node before the
  command, so a node where the job cannot use them fails it at once instead
  of letting it crash or run slowly. `rotari probe` alone, run as a job,
  reports what a node gives; `rotari guide failures` says what to do with
  the failures it reports.
- Start each run or retry with `--note "why this run"`. When you have read
  the results, record what they showed, in a note or in pages that the user
  opens in the Web UI, as `rotari guide reporting` describes.
- Do not add a `[command]` section to `notifications.toml` unless the user
  asks for one: it runs a program on the coordinator's host when runs end.
  If the user wants something to happen as soon as a run ends, read
  `rotari guide notifications`.
- `run.unresponsive` means only that a coordinator on another host stopped
  writing its heartbeat: its death is not established. Do not run
  `rotari continue`, `rotari unlock`, or resubmit its jobs on that notice
  alone, which could run them twice; `rotari guide notifications` says what to
  check.
- Before continuing an interrupted run, run
  `rotari continue -r RUN_ID --dry-run`: it changes nothing and reports
  whether takeover is safe, which active attempts can be reattached, and
  which jobs would be dispatched. Then run `rotari continue -r RUN_ID`.
  A live coordinator always prevents takeover. Use `--assume-stopped` for
  unknown coordinator ownership only after independently confirming it has
  stopped. If continuation refuses unsupported recovery state, preview
  `rotari unlock -r RUN_ID --dry-run` and follow its recovery guidance instead.
- If this guide and `rotari COMMAND --help` do not answer a question, find the
  page to read in https://rotari-dev.github.io/rotari/docs/llms.txt. It
  describes the newest version, so an option may be missing here: `--help`
  decides.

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
