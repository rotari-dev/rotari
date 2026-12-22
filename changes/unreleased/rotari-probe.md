---
kind: added
interfaces: [cli]
---
New `rotari probe` reports the CPUs, memory, NVIDIA GPUs, and disks a process can use on its node, and exits 1 when a requirement such as `--require-gpus 1`, `--require-cuda 12.1` (the driver supports that CUDA version), or `--require-free /scratch=50G` is not met. Put it in front of a job's command, as in `rotari probe --require-gpus 1 && python train.py`, so a job on a node where it cannot see its GPU or scratch space stops at once instead of running slowly for hours; the failure gets the diagnosis "Probe requirement not met on the node", grouped by host in `rotari lineage`. A shortfall every node shares, `--require-gpus` beyond `--allocated-gpus N` or `--require-free` on a full network file system, is noted as such.
