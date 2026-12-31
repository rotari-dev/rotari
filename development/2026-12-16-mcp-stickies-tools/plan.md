# Plan: Sticky-Note Tools for the Resident MCP Listener

Created: 2026-12-16 (before implementation)
Status: done. Implemented on 2026-12-16. The user agreed to D3 (a) and to keeping
the `agent` profile out (recorded in `development/ISSUES.md` with the note
tool's gap). The note plan took `MCP-18`, so this one is `MCP-19`.

## Problem

Sticky notes are how an agent leaves something for the next person who opens
a Web UI page, such as a question or what to look at first. The CLI has
`rotari stickies list`, `add` (with `--notify` for an inbox entry), and
`append` (WEB-62, WEB-68 to WEB-71), and the agent guide points agents to
them. The resident listener's `cli` tool profile has no sticky-note tools
([internal/mcp/cli.go](../../internal/mcp/cli.go)), so an agent connected
through it can neither read nor write sticky notes. The user asked for this
on 2026-12-16, together with the
[note tool](../2026-12-16-mcp-note-tool/plan.md).

## Scope

- Add `stickies_list`, `stickies_add`, and `stickies_append` to the `cli`
  profile, each running the matching `rotari stickies` subcommand.
- Let the profile's argv builder pass a subcommand.
- Update the docs, the contract, and the conformance tests.

### Non-goals

- Changing `rotari stickies` or the stickies file (`internal/stickies`).
- Removing notes or changing their colour; the CLI has neither.
- The `agent` profile (see open question 1).

## Decisions

### D1. One tool per subcommand

Each subcommand gets its own tool, with only the inputs that subcommand
reads, rather than one `stickies` tool with an `action` input. The
`stickies` flag list is shared by all three subcommands (`--search` means
something only with `list`), so separate tools keep each schema to what
applies. Names are `stickies_list`, `stickies_add`, and `stickies_append`.

| Tool | Inputs | CLI |
| --- | --- | --- |
| `stickies_list` | `basedir`, `page`, `search`, `all_basedirs` | `stickies list --json` |
| `stickies_add` | `basedir`, `project`, `page`, `notify`, `text` (required) | `stickies add … -- TEXT` |
| `stickies_append` | `basedir`, `page`, `id` (required), `text` (required) | `stickies append … -- ID TEXT` |

`stickies_list` always asks for JSON, so the agent gets the IDs that
`stickies_append` needs. The CLI's own checks stay in place: an empty
`page`, `all_basedirs` with `basedir`, an unknown or ambiguous ID, and blank
or overlong text. The tools do not repeat them, except where an input would
otherwise be dropped without notice.

### D2. The argv builder takes a subcommand fixed by the tool

`cliArguments` builds `COMMAND --opt=… -- POSITIONAL…`, while
`cmdStickies` reads its subcommand from the first argument. Add a
subcommand to the builder: it comes right after the command and before any
option, and is set only by the tool's code, never from input. Options are
still checked against the `stickies` definition. `cmdStickies` already
reads `stickies add --page=X -- TEXT` correctly, because `cliParse` stops
at `--`; a unit test checks this.

### D3. `stickies_add` returns the new note's ID

`stickies add` prints `Put sticky note ID on page PAGE.` as text, and has no
`--json`. An agent needs the ID to call `stickies_append` later. Two ways:

- (a) Add `--json` to `stickies add` and `stickies append`, printing the
  saved note and page. This is a small CLI change of its own, and it lets the
  bounded-output rules treat a missing ID as `outcome: unknown`, as `add`
  does.
- (b) Keep the text output, and let the agent read the ID from it.

Recommended: (a), as a first commit within this plan. CLI scripts benefit
from it too.

### D2a. Inputs are only those the subcommand reads

The sticky-note tools do not embed the common `format`, `max_lines`, and
`project` inputs: they always return JSON, and only `stickies_add` reads a
project. An input a tool does not list is refused by the schema rather than
dropped.

### D4. Lost responses and `notify`

`stickies_add` and `stickies_append` are mutating. On a timeout after
dispatch they report `outcome: unknown`, and the hint says to check
`stickies_list` before repeating the call (`cliRecheck`; the other tools
keep "status or show"), which would add a second note or
line. `notify` is passed through: the inbox entry and its partial-failure
report are those of `stickies add --notify` (WEB-69). On partial failure the
tool returns the CLI's non-zero exit and its error text, never a success.

## Implementation

1. If D3 (a): add `--json` to `stickies add` and `stickies append` in
   [cmd/rotari/stickies.go](../../cmd/rotari/stickies.go) and its
   `cli_spec.go` entry, with CLI tests, and regenerate
   `docs/CLI_REFERENCE.md`.
2. In [internal/mcp/cliargs.go](../../internal/mcp/cliargs.go), add the
   subcommand to `cliArguments` (D2).
3. In [internal/mcp/cli.go](../../internal/mcp/cli.go), add the three input
   types and tools, the `cliNarrowHint` cases (`page`, `search`), and the
   unknown-outcome rule for a missing note ID if D3 (a) is chosen.
4. Mention the sticky-note tools in the `cli` server instructions in one
   clause.

## Tests

- Unit tests in [internal/mcp/cli_test.go](../../internal/mcp/cli_test.go):
  the argv of each tool, with the subcommand first; text and an ID that start
  with `-` stay positional; `stickies_list` always passes `--json`.
- Conformance in
  [conformance/03-interfaces/](../../conformance/03-interfaces/): through a
  real listener, `stickies_add` on a project page, `stickies_append` to it by
  the returned ID, then `stickies_list` and `GET /api/stickies?page=` both
  show the two lines; `notify` adds the unread inbox entry. Covers a new
  `MCP-19`. (`MCP-18` is the note plan's; renumber if they land in the
  other order.)

## Contract and documentation

- `contracts/README.md`: `MCP-19`: "The `cli` profile's `stickies_list`,
  `stickies_add`, and `stickies_append` act as the matching `rotari stickies`
  subcommands, with the same checks, `notify` inbox entry, and partial-success
  report". Update the `03-server-and-command-interfaces.md` note. If D3 (a)
  is chosen, extend WEB-68 / WEB-71 with `--json`.
- [docs/MCP.md](../../docs/MCP.md): three rows in the `cli` tools table.
- The guide-topics plan's `reporting` topic covers stickies; name the MCP
  tools there if it lands first.

## Validation

`go test ./internal/mcp -run Stick -v`, `go test ./cmd/rotari -run Stick`,
then `go test ./internal/mcp ./cmd/rotari`, `go test
./conformance/03-interfaces ./conformance/05-web`, and `scripts/check.sh`.

## Open questions

1. Should the `agent` profile also get sticky-note tools? Its tools redact
   paths, and `all_basedirs` output lists basedir paths, so it would need a
   redacted listing. This plan assumes not yet, as the note plan does.
2. D3: (a) `--json` on `stickies add` / `append`, or (b) text only.
   Decided: (a). `TestCLIStickyIsKeptByWebSaves` had listed
   `stickies add --json` among refused options; it now uses
   `stickies add --search`, still a `list`-only option.
