---
kind: added
interfaces: [cli, web, python]
---
`rotari probe` and `rotari probe-hosts` take `--require-readable PATH` (`require_readable` in scheduled probes), the same check that `rotari add --require-readable` makes before a job. The probe suggested for a possible node issue uses it when jobs were stopped there by a path they could not read, and one that reads them all takes the mark off the host.
