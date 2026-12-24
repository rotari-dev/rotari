---
kind: changed
interfaces: [cli, web, mcp, python]
---
A run's Failures by node and `rotari host-report` no longer call a host a possible node issue, or suggest `--exclude` for it, because of failures that are the jobs' own: a quick failure does not count when a job failed with the same cause and exit code on a host where other jobs succeeded or ran longer. The same cause on several hosts where nothing worked still points at each of them, and Slurm jobs that failed at startup without logs always count.
