---
kind: added
interfaces: [cli, python]
---
`rotari probe-hosts` also probes hosts on PBS, LSF, and Grid Engine: `-e pbs --queue gpu` (or `--hosts`) lists the queue's hosts with their states, skips those not taking jobs, and pins one small job with a 5-minute limit to each; rotari cancels a probe the scheduler has not started within `--pending-limit`.
