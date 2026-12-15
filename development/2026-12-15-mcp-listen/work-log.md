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

## 2026-12-15 11:09 — `10824942` Refuse MCP socket paths too long for the system and keep test sockets short

- **Change:**
  - Go CI on macOS failed for `f67f64b9`: four `internal/mcptransport`
    tests got `bind: invalid argument`. macOS allows 103 bytes in a Unix
    socket path, and the default `MASTERDIR/mcp/HOST.sock` under
    `t.TempDir()` with the runner's 59-byte host name was longer.
  - `Listen` (explicit or default path) and `Connect` with `unix:` now
    refuse a path over the limit before binding, naming the path, its
    length, and the limit; `rotari mcp --listen` adds "choose a shorter path
    with --listen unix:/absolute/path" (MCP-8).
  - Tests that listen keep their master directory under `/tmp`
    (`shortTempDir`, `support.ShortTempDir`, `Env.UseShortMaster`).
- **Validation:** the new unit test reproduced `bind: invalid argument` on
  Linux with the check disabled; `internal/mcptransport`, `TestMCP*`
  conformance, the contract status test, and pre-commit passed. macOS is
  verified only by CI after a push.
- **Remaining:** the default socket under a deep master directory still
  needs `--listen unix:PATH`; a shorter default location was not added.

## 2026-12-15 11:09 — `a4c37a89` Fix rotari mcp --connect over SSH

- **Change:**
  - The SSH bridge ran `rotari mcp --connect 'unix:SOCKET'` remotely;
    `--connect` takes no value, so the remote rotari printed usage and
    every `ssh:` endpoint and every `--connect` from another host failed.
    It now passes `--endpoint 'unix:SOCKET'`.
  - When the SSH command ended, the bridge still waited for its stdin to
    close, so a client that kept stdin open (an agent) hung with no reply
    and no exit. It now ends with the remote output, as the Unix relay does
    (MCP-10).
- **Validation:** `TestMCPConnectOverSSHReachesTheListener` uses a fake
  `ssh` that runs the remote command locally. It failed with the old
  command (remote usage error, both the explicit and the recorded remote
  endpoint), and its unreachable-host case was still running after 10
  seconds with the old loop; both pass now.
- **Remaining:** a real SSH hop between a compute node and a login host
  (the plan's acceptance) has still not run.

## 2026-12-15 11:52 — `a12b1b7d` Add rotari mcp --call and --list-tools for one-shot calls from a shell

- **Change** (from agent feedback that a short job had no MCP client):
  - `rotari mcp --call TOOL --arguments JSON` makes one call on the
    listener (`unix:` or `ssh:` endpoint, via `mcptransport.Dial`), prints
    the tool's text or, with `--json`, its structured result, and exits
    with the tool's `exit_code`; a refused call exits 1 and a connection
    that ends before the result exits 4. `--arguments -` reads stdin, and
    `cwd` defaults to the current directory. `--list-tools` prints the
    tools and their arguments (MCP-14).
  - A cli tool's text now states an error that was only in the structured
    `error` (an input error, `status` of a missing run) instead of an empty
    line or raw JSON (MCP-13).
  - The `cli` server instructions say to pass job variables in `add`'s
    `env` and read its warnings, that the default executor runs on the
    listener host, that runs keep 8 scheduler jobs unless
    `slurm_concurrency`/`batch_concurrency` is raised, and how to read
    failed logs with `show`.
  - `rotari guide` takes a topic; `rotari guide short-jobs` explains the
    listener workflow, and the guide lists its topics. `mcp --help` gained
    examples.
- **Validation:** `TestRunMCPCallExitsWithTheToolsOutcome` (exit codes 3,
  1, 4 against a fake listener), `TestCLIToolErrorTextStatesTheError`
  (failed before the fix with an empty text and a JSON blob),
  `TestMCPCallMakesOneToolCallFromAShell`, the `--list-tools` call over the
  fake SSH bridge, the guide tests, `TestContractStatus`, and pre-commit
  passed. Full `scripts/check.sh` passed except two intermittent
  conformance tests outside this change, each passing on rerun and
  recorded in `development/ISSUES.md`.
- **Remaining:** the Slurm acceptance probe and a real SSH hop have not
  run.
