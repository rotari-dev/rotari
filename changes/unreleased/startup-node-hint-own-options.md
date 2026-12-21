---
kind: fixed
interfaces: [cli, web, mcp]
---
The hint for jobs that failed at startup without logs on one Slurm node no longer suggests a retry's `--executor-option=--exclude=NODE` when those jobs have their own executor options, which it does not reach; it says to add `--exclude=NODE` to the jobs' executor options, as the failures-by-node suggestion does.
