# Plan: Feedback from Running Ten GPUs on Slurm

Created: 2026-12-11 (written after the implementation, at the user's
request; the commits are in [work-log.md](work-log.md))
Status: done. Four initial implementation commits; item 1's persistent-diagnostic
gap repaired in a follow-up (2026-12-11); open follow-ups below
Remaining: the real-agent trial of the guide changes.

## Problem

On 2026-12-10 a user who drives rotari through a coding agent, with about
ten GPU jobs across several repositories on Slurm, reported four problems:

1. **A failed submission left no reason.** When Slurm's commands briefly
   stopped answering, submissions failed without a visible cause. Setting
   `ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT` seemed to help; the user asked for
   retries by default.
2. **rotari recorded running jobs as failed.** rotari wrote "Slurm accounting
   result and wrapper status are unavailable" while the jobs kept running, so
   the user judged success from `squeue`/`sacct` and `results/` files
   instead of rotari's record. In an automated loop a wrong result becomes
   wrong feedback, so this hurt most.
3. **`init` named every project `default`.** The user renamed it to the
   repository after each `init`. Their agent, asked why it passed
   `-p <repo>` on every command, said it could not tell which project a
   command without `-p` would use, that `-p` looked like the normal way, and
   that it avoided implicit defaults in unattended scripts. The user's
   view: if the AI gets it wrong, the tool is at fault.
4. **`wait` blocks.** To wait on several repositories' jobs, the user ran
   one `wait` per repository in the background and watched for `results/`
   files, and asked for one command that waits on several projects.

Findings before the changes (verified 2026-12-10 and 2026-12-11):

- Item 2, in the user's state: Slurm jobs 19792185 and 19792186. From
  10:48:38 both `squeue` and `sacct` failed with
  `Unable to process configuration file`; 66 seconds later rotari recorded
  each job as failed; their wrappers wrote exit code 0 at 11:11 and 11:24.
  `waitForSchedulerResult` started and ended its 60-second accounting wait
  on failed queue queries as if the queue had said the job was gone.
- Item 1: `sbatch: fatal: Unable to process configuration file` and
  `exec: "sbatch": executable file not found in $PATH` (an `sbatch` on a
  shared mount that had stopped answering) were classified permanent, so
  the retry limit never applied; the default was two retries in 3 seconds.
  The error was recorded, but diagnosis called it "Command or executable not
  found" and cited a benign `Invalid user for SlurmUser` line.
- Item 3: the agent guide told agents to pass `--project-name/-p` "so each
  command targets the intended project". Most commands given a name that is
  not a project already failed and listed the projects, but `add -p NAME`
  and `import FILE NAME` created `NAME` silently.
- Item 4: `rotari wait A B C` already accepted projects and run IDs from
  different repositories' state directories (run IDs resolve through the
  master run registry) and returned when all had ended, but neither the
  documentation nor the guide said so, and nothing returned when the first
  ended.

## Purpose and scope

- Item 2: a job's result comes only from evidence; a scheduler that cannot
  answer is not evidence that the job is gone (DUR-11).
- Item 1: retry brief scheduler outages by default, log each retry with its
  error, and name the failure correctly (COORD-8).
- Item 3: make an agent's natural use resolve to the right project:
  `init` names the project after the directory, the guide says to omit
  `-p`, and `add`/`import` warn when they create an unconfigured project
  (RES-24, RES-33).
- Item 4: document that one `wait` names runs of several repositories, and
  add `wait --any`, which returns when the first selected run ends
  (CLI-32), with Python client parity.

### Non-goals

- Changing `wait --all` to mean every registered state directory: existing
  scripts would wait for different runs.
- A multi-run or long-blocking MCP wait tool. `rotari_wait_run` stays one run
  with a bounded wait (see the
  [MCP agent interface plan](../2026-10-02-mcp-agent-interface/plan.md)).
- Making a mismatched `-p` an error (the agent's third suggestion).
- A conformance test for item 2: the outage would have to outlast the
  binary's 60-second accounting wait.

## Decisions

1. **Item 2.** The accounting wait starts and ends only on polls where the
   queue answers without the job: an empty listing, or the scheduler's
   message for a job it no longer knows (Slurm `Invalid job id specified`,
   PBS `Unknown Job Id` or `Job has finished`, LSF `Job <N> is not found`),
   which used to count as query failures. A failed query keeps waiting with
   backoff while still reading accounting and the wrapper status.
2. **Item 1.** An unreadable Slurm configuration is transient. A command
   that a `PATH` entry names but cannot reach is transient; a command that no
   entry names stays permanent. The default is six retries over about a
   minute (1, 2, 4, 8, 16, 30 s). Each retry is logged with its error, and an
   exhausted retry says how many it had and which option allows more.
   Diagnosis reports "Scheduler submission failed" from the `fatal` or
   `exec` line. The first implementation only printed retry errors to the
   supervisor's discarded stdout. The repair writes each failed submission,
   including repeated errors and the final failed submit, to the run's
   existing per-attempt `scheduler_events.jsonl`. It keeps timestamp,
   submission number, retry limit, reason, and retry decision/delay, including
   every task of a native array. Logs survive successful retries and
   `--quiet`/`--async`, and are available through `bug-report --job-id`.
   A logging failure stops further submission and reports both errors.
3. **Item 3.** The agent's three suggestions:
   - *Show where a command resolves.* `init` prints the basedir and project
     it wrote; `show` already prints Base directory, Project, and Config;
     `add` prints `project=`. No new JSON field.
   - *Say in the guide that `-p` is unnecessary.* Adopted: omit `-p` in a
     workspace; pass it only for another project.
   - *Stop on a mismatch.* Adopted as a warning, not an error. Naming a new
     project is how a project is created, and most other commands already
     fail on a name that is not a project. `reset -p` is the exception and
     is recorded as an open issue.

   `init` fails, rather than choosing another name, when the directory's
   name cannot be a project. `copy --to-project` does not warn, because
   another project is its purpose.
4. **Item 4.** `wait --any` behaves like a shell's `wait -n`:
   - It reports every selected run that has ended and exits with their
     highest exit code.
   - It lists the runs still running, which continue, and prints the
     `rotari wait --any RUN_ID...` command that waits for the next one.
   - A project with no active run selects its latest ended run, as plain
     `wait` does, so it ends `--any` at once. The docs say to name only
     runs still being waited on.
   - `--any` is a command-line-only flag, so config or the environment
     cannot change when an existing script returns.
   - The Python client's `wait` accepts `any=True`.

## Phases

Each item is one commit (see [work-log.md](work-log.md)), in this order:
item 2, item 1, item 3, item 4. Each commit carries its contract note,
status-table row, conformance test where the binary can show the behavior,
user documentation, and its `development/ISSUES.md` entries.

## Status and remaining work

All four items are implemented. Remaining:

- **Overlapping concurrent change.** In another workspace,
  `machine-scheduler-5664`, change `vtopmlwz`, "Distinguish unobserved Slurm
  outcomes from confirmed failures", rewrites `waitForSchedulerResult` and
  `resolveMissingSchedulerState` in
  `internal/executor/scheduler_shared.go`. Item 2 changed the same functions,
  and both lines branch from `vsnzkrksqxmy`. Whichever lands second must
  merge by hand and keep DUR-11: only a queue answer starts or ends the
  accounting wait.
- **Open `ISSUES.md` entries found during this work:**
  - `show -j` of a never-submitted job shows `(No stdout log)` and status
    `unknown`;
  - the live `Job failed:` block omits the failure;
  - `reset -p` silently creates a project.
- **Agent trial.** No real-agent trial of the guide changes (omit `-p`; one
  `wait` across repositories; `--any`) has been run.
- **Bug-report check.** The initial item 1 commit did not run it. The
  follow-up collected a bundle from the actual pre-fix reproduction state.
  A bundle-only independent diagnosis found that success was recorded but
  historical submission errors and retries were absent. The new conformance
  check verifies that both recovered errors are now included.

## Validation

- Per-item regression and conformance tests (listed per commit in
  [work-log.md](work-log.md)). Item 1's and item 2's regression tests failed
  before their fixes.
- Item 4 by hand: two repositories, waited on from an unrelated directory.
- `scripts/check.sh` on the full stack passed on 2026-12-11 (see the work
  log).
- Follow-up for item 1: reproduced missing submission history through a
  normal binary `run` before changing the implementation; tested recovered
  failures for sync/async runs and single jobs/native arrays, including
  retrieval through `bug-report`, exhausted retries, repeated failures,
  and logging errors. Affected packages, conformance, and
  `scripts/check.sh` passed again before the additional commit.
