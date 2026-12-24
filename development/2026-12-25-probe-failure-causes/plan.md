# Plan: Probe a host for why its jobs failed

Created: 2026-12-25 (before implementation)
Status: Not started; decisions A–D are open.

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

## Scope

1. **Checks that follow from the cause:**
   - an unreadable path: whether that path can be read there;
   - a GPU fault: every GPU of the node, not one;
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

**All GPUs.** The number comes from the node's Slurm GRES when the probe is
planned, not from old jobs. The job asks for all of them, so on a busy node it
waits until it is removed at the pending limit; the plan shown says so. A
probe of fewer GPUs does not settle the cause. The report should also keep
each GPU's bus address, so that a fault can be matched to a device.

**GPU faults in the log.** A separate, short list of lines that show a fault
of the device or driver, matched in addition to the diagnosis. It adds a
check and is shown as evidence; it does not change the recorded cause, retry
selection, or the flag rule. The exact lines are settled in phase 1 from real
logs, since a job on a host without GPUs can print similar ones.

**Flags.** Today a passing probe clears a flag only for requirements that the
jobs' own probes missed. A cause may join that rule only where its check
proves it gone: a readable path does; GPUs seen by `nvidia-smi` do not prove
that CUDA works or that the driver is new enough (decision C).

## Decisions to take

- **A. All GPUs, or one?** Proposed: all for a GPU fault, one otherwise. It
  can wait long on a busy node; the alternative is one GPU, with the others
  named as not checked.
- **B. Read logs for GPU faults?** Proposed: yes, for flagged hosts' failed
  jobs only, reading the end of each log and at most a few jobs per host.
  `host-report` reads no logs today, so its time is measured first.
- **C. May a pass of all GPUs clear a flag for a GPU fault?** Proposed: no;
  only a job that succeeds there does. The check shows the devices answer, not
  that a CUDA program runs.
- **D. Wording.** Proposed: `not checked: Command or executable not found`,
  on its own line under `probe:`.

## Phases

1. **Measure:** from the user's real runs, list the causes of quick failures
   on flagged hosts and on `ks600` and `kg2103`, which logs hold a GPU fault
   line, and what reading them costs. Settle A–D on it.
2. **Say what is not checked** (scope 2). It needs no new probe check and
   corrects the misleading part at once.
3. **Readable paths**, in `rotari probe`, `probe-hosts`, and the target.
4. **GPUs:** all of them, the bus address, and the log lines.

## Tests and validation for completion

- Unit tests of the table: each cause, several on one host, and one unknown.
- `rotari probe --require-readable`: a file, a directory without search
  permission, a missing path, and one that hangs.
- Conformance under CLI-48, CLI-62, CLI-63, and WEB-97 with fake Slurm
  commands: the printed command runs as printed and asks for the node's GPUs.
- A flag for a GPU fault or an unknown cause stands after a passing probe.
- `ks201` in the real report: the suggested probe looks at every GPU, and
  `Command or executable not found` is named as not checked.
- One real probe of all GPUs of `ks201`, with the user's approval.
- `docs/INSPECT.md`, `docs/RUNNING.md`, `docs/WEB.md`, the `failures.md`
  agent guide, contracts, and release note fragments.
