---
kind: added
interfaces: [cli, web]
---
`rotari web` can continue the interrupted runs of a cluster for you. Where a login node ends the supervisor of your run, add the cluster on the **Scheduled** page: every 5 minutes the server on your machine logs in with ssh, continues what was interrupted, and shows what it continued, what it left, and why. The cluster needs only `rotari`, not `rotari web` or cron. Start runs there with `--save-env` so that they can be continued from the ssh session. The new `rotari continue --all` does the same by hand on any host.
