# Plan: Continue an Interrupted Run (Coordinator Handover)

Created: 2026-12-19 (before implementation)

Status: active. `continue` is implemented for CLI, MCP, Web, and Python, including
local and scheduler reattachment, environment checks, generation-scoped
notifications, and rollback. The §8 coordinator history display remains
open: only the latest `context.recovery` is stored. Active SSH reattachment
is deferred to phase 7; uncertain work is refused (D3). ADOPT-4 and ADOPT-5
conformance coverage remains partial.
Remaining: coordinator history in status views, active SSH reattachment, and the rest of the ADOPT-4 and ADOPT-5 conformance cases.

Interrupted-run notices show how to preview and continue the same run
before suggesting release (DUR-13). Registered IDs in the path-free MCP
and `unlock` examples resolve outside the original workspace (SEL-1).
The login-node guidance in §9 is in Getting Started and Executors.
Regression tests cover a takeover not ending a running attempt's wall-time
measurement (CLI-45) and a change to the run lock's host not superseding a
live coordinator of the same generation (ADOPT-4).

See the [work log](work-log.md) for implementation and validation.

This plan supersedes the deferred
[supervisor restart plan](../2026-10-09-supervisor-restart/plan.md). It reuses
that plan's outline and replaces its open decisions with recommendations.

## Why

Rotari keeps one coordinator per run, normally on a login node, and has no
resident service. That is the usual HPC model (Nextflow and Snakemake work
the same way), and "no service to operate" is one of rotari's selling points
([tool comparison](../../docs/TOOL_COMPARISON.md)). The model is not the
obstacle. The obstacle is what losing a coordinator costs today:

- The run stops dispatching. Jobs that were never submitted wait until
  someone notices
  ([dead coordinator plan](../2026-12-14-coordinator-death/plan.md): 7 jobs
  were left unsubmitted when a Slurm allocation ended).
- Scheduler jobs keep running, but nothing judges their outputs or decides
  their retries. E-669 lost its coordinator with no recorded reason (likely
  SIGKILL or a lost host). Three Slurm jobs finished afterwards and, until
  RUN-46, showed as failed, putting about 7 GPU hours at risk
  ([agent feedback plan](../2026-12-19-agent-feedback-lineage/plan.md)).
- The only recovery is `unlock`, and `unlock` refuses while any job is still
  active (SAFE-16). After it, `retry --run-id` makes a new run (RUN-12). The
  user must wait for every live job to finish before rerunning a single
  failed one.

Users read this as "a login-node reboot, an OOM killer, or a logout policy
can wreck my run, so I need tmux and vigilance". The goal is to make losing
the coordinator cheap: a new coordinator takes over the same run, reconnects
to its live jobs without resubmitting them, imports what finished in between,
and continues.

## Goal

```text
$ rotari show
run 20261218-201006-62189ba7  interrupted (coordinator on login1 stopped 12:29)
  3 running in Slurm, 2 finished since, 7 not submitted
  continue it: rotari continue --run-id 20261218-201006-62189ba7
$ rotari continue --run-id 20261218-201006-62189ba7 --dry-run
  keep     12 results already recorded
  import    2 attempts that finished without a coordinator (judge outputs, decide retries)
  monitor   3 running Slurm jobs (12345, 12346, 12347) without resubmitting them
  dispatch  7 jobs never submitted, when their dependencies allow
$ rotari continue --run-id 20261218-201006-62189ba7 --async
```

The run keeps its ID, directory, attempt numbering, retry budgets, limits,
and notifications. Continuing is always an explicit operator action. Rotari
does not restart coordinators by itself.

## Findings (read 2026-12-19 at `9eedc6d3`; confirm before implementing)

### What a run already keeps on disk

- `Begin` writes `context.json` and `commands.json`, then the accepted plan
  (`accepted_plan.json`: queue, executed job IDs, carried results and
  origins, shared limits), then `resubmit_options.json`. It takes the run
  lock, then the metadata, and empties the queue last
  ([lifecycle.go](../../internal/projectrun/lifecycle.go) `Begin`;
  [accepted.go](../../internal/projectrun/accepted.go)). `Execute` already
  runs the accepted plan instead of planning again, and refuses a run
  without one.
- `context.json` records the cwd, config sources and snapshots, the
  environment mode with passed and set names (`model.RunEnvironment`), the
  concurrency limits (`model.RunConcurrency`), and the coordinator identity
  (`model.RunCoordinator`: host, PID, PID namespace, process start, binary,
  enclosing scheduler job, stop record) ([model.go](../../internal/model/model.go)).
- Attempt IDs carry the attempt number (`att_RUN-JOB-N`,
  `state.MakeAttemptID`). Every backend writes the attempt's `command.json`
  before launching. Wrappers write `status.json` when they start and when
  they finish ([wrapper.go](../../internal/executor/wrapper.go)).
- Scheduler backends record the native ID in `job.json` after the submit
  command returns. Native arrays (Slurm, PBS, LSF) record each task's ID.
  Local jobs record host, PID namespace, PID, and process start. SSH jobs
  record a private remote token.
- `project.AssessExecutions` (SAFE-16) already classifies every unit of an
  interrupted run as active, stopped, or unknown, and positively identifies
  never-submitted jobs (`NeverSubmitted`). It does this read-only, within a
  30 s budget ([execution.go](../../internal/project/execution.go),
  [execution_probe.go](../../internal/executor/execution_probe.go)).

### What exists only in the coordinator's memory

| State | Where now | Recoverable from disk? |
|---|---|---|
| Run options not in `context.json`: `Retry`, `RetryOn`/`NoRetryOn`, executor override and options, executor settings, watch dirs, expected writes (`projectrun.Options`, built by `runRequestOptions` in [supervisor/run.go](../../internal/supervisor/run.go)) | the run request | **No.** They must be persisted (phase 1). |
| Environment values of the passed names | read from the coordinator's own environment when each job is prepared ([runner.go](../../internal/projectrun/runner.go)) | **No.** Only names are recorded. See D5. |
| Waiting, ready, and in-flight sets | engine maps in [run/engine.go](../../internal/run/engine.go) | Yes, from results, attempts, and probes. |
| Attempts used per job and attempts started by resubmit requests (`attempts`, `resubmitted`) | engine maps; the retry limit uses `attempts - resubmitted` | Partly. Attempt numbers are on disk; an attempt's origin (retry, resubmit, dependency rerun) is not. |
| Retry delay timers | engine `after(...)` | Partly. Recompute as the failed attempt's finish time plus `RetryDelayFor(used)`. |
| `stopping` / `rerun` maps (a resubmit in progress, dependency reopened) | engine maps | Unknown. Audit in phase 1. |
| Local, executor, total, and tag concurrency counters | [run/limits.go](../../internal/run/limits.go) | Yes, by counting adopted active attempts. Shared-limit entries persist on disk (RUN-39). |
| Timeouts | enforced by the wrapper's watchdog and the scheduler's time limit | Not needed by the coordinator. |

### Executor reattachment today

| Executor | Monitoring | Fresh coordinator can monitor? |
|---|---|---|
| Slurm, PBS, LSF, SGE | `waitForSchedulerResult` polls wrapper `status.json`, then queue, then accounting, by native ID ([scheduler_shared.go](../../internal/executor/scheduler_shared.go)) | **Yes**, given the native ID. This path needs no in-memory handle. |
| local | `Wait` calls `process.Wait()` on the in-memory `*exec.Cmd` ([local.go](../../internal/executor/local.go)) | **Not through `Wait`.** The wrapper still writes `status.json` (DUR-3), and the PID group identity can be probed, so a status-polling monitor on the same host is feasible. |
| SSH | `Wait` needs the in-memory `sshProcesses` entry. The exit code comes from the local `ssh` child ([ssh.go](../../internal/executor/ssh.go)) | **No.** The remote side records no result that a new coordinator can read. |

Control (cancel, suspend, resume) already works from on-disk identity for
the scheduler backends and for local jobs.

### Crash windows

- Scheduler: the scheduler can accept a job before its ID reaches
  `job.json`. The attempt then has `command.json` and a wrapper script but
  no ID. Job names contain the attempt ID
  ([scheduler_shared.go](../../internal/executor/scheduler_shared.go)), so a
  name lookup can find it, but this lookup is not a durable identity.
- Local: the process starts before its PID is written.
- SSH: the child starts before `job.json` is written.

### Post-finish steps that need a coordinator

The coordinator's completion callback
([execute.go](../../internal/projectrun/execute.go)) runs:

- output checks, which write `output_check.json` and can turn exit 0 into
  `missing_written` ([output_check.go](../../internal/projectrun/output_check.go));
- Slurm memory evidence for OOM and exit 137
  ([slurm_memory_completion.go](../../internal/executor/slurm_memory_completion.go));
- the retry decision (`ShouldRetry`);
- dependency release.

Attempts that finish while no coordinator runs skip all four. RUN-46 makes
readers judge their outputs without writing anything; nothing decides their
retries.

### Ownership and finalization

- The run lock records run ID, PID, host, namespace, and start time, with no
  generation ([lock.go](../../internal/state/lock.go)).
- `Finalize` checks under the state lock only that the run lock still
  belongs to the run ID (`verifyRunLock`), not that it belongs to this
  coordinator.
- Readers may remove stale local locks (SAFE-11), so ownership must not
  depend on the lock file alone. `context.json.coordinator` is already the
  durable identity (SAFE-13).

## Design

### 1. Command and flow

`rotari continue [--run-id ID] [--dry-run] [--json] [--assume-stopped]
[--async] [--accept-environment-change]` (the environment flag is subject to D5).

1. Resolve the run as `unlock` does. Without `--run-id`, pick the project's
   single interrupted run, or fail and list the candidates.
2. Assess the run (no writes): ownership gate (§2), execution inventory
   (SAFE-16), reconciliation (§4), environment check (§6). `--dry-run`
   stops here and prints the reconciliation, which `--json` returns as data.
3. Start a fresh one-run supervisor as `run` does (`startSupervisorProcess`: cwd
   and environment inherited, RUN-3). The supervisor takes ownership
   atomically (§3), then runs the same engine with a resume input (§5).
4. Like `run`, `continue` follows progress by default and returns at once with
   `--async`. `rotari wait` follows persisted state, so it keeps working
   across the handover.

### 2. Gate: who may adopt

Reuse the coordinator assessment that `unlock` uses (`project.AssessCoordinator`,
SAFE-13):

- **live:** refuse. This can never be overridden.
- **stopped:** allowed.
- **unknown** (another host, another PID namespace, unreadable): requires
  `--assume-stopped`, the same attestation `unlock` requires.
- **New evidence of a stop:** the coordinator's `context.json` records its
  enclosing scheduler job. If the scheduler reports that job ended, the
  coordinator counts as stopped. This covers the 2026-12-14 case without
  attestation.
- The preview shows the heartbeat age as context, never as proof (NOT-6).

Unlike `unlock`, active executions do not block adoption. They are what gets
adopted. Units the chosen executor scope cannot monitor block it (D2).

### 3. Ownership and fencing

- Add a coordinator generation to the run's ownership record. The original
  coordinator is generation 0. Each adoption increments it and appends the
  previous coordinator, with time, host, and whether ownership was attested,
  to a history in `context.json`.
- Keep the generation and owner identity in a small per-run record, so
  checks don't reread the growing `context.json`. The run lock carries the
  generation too.
- Adoption takes the project state lock, re-runs the gate, and
  compare-and-swaps the generation from the assessed value to the next.
  Concurrent adopters: one wins; the others fail, naming the winner.
- Every coordinator re-checks its generation and identity:
  - immediately before each submission or launch;
  - before writing a result, summary, or finalization (`verifyRunLock`
    then checks the generation, not only the run ID);
  - on each heartbeat.
- A superseded coordinator stops dispatching and stops its heartbeat. It
  writes no summary, does not finalize, keeps its shared-limit entries, and
  exits. It logs the reason and leaves the run's notification state alone.
- The owner record, run lock, and context are separate atomic writes under the
  project state lock. If a later write or coordinator registration fails,
  takeover restores the previous context and lock before restoring ownership.
  If either restore fails, it retains the new owner generation so the old
  coordinator stays fenced, and reports the rollback errors.
- **Residual window:** a coordinator that was frozen (SIGSTOP, an NFS hang)
  between its last check and a submit can submit once more after the
  takeover. Only attested adoption (`--assume-stopped`) can hit this, since
  `stopped` means the process is gone. Document it; scheduler-side fencing
  is out of scope.

### 4. Reconciliation

One table, computed from the SAFE-16 inventory and shared by the preview and
the supervisor:

| Evidence for a job's latest attempt | Action |
|---|---|
| Final result recorded, or carried | keep |
| Stopped, with a terminal `status.json` or scheduler accounting | **import**: run the normal completion callback (output check, Slurm memory evidence, retry decision, dependency release), keeping the attempt's own times |
| Active, with a native ID (scheduler) or a same-host process identity (local) | **monitor** the same attempt (no new attempt), counted in limits |
| Never submitted (positive evidence) | **dispatch** when its dependencies allow, as a normal run would |
| Submission started, no native ID recorded | look up the attempt ID in the scheduler by job name: found means monitor it (and record that the ID came from a lookup); otherwise treat it as uncertain |
| Stopped without any result (killed, no status) | record `unknown` (DUR-12); automatic retry does not treat it as a known failure |
| Unknown (probe failed, accounting expired, unsupported executor) | **uncertain**: see D3 |

Imported results never double-fire. Each step writes its record once, and
the adopter skips attempts that already have their record (for example an
`output_check.json` a dying coordinator managed to write).

### 5. Rebuilding dispatch state with the same engine

There is no separate recovery scheduler. `run.ExecuteJobs` gains a resume input
that a normal run leaves empty:

- results so far, through the same `jobstatus` fallback chain;
- adopted in-flight attempts, each given an executor handle that monitors
  without launching. This is a new `Reattach(attemptDir)` on the executor
  interface. Scheduler backends reuse `waitForSchedulerResult`; local polls
  `status.json` and the recorded process group.
- per job: the next attempt number (the highest number on disk plus one,
  including crash-window directories, so attempt IDs are never reused),
  retries used, and resubmit-started attempts (from the attempt origin
  recorded in phase 1);
- retry due times (finish time plus delay; dispatch at once if past due);
- pending resubmit requests, cancel markers, and a recorded cancel of the
  run (no new dispatch, as a cancelling run behaves).

The engine then runs exactly as for a normal run, including `FinalResult`,
summary, finalization, and finish notifications.

### 6. Options and environment

- **Options:** phase 1 persists the resolved run options in a versioned
  `run_options.json` at `Begin`. The adopter uses the saved options, not the
  adopter's flags or config, so retries, executor settings, and limits stay
  as accepted. A run without the file (started by an older rotari) cannot
  be adopted; the refusal names `unlock` and `retry --run-id` (D6).
- **Environment:** jobs that already started keep the environment they were
  given. Only jobs dispatched after handover read the new coordinator's
  environment.
  That matters on HPC, where `module load` changes `PATH` and
  `LD_LIBRARY_PATH`. See D5 for the recommended fingerprint check. The
  adopter uses the run's recorded environment mode, not its interface's
  default (CLI ALL, MCP NONE).

### 7. Limits, notifications, coordinator list

- **Shared limits (RUN-39):** the adopter takes over the run's existing
  entries for adopted attempts and adds entries for new ones. It never
  releases and re-acquires, so no other run can take the slot in between.
- **Coordinator list (NOT-9):** the adopter lists itself. The superseded
  entry leaves the list without a notice.
- **Notifications:** record `run.continued` once per generation in the Web
  inbox and CLI listing. The NOT-4 `run.interrupted` claim is per generation,
  so a second loss is reported again. Handover notices are not sent to
  Webhooks or the configured command channel. `run.finished` (and its
  `[command]`/webhook) fires once, from whichever coordinator finalizes.
- **Heartbeat** records include the generation; readers ignore a stale one.

### 8. Interfaces

| Interface | Change |
|---|---|
| CLI | `rotari continue` (§1). The DUR-13 stop message, CLI-51 recovery text, `show`/`lineage` hints, and `unlock`'s refusal for active work suggest `continue` first, and `unlock` + `retry` as the alternative. |
| MCP | `rotari_preview_continue` and `rotari_continue` with a revision guard, mirroring `rotari_preview_unlock` and `rotari_unlock` ([server.go](../../internal/mcp/server.go)). |
| Web | The Recover dialog (WEB-25) continues when its preview allows it and offers Release (unlock) otherwise, using the shared preview. Adds `/api/continue`. |
| Python | `client.continue_run(...)` through the generated wrapper ([client.py](../../python/rotari/client.py)). |
| Agent guide | `rotari guide` recovery section: use `rotari continue` first. |
| Status | `show`, `runs`, and `/api/run` show coordinator history (generation, handover time, host, attestation); the run remains `running` throughout. |

### 9. Login-node guidance (documentation)

[EXECUTORS.md](../../docs/EXECUTORS.md) "Where to start a scheduler-backed run"
and [GETTING_STARTED.md](../../docs/GETTING_STARTED.md) (then
`scripts/sync_readme.py`) gain:

- `--async` needs no tmux;
- what can still stop a coordinator: site policies such as systemd's
  `KillUserProcesses` at logout, login-node CPU or time limits, reboots;
- several login nodes behind one hostname: use the coordinator's host
  (shown by `rotari info`) or attest;
- recovery is `rotari continue`.

## Decisions

- **D1. Command name.** Decided: `rotari continue`. It describes the
  operator's intent: keep the interrupted run going under a new coordinator.
  `resume` already means resuming suspended jobs, and the Web "Recover"
  dialog means unlock. `unlock --continue` would overload a command whose
  meaning is "release".
- **D2. Executor scope of the first release.** Recommended: Slurm, PBS,
  LSF, and SGE, plus local jobs when adopting on the coordinator's host and
  in its PID namespace. Active SSH units, or local units on another host,
  refuse adoption and list the units. Stopped units of any executor are
  fine. SSH follows as phase 7 and needs the remote wrapper to record its
  exit status. Alternative: Slurm only first (smaller, covers E-669).
- **D3. Uncertain units.** First-release decision: use the conservative
  alternative and refuse the entire continuation when any execution is
  uncertain; `unlock` plus `retry --run-id` remains the explicit fallback.
  The engine currently cannot keep an uncertain attempt pending while
  independently progressing unrelated work without adding a durable
  re-probe/hold lifecycle. No uncertain attempt is resubmitted. Revisit this
  after the shared re-probe lifecycle is designed and tested.
  Recommended alternative: hold the job and its dependents and
  continue independent work. The adopter keeps polling the attempt's
  `status.json` (the wrapper writes it wherever the job ran) and re-probing.
  The run finishes only when the unit resolves or the user cancels the job.
  Nothing uncertain is resubmitted. Alternative: refuse adoption while any
  unit is uncertain, which is simpler but blocks the common case of one
  expired accounting record.
- **D4. Ownership evidence.** Recommended: the `unlock` gate plus
  "enclosing scheduler job ended" as stopped evidence (§2). Heartbeat age is
  informational. Alternative: the `unlock` gate unchanged.
- **D5. Environment for jobs dispatched after adoption.** Recommended: at
  `Begin`, store a keyed digest per passed name (per-run random key, run
  directory permissions). `continue` compares the new coordinator's values
  and, on a difference, refuses and lists the names (never values). With
  `--accept-environment-change`, it proceeds and records those names in the
  coordinator history. In ALL mode, a documented list of per-shell names
  (`SSH_*`, `TERM`, `SHLVL`, `PWD`, `OLDPWD`, `_`, `TMUX*`, `DISPLAY`,
  `XDG_SESSION_*`, ...) is excluded. Caveat: anyone who can read the run
  directory can brute-force a low-entropy value against its digest.
  Alternatives: persist the values (exact, but writes secrets to a shared
  filesystem); use the new coordinator's environment silently (violates "never
  silently change").
- **D6. Runs from older rotari versions.** Recommended: refuse to continue
  runs without `run_options.json` (or with an unsupported version), and name
  `unlock` + `retry --run-id`. Alternative: continue with current options,
  which silently changes retries and settings.
- **D7. Sync or async.** Recommended: same as `run`, following by default
  and detaching with `--async`. Alternative: always async, since recovery
  is often unattended.
- **D8. Notifications.** Recommended: `run.continued` once per generation and
  a per-generation `run.interrupted` claim (§7). Alternative: no new event.
- **D9. Detecting site kill policies.** Recommended: documentation now.
  Warning at start when logind would kill the coordinator at logout comes
  later, if it can be read reliably without root. Alternative: warn now.
- **D10. Web.** Recommended: in the Recover dialog, offer "Continue this
  run" first when the preview allows it, and Release otherwise.
  Alternative: a separate Continue button on interrupted runs.

## Phases

Each phase lands as its own commit(s) with package tests. The first
user-visible phase (4) adds the release note fragment and conformance.

1. **Persist recovery inputs** (no visible change).
   - Add `run_options.json` (versioned) and environment digests (D5).
   - Record each attempt's origin (first, retry, resubmit, rerun) in its
     attempt record.
   - Write a submission-intent marker before each submit or launch, so the
     crash window can be told apart from "never reached submit".
   - Add the generation field.
   - Audit the engine's `stopping`/`rerun` maps and the resubmit request
     lifecycle for state that phase 3 must rebuild.
2. **Fencing.**
   - Add an ownership record with generation; check it on submit,
     result/summary writes, finalize, and heartbeat; make a superseded
     coordinator exit.
   - Fault-injection tests at each check, using synchronization hooks rather
     than timing.
3. **Resume the engine.**
   - Add the `run.EngineOptions` resume input and executor `Reattach` for the
     scheduler backends and local.
   - Add `project.AssessAdoption` (gate + inventory + reconciliation table),
     shared by preview and supervisor.
   - Imported attempts go through the normal completion callback.
4. **CLI.**
   - `rotari continue` with preview, JSON, attestation, and async.
   - Recovery hints in DUR-13 messages, CLI-51, `show`, and `unlock`
     refusals.
   - New contracts and conformance; release note.
5. **MCP, Web, Python, agent guide, notifications** (D8, D10).
6. **Documentation.**
   - RECOVERING, INSPECT, EXECUTORS, GETTING_STARTED (+ README sync),
     NOTIFICATIONS, ARCHITECTURE (processes: an adopting supervisor),
     FAQ, TOOL_COMPARISON.
   - Mark the [supervisor restart plan](../2026-10-09-supervisor-restart/plan.md)
     implemented by this one.
7. **SSH adoption** (D2). The remote wrapper records its exit status under
   its token; `Reattach` reads it over SSH; the crash window uses the token.

## Contracts

- **New `ADOPT-*` rules** (a section in
  [04-coordination-and-safety.md](../../contracts/04-coordination-and-safety.md)
  and rows in [contracts/README.md](../../contracts/README.md)), at least:
  - the gate;
  - exclusive adoption and fencing;
  - no new attempt for an adopted active unit, and no resubmission of an
    uncertain one;
  - the reconciliation table;
  - same run ID and attempt numbering;
  - post-finish steps for imported attempts;
  - saved options and the environment check;
  - the old-format refusal;
  - interface parity;
  - coordinator history shown.
- **Changed rules:**
  - DUR-4: recovery is still explicit, but it may continue the run.
  - DUR-6: `unlock` is unchanged; `continue` reconciles.
  - SAFE-4/SAFE-13: shared gate.
  - SAFE-16: the inventory also feeds adoption.
  - RUN-39: adoption takes over entries.
  - NOT-4: the claim is per generation.
  - NOT-9: the adopter lists itself.
  - COORD-2/COORD-3: control goes to the current generation.
  - CLI-51 and WEB-25: hints and the dialog.
  - MCP tool list.
- RUN-12 (`unlock` + `retry`) stays as the alternative for users who want a
  new run.

## Validation

Conformance through the binary, Web API, MCP, and Python, with the fake
Slurm executor and local jobs:

- **Main scenario.** A run has:
  - A: finishes while the coordinator is dead, with a required output;
  - B: running;
  - C: never submitted, depends on A;
  - D: fails while the coordinator is dead, retry budget 1;
  - E: a native array with some tasks running.

  SIGKILL the coordinator, then `rotari continue --dry-run --json` (check the
  table), then `rotari continue`. Expect:
  - no second submission for B or E's tasks (count fake `sbatch` calls);
  - `output_check.json` written for A;
  - C dispatched after A;
  - D retried as attempt 2;
  - a summary under the same run ID with the right exit code;
  - the same results in `show`, `/api/run`, MCP, and Python.
- **Gate:** a live coordinator is refused; unknown ownership needs
  `--assume-stopped`; an ended enclosing scheduler job counts as stopped.
- **Concurrency:** two coordinators trying `continue` at once, exactly one
  wins.
- **Fencing:** freeze the old coordinator (SIGSTOP), attest, run `continue`,
  then SIGCONT. The old coordinator must exit without submitting, writing a
  summary, or finalizing (a hook places it just before a check).
- **Crash windows:** kill between `sbatch` and the `job.json` write; the
  adopter finds the job by name or holds it, and never resubmits. Kill the
  new coordinator mid-handover; run `continue` again as generation 2.
- **Environment:** a mismatch refuses and lists names only;
  `--accept-environment-change` records them.
- **Refusals:**
  - old-format run;
  - active SSH unit;
  - local unit on another host.
- **Variants:**
  - plain jobs, array tasks and whole arrays, matrix members;
  - carried results, dependencies, retry budgets with delays;
  - cancelled jobs, a pending resubmit request, a run cancelled while
    interrupted.
- **Limits:** shared limits are not double-counted or released during the
  handover.
- **Notifications:** `run.continued` is recorded once; a second loss reports
  `run.interrupted` again; `run.finished` fires once.
- **Checks:** focused package tests, then `go test ./conformance`, then
  `scripts/check.sh`.

## Non-goals

- Automatic restart, a watchdog, or a resident service.
- A fire-and-forget mode that hands dependencies to the scheduler
  (`--dependency`).
- Transparent failover after host loss or a network partition. Ownership
  across hosts stays attested.
- Forcing adoption of uncertain units, or killing leftover jobs.

## Later, separate decisions

- A coordinator inside a long allocation that resubmits itself before the
  allocation ends.
- Offering continuation from a notification when a run is interrupted (a
  one-click action, never automatic by default). The Web Recover dialog is
  implemented in this plan.
