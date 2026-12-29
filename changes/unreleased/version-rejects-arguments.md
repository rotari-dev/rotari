---
kind: fixed
interfaces: [cli]
---
`rotari version` and `rotari --version` report an error for an argument they do not take, such as `rotari version --update`, instead of ignoring it.
