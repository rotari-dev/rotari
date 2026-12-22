---
kind: changed
interfaces: [mcp]
---
The MCP warning that jobs default to the `NONE` environment now comes once per MCP session for each project, with a note that it will not be repeated, instead of in every response that reports a run's environment (run and retry previews and starts, `continue`, `lineage`). Every response still reports `environment` and `environment_summary`, and a new session or another project gets the warning again.
