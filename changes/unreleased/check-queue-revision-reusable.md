---
kind: fixed
interfaces: [cli, python, mcp]
---
The `queue_revision` that `rotari check` and MCP's `rotari_check_project` report now always starts a run: after a start used one, the next check reports another, where a second guarded `retry` was refused before. `rotari_start_run` also takes it, which it always refused.
