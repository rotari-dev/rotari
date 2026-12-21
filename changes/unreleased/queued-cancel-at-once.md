---
kind: fixed
interfaces: [cli, web, mcp]
---
Cancelling a job that waits behind a full concurrency limit, such as `--local-concurrency 2` with ten long jobs, now marks it cancelled within seconds, and its dependents stop waiting, instead of leaving it `pending` until a slot frees.
