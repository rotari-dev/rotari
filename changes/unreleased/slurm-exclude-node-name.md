---
kind: fixed
interfaces: [cli, web]
---
On Slurm clusters whose nodes report a fully qualified hostname, such as `gpu12.cluster.example`, the `--exclude` that `rotari lineage`, `show` failure groups, and the Web run page suggest for `unreadable_path` and `unmet_requirement` failures, and for hosts where jobs failed quickly, named that hostname, which `sbatch` rejects as an invalid node name. Jobs now record the node's name as Slurm knows it (`SLURMD_NODENAME`), and the suggestions and `resubmit:` / `retry:` commands exclude the node by that name. The host lists and `--filter-host` still use the hostname. Results recorded before this change keep suggesting the hostname.
