---
kind: added
interfaces: [cli]
---
`rotari probe-hosts` checks Slurm hosts with `rotari probe` on demand: it submits one probe job per host named with `--hosts` or found in a `--partition` (skipping and listing down or drained nodes), named `probe-HOST` and pinned to that host with minimal requests, and starts them as a run in the `probe-hosts` project of the state directory. At most `--probe-concurrency` (default 2) run at once, and Slurm removes a probe that has not started within `--pending-limit` (default 10m), so a busy host is not waited for. `--require-gpus`, `--require-cuda`, `--require-free`, and `--require-writable` add checks; `--dry-run` shows the plan. `rotari host-report` then shows what the probes found.
