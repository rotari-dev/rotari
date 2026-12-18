---
kind: changed
interfaces: [cli, web, mcp, python]
---
Failed Slurm jobs can include `sacct` state and memory evidence in their diagnosis, including comparable peak and requested memory, without treating exit 137 alone as proof of out-of-memory.
