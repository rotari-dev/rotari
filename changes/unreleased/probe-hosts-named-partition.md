---
kind: fixed
interfaces: [cli, web]
---
`rotari probe-hosts --hosts` on Slurm, and a schedule that names `hosts`, now submit a host outside the default partition to a partition that has it. Before, `sbatch` refused the probe with `Requested node configuration is not available`, although `--dry-run` listed the host.
