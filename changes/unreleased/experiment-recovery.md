---
kind: added
interfaces: [cli]
---
`rotari experiment --dry-run --json GOAL.json` checks evaluation outputs against the declared input, checkpoint and evaluation versions. Review which targets to reuse, monitor, evaluate or hold, then supply the saved plan with `--approve PLAN.json --if-revision REVISION` to start only the missing evaluations. The next queue and earlier results stay intact.
