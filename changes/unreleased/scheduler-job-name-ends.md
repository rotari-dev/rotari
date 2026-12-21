---
kind: fixed
---
An SGE job name made from a long job name starting with a digit keeps the whole `rotari show ATTEMPT_ID` at its end, and scheduler job names replace invisible format characters, such as a right-to-left override, with `_` as they do control characters.
