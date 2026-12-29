---
kind: added
interfaces: [python]
---
`Rotari.dask_cluster()` starts Dask workers as the jobs of one run, on any executor, gives a `distributed.Client`, and ends the workers after the `with` block. Connections are encrypted unless `security=False`.
