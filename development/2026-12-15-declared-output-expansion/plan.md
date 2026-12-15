# Plan: One Expansion and One Judgement of Declared Outputs, Planned Before Acceptance

Created: 2026-12-15
Status: D3 decided (2026-12-15): shared expansion first, then the
persisted accepted plan; not started. Split from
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
