---
kind: fixed
interfaces: [cli, server, python]
---
Jobs of a run started from within an array task no longer see that task's `ROTARI_ARRAY_TASK_ID`, `ROTARI_ARRAY_FIRST`, `ROTARI_ARRAY_LAST`, and `ROTARI_ARRAY_SIZE`, nor values you exported by hand; only array tasks have these variables. A script that used the outer number, or falls back to a default such as `${ROTARI_ARRAY_TASK_ID:-1}`, needs it given with `add --env ROTARI_ARRAY_TASK_ID=...`.
