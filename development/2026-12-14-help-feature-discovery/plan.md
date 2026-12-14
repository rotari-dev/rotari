# Plan: Discover Existing Safety and Completion Features

Created: 2026-12-14
Status: Implemented; help, schema, generated references, and invalid-config
help tests pass. Final validation and delivery are in progress.

## Problem

Users did not find environment-drift warnings, output-overlap warnings, or
run-completion hooks in `add`/`run` help even though the features exist.
Help should distinguish automatic checks, opt-in observation, and settings
that live in a separate notification file.

## Decisions

- Explain in `add --help` that a missing previously supplied `--env` key for
  the same script causes an automatic warning, not a required-variable check.
  Point to script-level validation for truly required variables.
- Explain in `run` and `retry` help that `--watch-dir` detects written-file
  overlap after execution, warns rather than prevents writes, and differs
  from expected-written checks.
- Point directly to `rotari config --notifications` and the `[command]`
  section for finish hooks. State that hooks run on the coordinator and do
  not change job/run outcomes.
- Keep help driven by the existing CLI metadata/rendering path; do not add
  redundant behavior flags or require a working config to read help.
- Keep root help concise and update related user documentation and generated
  CLI/schema/Python references where their source changes.

## Validation and completion

Add focused built-binary help assertions for these actionable instructions,
including `retry` and help with an invalid config. Re-run existing help and
schema checks. Record the commit and checks in `work-log.md` after committing.
This is discoverability work, not new environment inference or overwrite
prevention.

The user subsequently requested commit, push, and CI monitoring after all
four feedback improvements are complete.
