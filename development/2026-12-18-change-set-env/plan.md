# Plan: Edit individual job environment variables

Created: 2026-12-18
Status: done. Implemented and validated 2026-12-18.

## Problem and decision

In the train-watch retry, adding one variable with `change --env` dropped
`EXP_ID` and `SEED`. Replacement is useful and documented, and
[CLI-35](../../contracts/README.md) already warns about dropped keys.
Keep replacement compatible. Make the common, non-destructive operation
explicit instead of asking callers to read and reconstruct a whole job.

```sh
rotari change -p sweep -j JOB --set-env MODE=eval --set-env SEED=42 --dry-run
```

For `EXP_ID=E1 SEED=7` this leaves `EXP_ID=E1`, replaces `SEED` and adds
`MODE`. A group edit must start from **each job's own** environment.
This edits stored assignments only, not the caller's environment, a running
process, or `run --env=ALL|NONE`.

## Implementation

1. Add repeatable, command-line-only `--set-env KEY=VALUE` to
   [change](../../cmd/rotari/change.go) and its [spec](../../cmd/rotari/cli_spec.go).
   Accept it as a mutation by itself. Reject combining it with `--env` or
   `--clear-env` at the shared [queue edit](../../internal/queueops/change.go)
   boundary, before making any change.
2. Validate with [model.ValidateEnvironment](../../internal/model/environment.go).
   Split at the first `=`; `K=` is an empty value, not deletion. For a
   repeated key use the last value, as in the [fingerprint](../../internal/model/fingerprint.go).
   Keep untouched entries in order, replace all occurrences of a touched
   key with one assignment and append new keys in input order. Do not
   share backing arrays across jobs. Use existing matrix consistency,
   declaration validation, diff and revision checks. Do not invent
   per-task environment edits for an array.
3. Keep the existing [replacement warning](../../internal/queueops/env_drift.go)
   on preview and apply, naming missing keys and pointing to `--set-env`.
   Do not include values in the warning. Expose the same operation through
   the Python command schema (`set_env`) and Web change API
   (`set_environment`); keep the existing whole-list editor a replacement.
   The [MCP plan](../2026-12-18-mcp-change/plan.md) depends on this operation,
   not the reverse.

## Acceptance

- Preview two jobs with different `EXP_ID` values, apply at its revision,
  then execute both and check the actual environments. Include a stored
  duplicate key, `K=`, `K=a=b`, an array and a matrix with distinct axes.
  Unselected jobs and saved runs are unchanged. Verify an unchanged effective
  value does not change the fingerprint.
- Extend [change warning tests](../../conformance/03-interfaces/add_warning_test.go):
  replacement still drops and warns, merge does neither, invalid combinations
  and stale revisions leave the queue untouched. Cover Web and Python calls.
  Review the [flag pair inventory](../../conformance/03-interfaces/flag_pairs_test.go).
- Update [recovery examples](../../docs/RECOVERING.md), generated CLI/Python
  references, CLI-35/CLI-37 and Web contract coverage, and a release note.

## Implementation decisions

- `--set-env` merges each selected job's own environment, keeping untouched
  assignments in order and collapsing duplicates only for keys being set.
  Matrix edits update the shared base environment and preserve distinct axes;
  setting a matrix dimension key is refused in favor of editing matrix values.
- Web accepts `set_environment`, Python maps `set_env` to repeatable CLI
  arguments, and the replacement warning explains both safe merge and
  whole-environment replacement.
- Targeted CLI, Web API, Python object API, MCP-dependent, and flag-inventory
  checks pass. Full conformance, pre-commit, and `scripts/check.sh` pass.
