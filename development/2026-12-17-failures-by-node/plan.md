# Plan: Failures by Node in Lineage

Created: 2026-12-17
Status: Design decided; implementation in progress.

## Purpose and scope

Slurm node kg2103 cannot see the Lustre file system. The 16 jobs placed there
failed at once, and finding the cause took time. `rotari lineage` groups
failures by cause and lists hosts per group (`hosts: kg2103 ×16`), and it
suggests excluding a node only when Slurm jobs failed within 5 s **without
logs** (`StartupNodeHint`, `JobResult.StartupFailureNode`). Jobs that wrote a
log before failing, as kg2103's did, get no hint.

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
3. **Hint.** For host H when at least two jobs failed quickly on H, no job
   succeeded on H, and at least one job on another host did not fail
   quickly: "N jobs failed within 60s on H while other nodes ran them;
   consider excluding it on retry with --executor-option=--exclude=H" (the
   option form for Slurm; other executors get the sentence without it).
4. **Output.** Text after "Failures by cause", listing per node the quick
   failures, failures, and successes, and the hint; the same data in
   `lineage --json` (which the Python client and MCP pass through).

## Implementation approach

- `internal/runlineage`: per-host aggregation and the hint, using attempt
  facts from `internal/jobstatus`.
- `cmd/rotari`: text rendering next to `writeFailureGroups`.
- Docs: `docs/INSPECT.md` (lineage), the guide's failures topic, contracts
  and status table, release note fragment.

## Tests and validation for completion

- Unit tests: thresholds, no hint when the host also has successes or every
  host fails quickly, carried jobs ignored, Slurm fallback host.
- Conformance: a run whose jobs fail quickly on one fake host and succeed on
  another prints the section and hint in text and JSON.
