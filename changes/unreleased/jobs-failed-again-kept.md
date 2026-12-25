---
kind: fixed
interfaces: [cli, web]
---
In `rotari jobs` and the Web UI's Recent jobs, a job that a later run failed again stays "failed again" after a newer run that only carries the failure on. Before, it went back to "still failing".
