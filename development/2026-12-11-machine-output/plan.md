# Plan: Machine-readable job and run outcomes

Created: 2026-12-11, **after implementation**. This records the scope and
decisions of the first increment; it was not a plan approved before coding.
Status: done. Implemented locally at `b082f0cfc181`, not released. See the
[work log](work-log.md) for what was actually tested.

## Goal

A submission script should be able to save the IDs rotari allocated and
decide whether to retry without parsing a progress line. In particular,
losing contact with Slurm is not proof that a job failed. Retrying an
already accepted job could launch the same experiment twice.

## First increment and acceptance criteria

| Step | Decision | How to tell it works |
| --- | --- | --- |
| 1. Return receipts | Add version 1 JSON to `add`, `run`, and `retry`; extend `wait`, `show`, and `lineage` without replacing their existing JSON shapes. | A script can decode stdout directly, without stripping progress or ANSI codes. `add` returns allocated IDs and the original argv, including arguments with spaces. `run --async` returns the accepted **rotari run ID**, without waiting for Slurm. |
| 2. Record the evidence | Resolve `queued`, `running`, `succeeded`, `failed`, `cancelled`, or `unknown` from saved facts. Preserve the native Slurm ID as a nullable string, including array task suffixes. | With no wrapper exit, a successful empty `squeue` answer and unavailable `sacct` are distinguishable. If no source establishes the outcome after the accounting wait, the attempt is `unknown`, its exit code is `null`, and tracking loss does not trigger an automatic retry. A failed queue query alone does not start or end that wait. |
| 3. Separate client and job exit codes | For JSON run/wait, use `0` for acceptance or success, `1` for confirmed failure or cancellation, `2` for usage, `3` for retryable submission failure, and `4` for an indeterminate outcome. | A job that ran and exited `3` yields client exit `1` and attempt exit `3`. Missing `sbatch` yields client exit `3` with no job exit. Ambiguous acceptance or a lost outcome must not suggest a safe resubmission. |
| 4. Read back the run | Add a read-only `status --json` inventory for every project in the resolved basedir, including older runs. Use the same attempt facts in inspection commands. | After async acceptance, a caller can look up the run, notes, source revisions, times, and any subsequently recorded Slurm ID without a live scheduler query or stale-lock cleanup. Reading a failed run is a successful inspection. |

Keep the human-readable CLI unchanged unless JSON is requested. Preserve
the top-level array for a lineage listing (version per row) and the existing
selector-ordered JSON Lines for multi-run `wait`. Do not reinterpret legacy
`status` or summary `exit_code` fields: scripts should use `state`,
`attempts[].exit_code`, and the completed receipt's `cli_exit_code`.
See [CLI-34](../../contracts/03-server-and-command-interfaces.md) and the
[scripting example](../../docs/INSPECT.md#using-rotari-from-a-script).

## Verification and remaining scope

Use the [binary conformance cases](../../conformance/03-interfaces/machine_output_test.go)
for the receipt-to-inspection round trip, missing `sbatch`, and unknown
evidence. Use fake scheduler commands to distinguish an outage from an empty
queue. Check Python receipt decoding, generated references, and the normal
and race suites before release; do not submit real cluster jobs for these tests.

### Agent instruction follow-up

The first implementation added structured receipts but left `rotari guide`
recommending text output for all work and extracting IDs/revisions from prose.
The guide now uses versioned JSON for ID/revision handoffs and machine
outcomes, concise text for diagnosis, and `status --json` for session
recovery. It distinguishes CLI and job exit codes, forbids automatic
resubmission for unknown outcomes, and tells the agent to query Slurm or ask
the user/operator when the evidence cannot establish the outcome. A focused
guide test covers these instructions. A headless decision trial exercised
unknown outcomes and the distinction between CLI and job exit codes; its
question about how to verify scheduler status prompted the explicit
user/operator fallback. The generated `rotari guide` output was verified.

Completion-order streaming and waiting across multiple basedirs are deferred.
The first increment exposes submission diagnostics, not the full
`submit|start|run|collect` classification, last 20 stderr lines, and log paths.
It does not retrofit explicit nulls or absolute paths into every legacy field.
Updating the experiment's `submit.sh` and operating procedure belongs to its
owner after choosing a build with this interface.
