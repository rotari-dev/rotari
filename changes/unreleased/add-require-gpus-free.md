---
kind: added
interfaces: [cli, web, python, mcp]
---
New `rotari add --require-gpus N` and `--require-free DIR=SIZE` have the job's wrapper run `rotari probe` on the node before the command, so a job placed where it cannot use its GPUs or a full or missing scratch directory fails at once with `requirement not met on HOST: ...` instead of running. The failure kind `unmet_requirement` works with `--filter-failure-kind`, `--no-retry-on`, and `rotari lineage`, which names the hosts to exclude, except when the job asked for fewer GPUs than it requires or a shared file system is full: then it suggests requesting more or lowering the requirement. `change` replaces or clears them (`--clear-require-gpus`, `--clear-require-free`), and workflow manifests, executor profiles (`require-gpus`, `require-free`), Python `add()`/`change()`, MCP `add`, and the Web change API take them. The node needs the rotari binary that runs the run at the same path.
