---
kind: added
interfaces: [cli, web, python, mcp]
---
Usage budgets: `[budget.project]` (or `global`, `basedir`, `run`) in the config bounds GPU-hours, CPU core-hours, wall hours, or attempts, in all, per window such as `[budget.project.per."7d"]`, or per value of a tag. Once one is used up, running jobs end, the others fail without starting (failure kind `budget`), including those still queued in Slurm, PBS, LSF, or SGE, and new runs are refused until you raise it. `rotari status` shows what is used, and deleting runs gives nothing back. An attempt with an unknown GPU or CPU count stops new starts under a budget of that count; give such jobs `--assume-gpus` or `--assume-cpus`.
