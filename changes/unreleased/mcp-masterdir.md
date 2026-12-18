---
kind: fixed
interfaces: [mcp, server]
---
Runs started through MCP now register and share global concurrency limits
in the server's `--masterdir`, even when `ROTARI_MASTERDIR` is unset or
points elsewhere. This also applies to the full run after a smoke test.
