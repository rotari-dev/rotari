# Plan: Warn When Two Jobs Write the Same Output Path

Created: 2026-12-14 (before implementation)
Status: Proposed; decisions D1–D5 are open.

Fourth of six plans from the 2026-12-13 feedback; the list is in
[scheduler job names](../2026-12-13-scheduler-job-names/plan.md).

## Problem

E-115 and E-116 wrote to the same files as E-72 and E-73 and overwrote
their results. The user notes that rotari now records each attempt's
artifacts and asks for a warning when two runs write the same path.

How the path reached the jobs is not known: whether it was in the command,
an `--env` value, a config file, or computed inside the script. That
decides whether any static check could have caught it. **Ask the user**
(see D1).

## Findings (verified 2026-12-14 on `main` at `95a23ff1`)

- Each submitted attempt records its artifact candidates in
  `artifacts.json` (RUN-9). They are found statically, in this order: the
  command's arguments, shell code and scripts it runs, Python files it
  names, its `--env` and matrix values, its `--output`/`--error`
  destinations, paths declared with `add --artifact`, and config files those
  reference. Discovery is `artifact.Discover`
  ([internal/artifact](../../internal/artifact/)), and recording happens in
  `internal/projectrun/artifacts.go` when an attempt is submitted.
- A candidate is "not a claim that the path exists or was written by the
  job". Candidates mix inputs (datasets, scripts, configs) and outputs, so
  comparing all of them would flag every pair of jobs reading the same
  data.
- Each reference records evidence that hints at its role: the rule
  (`PATH-R1` redirection with its `Direction` `>` or `<`, `PATH-R5` a value
  under a path key or option such as `--output` or `checkpoint_file`,
  `PATH-D1` a log destination, `PATH-D2` declared), and the `Key` it
  appeared under.
- A path computed inside a program (`f"results/{name}.json"`) is never a
  candidate.
- Attempts are spread over every run directory of every project. Comparing
  with past runs means reading many `artifacts.json` files, which is costly
  on NFS.

## Options

- **A. Before the run, from output-like candidates.** When `run`/`retry`
  plans its jobs (preview included), discover each executing job's
  candidates as an attempt would, keep the output-like ones (below), and
  warn when one is also an output-like candidate of another job: in the
  same run, or in an earlier attempt in the basedir. The warning comes
  before anything is overwritten.
- **B. After the fact.** `show` of a job, and the run's completion message,
  name earlier attempts whose output-like candidates it shares. This is
  cheaper, since it reads only on demand, but it reports the overwrite after
  it happened.
- **C. Declared outputs only.** Compare only `add --artifact` paths. This
  is exact, but only as good as the declarations; the agent would have to
  declare every output.

"Output-like" for A and B: a `>`/`>>` redirection target (`PATH-R1`), a
value under a key or option whose name says output (`out`, `output`,
`save`, `dest`, `result`, `ckpt`, `checkpoint`, `log_dir`, `exp_dir`, as a
word in the key), or a declared path (`PATH-D2`). Log destinations
(`PATH-D1`) are excluded: rotari gives each attempt its own.

## Decisions (open)

- **D1. Would a static check have caught E-115/116?** Needs the user's
  answer: where did the overwritten path come from? If it was computed
  inside the script, only C (declared outputs), or a script-side guard,
  helps, and A and B would add noise for no gain.
- **D2. Which option.** Recommended, if D1 says the path was visible: A,
  with B's line in `show` as a later addition. Otherwise C, with guide
  advice to declare outputs with `add --artifact`.
- **D3. Which earlier jobs.** Recommended: the same run's jobs, and the
  latest attempt of each job in the basedir's runs of the last 30 days,
  read through the master run registry instead of listing every project.
  An earlier job with the same fingerprint (a retry or copy of the same
  work) is not a conflict.
- **D4. Prefix overlap.** Recommended: a conflict is the same path, or one
  path inside the other (`exp/e72` and `exp/e72/metrics.json`).
- **D5. Warning or refusal.** Recommended: a warning, shown in the preview
  and when the run starts, never a refusal. Static discovery guesses, and a
  deliberate shared output (an append-only log) must still run.

## Validation (for A)

- Conformance: two jobs with `--out exp/e72` warn at `run` and in
  `--dry-run`, naming both jobs. The same data path as input does not warn.
  A retry of the same job does not warn. A job of an earlier run with the
  same output warns, naming that run.
- Unit tests for the output-like classification.
- A timing of `run --dry-run` against a basedir with many runs.
