---
kind: fixed
interfaces: [web]
---
`rotari web` removes its launch directory on exit when the temporary directory is on NFS, instead of leaving an empty `rotari-web-launches-*` directory behind.
