---
kind: fixed
interfaces: [cli]
---
`rotari info` no longer fails with nothing reported when one project's supervisors or runs cannot be read: it reports the other projects, names that project in an error and under `unreadable_projects` in `--json`, and exits non-zero.
