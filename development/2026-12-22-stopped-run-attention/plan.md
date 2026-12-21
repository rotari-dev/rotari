# Plan: Keep runs whose coordinator stopped in view until they are settled

Created: 2026-12-22 (before implementation)

Status: phases 1 and 2 implemented (see the [work log](work-log.md); phase 2
differs from its text below as the log records). The user accepted the
recommendations for D1–D4 on 2026-12-22. Phase 3 remains.

Follows the [coordinator handover plan](../2026-12-19-coordinator-adoption/plan.md)
and the [notification delivery plan](../2026-12-15-notification-delivery/plan.md).
Addresses the first item of the 2026-12-22 agent feedback in
[ISSUES.md](../ISSUES.md) ("A run whose coordinator died, and that was
released, sits as `incomplete`…").

## What happened

The agent reported that eight jobs went unnoticed for two days because their
runs showed only `incomplete`. The run directories on this host (read without
changing them) show a different sequence:

1. On 2026-12-19, every coordinator on the login host stopped twice at once,
   with no recorded stop reason. Readers removed the stale locks in bulk at
   08:54 and 19:39 UTC (`stale_lock_removed.json`, reader `lineage`).
2. Each run stayed **`interrupted`**, not `incomplete`. A `run.interrupted`
   notice went out once per run (for example at 04:39 JST on 12-20, through
   the user's run-end command). `runs` showed `interrupted` with the
   `continue --dry-run` hint.
3. The eight runs the agent recovered (rep-e707/708/718/719/721,
   c1-var-e703, cap-e715/716) were released by `unlock --assume-stopped` at
   23:38 UTC on 12-20, about 28 hours later. They became `incomplete` only
   then, and a retry followed at once.
4. **Several runs from the same batch are still interrupted now**, with
   unfinished jobs and no later run: cap-e685, cap-e697, cap-e698,
   cap-e699, cap-e714 (and older ones such as x2-selfdiag, zoo-fid,
   se-multichannel). Whether these were abandoned on purpose is not
   recorded anywhere.

So the gap is not mainly the `incomplete` label. Three things let the runs
sit:

- **A. The notice is given once, and only the project at hand warns
  afterwards.** This workflow makes one project per experiment (`cap-e714`,
  `rep-e721`, …). MCP and `run` warn about interrupted runs of the project
  being used (`TestMCPWarnsAndExplainsCoordinatorInterruption`), so after
  the single notice, work on the next experiment never mentions them.
- **B. Release needed `--assume-stopped` every time.** All 39 releases
  recorded since 12-14 used it. Of the 458 executions they recorded, 423 are
  `unknown` only because `squeue` answered `slurm_load_jobs error: Invalid
  job id specified` (exit 1). The rest are 15 Slurm attempts without a
  readable `job.json`, and 20 in the c1-capacity runs, unknown for
  inventory reasons (carried jobs with local execution records, a
  directory outside the inventory). Those are outside this plan. The recovery probe
  ([internal/executor/execution_probe.go](../../internal/executor/execution_probe.go)
  `scheduler`) treats that as a failed queue query, so a terminal `sacct`
  record cannot make the job `stopped`. The polling code already reads the
  same message as "left the queue"
  (`TestSlurmJobStateReadsInvalidJobIDAsLeftQueue`). This is a bug: the
  attestation became routine, which removes the safety it exists for, and
  each recovery needed an extra deliberate step.
- **C. A released run looks settled.** After release, `runs` shows
  `incomplete` and `-` for STARTED. It shows no unfinished-job count and
  doesn't say whether a later run retried it. `--filter-incomplete` finds
  such runs, but nothing shows which of them still have work outstanding.

The agent's reading of point C is understandable: by the time it looked,
the runs it had released were the ones in view.

## Goal

Until someone continues, releases, or deletes a run whose coordinator
stopped, an agent working anywhere in the same state directory is told about
it on each relevant call. Releasing it should not need an attestation when
the scheduler can answer. A released run with unfinished jobs should say so.

## Non-goals

- No automatic `continue` or retry. DUR-4 stays: coordinators are not
  restarted automatically.
- No change to what `unlock` refuses when evidence is genuinely unknown or
  active (SAFE-13, SAFE-16).
- Finding why the coordinators stopped on 12-19 belongs elsewhere: no stop
  reason was recorded. Record it in ISSUES.md if the user wants it pursued.

## Phases

### Phase 1 — Recovery probe reads a purged Slurm job as gone (bug fix, B)

Share the squeue classification between polling (`slurmJobState`) and the
recovery probe, so that `Invalid job id specified` counts as "not in the
queue" and every other squeue failure stays a failure. A terminal `sacct`
record then makes the execution `stopped`. Check whether the PBS, SGE, and
LSF probes have the same gap with their own "unknown job" answers, and
whether the probe treats one array task the same way.

Tests: a unit table like the polling one for the probe, and a conformance
case in the `unlock` execution-evidence tests (SAFE-16) where squeue answers
"Invalid job id" and sacct says `COMPLETED`: release is allowed without
`--assume-stopped`. Per the bug-fix skill, reproduce first with a copy of
one real project (cap-e715's old run).

### Phase 2 — State-directory-wide attention for stopped runs (A)

Add one shared finder, `stoppedruns.List(baseDir)` (package name to be
settled), that returns the **interrupted** runs of every project in the state
directory. For each run it gives the project, the run ID, when the
coordinator stopped (or the lock was found stale), its unfinished job count
from the existing cheap scan (`scanInterruptedRunJobs`, no executor probes,
as `TestInterruptedListingsDoNotProbeExecutions` requires), and the
`continue --dry-run` hint. It reuses `project.Inspect`, so a reader still
removes a stale lock once (SAFE-11).

Surface it:

- **MCP (both profiles):** every tool response that names a state directory
  carries `attention.interrupted_runs`, with the oldest 5 and a total count,
  and one text line. The agent reads tool responses, and never the Web UI, so this is
  where it is seen. Responses for the run itself keep
  their current detailed warning.
- **CLI:** `status` without a project, and `runs` and `jobs`, print one
  line under their tables: `3 interrupted runs in this state directory have
  unfinished jobs: cap-e714 (2), … Preview recovery with: rotari continue
  … --dry-run`. `run`, `retry`, and `add` print the same line to stderr when
  another project has such a run (D2).
- **Web:** the home page already lists interrupted runs; check that it
  covers every project in the state directory, and add the count to the
  header if not.
- **Python client:** expose the same `attention` field where it returns the
  MCP or Web JSON.

The attention ends when the run is continued, released, or deleted.
Releasing is how one says "abandoned on purpose", so no separate dismiss
command (D3).

### Phase 3 — A released run says what is left (C)

Keep the lifecycle value `incomplete` (it is a filter value and a JSON
field). Add, in `runs`, `status --json`, `show -r`, the Web run list and the
Python client:

- `unfinished_jobs`: jobs without a final result in the run, from the same
  scan as phase 2.
- `released_at` (and `assume_stopped`) from `context.recovery`.
- `retried_by`: the later run IDs whose source or carried results come from
  this run, if the run records make that cheap to find (D4).
- STARTED from the run's own records (the run ID's time or
  `context.json`), not `-`.

The human `runs` table shows, for example, `incomplete (released, 1
unfinished)` or `incomplete (released, retried by 20261220-233942-06ffede8)`.

## Decisions for the user

- **D1. Scope of the attention.** Recommended: the whole state directory,
  since this workflow uses one project per experiment. The alternative is
  every registered state directory, which costs a scan of all of them per
  call (56 are registered here, several on NFS).
- **D2. Where the CLI shows it.** Recommended: `status`, `runs`, and
  `jobs` always, and `run`/`retry`/`add` only on stderr. A stricter option
  is to have `run` refuse unless `--ignore-interrupted` is given; that
  conflicts with "unrelated new runs do not require recovering it first"
  (OPERATIONS.md), so not recommended.
- **D3. Dismissing.** Recommended: no new command, since `unlock` release
  (or `delete`) ends the attention. After phase 1, releasing a run whose
  Slurm jobs ended needs no attestation.
- **D4. `retried_by`.** Include it only if run sources record the origin
  run cheaply. Otherwise show just the unfinished count, and leave
  `retried_by` for later.

Also: should a reminder notice be sent again (for example daily) while a run
stays interrupted? Not recommended for now. Phase 2 reaches the agent on its
next call without adding notices.

## Contracts and documentation

- SAFE-16 (phase 1): name the purged-job case explicitly.
- A new DUR or CLI rule for the state-directory attention (phase 2), with
  conformance through `rotari` and MCP.
- The `runs` lifecycle rule in
  [contracts/03-server-and-command-interfaces.md](../../contracts/03-server-and-command-interfaces.md)
  for the added fields (phase 3).
- docs: OPERATIONS.md (recovery, "unknown" execution evidence), INSPECT.md
  (`runs`, `status`), MCP docs, and a release note fragment per phase.

## Validation

- Phase 1: reproduce on a copy of cap-e715 with the current build (unlock
  preview says `execution_unknown`), then after the fix (allowed, `stopped`
  from accounting). Repeat with squeue failing for another reason (still
  `unknown`).
- Phase 2: conformance with two projects in one state directory, one
  interrupted. An MCP call and `status` on the other project report it; after
  `unlock` or `continue` they don't. Check the cost on a state directory
  like `se-iterative-refine/.rotari-mcp` (about 30 projects on NFS).
- Phase 3: conformance for `runs` / `status --json` / Web on a released run
  with one unfinished job.
- `scripts/check.sh` before each commit.
