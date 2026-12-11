# Plan: Concurrent Runs in One Project

Created: 2026-12-11 (before implementation)
Status: Implementation in progress. Active-run job admission is deferred
and requires a separate confirmation from the user before implementation.

## Purpose and history

Allow a project to group experiments on one subject without also limiting it
to one execution at a time. The motivating workflow is adding an independent
experiment beside a long run without creating a project such as
`se-iterative-refine-e76`; see
[experiment feedback, item 3](../2026-12-11-experiment-feedback/plan.md).

The restriction predates the October execution-model review: the initial
repository commit, `a6a8c0c7` on 2026-09-19, already describes a project-wide
run lock and clearing the consumed queue at run completion. The
[October 5 plan](../2026-10-05-work-during-runs/plan.md) explains the benefits:
linear result resolution, unambiguous default inspection/control, and a
simple idle/running/interrupted recovery model. The
[October 6 review](../2026-10-06-execution-model-review/plan.md) retained the
queue/run model and treated concurrent coordinators as outside its scope; it
did not establish that immutable run membership requires serial runs.

Queue consumption at start and independent next-queue editing are now
implemented. Preserve those boundaries and allow several fixed-membership
runs, rather than replacing the queue with an open execution session.

## Confirmed decisions

1. **Concurrent starts are ordinary starts.** No permission option or
   confirmation is required merely because another run is active. Correctness
   comes from atomic queue consumption and run-scoped ownership, not opt-in.
2. **An interrupted run does not block unrelated work.** It may remain
   unresolved while another run starts, or while a settled different run is
   used as a retry source. Briefly report its existence and the possibility
   of surviving jobs, without requiring permission to proceed.
3. **Leaving a run interrupted is not recovery.** Do not mark it successful,
   failed, finished, or recovered merely to start another run. Retrying the
   interrupted run itself still requires recovery. Preserve the existing
   settled-source guards for copying/exporting it. Recovery affects its
   target, not running siblings.

The user approved proceeding with this direction and recording a plan, then
explicitly instructed implementation to proceed first and active-run
additions to be confirmed later. Use the interface recommendations below as
the implementation baseline. Surface any additional material UX decisions
rather than silently broadening this scope.

## Scope and invariants

- One shared next-run queue per project; multiple independently owned active,
  interrupted, and finished runs.
- Fixed membership, dependency graph, and run-wide settings in this change.
  Keep the existing run engine and one supervisor per run.
- Keep the short-lived project `state.lock` to serialize queue and shared
  index mutations. It is not the long-lived execution lock being split.
- Keep job/result selection in `jobfilter`, status fallback in `jobstatus`,
  and lifecycle classification in shared project/run services. Do not repair
  only one command's view or decide per-job conditions from run aggregates.
- Each run retains its own context, attempts, results, attachments,
  notifications, heartbeat, resubmit requests, and cancellation state.
- Keep current queue-versus-saved-source semantics. A nonempty queue remains
  the normal source; an explicit saved-run source bypasses that queue.
- This does not isolate code, output paths, or data shared by jobs. It does
  not add a project-wide resource budget or separate agents' queue drafts.
- Do not fold active-run job admission into the implementation by accident.
  Its value and a bounded alternative are discussed below.

### Representative workflow

1. Prepare jobs A and start run A. Its snapshot owns those jobs; the queue
   becomes empty.
2. While A runs, prepare B in the queue and start run B normally. A's
   membership, execution settings, ownership, and results do not change.
3. A and B may finish in either order. Finishing one does not remove the
   other's lock, overwrite its lifecycle, or make it appear ended.
4. If A is interrupted, B continues and a new C may start. A remains visible
   as interrupted, including the possibility of surviving executions.
5. Recover A explicitly before retrying A's work. B and C are unaffected.

## Interface implementation baseline

These are the plan's proposed defaults, not new behavior already
implemented. Make their exact defaults, ambiguous cases, and
machine-readable shapes explicit in contracts and tests.

| Area | Proposed behavior / remaining decision |
| --- | --- |
| `show -p PROJECT` | Show all active runs and the next queue, and surface unresolved interrupted runs. An exact run ID retains a single-run view. Define the JSON shape explicitly rather than making an existing singular field mean several runs. |
| `wait PROJECT` | Snapshot the active run set at invocation; later starts are excluded. Ctrl-C applies to the selected set, not every run subsequently started in the project. Pre-existing interrupted runs are warned about but do not join the active snapshot. With no active run, preserve the existing latest-started run result fallback, including errors for interruption; implicit shell-scoped wait still returns immediately when nothing qualifies. A selected run becoming interrupted must not be reported as successful completion. |
| Control and recovery | An exact run ID targets one run. Infer only an unambiguous target; otherwise list candidates and require selection. `--yes` does not broaden the target. Existing control commands take positional run IDs; do not invent a `cancel --run-id` interface in examples. |
| Default result/reference source | Prefer the newest-by-start-time settled run, fixed when the plan is made; never silently use an unresolved interrupted run. Define deterministic ordering for ties. Preserve explicit origins and queue priority. Existing `--run-id` selects a saved snapshot, not merely a comparison baseline for a nonempty queue; any new baseline selector needs its own design. |
| Queue preparation | Keep one shared queue initially. Concurrent `add` sequences by different agents are not isolated drafts. Make this limitation explicit rather than implying each following `run` owns only its caller's additions. |
| Resource limits | Keep per-run limits initially: two runs with local concurrency 8 can together execute 16 jobs. Project/cross-project resource pools remain separate work. |
| Deletion | Distinguish deleting a finished run beside active siblings, deleting an active/interrupted run, and deleting the whole project. Do not use a blanket project-idle check for every historical edit. Preserve execution-safety checks. |

`check`, project listings, and the Web overview must represent queue readiness
and active/interrupted runs as independent facts, not mutually exclusive
project states. Define "latest started", "latest settled", and "active runs"
separately; the last run to finish must not silently decide all three.

## Implementation approach

### 1. Specify run state, ordering, and compatibility

Use authoritative lifecycle records keyed by run ID in project metadata,
updated under the existing short-lived project state lock. The map contains
unsettled runs and briefly retains finalized runs until ownership cleanup.
Completed runs retain their normal summary/context records. This avoids
duplicating active status in separate per-run records and a second index,
and does not require scanning all history to discover current work.

Use `meta.json` phase `concurrent` as a format discriminator: older project
writers reject the unknown phase instead of treating the project as idle.
Keep that discriminator even when the map is empty or the queue is edited.
An idle legacy project is migrated under the project state lock; live or
interrupted legacy projects must settle first. Verify the fence against a
pre-change binary, not just the new reader.

Long-lived run locks live at `run-locks/<run-id>` within the project, outside
`runs/<run-id>/`: the latter's child names belong to arbitrary job IDs, so a
new coordination filename must not steal a previously valid job name.
Do not infer a non-current run is ended merely because it is not the one
named by project metadata's `LastRunID`.

Inventory the existing project-level `running.lock`, metadata phase and
`LastRunID`, supervisor lease/PID files, and registry keys. Preserve process
identity and live/stopped/unknown assessments; an absent lock or terminal
job record does not by itself prove a coordinator has stopped.

Decide how run ID allocation, supervisor launch, queue planning, acceptance,
and registry publication fit into one recoverable start protocol. Failed
starts must not lose queued jobs, create falsely accepted runs, or restore
old project metadata over a sibling's changes.

Specify legacy readers/writers and migration. Do not migrate a live legacy
run in place. A version bump alone is insufficient if an older writer can
still mutate project metadata without checking it. Prove that incompatible
writers are refused before state mutation, or provide an explicit safe
upgrade boundary. Never silently mix incompatible coordinators.

Keep Web/listing polling proportional to relevant active/recent runs rather
than scanning all historical directories on every refresh.

### 2. Refactor shared readers with existing behavior intact

Introduce the shared run-scoped lifecycle/ownership projections while
retaining legacy reads and the current single-run start restriction.
Inventory direct lock readers as well as consumers of derived run phase:

- `internal/project`: inspection, consistency, run phase, overview, edit
  guards, recovery assessment/repair.
- `internal/resolve`, `internal/state/run_order.go`, `internal/joblist`,
  `internal/runlist`, `internal/runview`, `internal/runwatch`: active
  candidates, source selection, ordering, client status, and wait readiness.
- CLI `show`, `info`, `check`, `wait`, control, failure/retry hints, and
  `bug-report`.
- Web loaders/models, project live data/revisions, history search timestamp
  fallback, terminal project summaries, counters, and runner banners.
- MCP overview, exact-run summary/wait/control/recovery and Python's CLI
  delegation, object methods, generated metadata, and fixtures.
- Attachment legacy fallback and diagnostic collection of lock/server
  evidence.

Singular responses about an explicitly selected run should remain singular.
Do not change them merely because projects can contain multiple active runs.

### 3. Separate lifecycle, supervisor ownership, and control

Move long-lived ownership, supervisor lease/registration, cancellation, and
completion cleanup to the run boundary. A supervisor still accepts one run;
project-wide supervisor exclusivity is what changes. Keep startup-pipe
acceptance and all published run identities consistent.

Change `projectrun` begin/execute/finalize, `supervisor` preparation, and
job control/resubmit together. Cleanup removes only its own records, and
finishing/cancelling one run never changes another's lifecycle or dispatch.
Preserve the current ownership-mismatch rejection; current finalization
already refuses a foreign run lock rather than silently overwriting it.

Queue consumption stays atomic under the project state lock. Two starts
must not execute the same consumed queue snapshot through a race. Re-plan
against the state actually acquired, preserving explicit saved-source and
empty-queue semantics; do not equate this with rejecting every intentional
repeat of a saved run. Specify and test the resulting source of a competing
start rather than promising a blanket duplicate-invocation prohibition.

Recovery of one interrupted run validates and updates that run. Preserve
queue changes and siblings accepted while recovery is assessing executions.
An interrupted run left alone must remain discoverable after newer runs
start and finish.

### 4. Apply the agreed selectors and interfaces

Implement the confirmed interface table through shared services, including
ambiguity when two active runs reuse a job ID/name or a run name.
Update CLI, server acceptance, Web/API, MCP, Python, static Web projections,
notifications, and diagnostics consistently.

Do not expose concurrent starts publicly until every reader and control
path can represent them. This sequencing is not a user-facing permission
flag; the delivered feature allows ordinary concurrent starts.

### 5. Contracts, documentation, and validation

Update the current one-active-run promise (CORE-5), queue/view promises
(CORE-3/4), safety/recovery/deletion rules, selectors, coordinator identity,
control/resubmit, notifications, and Web/API shapes. Review SAFE, RES, COORD,
CAN, NOT, CLI, and WEB notes against the inventory, keep existing contract
IDs where the promise evolves, and add IDs for genuinely new promises.
Keep `contracts/README.md` and conformance `covers` declarations in sync.

Update CONCEPTS, RUNNING, RECOVERING, FAQ, ARCHITECTURE, agent guidance, and
client documentation as applicable. Generate CLI/Python references from
their sources. Do not document the new behavior as shipped before it is.

Required focused tests and binary/Web conformance cases:

- Two runs, both finish orders, independent results/context/concurrency.
- Cancel and resubmit one run while the sibling continues.
- Interrupt A, keep B running, start C without permission, and recover A
  without altering B, C, or the next queue. Refuse retry from unrecovered A.
- Competing queue starts, failed acceptance/rollback, and crashes at each
  durable start boundary. No lost queue or false acceptance.
- Same run names and reused job IDs; require exact targets when ambiguous.
- Wait selects A/B, excludes later C, and cancellation affects only its
  selected set; interrupted and empty selections have explicit outcomes.
- Queue/run views, latest-started versus latest-settled defaults, retry
  sources, and deletion beside active runs.
- Plain jobs, arrays/tasks, matrices, per-job filtering, carried results,
  older attempts, and cross-project operations retain their existing rules.
- Legacy idle state, refused live migration, incompatible old writers,
  mixed client versions, and index reconstruction.

Run the smallest matching tests with `-v`, affected packages, conformance,
changed-file pre-commit hooks, and then the full `scripts/check.sh` once.
Record implementation commits with their actual timestamps and validation
in this directory's work log when implementation begins.

## Active-run additions: a separate design discussion

Adding jobs to the current run is useful when work belongs to the same
workflow: for example, adding evaluation E with a dependency on training T
while T is still running. E should share that run's dependency handling,
resource limits, history, and cancellation. An independent experiment beside
T instead benefits from its own run and settings. Neither feature is a
complete substitute for the other.

Admission does **not** inherently require removing the next queue, opening
empty sessions, or adding a mandatory seal command. A bounded candidate is:

- Ordinary `add` continues to edit the next queue. A distinct explicit
  operation names the exact active run; its spelling is not decided.
- Admit a complete batch of new jobs atomically while the run still accepts
  work. Existing jobs, dependencies, and group membership are not edited.
- New dependencies may reference existing members or the same admitted
  batch, with normal validation. A future addition cannot be an unresolved
  forward dependency. Whole new arrays/matrices need explicit coverage.
- Keep the original run context and resource limits, with existing per-job
  overrides only. Record admission time, source, IDs, and definitions.
- The run still ends naturally when its work finishes. Admission and the
  decision to end/cancel must have an authoritative ordering: an accepted
  batch belongs to the run; a losing request reports that it was not
  accepted. Never silently redirect it to the queue or a different run.
- Once ending, ended, interrupted, or cancelling, do not reopen the run for
  new membership. Use a new run instead.
- A `wait` already following that run also waits for subsequently accepted
  jobs. Progress totals can grow, and whole-run cancellation includes every
  accepted job. These user-visible changes require confirmation.

This preserves a finite batch after completion, but changes the current
start-time membership snapshot into initial membership plus auditable
additions. Accepted work must survive a coordinator crash as inspectable,
recoverable membership. Use durable request identities and lookup for an
unknown acknowledgement; a timeout must not encourage duplicate submission.
Define the final snapshot used by retry/copy and every live view.

There is relevant prior art, not an existing admission implementation:
`run.ExecuteJobs` builds its membership and totals at entry, and its loop
ends when no execution or retry delay remains. `ResubmitRequest` carries
existing job IDs, not new definitions; unknown members are skipped.
`projectrun` already polls run-scoped resubmit requests and rejects requests
left at the end. Reuse appropriate protocol/engine patterns, not the
resubmit payload or its eligibility rules.

**Recommendation:** implement concurrent fixed-membership runs first.
Keep bounded active-run admission as a separate candidate, not a rejected
idea and not an approved extra requirement of this change. Unlike the
[October proposal](../2026-10-06-active-run-additions/plan.md), this candidate
does not assume queue retirement or an indefinitely open run.

## Current validation and remaining work

The shared state foundation and run-scoped lifecycle/control are implemented
in the isolated development workspace, not integrated into local `main`.
Focused tests cover both finish orders, failed-start rollback, independent
cancellation, recovery beside a live sibling, source safety, and independent
supervisor leases and registry records. The eight affected core packages
pass; focused concurrency scenarios also pass with the race detector.

Shared reader and CLI migration is also locally implemented: active candidate
selection, project show/wait/check and listings, notifications, diagnostics,
interrupted-source notices, and settled-history deletion beside open siblings.
The complete CLI package passes, as do the affected shared packages and
focused reader race checks. Legacy ownership cleanup and cancellation remain
covered by their existing tests.

The public-interface audit is not complete. Web/API projections, MCP and
Python surfaces, contracts, documentation, and binary/browser conformance
still need implementation or validation. Do not treat the feature as shipped.
Active-run admission remains outside this implementation.
On 2026-12-11 the current single-run restriction, queue edits beside a run,
and separate next-queue display passed their focused coordination tests.
The existing engine resubmit/dependency test and end-of-run request rejection
test also passed. These establish the current baseline, not concurrent starts
or new-job admission.

Next: complete the remaining interface projections and cross-interface tests,
then verify the migration fence with the old binary and run the full checks.
Ask the user separately before pursuing bounded active-run additions; do not
implement them as part of this work.
