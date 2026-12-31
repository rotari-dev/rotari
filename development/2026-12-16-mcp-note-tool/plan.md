# Plan: A `note` Tool for the Resident MCP Listener

Created: 2026-12-16 (before implementation)
Status: done. Implemented on 2026-12-16. The user agreed to the plan, keeping the
`agent` profile out of it (D4); that gap is recorded in
`development/ISSUES.md`.

## Problem

An agent that reaches rotari through the resident listener
(`rotari mcp --listen`, the `cli` tool profile) cannot add a note to a run
or a job attempt. The profile's tools are `add`, `run`, `retry`, `status`,
`show`, `cancel`, `unlock`, and `usage`
([internal/mcp/cli.go](../../internal/mcp/cli.go)). `run` and `retry` take
`note`, but only when the run starts. The guide asks agents to record what
they concluded afterwards with `rotari note RUN_ID "…"` or
`rotari note ATTEMPT_ID "…"`
([agent_guide.md](../../cmd/rotari/assets/agent_guide.md), around line
111). Through the listener, that step has no tool, so the user falls back to
the CLI for notes alone (reported 2026-12-16).

The `agent` profile has the same gap. Its `rotari_run_summary` and
`rotari_compare_runs` return notes with paths redacted, and
`rotari_start_run` takes `note`, but nothing adds a note to an existing run.

## Scope

- Add a `note` tool to the `cli` profile that runs `rotari note`.
- Update the docs, the contract, and the conformance tests.

### Non-goals

- Changing `rotari note` itself, its limits, or how notes are stored
  (`queueops.AddNote`, RUN-16).
- Editing or removing notes. Notes are append-only.
- Sticky notes. They get a plan of their own
  ([2026-12-16-mcp-stickies-tools](../2026-12-16-mcp-stickies-tools/plan.md)).

## Decisions

### D1. One tool, with no preview and no `if_revision`

The profile's other write tools either take `dry_run` (`add`, `run`,
`unlock`) or act right away (`cancel`). A note only appends text: it changes
no queue, job, or result, and the project revision does not guard it. `note`
therefore acts right away, with no `dry_run`.

### D2. Input: `run_id` or `attempt_id`, and `text`

| Input | CLI argument |
| --- | --- |
| `run_id` (exact run ID) | positional target |
| `attempt_id` (`att_…`) | positional target |
| `text` (required, non-blank) | positional text, as one argument |
| `basedir`, `project`, `cwd` | the common inputs, as the other tools take them |

Exactly one of `run_id` and `attempt_id` is required; the tool refuses both
or neither before it calls the CLI. Both the target and the text go after
`--`, as every positional value does (MCP-15), so text that starts with `-`
stays text. `rotari note` joins its words with spaces; the tool passes the
text as one argument, so the text is kept exactly, with its newlines. The
length and control-character limits stay `model.NoteText`'s, applied by
the CLI.

Separate `run_id` and `attempt_id` inputs, rather than one `selector`, let
the tool's schema say which ID goes where. `show` already uses `run_id` for
runs.

### D3. A lost response is `unknown`, and the hint names `show`

`note` is a mutating call. A timeout after dispatch reports
`outcome: unknown` through the existing path, whose error already says to
inspect `status` or `show` before retrying. Calling `note` again could add
the note twice, so the tool description says the same. `cliNarrowHint` is
not changed: it is used only for truncated output, and `rotari note` prints
one line.

With `format: json`, `rotari note` has no `--json`, so the result is built
as `cancel`'s is: `added` (the exit code was 0), the CLI's message, and the
target ID.

### D4. The `agent` profile: not in this plan (open question 1)

The listener can serve the `agent` profile with `--tools agent`, and the
`rotari_*` tools change a project only after a preview. Adding a note
there needs its own answer to that rule. Unless the user decides otherwise,
this plan changes only the `cli` profile and records the `agent`-profile gap
in `development/ISSUES.md`.

## Implementation

1. In [internal/mcp/cli.go](../../internal/mcp/cli.go), add
   `noteToolInput` (common inputs, `run_id`, `attempt_id`, `text`) and the
   `note` tool. Pass the target and the text as positional values, with
   `mutating: true`.
2. Build the `format: json` result in `invokeCLITool`, next to `cancel`'s.
3. Mention `note` in the `cli` server instructions: after reading results,
   leave the conclusion with `note`.
4. Check that `mcpCLICommand("note")` already allows what the tool passes
   (`basedir`, `project-name`, positional values). It does: `note`'s
   flags are `commonCLIFlags()` and `--run-id`.

## Tests

- Unit test in [internal/mcp/cli_test.go](../../internal/mcp/cli_test.go):
  the argv for a run and an attempt (`note --basedir=… -- RUN_ID TEXT`),
  refusal of both or neither ID and of empty text, and text that starts with
  `-` or has a newline staying one positional value.
- Conformance in
  [conformance/03-interfaces/](../../conformance/03-interfaces/): through a
  real listener, `note` on a run and on an attempt, then `show` (and
  `show --json`) lists both notes with the attempt's job. Covers a new
  `MCP-18`.

## Contract and documentation

- `contracts/README.md`: add `MCP-18`: "The `cli` profile's `note` adds a
  note to the named run or attempt as `rotari note` does, appended only, and
  refuses a call naming neither or both". Add it to the
  `03-server-and-command-interfaces.md` note, and to RUN-16's list of ways
  to add notes.
- [docs/MCP.md](../../docs/MCP.md): add a `note` row to the `cli` tools
  table.
- Agent guide: none here. The guide-topics plan's `reporting` topic is where
  `note` would be named for MCP users; coordinate if that plan lands first.

## Validation

`go test ./internal/mcp -run Note -v`, then `go test ./internal/mcp
./cmd/rotari`, then `go test ./conformance/03-interfaces`, then
`scripts/check.sh`.

## Open questions

1. (Kept out of this plan by the user's agreement; recorded in
   `development/ISSUES.md`.) Should the `agent` profile also get a note tool (for example
   `rotari_add_note` with `run_id` or `attempt_id` and `text`) as an
   exception to preview-then-write, since a note changes no revision? This
   plan assumes not yet.
