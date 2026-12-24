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

## 2026-12-25 — Phase 2: say what is not checked

- **Change:** `probe_target.not_checked`, and a `not checked:` line under
  `probe:` in `lineage` and `host-report` and under Probe now, repeated in its
  confirmation. `POST /api/probe-hosts/round` refuses the field.
- **Reason:** the user accepted decisions A–D as proposed.
- **Plan impact:** none. The cause names are the ones `lineage` groups by.
- **Validation:** `TestProbeTargetNamesTheCausesItDoesNotCheck`, and the
  conformance tests of CLI-48, CLI-62, and WEB-97.
- **Remaining:** phases 4 and 3, and a real probe of `ks201`, which needs the
  user's approval.
