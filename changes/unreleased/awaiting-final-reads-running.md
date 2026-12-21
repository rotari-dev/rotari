---
kind: fixed
interfaces: [cli, web, mcp]
---
`show`, `jobs`, the Web UI, and MCP `show` no longer report a job as failed while its run may still retry it, such as during its retry delay or the moment after its attempt exits. The job reads as `running` until the run records its final result, as `resubmit` and `cancel` already treated it.
