---
kind: changed
interfaces: [cli, mcp]
---
`rotari change --run-id` now says that the queue holds all of the restored run's jobs, successful ones included, and `change` or `remove` on an empty queue says that `--run-id` would copy all of a run's jobs into the queue before the edit.
