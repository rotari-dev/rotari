---
kind: fixed
interfaces: [cli]
---
An array of one task, such as `--array 1-1`, now runs on PBS instead of failing as `qsub` refuses such an array.
