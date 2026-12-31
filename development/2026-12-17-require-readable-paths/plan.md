# Plan: Require Readable Paths Before a Job Starts

Created: 2026-12-17
Status: done. Implemented (RUN-42, RUN-43, RES-40, WEB-87; SEL-11 adjusted); see [work-log.md](work-log.md).

## Purpose and scope

A Slurm node that cannot see a shared file system makes jobs placed there
fail in ways that take time to trace to the node. A job option that names the
paths a job needs, checked on the node before the command starts, stops such
jobs at once with a message naming the node and path.

Today the job wrapper also runs `cd WORKDIR || exit 1` before it records any
status, so a working directory the node cannot enter leaves no host, start
time, or error.

### Non-goals

- Checking on the coordinator before submission: the paths that matter are
  node-specific.
- Excluding nodes automatically.
- Protecting against a hanging mount, or a job directory on the missing file
  system (the wrapper cannot run at all; the existing startup node hint
  applies).

## Decisions

1. `add --require-readable PATH` (repeatable); `change --require-readable`
   replaces the list and `--clear-require-readable` clears it; manifest key
   `require_readable`; MCP, Python client, and the Web change API wherever
   `require_written` is accepted; shown by `show`. Not part of the job's
   definition for `--filter-changed`, like `require_written`.
2. PATH is literal (no `~` or `$VAR` expansion), absolute or relative to the
   job's working directory. Empty strings, NUL, and newlines are rejected.
3. The wrapper checks on the node after it records the running status (host
   and start time) and after cancel handling and the `--timeout` watchdog are
   set up, before the command: `test -r`, plus `test -x` for a directory.
4. A failure writes `rotari: required path is not readable on HOST: PATH` to
   the job's stderr, finishes the attempt with exit code 1 and that error in
   its status, and never starts the command. The working-directory `cd` moves
   to the same place and fails the same way ("working directory not
   accessible on HOST: DIR"). Every executor's result carries the error,
   including local jobs and scheduler array tasks.
5. A new failure kind, recognized from message prefixes defined once and
   shared by the wrapper and classification, takes priority over log
   diagnoses. `lineage` groups it with its hosts and suggests excluding them.

## Implementation approach

- `internal/executor` (wrapper generation, array wrappers, local result),
  `internal/model` and `internal/runlineage` (kind, hint), job option
  plumbing through add/change/manifest/MCP/Python/Web.
- Docs: where `require_written` is documented, failure kinds,
  `docs/RECOVERING.md`, generated `docs/CLI_REFERENCE.md`, the guide,
  contracts and status table, release note fragment.

## Tests and validation for completion

- Unit tests: wrapper check (readable, missing, unreadable directory skipped
  under root, quoting of spaces, quotes, `$`, backslashes), classification.
- Conformance: a job with a missing required path fails without running its
  command and records host and error; `lineage` text and JSON group it; a
  readable path runs normally; a bad working directory records its host.
