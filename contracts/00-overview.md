# Overview and system model

This page holds the shared model and core contracts. User-facing behavior
belongs in [README.md](../README.md) and the user guides it links to; local implementation details belong in
code and tests. Update these notes when a cross-cutting contract changes, and replace
obsolete rules rather than accumulating history.

Keep this file focused on the shared model and invariants; chapter-specific
implementation details belong in the numbered notes. Detailed Web asset, static
export, and routing notes live in
[05-web-assets-and-static-export.md](05-web-assets-and-static-export.md). Read
that file for Web UI changes. Internal technology rationale is kept in
[docs/internal/architecture/design-rationale.md](../docs/internal/architecture/design-rationale.md).

## Terminology

- **Supervisor** means the background process that executes one run of one
  project, started by `run` and connected to it through inherited pipes.
  Existing source names, package names,
  files such as `server.go`, and the `rotari server` management command retain
  the older **server** terminology for now.
- **Web server** means the HTTP process started by `rotari web` that serves the
  browser UI and API.
- In prose and user-facing messages, use **supervisor** or **Web server** when
  the distinction matters rather than referring to either process only as the
  server.

## System model

- Rotari is file-backed.
- A base directory contains projects. Each project owns one mutable queue and a
  run history.
- A run snapshots the queue and stores execution state, results, and logs by
  stable job ID. Each job stores every execution attempt separately; the latest
  attempt is selected from the attempt directories.
- The CLI, server, executors, and web UI project the same persisted state model.
- The directory layout below is representative: job status and
  executor-specific files may be added incrementally while a run is active.

The normal state layout is:

```text
<basedir>/
├── server.log            # events of every project's supervisor
├── limits/               # basedir concurrency limits: lock and one entry per counted attempt (RUN-38)
├── budget/               # usage budgets: lock, deleted.jsonl (RUN-57), attempts.jsonl (RUN-56)
└── projects/<project>/
    ├── queue.json
    ├── meta.json
    ├── state.lock
    ├── limits/           # project concurrency limits, as the basedir's
    ├── budget/           # lock and attempts.jsonl of a project attempts budget
    ├── run-locks/<run-id> # ownership of each active run
    ├── supervisors/<instance-id>/
    │   ├── server.lock   # this supervisor's lease
    │   └── server.pid
    └── runs/<run-id>/
        ├── accepted_plan.json # what planning accepted; execution runs it
        ├── commands.json
        ├── carried.json  # results carried from earlier runs, written at start
        ├── context.json
        ├── coordinator.log # each coordinator's own output from acceptance on, including a crash report (RUN-53)
        ├── progress.jsonl # optional append-only display events for run/wait, and the run's warnings
        ├── summary.json
        └── <job-id>/
            └── attempts/<attempt-id>/
                ├── command.json
                ├── output      # default merged log
                ├── stdout      # separate mode
                ├── stderr      # separate mode
                ├── status.json
                ├── artifacts.json  # artifact candidates, written when the attempt starts
                └── executor-specific state
```

- The global concurrency limits keep the same `limits/` directory under the
  masterdir. Its entries are bookkeeping for limits, never job state.
- Files may appear incrementally while a run is active.
- Readers must tolerate missing optional or not-yet-written run files without
  inventing completed results.
- Run status and each attempt's configured merged or separate stream logs
  remain the durable execution record.
- The optional progress journal is a best-effort display projection, not the
  authority for run completion or job results. Missing journals in older runs
  do not prevent result inspection or waiting.

## Core design contracts

The following rules govern the current CLI, server, web, and executor design.
An intentional change to one is an architectural change: update this document,
the user-facing documentation, and the affected tests together.

- **CORE-1** The filesystem is the source of truth. Registries and in-memory state are
  indexes or coordination aids and must be recoverable from persisted files.
  See [`internal/state/store.go`](../internal/state/store.go) and
  [`internal/state/store_test.go`](../internal/state/store_test.go).
- **CORE-2** The server (a run's supervisor) coordinates access and execution; it is
  not persistent authority for project or run state. See [`cmd/rotari/server.go`](../cmd/rotari/server.go)
  and [`cmd/rotari/server_test.go`](../cmd/rotari/server_test.go).
- **CORE-3** Each project owns one mutable current queue as the staging area for the next
  run. A run takes the queue when it starts: the queue's jobs move into the run's
  `commands.json` and the queue is left empty, keeping its defaults. The queue
  therefore never holds the active or interrupted run's jobs, can be edited
  in every project state (SAFE-8), and is not cleared when a run finishes. An interrupted run's jobs are rerun from the run
  itself after recovery (RUN-12). Queue consumption is atomic under the project
  state lock: competing starts cannot consume the same queued jobs twice.
  Separate clients still share this one queue, not isolated drafts.
  See [`internal/projectrun/lifecycle.go`](../internal/projectrun/lifecycle.go),
  [`internal/project/edit.go`](../internal/project/edit.go),
  [`cmd/rotari/reset.go`](../cmd/rotari/reset.go), and
  [`internal/project/edit_test.go`](../internal/project/edit_test.go).
- **CORE-4** A project view shows all active and interrupted runs and the
  shared next queue separately. With no open run it remains queue-first,
  then falls back to history. An exact run selector stays singular. A job
  ID or name is looked for in the queue first, then across open runs and the
  applicable history; multiple matches require a run or attempt selector,
  even within an explicitly selected project. See `defaultJobs` in
  [`internal/resolve/resolve.go`](../internal/resolve/resolve.go).
- **CORE-5** A project can have multiple concurrent runs without an opt-in.
  Each has fixed membership and its own supervisor, ownership, lifecycle,
  attempts, limits and results. Starting, finishing, cancelling, resubmitting
  or recovering one does not change a sibling. Limits are per run, not
  project-wide; shared working directories and output files are not isolated.
  `last_run_id` means latest started, never latest finished. A run
  preview's revision covers the queue and the plan, not sibling runs, so a
  sibling's start or end leaves it valid, including for the real run of
  `run --smoke --then-run` (CLI-7).
  See [`internal/project/concurrent.go`](../internal/project/concurrent.go),
  [`internal/projectrun/lifecycle.go`](../internal/projectrun/lifecycle.go),
  and the race, control and completion-order cases in
  [`conformance/02-lifecycle/concurrent_runs_test.go`](../conformance/02-lifecycle/concurrent_runs_test.go).
- **CORE-6** Completed runs are immutable history. Retries, filtered runs, and
  carry-forward create or modify only a new destination run, never their source
  run. See [`internal/run/rerun.go`](../internal/run/rerun.go),
  [`internal/queueedit/copy.go`](../internal/queueedit/copy.go), and
  [`cmd/rotari/run_selection_test.go`](../cmd/rotari/run_selection_test.go).
- **CORE-7** Executors implement job execution and scheduler integration, not run
  semantics. Run planning, dependency handling, carry-forward, and summary
  finalization belong to rotari's shared execution path. See
  [`internal/projectrun/execute.go`](../internal/projectrun/execute.go),
  [`internal/executor/contracts.go`](../internal/executor/contracts.go), and
  [`cmd/rotari/mixed_run_test.go`](../cmd/rotari/mixed_run_test.go).

## Go package boundaries

The package map, process roles, and per-command walkthroughs are in
[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md). The boundary rules that must hold:

- Internal packages must not import `cmd/rotari`. Shared behavior moves
  downward through explicit data and callback contracts instead.
- `internal/model` has no I/O. `internal/state` owns every file and directory
  layout decision and makes no execution-policy decisions. `internal/run` owns
  run rules without file access, `internal/projectrun` owns the one
  lifecycle that starts, executes, and finishes a project's run on disk, and
  `internal/project` owns the project state machine and the idle-edit
  sequence.
  `internal/jobfilter` evaluates job filters without file access; callers
  supply what a condition needs about each job.
  `internal/artifact` classifies artifact candidates without file access;
  callers supply the job definition and the contents of referenced sources.
  `internal/sourcerev` reads the version-control revision of a directory and
  holds no run rules; `internal/projectrun` decides which directories a run
  records.
  `internal/launcher` runs commands a user registered for artifacts and owns
  their processes; it imports no rotari package other than
  `internal/trustedfile` and no HTTP code, so callers supply the command,
  target, and environment. `internal/trustedfile` checks that no other user
  can change a file, imports no rotari package, and no HTTP code.
  `internal/tableview` reads what the Table viewer shows, delimited and JSON
  Lines files or a directory and the previewable files its cells name, under roots its callers supply; it imports
  no rotari package other than `internal/pathglob` and no HTTP code.
  `internal/pathglob` matches slash-separated path strings against glob
  patterns without file access, for the Table viewer and smoke runs.
  `internal/hostreport` counts runs' attempts per host for `host-report`,
  reading them through `internal/jobstatus` and flagging hosts only through
  `runlineage.NodeFailures`; it imports no CLI or HTTP code.
  `internal/probehosts` plans a `probe-hosts` round and submits it by
  running the rotari binary's own `add` and `run`, so it reimplements no
  queue or run rule; it imports no CLI or HTTP code. Its scheduled rounds,
  which `rotari web --allow-exec` runs, are submitted the same way.
  `internal/periodic` decides when periodic work is due and loops over its
  kinds, such as scheduled probes, without file access; it knows nothing of
  what a kind does, the CLI, or HTTP.
  Executors implement job execution only.
- Renderers do not read status files themselves: `show`, `jobs`, `report`,
  and the Web UI resolve outcomes through `internal/jobstatus` so they cannot
  drift apart.
- New run behavior goes in `internal/run` or `internal/projectrun`, not in a
  CLI or Web path, so no interface silently reimplements run semantics.

The import-level parts of these rules (what `internal/model`, `internal/state`,
`internal/executor`, `internal/run`, `internal/runlineage`,
`internal/jobfilter`, `internal/artifact`, `internal/sourcerev`,
`internal/launcher`, `internal/trustedfile`, `internal/tableview`, `internal/pathglob`, `internal/hostreport`, `internal/probehosts`, and `internal/periodic` may import, no `internal` package importing `cmd/`, and
the root `conformance` package, not its subdirectories, importing only the
standard library and its harness `conformance/support`) are enforced by
[`internal/archtest/boundaries_test.go`](../internal/archtest/boundaries_test.go).
Change a rule there in the same change as this list.

`internal/runlineage` compares and summarizes runs that `cmd/rotari/lineage.go` has loaded, with
each job's status already resolved through `internal/jobstatus`. It matches
jobs by name, or by job ID for unnamed jobs, because a job changed through an
imported manifest gets a new ID but keeps its name. It classifies result moves
as fixed, still failing, or newly failing and lists changed definition fields;
it never reads state files. `previousRunID` orders a project's runs by their
first load sample, then by the summary's start time, then by run ID, because
run IDs only have one-second resolution. `lineage` lists runs in the
same order and uses `runlineage.Lineage` for each run's counts and its changes
since the previous run. Covered by
[`internal/runlineage/runlineage_test.go`](../internal/runlineage/runlineage_test.go)
and [`cmd/rotari/lineage_test.go`](../cmd/rotari/lineage_test.go).
