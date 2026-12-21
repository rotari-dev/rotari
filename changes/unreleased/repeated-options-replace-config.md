---
kind: changed
interfaces: [cli]
---
A repeated option given on the command line, such as `add --executor-option`, `--env`, or `run --watch-dir`, now replaces the values configured for it instead of adding to them, as its environment variable already did. With `executor-option = ["--partition=gpu", "--gres=gpu:1"]` in `[add]`, `rotari add --executor-option=--partition=cpu` records only `--partition=cpu`. Executor profiles still append command-line options to their own.
