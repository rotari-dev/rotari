---
kind: added
interfaces: [cli, web, python]
---
You can now check a possible node issue on the spot. `rotari lineage` and `rotari host-report` print a `probe:` command beside a Slurm node they flag, ready to run: it submits one `rotari probe-hosts` job to that node, checking one usable GPU when the failed jobs had GPUs and that the directories they ran in can be written, and again whatever an earlier probe there found not met. A probe that passes takes the possible node issue mark off a host only when it met everything the marked jobs failed on; otherwise the mark stays and `host-report` says why. A `not checked:` line names the causes of the failures that the probe does not look at. `host-report --json` gives it for every Slurm node (`probe_target`). In the Web UI, **Probe now** on the Host report page, for flagged and other nodes alike, and beside a possible node issue on a run page shows the plan, submits it once you confirm, and links the run.
