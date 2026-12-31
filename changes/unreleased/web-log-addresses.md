---
kind: added
interfaces: [web]
---
Web addresses in a job's **Log** are links, such as the page of a run on W&B, also in a static export. An address such as `http://127.0.0.1:8888` belongs to the host the job ran on: on the host of `rotari web` it opens through **Ports**, and for a running job on another host the page names the host and gives an `ssh -L` command to copy for your own computer.
