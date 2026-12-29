---
kind: changed
interfaces: [web]
---
Scheduled probes have moved from the Host report page to a page of their own, **Scheduled** in the sidebar, which lists those of every state directory in one table and says when the server last looked for due ones. The page says what each kind of task is for. The sidebar marks the link while one fails or is skipped. Stopping `rotari web`, from its terminal or with **Stop server**, says how many scheduled tasks stop with it. `probe-hosts.toml` and `/api/probe-hosts` are unchanged, except that the latter also gives `looked_at`.
