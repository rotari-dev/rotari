---
kind: added
interfaces: [mcp]
---
The default `rotari mcp --listen` tool set now includes `continue`. Preview
with `dry_run: true`, then continue an interrupted run on the listener's
host without changing its run ID or resubmitting active jobs.
