# Work log: Named executor profiles

## Step 1: plan

**Commits:** 2026-12-17 10:49:38 `827ccde9`, 2026-12-17 11:33:34 `e15ca647`.

**Change:** [plan.md](plan.md) written; the second commit replaced the user's
real partition and node names with generic ones.

**Reason:** A user copied the same Slurm partition list and node exclusion
into every `add` by hand and asked to name it once in config.

**Plan impact:** Decisions recorded: the `[profiles.NAME]` config table,
`add --profile`, and how a profile combines with explicit options.

**Validation:** Documentation only; none needed.

**Remaining:** Step 2.

## Step 2: `[profiles.NAME]` and `add --profile`

**Commits:** 2026-12-17 11:43:40 `b5ea344c`.

**Change:** A new package,
[internal/executorprofile](../../internal/executorprofile/profile.go), parses
and validates profiles; an error names the file and key, and every profile is
checked whenever one is used. `add --profile` and `ROTARI_ADD_PROFILE`
([cmd/rotari/executor_profile.go](../../cmd/rotari/executor_profile.go),
[cmd/rotari/add.go](../../cmd/rotari/add.go)), `change`, the MCP `add`
`profile` input, the config template, and the setup guide. Contracts CLI-46
and CLI-47, conformance
[conformance/03-interfaces/executor_profiles_test.go](../../conformance/03-interfaces/executor_profiles_test.go),
the flag-pair inventory, the schema golden file, docs (CONFIGURATION,
EXECUTORS, MCP, WORKFLOW_MANIFESTS, ARCHITECTURE), and a release note. Example
profile names were made generic (`large-gpu`, `small-gpu`) when the change was
integrated.

**Reason:** [The plan](plan.md#decisions).

**Plan impact:** Done as planned.

**Validation:** Pre-commit and `scripts/release_notes.py check` passed. On
`0df8b1fc`, which builds on this commit, `go test ./cmd/... ./internal/...`
(with `NODE_PATH`) and `go test ./conformance/...` passed.

**Remaining:** Entries in [ISSUES.md](../ISSUES.md):
- `[smoke]` config errors do not name the file.
- `change --executor-option` cannot be repeated, and the Python client
  corrupts a list.
- `add --dry-run` does not show executor options.
- The setup guide is wrong about `change` reading top-level executor keys.
- MCP.md's `add` row omitted inputs.
