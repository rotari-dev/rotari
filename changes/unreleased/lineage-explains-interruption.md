---
kind: changed
interfaces: [cli]
---
`rotari lineage RUN_ID` prints the run's `Lifecycle:` line as `show` does:
for an interrupted run, how its coordinator stopped (the signal, time, and
host) or that no stop was recorded, how many jobs were never submitted, are
running, or are unknown, and the commands that recover the run.
`lineage --json` includes the same `interruption` object.
