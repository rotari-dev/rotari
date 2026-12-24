---
kind: added
interfaces: [cli, mcp, python]
---
`rotari add -e slurm --pending-limit 30m` gives up on a Slurm, PBS, LSF, or Grid Engine job the scheduler has not started 30 minutes after rotari submitted it: rotari cancels it, and it fails with a message saying so, on no host. Time spent waiting in rotari, such as for a concurrency limit, does not count. `rotari change --pending-limit` and `--clear-pending-limit` edit it, `rotari show` of the job prints it, and the MCP `add` and `change` tools take `pending_limit`.
