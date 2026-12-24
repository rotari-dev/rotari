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

## 2026-12-25 — Phase 4: GPUs

- **Change:** `--require-cuda-init` in `rotari probe`, `probe-hosts`, scheduled
  probes, and Probe now; each GPU's PCI bus address in reports; `gpu_fault`, a
  log line of a flagged host's job, in `lineage`, `host-report`, the Web UI, and
  the agent tools (redacted there). The probe target asks for the CUDA check for
  a GPU cause or such a line.
- **Reason:** on `ks201` the recorded cause hid a GPU fault, and a listed GPU
  did not show that CUDA started.
- **Plan impact:** a driver too old for the job is left as not checked.
- **Validation:** unit tests, among them the Python script against a stub
  `libcuda.so.1`; `TestProbeStartsCUDAForAGPUFaultInALog` with fake Slurm; the
  check run on `ks001` (2 GPUs, met). The real 90-day report took 3.9 s and gives
  `ks201` its log line, `--require-cuda-init`, and
  `not checked: Command or executable not found`.
- **Remaining:** phase 3, and the real probe of `ks201`.

## 2026-12-25 — Phase 3: readable paths

- **Change:** `--require-readable` in `rotari probe`, `probe-hosts`, scheduled
  probes, and Probe now; an `unreadable_path` failure puts the job's paths into
  the probe target, and probes that read them all clear the flag.
- **Reason:** a node that does not mount a file system fails every job, and the
  suggested probe did not look at that.
- **Plan impact:** a cause whose checks do not fit in the target (ten) stays
  not checked.
- **Validation:** unit tests with a file, a directory without search permission,
  a missing path, and one that hangs; `TestProbeClearsAFlagOnlyForWhatItChecked`
  with fake Slurm.
- **Remaining:** the real probe of `ks201`, with the user's approval.

## 2026-12-25 — Real probe of `ks201`

- **Change:** none in the code. With the user's approval, one Slurm job ran the
  suggested checks on `ks201`: one GPU, `--require-cuda-init`, and
  `--require-writable` on the jobs' directory.
- **Result:** all met. CUDA started with one device, GPU 00000000:04:00.0
  (driver 550.54.14). The job started without a wait, and its run finished
  within the 90 seconds waited for.
- **Validation:** `host-report` over 90 days then lists `CUDA starts` among the
  met checks, and still shows the possible node issue, the GPU-fault log line,
  and `not checked: Command or executable not found`.
- **Limit:** one of the host's 8 GPUs was checked, and which GPU the failed job
  had was not looked up, so this does not show that the fault is gone.
- **Remaining:** none.
