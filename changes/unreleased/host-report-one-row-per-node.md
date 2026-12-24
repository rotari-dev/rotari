---
kind: fixed
interfaces: [cli, web, mcp, python]
---
`rotari host-report` no longer splits one Slurm node into two rows when older attempts recorded only its full hostname: they count on the node that newer attempts recorded with that hostname, and a suggested `--exclude` uses the node's Slurm name.
