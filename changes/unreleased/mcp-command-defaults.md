---
kind: breaking
interfaces: [mcp]
---
Both MCP profiles ignore command defaults inherited from the server's
environment and warn by name. Move defaults such as `ROTARI_RUN_SLURM_OPTIONS`
and `ROTARI_WATCH_DIR` to the workspace config or supply tool arguments.
