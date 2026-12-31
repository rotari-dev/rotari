---
kind: changed
interfaces: [python]
---
The Python client warns when the `rotari` executable that it runs is an older release than the package, and says where that executable is. Waiting for a job then names both versions instead of ending in `KeyError: 'job_id'`. The error of `spark_cluster()` about an old Java says to set `JAVA_HOME`.
