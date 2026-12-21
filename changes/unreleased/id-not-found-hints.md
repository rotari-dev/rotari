---
kind: changed
interfaces: [cli, mcp, python]
---
`--run-id` and `--job-id` still take only IDs, but when a value is not found, the error now names the value and where rotari looked. If the value is a run name, the error lists the matching run IDs. If it is a job name, the error says to use `--job-name`. If the job ID is only in an older run, the error names that run for `--run-id`. Each hint also names the MCP argument. MCP `change` and `show` now take `job_name` as well as `job_id`.
