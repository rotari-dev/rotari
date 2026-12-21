---
kind: fixed
interfaces: [cli]
---
`rotari run --async --to-project NAME` and `rotari retry --async --to-project NAME` create the project `NAME` when it does not exist yet, as they do without `--async`, instead of failing with `server failed to start`.
