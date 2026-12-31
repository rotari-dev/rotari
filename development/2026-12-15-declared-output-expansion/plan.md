# Plan: One Expansion and One Judgement of Declared Outputs, Planned Before Acceptance

Created: 2026-12-15
Status: done. D3 decided (2026-12-15): shared expansion first, then the
persisted accepted plan. Implemented 2026-12-15: stage (B), the shared
expansion and judgement (phases 1, 2, and 4), then stage (A) (phase 3).
See the [work log](work-log.md). D1, D2, D2b, and D2c: adopted the
recommendation on 2026-12-15 when the user asked to implement all plans. Split from
[reliable run acceptance](../2026-12-15-reliable-run-acceptance/plan.md)
(its Phase 1).

## Problem

A job's `--expect-written` / `--require-written` patterns are expanded in
four places, each with a different variable set, and planning checks them
unexpanded:

| Site | Variables | Use |
| --- | --- | --- |
| `PlanRun` ([plan.go](../../internal/projectrun/plan.go)) | none: the pattern as written | refuse a pattern with no directory and no covering `--watch-dir` before acceptance |
| `prepareOutputWatches` ([output_check.go](../../internal/projectrun/output_check.go)) | `--env`, matrix, `names.ArrayTaskID`, `names.JobDir` | watch directories, after `Begin` |
| `classifyOutputCheck` (same file) | the job's prepared environment (`PrepareJobEnvironments`: adds `PWD`, `ROTARI_RUN_DIR`, `ROTARI_CWD`, …) | the check after the job |
| `written.DeclarationsFromJobs` ([declarations.go](../../internal/written/declarations.go)) | `--env`, matrix, and a hard-coded `ROTARI_ARRAY_TASK_ID`; no job directory | collision warnings, before and after acceptance |

Two more sites were found in review on 2026-12-15 (both reproduced):

- **Smoke judgement** (`smoke.Evaluate`, [record.go](../../internal/smoke/record.go))
  checks the raw patterns again with `written.CheckExpected`, which expands
  nothing: `--env OUT=outdir --require-written '$OUT/x.txt'` fails `run
  --smoke` (`wrote nothing matching: $OUT/x.txt`) while the real run passes,
  so `--then-run` can never start. Smoke should read the verdict
  `classifyOutputCheck` already recorded for the attempt.
- **Collision check in `Execute`** joins the resolved absolute working
  directory into the pattern and globs it (`written/collisions.go`), while
  `PlanRun` uses the raw queue. From a directory named `w[x`, `run --dry-run`
  succeeds and `run` is accepted, then fails with `invalid pattern
  ".../w[x/out/x.txt"`, leaving no summary. Glob characters in the cwd also
  change what matches without an error.

Also: a smoke trial's `expect_written` (`smoke/settings.go` `Validate`) is
not checked before acceptance as run-level `--expect-written` is: SSH jobs
are not refused and its directories are not watched, so the trial always
fails such a job.

Consequences (reproduced 2026-12-15, see [ISSUES.md](../ISSUES.md)):
`--env OUT=. --require-written '$OUT/x.txt'` passes `PlanRun` and fails the
accepted run; `--require-written '$PWD/out.txt'` can never pass; a pattern
with `$ROTARI_JOB_DIR` is compared for collisions unexpanded. The two
covering-directory checks also resolve the working directory differently
(`resolveWorkingDirectory(cwd, …)` in `PlanRun`, `job.WorkingDirectory` in
`prepareOutputWatches`).

The underlying pattern is wider than output declarations: `Execute` calls
`PlanSelection` again after `Begin` instead of using what `PlanRun`
accepted, so any check made only in `PlanRun` can be contradicted by the
execution pass.

## Decisions to confirm

- **D1. One function.** `written` (or a small `outputdecl` package) owns
  `ExpandDeclarations(job, names, runDir) (Declared, error)`, returning the
  expanded expected/required patterns and the directories they need. All four
  sites call it. The variable set is exactly what `add --help` documents: the
  job's `--env` and matrix variables, the array-task variable, and the job
  directory. `PWD`, `ROTARI_RUN_DIR`, `ROTARI_CWD`, and inherited variables
  are not expanded.
- **D2. Unknown references are refused before acceptance.** A `$NAME` outside
  that set fails `PlanRun` (and `add`, when it can tell), not the accepted run.
  Recommended over expanding it literally, which is what makes `$PWD` fail
  today. Ask whether `add` should already refuse it, since a later `--env`
  edit through `change` could add the variable.
- **D2b. One judgement of required outputs.** `classifyOutputCheck`,
  `writtenRecorder.finished`, and `smoke.Evaluate` judge the same thing;
  `internal/written` owns one judgement that the other two read.
- **D2c. Working directories are literal.** The directory part is joined
  after glob expansion of the pattern (or escaped), never globbed.
- **D3. Execute consumes the accepted plan.** `PlanRun`'s result (selection,
  carried results, and expanded declarations with watch directories) is
  written into the run before `Begin` returns, and `Execute` reads it instead
  of calling `PlanSelection` and `prepareOutputWatches` again. Review found
  that `Execute` re-derives `ClassifyDefinitions`, `MatchFingerprintQueue` (in
  a different order from `planQueue`), `PlanSelection`, collisions, and
  watch checks; they agree today only because their inputs are settled.
  `ResolveJobWorkingDirectories` and `PrepareJobEnvironments` also fall back
  silently to relative directories when `context.json` cannot be read, while
  `PlanRun` used `request.CWD`.
  **Decided 2026-12-15 by the user: both, in order.** First (B) share the D1
  expansion and the D2b judgement while `Execute` still re-plans, which fixes
  the reproduced bugs; then (A) persist the accepted plan and have `Execute`
  read it, as a separate change after the
  [run failure record](../2026-12-15-run-failure-record/plan.md). (A) needs a
  compatibility note for runs interrupted across an upgrade, whose run
  directory has no accepted-plan file.

## Phases

1. Add the shared expansion with unit tests over plain jobs, array tasks,
   matrix members, `--env` values of `.`, `$PWD`, job-directory variables,
   and an unknown variable.
2. Switch the sites (planning, watches, check, collisions, smoke) to it; make `PlanRun` check the expanded
   directories against `--watch-dir` with the same working-directory rule.
3. (After the run failure record.) Persist the accepted plan and have
   `Execute` read it; drop the re-planning, and the silent working-directory
   fallback with it.
4. RUN-33 contract text and `add --help` / `docs/RUNNING.md` on the variable
   set; conformance tests for `$OUT=.` refused before acceptance, `$PWD`
   refused, and `$ROTARI_JOB_DIR` matched by collisions.

## Validation

Focused `internal/projectrun`, `internal/written` tests; `go test
./conformance/02-lifecycle/...`; `scripts/check.sh`. Each new test is
checked to fail on the pre-change revision.

## Implementation notes, stage (B) (2026-12-15)

- **D1.** `written.ExpandDeclarations(job, jobDir)` in
  [expand.go](../../internal/written/expand.go) is the one expansion; it takes
  no `run.EnvironmentNames`, as the variable names are fixed
  (`model.EnvArrayTaskID`, `model.EnvJobDir`). `PlanRun`,
  `prepareOutputWatches`, `classifyOutputCheck`, and
  `written.DeclarationsFromJobs` call it. `$ROTARI_JOB_DIR` is the attempt's
  directory (what the job's command sees), so it has three values by
  caller: unexpanded in `PlanRun` (no run yet; such a pattern needs no
  `--watch-dir`), the job's directory in the run for watches and
  collisions (it holds every attempt's directory), and the attempt's
  directory for the check. Expanded patterns are `path.Clean`ed, so
  `--env OUT=.` with `$OUT/x.txt` is `x.txt`, which needs a covering
  `--watch-dir` as a literal `x.txt` does.
- **D2.** Unknown references are refused by `PlanRun` only, not by `add`:
  `change --env` can add the variable later, and `PlanRun` sees the queue
  the run takes. The message names the variable and the documented set.
- **D2b.** `written.Judge` is the one judgement: `classifyOutputCheck`
  records it as `output_check.json`, run-level `--expect-written` warnings use
  it, and `smoke.Evaluate` now reads the recorded verdict of each trial
  attempt (a missing or unreadable verdict fails the job's trial verdict
  rather than passing it).
- **D2c.** The working directory and `$ROTARI_JOB_DIR` are escaped with
  `pathglob.QuoteMeta` before joining; `pathglob.Expand` honors backslash
  escapes, and `LiteralPrefix`/`HasMeta`/`Unescape` give the literal parts
  for watch directories and collision comparison.
- **Smoke `expect_written`.** `smoke.BuildQueue` appends the setting to each
  trial job's `ExpectWritten` (skipping patterns the job already declares),
  so `PlanRun` refuses SSH jobs and watches the literal directories before
  the trial is accepted. `Settings.Validate` still requires a `--watch-dir`
  for it, as `TestSmokeRunChecksWrittenFilesBeforeTheRealRun` (RUN-32)
  promises; that check is kept rather than relaxed.
- **Not covered by a conformance test:** `$ROTARI_JOB_DIR` in collision
  warnings. Two jobs never share a job directory, so its expansion changes
  no warning a user can observe; `TestDeclaredCollisionsJoinTheWorkingDirectoryLiterally`
  and `TestExpandDeclarationsUsesTheDocumentedVariables` cover it in
  `internal/written`.

## Implementation notes, stage (A) (2026-12-15)

- **Accepted plan.** `Start.Plan` carries `PlanRun`'s result into `Begin`,
  which writes `accepted_plan.json` (version 1: the planned queue with
  fingerprint matches applied, the executed job IDs, carried results and
  origins) next to `commands.json`, and removes it again when `Begin` fails.
  The supervisor passes the plan it made under the state lock.
- **Execute** reads it and no longer calls `ClassifyDefinitions`,
  `MatchFingerprintQueue`, `PlanSelection`, or `QueueDeclaredCollisions`
  (whose warnings `PlanRun` already reported). Declared-output watches are
  prepared only for the executed jobs, with the same shared expansion;
  expanded declarations are not persisted, since they follow from the
  persisted queue and the run directory, which `PlanRun` does not know.
- **Working directory.** `ResolveJobWorkingDirectories` and
  `PrepareJobEnvironments` now return an error when `context.json` cannot be
  read, which fails the run (RUN-35), instead of running jobs from relative
  directories.
- **Compatibility (chosen).** `Execute` runs only in the supervisor that
  called `Begin`, right after it, so a run directory without
  `accepted_plan.json` can only come from a run interrupted across an
  upgrade whose supervisor restarted execution (which rotari does not do:
  interrupted runs are recovered with `unlock` and rerun with `retry`), or
  from a caller that records runs without a plan. Such a run is refused with
  an error naming `retry --run-id RUN --unfinished`, and finishes failed
  with all the jobs it took `not started` (RUN-35). No fallback re-planning
  is kept.
- **Tests.** `TestExecuteRunsThePlanAcceptedBeforeItsSourceDisappeared`
  replaces `TestExecuteSnapshotsCommandsBeforeReplanning`: a rerun of failed
  jobs now runs after its source run is deleted post-acceptance. Tests that
  record runs directly plan them first (`beginPlanned`, `beginSelected`,
  `beginAndRun`, and the `executeMixedRun` helper, which uses
  `projectrun.WriteAcceptedPlan`). The RUN-35 unit triggers changed from a
  disappearing source run to a missing accepted plan.
