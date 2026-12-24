# Plan: Probe a host for why its jobs failed

Created: 2026-12-25 (before implementation)
Status: Decisions A–D accepted by the user on 2026-12-25 as proposed. All phases
done 2026-12-25. A real probe of `ks201` waits for the user's approval.

## Purpose

The probe suggested for a possible node issue
([probe-flagged-hosts](../2026-12-24-probe-flagged-hosts/plan.md)) checks that
one allocated GPU is usable and that the jobs' directories can be written, and
again what an earlier probe found not met. Only the last follows from why the
jobs failed. A probe can therefore pass while the fault is still there, and
the reader is not told that it did not look. The user asked on 2026-12-25
whether the probe confirms the cause; it does not.

## Evidence

`ks201` (8 GPUs), the one host judged a real node fault in
[host-issue-flags](../2026-12-24-host-issue-flags/plan.md):

- On 2026-12-19 five jobs of one run failed there within 17 seconds. The
  recorded cause is `Command or executable not found`
  (`uv: command not found`).
- The log of the one job read says, just before,
  `Unable to determine the device handle for gpu 0000:0C:00.0: Unknown Error`
  and `cuda False`. A faulty GPU is the likely cause, not confirmed.
- On 2026-12-24 a probe with one GPU passed. Whether that was another GPU, or
  the fault was gone, is not known: the report does not give a bus address.

So the first matching diagnosis can hide the node's fault, and one GPU does
not stand for the others.

What each cause has today:

| Cause | Checked by the suggested probe |
| --- | --- |
| A probe requirement not met | yes, again until met |
| The job's directory not writable | yes |
| `unreadable_path` (`--require-readable`, working directory) | no: `rotari probe` has no readable check |
| `CUDA/GPU unavailable`, `NVIDIA GPU driver/device error` | one GPU only |
| Command not found, exceptions, signals, bare exit codes | no |

## Measured (phase 1, 2026-12-25)

A 90-day report (100 hosts), the last 64 KiB of the logs of the 531 failures
it lists (at most 20 per host), and 700 successful attempts from 20 state
directories:

- **`ks201` was worse than its flag says.** From 2026-12-19 22:11Z, all 12
  jobs whose log says so ran without CUDA: 6 failed within 20 seconds
  (`uv: command not found`), and 6 ran the full 20 hours on the CPU
  until Slurm's time limit, about 120 GPU-hours. Their cause is recorded as
  `Slurm time limit exceeded`.
- **One bad GPU probably stops CUDA for jobs on the others.** In each group of
  6, one log has `Unable to determine the device handle for gpu
  0000:0C:00.0`, and the other 5 `CUDA initialization: CUDA driver
  initialization failed`. So `nvidia-smi` can show a job its one good GPU
  while CUDA does not work, and the probe that passed on 2026-12-24 did not
  test CUDA. This rests on one event.
- **The lines are specific.** Two other hosts had one job each: `ks602` with
  `CUDA unknown error` and `cuda False`, `ks000` with `cuda False` alone. None
  of the 577 successes with a GPU had any. One success without a recorded GPU
  had `cuda False`, so that line, which is the user's script's own, means
  nothing without an allocated GPU and is left out of the list.
- **`ks600` and `kg2103` have no logs** for 36 of their 37 failures: no line
  and no cause can choose a check. They are shown as not checked.
- **Causes on flagged hosts:** `Command or executable not found`,
  `Python exception`, and `Python missing name or attribute`. No unreadable
  path and no GPU diagnosis was among them.
- **Cost:** 531 log ends took 22 s with 8 readers on Lustre and NFS, against
  4 s for the whole report. Only the flagged failures, 10 logs here, would add
  well under a second or two.
- **A CUDA check is cheap:** `cuInit` from the driver's `libcuda.so.1` took
  0.05–0.07 s on one healthy host and returned an error with no GPU visible.

## Scope

1. **Checks that follow from the cause:**
   - an unreadable path: whether that path can be read there;
   - a GPU fault: whether CUDA starts there, not only whether a GPU is
     listed;
   - a GPU fault that the log shows but the recorded cause does not, as on
     `ks201`.
2. **Say what is not checked:** beside `probe:` and Probe now, the causes of
   the flagged failures that the probe does not look at, and the same in JSON.

## Non-goals

- Mapping every diagnosis to a check. A cause without a check is named as not
  checked, never guessed at.
- Excluding or clearing a host automatically.
- Running a job's own command on the node. A printed retry pinned to the node
  is the most direct test, but can be long and costly; it is a candidate only
  if 1 and 2 prove too little.

## Approach

**One table from cause to checks** in `runlineage`, used by
`NewProbeTarget` (so `lineage`, `host-report`, their JSON, and Probe now
agree) and by the "not checked" text. An entry says what to require and
whether a pass settles the cause.

**Readable paths.** Add `--require-readable PATH` to `rotari probe` and
`probe-hosts`, with the wrapper's own rule (readable, and searchable for a
directory) under a timeout as the write check has, since a hung mount is a
likely fault. The paths come from the recorded job (`RequireReadable` and its
working directory), not from parsing the error.

**CUDA starts.** Add `--require-cuda-init` (name open) to `rotari probe` and
`probe-hosts`: a child process loads the driver's `libcuda.so.1`, calls
`cuInit`, and reads the device count, under a timeout, since a bad driver can
hang. It needs one GPU, so it does not wait for a whole node. How the child
calls it is settled in phase 4: rotari is also built with `CGO_ENABLED=0`, and
Python may be missing on a node; a probe that cannot try it says so and does
not pass. The report should also keep each GPU's bus address.

**GPU faults in the log.** A separate, short list of lines that show a fault
of the device or driver, matched in addition to the diagnosis. It adds a
check and is shown as evidence; it does not change the recorded cause, retry
selection, or the flag rule. The exact lines are settled in phase 1 from real
logs, since a job on a host without GPUs can print similar ones.

**Flags.** Today a passing probe clears a flag only for requirements that the
jobs' own probes missed. A cause may join that rule only where its check
proves it gone: a readable path does; GPUs seen by `nvidia-smi` do not prove
that CUDA works or that the driver is new enough (decision C).

## Decisions

All four were accepted as proposed on 2026-12-25.

- **A. What checks a GPU fault?** Proposed after the measurement: that CUDA
  starts, with one GPU. The first proposal, every GPU of the node through
  `nvidia-smi`, waits for a free node and may still miss CUDA failing on
  good GPUs.
- **B. Read logs for GPU faults?** Proposed: yes, only the end of the logs of
  failures that a run flagged. The 20-hour failures are not among them, but
  the same run's quick ones choose the check.
- **C. May that check clear a flag for a GPU fault?** Proposed: not at first.
  It tests what failed on `ks201`, but only for the GPU it was given, and the
  evidence is one event. Decide again after real use.
- **D. Wording.** Proposed: `not checked: Command or executable not found`,
  on its own line under `probe:`.

## Phases

1. **Measure:** done, above.
2. **Say what is not checked** (scope 2). It needs no new probe check and
   corrects the misleading part at once. Done 2026-12-25: `not_checked` of a
   `probe_target`, a `not checked:` line in text and in the Web UI. Only a job
   its own probe stopped, whose missed checks can all be asked again, counts
   as checked so far.
3. **Readable paths**, in `rotari probe`, `probe-hosts`, and the target.
   Done 2026-12-25. As built: a job's `unreadable_path` failure is treated as
   a report that its working directory and all its `--require-readable` paths
   were not met, since the error names only the first. So the existing rules
   ask for them until a probe reads them, and a flag for them clears only when
   all were read.
4. **GPUs:** the CUDA check, the bus address, and the log lines. On the
   evidence this comes before phase 3: no flagged host had an unreadable path.
   Done 2026-12-25. As built: `--require-cuda-init` starts CUDA through
   `python3` and `ctypes`, and is unknown without `python3`. Logs are read only
   for a host already flagged, at most ten of its quick failures with a GPU and
   the last 64 KiB of each; the line found is `gpu_fault`. A driver too old for
   the job is not taken for a fault, since CUDA starts with it, so that cause
   stays not checked. As decided in C, a pass clears no flag for a GPU fault.

## Tests and validation for completion

- Unit tests of the table: each cause, several on one host, and one unknown.
- `rotari probe --require-readable`: a file, a directory without search
  permission, a missing path, and one that hangs.
- Conformance under CLI-48, CLI-62, CLI-63, and WEB-97 with fake Slurm
  commands: the printed command runs as printed and asks for the CUDA check.
- A flag for a GPU fault or an unknown cause stands after a passing probe.
- The CUDA check: works, returns an error, hangs, and has no library.
- `ks201` in the real report: the suggested probe checks that CUDA starts, and
  `Command or executable not found` is named as not checked.
- One real CUDA probe of `ks201`, with the user's approval.
- `docs/INSPECT.md`, `docs/RUNNING.md`, `docs/WEB.md`, the `failures.md`
  agent guide, contracts, and release note fragments.
