---
kind: added
interfaces: [cli, web, python, mcp]
---
Concurrency limits across runs: `[concurrency.global]`,
`[concurrency.basedir]`, and `[concurrency.project]` tables limit the jobs
submitted or running at once of every run, of a basedir, or of a project,
with keys `total`, an executor kind such as `slurm`, `batch`, and `tag.KEY`
(`tag.idea = 10` allows 10 jobs per value of the tag `idea`), so a loop of
several runs no longer has to count `squeue`. They are read only from the
global, basedir, or project config, and the Web UI won't save one elsewhere.
`[concurrency.run]` takes the same keys for one run, with the new
`run`/`retry` options `--total-concurrency` and `--tag-concurrency KEY=N`. A
held job shows a wait such as `global total limit (50/50)`, and
`rotari status` lists the limits and counts under `Limits:`. Runs started
by the MCP `agent` profile now honor these and `[concurrency.run]` limits.
Runs started before a limit was set, or by older versions, are not counted.
See "Shared concurrency limits" in docs/CONFIGURATION.md.
