---
kind: fixed
interfaces: [cli, web, mcp]
---
A scheduler submission that rotari retries after a transient failure, such as an unreachable Slurm controller, is now one of the run's warnings, which `show`, the run's JSON, MCP, and the Web run page list. Before, a run started in the background or from the Web lost the retry message.
