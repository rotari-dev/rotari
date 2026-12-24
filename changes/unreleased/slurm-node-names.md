---
kind: changed
interfaces: [cli, web, mcp, python]
---
A Slurm node now goes by its Slurm name (as `sinfo`, `--exclude`, and `--nodelist` use it) in a run's Failures by node and in `rotari host-report`, rather than its hostname, which can be a fully qualified name such as `gpu12.cluster.example`. A job whose wrapper never started, known only from Slurm, now counts on the same node as the others, and so does one run by an older rotari whose wrapper recorded only the hostname. `host-report` shows the hostname after the node's name when it differs (`hostnames` in JSON), the Web Host report page's host filter matches either name, and `--filter-host` also matches a job's Slurm node name.
