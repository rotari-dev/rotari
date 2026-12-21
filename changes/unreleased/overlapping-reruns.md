---
kind: added
interfaces: [cli, mcp]
---
`rotari retry` and `rotari run` warn at preview and start if another active run in the project is already rerunning the same job from the same saved run, or an interrupted run may still be rerunning it without its coordinator. The warning identifies the run to inspect, or to take over with `rotari continue`, without blocking intentional parallel work.
