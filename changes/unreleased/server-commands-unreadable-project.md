---
kind: fixed
interfaces: [cli]
---
`rotari server status` and `rotari server shutdown` no longer give up on the whole state directory when one project's supervisors cannot be read: they name that project, still list or stop the others, and exit non-zero.
