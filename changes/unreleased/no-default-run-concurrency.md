---
kind: breaking
interfaces: [cli, web, python, mcp]
---
A run no longer limits itself to 8 local jobs and 8 submitted jobs per executor
unless told otherwise: without `--local-concurrency`, `--batch-concurrency`, or
`--<executor>-concurrency` (or the same keys in `[run]` config), every ready
job starts or is submitted at once. `0` also means no limit, and a negative
value is an error, including a negative `--<executor>-concurrency`, which
was silently ignored. `rotari status` shows `local=no limit`, `run --dry-run`
estimates with `concurrency=none`, and the Web usage page estimates as if
every queued job runs at once. To keep the old behavior, set
`local-concurrency = 8` and `batch-concurrency = 8` under `[run]` in your
config.
