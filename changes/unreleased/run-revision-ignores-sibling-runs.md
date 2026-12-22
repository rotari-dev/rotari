---
kind: changed
interfaces: [cli, mcp, python]
---
A `run` or `retry` preview's revision now covers the queue and the plan, not the project's other runs: `run --if-revision`, MCP `rotari_start_run`, and the real run of `run --smoke --then-run` no longer fail with `project changed` because another run of the project started or ended in between. A run's revision starts with `q`; `rotari check`, the Python client's `check()` and `rotari_check_project` report it as `queue_revision`, beside the project `revision` that edits such as `add`, `remove` and `delete` take. Passing one kind where the other is expected is refused with a message naming the kind the command takes.
