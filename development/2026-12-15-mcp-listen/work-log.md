# Work log: Resident MCP server on a socket

The plan is [plan.md](plan.md).

## 2026-12-15 09:34 — `e8bedd0c` Serve rotari mcp on a resident socket with CLI-shaped tools

- **Change:**
  - `internal/mcptransport` (new): the listener lease and endpoint record
    under `MASTERDIR/mcp/`, a 0600 socket in a 0700 directory, a peer UID
    check, a cap of 64 sessions, and the `--connect` stdio bridge
    (`unix:PATH` or `ssh:HOST:PATH`).
  - `internal/mcp/cli.go` (new): the `cli` tool profile (default with
    `--listen`): `add`, `run`, `retry`, `status`, `show`, `cancel`,
    `unlock`, `usage`. Each runs the CLI as a subprocess in the supplied
    absolute `cwd` with `ROTARI_*` stripped and the listener's masterdir
    set. `run` and `retry` are asynchronous and record `started_by` as
    `mcp`. A mutating timeout or truncation yields `outcome=unknown`.
  - `cmd/rotari/mcp.go`: `--listen`, `--connect`, `--endpoint`, `--tools`.
  - Contracts MCP-8 to MCP-13, `docs/MCP.md`, `docs/ARCHITECTURE.md`, and
    the generated CLI reference, schema golden and Python client.
- **Validation:** `scripts/check.sh` (vet, typecheck, `go test`,
  `go test -race`), pre-commit on the changed files, and the generated-file
  checks passed. `TestMCPListenerCLIProfileSurvivesClientAndListenerExit` (conformance) shows a run surviving both
  the client and the listener exiting, with two concurrent bridge clients.
- **Remaining:**
  - The Slurm/SSH/shared-filesystem acceptance in the plan has not run.
  - MCP-9 has only package tests; MCP-8, 11 and 13 are partial.
  - Stopping a listener's service cgroup (for example under systemd) can
    kill its coordinators; this is documented, not prevented.
  - MkDocs build and Python pytest were not run (not installed).

## 2026-12-15 10:17 — `842c5c4e` Explain rotari mcp modes, reject ignored options and announce the listener

- **Change:**
  - `rotari mcp --help`: Notes on the modes, tool sets and addresses; the
    `--listen` value is `SOCKET`; TCP is said to be unsupported, with
    `ssh:` for other hosts.
  - `--connect --tools` and `--endpoint` with a command-line `--masterdir`
    are errors instead of being silently ignored; the TCP errors of
    `--listen` and `--endpoint` name `ssh:` (MCP-10,
    `TestMCPRejectsOptionsTheModeWouldIgnore`).
  - The listener prints its socket, master directory, tool set, PID and
    connect commands on stdout, and logs `MCP session started/ended (N
    active)` on stderr (MCP-8; `startMCPListener` checks the banner).
  - `docs/MCP.md` starts with setup (same machine; agents in short jobs),
    then modes and options, `cli` tools, and `agent` tools.
- **Validation:** `TestMCP*` conformance, `internal/mcptransport`,
  `internal/mcp`, golden, generated CLI reference, and pre-commit on the
  changed files passed. The new rejection cases and banner check failed
  with the old `mcp.go` and `connect.go`.
- **Remaining:** the full `scripts/check.sh` had not finished when this was
  pushed; the Slurm/SSH acceptance has still not run.
