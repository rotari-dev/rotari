---
kind: changed
interfaces: [cli, web]
---
A job run with `--watch-dir` now lists at most the 10 most recent other jobs that wrote its files, and counts the rest in one line (`written_overlaps_omitted` in JSON). When many jobs write one shared file, the run's summary used to grow by megabytes and slowed every page that read it.
