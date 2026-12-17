---
kind: added
interfaces: [cli, web, mcp, python]
---
`rotari lineage RUN_ID` prints `Failures by node:`, counting on each host where jobs failed how many failed, failed within 60 seconds, succeeded, and are running. A host where two or more jobs failed within 60 seconds while jobs ran on other hosts, such as a node that cannot see a file system, gets a suggestion to exclude it, with a `resubmit:` command while the run is going or a `retry:` preview once it has finished. `lineage --json`, `rotari_run_summary`, and the Web API carry the counts as `nodes`, and the Web run page shows the suggestion under Failure causes.
