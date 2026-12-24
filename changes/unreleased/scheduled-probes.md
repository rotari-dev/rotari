---
kind: added
interfaces: [cli, web]
---
`rotari web --allow-probe-hosts` runs `rotari probe-hosts` rounds on a schedule from inside the Web server. Each state directory's `probe-hosts.toml` lists the schedules (targets, checks, `interval`, default 6h); `rotari config --probe-hosts` writes its commented template, and the Host report page's **Scheduled probes** section lists, adds, edits, deletes, and turns them on or off. A round is skipped while the previous one is still running, and only one server submits a state directory's rounds at a time. The option is off by default and is read only from the command line, the environment, the global config, or `--config`.
