---
kind: changed
interfaces: [cli, web, python]
---
`rotari runs` and the Web run pages now say what a released (`incomplete`) run left behind: `incomplete (released, 1 of 13 jobs unfinished)`, or `incomplete (released, retried by RUN_ID)` once a later run took its jobs. `runs --json` adds a `released` object with the release time, job counts, and the runs that retried it, and such a run's start time is shown instead of `-`. The lifecycle value and `--incomplete` filter are unchanged.
