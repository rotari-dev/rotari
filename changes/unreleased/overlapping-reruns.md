---
kind: added
interfaces: [cli, mcp]
---
`rotari retry` and `rotari run` warn at preview and start if another active run in the project is already rerunning the same job from the same saved run. The warning identifies the run to inspect without blocking intentional parallel work.
