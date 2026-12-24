---
kind: added
interfaces: [web]
---
Scheduled probes take every executor `rotari probe-hosts` does: a schedule's `executor` may be `pbs`, `lsf`, or `sge` with a `queue`, or `ssh` or `local`, and the Host report page's schedule form offers them all, showing only the fields the chosen executor takes. A schedule without `executor` still means Slurm.
