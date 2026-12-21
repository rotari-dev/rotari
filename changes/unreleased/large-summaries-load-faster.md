---
kind: changed
interfaces: [cli, web]
---

Listings that read many runs, such as `rotari jobs`, `rotari runs`, the Web **Recent jobs**, run history, and **Usage** pages, no longer read the whole result file of each run they only need the times of. A run whose jobs record many written-file overlaps can have a result file of megabytes, and `rotari jobs` across every state directory took about a quarter of its former time on such a state.
