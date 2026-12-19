---
kind: added
interfaces: [cli, server, web, python, mcp]
---
`rotari resubmit --dry-run` and **Preview** in the Web dialog show what the
active run would do, including commands and executor options, without
stopping or submitting jobs. When starting from a saved run, `retry` and
`run` warn about resubmit options they would drop. Use
`--use-resubmit-options` to keep additions such as `--exclude=ks600` on
the affected jobs only, without editing the queue.
