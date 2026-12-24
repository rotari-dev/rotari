---
kind: added
interfaces: [cli, python]
---
`rotari probe-hosts` takes `--executor` and, without it, uses the configured executor, else `local`: `-e ssh --hosts ws01,ws02` probes each listed host over ssh, and `-e local` probes this host. Their jobs are stopped after 5 minutes, and `--pending-limit` is for Slurm only. A Slurm round now needs `-e slurm` unless slurm is the configured executor.
