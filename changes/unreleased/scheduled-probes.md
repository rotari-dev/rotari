---
kind: added
interfaces: [cli, web]
---
`rotari web` runs `rotari probe-hosts` rounds on a schedule from inside the Web server. Each state directory's `probe-hosts.toml` lists the schedules (targets, checks, `interval`, default 6h); `rotari config --probe-hosts` writes its commented template, and the Host report page's **Scheduled probes** section lists, adds, edits, deletes, and turns them on or off. A round is skipped while the previous one is still running, and only one server submits a state directory's rounds at a time. A server on a host without the scheduler's commands leaves rounds to one that has them. Nothing runs until you add a schedule; `--allow-exec`, on by default, covers it, and `--allow-exec=false` stops it.
