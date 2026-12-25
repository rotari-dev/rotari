---
kind: fixed
interfaces: [cli, mcp]
---
Repeating an asynchronous start with the same `--if-revision` now returns the run it started also with `--to-project`, and with `--smoke --then-run` once the real run has started. These failed with `project changed`.
