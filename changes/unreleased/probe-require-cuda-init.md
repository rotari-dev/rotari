---
kind: added
interfaces: [cli, web, python]
---
`rotari probe` and `rotari probe-hosts` take `--require-cuda-init` (`require_cuda_init` in scheduled probes), which is met only when CUDA really starts on the node: `nvidia-smi` can list a good GPU while a faulty one keeps CUDA from starting. It needs `python3` on the node. Probe reports also give each GPU's PCI bus address, which the driver's error messages name. On a possible node issue, `rotari lineage`, `rotari host-report`, and the Web UI now quote a line of a failed job's log that shows a GPU or driver fault, even where the job ended for another reason (`gpu_fault` in JSON), and the suggested probe then checks that CUDA starts.
