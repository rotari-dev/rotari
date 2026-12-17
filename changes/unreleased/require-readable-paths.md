---
kind: added
interfaces: [cli, web, python, mcp]
---
`rotari add --require-readable PATH` checks on the node, before the job's command starts, that a path such as a shared file system's directory can be read. On a node that cannot see it, the job fails at once without running its command, with the error `required path not readable on HOST: PATH`. Such failures have the failure kind `unreadable_path`, and `rotari lineage` lists their hosts and suggests excluding them, such as with `--executor-option=--exclude=HOST` on Slurm. A working directory the node cannot enter is now recorded the same way, with its host, instead of leaving the attempt without a status. `change`, workflow manifests (`require_readable`), the Python client, MCP `add`, and the Web change API take the paths too.
