# Editing single executor options

Created 2026-12-19.
Status: done. Implemented; history in [work-log.md](work-log.md).

## Purpose

An overnight agent loop wanted to raise one job's `--mem` after an
out-of-memory failure. `change --executor-option` replaces the whole list, so
it exported the queue, edited it, and imported it again. It sent five
requests; this plan records which were taken up and why.

## Decisions

1. **Replace one option** — implemented as `change --set-executor-option
   --NAME=VALUE` (CLI-49), with `set_executor_options` on `POST /api/change`
   (WEB-91) and in the Python client. It replaces each `--NAME=` word of a
   job's own options in place, also inside a multi-word option, and appends
   the option otherwise.
   - Only the long `--NAME=VALUE` form can be set. A value in another form
     (`-p long`, PBS `-l mem=...`) is refused; short-form words in a job's
     options are left as they are; and a job whose options give `--NAME`
     without `=` (`--mem 32G`) is refused, since the next word may or may not
     be its value.
   - A job without options of its own is refused: its effective options come
     from the run or the queue default (`dispatcher.jobOptions`), so writing
     one option there would silently drop the inherited ones.
2. **MCP `change` edits executor options and the timeout** — implemented as
   `set_executor_options` and `timeout` on the one-job, revision-guarded tool
   (MCP-11). Whole-list replacement and clearing stay CLI-only, keeping the
   MCP tool narrow.
3. **Per-job option override in `retry` of a finished run** — declined. It
   would duplicate `change`, would not persist (the next retry would fail the
   same way), and would need new run-level state. The documented flow is
   `change -r RUN_ID ... --set-executor-option=...` and then `retry`, which
   reruns the failed jobs and carries the successful ones (RECOVERING.md, the
   agent guide's failures page).
4. **`tag-concurrency` across runs** — already provided since v0.1.38 by
   `[concurrency.project]`, `[concurrency.basedir]`, and
   `[concurrency.global]` (config only). Only the help of `--tag-concurrency`
   and `--total-concurrency` (CLI and MCP) now points to them.
5. **Which repeated option wins in `resubmit`** — documented in its help:
   the extra options follow the job's, and the executor decides; sbatch uses
   the last value. Nothing is promised for other executors.

Also fixed: the faulty-node example in `docs/RECOVERING.md` passed result
filters to `change`, which accepts only definition filters.

## Validation

Unit tests for `queueops`, `mcp`, and `cmd/rotari`; conformance for CLI-49,
MCP-11, WEB-91, the flag-pair inventory and edits, and the schema golden
file; manual trials with the real binary and an MCP listener; pre-commit and
`scripts/check.sh`.
