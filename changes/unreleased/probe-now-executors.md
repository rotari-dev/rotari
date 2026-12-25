---
kind: added
interfaces: [cli, web, python]
---
**Probe now** in the Web UI is now on every host of the Host report page, not only Slurm nodes, and beside every possible node issue on a run page. A list beside it chooses how the probe is submitted: Slurm, PBS, LSF, Grid Engine, ssh, or local, which probes only the host the server runs on. It starts as the executor the host's jobs ran with. `host-report --json` and `lineage --json` give such hosts a `probe_target` too, marked `host_unconfirmed` and without a ready `command`, since the executor may know the host by another name.
