---
kind: changed
interfaces: [cli, mcp, python]
---
`run` and `retry` now say when they use a saved run instead of the next
queue and how many jobs stay queued. `change --run-id` confirms that it
edited only the queue, not the saved run.
