---
kind: fixed
interfaces: [cli, web, mcp]
---
A notification command of a run started inside a rotari job no longer gets that job's variables, such as `ROTARI_ATTEMPT_ID`, `ROTARI_JOB_DIR`, and `ROTARI_LABEL_FILE`, so a `rotari` command it runs, or a label it writes, does not act on that job.
