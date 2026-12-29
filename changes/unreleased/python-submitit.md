---
kind: added
interfaces: [python]
---
Code written for submitit can submit through rotari: replace `import submitit` with `from rotari import submitit`. `AutoExecutor` then starts rotari runs on Slurm, locally, or on another executor, including arrays, several tasks, and checkpoints at a time limit.
