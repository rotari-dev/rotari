---
kind: fixed
interfaces: [cli, web, mcp]
---
`rotari resubmit` without new options or `--cancel` says why it skips each job more exactly: a job still waiting to be submitted is no longer called running, and a job that has not started its next attempt is no longer told to take new options it was not given.
