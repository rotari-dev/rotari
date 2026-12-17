# Plan: Concurrency Limits Shared Across Runs

Created: 2026-12-17
Status: Design decided on 2026-12-18; implementation not started.

## Purpose and scope

A user's agent loop on Slurm keeps two rules: at most 50 jobs at once in
all, and at most 10 per idea (each job carries a tag such as `idea=foo`). It
starts several runs at once, so today it counts `squeue` before every
submission: `--batch-concurrency`, `--<executor>-concurrency`, and
`--array-concurrency` bound only the jobs of one run.

This plan adds limits that runs share, whatever their project, at two
levels:

- **global**, defined in the global config and counted across every
  basedir that uses the same masterdir;
- **basedir**, defined in a basedir's config and counted across that
  basedir's runs.

Each level can limit all running jobs (`concurrency`) and the running jobs
per value of a tag key (`idea = 10`: each idea gets ten). A job starts only
when every limit that applies to it has room.

### Decision history

The requester compared three designs on 2026-12-17: (a) per-tag limits in
the basedir config, counted in the basedir; (b) the
[named pools plan](../2026-11-19-cross-basedir-concurrency-pools/plan.md),
where a run joins one pool; (c) (a)'s per-tag counting, defined in the
global config and counted across the masterdir. On 2026-12-18 they chose
(c) and asked that a basedir be able to set its own limits too. Pools
cannot express "50 in all and 10 per idea" at once, since a run joins one
pool; they are superseded. Decisions of the pools plan that still apply are
kept below (arrays one by one, lock self-test, cancel while waiting).

### Non-goals

- Priorities or fairness between runs. Order among held jobs is best-effort.
- Changing what the per-run `--*-concurrency` options mean.
- Limits per executor, per project, or for one tag value (`idea=foo = 3`).
- Counting jobs that rotari did not submit (other users, plain `sbatch`).

## Decisions

1. **Where limits are defined.** The same section in two files:

   ```toml
   # $XDG_CONFIG_HOME/rotari/config.toml (global): every basedir of the masterdir
   [limits]
   concurrency = 50          # all running jobs

   [limits.tag-concurrency]
   idea = 10                 # running jobs per value of tag "idea"
   ```

   ```toml
   # <basedir>/config.toml: this basedir's runs only
   [limits]
   concurrency = 20
   ```

   The run reads each file directly, not the merged config, so `--config`
   (which replaces every layer) cannot skip the global limits. A `[limits]`
   section in a workspace or project config, or in a file named with
   `--config`, is an error for `run` and `retry` that names the file and
   says where limits belong. Values must be positive integers; tag keys
   follow tag-key rules (`model.ParseTag`). There are no command-line
   options or environment variables for them. `rotari config` documents the
   section in its template.
2. **Read at run start.** A run reads both levels when it starts, records
   them in its run context (next to `Concurrency`), and keeps them; editing
   a file affects runs started afterwards. Lowering a limit never stops
   running jobs.
3. **What counts.** An attempt that rotari has submitted or is submitting
   and that has not ended, on any executor (the same notion
   `--batch-concurrency` counts). For Slurm this includes jobs the scheduler
   still holds as PENDING, like counting `squeue`. A run registers its
   attempts at a level when that level had limits at the run's start, so
   every run counted by a limit is also subject to it. Runs started before a
   limit was added, and runs of older rotari versions, are not counted;
   the release note says so. Tags are those recorded in the run's job spec;
   `change --tag` on the queue does not affect an active run.
4. **Record.** Each level keeps one file per counted attempt under a
   `limits/` directory: `<masterdir>/limits/` for the global level and
   `<basedir>/limits/` for the basedir level. An entry holds the basedir,
   project, run, job, attempt directory, tags, executor, coordinator host,
   and time; its file name is derived from a hash of the identity, never
   from the IDs as path elements. The record is bookkeeping only, never
   authority for job state; an unreadable entry is an error for the
   dispatcher, never a reason to run unlimited.
5. **Atomic.** Checking and registering happen under a short exclusive lock
   on each level's `limits/lock`, taken global first, then basedir, so two
   runs cannot both take the last slot. The lock follows
   `internal/state/lock.go` (`flock`), as the project state lock already
   does. A self-test (lock a probe file through one descriptor; a second
   non-blocking lock must fail with `EWOULDBLOCK`) runs once per run and
   level when limits are configured; a failing test or an unexpected `flock`
   error fails the run instead of running unlimited. Coordinators on
   several hosts need a file system whose locks are coherent across hosts
   (NFS with `local_lock=none`, Lustre mounted with `flock`); the docs say
   so.
6. **Release and a crashed coordinator.** The dispatcher removes an entry
   when the attempt's result is recorded, on every exit path. A crashed
   coordinator's entries stay counted, because its Slurm jobs keep running.
   When a limit is full, the lock holder first prunes entries whose attempt
   wrote a terminal status, whose run has a summary, or whose run directory
   is gone; `rotari unlock` of a run removes its entries at both levels.
7. **Holding.** A job held by a shared limit is skipped where the
   dispatcher picks the next job (`lane.next`), as per-array limits are, so
   it neither takes a lane slot nor blocks jobs the limit does not apply to.
   Held jobs are rechecked periodically (with jitter), since other runs free
   slots. A cancel reaching a held job records it cancelled at once.
8. **Arrays.** Tasks of a run with shared limits are submitted one by one,
   not as a native array, so each counts (pools plan, risk 1, decided option
   c). The docs mention the extra scheduler load.
9. **Visibility.**
   - Wait reasons `global concurrency limit (n/N)`, `basedir concurrency
     limit (n/N)`, `global tag limit idea=foo (n/N)`, and `basedir tag limit
     idea=foo (n/N)` in `show`, queue views, the Web UI, and JSON. Views read
     the record without locking it and name a shared limit only when the run
     has it and the count is at it; an unreadable record falls back to the
     existing reasons instead of failing the view.
   - `rotari status` prints a `Limits:` section with each level's limits and
     current counts (tag values with running jobs), and `status --json` adds
     a `limits` object, so a loop can read the counts instead of `squeue`.

## Implementation approach

1. **Config and record** (`internal/limits`, no CLI, Web, or executor
   knowledge): parse and validate `[limits]` from the global and basedir
   files; reject it in other scopes; register, release, count, prune, lock
   self-test.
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
limits through `internal/projectrun`, so no interface needs a new flag.

## Tests and validation for completion

- Unit tests: parsing and scope rejection; atomic acquisition across
  goroutines and processes; release; pruning; lock self-test failure; the
  gate holding only jobs a full limit applies to.
- Conformance: two runs in different basedirs never exceed a global limit;
  two runs in one basedir never exceed its limit; a tag value's limit holds
  only that value's jobs and not untagged ones; both levels apply together;
  a held job can be cancelled; `--config` does not bypass the global limits;
  `[limits]` in a project config is an error; `show` and `status` name the
  limit and count.
- `go test -race` on the changed packages; `go test ./conformance/...`;
  `scripts/check.sh`.
- Manual: two runs in different basedirs sharing a global `concurrency =
  1`; `rotari show` names the limit while the second waits; `kill -9` of
  one coordinator keeps its job counted until it finishes or `unlock`.
