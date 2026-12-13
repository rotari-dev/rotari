# Work log: Warn When Two Jobs Write the Same Output Path

The plan is [plan.md](plan.md). Entries are added after each commit exists.

## 2026-12-14 01:42 +09:00 — `403c27a2` Warn when a job overwrites files another job wrote

The plan was committed as `35012b9f` and revised as `208d3560` after the
user explained that the path was built inside the script. The user accepted
D2–D8 as recommended and added D9 (Web UI, like Artifacts).

- **Change:**
  - `internal/executor/wrapper.go`: with `ROTARI_WATCHED_DIRS` set, the
    shared status wrapper makes `written.marker` in the attempt directory
    before the command, waits (at most about two seconds) until a new file is
    strictly newer than it, and `record_written` lists
    `find DIR -type f -newer MARKER` into `written.txt` (at most 10,001
    lines) before every final status: exit, timeout, watchdog, cancel, and
    signal.
  - `run`/`retry --watch-dir` (`cmd/rotari`), `server.Request.WatchDirs`,
    `projectrun.Options.WatchDirs`, and `run.EnvironmentConfig.WatchDirs`
    pass the directories to each job as `ROTARI_WATCHED_DIRS`;
    `model.ValidateWatchDirs` refuses empty values and newlines or NUL.
  - New `internal/written`: `ReadListing`, `Record` (the basedir's
    `written/index.jsonl` under a lock, appended, rewritten when an entry is
    past 30 days), `Overlaps` (overwrote / written while both ran; same
    fingerprint skipped), and `Describe`.
  - `internal/projectrun/written.go`: the coordinator records each job's
    final attempt into `JobResult.WrittenOverlaps` / `WrittenError` before
    the final result is written.
  - Output: a `WARNING:` block in run progress (`supervisor/run.go`),
    `Written files:` lines in `show` of a job and a run, a "Written by this
    attempt" group in `show --artifacts` and `jobstatus.ArtifactListing`,
    the Web Artifacts list (entries `w0`, `w1`, … served under the same
    roots) and the run page's job row, and the `written_overlaps`
    notification field.
  - Contract RUN-25, conformance `written_files_test.go`, Web tests
    `artifact_written_test.go`, unit tests; docs RUNNING ("Files two jobs
    both wrote"), WEB, NOTIFICATIONS, ARCHITECTURE, the generated CLI and
    environment references, and the agent guide.
- **Reason:** only a record of the files actually written could have caught
  E-115/116, since the script chose the path.
- **Plan impact:** deviations are in the plan's "Implemented" section: the
  option rather than a `watch-dirs` key, the index in the basedir, only
  final attempts compared, SSH and Web/MCP starts not watched.
- **Validation:** `go test ./...` with `NODE_PATH` set on CPUs 0–7: all
  packages pass after two follow-ups in this commit (a sample value for the
  new flag in the pair-preview conformance table, and the launch entry error
  keeping its existing wording). `tsc` type check passes; `gofmt` clean. A
  manual run reproduced the E-72/E-115 case across two projects.
- **Remaining:** the timing on the user's NFS results directory; the run
  page's ⚠ has no browser test of its own.
