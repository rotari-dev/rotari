---
kind: added
interfaces: [cli]
---
`rotari host-report` gathers, per host, how your jobs' attempts ended there across runs, projects, and state directories within `--since` (default 7d): failures by cause, the runs where `lineage` flagged the host as a possible node issue with the Slurm `--exclude` option, and the driver, CUDA version, memory, and local disks from `rotari probe` reports. It needs no monitoring service; it reports what your jobs saw, not the hosts' current state. `--json` gives the same for scripts and agents.
