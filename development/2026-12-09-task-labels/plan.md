# Plan: Task Labels

Created: 2026-12-09
Status: done. Implemented 2026-12-09 (`c3c9e895`); see [work-log.md](work-log.md)

Fifth of the six plans from the 2026-12-09 Slurm GPU feedback; see
[array concurrency](../2026-12-09-array-concurrency/plan.md) for the list.

## Problem

An array index is bookkeeping, not a description. `asr[18]` does not say
which session, speaker, or segments the task processes, and in the user's
recipe the grouping (segments balanced by speech duration) is computed at
run time, so the index cannot be mapped back by hand. To find a failing
piece of work the user matched three things: Slurm's job list, rotari's
records, and the output files.

Current state (verified 2026-12-09):

- Array tasks get `ROTARI_ARRAY_TASK_ID` and friends; matrix members get a
  name built from their values, which only helps when the meaning is known
  when the job is added.
- `rotari note ATTEMPT_ID TEXT` attaches free text to an attempt (RUN-16).
  A job can call it, but only where the `rotari` binary is on the execution
  host's `PATH`, and notes are history ("why / what the result showed"),
  appended only, not shown in job tables.
- Native Slurm arrays are all named `rotari-array`
  ([internal/executor/slurm.go](../../internal/executor/slurm.go),
  [docs/EXECUTORS.md](../../docs/EXECUTORS.md)), LSF arrays `rotari`, and
  PBS arrays get the scheduler's default name, so `squeue` / `bjobs` /
  `qstat` cannot be matched to a rotari job at a glance.

## Who it is for

Mostly for recipes written by AI agents: a person rarely instruments a job
script to report what it works on, and in the common case (task `i` reads
line `i` of a list) a person can map the index by hand. The user decided on
2026-12-09 that this is enough reason to add it: agents that generate
run-time groupings can label each task, and people read the labels. For
people alone, printing the description on the log's first line remains a
workable habit that needs no feature.

## Purpose and scope

1. Let each job attempt carry a short, human-readable label, set by the job
   itself at run time, that rotari shows next to the job wherever jobs are
   listed and can filter on.
2. Name native scheduler arrays after their project and job, so scheduler
   listings can be matched to rotari.

### Non-goals

- Structured metadata or metrics (the experiment tracker integration's
  ground).
- Replacing notes; a label is one current line, a note is history.
- Labels set when the job is added (see "Rejected alternatives").

## Labels (decided)

### Setting a label

Each attempt gets `ROTARI_LABEL_FILE`, a path in its attempt directory. The
job writes one line to it, at any time; rotari shows the current content, so
a job may update it as it goes ("loading model", then
"session=S03 spk=P09 group=18").

```sh
echo "session=S03 spk=P09 group=18 (42 segments, 31m)" > "$ROTARI_LABEL_FILE"
```

Why a file (decided 2026-12-09):

- The job wrapper already writes each attempt's status file into the
  attempt directory from the execution host
  ([internal/executor/wrapper.go](../../internal/executor/wrapper.go)), so
  the directory is writable there on every executor. No `rotari` binary is
  needed on the execution host, unlike `rotari note`.
- rotari reads one small file instead of parsing logs (which may be large,
  sent to external destinations, or split into stdout and stderr, and in
  which a tool could print a marker line by accident).
- A `rotari label TEXT` convenience command that only writes this file can
  be added later without changing the design.

### Showing and selecting

- A `LABEL` column in the `show` run and queue tables (folded like `NAME` in
  the default view, in full with `--wide`), a `Label:` line in `show JOB`,
  `label` in `show --json`.
- `jobs --format %l` and `label` in `jobs --json`.
- `/api/run`, the Web run page's job rows, and the Web job details.
- Failure-group member lists and the run report.
- The attempt table from [attempt hosts](../2026-12-09-attempt-hosts/plan.md)
  shows each attempt's own label.
- `--filter-label RE` in the shared job filter (`internal/jobfilter`),
  so `show`, `copy`, `run`, `retry`, `cancel`, and
  [`resubmit`](../2026-12-09-cancel-and-resubmit/plan.md) can select by it.
  The fact is read through `jobstatus.FilterJob`, so a carried job uses the
  label of the attempt that produced its result.

### Decisions

Decided 2026-12-09 with the user.

1. **Untrusted text.** The label is written by the job. rotari keeps the
   first line only, strips control characters (including ANSI escapes and
   other C0/C1 codes), replaces invalid UTF-8, and caps the length at 200
   bytes, cut at a UTF-8 boundary with an ellipsis. The Web UI renders it as
   text. A label starting with `-` is only displayed, never passed as an
   argument. The same sanitizer, in `internal/jobstatus`, serves every view.
2. **Which attempt.** A label belongs to an attempt. Tables show the label
   of the attempt they show (latest, or the producing attempt for carried
   jobs). A resubmitted or retried attempt starts without a label until the
   job writes one; the previous attempt's label is not borrowed.
3. **Missing or unreadable file.** A missing file means no label (`-` in
   tables, absent in JSON). A file that exists but cannot be read is shown
   as an error marker in `show JOB` and fails `--filter-label`, naming the
   file, as other filter facts do.
4. **Read cost.** Job tables over NFS already read per-attempt files; the
   label is read in the same pass, and the NFS read-count tests from the
   [NFS read performance](../2026-10-15-nfs-read-performance/) work must not
   grow by more than one read per attempt shown.

## Scheduler array names (decided)

Native arrays are named `rotari:PROJECT/JOB_NAME`, where `JOB_NAME` is the
array job's `--job-name`, or its job ID when it has none (decided
2026-12-09).

- **Slurm:** `--job-name=rotari:PROJECT/JOB_NAME`, truncated to the shared
  96-byte limit (`truncateSchedulerJobName` in
  [internal/executor/scheduler_shared.go](../../internal/executor/scheduler_shared.go)).
- **LSF:** `-J "rotari:PROJECT/JOB_NAME[FIRST-LAST]"`, with `[` and `]`
  inside the name replaced by `(` and `)`, as `lsfJobName` already does for
  single jobs, so LSF does not read them as another array spec.
- **PBS:** PBS limits names to 15 bytes and to letters, digits, and `-`
  (`pbsJobName`), so the full form does not fit. PBS arrays get
  `rotari-` followed by the sanitized job name, truncated to 15 bytes, under
  the same rule as single jobs.
- **SGE, local, SSH:** no native arrays; unchanged.
- The project name has to reach the executor: today `JobSpec` does not carry
  it. Add it where the run builds job specs, not by deriving it from paths
  inside the executor.
- Single scheduler jobs keep `rotari show ATTEMPT_ID (COMMAND)`.
- This changes scheduler job names that users may filter on (for example
  `squeue --name=rotari-array`). Say so in the release notes and in
  [docs/EXECUTORS.md](../../docs/EXECUTORS.md).

## Rejected alternatives

- **`add --label TEXT`** (rejected 2026-12-09). `add` registers a whole
  array at once, so one `--label` gives every task the same text; per-task
  expansion could only use `${ROTARI_ARRAY_TASK_ID}` or matrix values, which
  is the index the label was meant to replace. Each task knows its own work
  at run time and can write its own label.
- **A per-task label list given when adding** (`--array-labels FILE`).
  Possible later for groupings known in advance, but a job can already
  `echo` the same text; not added until needed.
- **Log markers or a `rotari label` command as the only mechanism.** See
  "Why a file".

## Variants to cover

Plain jobs, array tasks, matrix members; latest, older, carried, retried,
and resubmitted attempts; running jobs (the label appears and changes while
running); executors whose attempt directory is shared with rotari's host vs
not (SSH without a shared filesystem: document that labels are unavailable
there); copied jobs (labels are attempt data and are not copied).

## Contracts and documentation

- New contract near RES-27: "An attempt's label, written by the job to
  `ROTARI_LABEL_FILE`, is shown with the job in `show`, `jobs`, and
  `/api/run`, sanitized identically in each, and selectable with
  `--filter-label`." Conformance with the local executor, including a label
  with control characters and an over-long label.
- Executor tests: Slurm, LSF, and PBS array submission arguments carry the
  new names (fake scheduler commands, as the existing array tests do).
- Docs: [RUNNING.md](../../docs/RUNNING.md) (array section, with a recipe
  example), [INSPECT.md](../../docs/INSPECT.md),
  [ENVIRONMENT_VARIABLES.md](../../docs/ENVIRONMENT_VARIABLES.md),
  [EXECUTORS.md](../../docs/EXECUTORS.md) (array names), CLI reference,
  [WEB.md](../../docs/WEB.md), and a line in the agent guide (`rotari guide`
  / [docs/MCP.md](../../docs/MCP.md)) telling agents to label array tasks.

## Implementation phases

1. `ROTARI_LABEL_FILE` in the wrapper environment for every executor; label
   reading and sanitizing in `internal/jobstatus`.
2. CLI views and JSON; Web API and UI.
3. `--filter-label` in `jobfilter`.
4. Scheduler array names (project name in `JobSpec`, Slurm, LSF, PBS).
5. Docs, agent guide, conformance.

## Tests and validation

- Unit: sanitizer (control chars, ANSI, long text, invalid UTF-8, empty,
  multi-line); array names for each executor, including long and bracketed
  names.
- View agreement: `show --json`, `jobs --json`, `/api/run` give the same
  label.
- Conformance as above; NFS read-count test within the limit in decision 4.
