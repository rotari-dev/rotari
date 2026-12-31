# Plan: Failures by Node in Lineage

Created: 2026-12-17
Status: done. Implemented (CLI-48); see [work-log.md](work-log.md).

## Purpose and scope

A Slurm node that could not see a shared file system failed every job placed
on it at once, and finding the cause took time. `rotari lineage` groups
failures by cause and lists hosts per group (`hosts: gpu12 ×16`), and it
suggests excluding a node only when Slurm jobs failed within 5 s **without
logs** (`StartupNodeHint`, `JobResult.StartupFailureNode`). Jobs that wrote a
log before failing, as that node's did, get no hint.

This plan adds a "Failures by node" section to `lineage` that points at a
node where jobs fail quickly while other nodes run them.

### Non-goals

- Excluding nodes automatically.
- Changing the existing startup node hint, which stays.
- Cross-run node statistics.

## Decisions

1. **Scope.** The run's own executed jobs (not carried results), latest
   attempt, on a single host. Hosts come from the attempt's recorded hosts,
   with Slurm's single node as fallback.
2. **Quick failure.** A failed attempt whose finish is within 60 s of its
   start, from the attempt's start and finish times (or Slurm's elapsed
   time).
3. **Hint.** For host H when at least two jobs failed within 60 s on H, no
   job succeeded or ran longer on H, and a job on another host did. The
   suggestion names the count and the threshold. For Slurm jobs it suggests
   `--exclude=H`; for jobs with their own executor options it says to add
   the option to them, since a run's `--executor-option` does not reach
   those jobs; for other executors it says to check the host. A run whose
   counted jobs all ran on one host gets no section.
4. **Output.** Text after "Failures by cause", listing per node the
   failures, quick failures, successes, and running jobs (at most ten
   hosts), and the suggestion; while the run is active a `resubmit:`
   command (`--run-id`, `--filter-host H`, the option), and once it has
   finished as the project's last run a `retry: ... --dry-run` preview,
   omitted for jobs with their own options. The same data as `nodes` in
   `lineage --json` (which the Python client passes through), MCP
   `rotari_run_summary`, and the Web API's `lineage_summary`; the Web run
   page shows each suggestion under Failure causes. `show` and run
   completion are unchanged.

## Implementation approach

- `internal/runlineage`: per-host aggregation and the hint (`NodeFailures`),
  from each job's measured execution (`jobstatus.Execution`).
- `cmd/rotari`: text rendering next to `writeFailureGroups`.
- Docs: `docs/INSPECT.md` (lineage), `docs/RECOVERING.md`, `docs/MCP.md`,
  contracts and status table, release note fragment.

## Tests and validation for completion

- Unit tests: thresholds, no hint when the host also has successes or every
  host fails quickly, carried jobs ignored, Slurm fallback host.
- Conformance: a run whose jobs fail quickly on one fake host and succeed on
  another prints the section and hint in text and JSON.
