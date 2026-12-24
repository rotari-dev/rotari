---
kind: added
interfaces: [cli, web, python, mcp]
---
A failed job now shows how busy its node was. Each attempt records the node's load average, CPU count, and available memory as it starts and finishes, and `rotari show -j` prints them for a failed one, such as `Node at failure: load 182.4 (32 CPUs), memory 3.1 of 251.6 GiB available`. The Web run page shows the values at the failure under the job's hosts, `rotari lineage` beside a possible node issue, and `rotari probe` reports the same of the node now. They are for you to weigh: no failure cause or `--exclude` suggestion changes. Linux only; `show --json` gives them as `node_at_start` and `node_at_finish`.
