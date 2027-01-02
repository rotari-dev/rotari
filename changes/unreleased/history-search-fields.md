---
kind: added
interfaces: [web]
---
**History search** finds jobs by tag, label, failure kind, matrix, notes, and the text of their logs, and runs by who started them, their commit or change ID, and their notes. A tag written as `lr=0.1` finds exactly that tag; another word finds part of a key or value. A job's host is also found by its Slurm node name, as with `--filter-host`. Logs are read only for a search that asks for them. When a run's record cannot be read for a condition, the results name the run instead of leaving it out silently.
