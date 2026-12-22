---
kind: changed
interfaces: [cli, mcp, python]
---
The machine `state` of `run`, `wait`, `show`, `lineage`, and `status` JSON now says what the run is doing in three cases that read differently before. A run whose coordinator stopped before it finished is `interrupted` instead of `unknown`, and `status --json` now says why in `interruption`, as `show --json` did. A smoke run whose checks failed is `failed`, agreeing with its exit code, instead of `succeeded`. When `wait --json` stops at `--timeout`, it reports the run's current state, usually `running`, with `timed_out: true` instead of `unknown`; its exit code is still 4. A run that finished while `status` or `wait --json` read it could also read as `unknown`; it now reads as running or finished.
