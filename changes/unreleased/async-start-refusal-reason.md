---
kind: fixed
interfaces: [cli, web, mcp]
---
An asynchronous start that rotari refuses, such as `rotari run --async` after a competing start has already taken the queue, now always reports why instead of sometimes failing with `failed to contact server: EOF`. This also applies to `rotari continue --async`, continuing a run from the Web UI, and MCP run starts.
