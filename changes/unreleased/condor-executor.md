---
kind: added
interfaces: [cli, web, python, mcp]
---
`rotari add -e condor` runs jobs on an HTCondor pool whose hosts share a file system with the host running rotari. Options are submit commands, such as `--executor-option="request_gpus=1 request_memory=32GB"`, and `--condor-options`, `--condor-concurrency`, pending limits, `continue`, `suspend`, and `probe-hosts --hosts` work as for the other schedulers. An evicted job is not started again unseen: its attempt fails with the reason, and `--retry` runs it again as a new attempt. It is tested on a one-machine pool of HTCondor 26.0.3; see [HTCondor](EXECUTORS.md#htcondor).
