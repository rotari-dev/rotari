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
  The full test suite was still running at the commit, and the race detector had not run.
- **Remaining:** the full suite, the race detector, CI, and phase 3 (the queue page).
