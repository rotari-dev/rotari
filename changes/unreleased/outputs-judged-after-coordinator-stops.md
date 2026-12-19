---
kind: fixed
interfaces: [cli, web]
---
A job with `--require-written` outputs that finished after its run's
coordinator stopped no longer shows as failed with `missing_written` when it
wrote its outputs. `show`, `lineage`, the Web run, and `retry` now check its
recorded outputs against its declarations when they read it, so it succeeds
or fails as the coordinator would have judged it, and `retry` reruns only
jobs that really missed an output.
