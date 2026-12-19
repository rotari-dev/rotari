---
kind: changed
interfaces: [cli]
---
An unknown option now names the options it most likely meant, for example
`rotari status --project` answers `did you mean --project-name (-p)?`, and
is still rejected. `add` and `change` report unknown options in the same
words as other commands, with the pointer to `--help`, instead of Go's
`flag provided but not defined`.
