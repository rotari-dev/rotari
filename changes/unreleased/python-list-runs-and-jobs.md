---
kind: added
interfaces: [python]
---
The Python client can find runs and jobs that an earlier script started: `list_runs()`, `get_run()`, `list_jobs()`, and `get_job()` return the same `Run` and `Job` objects as `run()` and `add()`. Jobs have `result()`, `exception()`, `done()`, `running()`, and `cancelled()`, as futures do, and `as_completed()` yields them as they end. `result()` waits for one job and raises `JobError`, with the exit code and the end of the log, if it failed; `Run.results()` does so for all jobs of a run.
