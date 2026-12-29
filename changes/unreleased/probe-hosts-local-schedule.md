---
kind: fixed
interfaces: [web]
---
Saving a scheduled probe with the executor ssh or local from the Web UI no longer writes `pending_limit = "0s"`, which left the whole `probe-hosts.toml` unread. If yours has that line, delete it.
