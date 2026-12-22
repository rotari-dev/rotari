---
kind: fixed
interfaces: [cli, server, mcp, python]
---
`rotari run` and `retry` with `--run-id R --job-id X` now say that job ID `X` was not found in run `R` when it is not among that run's jobs. They used to say it was not found in the queue, although they looked only in run `R`.
