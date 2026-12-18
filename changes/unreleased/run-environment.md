---
kind: breaking
interfaces: [cli, mcp, python, web]
---
MCP jobs now default to `NONE`: standard `PATH`, job variables and rotari
metadata, without inherited `HOME` or virtual environments. To restore
inheritance from the MCP server, put `mode = "ALL"` under `[environment]`.
The same section applies to CLI and Python runs, which still default to
`ALL`. A declaration requires `mode`; use `pass` to select names and `set`
for literal values. Web run snapshots hide `set` values.
