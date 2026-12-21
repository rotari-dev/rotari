---
kind: fixed
interfaces: [cli, mcp, web, python]
---
`unlock` no longer needs `--assume-stopped` to release a run whose Slurm or PBS jobs have ended and been purged from the queue. When `squeue` answers `Invalid job id specified` (or `qstat` answers that the job is unknown or finished) and accounting has a terminal record, the job now counts as stopped. Before, every such job was `unknown`, so releasing an interrupted run always took an attestation. Other queue failures still leave the job unknown.
