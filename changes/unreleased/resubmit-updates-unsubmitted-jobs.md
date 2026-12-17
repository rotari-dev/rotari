---
kind: added
interfaces: [cli, web, python]
---
`rotari resubmit --executor-option` now gives the new options to jobs of the active run that have not been submitted yet, such as those waiting for a dependency, a free slot, or a retry delay: they are reported as `updated`, keep their place, and are submitted with the options appended (for Slurm, a later `--partition` wins), without being stopped or run an extra time. Jobs already submitted are still skipped, naming `--cancel` and, for Slurm, `scontrol update`. `rotari change`, which edits only the queue for the next run, now prints the `rotari resubmit` command that applies new executor options to an active run's unfinished jobs, and the Web UI shows that warning when a queued job is saved.
