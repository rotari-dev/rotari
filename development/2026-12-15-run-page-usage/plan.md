# Plan: Per-Job Usage on the Run Page, `run-id`/`job-id` Usage Keys, and Usage Page Pickers

Created: 2026-12-15 (before implementation)
Status: done. Complete. The user confirmed D1, D5, D9, and D11, then approved
implementation with “go.” The implementation and final validation are complete.

Builds on [Usage in the Web UI](../2026-12-14-usage-web-ui/plan.md) (its D2:
the browser computes no figure),
[CPU and resource metrics in Usage](../2026-12-14-usage-cpu-resources/plan.md),
and [GPU time by tag](../2026-12-14-gpu-time-by-tag/plan.md), which defined
the `--by` keys.

## Problem

1. **Run page.** A user looking at a run wants each job row to be able to
   show what the job used: CPU core-hours, GPU hours, and the counts behind
   them. Today these figures exist only on the global Usage page and in
   `rotari usage`, and neither can be narrowed to one run.
2. **Grouping by run or job.** `rotari usage` groups by tag keys and by
   `project`, `script`, `stage`, and `job-name`, but not by run or job,
   although every counted attempt already knows both. Worse,
   `--by run-id` is accepted and silently puts everything under `(none)`.
3. **Usage page controls.** The Usage page's Project control is a text field.
   The user has to know and type the project name; a pull-down is wanted.

## Findings (verified 2026-12-15 on `main` at `9dbeb90f`)

### Run page

- The run page's job table (`runJobColumns`,
  [web_app_core.js](../../internal/webui/assets/web_app_core.js) line 2086)
  has GPUs (`auto`) and Duration columns, but no CPU count, CPU core-hours,
  or GPU hours. `/api/run` gives each attempt `cpus`/`gpus` with their
  sources, start and finish times, and an `elapsed` display string; it has no
  hour fields ([models.go](../../internal/web/models.go) `Job`, `Attempt`).
- Rows come from `web.LoadJobs` ([loader.go](../../internal/web/loader.go)
  line 208), one per `model.QueueToJobs` job, so array tasks and matrix
  members are rows of their own. A result without a job in the snapshot is
  appended without attempts. A row shows its latest attempt by default; the
  attempt menu selects an older one (`selectJobAttemptFields`, line 2072),
  and the row's Duration and GPUs follow that choice.
- Duration (`jobElapsed`, [times.go](../../internal/web/times.go) line 14)
  falls back to `submitted_at` when there is no start. For a carried job, it
  measures the origin attempt. `rotari usage` excludes unstarted attempts,
  and counts a carried result in neither run.
- The GPUs cell (`attemptGPUs`, line 2569) falls back to the job spec,
  marked `(assumed)`, when the attempt recorded no count. `rotari usage`
  multiplies only recorded counts. These include the wrapper's `assumed`
  source when `--assume-*` was used.
- Both sides read the same times. `jobstatus.ListAttempts`
  ([attempt_facts.go](../../internal/jobstatus/attempt_facts.go) line 39),
  which the run page uses, and usage's `readAttempt`
  ([usage.go](../../internal/usage/usage.go) line 511) both take
  `started_at` from `status.json`, and `finished_at` from its file and then
  `status.json` (`attemptTimestampSources`,
  [attempts.go](../../internal/state/attempts.go) line 254). They differ in
  error handling: usage fails the whole report on a missing or invalid time,
  while `ListAttempts` leaves the field empty.
- The Usage page's attempt rows link to `/project/P/run/R?job_id=J`, which
  only highlights the row.
- A static export builds the run page from the same Go loader, so figures
  computed in Go also appear there. A static export has no Usage page
  (WEB-77).

### Usage keys

- `validBy` (usage.go line 221) accepts the built-in keys or any
  `model.ValidTagKey`; `byValue` (line 568) treats a non-built-in key as a
  tag. A trial on 2026-12-15 gave these results:
  - `rotari usage --by run-id`, `--by job-id`, and `--by run` exit 0, with a
    single `(none)` group.
  - `/api/usage?by=run-id` answers 200 with the same group.
  - `--by 'run id'` is refused (exit 1, `invalid --by key`), and
    `by=run%20id` gets 400.
- Tag keys have no reserved names (`ValidTagKey`,
  [tags.go](../../internal/model/tags.go) line 87). Built-in keys therefore
  already shadow a tag with the same name, and a new built-in key would
  shadow existing tags called `run-id` or `job-id`.
- Usage's `Attempt` already carries `run_id`, `run_name`, `job_id`, and
  `job_name`. `jobIdentity` (line 168) already counts jobs per
  basedir/project/run.
- Run IDs are the UTC start second plus 32 random bits (`NewRunID`,
  [run_order.go](../../internal/state/run_order.go) line 21), so in practice
  they are distinct across projects.
- Job IDs are not unique per run. In the trial, after `retry`, job
  `2a962d78e` appeared in both runs. A copy into another project also keeps
  the IDs (`TestCopyPreservesSourceJobIDs`). Grouping by `job-id` alone
  therefore merges runs, and possibly projects.
- `ScanAttempts` (line 280) counts attempts whose `started_at` is inside the
  window, and skips runs that finished before it.
- Every `--run-id` and `--job-id` flag defaults to `ROTARI_RUN_ID` and
  `ROTARI_JOB_ID` ([cli_spec.go](../../cmd/rotari/cli_spec.go) line 55).
  Both are set inside every job
  ([ENVIRONMENT_VARIABLES.md](../../docs/ENVIRONMENT_VARIABLES.md) line 41).
  `usage` has no such flag today; its `--basedir` and `--project-name`
  already take their environment defaults.

### Usage page

- Project is `<input type="search" list="usage-project-names">`
  ([web_app_usage.js](../../internal/webui/assets/web_app_usage.js) line
  175). Its suggestions are only the projects of attempts in reports loaded
  since the page opened (lines 367–378). This has three consequences:
  - A page opened with `project=P` suggests only P.
  - A project with no attempt in the window is never suggested.
  - The State directory choice does not narrow the suggestions.
- Grouping, window, state directory, and measure are already `<select>`s. A
  custom window is free text.
- `/api/projects?basedir_id=ID` lists one basedir's project names
  (`handleWebProjects`, [webui.go](../../internal/webui/webui.go) line 1266);
  the sidebar already calls it per basedir. No endpoint lists every
  basedir's projects at once.
- Without `basedir`, `project=P` covers P in every basedir that has it
  (`usage.Scopes`, usage.go line 233), as the CLI does.
- Neither the CLI nor `/api/usage` has a run filter (`usageParameters`,
  [usage.go](../../internal/webui/usage.go) line 146).

## Proposal

1. **One measurement.** `internal/usage` exports a per-attempt measurement:
   wall seconds, CPU and GPU counts with their sources, core-hours, GPU
   hours, and outcome. Usage's scan and the run page's loader both call it,
   so a run page cell and `rotari usage` cannot disagree.
2. **Run page.**
   - `/api/run` gives each attempt its measurement, and each job its total
     over this run's attempts.
   - The job table gains CPUs, CPU core-hours, and GPU hours columns, chosen
     in the existing Columns menu.
   - The run's summary shows the run's totals and links to the Usage page
     narrowed to the run.
3. **Keys and filter.**
   - `rotari usage --by run-id` and `--by job-id` become built-in keys.
   - `--run-id ID` narrows the report to one run; `/api/usage?run=ID` does
     the same.
   - A key that matches nothing in the window is warned about instead of
     silently giving `(none)`.
4. **Usage page.**
   - Project becomes a pull-down of the projects in the chosen state
     directories.
   - A Run pull-down appears once a project is chosen.
   - Run and job groups are labelled with their names and linked to the run
     page.

## Decisions

- **D1. Which attempt a row's figures describe.** Confirmed:
  - The cells follow the attempt the row shows (the latest by default, or the
    one chosen in the attempt menu), as Duration and GPUs already do.
  - When the job has more than one counted attempt in the run, the cell adds
    a second line with the job's total over them, e.g. `Σ 3 attempts: 5.2`.

  For example, with 4 CPUs, a 2-hour failed attempt and a 3-hour successful
  retry show `12.0` core-hours for the latest attempt and
  `Σ 2 attempts: 20.0` for the total. Selecting the older attempt changes
  the first line to `8.0`, but not the total. This keeps the selected
  attempt's figures aligned with its Duration while still showing retry
  cost.
- **D2. Where figures come from.** Recommended:
  - An exported pure function in `internal/usage` (e.g.
    `MeasureAttempt(AttemptInput, now) (Measure, error)`). It takes the start
    and finish text, whether the attempt finished, the recorded counts with
    their sources, and the result.
  - `readAttempt` and `web.LoadJobs` both call it. The loader passes the
    `jobstatus.AttemptFacts` it already reads, so the run page's periodic
    reload reads no extra files.
  - JavaScript computes nothing.
  - An invalid or missing time still fails `rotari usage`, as now. On the
    run page it shows that attempt's error text in its cells, rather than
    failing the page or leaving the cells blank.
- **D3. Which counts multiply.** Recommended: only recorded counts,
  including the wrapper's `assumed` source, exactly as `rotari usage` does.
  - An attempt without a recorded count shows `unknown` hours.
  - The GPUs column keeps its job-spec fallback for display, but hours never
    use it.

  Alternative: multiply the spec fallback, which would disagree with
  `rotari usage`.
- **D4. Variants.** Recommended:
  - **Running attempt:** measured to the time `/api/run` was built, marked
    `running`, and updated on each poll.
  - **Unstarted attempt:** `-`.
  - **Carried job:** shows the origin attempt's figures marked
    `carried from RUN`, but adds nothing to this run's total or to
    `--by run-id` for this run.
  - **Result without a snapshot job:** `-`.
  - **Array tasks and matrix members:** rows of their own; there is no
    parent sum, and the matrix panels are unchanged.
- **D5. Columns and visibility.** Confirmed:
  - Add `cpus` (`auto`, like `gpus`), plus `cpu_hours` ("CPU core-hours")
    and `gpu_hours` ("GPU hours"), which start hidden. The Columns menu turns
    them on, and the choice is remembered per browser.
  - No separate wall-time column: Duration stays, and an hours cell's title
    explains `wall × count`.

  This avoids making an already wide table wider by default. Users who want
  the figures can enable the columns once in Columns.
- **D6. Run totals and link.** Recommended:
  - The run's summary shows the CPU core-hours and GPU hours of the attempts
    executed in the run, and how many attempts have unknown counts.
  - The summary links to
    `/usage/?basedir=ID&project=P&run=R&by=job-id`.
  - A static export shows the totals and hides the link.
- **D7. Key names and shadowing.** Recommended:
  - Add the hyphenated built-in keys `run-id` and `job-id`, like
    `job-name`. Group values are the IDs.
  - The CLI table prints the IDs. The Usage page labels a run group with its
    run name and a job group with its job name (both are in `attempt_list`),
    and links them to the run page.
  - Built-in keys win over same-named tags, as `project` does today, and
    `usage` warns when a counted job has a tag named like a built-in key.
  - `run-name` is not added, because names repeat.

  Alternative: reserve built-in names in tag validation, which breaks
  existing tags.
- **D8. `job-id` across runs.** Recommended: keep the plain ID, and document
  that it merges runs and copied projects. The docs and the Usage page offer
  `--by run-id --by job-id` for one job per run.

  Alternative: an implicit project/run/job composite, rejected because a
  key's meaning would then differ from its name.
- **D9. Run filter.** Confirmed:
  - `rotari usage --run-id ID` takes no environment default, like
    `--success`, so `rotari usage` inside a job does not narrow to that
    job's run unnoticed.
  - It needs a project (argument, `--project-name`, or
    `ROTARI_PROJECT_NAME`), and an unknown run is an error.
  - `/api/usage?run=ID` needs `project`.
  - With a run and no explicit `--since`, the window is the whole run. An
    explicit `--since` narrows it, and the JSON gives `run_id`.

  This makes a run-specific report include old attempts without requiring
  the user to know or calculate the run's age. An explicit `--since` remains
  available when a narrower window is wanted.
- **D10. Keys that match nothing.** Recommended: a key that is neither
  built-in nor a tag key of a counted job is a warning, not an error. The CLI
  prints it on stderr, the JSON gives it in `warnings`, and the Usage page
  shows it. A tag may legitimately be absent from a window. An error would
  break `--by idea` on a window without tagged jobs.
- **D11. Project pull-down.** Confirmed:
  - A `<select>` with **All projects** and the project names from
    `/api/projects?basedir_id=`. With All state directories, it lists the
    union over the existing registered basedirs, fetched in parallel when the
    page opens and when the state directory changes. A basedir whose list
    fails is named with the other problems.
  - A name found in several basedirs is listed once with
    `(N state directories)`, because `project=P` covers each of them.
  - A project from the URL that is not listed stays selected, marked
    `not found`; the API refuses it with the reason, as today.
  - A projects list that cannot be read falls back to the text field rather
    than offering an empty pull-down.
  - If the chosen project is not in a newly chosen state directory, the
    choice resets to All projects and the status line says that it reset
    because the project is not present there. For example, choosing state
    directory `b2` while `Q` is selected, when `Q` exists only in `b1`,
    switches Project to All projects and shows `Q` is not in `b2`.

  Alternative: keep the text field and fill its suggestions from
  `/api/projects`. That still requires typing to discover names.
- **D12. Run pull-down.** Recommended:
  - It is shown once a project is chosen. It offers **All runs** and the
    project's runs newest first, each labelled with its name or ID and its
    start, from the run list `/api/project` already serves.
  - Choosing a run sets `run`, and Window shows **Whole run** until it is
    changed (D9).
  - The pull-down is enabled only when the project resolves to one basedir:
    a chosen state directory, or a name in only one. Otherwise it is
    disabled, with "choose a state directory".
- **D13. Interfaces.** Recommended:
  - **CLI:** the new keys, `--run-id`, and the warnings.
  - **`show --json`:** attempts gain `wall_seconds`, `cpu_hours`, and
    `gpu_hours` from the same function, and a job gains its run totals.
  - **`show` text tables:** unchanged, left for later.
  - **Web API:** `/api/run` and `/api/usage` as above.
  - **Python client:** `client.show()` returns `show --json`, so it gains
    the fields. The generated CLI wrapper is regenerated for `usage
    --run-id` (`scripts/generate_python_cli.py`).
  - **MCP:** has no usage tool, so it is unchanged.
  - **Static export:** run page columns and totals, but no Usage link.
  - **Read-only servers:** everything is read-only, so they get it all.

## Implementation phases

1. **Shared measurement.**
   - Extract `MeasureAttempt` from `readAttempt` and keep `rotari usage`
     output identical. CLI-38 conformance stays unchanged.
   - Add unit tests for running, unstarted, unknown and assumed counts,
     zero GPUs, invalid times, and finish before start.
2. **Keys and warnings.**
   - Add `run-id` and `job-id` to `validBy` and `byValue`, with the
     shadowing and no-match warnings (D7, D10).
   - Update `cli_spec.go`'s `--by` description, the generated CLI
     reference, [INSPECT.md](../../docs/INSPECT.md#aggregate-usage-by-tag),
     and CLI-38 or a new CLI-42.
   - Add a conformance test that a retried job is one group per run under
     `--by run-id --by job-id` and one group under `--by job-id`.
3. **Run filter.**
   - Add `--run-id` (command-line only), the API's `run`, the whole-run
     window, and a cache key that includes the run. Refuse a run without a
     project, an unknown run, and an empty `run`.
   - Extend WEB-76 and WEB-77, and `TestUsageAPIMatchesTheCLI`.
4. **Run page.**
   - Add measurement fields to `web.Attempt` and per-run totals to
     `web.Job` (`internal/web/models.go`), filled in `LoadJobs`.
   - Add the columns, cells, and second-line totals in `web_app_core.js`,
     and the run summary totals and link.
   - Extend `TestWebRunJobsTable` (jsdom) and the static export test.
   - Add a new WEB-80: each row's figures equal `rotari usage
     --project-name P --run-id R --by job-id --attempts` for that job.
5. **Usage page pickers.**
   - Add the Project and Run pull-downs, and the run and job group labels
     and links, in `web_app_usage.js`.
   - Extend `TestUsagePage`, and update the Usage page notes in
     [contracts/05](../../contracts/05-web-assets-and-static-export.md) and
     [WEB.md](../../docs/WEB.md).
6. **Machine output and wrap-up.**
   - Add the `show --json` fields, regenerate the Python CLI and API docs,
     and update [ARCHITECTURE.md](../../docs/ARCHITECTURE.md) if the call
     flow changes, plus the `contracts/README.md` rows.
   - Run `scripts/check.sh`.

Phases 1–3 can land without UI changes. Phase 5's Project pull-down does not
depend on the others and could land first.

## Variants to cover

| Variant | Row figures | Run total / `--by run-id` |
| --- | --- | --- |
| Plain job, one attempt | that attempt | counted |
| Retried job, latest shown | latest, plus Σ over attempts | every attempt counted |
| Retried job, older attempt selected | that attempt, plus Σ | every attempt counted |
| Failed / cancelled attempt | its figures | counted, split by outcome |
| Running attempt | to load time, `running` | counted to now |
| Pending / unstarted | `-` | not counted |
| Carried job (whole or array tasks) | origin attempt, `carried from RUN` | not counted in this run |
| Array task, matrix member | own row | counted |
| Unknown count | `unknown` hours | wall only; unknown counter |
| Assumed count (`--assume-*`) | hours, `assumed` | counted |
| Result without snapshot job | `-` | not counted |
| Static export | shown | totals shown, no Usage link |
| Other basedir (`/_basedir/ID`) | shown | link carries `basedir` |
| Project in several basedirs | — | Run pull-down disabled until a basedir is chosen |

## Non-goals

- Process CPU or GPU utilization; these remain allocated resource-hours.
- Usage in matrix panel cells, usage charts over time, and a `run-name` key.
- Filtering the Usage page by a tag value or by clicking a group. These can
  follow once the pull-downs exist.
- New columns in `show`'s text tables.

## Validation

- Unit tests in `internal/usage`, `internal/web`, `internal/webui`, and
  `cmd/rotari` with `-run` and `-v`. Run the jsdom page tests with
  `NODE_PATH` pointing at the default checkout's `node_modules`.
- `go test ./conformance` for CLI-38/42 and WEB-76/77/80.
- A manual trial with `XDG_CONFIG_HOME`, `XDG_STATE_HOME`,
  `ROTARI_MASTERDIR`, and `ROTARI_BASEDIR` in a temp dir. It should have a
  retried job, a failure, a carried job, `--assume-gpus`, and two projects in
  two basedirs. Compare the run page rows (rendered with jsdom) with
  `rotari usage --run-id`.
- Pre-commit on the changed files, then `scripts/check.sh`.

## Implementation status

- Shared per-attempt measurements, `run-id`/`job-id` grouping and
  run-scoped CLI/API filtering are implemented.
- Run page usage columns/totals and Usage page Project/Run pickers are
  implemented and have focused browser tests.
- `show --json` exposes shared per-attempt measures and per-job totals.
- Contracts and user documentation have been updated. Focused package and
  conformance tests pass; `scripts/check.sh` passes vet, Web UI typecheck, the
  full Go suite, and the race suite. Pre-commit, generated-document checks,
  README sync, and strict MkDocs build also pass.
