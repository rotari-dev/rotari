---
kind: fixed
interfaces: [web]
---
On the run page, Cancel selected now also cancels jobs waiting in their executor's queue, such as Slurm jobs shown as `waiting (recorded)`, and is offered whenever a checked job can be cancelled, not only when one is running.
