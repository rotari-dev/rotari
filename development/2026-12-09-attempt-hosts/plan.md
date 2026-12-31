# Plan: Hosts and Times per Attempt

Created: 2026-12-09
Status: done. Implemented 2026-12-09 (`90a09e4f`); design decided 2026-12-09 (the user accepted all four proposed changes). See [work-log.md](work-log.md).

Second of the six plans from the 2026-12-09 Slurm GPU feedback; see
[array concurrency](../2026-12-09-array-concurrency/plan.md) for the list.

## Problem

While a task hung on a faulty node, the user had to work out when it
started, when its output stopped, which node it ran on, and which attempt it
was, then check whether other failures sat on the same node. Most of the
data is already recorded, but some of it is not shown where it is needed:

Already available (verified 2026-12-09):

- The job wrapper writes each attempt's `hosts`, `started_at`, and
  `finished_at` to that attempt's status file
  ([internal/executor/wrapper.go](../../internal/executor/wrapper.go)).
- `show` of a run has a `HOSTS` column for each job's latest attempt
  (`runJobTable` in [cmd/rotari/show.go](../../cmd/rotari/show.go)).
- `--filter-host` selects jobs by host in `show`, `copy`, `run`, `retry`,
  and `cancel`; a running job's `quiet_seconds` (time since its last output)
  is in `jobs --json`.
- Failure groups gather failed jobs by cause (CLI-4).

Missing:

1. `show JOB` lists `Attempts:` as bare IDs; nothing tells which attempt ran
   where, when, or how it ended without opening each one.
2. An older attempt does not show its host: "The run's saved hosts and
   diagnoses belong to the latest attempt, so they are not shown for an older
   one" ([docs/INSPECT.md](../../docs/INSPECT.md)). After a retry moved a
   task off a bad node, the bad node is exactly the information that is
   lost from view.
3. Failure groups do not say whether a cause concentrates on some hosts.
4. `rotari jobs --format` has no host field.

## Purpose and scope

Show, for every attempt, its host, start and finish time, and outcome, in
the views where users look for a failing node; and summarize failures by
host. No new data collection.

### Non-goals

- Recording GPU IDs, node health, or scheduler accounting beyond what the
  wrapper already writes.
- Excluding nodes automatically (see
  [cancel and resubmit](../2026-12-09-cancel-and-resubmit/plan.md) for
  resubmitting with extra executor options).
- Changing how the run-level summary resolves hosts for the latest attempt.

## Changes (decided 2026-12-09)

1. **Attempt table in `show JOB`.** Replace the ID list with rows:
   attempt ID, number (1, 2, ...), host(s), started, finished, elapsed,
   status/exit code, failure kind. Marks `latest` / `selected` stay. The
   same rows in `show --json` (`attempts[]` gains `hosts`, `started_at`,
   `attempt_number`) and in `/api/run` (`web.Attempt` gains the same fields)
   and the Web job details.
2. **Older attempts show their own host.** `show ATTEMPT_ID` reads the host
   from that attempt's status file, as it already does for timestamps.
   Diagnoses are shown for an older attempt only when that attempt has its
   own recorded final result; otherwise none is shown (never borrowed from
   the latest attempt or invented).
3. **Hosts in failure groups.** Each group gets a host breakdown, such as
   `hosts: gpu12 ×5, gpu07 ×1`, counting the host of the attempt that
   produced each failure (carried jobs followed, as `jobstatus.FilterJob`
   does). The group's retry hint is unchanged. Same data in `show --json`,
   `lineage RUN`, and the Web failure groups (CLI-4 keeps them identical).
4. **`jobs --format %h`** for the latest attempt's hosts, and `hosts` in
   `jobs --json`.

All readers take the attempt's facts from `internal/jobstatus`; add an
attempt-facts function there rather than reading status files in
`cmd/rotari` or `internal/webui` (project invariant: status and result
resolution live in one chain).

## Variants to cover

Plain jobs, array tasks, matrix members; latest and older attempts; carried
results (show the producing attempt's host, labelled as carried); attempts
that never started (no host: show `-`, not an empty string or a guess);
local, SSH, and scheduler executors; unreadable status files (error naming
the file, as `--filter-host` already does).

## Contracts and documentation

- Extend RES-27's family with a contract: "`show JOB`, `show --json`, and
  `/api/run` list every attempt with its own hosts and times." Conformance
  test with a job that fails once and succeeds on retry (local executor; the
  host is the test machine, so check presence and per-attempt times rather
  than distinct hosts).
- Extend CLI-4 for the host breakdown.
- Docs: [INSPECT.md](../../docs/INSPECT.md) (remove the "not shown for an
  older one" limitation for hosts, describe the attempt table), and a short
  "Finding a faulty node" recipe in [RECOVERING.md](../../docs/RECOVERING.md)
  combining the attempt table, failure groups, `--filter-host`, and
  `quiet_seconds`.

## Implementation phases

1. `internal/jobstatus`: per-attempt facts (hosts, times, outcome) with
   tests for each variant above.
2. `show JOB` table and JSON; `show ATTEMPT_ID` host.
3. Web API and job details.
4. Failure-group host breakdown (`internal/runlineage`) in all three
   interfaces.
5. `jobs --format %h` / JSON.

## Tests and validation

- Unit tests per phase; golden output for the attempt table.
- `TestShowListsAttemptsWithHosts` (conformance), and an update of the
  status-views agreement test so `show --json`, `jobs`, and `/api/run` agree
  on attempt hosts.
