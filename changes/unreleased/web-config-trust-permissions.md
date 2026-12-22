---
kind: changed
interfaces: [cli, web]
---
`rotari web` now trusts the global config and a `--config FILE` for `allow-terminal`, `allow-exec`, `allowed-host`, and a control server's `host` and `auth-token` only when no other user can change them: the file and every directory leading to it must be owned by you or root and not writable by group or others (sticky directories excepted), as `launchers.toml` already must be. A file that fails is read like a project config for these options, with a warning naming the reason and the `chmod go-w` fix; its other options still apply.
