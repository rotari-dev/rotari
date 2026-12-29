---
kind: added
interfaces: [python]
---
`Rotari.dask_cluster()` starts Dask workers as the jobs of one run, on any executor, for `distributed.Client(cluster)`, and ends them after the `with` block. Connections are encrypted unless `security=False`.
