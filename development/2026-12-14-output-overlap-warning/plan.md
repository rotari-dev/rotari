# Plan: Warn When Two Jobs Write the Same Output Path

Created: 2026-12-14 (before implementation)
Revised: 2026-12-14 — D1 answered by the user: the path was built inside the
script, so the plan now centres on recording the files each attempt
changed (option D).
Revised: 2026-12-14 — D2–D8 decided as recommended; D9 (Web UI) added at
the user's request and accepted.
Status: done. Implemented (2026-12-14); see "Implemented" for deviations.

Fourth of six plans from the 2026-12-13 feedback; the list is in
[scheduler job names](../2026-12-13-scheduler-job-names/plan.md).

## Problem

E-115 and E-116 wrote to the same files as E-72 and E-73 and overwrote
their results. The user notes that rotari now records each attempt's
artifacts and asks for a warning when two runs write the same path.

**How the path reached the jobs (the user's account, 2026-12-14).** The
script `se-streaming-hallucination/scripts/exp_v3_lookahead.py` at
`e9ecafe` chose its summary name from `LA_MODE`, hard-coded as
`summary_e72.json` or `summary_e73.json`, and wrote `results/{name}` and
`results/{name with summary→rows}`. The command was
`bash scripts/run.sh exp_v3_lookahead.py`, with no path in its arguments.
The user may have passed `SUM_NAME` and `EXP_ID` with `--env`, which that
version did not read; if so, the declared path (`summary_e115.json`) and the
written one (`summary_e72.json`) differed. The script's fix (`02da1ce`)
reads `SUM_NAME`. Nothing in the job's definition named the path written,
so only a record of the files each attempt actually changed could have
caught it.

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
- **D. Record what each attempt changed (the user's suggestion).** The job
  wrapper, a `/bin/sh` script on the execution host, creates a marker file
  in the attempt directory just before the command starts. After the
  command ends, it lists the files in the watched directories that are newer
  than the marker (`find DIR -newer MARKER -type f`) into the attempt's
  `written.txt`. The marker and the job's files share the filesystem's
  clock, so the clocks of the coordinator and the compute node do not
  matter. This needs neither root nor inotify, which sees only one host's
  writes on NFS, nor a rotari binary on the compute node. The coordinator
  then compares the list with other attempts' lists and warns about paths
  another job also wrote. This catches the E-115/116 case, including an
  `--env` value that names a different path than the one written.
- **C. Declared outputs only.** Compare only `add --artifact` paths. This
  is exact, but only as good as the declarations; the agent would have to
  declare every output.

"Output-like" for A and B: a `>`/`>>` redirection target (`PATH-R1`), a
value under a key or option whose name says output (`out`, `output`,
`save`, `dest`, `result`, `ckpt`, `checkpoint`, `log_dir`, `exp_dir`, as a
word in the key), or a declared path (`PATH-D2`). Log destinations
(`PATH-D1`) are excluded: rotari gives each attempt its own.

## Decisions (D2–D9 decided 2026-12-14, as recommended)

- **D1. Would a static check have caught E-115/116?** Answered 2026-12-14:
  no. The path was built inside the script, so A and B could not have seen
  it.
- **D2. Which option.** Recommended: D. A, B, and C are not pursued: A and
  B could not have caught the case that happened, and C depends on
  declarations that can be wrong, as the `--env` here may have been.
- **D3. Which directories are watched.** Walking the whole working
  directory can be slow (a repository with data or checkpoints) and lists
  unrelated files. Recommended: the directories named by a new
  configuration value, `watch-dirs` (for example `["results"]` in the
  workspace's `.rotari.toml`), relative to the job's working directory,
  plus the directories declared with `add --artifact`. With none set,
  nothing is watched and nothing changes for other users. A walk stops at
  10,000 listed files and says so in `written.txt`.
- **D4. Concurrent jobs.** Two attempts running at the same time in the
  same directory both see each other's files as newer than their markers,
  so their lists cannot tell who wrote what. Recommended: a path in the
  lists of two attempts whose run times overlap is reported as "written
  while both ran", not as one overwriting the other. A path in the list of
  an attempt that started after another attempt with it had ended is an
  overwrite.
- **D5. Which earlier attempts are compared.** Recommended: the attempts
  of the last 30 days in the same basedir. A per-basedir index in the
  master directory (`written/BASEDIR-HASH.jsonl`: path, attempt, job name,
  fingerprint, start and end) is appended to as attempts end, and entries
  older than 30 days are dropped, so no run directories are walked. An
  earlier attempt with the same fingerprint (a retry or copy of the same
  work) is not reported.
- **D6. When and where it is reported.** Recommended: when the attempt
  ends, as a line in the run's completion message (`run`, `wait`) and in
  `show` of the job; and as a field of the `job.finished` notification
  event, so the command channel (NOT-8) or a Webhook can act on it. It is
  always a warning, never a failure of the job.
- **D7. Executors.** The wrapper is per executor (local, SSH, Slurm, PBS,
  LSF, SGE, and native arrays). Recommended: all of them, through the shared
  shell body the status wrapper already uses, with conformance on local and
  the fake schedulers.
- **D8. Guide advice.** Recommended: the guide tells agents to build output
  names from the experiment ID, read from `--env`, and to set `watch-dirs`
  for the project's results directory.

- **D9. Web UI (added at the user's request).** The job's **Artifacts**
  list gains a "Written by this attempt" group whose rows open and preview
  like the other rows; a row another job also wrote is marked ⚠ with that
  job, its run, and a link. The run page marks a job with an overwrite ⚠.
  `show -j JOB --artifacts` and the Web API JSON carry the same. This
  closes the gap the Web docs name: paths built at runtime are missed by
  the static candidates.

## Validation (for D)

- Conformance: a job writing `results/summary_e72.json` in a later run
  than another job that wrote it warns, naming the earlier job and run,
  including across projects of the basedir. A retry of the same job does not
  warn. Two concurrent jobs writing the same file are reported as "written
  while both ran". With no `watch-dirs`, no `written.txt` is made. The
  10,000-file limit is noted. The job's result never changes.
- Wrapper tests for every executor's script: the marker before the command
  and the listing after it, even when the command fails or times out.
- A timing of the listing on the user's NFS results directory.

## Implemented (2026-12-14)

Contract RUN-25. What differs from the decisions above:

- **D3.** The directories are the `run`/`retry` option `--watch-dir DIR`
  (repeatable), which the configuration can set for every run as
  `[run] watch-dir = ["results"]`, like other options, rather than a new
  `watch-dirs` key. Directories declared with `add --artifact` are not
  watched on their own: a declared file is not a directory, and watching
  only what the user names keeps the cost predictable.
- **D5.** The index is in the basedir (`written/index.jsonl`, locked by
  `written/index.lock`), not in the master directory, so it covers the
  projects of one basedir, as the other basedir-wide checks do. Only each
  job's final attempt is added and compared; earlier attempts of a retried
  job keep their `written.txt` without comparison.
- **D6.** The overlap is part of the job's result (`written_overlaps`,
  `written_error`), so `show --json`, the run summary, and the Web API carry
  it without a separate file. Notifications have a `written_overlaps`
  field, in the default fields; the default channels do not send
  successful jobs, so it is delivered only where `job_success` is on.
- **D7.** SSH jobs are not watched: their wrapper is separate and writes to
  the remote host. Runs started from the Web UI or MCP do not take the
  option. Start and end times come from the wrapper's status, in whole
  seconds, so two attempts within the same second are taken as one after
  the other.
- **Validation.** The timing on the user's NFS results directory was not
  measured; the wrapper waits at most about two seconds for the marker to
  be older than new files, once per attempt.

