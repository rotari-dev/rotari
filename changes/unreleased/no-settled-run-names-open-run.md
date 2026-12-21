---
kind: fixed
interfaces: [cli, web, mcp]
---
`retry` and `copy` without a run ID, in a project whose runs are all still running or interrupted, no longer say the project has no previous run: they name the newest run and give the `rotari wait` command, or the `continue` and `unlock` commands that recover an interrupted run.
