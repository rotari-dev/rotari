# Plan: Sticky-note tools in the agent MCP profile

Created: 2026-12-22
Status: done. Implemented 2026-12-22; decided with the user the same day.

## Purpose

Resolve "The `agent` MCP profile has no sticky-note tools". The `cli` profile
has `stickies_list`, `stickies_add` and `stickies_append`; the `agent`
profile ([internal/mcp/server.go](../../internal/mcp/server.go)) has none,
although rotari's MCP instructions tell agents to check `stickies_list`.

## Decision

Option A: give the agent profile the same three tools, with the same
arguments and limits as the `cli` profile.

## Approach

- Register the existing sticky tools in the agent profile, reusing their
  implementation; check the agent profile's conventions (redaction, how it
  names projects and basedirs, path guards) and adapt only where the
  profile requires it.
- Update the agent profile's instructions and the MCP behavior map.

## Validation

- Unit test that the agent profile lists the tools and that each works.
- Conformance through the listener for the agent profile (list, add,
  append), with a contract row; docs/MCP.md; fragment.

## Remaining

None.
