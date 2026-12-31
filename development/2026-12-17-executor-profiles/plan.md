# Plan: Named Executor Profiles

Created: 2026-12-17
Status: done. Implemented (CLI-46, CLI-47); see [work-log.md](work-log.md).

## Purpose and scope

A user's agent loop chooses Slurm options by the GPU memory a job needs:
one list of partitions for jobs that need a large GPU, one more partition
for smaller jobs, and always excluding a node that misbehaves. It copies
those options into every `add`, which invites copying mistakes. A named profile in config lets `add` name the set instead.

### Non-goals

- Profiles in workflow manifests, which stay self-contained.
- Recording the profile name on the job, or updating added jobs when a
  profile changes.
- Profiles for options other than the executor and its options.

## Decisions

1. **Definition.** `[profiles.NAME]` tables in any config scope, with only
   `executor` and `executor-option` (a list). Another key, an invalid
   executor, an option that does not split by shell quoting rules, or an
   invalid NAME is an error naming the file and key. Using any profile checks
   every profile of the invocation's config files, so a mistake shows
   whichever profile is used; a merged profile must set an executor. Scopes
   merge key by key like other maps: a higher scope's `executor-option` list
   replaces a lower one's.
2. **`add --profile NAME`** (`ROTARI_ADD_PROFILE`, `[add] profile`) records the
   profile's executor and options on the job, as if given with `--executor`
   and `--executor-option`. It replaces `[add] executor` and
   `[add] executor-option`; `--executor-option` from the command line or the
   environment is appended after the profile's options.
3. **Precedence.** `--profile` > `ROTARI_ADD_PROFILE` > `ROTARI_EXECUTOR` >
   `[add] profile` > `[add] executor`, following command line > environment
   > config. `--profile` with an explicit `--executor` is an error. Inside a
   job, where `ROTARI_EXECUTOR` is set, `[add] profile` does not apply; pass
   `--profile`. `profile = ""` in a higher scope turns off a lower one.
4. **`change --profile NAME`** replaces the selected queued jobs' executor and
   options; it is an error with `--executor`, `--executor-option`, or
   `--clear-executor-options`. `change --profile ""` is an error, while
   `add --profile ""` selects no profile.
5. **Unknown profile** is an error listing the defined names, or saying none
   are defined and where to define them.

## Implementation approach

- Config parsing and validation; option resolution in the shared add/change
  path; `rotari config` template example.
- Interfaces: CLI; the MCP `add` tool (the `cli` profile has no change
  tool); Python client `add(profile=...)` and `change(profile=...)`. The Web
  change API is unchanged: it would need the server's config and form work,
  and its form already shows the stored options. `show`, `show --json`, and
  `export` show the recorded executor and options, not the profile name.
- Docs: `docs/CONFIGURATION.md`, `docs/EXECUTORS.md`,
  `docs/ENVIRONMENT_VARIABLES.md`, generated `docs/CLI_REFERENCE.md`, the
  guide's setup topic, contracts and status table, release note fragment.

## Tests and validation for completion

- Unit tests: parsing, validation, scope merge, precedence.
- Conformance: `add --profile` records the options (`show --json`),
  `[add] profile` default, appended `--executor-option`, unknown profile,
  `change --profile`, and the conflict errors.
- Manual: a config with `[profiles.large-gpu]`, `rotari add --profile large-gpu`,
  and `rotari show` of the recorded options.
