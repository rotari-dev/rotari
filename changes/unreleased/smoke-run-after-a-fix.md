---
kind: fixed
interfaces: [cli, mcp]
---
After a smoke run fails and you fix the script, a new preview gives a new revision, so `run --smoke --async --if-revision` and MCP's `rotari_start_run` try the jobs again. They returned the failed trial before when the queue itself had not changed.
