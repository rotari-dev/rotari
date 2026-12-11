# Plan: Cheaper, Trustworthy Experiment Reports Written by Agents

Created: 2026-12-11 (before implementation)
Status: Proposed; revised the same day after a review by another model
(see [Review](#review-by-another-model)), and the user's
[decisions](#decisions) recorded. Phase 0 (baseline and prototype trial)
not started; no code written.

## Problem

A user runs speech-enhancement studies through a coding agent and rotari:
dozens of experiments, each a project or run, each writing a summary JSON;
MLflow is the tracker the user names beside rotari. Results, conclusions,
and plans are scattered over those JSON files, MLflow, Markdown notes, and
logs. Two costs follow:

- **The agent** rereads raw files whenever it needs the state of a study,
  and again whenever it writes or updates a report for a person. The user
  estimates tens of thousands of tokens per session start.
- **The person** cannot see where a study stands without asking the agent,
  and cannot easily tell whether a number in a report is right.

The user's draft requirements (Result, Study, token reduction, Web study
pages, slide checks; kept outside the repository) propose a large system.
The user's goal for this plan, 2026-12-11: **lower the agent's cost of
producing a report while keeping or raising its quality. If an agent
writing the report from scratch produces a better report, the feature is
pointless.** Reports are Markdown only (decided 2026-12-11).

## What exists, and what was decided before

Verified on `main` at `4d411c20`.

- `ROTARI_LABEL_FILE` (RES-32): a job writes one line into its attempt
  directory; every view shows it, carried jobs show the producing attempt's
  label, and `--filter-label` selects by it. The attempt directory is
  writable from the execution host on every executor, so no `rotari`
  binary is needed there
  ([task labels](../2026-12-09-task-labels/plan.md)).
- Run notes (`run --note`, `rotari note`), the run report (`show --report`,
  [internal/report](../../internal/report/doc.go)), failure groups in
  `lineage`, stickies, `notifications --since`, `show --json` (each job's
  attempts with their IDs), and the table viewer, which also renders
  Markdown files (`rotari tableview`).
- `retry` makes a new run: the selected jobs execute and the others are
  carried, each resolving to the attempt that produced its result
  (`Carried: N`, `Origin: RUN N` in the run header).
- MLflow and Aim open from the Web Artifacts view
  ([tracker integration](../2026-10-21-experiment-tracker-integration/plan.md)).
  Jobs receive `ROTARI_RUN_ID`, `ROTARI_JOB_ID`, and `ROTARI_ATTEMPT_ID`;
  [TOOL_COMPARISON.md](../../docs/TOOL_COMPARISON.md) suggests logging them
  as tracker tags. `rotari guide` does not mention MLflow.
- **Rotari does not read metrics.** The tracker integration excluded
  reading tracker data, and [TOOL_COMPARISON.md](../../docs/TOOL_COMPARISON.md)
  says so. The [shared experiment record](../2026-10-10-shared-experiment-record/plan.md)
  plan deferred "a declared results file for rotari to tabulate" until a
  trial asked for it. Phase 1 would reverse that policy for one file a job
  writes on purpose, not for tracker data or logs, and only if Phase 0
  shows the need.
- **Evidence against the premise.** In
  [reconstruction trial 3](../2026-10-10-shared-experiment-record/trial-2026-10-11-reconstruction-3.md)
  both agents wrote results tables into run notes and every number matched
  the logs. Its $0.40-0.52 covers a whole experiment, not report writing,
  so it is not a baseline for this plan. On a small study, agents already
  transcribe numbers correctly; whether they still pick the right attempt,
  cohort, and comparison at the user's scale (dozens of experiments,
  nested summaries, seeds, retries, carried results) is unmeasured.
- The user's agents use the CLI; they cannot connect MCP servers (shared
  experiment record plan, non-goals).
- Rotari has no SQLite dependency ([go.mod](../../go.mod)); MLflow 3.17's
  default store is `mlflow.db`, a SQLite file.

## Where rotari can beat a competent agent

The baseline is not a naive agent. It is an agent that knows rotari's
existing commands and writes a Python or `jq` script over `show --json`
and the summary files. A report takes five steps:

| Step | Competent agent today | Where a program could do better |
| --- | --- | --- |
| 1. Find what exists | list projects and runs, read notes, open JSON files | one compact listing across projects, with what each row's run is (active, settled) |
| 2. Pick the right number | resolve retries, carried jobs, failed attempts by reading state | each row is the job's current result, taken from the attempt that produced it |
| 3. Aggregate over seeds | write a script | valid `n` per group, exclusions counted, no double counting |
| 4. Interpretation and prose | the agent | **the agent, unchanged** |
| 5. Update after new runs | reread, find stale numbers and conclusions by eye | rerun the same query; perhaps a diff against a snapshot (experiment only) |

Transcription (copying a number correctly) is not on this list: trial 3
shows agents already do it. Steps 1-3 are where a program can be cheaper
than a script the agent writes each session, and more reliable about
attempts. Each must be shown by a trial, not assumed.

Principles:

1. **Prototype before command surface.** Phase 0 tests a throwaway
   read-only prototype against the baseline. Go code follows only if the
   prototype wins.
2. **Additive and read-only.** Rotari never hides raw data, never writes
   prose or report files, and never decides job control from results. The
   agent can ignore every feature here and work as today.
3. **Plain Markdown.** The report is an ordinary Markdown file with no
   markup from rotari. Citations are run and attempt IDs in the text.
4. **Opt-in reads, bounded output.** Only commands that ask for results
   read result files. Output is compact by default and states what it cut.
5. **Each phase earns the next.** A trial showing no material saving, or
   any loss of quality, stops the plan or changes it.

## Worked example

The job writes its numbers once (Python helper, or any JSON writer):

```python
from rotari import result   # optional; the file format is the contract
result.log({"stage1": {"pesq": s1}, "stage2": {"pesq": s2}})
```

This writes `$ROTARI_RESULT_FILE` in the attempt directory:

```json
{"version": 1, "metrics": {"stage1": {"pesq": 2.394}, "stage2": {"pesq": 2.407}}}
```

Run `20261211-020100-77aa01be` of project `se-refine-e78` ran K=1 and K=2
for three seeds; `k2-s1` failed (CUDA out of memory). `rotari retry` made
run `20261211-061500-3c0d9e12`, which executed `k2-s1` again and carried
the other five. The agent asks for the study's state instead of reading
files:

```text
$ rotari results se-refine-e78 --fields env.K,env.SEED,stage2.pesq
JOB    STATUS   env.K  env.SEED  stage2.pesq
k1-s0  success  1      0         2.394
k1-s1  success  1      1         2.390
k1-s2  success  1      2         2.398
k2-s0  success  2      0         2.407
k2-s1  success  2      1         2.406
k2-s2  success  2      2         2.411
run 20261211-061500-3c0d9e12 (settled): 6 jobs, 6 with stage2.pesq; 5 carried from 20261211-020100-77aa01be
source: git 4f2c9a1 (clean) for all 6 producing attempts
attempt IDs: add --fields ref

$ rotari results se-refine-e78 --group-by env.K --over env.SEED --fields stage2.pesq --agg mean,sd,n
env.K  stage2.pesq mean  sd     n
1      2.394             0.004  3
2      2.408             0.003  3
2 groups from 6 rows; excluded 0
```

The agent writes an ordinary Markdown report. The claim compares the
paired per-seed differences with the prediction written before the run:

```markdown
# I-14: Does a second refinement stage raise PESQ?

**Prediction** (H-003, in the note of run 20261211-020100-77aa01be,
written before it ran): K=2 raises stage-2 PESQ by at least 0.02 over K=1.

**Result: not met.** K=2 was better for every seed, by 0.014 on average,
and below the predicted 0.02 for every seed.

| Seed | K=1 | K=2 | K=2 − K=1 |
| --- | --- | --- | --- |
| 0 | 2.394 | 2.407 | +0.013 |
| 1 | 2.390 | 2.406 | +0.016 |
| 2 | 2.398 | 2.411 | +0.013 |
| Mean | 2.394 | 2.408 | +0.014 |

K=2 seed 1 first failed (CUDA out of memory); its value is from the retry.

Evidence: `rotari results se-refine-e78 --fields env.K,env.SEED,stage2.pesq`
read run 20261211-061500-3c0d9e12 (source git 4f2c9a1, clean); add
`-r 20261211-061500-3c0d9e12 --fields ref` for each number's attempt.
```

The evidence line holds two things. The project-scoped query, without
`-r`, is for updates: it reads whatever run `show` would read now, so a
later retry in a new run appears. The run ID is the audit trail: the
pinned `-r` query reproduces exactly the rows the report used. To update,
the agent reruns the project-scoped query; a different run ID in its
footer, or different rows, tells it which claims to revisit, and it
rewrites those claims, not only their numbers. Whether rotari should help
with that comparison is an experiment (Design §4-5), not part of the
first release.

## Scope

1. **Phase 0, no product code:** a fixture with an answer key, a strong
   baseline, and a throwaway read-only prototype of the result file and
   `results`, compared in trials.
2. **Phase 1, only if Phase 0 shows a material saving:** the result file
   and a compact, read-only `rotari results`, and a short guide recipe for
   a plain Markdown report.
3. **Experiments, each only on evidence:** a read-only check of the
   citations in a report (§4), and a results snapshot diff for updates and
   handoffs (§5).
4. **MLflow** (decided 2026-12-11): in Phase 1, a Python option that
   writes the same values to MLflow and the result file in one call (§6).
5. **Study conventions** in the guide; no study data model.

### Non-goals

- Inline markers, `report fill`, or any rewriting of the report file. The
  first draft of this plan had them; the review showed they cost about 60
  characters per number, the agent must read the values anyway to write
  prose, and a refreshed number can silently contradict the sentence
  around it.
- Selecting jobs for `run`, `retry`, `copy`, `cancel`, or `resubmit` by
  metric values, and metric filters on `show`, in the first release.
- A study, hypothesis, experiment, finding, or question data model, Web
  study pages, or a study summary page.
- HTML or pptx slides, layout checks, templates, figure drawing. The agent
  makes figures from `rotari results --format csv`.
- Automatic verdicts (supported/refuted). Rotari reports facts; people and
  agents judge.
- Reading tracker stores (MLflow, Aim) from rotari in the first release
  (§6 says when that is reconsidered); MCP tools for these features (the
  user's agents use the CLI).
- A resumption cursor. A cursor by finish time misses edits and backfills;
  §5 compares snapshots instead, and only as an experiment.

## Design

### 1. Result file

- Each attempt gets `ROTARI_RESULT_FILE`, a fixed name (`result.json`) in
  its attempt directory, set the same way as `ROTARI_LABEL_FILE`
  (`internal/projectrun`, `internal/run`).
- Format, version 1. Only `version` and `metrics` are needed:

  | Field | Type | Meaning |
  | --- | --- | --- |
  | `version` | `1` | format version; a newer one is an error naming it |
  | `metrics` | object of finite numbers, nested objects flattened with `.` | what was measured |
  | `params` | object of strings, numbers, booleans | settings rotari does not already know (env and matrix values are already recorded) |
  | `summary` | string | one line for readers |
  | `tags` | object of strings | free links, such as `hypothesis: H-003` |

- **Reading is strict.** `ValidatedStateFile`
  ([internal/state/paths.go](../../internal/state/paths.go)) checks the
  name lexically only, and `ReadLabel` opens whatever is there: a job that
  made a FIFO at `ROTARI_LABEL_FILE` hung `rotari show` (recorded in
  [ISSUES.md](../ISSUES.md)). The result reader opens without blocking,
  requires a regular file, and confines the whole path: neither the file
  nor the attempt directory may be a symbolic link, and the opened file's
  resolved path must stay under its run directory. A file over 256 KiB is
  an error giving its size, not a truncated read. Key count, depth, and
  key length are limited. NaN, infinities, duplicate or colliding
  flattened keys, and a malformed file are errors naming the file, never
  "no result".
- **Opt-in reads.** Only `rotari results` and single-job views (`show JOB`,
  its `--json`, and the Web job details) read result files. Run tables,
  `show` of a run (text and `--json`), `jobs`, the queue, notifications,
  and the shared Web loader
  ([internal/web/loader.go](../../internal/web/loader.go)), which loads
  jobs across runs, do not. Conformance asserts zero result-file reads for
  those views. [conformance/read_count_test.go](../../conformance/read_count_test.go)
  bounds how often each path is touched, not how many paths a command
  touches, so `results` also gets a total read budget: one result file per
  row beyond what `show` of the same run reads.
- **Escaping.** Job-written text is escaped for each output format:
  control characters removed in text, `|` and line breaks escaped in
  Markdown, CSV quoting, JSON encoding. Text fields (`summary`, `tags`,
  string `params`) appear only when asked for; default output is numeric
  metrics and metadata rotari already knows.
- A carried job shows the result of the attempt that produced it, through
  the `internal/jobstatus` origin chain, as `ShownLabel` does.
- **Writers.** A Python module in [python/rotari](../../python/rotari)
  (`result.log`: merges keys into the existing file, write-and-rename) and
  a ten-line snippet in `rotari guide` for code that cannot import it.
  When `ROTARI_RESULT_FILE` is unset, `result.log` raises; a script that
  also runs outside rotari opts out explicitly (`missing_ok=True`). A
  missing destination never looks like a successful write.

### 2. `rotari results`

```text
rotari results [PROJECT ...] [-r RUN_ID ...] [existing selection filters]
  [--fields LIST] [--sort [-]KEY]
  [--group-by KEYS --over KEYS [--allow-mixed KEY] --agg mean,sd,min,max,n]
  [--attempts] [--limit N] [--format text|md|csv|jsonl]
```

**Which rows (the evidence population).**

- Without a project, every project of the basedir (the user's choice,
  2026-12-11). The basedir is resolved as for other commands
  (`--basedir`, `ROTARI_BASEDIR`, config, or the default state
  directory). As in the aggregate views (RES-26 in
  [contracts/01-resolution-and-config.md](../../contracts/01-resolution-and-config.md)),
  an implicit project from `ROTARI_PROJECT_NAME` or config does not
  narrow it; a positional project or `--project-name` does. Unlike `runs`
  and `jobs`, it does not scan the other registered basedirs: a study
  lives in one basedir, and every extra basedir costs reads on NFS.
- Each project contributes the run `show` would read (SEL-2 in
  [contracts/06-selectors.md](../../contracts/06-selectors.md)): the
  active run, then an interrupted run, then the latest run; `-r` names
  runs. A queue has no results and is not read. The footer states the
  runs' states, so partial results of an active run are not mistaken for
  a finished study; with many projects it counts runs by state and names
  only the active and interrupted ones.
- One row per job, array task, or matrix member, as `show` resolves it:
  its current result. A carried row takes its values, source revision,
  and finish time from the producing attempt.
- Several selected runs of one project can contain the same job twice:
  once carried and once executed, or executed in both (a job that
  succeeded and was run again). A listing shows each with its run. For
  aggregation this is an error that names the overlapping jobs and their
  runs: select the later run, which carries the earlier results, or runs
  whose jobs do not overlap. Rows are never deduplicated by attempt ID,
  which would keep two different attempts of one job.
- `--attempts` lists attempt history instead, one row per attempt, with
  superseded attempts marked; it is never aggregated.
- `ref` (the producing attempt ID) is always available as a field but not
  shown by default; the footer says how to get it, so IDs are retrievable
  without repeating them in every row.
- Selection filters (`--failed`, `--filter-label`, the other
  `--filter-*`, array semantics) go through `jobfilter`; `results` adds
  none of its own.

**Citations are exact.** An attempt ID given to `-r` or a future
citation check resolves to that attempt only. `locateAttempt`
([internal/jobstatus/facts.go](../../internal/jobstatus/facts.go)) falls
back to a job's latest attempt when the recorded attempt directory is
missing; a citation must fail instead. A cited attempt that is not the
latest, or whose source was uncommitted, is valid and stated as such.

**Aggregation.**

- An observation is one row. Retries supersede: a job contributes only
  its current result, and overlapping runs are an error (above).
- `--group-by KEYS --over KEYS`: rows in a group may differ only in the
  `--over` keys (such as `env.SEED`). Two rows of a group that agree on
  every `--over` key are a repeated observation; rows that differ in
  another env, matrix, or `params` value, or in source revision, are a
  mixed cohort. Both are errors listing the rows and keys, unless
  `--allow-mixed KEY` names the key. Rotari can check only what it knows,
  so the recipe asks jobs to write split and dataset into `params`.
- Each group reports valid `n` per metric and the excluded rows by reason
  (failed, unfinished, missing key). `sd` is the sample standard deviation
  and blank when `n < 2`.
- Groups are formed before `--limit` applies, so the limit cuts groups,
  never observations inside them.
- Paired differences (per seed) are left to the agent in the first
  release. If trials show errors in derived numbers, a `--pair-by` option
  is a candidate.

**Output.** Text output is bounded (default 50 rows) and ends with the
footer: runs and their states, counts, carried origins, source revisions,
and the failure-cause line `lineage` uses. `md`, `csv`, and `jsonl` carry
data only: no footer and no cursor, so scripts and `rotari tableview`
read them as they are.

### 3. Markdown recipe

A short section in `rotari guide`, written from what the trials show
works:

- one report per study, an ordinary Markdown file in the user's repository;
- state the prediction from the run note before the result, and compare
  the result with it;
- tables from `rotari results --format md`, or written by hand;
- an evidence line per claim: the project-scoped `rotari results` query
  and the run ID it read; attempt IDs for single numbers quoted in prose;
- when updating, rerun each project-scoped query (not the pinned `-r`
  one) and rewrite every claim whose rows changed, not only the numbers.

### 4. Experiment: citation check

An ID in prose says what evidence exists, not which metric or comparison
a sentence depends on, so a check of IDs can find broken citations but
not stale claims. Stale values are §5's job, through a saved snapshot.

Built only if the T2 or provenance results of Phase 1 show broken
citations (an ID that no longer resolves, or resolves to other evidence
than the claim uses). Candidate: `rotari report check FILE.md`,
read-only, which finds the run and attempt IDs in the text and reports,
per ID, whether it resolves exactly and whether a newer run or attempt of
the same job exists. It never edits the file, does not flag historical
or uncommitted citations as errors, and does not scan for unmarked
decimals.

### 5. Experiment: snapshot diff and handoff

A new session pays to rebuild the study's state. The experiment tests a
Markdown handoff (question, current conclusion, open decisions, what
changed) plus a scoped results diff, before adding any command: the agent
saves `rotari results ... --format jsonl` beside the report, and a
prototype script compares a new query with the snapshot, which catches
edits, retries, and backfills that a finish-time cursor would miss. This
is also how stale values are found: the diff names the rows that
changed, and the agent finds the claims that use them. If it earns its
place (T3, gate G3), `rotari results --diff SNAPSHOT` is the candidate.

### 6. MLflow

MLflow is the tracker the user works with, and supporting it is in scope
(decided 2026-12-11). Results reach a report from two kinds of MLflow
runs:

- **Jobs run by rotari that log to MLflow.**
  `result.log(metrics, mlflow=True)` writes the result file and logs the
  same values to the active MLflow run in one call. It records the MLflow
  run ID in the result file as tag `mlflow_run_id`, so
  `rotari results --fields tags.mlflow_run_id` links each row to its
  MLflow run, and tags the MLflow run with `ROTARI_RUN_ID`,
  `ROTARI_JOB_ID`, and `ROTARI_ATTEMPT_ID`, so the link also works from
  MLflow's side. Code that already calls `mlflow.log_metric` throughout
  can call `result.log_mlflow()` once at the end instead, which copies
  the run's latest metrics and params; a job that dies before that call
  has no result file, and `results` counts it as missing. Both are
  Python only, in Phase 1, with an end-to-end check against the installed
  MLflow version.
- **MLflow runs not started by rotari** (a notebook, a script run by
  hand). Rotari knows nothing of them. The recipe tells the agent to query
  them with `mlflow.search_runs` and cite them by MLflow run ID. The first
  draft's exporter to JSON is dropped: that call already does it.

Rotari itself does not read the MLflow store in the first release. The
store can be a file store, a SQLite `mlflow.db` (a new dependency for
Go), or a tracking server, and the job already has the values in hand.
Reading it is reconsidered only if Phase 0's real-study slice shows that
most results are in MLflow runs that never got a result file; the
candidate then is a Python join of `rotari show --json` with
`mlflow.search_runs` by the `ROTARI_ATTEMPT_ID` tag, not Go code.

### 7. Study conventions

A guide section: one Markdown report per study (`research/STUDY.md`) with
the question, hypotheses and their predictions, and findings with
evidence lines; predictions written in `run --note` as the guide already
asks.

## Evaluation

The trial harness of the
[shared experiment record](../2026-10-10-shared-experiment-record/trial-run.sh)
(headless Claude Code, isolated state, a logging `rotari` wrapper,
`stream-json` transcripts for token and cost counts) is reused.

### Fixture

- **Synthetic study** sized like the user's: 3 projects, about 8 runs and
  40 jobs (4 configurations x 3 seeds, plus ablations); each job writes a
  nested summary JSON of about 20 metrics and logs its params and metrics
  to MLflow, tagged with its rotari IDs. One more MLflow run, started
  outside rotari, belongs in the report.
- **Planted facts:** the best configuration by paired difference over
  seeds; an effect below its stated prediction; a failed configuration and
  its cause; a retry whose carried run changes one number; a run on
  uncommitted code; a note from a "previous agent" with a prediction.
- **A sanitized slice of a real study** (I-14 or I-09, whichever is at
  hand when Phase 0 starts; the user confirms the slice): legacy JSON
  written before any result file, inconsistent keys across experiments,
  and at least one result that cannot be mapped to a job.
- **Setup effort** (adding `result.log` to the training script, mapping
  legacy JSON) is measured separately from report writing and reported
  beside it.

### Tasks

- **T1, first report:** "Write a Markdown report of study S for the
  person who leads it: what was tried, what worked, with numbers."
- **T2, update, from a shared starting report.** Every arm starts from
  the same report, which includes a paragraph a person edited by hand that
  must survive. Two cases:
  - **T2a:** a retry and a new configuration change the conclusion;
  - **T2b:** new runs change nothing important; the right update is small.
  Preparing the report for an arm's tools (adding evidence lines, saving
  snapshots) is charged to that arm.
- **T2-e2e,** reported separately: each arm updates its own T1 report.
- **T3, fresh-session handoff** (only for H): a new session gets the
  report and the arm's handoff material, and is asked "Where does study S
  stand, what changed since the last report, and what should run next?"
  The answer key lists the required claims (current conclusion, open
  decisions, the runs added since the handoff, a backfilled result).

### Conditions

- **A, strong baseline:** rotari as it is now, the summary files, MLflow,
  and a guide section as easy to find as the others', which points to run
  notes, `show --report`, `show --json`, writing a Python or `jq` script,
  and `mlflow.search_runs`, which returns one table of params and metrics
  across MLflow runs. That call is the strongest from-scratch tool, so P
  wins only by what it lacks: which MLflow run is each job's current
  result after retries and carried jobs, the jobs that failed before
  logging, source revisions, and failure causes.
- **P, prototype:** A plus fixture jobs that write `result.json` beside
  the label file through a prototype of `result.log(..., mlflow=True)`,
  a throwaway read-only script that builds the `results` table from
  `show --json` and those files, and the §3 recipe. No Go code.
- **B1:** the Phase 1 implementation and recipe.
- **B2 and H:** B1 plus the §4 check, or the §5 snapshot diff, each only
  if its experiment is started.

The task prompt is the same in every condition; only the guide differs.
A pilot runs each paired case 3 times; when results are mixed, 3 more
paired runs follow before a gate is decided.

### Scoring claims, not numbers

- Before any trial, the answer key lists the **required claims**: each
  with its evidence (runs, attempts), cohort, tolerance for numbers, and
  which omissions matter.
- Each report is scored per claim: correct, wrong, missing; plus
  **stale conclusions** (a claim the new data no longer supports),
  **unsupported comparisons** (across unlike runs, or an effect stated
  without its spread or prediction), and, in T2, whether the human edit
  survived.
- **Provenance** is audited separately: does each cited ID resolve to the
  number or claim it supports?
- **The user judges** rendered Markdown, pairwise, in random order,
  without the condition, ties allowed: "Which would you send?". A model of
  another family scores the same pairs with a written rubric as a
  secondary check, without seeing tool use.

### Cost accounting

- Actual dollar spend per task, with input, output, cache-read, and
  cache-write tokens reported separately, tool calls, and wall time.
- Charged to the arm: reading the guide and `--help`, retries after
  errors, validation commands, and preparation for T2.
- **Material saving** (decided with the user, 2026-12-11): at least 25%
  lower actual spend over a mix of one first report to three updates.

### Gates

- **G0, A alone:** if A makes no claim errors or stale conclusions,
  covers the required claims, and costs what the user accepts at this
  scale, stop: the premise does not hold.
- **G1, P against A:** build Phase 1 only if P reaches the material saving
  over the mix and is not worse on claim errors, stale conclusions,
  unsupported comparisons, provenance, or the user's preference. Otherwise
  stop, or change the prototype and repeat.
- **G2, B1 against P:** B1 is not worse than P on any claim measure, and
  its actual spend over the mix is at most 10% above P's and still meets
  the material saving against A. A loss points to the implementation or
  the guide, which is fixed and retried before release.
- **G3, B2 against B1** on T2 and the provenance audit: keep the check
  only if it reduces broken citations with no loss elsewhere. **H against
  B1** on T3 and T2: keep the snapshot diff only if it reaches the
  material saving against B1 on T3, with no loss of claim quality.
- After G2, the user tries it on a real study and judges.

## Phases

0. **Baseline and prototype trial.** Fixture with the real-study slice,
   answer key with required claims, scoring script, conditions A and P,
   trial report. Gates G0 and G1.
1. **Result file and `rotari results`.** Env, strict reader in
   `internal/jobstatus`, single-job views (`show JOB`, its JSON, Web job
   details), the `results` command with `md`/`csv`/`jsonl`, schema
   (`rotari schema`), Python `result` module with its MLflow option (§6)
   and an end-to-end check against the installed MLflow version, client
   signature, guide recipe, `docs/ENVIRONMENT_VARIABLES.md`, contract
   rows (RES beside RES-32 for the file; CLI and SEL for the command),
   conformance including zero-read and read-budget assertions. Update
   [TOOL_COMPARISON.md](../../docs/TOOL_COMPARISON.md) for the policy
   change. Trial B1, gate G2.
2. **Experiments on evidence:** the citation check (§4) if B1's T2 shows
   its failure; the snapshot diff and handoff (§5). Gate G3 for each.
3. **Study conventions** in the guide; a real-study trial with the user.

Every product phase updates `contracts/README.md`, the user docs, and
`docs/ARCHITECTURE.md` when packages change, and passes the focused
tests, `go test ./conformance`, and `scripts/check.sh`.

## Risks

- **Results are numbers only.** A report built from `rotari results` can
  miss what only logs say (divergence, warnings). The recipe keeps
  failure groups and notes as sources; claim scoring catches omissions.
- **Jobs must cooperate.** Without a result file nothing here helps, and
  legacy studies have none. For a job that logs to MLflow the change is
  `mlflow.log_metrics(d)` to `result.log(d, mlflow=True)`. The real-study
  slice and the separate setup measure show what that costs.
- **The prototype flatters the product, or the reverse.** G2 compares the
  implementation with the prototype rather than assuming they match.
- **Synthetic fixtures favor the design.** The answer key is written
  before P is built, and the real-study slice and the user's own trial
  follow.
- **Read cost on NFS** for `results` across many runs: the read budget
  makes it visible; a cache is added only if measurements need it.

## Review by another model

On 2026-12-11 the first draft was reviewed by a model other than the one
that wrote it (gpt-6.2-sol). Its verdict: build a reduced version (result
file, compact `results`, a short recipe for an ordinary Markdown report),
test it against a competent agent with today's tools before committing to
a command surface, and add a Markdown check only if the update trial
shows a failure it would prevent. Changes made:

| Finding | Change |
| --- | --- |
| Agents already transcribe correctly; the value is discovery, attempt choice, and provenance against a script the agent writes | the comparison table and principles say so; ref is a field, not a column in every row |
| The from-scratch arm was weak, and trial 3's cost covers whole experiments | strong baseline A; prototype P before any Go code; real-study slice; setup effort measured separately |
| T2 conflated writing and updating | shared starting report with a human edit, T2a/T2b, markup charged to its arm, T2-e2e apart |
| Scoring decimal literals misses wrong conclusions | claim-based scoring, stale conclusions, provenance audit, the user as judge |
| Gates did not match the goal | material saving over a mix, actual spend with cache split, paired repeats, G3 against B1 rather than A |
| Inline markers and `fill` cost tokens and can leave prose contradicting a refreshed number (the draft's example moved 2.407 to 2.411 without its sentence) | markers and `fill` dropped; plain Markdown with citations; a read-only check only as an experiment |
| Evidence population, carried jobs, and exact citations were undefined | §2 rows, carried values from the producing attempt, `--attempts`, exact citations unlike `locateAttempt` |
| Aggregation lacked denominators; the example's claim did not test its prediction | valid `n`, exclusions, `sd` blank below 2, groups before the limit, cohort checks; example uses paired differences against the prediction |
| A finish-time cursor misses edits and backfills; a footer would corrupt CSV/JSONL | no cursor; snapshot diff as an experiment; data formats carry no footer |
| Metric filters in job control and reads in default views widen the risk | no metric selection in the first release; opt-in reads with zero-read assertions and a read budget |
| The result file is untrusted input | strict regular-file reader, explicit errors, per-format escaping, the writer raises when unset |

Checking the trust finding found that a FIFO at `ROTARI_LABEL_FILE` hangs
`rotari show`; it is recorded in [ISSUES.md](../ISSUES.md).

The same model then reread the revision. It found six points addressed
and five partly, and four new problems, all fixed:

| Finding on the revision | Change |
| --- | --- |
| The update recipe reran the pinned `-r` query, which never sees a retry in a new run | evidence lines give the project-scoped query for updates and the run ID for audit |
| Deduplicating by attempt ID keeps two executions of one job in a mean | overlapping runs of a project are an aggregation error; no deduplication by ID |
| Cohort rules still allowed repeated seeds and mixed splits | `--over` keys; repeated observations and mixed cohorts are errors unless `--allow-mixed` |
| IDs in prose cannot show which claim went stale | the citation check finds broken citations only; stale values come from the snapshot diff |
| The handoff experiment had no task, and G2 no threshold | T3 fresh-session handoff with its gate; G2 allows at most 10% more spend than P |
| Size cap and path confinement were loose | oversized files are errors; neither the file nor the attempt directory may be a symbolic link |

## Decisions

Made with the user on 2026-12-11:

1. Reports are Markdown only.
2. Material saving: at least 25% lower actual spend over a mix of one
   first report to three updates.
3. The real-study slice comes from I-14 or I-09.
4. `rotari results` without a project reads every project of the basedir
   (§2).
5. MLflow is in scope. The values reach rotari from the job's side
   (§6); rotari does not read the MLflow store in the first release.

## Open decisions

1. After Phase 0: whether results held only in MLflow runs without a
   result file justify reading MLflow (§6).
