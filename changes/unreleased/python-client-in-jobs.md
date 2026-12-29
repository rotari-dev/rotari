---
kind: fixed
interfaces: [python]
---
The Python client works inside a job. `run()`, `list_jobs()`, and other calls that name their target took the surrounding job's `ROTARI_RUN_ID` and `ROTARI_JOB_ID` as further options and failed.
