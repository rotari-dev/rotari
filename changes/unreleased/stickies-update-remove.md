---
kind: added
interfaces: [cli, python, mcp]
---
Sticky notes can be read, rewritten, and deleted outside the browser: `rotari stickies show`, `update`, and `remove`, the Python client's `show_sticky()`, `update_sticky()`, and `remove_sticky()`, and the MCP tools `stickies_update` and `stickies_remove` (`rotari_stickies_update` and `rotari_stickies_remove` in the agent profile). `--page` also takes a run ID or an attempt ID.
