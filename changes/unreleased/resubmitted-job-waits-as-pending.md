---
kind: fixed
interfaces: [cli, web, mcp]
---
A job that `rotari resubmit` runs again reads as `pending` until its next attempt starts, not as `failed`. While it waits for a slot, `wait -j` waits for it, `cancel --job-name` and filters reach it, and `rotari continue` runs it again if the run's coordinator stopped meanwhile.
