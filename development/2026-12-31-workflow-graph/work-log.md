# Work log

## Dependency graph on the run page

- **Commit:** `c635e8be`, 2026-12-31 22:07:24.000 +09:00
- **Change:** `internal/web/graph.go` folds the jobs' resolved prerequisites to one node per
  job, array, or matrix, and `/api/run` returns the result. `web_app_graph.js` draws it as
  the run page's Dependencies section, with highlighting. The matrix grid shows jobs that
  have not started as `pending`.
- **Reason:** the user wanted dependencies drawn, with arrays and matrices visible in them.
- **Plan impact:** phases 1 and 2 are complete.
- **Validation:** on macOS with Node 22, the new tests, `go vet`, the type check, and
  pre-commit passed. In Chrome, a run of 448 jobs was drawn and highlighted in both themes.
  After the commit, every package's tests passed, with and without the race detector,
  except as follows. `conformance/03-interfaces/pairedits` reached a 25-minute limit under
  load and then passed in four shards. `TestShowLogOnlyOfAnUnfinishedJob` failed in the race
  run; it also fails at times without this change ([ISSUES.md](../ISSUES.md)). No data race
  was reported. Not run: Linux.
- **Remaining:** CI, and phase 3 (the queue page).
