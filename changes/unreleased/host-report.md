---
kind: added
interfaces: [cli, mcp, python, web]
---
`rotari host-report` gathers, per host, how your jobs' attempts ended there across runs, projects, and state directories within `--since` (default 7d): failures by cause, the runs where `lineage` flagged the host as a possible node issue with the Slurm `--exclude` option, and the driver, CUDA version, memory, and local disks from `rotari probe` reports. Each cause shows when its newest failure was, the newest failures are listed with their run and job, and the Web UI draws them on a timeline, red where a run flagged the host. It needs no monitoring service; it reports what your jobs saw, not the hosts' current state. `--json`, the Python client's `host_report()`, and the MCP tools `rotari_host_report` and `host_report` give the same for scripts and agents, and the Web UI's **Host report** page shows it, with each host's failures a click away, linked from a run's node lines and a job's hosts.
