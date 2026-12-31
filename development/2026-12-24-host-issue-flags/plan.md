# Plan: Host flags that follow the evidence

Created: 2026-12-24 (before implementation)
Status: active. Phase 1 implemented 2026-12-24 (see As built); decisions B–D are open
and phases 2–3 not started.
Remaining: decisions B–D and phases 2–3.

## Purpose

`rotari host-report` ([host-history plan](../2026-12-23-host-history/plan.md))
flags a host as a possible node issue only where one run's Failures by node
(`runlineage.NodeFailures`) suggested it. An agent that follows the flag and
its `--exclude` option avoids healthy nodes and keeps using failing ones.
This plan makes the flag drop failures that the same run also had on a
working host, and add hosts that keep failing across runs.

## Evidence

A 90-day report of real use on 2026-12-24 (610 runs, 54 state directories),
with the log of one job per flagging run and host, and each run's `lineage`:

| Flags | Judged from the logs |
| --- | --- |
| 12 flags (9 hosts, 10 runs) | all flags |
| 1 (`ks201`) | node: `nvidia-smi` could not reach a GPU, CUDA unavailable, command missing there |
| 1 (`kg2301`) | undecided: Hugging Face unreachable and not cached; no job of the run failed so elsewhere |
| 10 | the jobs: a `KeyError`, a missing script, a missing required output, a health stop |

Of those 10, 9 are in runs where the same cause also failed on another host.
The tenth (`ks610`, a `NameError`) had both of its failures on one host.

Two hosts that look bad have no flag:

- **`ks600`:** its last 50 counted attempts all failed, from
  2026-12-19 04:04Z to 10:03Z. The newest 20 come from 10 runs in 7 projects.
  The failed jobs checked had no logs, so their cause is unknown. Slurm
  has it drained for `maintenance` since 2026-12-23.
- **`kg2103`:** 17 failed, 0 succeeded. 16 failed at one moment on
  2026-12-16 across 2 projects; the other is a probe on 2026-12-24 whose
  Lustre write timed out, as a second probe did an hour later.

`NodeFailures` cannot flag these: a run whose counted jobs all ran on one
host has nothing to compare, and each run is judged alone.

## Scope

1. **Per run:** `NodeFailures` no longer suggests excluding a host for
   failures whose cause also failed on a working host in the run.
2. **Across runs:** `hostreport.Build` also flags a host whose newest
   attempts failed quickly in several runs with no success since.
3. Each flag says which rule made it and on what counts.

## Non-goals

- Judging a host's current state, or excluding a host automatically.
- Showing a probe's verdict; see
  [host-report-probe-verdicts](../2026-12-24-host-report-probe-verdicts/plan.md).
- The size of the JSON report and the host-name rows ([ISSUES.md](../ISSUES.md)).

## Proposed rules

**Per run.** A quick failure does not count towards a suggestion when a job
failed with the same kind and cause (`model.FailureCause` / the diagnosis, as
`runlineage.Failure` names them) and the same exit code on a *working* host of
the run: one where a job succeeded or ran past `QuickFailure`, as
`NodeFailures` already defines it. At least two must remain; the other
conditions stay.

The same cause on another host is not enough by itself: two nodes that lose
the same file system fail with the same cause, and would clear each other.
With a working host required, both stay flagged, while a job's own bug, which
also fails where other jobs work, does not flag a node. By the `lineage` of
the 10 runs, this still drops the same 9 flags: each has a working host with
the same cause.

The counts shown still include every failure. The rule stays in
`NodeFailures`, so `lineage`, the retry and resubmit hints, Web run pages,
and `host-report` change together.

**Across runs.** Take a host's counted attempts, newest first, back to its
last success or its last attempt that ran past `QuickFailure`. Leave out
failures the per-run rule attributes to the job. Flag the host when at least
5 quick failures remain, from at least 2 projects. This needs no comparison
with other hosts in a run. The rule belongs in `hostreport`, the only place
that sees more than one run.

**Replay of the across-run rule** on the same data. This is an estimate:
the JSON gives elapsed times only for each host's newest 20 failures, and
the job-attributed failures were not removed.

| Threshold | Stretches found |
| --- | --- |
| 3 quick failures, 2 runs | `ks600`, `kg2103`, `ks201`, and 7 others on `ks601`, `ks609`, `ks603` (2), `ks001`, `kg2301`, `kg2102` |
| 5 quick failures, 2 projects | `ks600`, `kg2103`, `ks201`, and `ks001` |

`ks001` is the host the report was run on; its failures there were not
examined. Only `ks600` and `kg2103` are still without a success since.

## Decisions

- **A. Same cause on a working host (accepted by the user, 2026-12-24):** drop
  the suggestion, rather than keep it with weaker wording. The user pointed
  out that the same cause elsewhere can mean several bad nodes, so the first
  proposal (any other host) was narrowed to working hosts. What can still be missed: a node
  that broke partway through a run counts as working, and a generic cause such
  as `error` with exit code 1 can match by chance.
- **B. Across-run threshold:** 5 quick failures from 2 projects (proposed).
  Two runs of one project would catch more, but also a bug being retried.
- **C. JSON shape:** the existing `flags` entries name one run. Proposed: a
  separate `streak` object (failures, runs, projects, first and last time),
  with `exclude_option` set by either rule, so readers of `flags` keep
  working.
- **D. `--exclude` for a streak:** suggest it only when the host's Slurm name
  is recorded (proposed), since `sbatch` here rejects the full hostname.

## Phases

1. The per-run rule, with its contract text and tests.
2. A measurement on real state directories with the full attempts, not the
   JSON: list what the across-run rule flags at several thresholds, and
   check the logs of each. Settle B on that result.
3. The across-run rule in `hostreport`, then text, `--json`, MCP
   `rotari_host_report`, the Python client, and the Web Host report page.

## As built: phase 1 (2026-12-24)

- The rule is in `runlineage.NodeFailures` (CLI-48), comparing kind, cause,
  and exit code (`nodeFailureCause`, `jobsOwnFailure`).
- **One exception added while implementing:** a Slurm job that failed at
  startup without logs (`JobResult.StartupFailureNode`, which `show` already
  reports as a possible node issue) always counts. The existing CLI-48
  conformance test showed the need: its bad node's three startup failures
  were cleared by an unrelated `error` with exit code 1 on a working node.
- **Real data:** the 90-day report of the Evidence section, repeated with the
  new binary, went from 12 flags to 3: `ks201`, `kg2301`, and `ks610`. The 9
  that went are the 9 expected.

## Tests and validation for completion

- Unit tests of `NodeFailures`: same cause on a working host, same cause on
  two hosts where nothing worked (both flagged), same cause with a
  different exit code, mixed causes on one host, and a node that alone fails.
- Unit tests of the streak: ended by a success, by a long run, one project
  only, single-host runs, and job-attributed failures left out.
- Conformance under CLI-62 and the Failures by node contract, whose text says
  a host is flagged only where a run suggested it; WEB-95 and MCP-24 checked.
- Update `docs/INSPECT.md`, `docs/WEB.md`, `docs/MCP.md`, and the
  `failures.md` agent guide, with a release note fragment per behavior change.
- The 90-day report again: `ks201` still flagged for its run, `ks600` and
  `kg2103` flagged, and the 9 flags above gone.
