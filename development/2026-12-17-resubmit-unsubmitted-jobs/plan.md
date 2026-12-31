# Plan: New Executor Options for an Active Run's Unsubmitted Jobs

Created: 2026-12-17
Status: done. Implemented (RUN-40, RUN-41, WEB-86; CAN-11 and CAN-12 adjusted); see [work-log.md](work-log.md).

## Purpose and scope

A user moved pending Slurm jobs to another partition one by one with
`scontrol`. Jobs of the same run that rotari had not submitted yet were then
submitted with the old `--partition`. The user asked for `change --run-id` to
change them.

`change --run-id` already means "replace the queue with this run's jobs, then
change them" for the next run, and `resubmit` prints such commands to keep
options for the next run. So the active run is changed through `resubmit`,
which already appends executor options to an active run's later attempts but
skips a job that has not been submitted unless `--cancel` is given, which
stops it and makes a new attempt.

### Non-goals

- Changing jobs the scheduler already holds (use `--cancel`, or
  `scontrol update` for a pending Slurm job).
- Replacing, rather than appending, a job's options.
- Changing what `change --run-id` does.

## Decisions

1. `resubmit --executor-option` gives the options to every selected job
   whose next attempt has not been submitted (waiting for dependencies, a
   retry delay, or a concurrency slot, including queued in a dispatcher
   lane), with or without `--cancel`: action `updated`, no stop, no extra
   attempt, same place in line. Later attempts (retries) in the run keep the
   options, as today.
2. A not-submitted job with `--cancel` and no options keeps today's
   `waiting`. Submitted jobs are skipped without `--cancel` as today, with a
   reason naming `--cancel`, and `scontrol update` for Slurm jobs.
3. "Not submitted" is decided atomically with submission: the dispatcher
   marks an attempt taken for submission under the lock the update also
   takes, on every path (one by one, local, native arrays). A native array
   whose tasks' options diverge is submitted task by task.
4. Options are appended; for repeated scalar sbatch options such as
   `--partition` the later one wins.
5. `change` that edits executor settings while the project has an active
   run (including `change --run-id` of that run) notes that the active run is
   unaffected and prints the `resubmit` command that would apply the options
   to its unsubmitted jobs.

## Implementation approach

- `internal/run` (engine and dispatcher), `internal/projectrun` (resubmit
  service, Slurm hint), `internal/jobcontrol` (shared by CLI and Web),
  `cmd/rotari` (resubmit text, change note), Web UI rendering of `updated`,
  MCP and Python client if they expose resubmit.
- Docs: `docs/RECOVERING.md`, generated `docs/CLI_REFERENCE.md`, the guide's
  failures topic, contracts and status table, release note fragment.

## Tests and validation for completion

- Unit tests: an unsubmitted job is submitted with the new options; a
  submitted job is skipped; update and submission race safely; arrays.
- Conformance with a fake scheduler: `resubmit RUN --executor-option=...`
  on a held run; the later submission's argv carries the option and no
  extra attempt exists.
