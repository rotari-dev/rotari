---
kind: added
interfaces: [cli, web]
---
Failed jobs are now diagnosed when git refuses a repository another user owns or finds it locked by another git process, when jj cannot find a repository, revision, or remote or has a stale working copy, and when HTCondor holds a job after it started. See [Rule-based diagnosis](LOCAL_DIAGNOSIS.md).
