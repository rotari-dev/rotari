---
kind: added
interfaces: [cli, python, mcp]
---
Executor profiles: define an executor and its options once as a
`[profiles.NAME]` table in a config file, such as
`[profiles.large-gpu]` with `executor = "slurm"` and
`executor-option = ["--partition=p1,p2", "--exclude=gpu12"]`, and add jobs
with `rotari add --profile large-gpu` instead of copying the options. The job
records the profile's executor and options in place of the configured
`[add]` ones, with any `--executor-option` appended; later edits of the
profile do not change it. `[add] profile` and `ROTARI_ADD_PROFILE` set a
default profile, and `rotari change --profile NAME` moves queued jobs to
one. The Python client and the MCP `add` tool take `profile` too. See
"Executor profiles" in docs/CONFIGURATION.md.
