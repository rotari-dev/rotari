---
kind: fixed
---
A later SSH job now prunes, after the 30-day retention, the remote state of an SSH job that ended before its process could be recorded, such as one whose `--require-readable` check failed at once; before, such directories were kept for good.
