---
kind: added
interfaces: [cli, web, python]
---
`rotari run --notify always` and `rotari retry --notify always` notify how that run ended whatever `notifications.toml` selects, and `--notify never` notifies nothing of it. Scheduled queues and scheduled probes have the same choice, in their forms and as `notify` in their files.
