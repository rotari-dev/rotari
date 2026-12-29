---
kind: added
interfaces: [python]
---
The Python client can find runs and jobs that an earlier script started: `list_runs()`, `get_run()`, `list_jobs()`, and `get_job()` return the same `Run` and `Job` objects as `run()` and `add()`. Jobs have `done()`, `running()`, and `cancelled()`, and `as_completed()` yields them as they end.
