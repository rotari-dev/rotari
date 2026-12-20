---
kind: changed
interfaces: [cli]
---
`change` now requires `--` before a replacement command when combining it with other edits. This prevents a split option value from silently replacing a job's command.
