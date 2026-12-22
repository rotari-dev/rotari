---
kind: fixed
interfaces: [server]
---
A crash while a job is being submitted or waited for is now written to the state directory's `server.log` with its run ID and stack, as a crash of the run itself already was. Before, it reached only the run's coordinator log.
