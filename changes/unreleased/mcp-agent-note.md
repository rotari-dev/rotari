---
kind: added
interfaces: [mcp]
---
The default `agent` MCP tool set has `rotari_note`, which adds a note to a run (`run_id`) or one job attempt (`attempt_id`), as `rotari note` does, so an agent can record what it concluded after reading a run's results. A note changes no result, so the tool needs no preview.
