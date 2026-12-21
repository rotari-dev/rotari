---
kind: fixed
interfaces: [cli, web]
---
`usage`, `show --json`, and the Web run page no longer count a job of an interrupted run as running for ever. Its time ends at the coordinator's last heartbeat once no heartbeat has come for six minutes, and stays there after `unlock`. Before, it grew until the run was unlocked, and then ended at the unlock.
