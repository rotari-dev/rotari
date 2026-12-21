---
kind: changed
interfaces: [cli]
---
`rotari add`, with `--dry-run` too, shows the executor and executor options the jobs record (`executor=` and `executor_options=[...]`, and `executor` and `executor_options` with `--json`), so you can check what a profile or your config gives before adding.
