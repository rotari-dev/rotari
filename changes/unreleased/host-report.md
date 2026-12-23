---
kind: added
interfaces: [cli, mcp, python, web]
---
`rotari host-report` gathers, per host, how your jobs' attempts ended there across runs, projects, and state directories within `--since` (default 7d): failures by cause, the runs where `lineage` flagged the host as a possible node issue with the Slurm `--exclude` option, and the driver, CUDA version, memory, and local disks from `rotari probe` reports. It needs no monitoring service; it reports what your jobs saw, not the hosts' current state. `--json`, the Python client's `host_report()`, and the MCP tools `rotari_host_report` and `host_report` give the same for scripts and agents, and the Web UI's **Hosts** page shows it, linked from a run's node lines and a job's hosts.
