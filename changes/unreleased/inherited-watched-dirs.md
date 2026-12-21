---
kind: fixed
---
A `rotari run` started inside a job of a run that watches directories no longer records written files, or searches declared outputs, from the outer run's settings: each run sets `ROTARI_WATCHED_DIRS` to its own list, empty when it watches none.
