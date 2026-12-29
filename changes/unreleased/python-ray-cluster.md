---
kind: added
interfaces: [python]
---
`Rotari.ray_cluster()` starts Ray nodes as the jobs of one run, on any executor, connects `ray` to them, and ends them after the `with` block. It needs Ray 2.61 or later.
