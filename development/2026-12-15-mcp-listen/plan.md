# Plan: Resident MCP Server on a Socket (`rotari mcp --listen`)

Created: 2026-12-15 (before implementation)
Status: Planned, not implemented. Step 0 (cluster probe) has not run.

This plan covers request 2 of the experiment agent's 2026-12-14 feedback: a
coordinator that lives outside the Slurm allocation. It also covers the
user's 2026-12-15 specification for a resident `rotari mcp` that accepts
CLI-shaped tools over a socket. Related plans:

- [Output declarations](../2026-12-15-output-declarations/plan.md) put request
  2 out of scope. The user had rejected a dedicated resident service because
  of its cost.
- [Coordinator death](../2026-12-14-coordinator-death/plan.md) shows why a
  coordinator started inside an allocation stops with it.
- [MCP agent interface](../2026-10-02-mcp-agent-interface/plan.md) sets the
  MCP principles. This plan reverses some of them for a new tool profile; see
  [Reversals](#reversals).
- [Artifact launcher](../2026-10-20-artifact-launcher/plan.md) required a
  token even on loopback because login nodes are shared. That precedent
  decides D1.

## Problem

The experiment agent works inside short Slurm jobs. When it starts a run
there, through CLI `run --async` or stdio MCP `rotari_start_run`, the
coordinator is a descendant of the job. Slurm ends every process in the job's
cgroup when the allocation ends, whether or not the process called `setsid`
([coordinator death](../2026-12-14-coordinator-death/plan.md), Findings).
Jobs that are not yet submitted are then never submitted. The agent wants a
different pattern: connect, send `add` and `run`, and exit. The run should
keep going on a host outside Slurm, and a later short job should be able to
check on it.

## User specification (2026-12-15)

1. **`rotari mcp` listens on a socket (top priority).**
   - Example: `rotari mcp --listen unix:/home/kamo/.local/state/rotari/mcp.sock`
     with mode 600. Localhost Streamable HTTP would also be acceptable.
   - Several clients may connect one after another or at the same time. A
     typical client connects, makes a few calls, and disconnects.
   - A coordinator and `__server` started through the resident server live
     under it, outside Slurm. The agent's Slurm job only connects, sends
     `add`/`run`, and ends.
   - **Acceptance test.** A short `lustre-test` job does `tools/list` →
     `add` → `run` (async) and ends. Hours later the run is still
     progressing, and another short job checks it with `status`/`show`.
2. **Tool shapes, for ease of use by agents.**
   - `add`: command, env (`KEY=VALUE` array), executor options, job name,
     tags, `require_written`/`expect_written`, `depends_on`, stage. It
     returns the same warnings as CLI `add`, for example for a forgotten
     `--env`.
   - `run`: project, run name, note, and concurrency (slurm/batch). It
     returns the `run_id` at once (async).
   - `status`, `show` (run, job, attempt), `cancel`, `retry`, `unlock`,
     `usage`.
   - Output is short by default (about 40 lines), with `format=json` as an
     option. Long output stops and returns its size and how to narrow it.
   - No authentication: socket permissions protect the server.

## Findings (2026-12-15, at `7c42037f`)

### Current MCP server

1. **`rotari mcp` speaks only stdio.**
   - `cmd/rotari/mcp.go:46` calls
     `rotarimcp.NewServer(...).Run(ctx, &mcpsdk.StdioTransport{})`.
   - One client process owns one server process, and the server exits when
     stdin reaches EOF.
   - There is no socket or network listener.
2. **A run started over MCP outlives the MCP server.**
   - `startRunForMCP` starts a supervisor through `serverinternal.Start`
     (`internal/server/client.go:171`), which uses `Setsid`, `/dev/null`
     stdio, and an async request (`internal/mcp/write.go:301`).
   - Probe in a temporary master directory: two jobs, the second depending
     on the first. The MCP server was killed with `kill -9` right after
     `rotari_start_run` returned. The probe printed:
     `before: running first started: True second done: False` /
     `MCP exit: -9` / `after: coordinator alive, second done: False` /
     `wait: success, second done: True`.
   - A resident server is therefore not needed to keep a run alive. It is
     needed so that the **process that starts the supervisor** is outside the
     allocation.
3. **The SDK supports many sessions.** go-sdk v1.4.1 is in use.
   - `Server.Connect(ctx, transport, nil)` (`mcp/server.go:1009`) starts one
     session per transport, and `Server.Sessions()` lists them.
   - `mcp.IOTransport{Reader, Writer}` (`mcp/transport.go:110`) uses the same
     newline-delimited JSON-RPC as stdio, so each accepted connection can be
     served as a session.
   - `internal/mcp` keeps no package-level mutable state.
4. **Current MCP principles.** These come from
   `docs/ARCHITECTURE.md` "`rotari mcp`" and the agent-interface plan's
   Principles 2–7:
   - task-shaped tools, with no CLI parity for its own sake;
   - preview, then apply with `if_revision`;
   - no paths in tool inputs or results;
   - structured results;
   - redacted secrets.

   Contracts MCP-1 to MCP-7 (`contracts/README.md:303`) pin these tools.
5. **Environment and directory of a run.**
   - A run's jobs use the environment and working directory of the process
     that started the run, unless a job sets its own with
     `add --env`/`--working-directory` (`docs/FAQ.md:794`).
   - stdio MCP uses its own process's directory and environment
     (`internal/mcp/write.go:257`).
   - CLI flags such as `--run-id`, `--job-id`, `--project-name`, and
     `--basedir` default from `ROTARI_*` variables that rotari sets inside
     every job (`cmd/rotari/cli_spec.go:51`, `:55`, `:447`).
6. **Where the CLI behavior lives.** The requested tools mirror handlers in
   `cmd/rotari`:
   - `add.go` (452 lines), whose warnings come from `queueops.Editor.Warn`
     (`add.go:228`) and `warnOfUnconfiguredProject`;
   - `run_command.go` (924 lines);
   - `show.go` (2,675 lines);
   - `status.go`, `usage.go`, `unlock.go`.

   A CLI run records `started_by` as `cli` (`run_command.go:421`); MCP
   records `mcp` (`model.StartedByMCP`).

### Cluster facts (probed read-only on ks001, 2026-12-15)

7. **ks001 is a `lustre-test` node.**
   - `sinfo -p lustre-test` lists `ks[000-001]`, and ks001 is also in `test`.
   - The user works on ks001, where `rotari web` and a coordinator
     (`rotari __server ... --project-name se-gen-zoo`, started 05:04) already
     run outside Slurm.
   - So a `lustre-test` job may land on ks001 or on ks000.
   - Slurm uses `ProctrackType=proctrack/cgroup`. This login session is in
     `user.slice/.../session-24262.scope`, not in a job cgroup.
8. **Home directory and sockets.**
   - Home is NFS (`clover:/vol/vol1/home/home2/kamo`).
   - Binding a Unix socket there with umask 0177 worked, gave mode `0o600`,
     and accepted a connection from ks001 (`hello from ks001`).
   - A 120-character file name failed with `OSError AF_UNIX path too long`.
   - `~/.local/state/rotari` has mode `drwxr-xr-x`. The default master
     directory is `~/.local/state/rotari/master` (`internal/state/config.go:89`).
9. **Unix sockets are host-local.** Connecting to the same NFS socket from
   ks000 failed with `ConnectionRefusedError: [Errno 111] Connection refused`.
10. **SSH between nodes works without an agent.** From ks001,
    `ssh -o BatchMode=yes` reached ks000 and ks001.
    `env -u SSH_AUTH_SOCK ssh -o BatchMode=yes -o IdentityAgent=none ks000
    hostname` also worked.
    *Not yet verified from inside a Slurm job.*
11. **systemd user services are available.**
    - `loginctl show-user`: `Linger=yes`; `KillUserProcesses` is not set in
      `logind.conf`.
    - `systemctl --user is-system-running`: `running`, and it already hosts
      a user service (`claude-only-plugins-ks001...service`).
    - So `systemd-run --user` can keep a process alive across logouts.
      *Survival across a full logout is not yet verified.*

## Scope

- `rotari mcp --listen`: a resident MCP server on a Unix socket that serves
  many sessions, one after another or at the same time.
- `rotari mcp --connect`: a stdio bridge to that server, on the same host or
  through SSH.
- A `cli` tool profile with the requested tools, which behave like the CLI
  typed in a given directory.
- Documentation, contracts, conformance tests, and the cluster acceptance
  test.

## Non-goals

- No authentication system, multi-user service, TLS, or TCP listener in this
  plan; see D2 for when TCP with a token would be added.
- No change to stdio `rotari mcp` defaults or to the `agent` profile's
  tools; MCP-1 to MCP-7 stay as they are.
- A supervisor is still never reused. Each run gets its own, started by the
  resident server's subprocess as the CLI does today.
- No automatic start of the resident server by a client. A client inside an
  allocation would start it inside the allocation, which is the problem this
  plan solves.
- No Web UI or Python client changes. The Web Activity page already shows
  `started_by` labels.

## Reversals

- **Request 2 out of scope** ([output declarations](../2026-12-15-output-declarations/plan.md)).
  The user now asks for it as the top priority. Cost stays low:
  - the server reuses `rotari mcp` and the CLI;
  - it is for a single user;
  - it adds no protocol beyond MCP and no authentication system.
- **MCP principles, for the `cli` profile only.** The `agent` profile keeps
  them all.
  - **"No CLI parity for its own sake" and "task-shaped tools."** The
    `cli` tools mirror CLI commands. The goal is to *relocate* the commands
    an agent already knows from a Slurm job to a host outside it, not to give
    it a new vocabulary. One mapping to the CLI is easier to learn, document,
    and keep correct than a second set of task tools.
  - **"Preview, then apply."** `add`, `run`, `retry`, `cancel`, and
    `unlock` apply directly, as the CLI does. The CLI's own safety checks
    still apply: `unlock` assesses the run itself, `--dry-run` is available,
    and so is `if_revision` where the CLI has `--if-revision`. Only the same
    Unix user can connect (D1), and that user can already do this from a
    shell.
  - **"No paths in, none out" and redaction.** The `cli` tools take `cwd`
    and paths as the CLI does, and return the CLI's output unredacted. The
    client is the same user that the CLI would print to.
  - **"Structured output."** The default is the CLI's text, bounded in
    length (D8); `format=json` returns the CLI's JSON.
  - **Unchanged:** principle 4 ("one rule, one owner; do not copy the
    handler") is kept. D6 runs the CLI itself rather than copying its
    handlers.

  Record these reversals in the agent-interface plan's Decisions when this
  plan is implemented.

## Decisions

Each decision lists its options and the recommended one.

### D1. Transport and listener

- **A. Unix socket.** Newline-delimited JSON-RPC (the stdio framing) per
  connection, through `IOTransport`.
- **B. Streamable HTTP on TCP**, with a mandatory token (artifact-launcher
  precedent: other users on a shared node can reach loopback).
- **C. Streamable HTTP over a Unix socket.**

**Recommendation: A.**

- File permissions are the authentication, as the user asked.
- The framing equals stdio, so the `--connect` bridge (D2) is a byte relay,
  and any MCP client that starts a stdio command can use it.
- B is deferred to step 0's outcome (D2); C adds HTTP without benefit.

Details:

- **Socket path.**
  - Form: `--listen unix:PATH`; a plain `--listen` uses the default path
    from D3.
  - The parent directory is created with mode 0700; startup is refused if
    it is accessible by group or others, or owned by another user.
  - The socket is created with umask 0177, giving mode 0600.
  - A path longer than the platform limit (108 bytes on Linux) fails with an
    explicit error naming the limit. There is no silent fallback.
- **Peer check.**
  - Each connection's peer uid is checked: `SO_PEERCRED` on Linux,
    `getpeereid` on macOS.
  - A connection from another uid is closed and logged. This defends
    against a mistaken directory mode.
- **Sessions.**
  - One goroutine per connection runs `server.Connect`, and the session
    ends on EOF.
  - The number of concurrent sessions is capped, for example at 64. A
    client over the cap receives an explicit error, not a hang.
- **Shutdown** (SIGTERM or SIGINT):
  1. stop accepting;
  2. let in-flight tool calls finish, up to their deadline (D6);
  3. close sessions;
  4. remove the socket and endpoint record (D3).

  Runs are unaffected because their supervisors are separate sessions
  (Finding 2).
- **Log.** Each call is logged as one line to stderr (the journal under
  systemd). The line records the time, session, client name, tool, argv with
  `--env` values masked, exit code, and duration. This answers "who started
  this run".

### D2. Reaching the server from another host

Finding 9 rules out a shared socket file across hosts, and `lustre-test`
jobs also land on ks000.

- **A. A stdio bridge, `rotari mcp --connect`.**
  - It reads the endpoint record (D3).
  - On the recorded host, it dials the socket.
  - Elsewhere, it runs
    `ssh -o BatchMode=yes HOST EXECUTABLE mcp --connect unix:PATH` and relays
    stdin/stdout.
- **B. Streamable HTTP on TCP**, with a token file under the master
  directory.
- **C. Same host only.** Pin jobs with `sbatch -w ks001`.

**Recommendation: A, with C as the fallback that needs no code, and B only
if step 0 shows SSH is blocked from inside a job.**

- SSH between nodes already works without an agent (Finding 10).
- A adds no new authentication surface.
- MCP clients configure stdio commands natively:
  `{"command": "rotari", "args": ["mcp", "--connect"]}`.

Bridge details:

- Connection failures (no record, socket refused, SSH refused) print one
  explicit line to stderr and exit 1 before any MCP traffic. The client then
  shows the reason, not a protocol error.
- The bridge exits when either side closes.
- `--connect unix:PATH` and `--connect ssh:HOST:PATH` override the
  record.
- SSH uses the user's `~/.ssh/config`. Rotari adds no SSH options of its own
  unless step 0 shows that some are needed.

### D3. Endpoint record, one listener, stale sockets

- **Default socket:** `MASTERDIR/mcp/HOST.sock`, where `HOST` is the short
  hostname. On ks001 this is
  `~/.local/state/rotari/master/mcp/ks001.sock` (49 bytes). Naming the
  socket by host keeps two hosts from contending for one path on a shared
  home directory.
- **Endpoint record:** `MASTERDIR/mcp/endpoint.json`, mode 0600, written
  atomically after `listen` succeeds. It holds:
  - host and PID;
  - socket path;
  - executable path;
  - version;
  - start time;
  - tool profile.

  On exit, the record is removed only if it still names this process.
- **One listener per master directory.** Clients need one place to go.
  - Same-host exclusion uses `internal/lease` on
    `MASTERDIR/mcp/HOST.lease`; flock is reliable within a host.
  - If the record names another host, startup is refused with that host and
    PID and how to stop it, unless `--replace` is given. Liveness on another
    host cannot be checked locally.
- **Stale socket.** A socket path that exists while the same-host lease is
  free belongs to a dead server. It is removed and bound again. If the
  lease is held, startup is refused with `already listening (pid N)`. A
  socket named for another host is never removed.

**Recommendation:** as above. The user's example path
(`~/.local/state/rotari/mcp.sock`) also works through `--listen unix:PATH`,
but the default should carry the host name.

### D4. Keeping the server running

- **A. A foreground command.** Run it under `systemd-run --user`, or under
  tmux or nohup, as documented.
- **B. `rotari mcp --listen --detach`**, like `rotari web --detach`.
- **C. Clients start it on demand.**

**Recommendation: A.** C is rejected (see Non-goals).

- Document this recipe:

  ```sh
  systemd-run --user --unit=rotari-mcp --property=Restart=on-failure rotari mcp --listen
  ```

  Manage it with `systemctl --user status|restart|stop rotari-mcp` and
  `journalctl --user -u rotari-mcp`.
- ks001 already runs a user service this way, with `Linger=yes` (Finding
  11).
- B would add another detach implementation (`web_detach.go`) for no gain
  where systemd user services exist. Revisit it if a host lacks them.

At startup inside an allocation (`model.DetectSchedulerJob`), the server
prints the existing warning and starts anyway, consistent with `run`, MCP
start, and `web` (`docs/EXECUTORS.md`, "Where to start a scheduler-backed
run"). With D6, every `run`/`retry` result then repeats the warning, because
the CLI subprocess inherits that environment. Refusing was considered. It
would add a flag only for the tests, and the warning already names the
allocation and its end.

### D5. Tool profiles

- **A. `--tools agent|cli`.** The default is `agent` on stdio and `cli`
  with `--listen`.
- **B. One merged tool list.**
- **C. The `cli` tools only on `--listen`, with no flag.**

**Recommendation: A.**

- stdio clients and MCP-1 to MCP-7 are unchanged.
- Socket clients get a short list of 8 tools, not 27. The existing
  `rotari_cancel`/`rotari_unlock` (which need a preview revision) and the
  CLI-shaped `cancel`/`unlock` differ in meaning, and a merged list would
  invite the wrong one.
- `--tools cli` over stdio also works, for tests and for agents on the same
  host.

Tool names are the CLI command names: `add`, `run`, `retry`, `status`,
`show`, `cancel`, `unlock`, `usage`. Clients namespace them by server name
(for example `mcp__rotari__add`). The server instructions say that each tool
behaves like the same `rotari` command run in `cwd`, and point to
`rotari guide`.

### D6. How a `cli` tool runs

- **A. Run the same rotari binary as a subprocess.**
  - argv is typed (no shell);
  - `Dir` is the requested `cwd`;
  - the environment is controlled.
- **B. Call shared packages in-process**: `queueops.Editor.Add`,
  `projectrun`, `jobcontrol`, `runview`.

**Recommendation: A.**

- **Exact parity.** Validation, defaults, warnings, exit codes, text, and
  JSON match the CLI exactly. This includes:
  - the env-drift warning (`internal/queueops/env_drift.go`);
  - output-collision warnings;
  - the new-project warning;
  - the scheduler warning;
  - RUN-23's "no job selected" exit 1.
- **B is far more work.** It would need about 4,500 lines of `cmd/rotari`
  handlers (Finding 6) extracted, or copied, which principle 4 forbids.
- **Isolation.** A crash or leak in one call cannot take down the resident
  server.
- **Survival.** `run --async` already detaches its supervisor (Finding 2),
  so the run outlives the subprocess and the resident server.
- **Cost.** One process per call, tens of milliseconds, is negligible for
  this use.

Details:

- **Injection.** `cmd/rotari` passes `mcp.Options.RunCLI func(ctx,
  Invocation) (Result, error)`. `internal/mcp` still does not import
  `cmd/rotari`, and tests can fake the function.
- **Binary.** The executable path recorded at startup is used.
  - After `go install` replaces the file, calls use the new binary while the
    server keeps running the old one. Restart the server after an upgrade (a
    restart does not affect runs).
  - An install that overwrites the file in place, rather than renaming a new
    file over it, can crash the running server. That may be what crashed two
    coordinators on 2026-12-15 (unconfirmed). Restarting under systemd
    recovers.
- **`cwd` (required, absolute).**
  - It is the subprocess directory, so config discovery, project
    resolution, relative paths, and the default job working directory behave
    as if the command were typed there.
  - It must be an existing directory on the server's host. Otherwise the
    tool fails with an explicit error.
  - There is no default to the server's own directory, which would silently
    target another project.
- **Environment.**
  - The subprocess starts from the resident server's environment, minus
    every `ROTARI_*` variable. `ROTARI_MASTERDIR` is then set to the
    server's master directory.
  - The client's environment never reaches the server. Per-job variables
    go through `add`'s `env`.
  - Jobs then inherit the server's environment (with `run --env ALL`, the
    default). This is the most visible difference from running in the
    agent's job: modules or virtual environments activated there do not
    apply. The `run` tool's description and docs/MCP.md must say so.
- **Started by.**
  - The server sets an internal variable,
    `ROTARI_INTERNAL_STARTED_BY=mcp`. `run`/`retry` read it and remove it at
    startup, like `ROTARI_WEB_DETACHED_CHILD` (`web_detach.go:29`), and
    record `started_by` as `mcp`.
  - The actor is the tool's `actor` argument, or the client name from MCP
    `initialize`.
  - Spoofing the variable only changes a label.
- **Always added:**
  - `--async` for `run`/`retry`, so a call never waits for a run;
  - `--yes` for `cancel`, because the tool call is the confirmation (marked
    `destructiveHint`);
  - `--no-pager` for `show`.
- **Never offered:** `show --follow`/`--stream`, and `--config` (config
  comes from `cwd`).
- **Deadline.** The default is 120 s per call; a run that exceeds it gets
  SIGTERM and a reported error.
  - Read-only tools are cancelled when their client disconnects.
  - Changing tools (`add`, `run`, `retry`, `cancel`, `unlock`) run to
    completion within the deadline, so a disconnect never leaves a
    half-started operation. The client can see the result with
    `status`/`show`.
- **Process group.** Each subprocess runs in its own process group, so a
  Ctrl-C to a foreground server does not interrupt a write.

### D7. Tool inputs

Property names are the CLI flag names with `-` replaced by `_`, so the CLI
reference documents them. Each tool takes `cwd` (required), plus
`project_name` and `basedir`.

| Tool | Inputs (flags unless noted) | Always added |
| --- | --- | --- |
| `add` | `command` (required, argv words after `--`), `env`, `executor`, `executor_option`, `job_name`, `tag`, `require_written`, `expect_written`, `depends_on`, `depends_on_finished`, `stage`, `working_directory`, `timeout`, `retry`, `array`, `dry_run`, `format` | |
| `run` | `run_name`, `note`, `actor`, `local_concurrency`, `batch_concurrency`, `slurm_concurrency`, `executor`, `executor_option`, `slurm_options`, `stage`, `job_id`, `job_name`, `dry_run`, `format` | `--async` |
| `retry` | `run_id`, `job_id`, `failed`, `unfinished`, `run_name`, `note`, `actor`, concurrency as `run`, `dry_run`, `format` | `--async` |
| `status` | `run_id`, `format` | |
| `show` | `selector` (positional: project, run, job, or attempt), `run_id`, `job_id`, `failed`, `unfinished`, `success`, `stage`, `logs`, `failed_logs`, `tail`, `report`, `max_lines`, `format` | `--no-pager` |
| `cancel` | `run_id`, `job_id`, `job_name`, `stage` | `--yes` |
| `unlock` | `run_id`, `assume_stopped`, `dry_run`, `format` | |
| `usage` | `run_id`, `by`, `since`, `estimate`, `attempts`, `success`, `format` | |

**Recommendation:** a curated allow-list per tool, in one table in
`internal/mcp`. A test checks that every listed flag exists in
`cmd/rotari/cli_spec.go` for that command, and the tool descriptions are
taken from the spec. A flag missing from the list is added with one line.

The alternative is to generate every flag from `cli_spec`, giving full
parity automatically. That was rejected for now: `run` alone has 79 flags,
and each schema is sent with every session's `tools/list`. The user also
asked for a short, easy tool list.

### D8. Output

- **Text (default).**
  - The tool returns the CLI's stdout, up to `max_lines` lines (default 40,
    at most 400).
  - When more lines exist, it then returns `… N more lines (M in total).
    Narrow with: …` with that tool's narrowing inputs. For example:
    - `show`: `job_id`, `failed`, `stage`, `tail`;
    - `status`: `run_id`;
    - `usage`: `by`, `since`, `run_id`.
- **Errors and warnings.**
  - stderr is returned separately and bounded the same way (20 lines),
    because it carries warnings and errors.
  - Every result has `exit_code` and the command it ran, with `--env`
    values masked, so the agent can reproduce the call in a shell.
  - A non-zero exit returns a tool result with `isError: true`, not a
    protocol error, so the agent reads the CLI's message.
- **JSON (`format=json`).**
  - Passes `--json`. Within the limit (64 KiB), the parsed JSON is
    `structuredContent`.
  - Over the limit, the tool never returns partial JSON. It returns the size,
    the number of top-level items when the JSON is an array or has one, and
    the narrowing inputs.
  - Tools whose command has no `--json` (`cancel`) do not offer `format`.

**Recommendation:** as above. Truncating text and refusing partial JSON
follow principle 7 ("output states its scope, counts, and truncation") and
the user's "stop and say how to narrow".

### D9. Security model

- Only the owning user can connect: a 0700 directory, a 0600 socket, and a
  peer uid check.
- Anyone who connects can run arbitrary commands as that user (`add` +
  `run`), exactly as with the user's shell. That is why no further
  authentication is added.
- Remote access goes through SSH's authentication (D2). This plan opens no
  TCP port.

## Phases

### Step 0: Cluster probe (no code)

From short `sbatch -p lustre-test` jobs pinned with `-w ks000` and `-w ks001`:

1. From the ks000 job, run `ssh -o BatchMode=yes ks001 true`. Record success
   and how long it takes.
2. From the ks001 job, connect to a test Unix socket served from a login
   session. This confirms that the job's cgroup does not block same-host
   sockets.
3. Start a test process with `systemd-run --user` on ks001, log out of every
   session, and check after the next login that it survived.
4. Check that a process started from that unit, standing in for a
   supervisor, is in the `user@.service` cgroup, not a Slurm cgroup
   (`/proc/PID/cgroup`).

**Decides D2.** If 1 passes, use the SSH bridge. If it fails, use TCP with a
token as a new plan section, or pin jobs to ks001 as an interim measure.

### Phase 1: Listener and bridge

- `--listen`, `--connect`, and `--tools`, declared in `cli_spec.go` (all
  `CommandLineOnly`).
- The endpoint record, lease, stale socket handling, peer check, session cap,
  shutdown, and call log.
- At this point, the `agent` profile over the socket.
- Conformance:
  - concurrent and sequential sessions;
  - modes and peer check;
  - stale socket on the same host, and another host's record kept;
  - a second listener refused;
  - the bridge relays locally and exits 1 with a message when nothing is
    listening.

### Phase 2: `cli` tools

- `RunCLI` with the subprocess, `cwd` and environment rules, and the
  started-by marker.
- The D7 allow-list with its spec check, and D8's output bounds.
- Conformance:
  - the `add` result carries the env-drift warning;
  - an async `run` continues after the client disconnects and the resident
    server is killed, and `show` from a new session sees it finish;
  - job context `ROTARI_*` in the server's environment does not narrow a
    command;
  - truncation with counts and hints, and no partial JSON;
  - `cwd` missing or relative fails explicitly;
  - `started_by` is `mcp`.

### Phase 3: Documentation and acceptance

- **Documentation:**
  - docs/MCP.md: a resident-server section, the systemd recipe, the bridge
    and client configuration, and "jobs inherit the server's environment";
  - `docs/ARCHITECTURE.md` "`rotari mcp`": the process flow and the reversed
    principles;
  - the agent guide (`cmd/rotari/assets/agent_guide.md`);
  - the generated CLI reference and schema golden;
  - the flag-pair inventory;
  - contract rows and notes;
  - the agent-interface plan's Decisions.
- **Acceptance on the cluster:** the user's scenario, from a `lustre-test`
  job on each node.

## Proposed contracts

| ID | Rule |
| --- | --- |
| MCP-8 | `rotari mcp --listen` serves concurrent and sequential sessions on a Unix socket that only its owner can use: a 0700 directory, a 0600 socket, and a peer uid check. |
| MCP-9 | A listener removes a stale socket only when this host's previous listener is gone. It never removes another host's socket or record, and refuses to start a second listener. |
| MCP-10 | `rotari mcp --connect` relays one session to the recorded listener, locally or through SSH. When none is reachable, it exits 1 with an explicit message before any MCP traffic. |
| MCP-11 | A `cli` tool behaves like the same command typed in its absolute `cwd`: the same exit code, output, and warnings, with no `ROTARI_*` value inherited from the server's environment. |
| MCP-12 | `run`/`retry` tools start asynchronously and record `started_by` `mcp`. The run continues after the client and the resident server exit. |
| MCP-13 | `cli` tool output is bounded. Text stops at `max_lines` with the remaining count and narrowing inputs; JSON is whole or replaced by its size, never partial. |

## Validation

- `go test ./internal/mcp ./cmd/rotari` for the listener, bridge, profiles,
  allow-list spec check, environment and `cwd` rules, and output bounds.
- `go test ./conformance/03-interfaces/...` for MCP-8 to MCP-13, then
  `go test ./conformance`.
- `scripts/check.sh`, the regenerated CLI reference and schema golden, and
  the flag-pair inventory.
- **Cluster acceptance:**
  1. A `lustre-test` job runs `tools/list` → `add` → `run` through
     `rotari mcp --connect` and ends.
  2. After at least two hours, `squeue` shows the run's jobs being
     submitted, and the supervisor's `/proc/PID/cgroup` is not a Slurm
     cgroup.
  3. Another short job's `status`/`show` sees the run.

  Run this from both ks000 and ks001.

## Risks and open questions

- **SSH from inside a job** is unverified (step 0). If it is blocked, D2
  falls back to TCP with a token or to pinning jobs to ks001.
- **Long-lived processes on a compute node.** ks001 is itself a Slurm node.
  The resident server is small and idle between calls, and the coordinators
  it starts already run there today outside Slurm (Finding 7). Site policy
  on non-Slurm processes there should be confirmed by the user.
- **Jobs inherit the server's environment, not the agent's.** This is
  documented, and `add`'s `env` is the remedy. A `run`-level `env`
  (`KEY=VALUE`) would need a CLI change first; it is deferred until an agent
  needs it.
- **Binary upgrades.** Restart the server after `go install` (D6). Runs are
  unaffected by the restart.
- **Version skew between bridge and listener** is harmless. They exchange
  only MCP JSON-RPC lines.
