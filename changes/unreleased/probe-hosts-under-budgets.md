---
kind: fixed
interfaces: [cli, web]
---
`rotari probe-hosts`, scheduled probes, and **Probe now** work with usage budgets: a probe records the GPUs and CPUs it takes, so it no longer keeps every later job from starting under a `gpu_hours` or `cpu_hours` budget, and a round that a budget or another error refuses leaves no jobs queued to block the next one.
