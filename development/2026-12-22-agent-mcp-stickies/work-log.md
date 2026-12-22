# Work log: sticky-note tools for the agent MCP profile

## 2026-12-22 09:38:17 +09:00 — `5f02b50b` Give the agent MCP profile sticky-note tools

First committed in the `decided-1222` workspace, then rebased onto `main` (`e5d4d17b`) with the other decided items before it was integrated.

- **Change:** the new `internal/mcp/stickies.go` adds `rotari_stickies_list`,
  `rotari_stickies_add`, and `rotari_stickies_append` to the agent profile.
  `server.go` registers them and the instructions name them. They follow
  the profile's rules:
  - State directories are named by `basedir_ref` (`basedirregistry`), and
    the path itself is hidden.
  - Note text is redacted with `report.RedactPatterns`.
  - A notification is recorded through
    `notificationlog.Default().AppendStickyMessage`.

  `internal/stickies` gains `PageOf`, which `cmd/rotari/stickies.go` now
  uses as well. Tests: `TestAgentStickyToolsLeaveAndReadNotes`
  (`internal/mcp`) and `TestMCPAgentStickiesLeaveAndReadNotes` (conformance,
  new contract MCP-23 with its README row). The agent tool table in
  `docs/MCP.md` gained three rows. Release note:
  `changes/unreleased/agent-mcp-stickies.md`. The ISSUES.md item moved to
  Resolved.
- **Reason:** the [plan](plan.md), option A, decided on 2026-12-22. Only the
  `cli` profile could leave a word on a Web page or read one.
- **Plan impact:** done as planned.
- **Validation:** before the change, the unit test failed with `unknown
  tool`. After it, `internal/mcp`, `internal/stickies`, and `cmd/rotari`
  tests, the conformance test, and `TestContract` passed.
- **Remaining:** none.
