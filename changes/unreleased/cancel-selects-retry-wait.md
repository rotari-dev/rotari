---
kind: fixed
interfaces: [cli, web, mcp]
---
`cancel --job-name`, `--stage`, `--matrix`, `--filter-state pending`, and the cancel of an array now select a job waiting out its retry delay, so the run does not retry it. Before, such a job read as finished, the selection skipped it or matched nothing, and the run started it again. A job blocked by a failed dependency is now finished rather than pending to these selections.
