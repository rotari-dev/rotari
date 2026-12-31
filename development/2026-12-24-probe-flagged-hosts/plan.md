# Plan: Probe a host with a possible node issue

Created: 2026-12-24 (before implementation)
Status: done. Implemented 2026-12-24 with decisions A–D as proposed (see As built).
One real Slurm probe was run from each interface (see the work log).

## Purpose

A possible node issue is what past jobs saw. Whether to avoid the host now
depends on its present state, which rotari learns only from a probe. Today
the reader must build a `rotari probe-hosts` command from the report. The user
asked on 2026-12-24 for a way to send a probe to such a node from both the CLI
and the Web UI.

On that day `kg2103` was idle in Slurm, and a probe found that its Lustre
write timed out: neither the scheduler's state nor the past failures alone
said so.

## Scope

1. **CLI:** beside each possible node issue in `lineage` and `host-report`, a
   `probe:` command that works as printed, like the `retry:` and `resubmit:`
   lines there; also in their JSON, for agents.
2. **Web:** a `Probe` button for such a host on the Host report page and the
   run page's node lines. It shows the plan (`probe-hosts --dry-run`: hosts,
   skipped hosts, checks, executor options) and submits after confirmation,
   then links to the run.
3. The host's line then shows the newer probe's result and what it checked.

## Non-goals

- Probing automatically when a host is flagged.
- Removing or adding `--exclude` options by the result.
- A new way to submit: both use `probehosts.Prepare` and `Start`, with their
  lock, shared limit, pending limit, and the `probe-hosts` project.

## Depends on

All three were done on 2026-12-24: the partition of a named host (CLI-63), one
row per Slurm node (CLI-65), and phase 1 of the probe verdicts (CLI-62). A
host with no recorded Slurm name is still in ISSUES.md.

- **`probe-hosts --hosts` and partitions** ([ISSUES.md](../ISSUES.md)): on
  Slurm a named host outside the default partition is refused by `sbatch`.
  The printed command must not fail so; fix this first.
- **The host's Slurm name** (same file): a row under a full hostname cannot be
  given to `--hosts`. Without a recorded Slurm name, no command is offered.
- **Probe verdicts**
  ([plan](../2026-12-24-host-report-probe-verdicts/plan.md)): without phase 1
  there, a failed probe's line still looks healthy.

[Host flags](../2026-12-24-host-issue-flags/plan.md) decide which hosts get the
command, so its rules apply here unchanged.

## What the probe checks

A probe that passes says only that its checks passed. Proposed checks, from
the jobs that flagged the host: `--require-gpus 1` when they had GPUs, and
`--require-writable` for their working directory. The plan and the result name
the checks, and a pass reads `passed: ...`, never `healthy`. One GPU does not
stand for the node's others.

## Decisions

The user accepted all four as proposed on 2026-12-24.

- **A. CLI form:** a printed command (proposed: visible, editable, no new
  option), or `probe-hosts --flagged`, which probes every flagged host.
- **B. Which hosts?** Proposed: the command and button for flagged hosts; on
  the Web Host report page the button for every host, since the reader may
  suspect one that no rule flagged.
- **C. Web permission:** job control and its token, as for other actions that
  start work (proposed). `--allow-probe-hosts` stays for schedules only, as
  one confirmed probe is not periodic work.
- **D. Which state directory records it?** Proposed: the one of the newest
  flagging run, named in the confirmation, since a report can span several.

## As built

- `runlineage.ProbeTarget` holds the host and checks. `NodeFailures` gives one
  to each suggested host, and `hostreport` one to every host.
  Its `Command` is what the CLI prints, and the Web submits the same probe
  through `probehosts` (`probeRoundRequest`).
- Slurm only, and only when an attempt recorded the node's Slurm name. A flag
  on another executor's host still says to check the host.
- An unflagged host's probe is recorded where its last failed run is, else its
  last run. Runs of the `probe-hosts` project are passed over when another ran
  there: their jobs work in the state directory, so their checks would say
  nothing of what real jobs need.
- A probe also checks what earlier probe reports of the host found not met and
  no later one met (`hostprobe.StillUnmet`), asked for by the user after the
  probe suggested for `kg2103` left out the Lustre directory that had failed.
- A probe that passes clears a flag only when it met what the flagged jobs'
  own probes had missed (user, 2026-12-24). No diagnosis is mapped to a check:
  "CUDA/GPU unavailable" also covers a driver too old, which a visible GPU
  does not rule out.
- `host-report` prints `probe:` only while the flag stands (no later success),
  as it does `exclude on Slurm:`; its JSON has the target for every node.
- The jobs' account, QOS, and partition are not copied to the probe. A cluster
  that needs an account takes it with `--executor-option` on the command; the
  Web button cannot add one.
- A repeated click is stopped in the page only. Two pages that both confirm
  make two rounds, under the project's submit lock and shared limit.
- The agent MCP tools leave the target out: it names directories, and they
  have no tool that submits a probe.

## Phases

1. The two ISSUES items this depends on.
2. The CLI command in text and JSON, and the agent guide.
3. The Web button, its API, and the confirmation.

## Tests and validation for completion

- Conformance with fake Slurm commands: the printed command runs as printed
  and probes the flagged host, in a partition that is not the default.
- No command for a host without a Slurm name, or for an executor that
  `probe-hosts` cannot pin to a host.
- Web API: refused without the token, refused for a drained host with its
  reason, and one round for a repeated click.
- A browser or page test of the confirmation and the link to the run.
- One real probe from each interface, with the user's approval.
