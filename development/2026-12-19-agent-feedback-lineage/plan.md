# Following runs after retries and coordinator loss

Created 2026-12-19.
Status: done. Implemented; see [work-log.md](work-log.md).

## Purpose

The overnight agent loop sent a second batch of five requests after the
experiments E-430, E-470, E-660, E-663, and E-669. Before deciding on them,
its real run directories were read. They showed a rotari bug that the
requests only touched on, so this plan fixes that bug first and then takes up
the requests that still stand.

## Finding: attempts that finish after their coordinator stops fail falsely

E-669's run `20261218-201006-62189ba7` (project `cap-e669`) lost its
coordinator at 12:29 JST. The stale lock was removed by an MCP reader. The
coordinator recorded no stop reason, and its `server.log` has no stopping
line. The out-of-memory job had finished 11 minutes earlier, so it did not
cause the interruption. Three Slurm jobs kept running and finished
afterwards. Each exited 0 and wrote both required outputs, and its wrapper
recorded them in `declared-written.txt`.

`show` reports these jobs as `failed (exit 1, missing_written)`: "required
output could not be verified: declared outputs were not checked: output
check record is missing". `lineage` counts them as succeeded. A retry would
rerun them, about 7 GPU hours.

Cause:

- Only the live coordinator judges declared outputs
  (`projectrun.classifyOutputCheck`), recording `output_check.json`.
- Readers fail closed when that record is missing
  (`jobstatus.applyMissingOutputCheck`).
- The output-declarations plan said recovery must judge attempts that ended
  while the coordinator was down, with the same function. That was never
  implemented.
- `runview.LineageStatus` resolves results with an empty job spec, so it
  never applies the fail-closed rule. That is why `lineage` and `show`
  disagree.

Fix (RUN-46):

- When a finished attempt exited 0 with a known outcome and has no
  `output_check.json`, readers judge it as the coordinator would have. The
  inputs are the attempt's `command.json` (the spec that was dispatched, with
  its resolved working directory) and the wrapper's listing, judged by the
  same `written.ExpandDeclarations` and `written.Judge`.
- The wrapper writes its listing before its final status, so a reader that
  sees a finished attempt sees the whole listing.
- Readers stay read-only and do not write `output_check.json`.
- Only an attempt whose wrapper wrote `declared-written.txt` is judged this
  way, so a successful job without declarations costs one extra `stat`.
- Without a listing, or with an unreadable `command.json`, a required output
  still counts as unverified, as now. The error names what was missing.
- `LineageStatus` takes the job spec. Then `lineage`, `show`, the Web, and
  retry selection resolve the same result. Retry carrying already reads the
  origin attempt's `command.json` (`projectrun.LoadOriginAttemptResult`), so
  it carries these successes too.

## Decisions on the requests

1. **Warn when a successful job's peak memory is close to its request** —
   deferred.
   - rotari records peak memory only for Slurm failures: `sacct` runs only on
     exit 137 or an out-of-memory state (`finishSlurmMemory`).
   - A warning for successful jobs would need one of these:
     - a `sacct` query for every finished job, which adds scheduler load
       that rotari has so far kept to failures;
     - the wrapper reading the cgroup peak, which differs between cgroup v1
       (this cluster) and v2 and between executors;
     - a batched opt-in `usage` query.
   - Each is a design of its own. The agent can query `sacct` for the jobs it
     cares about meanwhile.
2. **Follow a run's jobs to their latest run** — implemented as
   `lineage --latest RUN_ID` (CLI-50), with `--json`.
   - It follows each job of the run through later runs of its project. A
     later job continues it when its origin is the job or one of its
     followers. A later job that no origin ties to the run's jobs continues
     it when it has the same name (unnamed jobs: the same ID), as
     `lineage` comparisons match jobs.
   - Origins come from retries, copies, and `run`'s matching of an
     unchanged definition against the latest *settled* run. An interrupted
     run is not settled, so a job added again after one can carry an origin
     outside the chain; a name match therefore applies to it too. Within one
     later run, origin matches are made first, so a new job reusing a
     renamed job's old name does not take it over.
   - For each job it reports the newest run that has it, the job's ID there,
     and its resolved status. It also reports the counts of those statuses
     and the newest run overall. An outer record can then keep the first
     run's ID and still see the current state.
   - The CLI flag reaches the Python client through the generated wrapper.
     The agent's `gpu_topup.py` calls the CLI, so no MCP tool is added.
3. **Rerun one failed job of an interrupted run** — partly.
   - Implemented (CLI-51): the text of `lineage RUN` for an interrupted run
     says so, with the coordinator stop evidence and the recovery command,
     as `show` does. The JSON already has them.
   - Deferred: rerunning a job while the interrupted run's other jobs still
     run.
     - That needs a new coordinator to adopt the live scheduler jobs. That
       is a large feature that touches the ownership rules (SAFE-3, SAFE-4).
     - With the fix above, nothing is lost by the existing path: once the
       remaining jobs finish, `unlock` and `retry` rerun only the failed and
       unstarted jobs and carry the rest.
     - Adding the failed job to a separate run, as the agent did, remains
       the way to start it sooner.
     - `docs/INSPECT.md` (Interrupted coordinators) says this, and
       `docs/RECOVERING.md` links to it.
4. **Suggest dropping a required output after a `missing_written` failure** —
   implemented in the shared failure-cause suggestions (CLI-4). The
   suggestion says to make the command write the output, or, when it is not
   needed, to change or clear the requirement with `change -r RUN_ID`
   before retrying, since a retry alone checks the same declaration. `show`, `lineage`, the
   Web, and MCP `run_summary` print it. The empty exit code is by design: the
   process exit was 0, and the failure came from the output check.
5. **Accept `--project` on every command** — declined.
   - `delete --project` is already a boolean flag that deletes a whole
     project, so an alias would be ambiguous exactly where a mistake costs
     most.
   - Instead, an unknown option names the command's closest options
     (CLI-52): `unknown option --project; did you mean --project-name
     (-p)?`. This covers the other near-misses too. `add` and `change`,
     which printed Go's `flag provided but not defined`, now report unknown
     options in the same words as the other commands.

## Non-goals

- Writing `output_check.json` from readers or from `unlock`.
- Peak-memory accounting for successful jobs.
- Adopting live scheduler jobs into a new coordinator.
- Explaining why E-669's coordinator stopped. The coordinator host's logs are
  not reachable from here, and rotari recorded no stop reason, which
  suggests SIGKILL or a lost host. DUR-13 covers SIGTERM only.

## Validation

- Unit tests:
  - `jobstatus`: a read-time verdict that passes, one with a missing output,
    and one with no listing;
  - `runview`: `LineageStatus` with the spec;
  - `runlineage`: following latest runs, covering branching retries, renamed
    job IDs, and an origin-less re-added job.
- Conformance:
  - RUN-46: kill a coordinator while a job with a required output runs, let
    the job finish, and check that `show`, `lineage`, `show --json`, the Web
    API, and `retry` agree that it succeeded;
  - CLI-50, CLI-51, and CLI-52;
  - the CLI-4 suggestion.
- Regenerated files: the CLI reference, the Python client, the schema golden
  file, and the flag-pair inventory.
- Release fragments, one per change users notice.
- Contract notes and the status table.
- Pre-commit, then `scripts/check.sh`.
