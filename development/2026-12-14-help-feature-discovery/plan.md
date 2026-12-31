# Plan: Discover Existing Safety and Completion Features

Created: 2026-12-14
Status: done. Implementation and local validation complete. See
[work-log.md](work-log.md) for the implementation and verification record.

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

Built-binary help assertions, including `retry`, and existing invalid-config
help and schema checks pass. The implementation and checks are recorded in
[work-log.md](work-log.md).
This is discoverability work, not new environment inference or overwrite
prevention.

The user requested commit, push, and CI monitoring as delivery steps for all
four improvements.
