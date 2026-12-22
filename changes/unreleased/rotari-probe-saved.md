---
kind: added
interfaces: [cli, web]
---
`rotari probe` inside a job saves its report in the attempt. `rotari show JOB` gives a `Probe:` verdict line and each report, `show --json` and `/api/run` carry them as `probes` and `probe_verdict` in each attempt, and the Web run page gains a Probe column and a Probe button showing what the job saw; a GPUs cell is marked when the probe saw fewer GPUs than the attempt was allocated. Over SSH, and wherever the report cannot be saved, `rotari probe` warns and its exit code is unchanged.
