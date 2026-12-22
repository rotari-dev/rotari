---
kind: fixed
interfaces: [cli, server]
---
A Slurm job whose own status file or accounting record arrives late, through an NFS cache or slurmdbd lag, now keeps its real exit code and hosts. Before, as soon as `squeue` reported it ended (such as `FAILED`), rotari recorded exit code 1 from that state. Rotari now waits up to 60 seconds for either record before falling back to the `squeue` state.
