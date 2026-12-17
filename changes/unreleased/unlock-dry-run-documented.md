---
kind: changed
interfaces: [cli, mcp]
---
`rotari unlock --help`, the MCP `unlock` tool, and `rotari guide` now say
what `--dry-run` prints (whether `unlock` may recover the run, whether it
would finalize or release it, and the evidence about its coordinator and
jobs) and to run it before `rotari unlock`.
