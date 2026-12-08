# Plan: Task Labels

Created: 2026-12-09
Status: Proposed; implementation not started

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
- `rotari note ATTEMPT_ID TEXT` attaches free text to an attempt (RUN-16),
  and a job can call it with `ROTARI_ATTEMPT_ID`. Notes are for "why / what
  the result showed", appended only, and are not shown in job tables.
- Native Slurm arrays are all named `rotari-array`
  ([docs/EXECUTORS.md](../../docs/EXECUTORS.md)), which makes `squeue`
  output hard to match to a job.

## Purpose and scope

Let a job attempt carry a short, human-readable label that rotari shows next
to its ID wherever jobs are listed, and that the job itself can set at run
time.

### Non-goals

- Structured metadata or metrics (that is the experiment tracker
  integration's ground).
- Replacing notes; a label is one current line, a note is history.

## Proposed interface

1. **Set by the job at run time (primary).** Each attempt gets
   `ROTARI_LABEL_FILE`, a path in its attempt directory. The job writes one
   line to it, at any time; rotari reads the current content. No `rotari`
   binary is needed on the execution host, and it works for every executor
   whose attempt directory the job can write (the wrapper already writes
   its status there).

   ```sh
   echo "session=S03 spk=P09 group=18 (42 segments, 31m)" > "$ROTARI_LABEL_FILE"
   ```

2. **Set when adding (secondary).** `add --label TEXT`, expanded per task
   with the job's environment (`${ROTARI_ARRAY_TASK_ID}`, matrix values), so
   static mappings need no code in the job. The run-time label, when
   written, replaces it for that attempt.

3. **Where it is shown.** A `LABEL` column in `show` run and queue tables
   (folded like `NAME` when wide), the `show JOB` header, `show --json`,
   `jobs --format %l` and `jobs --json`, `/api/run` and the Web job rows and
   details, failure-group member lists, and the run report. `--filter-label
   RE` in the shared filter, so `show`, `copy`, `run`, `retry`, and `cancel`
   can select by it (owned by `jobfilter`, fact read through
   `jobstatus.FilterJob` so carried jobs use the producing attempt's label).

4. **Scheduler names (optional, decide separately).** Name native Slurm and
   LSF arrays after the project and job (for example
   `rotari:PROJECT/asr`) instead of `rotari-array`, so `squeue` can be
   matched to `show`. This changes visible scheduler job names, which some
   users may filter on; it needs its own decision and a doc note.

## Decisions to make

1. **Untrusted text.** The label comes from the job. Keep the first line
   only, strip control characters (including ANSI escapes), cap the length
   (proposed 200 bytes, cut at a UTF-8 boundary with an ellipsis), and
   render it as text in the Web UI. A label starting with `-` is fine for
   display but must never be passed as an argument.
2. **Which attempt.** A label belongs to an attempt. Tables show the label
   of the attempt they show (latest, or producing attempt for carried jobs);
   the attempt table from
   [attempt hosts](../2026-12-09-attempt-hosts/plan.md) shows each one.
3. **Unreadable file.** A missing file means "no label"; a file that exists
   but cannot be read is shown as an error marker in `show JOB` and fails
   `--filter-label` naming the file, as other filter facts do.
4. **Read cost.** Job tables over NFS already read per-attempt files; read
   the label file in the same pass and measure with the NFS read benchmarks
   from the [NFS read performance](../2026-10-15-nfs-read-performance/) work.

## Variants to cover

Plain jobs, array tasks, matrix members; latest, older, and carried
attempts; running jobs (label appears while running); remote executors
where the attempt directory is shared vs not (SSH without a shared
filesystem: document that the run-time label is unavailable and the add-time
label still works); copied jobs (`add --label` is copied, run-time labels
are attempt data and are not).

## Contracts and documentation

- New contract near RES-27: "An attempt's label, from `ROTARI_LABEL_FILE` or
  `add --label`, is shown with the job in `show`, `jobs`, and `/api/run`,
  sanitized identically in each." Conformance with the local executor.
- Docs: [RUNNING.md](../../docs/RUNNING.md) (array section),
  [INSPECT.md](../../docs/INSPECT.md), [ENVIRONMENT_VARIABLES.md](../../docs/ENVIRONMENT_VARIABLES.md),
  CLI reference, [WEB.md](../../docs/WEB.md).

## Implementation phases

1. `ROTARI_LABEL_FILE` in the wrapper environment for every executor; label
   reading and sanitizing in `internal/jobstatus`.
2. CLI views and JSON; Web API and UI.
3. `--filter-label` in `jobfilter`.
4. `add --label` with expansion; `change`, manifests, export, copy.
5. (Separate decision) scheduler array names.

## Tests and validation

- Unit: sanitizer (control chars, ANSI, long text, invalid UTF-8, empty).
- View agreement: `show --json`, `jobs --json`, `/api/run` give the same
  label.
- Conformance as above; NFS read-count test does not regress beyond one read
  per attempt shown.
