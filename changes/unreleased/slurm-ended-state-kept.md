---
kind: fixed
interfaces: [cli, web, mcp, python]
---
A Slurm job that `squeue` showed as ended, such as `NODE_FAIL`, keeps that result when Slurm then drops its record and `sacct` and the job's own status say nothing. Before, it became `unknown`, which is not counted as a failure and not retried automatically.
