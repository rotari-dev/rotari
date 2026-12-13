# Work log: A Smoke Run Before the Real Run

The plan is [plan.md](plan.md). Entries are added after each commit exists.

## 2026-12-14 07:15 +09:00 — `bbdff5d8` Add smoke runs that try each job before the real run

Implements the plan with the D1–D7 recommendations the user accepted. The
work was done in its own workspace on the plans commit `c9ed2d1b`, above
the job-tags commit `d89e59d1`, then rebased onto `main` `7ad8050c` (plan
#7, coordinator interruptions) without them: `d89e59d1` is another
thread's and not in `main`, so the plan file was brought into this commit
instead.

- **Change:**
  - New `internal/smoke`: the `[smoke]` settings (`env`, `executor_options`,
    `<executor>_options`, `timeout`, `expect_written`, `per_matrix`) and
    their `--smoke-*` overrides (`ParseConfig`, `Validate`); `Plan`, which
    plans the source project's run with the run's selection and returns its
    revision; `BuildQueue`, which copies each job the run would execute into
    the trial queue with the overrides, `ROTARI_SMOKE=1`, and no retries,
    keeping IDs and names; `per_matrix = "first"` keeps the first executed
    member of each matrix and task of each array (the default, `all`, keeps
    every one), and an `env` override of a matrix dimension is refused;
    `Record` / `Evaluate`, the verdict per job (failure cause and fix from
    `runlineage.Failure`, now exported with the suggestion and evidence
    beside the cause, and missing `expect_written` patterns).
  - New `internal/pathglob` (`**` patterns), moved out of
    `internal/tableview`, which now uses it, so the smoke output check
    shares the same matching; `internal/archtest` allows that import and
    keeps `pathglob` free of file access (`contracts/00-overview.md`).
  - `internal/supervisor/smoke.go`: a smoke run executes the trial queue in
    `P.smoke`, records and judges it when execution ends, and with
    `--then-run` starts the real run in `P` pinned (`IfRevision`) to the
    revision the trial planned from; a project changed during the trial
    is refused with a smoke-specific message rather than the generic
    revision mismatch. `internal/projectrun` and `internal/written` take
    the written-files index directory, so the trial records into its own
    index and never warns against real runs; `internal/state` names and
    recognizes `P.smoke` and keeps the run's `smoke.json`.
  - `run` and `retry` (which shares `run`'s flags) take `--smoke`,
    `--then-run`, `--smoke-env`, `--smoke-executor-option`, and
    `--smoke-timeout`; `--then-run` and the `--smoke-*` options need
    `--smoke`, and `--smoke` refuses `--to-project`. The CLI prints the
    verdicts and, synchronously with `--then-run`, follows the real run;
    `--json`, `wait`, the server protocol, MCP (`rotari_run` /
    `rotari_preview_run` `smoke`, `then_run`, and the override fields; run
    summaries carry the verdicts without paths), and the Web run page (a
    "smoke" badge, the verdict table, and the real run's link) show the
    same record.
  - Lookups without a project (`internal/resolve`) prefer `P` over
    `P.smoke` when both have the target, since trial jobs and runs keep
    their real IDs and names.
  - Contracts RUN-27 to RUN-30 (`contracts/02`, rows in `README.md`, notes
    in `contracts/01` and `contracts/06`); conformance
    `TestSmokeRunTriesJobsInItsOwnProject`,
    `TestSmokeRunChecksWrittenFilesBeforeTheRealRun`, and
    `TestMCPSmokeRunTriesJobsThenStartsTheRealRun`; unit tests in
    `internal/smoke`, `internal/mcp`, `internal/supervisor`,
    `internal/pathglob`, `internal/state`, `internal/written`, and the Web
    run header (jsdom). The CLI flag-pair samples and inventory
    (2,926 pairs) and the schema golden include the new flags. Docs:
    RUNNING ("Smoke runs", including `retry --smoke`), EXECUTORS (the Slurm
    example), CONFIGURATION, MCP, WEB, ARCHITECTURE, and the generated CLI
    reference, Python API page, and `generated_cli.py`.
- **Reason:** plan #6 of the 2026-12-13 feedback: a few-step trial of every
  job on a test partition, before a real run takes the queue time and GPUs,
  would have caught the user's E-115 syntax error and the coordinator 27a
  undefined variable within a minute.
- **Plan impact:** all of D1–D7 are implemented as recommended. Beyond the
  plan: `retry --smoke` works because `retry` shares `run`'s options (it
  tries the failed and unfinished jobs); `--smoke` refuses `--to-project`;
  `--then-run` refuses a project changed during the trial; and the lookup
  preference for `P` was added after implementation showed bare job and
  run lookups finding the trial's copies. After the rebase onto plan #7,
  whose RUN-26 took the next number, the smoke contracts became RUN-27 to
  RUN-30. A smoke run whose coordinator was interrupted (plan #7) is never
  judged: the CLI says the run ended before its jobs were judged and counts
  it as failed, and the Web page says so instead of "the trial is running"
  once the run has stopped. The commit message says one member per matrix
  stands in "unless per_matrix is set"; it is the reverse, as described
  above and in RUNNING.
- **Validation:** in the secondary workspace (no `.git` or
  `node_modules`, so `scripts/check.sh` and pre-commit were run as their
  steps): `go vet ./...` passes; `npm run typecheck` (with the default
  checkout's `node_modules`) passes; full `go test ./...` and
  `go test -race ./...`: 63 packages pass in each, and the root
  `conformance` package failed only `TestGoldenOutputs/schema` (the new
  flags), which passes in both modes after updating the golden.
  `conformance/03-interfaces`, its `pairruns`, `internal/archtest`, and the
  Web header test were also run alone after the rebase.
  `gofmt`, trailing whitespace and final newlines on changed files,
  Prettier on the Web assets, `ruff check` and `ruff format --check` with
  `python/pyproject.toml` on `python` and `scripts` pass; the CI checks of
  `generate_cli_reference.py`, `generate_python_api_docs.py`,
  `sync_readme.py`, `test_mkdocs_llms.py`, and the regenerated
  `generated_cli.py` pass; `mkdocs build --strict` passes; pytest: 69
  passed, 3 skipped. A built binary confirmed `retry --smoke` tries only
  the failed and unfinished jobs and `--then-run` starts the real retry.
- **Remaining:** a trial on a real Slurm test partition (`lustre-test`) has
  not been run; conformance covers Slurm with a fake `sbatch`, checking
  the `slurm_options` that reach the submission. `run`/`retry --async --to-project NEW`, found
  failing on `main` during this work and unrelated to smoke runs, is
  recorded in [ISSUES.md](../ISSUES.md).

## 2026-12-14 07:34:29 +09:00 — `4f6a2a26` Include smoke job log paths in MCP

- **Change:** `internal/mcp/smoke.go` now includes each verdict's `logs`
  in both `rotari_run_summary` and `rotari_wait_run`. The registered state
  directory is replaced by `BASEDIR`, preserving the path to the attempt's
  output within it. Evidence redaction and omission of the trial's settings
  are unchanged. Updated the MCP guide, RUN-29, its status row, and the
  existing unit and binary conformance tests.
- **Reason:** the plan promises log paths alongside each job's verdict in
  MCP, but the initial adapter omitted them even though `smoke.json` held
  them. Its unit test checked only that paths were hidden, not that log
  locations were retained.
- **Plan impact:** completes the planned MCP output without changing trial
  execution, selection, or the CLI, Python, and Web interfaces.
- **Validation:** before the fix, the regression tests failed on missing
  `logs` in the unit test and both MCP tools over stdio; afterwards they
  passed. The unit test covers combined output, split stdout/stderr, and a
  job without logs, while checking that the absolute basedir, evidence
  paths, and trial environment values remain hidden. `go test ./internal/mcp
  ./conformance ./conformance/03-interfaces ./internal/doclinks` passed.
  The full `scripts/check.sh` passed, including vet, typecheck, all Go tests,
  and race tests; in the secondary workspace, `PATH` and `NODE_PATH` used
  the default checkout's existing `node_modules`. Pre-commit passed on all
  changed implementation, test, and documentation files after local
  integration into the default checkout (it cannot run in the secondary
  workspace without `.git`).
- **Remaining:** none for the MCP log-path correction. The real Slurm
  partition trial noted above is still unperformed. Nothing was pushed.
