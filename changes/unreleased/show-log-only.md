---
kind: added
interfaces: [cli, python]
---
`rotari show JOB --log-only` prints a job's log and nothing else, for a pipe or a file, and `job.log()` returns it in the Python client. Both take `tail` and, for a job with separate logs, `stream`.
