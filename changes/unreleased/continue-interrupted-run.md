---
kind: added
interfaces: [cli, web, mcp, python]
---
`rotari continue` resumes an interrupted run under a replacement coordinator, reattaching supported active jobs without submitting them again. The Web Recover dialog, MCP tools, and Python client can preview and start the same handover; each generation is recorded in inbox notifications.

The Web Recover dialog requires explicit acceptance when the coordinator's
environment changed, matching the CLI, MCP, and Python client.

When a run is interrupted, the CLI, Web run list and details, MCP, and
notifications show how to preview and continue it before suggesting
`unlock`. For registered runs, `rotari continue RUN_ID --dry-run` works
without a project or state directory.
