---
kind: fixed
interfaces: [cli, web, mcp]
---
`rotari cancel` no longer fails, leaving other jobs running, when a Slurm, PBS, SGE, or LSF job is waiting out its retry delay. A job that cannot be cancelled no longer keeps the request from the jobs after it: the others are cancelled, and the error names each job that was not.
