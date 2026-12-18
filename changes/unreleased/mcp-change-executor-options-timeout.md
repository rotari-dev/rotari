---
kind: added
interfaces: [mcp]
---
The MCP `change` tool takes `set_executor_options`, which sets single executor
options as `rotari change --set-executor-option` does, and `timeout`, so an
agent can raise a job's memory or time limit before a retry without the CLI.
