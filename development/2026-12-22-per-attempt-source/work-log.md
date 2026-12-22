# Work log: Record the source revision each attempt started from

## 2026-12-22 09:55 +09:00 — `lsrvpyvw` Record the source revision each attempt started from

### Change

- `sourcerev.Recent` (`internal/sourcerev/recent.go`): reads a repository
  as `Read` does, one caller at a time per repository, reusing a read that
  started less than `RecentWindow` (1 s) before the call and after the last
  `Invalidate`; `Recent.ReadAll` seeds it with the run's own reads.
- `model.AttemptSource`, `model.CompareSourceRevisions` (moved from
  `runlineage.sourceChange`, which now calls it), `NewAttemptSource`,
  `DescribeSource`, `Label`.
- `projectrun`: `attemptSources` reads each attempt's revision in
  `RecordSubmissionIntent`, writes it to the attempt's `source.json`, and
  warns (RUN-36) when it differs: once per revision, at most ten per
  repository, then one last warning. Every attempt result invalidates the
  shared read. A record that cannot be written is a run warning; the
  attempt still runs.
- `state.LoadAttemptSource`; `state.AttemptSource` now prefers the
  attempt's own record and falls back to the run's, and returns read
  errors.
- Surfaces: `show -j` / `show ATTEMPT_ID` `Source:` (adds `; the run
  recorded …` when it differs), `show -j --json` `source` for the job and
  each attempt, `jobstatus.AttemptFacts.Source` for the Web API attempts
  (`source`, `source_label`, `source_error`), a flag in the Web job row,
  and `bug-report`'s attempt files.
- RUN-15 (and RUN-24, RUN-36 mentions) contract text and status row,
  `docs/INSPECT.md`, `docs/ARCHITECTURE.md`, release-note fragment, the
  ISSUES item shortened and a Resolved entry.

### Reason

Plan option 1c: edits made during a run reached later jobs unrecorded.

### Plan impact

Implemented as planned. Chosen details: a one-second shared read that is
never reused across an attempt's end (measured: jj `log -r @` with its
snapshot about 30 ms on a 2,000-file working copy and 75 ms on this
repository, git `rev-parse` + `status` about 10 ms, so a read per task of
a 10,000-task array would take minutes); warnings deduplicated per
revision and capped at ten per repository, since a job that writes into a
jj working copy changes the commit for every later attempt. The attempt
reads at submission, so a scheduler job queued for a while may start from
later code. No RUNNING.md change: it has no source section; INSPECT.md
holds it.

### Validation

- Before the fix: `go test ./conformance/02-lifecycle -run TestAttemptRecords`
  failed: `show -j lacks "Source: git 325007ea3ff6 (clean) in …/repo; the run
  recorded git 77b4643b90c7 (clean)"` and `attempt source <nil>; want a
  later jj commit`.
- After: `go test ./conformance/02-lifecycle -run 'TestAttemptRecords' -count=3`
  passed; `TestAttemptRecords|TestRunRecords|TestRunPreview` passed.
- `go test ./internal/sourcerev ./internal/model ./internal/runlineage
  ./internal/state ./internal/jobstatus ./internal/projectrun ./internal/web
  ./internal/bugreport ./internal/mcp ./internal/run ./internal/report
  ./cmd/rotari ./internal/webui`: ok.
- `TestWebRunJobsTable` failed with the row flag removed and passes with it.
- `go test ./conformance/...`: ok (all packages).
- `go test ./conformance -run 'TestContract|TestConformanceLayout'`,
  `go test ./internal/doclinks`: ok.
- prettier `--check` and `tsc -p internal/webui/tsconfig.json`: clean;
  `python3 scripts/release_notes.py check`: 47 fragments OK.
- `scripts/check.sh` not run (left to the coordinator).

### Remaining

Running from a checkout of the recorded revision (2a/2b); the preview's
gaps (Python imports, `-m` modules, stale committed files, other
repositories); a scheduler job's read at submission rather than start.
