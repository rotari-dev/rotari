---
kind: added
interfaces: [cli, mcp]
---
A run whose coordinator stopped no longer goes quiet after its single `run.interrupted` notice. Until it is continued, released, or deleted, `status`, `show`, `lineage`, `wait`, `run`, `retry`, `add`, `change`, and `usage` print one warning naming every interrupted run of the state directory, whichever project they act on, with its unfinished job count and the `rotari continue … --dry-run` command for the oldest. MCP tools pass it on in `warnings`. This helps most when each experiment has its own project.
