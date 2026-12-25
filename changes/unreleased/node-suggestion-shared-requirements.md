---
kind: fixed
interfaces: [cli, web, mcp, python]
---
A run's Failures by node and `rotari host-report` no longer suggest excluding a host whose jobs only stopped at a `--require-gpus` or `--require-free` requirement that no node could meet, because the job was allocated fewer GPUs or a shared file system is full.
