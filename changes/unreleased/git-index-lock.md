---
kind: fixed
interfaces: [cli, server]
---
Recording which code a job runs from no longer takes git's index lock, so a `git add` or `git commit` in a job, or your own, no longer fails with "Unable to create '.git/index.lock': File exists" while other jobs of the run are being submitted.
