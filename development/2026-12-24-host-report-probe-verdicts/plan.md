# Plan: Probe verdicts in the host report

Created: 2026-12-24 (before implementation)
Status: active. Phase 1 implemented 2026-12-24 with decision C as proposed (see As
built); A and B are open and phase 2 not started.
Remaining: decisions A and B, and phase 2.

## Purpose

`rotari host-report` shows the node facts of a host's newest `rotari probe`
report but not whether the probe's requirements were met. On 2026-12-24 a
probe of `kg2103`, which Slurm listed as idle, failed because a write to
Lustre timed out. The host's probe line gave only healthy-looking facts:

```text
probe in 1 attempt, newest 2026-12-24 20:01: driver 545.23.08, CUDA 12.3, memory 251.5 GiB, /tmp 584.3 GiB free
```

The failure is only in `causes`, as `Probe requirement not met on the node`,
without saying which requirement. The saved report already holds the answer
(`hostprobe.Report.Requirements`: kind, wanted, found, met).

A passing probe has the opposite problem: it counts as a success on the
host, so it clears an earlier flag (`succeeded_after_flag`) whatever it
checked. A probe that asked for one GPU says nothing of a node's other GPUs.

## Scope

1. The newest probe's unmet requirements on the host's probe line, and its
   checks that passed, in the text, `--json`, MCP, the Python client, and the
   Web Host report page.
2. What a passing probe may clear (decision B).

## Non-goals

- Changing `rotari probe`, `probe-hosts`, or what a probe report saves.
- Showing facts of the job's allocation as the host's; the GPU requirement is
  shown as what that probe asked for and saw.
- The flag rules for other failures; see
  [host-issue-flags](../2026-12-24-host-issue-flags/plan.md).

## Approach

Add the verdicts to `hostreport.NodeFacts` from the same newest report.
Proposed text:

```text
probe in 1 attempt, newest 2026-12-24 20:01: FAILED writable /nfs/lustre/...: write timed out: no answer within 10s
  driver 545.23.08, CUDA 12.3, memory 251.5 GiB, /tmp 584.3 GiB free
```

Requirement paths go through the same hiding of state directory paths in MCP
as `local_disks` do (MCP-24).

## Decisions

B is settled; A is still to take.

- **A. Does an unmet requirement flag the host?** Proposed: yes for
  `writable`, which a healthy node meets; no for `free` and `gpus`, which can
  depend on what was asked. The guide already says a shortfall that is the
  same on every node is no reason to exclude one. A flagged host sorts first
  and gets the Slurm `--exclude` option.
- **B. What does a passing probe clear?** Proposed: only a flag made by an
  earlier probe, when it checked the same requirement. Flags from jobs stay
  until a job other than a probe succeeds there.
  **Settled 2026-12-24** by the user: a cause the probe did not check keeps
  the flag. As built in
  [probe-flagged-hosts](../2026-12-24-probe-flagged-hosts/plan.md), it also
  clears one from jobs that their own probe had stopped.
- **C. Which probe counts?** Proposed: the newest report that checked
  something, so a later `rotari probe` without requirements does not hide a
  failure.

## Phases

1. Show the verdicts in every interface; no change to flags.
2. Flagging and clearing, after A and B, and after phase 1 of
   host-issue-flags so that both change the flag's contract in one order.

## As built: phase 1 (2026-12-24)

- `hostreport.Probe.Checked` holds the requirements of the newest report that
  had any (decision C), apart from `Latest`, whose facts can be newer. The
  text prints a `probe checks` line rather than changing the facts line.
- MCP hides state directory paths in each requirement's path and finding.
- No flag changes, so a passing probe still clears one as any success does.

## Tests and validation for completion

- Unit tests: met, unmet, several requirements, none, and a later probe
  without requirements.
- Conformance with saved probe reports under CLI-62, MCP-24, and WEB-95.
- `docs/INSPECT.md`, `docs/WEB.md`, `docs/MCP.md`, the `failures.md` agent
  guide, and a release note fragment.
- One real probe of a node with a known failing check, with the user's
  approval, showing the requirement in the report.
