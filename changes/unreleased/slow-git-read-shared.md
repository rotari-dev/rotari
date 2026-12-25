---
kind: fixed
interfaces: [cli, server]
---
In a repository where `git status` takes longer than a second, the tasks of an array are no longer submitted one `git status` at a time, and a process that git leaves running no longer holds up a run.
