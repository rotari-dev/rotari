# Work log: probe a host for why its jobs failed

## 2026-12-25 — Plan

- **Change:** wrote the [plan](plan.md); no code.
- **Reason:** the user asked whether the suggested probe confirms the cause of
  the failures, and to plan checks that follow from the cause and a note of
  what is not checked. A retry pinned to the node is kept as a later candidate.
- **Remaining:** decisions A–D and all phases.

## 2026-12-25 — Phase 1: measurement

- **Change:** the plan's Measured section; no code.
- **Reason:** decisions A–C needed real logs.
- **Plan impact:** a GPU fault is to be checked by starting CUDA with one GPU,
  not by listing all GPUs, and that phase now comes before readable paths.
- **Validation:** read-only; no Slurm job was submitted.
- **Remaining:** decisions A–D, phases 2–4.
