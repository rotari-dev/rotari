# Plan: Concurrency Limits Shared by a Basedir's Runs

Created: 2026-12-17
Status: On hold. The requester has not yet chosen between this design, the
[named pools plan](../2026-11-19-cross-basedir-concurrency-pools/plan.md), and
a combination (the per-tag limits below, defined in the global config and
counted across every basedir of the masterdir). Implementation has not
started.

## Purpose and scope

A user's agent loop on Slurm keeps two rules: at most 50 jobs at once in
all, and at most 10 per idea (each job carries a tag such as `idea=foo`). It
starts several runs at once, so today it counts `squeue` before every
submission: `--batch-concurrency`, `--<executor>-concurrency`, and
`--array-concurrency` bound only the jobs of one run.

This plan adds two limits that every run in a basedir shares, whatever its
project:

- a limit on all running jobs of the basedir;
- a limit per value of a tag key (`idea = 10`: each idea gets ten).

It is an alternative to the never-implemented
[named pools plan](../2026-11-19-cross-basedir-concurrency-pools/plan.md) and
keeps that plan's requester decisions that still apply (below).

### Choosing between this plan and the pools plan

| | This plan | Pools plan |
|---|---|---|
| "50 in all, 10 per idea" | `concurrency = 50` and `idea = 10`; a new idea value gets 10 without new config | A run joins one pool, so per-idea limits need a pool per idea defined in advance, and cannot apply together with the overall limit |
| Unit | Each job, by its tags; one run may mix ideas | Each run |
| Shared by | Runs in one basedir, any project | Runs in every basedir using the masterdir on one host |
| Coordinator crash | Its jobs stay counted until their attempts finish or `rotari unlock` | The kernel frees its slots at once, though its Slurm jobs may still run |
| Defined in | The basedir config | The global config `[pools]` |

The deciding fact is whether the loop uses one basedir or several. A
combination is also possible: this plan's per-tag counting, defined in the
global config and shared by every basedir of the masterdir.

### Non-goals

- Sharing a limit across basedirs (the pools plan's scope), unless the
  combination above is chosen.
- Priorities or fairness between runs. Order among held jobs is best-effort.
- Changing what the per-run `--*-concurrency` options mean.

## Decisions

1. **Defined once, in the basedir config.** The limits live only in the
   basedir's config file, so every run in the basedir uses the same numbers
   (pools plan, decision 2 and risk 6):

   ```toml
   [limits]
   concurrency = 50          # all running jobs in this basedir

   [limits.tag-concurrency]
   idea = 10                 # running jobs per value of tag "idea"
   ```

   A `[limits]` section in the global, workspace, or project config, or in a
   file named with `--config`, is an error for `run` and `retry` that names
   the file. Values must be positive integers; tag keys follow tag-key rules.
   There are no command-line options or environment variables for them.
   `rotari config` documents the section in its template.
2. **Read at run start.** A run reads the limits when it starts and keeps
   them; editing the file affects runs started afterwards. Lowering a limit
   never stops running jobs.
3. **What counts.** An attempt that rotari has submitted or is submitting
   and that has not ended, on any executor, from every run in the basedir
   (the same notion `--batch-concurrency` counts). For Slurm this includes
   jobs the scheduler still holds as PENDING, like counting `squeue`. Every
   run registers its attempts, including runs in a basedir without limits,
   so limits added later see them. Runs of older rotari versions are not
   counted. Tags are those recorded in the run's job spec; `change --tag` on
   the queue does not affect an active run.
4. **Atomic.** Checking and taking a slot happen under a short basedir lock,
   so two runs cannot both take the last one. A lock self-test (lock a probe
   file through one descriptor; a second non-blocking lock must fail with
   `EWOULDBLOCK`) runs once per run when limits are configured; a failing
   test or an unexpected `flock` error fails the run instead of running
   unlimited (pools plan, "Lock capability checks"). The record is
   bookkeeping only, never authority for job state; an unreadable record is
   an error for the dispatcher.
5. **A crashed coordinator.** Its entries stay counted, because its Slurm
   jobs keep running. When a slot is needed and the limit is reached, entries
   whose attempt already wrote a finished status are pruned, whatever the
   coordinator's state; the rest are freed by `rotari unlock` of that run.
   (This deliberately differs from the pools plan's kernel-released slots,
   which would undercount orphaned scheduler jobs.)
6. **Holding.** A job held by a shared limit is skipped where the dispatcher
   picks the next job, as per-array limits are, so it neither takes a lane
   slot nor blocks jobs the limit does not apply to (pools plan, risk 3).
   Held jobs are rechecked periodically, since other runs free slots. A
   cancel reaching a held job records it cancelled at once (risk 4).
7. **Arrays.** Tasks a shared limit applies to are submitted one by one, not
   as a native array, so each counts (pools plan, risk 1, decided option c).
   Document the extra scheduler load.
8. **Visibility.** Wait reasons `basedir concurrency limit (n/N)` and
   `tag concurrency limit KEY=VALUE (n/N)` in `show`, queue views, and the Web
   UI. Views read the record without locking it and claim a shared limit only
   when the run has that limit and the count is at it; an unreadable record
   falls back to the existing reasons instead of failing the view.

## Implementation approach

- Config: parse and validate `[limits]` from the basedir config only; reject
  it elsewhere; record the run's limits in its settings.
- A record package under the basedir state (no CLI, Web, or executor
  knowledge): register, release, count, prune, lock self-test.
- Dispatcher: hold, recheck, release on every exit path, cancel while held,
  one-by-one array tasks; wired in by `internal/projectrun`.
- Views: wait reasons in `internal/runview/wait.go`.
- Docs: `docs/CONFIGURATION.md`, `docs/EXECUTORS.md` ("Concurrency and
  scheduler load"), `docs/ARCHITECTURE.md`, contracts and status table,
  release note fragment.

## Tests and validation for completion

- Unit tests: atomic acquisition across goroutines and processes, release,
  pruning of finished attempts, lock self-test failure, config rejection.
- Conformance: two runs in one basedir never exceed the basedir limit or a
  tag value's limit; a job without the tag is not held; a held job can be
  cancelled; a `[limits]` section outside the basedir config is an error.
- `go test -race` on the changed packages; `go test ./conformance/...`;
  `scripts/check.sh`.
- Manual: two runs sharing `concurrency = 1`; `rotari show` names the limit
  while the second waits.
