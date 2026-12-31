# Plan: Concurrency Limits Shared Across Runs

Created: 2026-12-17
Status: done. Implemented (RUN-38, RUN-39, RUN-45, RES-39); see
[work-log.md](work-log.md).

## Purpose and scope

A user's agent loop on Slurm keeps two rules: at most N jobs at once in
all, and at most M per idea (each job carries a tag such as `idea=foo`). It
starts several runs at once, so today it counts `squeue` before every
submission: `--batch-concurrency`, `--<executor>-concurrency`, and
`--array-concurrency` bound only the jobs of one run.

This plan makes concurrency a limit that can be set at four levels, with
the same keys at each:

- **global**: counted across every basedir that uses the same masterdir;
- **basedir**: counted across one basedir's runs;
- **project**: counted across one project's runs (a project can have
  concurrent runs);
- **run**: counted within one run, as `--*-concurrency` is today.

At each level a limit can bound all running jobs (`total`), the running
jobs of each executor kind (`local`, `batch`, `ssh`, `slurm`, `pbs`, `lsf`,
`sge`), and the running jobs per value of a tag key (`tag.idea = 10`: each
idea gets ten). A job starts only when every limit that applies to it, at
every level, has room.

### Decision history

The requester compared three designs on 2026-12-17: (a) per-tag limits in
the basedir config, counted in the basedir; (b) the
[named pools plan](../2026-11-19-cross-basedir-concurrency-pools/plan.md),
where a run joins one pool; (c) (a)'s per-tag counting, defined in the
global config and counted across the masterdir. On 2026-12-17 they chose
(c) and asked that a basedir be able to set its own limits too. Pools
cannot express "50 in all and 10 per idea" at once, since a run joins one
pool; they are superseded. Decisions of the pools plan that still apply are
kept below (arrays one by one, lock self-test, cancel while waiting).

Later on 2026-12-17 the requester found the first form of (c), a
`[limits]` table read only from the global and basedir files, asymmetric:
run limits came from flags, the environment, and `[run]` in any config,
with other keys (executor kinds, no tags), and there was no project level.
They asked for the same treatment at global, basedir, project, and run.
This plan therefore uses one `[concurrency.LEVEL]` table per level with
the same keys, and one rule for where each level may be written
(decision 1). The requester was not available to confirm the details; the
choices made here (the project level, executor-kind keys at every level,
`total` as the name of the all-jobs key, and the old run keys kept as
aliases) follow that request and are recorded so they can be revisited.

### Non-goals

- Priorities or fairness between runs. Order among held jobs is best-effort.
- Changing what the existing per-run `--*-concurrency` options mean. Their
  old defaults (8 local, 8 for each non-local executor kind) were removed
  separately on 2026-12-17 at the requester's request (RUN-44).
- Limits for one tag value (`idea=foo = 3`) or per workspace.
- Counting jobs that rotari did not submit (other users, plain `sbatch`).
- `--array-concurrency` stays a property of an array job, not a level.

## Decisions

1. **One table per level, same keys.**

   ```toml
   [concurrency.global]    # counted across the masterdir
   total = 50
   tag.idea = 10

   [concurrency.basedir]   # counted per basedir
   total = 20

   [concurrency.project]   # counted per project
   slurm = 10

   [concurrency.run]       # counted per run
   local = 8
   batch = 8
   tag.idea = 3
   ```

   Keys, the same at every level, all positive integers:
   - `total`: all running jobs of the level;
   - `local`, `ssh`, `slurm`, `pbs`, `lsf`, `sge`: running jobs of that
     executor kind;
   - `batch`: the limit of each non-local executor kind that has no key of
     its own, counted per kind (as `--batch-concurrency` is today: with
     `batch = 8`, eight Slurm and eight PBS jobs can run);
   - `tag.KEY`: running jobs per value of tag `KEY` (tag-key rules of
     `model.ParseTag`); jobs without that tag key are not limited by it.

   No level has a default: a level is unlimited unless set (RUN-44). The
   run level's old defaults (`local = 8`, `batch = 8`) were removed on
   2026-12-17.

   **Where a level may be written.** A level's limits may be written in the
   file of that level or of any level above it, never in a source that not
   every run counted together reads. A file above sets the limit of each
   unit below it (each basedir, each project); the nearest file wins key by
   key, as config merges do.

   | Level | global config | basedir config | project config | workspace, `--config`, env, CLI |
   |---|---|---|---|---|
   | global | yes | no | no | no |
   | basedir | yes (each basedir) | yes | no | no |
   | project | yes (each project) | yes (each project) | yes | no |
   | run | yes | yes | yes | yes |

   The run level is the lowest, so every source reaches it, as today. Its
   command-line form maps key `K` to `--K-concurrency`: the existing
   `--local-concurrency`, `--batch-concurrency`, and
   `--<executor>-concurrency`, plus new `--total-concurrency N` and
   repeatable `--tag-concurrency KEY=N` on `run` and `retry` (and the Web
   launch, MCP, and Python client where they pass run limits). The existing
   `[run] *-concurrency` keys (and root-level ones) and
   `ROTARI_*_CONCURRENCY` variables remain aliases of `[concurrency.run]`;
   setting the same run limit in both forms in one file is an error naming
   the file. Precedence for the run level is unchanged: CLI, environment,
   then the merged config.

   The global, basedir, and project levels are read from their files
   directly, not from the merged config, so `--config` (which replaces every
   layer) cannot skip them. One of these levels in a file where the table
   says "no" is an error for `run` and `retry` that names the file and says
   where the level belongs. `rotari config` documents the tables in its
   template.
2. **Read at run start.** A run reads every level when it starts, records
   them in its run context (next to `Concurrency`), and keeps them; editing
   a file affects runs started afterwards. Lowering a limit never stops
   running jobs.
3. **What counts.** An attempt that rotari has submitted or is submitting
   and that has not ended, on any executor (the same notion
   `--batch-concurrency` counts). For Slurm this includes jobs the scheduler
   still holds as PENDING, like counting `squeue`. A run registers its
   attempts at the global, basedir, or project level when that level had
   limits at the run's start, so every run counted by a limit is also
   subject to it. The run level is counted in the dispatcher's memory, as
   its executor lanes are today. Runs started before a
   limit was added, and runs of older rotari versions, are not counted;
   the release note says so. Tags are those recorded in the run's job spec;
   `change --tag` on the queue does not affect an active run.
4. **Record.** Each level keeps one file per counted attempt under a
   `limits/` directory: `<masterdir>/limits/` for the global level,
   `<basedir>/limits/` for the basedir level, and the project's directory
   (`<basedir>/projects/<project>/limits/`) for the project level. An entry holds the basedir,
   project, run, job, attempt directory, tags, executor, coordinator host,
   and time; its file name is derived from a hash of the identity, never
   from the IDs as path elements. The record is bookkeeping only, never
   authority for job state; an unreadable entry is an error for the
   dispatcher, never a reason to run unlimited.
5. **Atomic.** Checking and registering happen under a short exclusive lock
   on each level's `limits/lock`, taken global, then basedir, then project, so two
   runs cannot both take the last slot. The lock follows
   `internal/state/lock.go` (`flock`), as the project state lock already
   does. A self-test (lock a probe file through one descriptor; a second
   non-blocking lock must fail with `EWOULDBLOCK`) runs once per run and
   level when limits are configured; a failing test or an unexpected `flock`
   error fails the run instead of running unlimited. Coordinators on
   several hosts need a file system whose locks are coherent across hosts
   (for example NFS with `local_lock=none`, or a cluster file system mounted
   with coherent `flock`); the docs say so.
6. **Release and a crashed coordinator.** The dispatcher removes an entry
   when the attempt's result is recorded, on every exit path. A crashed
   coordinator's entries stay counted, because its Slurm jobs keep running.
   When a limit is full, the lock holder first prunes entries whose attempt
   wrote a terminal status and, for entries its own host registered, whose
   run has a summary or whose run directory is gone. An entry from another
   host is not pruned on those two signs, since a basedir may be visible
   only on that host or at another path there (found in review on
   2026-12-17). `rotari unlock` of a run removes its entries at every level.
7. **Holding.** The run level's executor-kind limits stay the dispatcher's
   lanes, unchanged. A job held by any other limit (a run-level `total` or
   `tag.KEY`, or any limit of the global, basedir, or project level) is
   skipped where the dispatcher picks the next job (`lane.next`), as
   per-array limits are, so it neither takes a lane slot nor blocks jobs the
   limit does not apply to. Jobs held above the run level are rechecked
   periodically (with jitter), since other runs free slots. A cancel
   reaching a held job records it cancelled at once.
8. **Arrays.** Tasks of a run with any limit other than the run level's
   executor-kind limits are submitted one by one, not as a native array, so
   each counts (pools plan, risk 1, decided option c). The docs mention the
   extra scheduler load.
9. **Visibility.**
   - Wait reasons `LEVEL KEY limit (n/N)`, such as `global total limit
     (50/50)`, `basedir slurm limit (20/20)`, `project tag limit idea=foo
     (10/10)`, and `run total limit (8/8)`, in `show`, queue views, the Web
     UI, and JSON; the run level's executor-kind limits keep today's
     reasons. Views read the record without locking it and name a limit
     only when the run has it and the count is at it; an unreadable record
     falls back to the existing reasons instead of failing the view.
   - `rotari status` prints a `Limits:` section with each level's limits and
     current counts (tag values with running jobs), and `status --json` adds
     a `limits` object, so a loop can read the counts instead of `squeue`.

## Implementation approach

1. **Config and record** (`internal/limits`, no CLI, Web, or executor
   knowledge): parse and validate `[concurrency.LEVEL]` from the files
   decision 1 allows, merging them key by key; reject a level where the
   table says "no"; register, release, count, prune, lock self-test. The
   run level is resolved with the existing run options (CLI, environment,
   merged config, and the old keys as aliases).
2. **Dispatcher**: a shared-limit gate in `internal/run` (hold, recheck,
   release on every exit path, cancel while held, one-by-one arrays), wired
   in by `internal/projectrun`, which reads the limits at run start and
   records them in the run context; `unlock` removes a run's entries.
3. **Visibility**: wait reasons in `internal/runview/wait.go`; `status` text
   and JSON; the Web UI through the shared views.
4. **Docs and contracts**: `docs/CONFIGURATION.md`, `docs/EXECUTORS.md`
   ("Concurrency and scheduler load"), `docs/ARCHITECTURE.md`, the guide,
   contracts and status table, release note fragment.

Every run-start path (CLI, Web launch, MCP, Python client) reaches the
global, basedir, and project limits through `internal/projectrun`. The new
run-level `--total-concurrency` and `--tag-concurrency` are passed by each
interface wherever it passes run limits today.

## Tests and validation for completion

- Unit tests: parsing, the where-written table, merging across files, and
  the old run keys as aliases; atomic acquisition across goroutines and
  processes; release; pruning; lock self-test failure; the gate holding only
  jobs a full limit applies to.
- Conformance, as one table test where possible: two runs in different
  basedirs never exceed a global limit; two runs of one basedir never
  exceed its limit; two runs of one project never exceed its limit; a
  run-level `--total-concurrency` and `--tag-concurrency` hold within one
  run; a tag value's limit holds only that value's jobs and not untagged
  ones; an executor-kind key limits only that kind; limits of several
  levels apply together; a level set in a file above applies to each unit
  below it; a held job can be cancelled; `--config` does not bypass the
  levels above run; a level in a file where it is not allowed is an error
  naming the file; `[run] batch-concurrency` keeps working; `show` and
  `status` name the limit and count.
- `go test -race` on the changed packages; `go test ./conformance/...`;
  `scripts/check.sh`.
- Manual: two runs in different basedirs sharing a global `total = 1`; `rotari show` names the limit while the second waits; `kill -9` of
  one coordinator keeps its job counted until it finishes or `unlock`.
