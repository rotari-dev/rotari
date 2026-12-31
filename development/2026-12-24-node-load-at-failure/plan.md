# Plan: A node's load and free memory beside a failure

Created: 2026-12-24 (before implementation)
Status: done. Implemented 2026-12-24 with decisions A–C as proposed, which the user
confirmed, and checked with a real Slurm job (see the work log).

## Purpose

When a job fails, how busy its node was is useful evidence: a load far above
the CPU count or little free memory suggests other users' work or stuck I/O.
Rotari records none of it. `RunContext` keeps the load average of the
coordinator's host (`started_load`, `finished_load`, and samples), not of the
node a scheduler job ran on, and `rotari probe` reports total memory and
usable CPUs but no load or available memory.

## Direction agreed with the user (2026-12-24)

- The values are material for a person or agent to judge by, shown together
  with an error. They never decide a cause, a possible node issue flag, or an
  `--exclude` suggestion.
- The job wrapper measures them, so they are from the attempt's own node and
  time, need no probe, and need no rotari binary on the node.
- `rotari probe` measures the same values.

## Scope

1. **Wrapper:** at the attempt's start and end, the node's load averages, its
   online CPU count, and its available and total memory, in `status.json`.
2. **`rotari probe`:** the same values in its text and saved report.
3. **Display:** beside a failed attempt in `show`, with the time of each
   value, and in the matching JSON, Web, MCP, and Python results.

```text
Node at start:   gpu12, load 175.0 (32 CPUs), memory 190 of 251 GiB available
Node at failure: gpu12, load 182.4 (32 CPUs), memory 3.1 of 251 GiB available
```

## Non-goals

- GPU memory and utilization. At the end the job's own processes are gone,
  and `nvidia-smi` can hang; a later plan can add them at the start.
- Sampling while the job runs, or load as a probe requirement.
- A load column in `host-report`: old values would read as the present.

## Constraints

- Every read is optional: a missing or malformed value is left out and never
  changes the job's exit code, status, or start.
- The wrapper is POSIX shell run by every executor; it reads `/proc/loadavg`
  and `/proc/meminfo` and starts few extra processes. macOS has neither file.
- The end is measured before the final status is written, for each way an
  attempt ends in the wrapper: success, failure, timeout, cancellation, and a
  failed check before the command.
- Older `status.json` files without the values stay readable.

## Limits to document

- A node that crashes, or a wrapper killed with its job, leaves only the
  values from the start.
- The end is after the command exits: after an out-of-memory kill, memory can
  look free again.
- Load averages include the job's own work and, on Linux, processes waiting on
  I/O; inside a container the files can show the host or the container.

## Decisions to take

- **A. Which attempts keep the values?** Proposed: all, since the start is
  measured before the outcome is known; only failed ones show them in text.
- **B. Where in text?** Proposed: `show` of one failed job or attempt. In
  `lineage`, only for a host with a possible node issue, one line with the
  highest load among its failed jobs, so that long failure lists stay short.
- **C. Local jobs on macOS:** leave the values out (proposed), or read them
  with `sysctl` and `vm_stat`.

## Phases

1. The wrapper and the attempt's record, with `show` and its JSON.
2. `lineage`, Web, MCP, and the Python client.
3. `rotari probe` and its saved report.

## Tests and validation for completion

- Wrapper tests with fixture files: present, missing, malformed, and each way
  to end; the command's exit code unchanged in all of them.
- Conformance through the binary for a local and a fake Slurm job, with a new
  contract ID, and a check that no failure cause or flag changes.
- The wrapper's added time, measured over repeated local jobs.
- One real Slurm job that fails on purpose, with the user's approval.
