---
kind: fixed
interfaces: [server]
---
When the supervisor of a run resumed with `rotari continue` crashes while submitting or waiting for jobs, `server.log` now records the error with the run's ID, as for other runs.
