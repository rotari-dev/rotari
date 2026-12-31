# Plan: Per-Job Output Declarations (Required Outputs and Collision Warnings)

Created: 2026-12-15 (before implementation)
Status: done. Implemented and locally validated in `96b3431d`; push and CI status
are recorded in [work-log.md](work-log.md).

Follows [real-run output checks](../2026-12-14-real-run-output-checks/plan.md)
(RUN-32) and [output overlap warnings](../2026-12-14-output-overlap-warning/plan.md)
(RUN-25). It covers requests 1 and 3 of the experiment agent's 2026-12-14
feedback. Request 2, a coordinator that lives outside the Slurm allocation,
is out of scope: the user rejected a dedicated resident service because of
its cost.

## Problem

1. **E-189.** A job followed a stale skip marker. It exited 0 and wrote
   nothing. `run --expect-written` (RUN-32) only warns, so the job stayed
   successful. Its dependent aggregation job ran and failed with
   `AllFailedError`, and `retry --failed` did not select the generation job.
   The agent asks for an option that makes missing expected output a job
   failure.
2. **Overwrites.** E-115/116 overwrote the results of E-72/73. RUN-25 warns
   after the fact. The agent asks for an earlier warning, at `add` time,
   when two jobs use the same output name.

Both requests need the same thing: each job saying which outputs it
produces. Today the only output expectation is run-wide (RUN-32 patterns
apply to every executed job), and `add --artifact` means "written **or
read**" (`cmd/rotari/cli_spec.go:474`), so it cannot serve as a write
declaration.

### What each part would have caught

| Incident | Before the run (③) | After each attempt (①) |
| --- | --- | --- |
| E-189: exit 0, nothing written | — | Required output missing: the job fails, dependents are blocked, and `retry --failed` selects it. |
| E-115/116: the script wrote `summary_e72.json`, while the declaration (via `--env`) said `summary_e115` | Not caught. The declaration was right and the script was wrong, as the RUN-25 plan (D1, D2) found. | Required `results/summary_e115.json` is missing, so the job fails before dependents use it. RUN-25 still reports the overwrite. |
| Two jobs, array tasks, or matrix members declare the same path, such as an array declaring `out/result.csv` without `$ROTARI_ARRAY_TASK_ID` | A warning at `add`/`change`/`import`, and in `check` and the run preview | RUN-25 reports the overlap after the run. |
| A declared path that another job of the basedir actually wrote in the last 30 days | A warning from the written-files index, once paths can be resolved | — |

The plan should say this honestly. Preflight checks on declarations catch
declarations that collide. The post-attempt check catches scripts that do
not write what was declared.

## Findings (verified 2026-12-15 on `main` at `cd0f182d`)

- **Where the retry decision is made.** In `internal/run/engine.go`, the
  engine computes `retrying` from `result.ExitCode` (around lines 403-405).
  It calls `ShouldRetry` and only then `finalize` → `FinalResult`. The
  current RUN-32 check runs in `FinalResult`
  (`internal/projectrun/execute.go:312`, `writtenFiles.finished`), so it is
  too late to affect retries. Several other code paths also read
  `result.ExitCode` before `FinalResult`:
  - dependency release (`readiness`, `results[id].ExitCode != 0` → "blocked
    by failed dependency")
  - resubmit handling (the `stopping` and `rerun` branches)
  - progress counts

  A strict classification must therefore change the result **before** it
  enters the engine loop.
- **No native scheduler dependencies.** Slurm, PBS, and SGE jobs are
  submitted without `afterok`, `-W depend`, or `hold_jid`. A search of
  `internal/` finds only a comment in `model.go`. The coordinator releases
  dependents itself, so an engine-level failure blocks dependents on every
  executor.
- **The shared status chain ignores summary exit codes for finished
  attempts.** In `internal/jobstatus`:
  - `ReadAttempt` (`attempt.go:105`) takes the exit code from `status`, then
    a terminal wrapper `status.json`, then the scheduler state. It reads
    `final_result.json` only for `OutcomeUnknown` or `SubmissionFailure`.
  - `ResolveJob` (`job.go:23`) prefers the attempt's code.
  - `Job.Result` (`job.go:190`) overwrites the summary's `ExitCode` with the
    attempt's code.

  As a result, a failure recorded only in the summary or `final_result.json`
  would still show as **success** in `show`, the Web UI, `FilterJob`,
  `--failed`, and `retry`. Older attempts resolve from their own files only
  (`ResolveAttempt`), and `final_result.json` is written only to the latest
  attempt (`execute.go:313`). A strict failure therefore needs a
  **per-attempt record** that the shared chain reads.
- **Result model precedents.** `OutcomeUnknown` and `SubmissionFailure`
  keep `ExitCode` nonzero so that callers do not treat them as success.
  `KnownExitCode()` (`internal/model/scheduler.go:29`) hides those codes
  from displays. `MarkResult` sets `ExitCode = 1` without a process exit.
  Failure kinds (`internal/model/failure_kind.go`) are timeout, cancelled,
  blocked, oom, signal, and error. They drive `--filter-failure-kind` and
  `--retry-on kind:`.
- **Watching.**
  - Only the CLI passes `WatchDirs` and `ExpectWritten`
    (`cmd/rotari/run_command.go:341`, `:407`). Runs started from the Web UI
    or MCP do not watch.
  - `ROTARI_WATCHED_DIRS` is placed in each job's environment by
    `run.PrepareJobEnvironments` (`internal/run/environment.go:94`), so it
    can differ per job.
  - The wrapper lists files newer than a marker under each watched directory
    (`internal/executor/wrapper.go:33`), up to `state.WrittenLimit` (10,000)
    lines.
  - SSH jobs are not watched.
- **Declared-path expansion already exists.** For artifacts,
  `artifact.(*collector).declared` (`internal/artifact/discover.go:322`)
  expands plain `$NAME` and `${NAME}` from the attempt's variables. These
  are the array task ID, `ROTARI_JOB_DIR`, `--env`, and matrix values. Any
  other `$` text stays literal. The function is unexported.
- **Add-time warnings have one shared path.**
  - `queueops.Editor.Add` (`internal/queueops/add.go`) collects duplicate,
    unexpanded-variable, and env-drift warnings, and reports them through
    `Editor.Warn`. The CLI prints them (`cmd/rotari/add.go:218`).
  - Env drift already reads other projects of the basedir changed in the
    last 30 days (CLI-35).
  - `change` warns through the same hook (CLI-25). The Web `/api/change`
    handler (`internal/webui/webui.go:997`) does not set `Warn`, so it
    currently drops those warnings.
  - The Python client runs the CLI. Its generated options follow
    `cli_spec.go`.
  - MCP has no add tool, but has `preview_import`/`import`,
    `preview_run`/`start_run`, and `check_project`.
- **The written-files index.** It is `written/index.jsonl` in the basedir
  (`internal/written/written.go`). It holds each job's final attempt for 30
  days, with absolute paths, the job, run, and fingerprint. Only
  `written.Record` reads it, under the index lock. There is no read-only
  lookup.
- **Working directories at add time.** A job without `--working-directory`
  runs in the directory where `run`/`retry` is started (`cli_spec.go:477`).
  Its relative declarations therefore cannot be resolved to absolute paths
  at `add` time.

## Decisions (recommended; see open questions)

### D1. Per-job declarations, with two strengths

Add two repeatable `add` options, `--expect-written PATTERN` and
`--require-written PATTERN`. Each takes a pattern relative to the job's
working directory, or an absolute pattern, with the RUN-32 glob rules
(`**`, `{a,b}`).

- `expect`: a missing match is a warning, as with RUN-32, but for this job
  only.
- `require`: a missing match fails the attempt (D4).

The declarations are stored on `QueuedCommand` and propagated to `JobSpec`.
They are expanded per attempt like declared artifacts, so array tasks and
matrix members get their own paths. The artifact expander is exported or
moved so that both features share one rule.

The following must handle the new fields:
- `change` (replace and clear options), and the Web `/api/change`
- workflow manifests (`expect_written`, `require_written`), export, and
  `EquivalentCommand`
- `copy`
- `show --queue`

Declarations are **not** part of the fingerprint, like artifacts. Changing
them does not make a job new work, and carried results are not checked
again.

Strictness belongs to the job definition, so every start path enforces it
in the same way: CLI, Web, MCP, Python, `retry`, and smoke `--then-run`.
The run-level `run`/`retry --expect-written` (RUN-32) stays warning-only and
unchanged.

### D2. Watching follows the declarations

- A job with declarations also watches the literal directory prefix of each
  pattern, for example `results/gen` for `results/gen/*.jsonl`. This is
  added to the run's `--watch-dir` set, in that job's `ROTARI_WATCHED_DIRS`.
  - Jobs started from the Web UI or MCP can then be checked without the
    CLI-only option.
  - The cost stays bounded to directories that the user named.
- A pattern without a directory prefix (in the working directory itself) is
  watched only through an explicit `--watch-dir` that covers it. When no
  such directory is set, the run is refused before creation, dry-run
  included.
- An SSH job with declarations is refused, as RUN-32 refuses SSH, because
  its writes cannot be listed.
- This partly reverses the RUN-25 implementation note that declared
  artifacts are not watched on their own. The reasoning: an output
  declaration names a writing location, and the walk is limited to its
  literal prefix.

### D3. Classify each attempt before the engine sees it

`projectrun` wraps the dispatcher's `done` callback. When an attempt that
exited 0, with a known outcome, reports back, the wrapper:

1. checks its required and expected declarations against that attempt's
   `written.txt` with `written.CheckExpected`;
2. writes the verdict to a new per-attempt record (working name
   `output_check.json`) in the attempt directory;
3. turns a required miss into a failed result;
4. only then passes the result to the engine.

Retries, `--retry-on`, dependency release, resubmits, progress, and
`FinalResult` then all see one outcome, and `internal/run` stays
executor-neutral. An engine hook (`EngineOptions.AttemptEnded`) is the
fallback if wrapping turns out to be unworkable.

### D4. What a required-output failure means

- **Exit code.** `ExitCode` becomes nonzero, following the `MarkResult`
  precedent. A new result flag (working name `required_written_missing`)
  lists the patterns. `KnownExitCode` reports no process exit code for the
  result, so no view claims `exit 1`. Views say that the process exited 0
  but required output was missing.
- **Failure kind.** A new failure kind (working name `missing_written`) is
  added to `FailureKindValues`. It works with `--filter-failure-kind`,
  `--retry-on`/`--no-retry-on kind:`, and `FailureCause`.
- **Retries.** The failure counts as an ordinary failed attempt: it uses
  the retry limit and follows retry rules. A user who does not want blind
  retries can add `--no-retry-on kind:missing_written`. See Q4.
- **Dependents.** `--depends-on` dependents are blocked.
  `--depends-on-finished` dependents still run.
- **Selection.** `retry --failed`, `--failed`, and partial-array selection
  pick the job through the existing `jobfilter` and `jobstatus.FilterJob`
  path.
- **Unreadable listings.** A listing that is unreadable, missing, or
  truncated before a match is found fails a `require` check, with
  `written_error`, rather than passing. AGENTS.md forbids success-shaped
  fallbacks.
- **Acceptance.** An accepted failure (`Accepted`) behaves as other accepted
  failures do.

### D5. The shared status chain reads the per-attempt record

`jobstatus.ReadAttempt` applies `output_check.json` after it has resolved a
zero process exit. A recorded required miss makes the attempt failed and
carries the flag into `Attempt.Result` and `Job.Result`.

This is a change to the shared chain, so latest and older attempts, carried
jobs (`FilterJob` follows the origin attempt), `show`, `showRun`,
`loadWebJobs`, usage status, and lineage all agree. No caller decides it on
its own.

Runs without the record are unchanged.

There is one case the record cannot cover: an attempt whose outcome the
coordinator only learned later (`OutcomeUnknown`, later resolved by the
wrapper) was never checked. It is shown as "outputs not checked", not as a
clean success.

Coordinator recovery must classify attempts that ended while the
coordinator was down, using the same function.

### D6. Collision warnings (③) come from one shared rule

A function in `internal/written` (working name `DeclaredCollisions`) takes
expanded declarations, each with its job label and its resolved or
unresolved base. It reports warnings in four cases:

- **Literal vs literal.** The same cleaned path, with the same base: both
  absolute, or both relative under the same working-directory value.
- **Literal vs glob.** The glob matches the literal.
- **Identical globs.** The same pattern under the same base, for example two
  array tasks both declaring `out/*.csv`. This is reported as "may write
  the same files".
- **Written-index hit.** A resolved declaration matches a path that the
  written index records for another job (different fingerprint, and not
  the same project and job ID) in the last 30 days. The warning names that
  job, its project, run, and time.

Different globs, and declarations that still contain unexpanded `$` text,
are not compared. The warning never claims that such paths are safe.

Callers:

| Path | What is compared | How warnings appear |
| --- | --- | --- |
| `queueops` `add`, `change`, `import` | Added or changed jobs against each other (array tasks and matrix members), against the project's queue, and against other projects' queues changed in the last 30 days. The index is used only for declarations that are already absolute. | `Editor.Warn`, so the CLI and its preview (`--dry-run`), the Web `/api/change` (which starts returning `warnings`), and MCP `preview_import`/`import` all show them. |
| `run`/`retry` planning (`projectrun.PlanRun`), including `--dry-run` and MCP `preview_run`/`start_run` | Selected jobs with their working directories resolved, against each other and against the index. | Warnings in the run preview (RUN-31) and at start. Never blocking. |
| `check` (MCP `check_project`) | The project queue. | Report entries. |

The run-wide `--expect-written` patterns are excluded from collision checks:
they apply to every job by design. stdout and stderr log destinations are
also excluded (see Q9).

### D7. Interfaces and notifications

- CLI progress names the failure and its patterns.
- `show`, `show --json`, artifact listings, and the Web job, run, and
  artifact views show the new state.
- The `job.finished` notification gives the failed status with the
  `missing_written` patterns, and follows the `job_failure` selection.
- MCP summaries and job info show the same state.
- Python gets the new options through the generated CLI.
- Agent guidance (`cmd/rotari/assets/agent_guide.md`) advises declaring
  outputs from the experiment ID with `--require-written`, for example
  `results/summary_$EXP_ID.json`.

### D8. Smoke

A smoke trial also checks each job's own `require`/`expect` declarations
for its pass verdict, together with `[smoke].expect_written` (RUN-29).

## Phases

1. **Declaration model.**
   - fields on `QueuedCommand` and `JobSpec`, with validation
   - the shared expander
   - `add`/`change` options and `cli_spec`, plus the generated Python CLI
   - manifests, export, `copy`, `show --queue`, and the Web change API
   - fingerprint exclusion tests
2. **Watching.**
   - per-job derived watched directories
   - refusal of prefix-less patterns without covering `--watch-dir`, and of
     SSH, before run creation (dry-run included)
   - Web and MCP starts watch declared jobs
3. **Classification and failure.**
   - the `done` wrapper and `output_check.json`
   - the result flag, failure kind and cause, and `KnownExitCode`
   - the `jobstatus` chain
   - recovery classification
   - notifications, CLI progress, `show`, Web, MCP
   - integration of the existing RUN-32 warnings, so that each attempt's
     listing is read once
4. **Collision warnings.**
   - `written.DeclaredCollisions`, with a read-only index lookup
   - the `queueops` add/change/import caller
   - the run-planning and preview caller
   - `check` and MCP
   - Web `/api/change` warnings
5. **Contracts and documentation.**
   - New contracts:
     - RUN-33: job-declared outputs (expansion, watching, `expect`/`require`, failure semantics, and status-chain agreement)
     - RUN-34: run-time and preview collision warnings
     - CLI-41: add/change/import collision warnings
   - Amend RUN-25 (derived watched directories feed the index), RUN-29
     (smoke uses declarations), RUN-31 (preview warnings), and RUN-32
     (coexistence with job declarations), and the status table in
     `contracts/README.md`.
   - Docs: `docs/RUNNING.md`, `INSPECT.md`, `WEB.md`, `NOTIFICATIONS.md`,
     `MCP.md`, `PYTHON_CLIENT.md`, `WORKFLOW_MANIFESTS.md`,
     `CONFIGURATION.md`, `EXECUTORS.md`, `CLI_REFERENCE.md` (generated), the
     agent guide, and `docs/ARCHITECTURE.md` (the classification step in
     the run flow).

## Variants to cover

- **Job shapes:**
  - plain jobs
  - array tasks: per-task paths and shared paths
  - native arrays
  - matrix members
- **Attempts:**
  - first attempts, automatic retries, and retry delays
  - resubmits (stopping and rerun branches)
  - latest and older attempts
  - executed and carried results
- **Runs:** async runs, coordinator recovery, cancellation, and timeouts
  (not checked as successes).
- **Outcomes:** unknown outcomes that are resolved later.
- **Dependencies:** `--depends-on` blocked and `--depends-on-finished`
  running; `--depends-on-task`.
- **Executors:** local, Slurm, PBS, SGE, LSF, and the fake schedulers; SSH
  is refused.
- **Interfaces:** CLI, `--json`, Web UI/API, MCP, Python, notifications,
  smoke `--then-run`, and `check`.

## Validation

- `go test ./conformance/...` passed, including lifecycle, MCP, Web, array,
  matrix, and CLI flag-pair coverage.
- `scripts/check.sh` passed: `go vet`, Web UI typecheck, all Go tests, and all
  Go race tests (`==> all checks passed`).
- `uv --system-certs tool run pre-commit run --files $(jj diff --name-only)`
  passed all applicable hooks.
- Python validation passed: Ruff check/format, 71 tests passed and 3 skipped,
  generated docs/README checks, the MkDocs build and output test.
- CLI schema golden output was updated and its golden test passed.

## Resolved decisions

The user approved the recommendations below when asking to implement the plan.
The alternatives listed for each decision were not selected.

### D1. Option names

- **Decision:** use two repeatable per-job options:
  `add --expect-written PATTERN` for warnings and
  `add --require-written PATTERN` for failures.
- **Reason:** the option itself states the consequence. A job can have both
  optional and required outputs without a separate policy whose scope or
  ordering needs explanation. The existing run-level `--expect-written`
  retains its warning-only meaning.
- **Alternative not selected:** one `--expect-written` option plus
  `--missing-written warn|fail`. A job-wide policy cannot express different
  strengths for different outputs.

### D2. Run-level strictness

- **Decision:** do not add a run-level strictness switch in this plan.
  Store strictness in each job's `--require-written` declarations.
- **Reason:** run-wide patterns rarely fit every job. Keeping the rule in
  the job definition also makes CLI, Web, MCP, Python, and retry starts
  enforce the same requirement without remembering an extra run option.
- **Alternative not selected:** `run --missing-written fail` over the
  RUN-32 patterns. It makes enforcement depend on how the run was started.

### D3. Derived watching

- **Decision:** derive each job's watched directories from the literal
  directory prefixes of its declarations, and merge them with explicit
  `--watch-dir` values (D2). Do not automatically scan the working directory
  for prefix-less patterns: require a covering `--watch-dir` or refuse the
  run before creation. Refuse declarations on unsupported SSH jobs too.
- **Reason:** one declaration should be enough to enable checks from Web
  and MCP as well as the CLI. Using named directory prefixes limits the
  scan scope; refusing unsupported cases avoids silently skipping checks.
  Prefix-less declarations still need an explicit watch directory, so that
  limitation must be visible in validation and documentation.
- **Alternative not selected:** require `--watch-dir` for every declaration.
  This duplicates configuration and leaves Web/MCP starts unable to check
  declared jobs with their current start options.

### D4. Retries for a required miss

- **Decision:** treat a required miss as an ordinary failed attempt,
  using the configured retry limit and retry rules. Do not introduce any
  extra retries. Allow `--no-retry-on kind:missing_written` to opt out.
- **Reason:** output generation can fail transiently even when a process
  exits 0. Existing retry controls already express the user's policy, and
  this keeps automatic retry and explicit `retry --failed` consistent.
  A deterministic skip-marker mistake may repeat, so document the opt-out.
- **Alternative not selected:** never retry missing outputs automatically.
  This would override a user's configured retry policy for one failure kind.

### D5. Failure and record names

- **Decision:** adopt `missing_written` as the failure kind,
  `required_written_missing` as the result field listing missing required
  patterns, and `output_check.json` as the per-attempt verdict record.
- **Reason:** `missing_written` matches the existing `expect-written` /
  `require-written` vocabulary and describes missing recorded writes, not
  merely absent files. The result field distinguishes required misses from
  warnings. The record name covers both expected and required checks
  without implying that the process itself exited nonzero.
- **Alternative not selected:** `missing_output` and `output_failure.json`.
  They blur the distinction between checking file existence, recording a
  write, and storing a verdict that may be successful or warning-only.

### D6. Collision scope at add time

- **Decision:** compare declarations within the project and against
  other projects of the same basedir changed in the last 30 days. Also
  consult the 30-day written index for already-absolute declarations.
  Defer comparisons needing the run's working directory to run planning;
  do not guess an absolute path at `add` time.
- **Reason:** the reported overwrite crossed experiment boundaries, so
  project-only checks are too narrow. One basedir and a 30-day window bound
  both the search and stale warnings, following the existing env-drift and
  written-index scopes.
- **Alternative not selected:** project-only checks miss cross-project
  collisions; scanning every basedir or all historical projects is broader
  and noisier than this request needs.

### D7. Same-job exclusions

- **Decision:** exclude written-index hits from the same project and
  job ID in preflight checks, even if `change` altered the fingerprint.
  Keep warnings for other jobs and keep RUN-25's post-run rule unchanged.
- **Reason:** intentionally regenerating a job's own outputs is normal.
  Warning on every edited rerun would hide more useful cross-job warnings.
  This exclusion deliberately does not protect earlier output versions
  from the same job.
- **Alternative not selected:** warn whenever fingerprints differ, including
  edited reruns of the same job. That treats routine regeneration as a
  cross-job collision.

### D8. Smoke checking job declarations

- **Decision:** include per-job `expect` and `require` declarations in
  the smoke trial's pass verdict, together with `[smoke].expect_written`
  (D8).
- **Reason:** a smoke trial should detect a missing declared output before
  the full run, without requiring the same patterns to be copied into a
  separate smoke section. Smoke remains a stricter trial gate; a per-job
  `expect` miss is still only a warning in an ordinary run.
- **Alternative not selected:** check only `[smoke].expect_written`.
  A trial could then pass while ignoring the output requirements of the
  jobs it is meant to validate.

### D9. Log destinations

- **Decision:** exclude `--output` and `--error` destinations from
  implicit collision checks in this plan. A log path explicitly declared
  with `--expect-written` or `--require-written` is still checked as a
  declaration.
- **Reason:** sharing append-mode logs can be intentional. Automatically
  treating every log destination as an exclusive output would produce
  warnings without enough information about write or append semantics.
- **Alternative not selected:** include all log destinations automatically.
  Defer any log-specific collision policy until its overwrite and append
  behavior can be distinguished.

## Non-goals

- A resident coordinator or service outside the scheduler allocation
  (request 2).
- Inferring outputs that are built at runtime, or attributing writes to
  processes. Watching stays mtime-based: concurrent jobs writing in one
  watched directory can satisfy each other's glob patterns. Job-specific
  paths avoid that, and D6 warns about identical globs.
- Warnings about existing files on disk without a recorded writer.
- Blocking `add` or `run` on a collision. Collisions are always warnings.
