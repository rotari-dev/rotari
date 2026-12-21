---
kind: fixed
interfaces: [cli, web, mcp]
---
Cancelling a job, or its whole run, while the job waits out its retry delay now takes effect within a second. Before, the job read as running and the run stayed active until the delay ended, which with `--retry-delay 1h` meant an hour.
