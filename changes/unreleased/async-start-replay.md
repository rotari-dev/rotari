---
kind: fixed
interfaces: [cli, mcp]
---
Repeating an asynchronous run or retry with the same `--if-revision` request returns the run already accepted instead of failing with a stale-revision error. Reusing the revision with different inputs is refused.
