# Plan: Resident MCP Server on a Socket (`rotari mcp --listen`)

Created: 2026-12-15 (before implementation)
Status: done. Implementation and documentation are locally verified. The cluster
acceptance probe has not run.
Remaining: the Slurm acceptance probe and a real SSH hop.

**Recommendation:** start one user-owned listener outside Slurm on a host
where the site permits long-running submission and monitoring. Use a 0600
Unix socket, not an unauthenticated TCP port. Short jobs connect directly
on that host or via a stdio bridge over SSH from other hosts. Only the
listener side starts runs. The listener is shared; the supervisor
(`rotari __server`, the coordinator) is still one process per run.
See [tool inputs](#d7-tool-inputs) and [results](#d8-output) for the wire
contract.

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
   - The coordinator (`__server`) starts on the listener side, outside
     Slurm. The agent's Slurm job only connects, sends
     `add`/`run`, and ends.
   - **Acceptance test.** A short `lustre-test` job does `tools/list` →
     `add` → `run` (async) and ends. Hours later the run is still
     progressing, and another short job checks it with `status`/`show`.
2. **Tool shapes, for ease of use by agents.**
   - `add`: `command`, `env` (`KEY=VALUE` array), `executor_options`, `job_name`,
     `tags`, `require_written`/`expect_written`, `depends_on`, `stage`. It
     returns the same warnings as CLI `add`, for example for a forgotten
     `--env`.
   - `run`: `project`, `run_name`, `note`, `slurm_concurrency`, `batch_concurrency`. It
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

### Deployment assumptions to verify in step 0

- Unix sockets are host-local. A shared home makes the pathname visible
  across nodes, not the listening kernel socket. Use ks001 as the example
  listener host and ks000 as the other `lustre-test` node.
- An interactive login is not proof of connectivity from an allocation.
  Check both same-host access and permitted non-interactive SSH **from a
  short job to the listener host**. Only endpoint discovery requires the
  bridge to read shared state; explicit endpoints do not.
- Verify user-service support, logout survival and actual cgroup membership
  on the chosen host. `setsid` only changes the session, not the cgroup.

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

- No application authentication, multi-user service, TLS or TCP listener.
  A network endpoint would require a separate decision.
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
  - **"Structured output."** The default is bounded text. Every tool also
    offers `format=json`, using native results where available and a typed
    cancellation receipt otherwise (D8).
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
- B requires additional authentication; C adds HTTP without a need for it.

Details:

- **Socket path.**
  - Form: `--listen unix:PATH`; a plain `--listen` uses the default path
    from D3.
  - Create the private default directory with mode 0700. For an explicit
    path require a user-owned parent not writable by group or others; do
    not silently change an existing directory's permissions.
  - Bind with a restrictive umask before starting concurrent work. Set and
    verify mode 0600 before accepting any connection or publishing the
    endpoint. Reject an overlong path explicitly; never fall back to TCP.
- **Peer check.**
  - Each connection's peer uid is checked: `SO_PEERCRED` on Linux,
    `getpeereid` on macOS.
  - A connection from another uid is closed and logged. This defends
    against a mistaken directory mode.
- **Sessions.**
  - One goroutine per connection runs `server.Connect` and waits for that
    session. Each client initializes independently. EOF, malformed input
    or cancellation ends only that session, not the listener or other calls.
  - The number of concurrent sessions is capped, for example at 64. A
    client over the cap receives an explicit error, not a hang.
- **Shutdown** (SIGTERM or SIGINT):
  1. stop accepting;
  2. let in-flight tool calls finish, up to their deadline (D6);
  3. close sessions;
  4. remove the socket and endpoint record (D3).

  Stopping just the listener is distinct from killing its service cgroup
  (D4). Neither a client EOF nor a listener shutdown sends a run cancellation.
- **Log.** Each call is logged as one line to stderr (the journal under
  systemd). Record time, session, client name, tool, run ID when known,
  exit code and duration, not command arguments, environment or output.

### D2. Reaching the server from another host

The job and the listener can be on different hosts even when their home
directory is shared.

- **A. A stdio bridge, `rotari mcp --connect`.**
  - It reads the endpoint record (D3).
  - On the recorded host, it dials the socket.
  - Elsewhere, it runs
    `ssh -o BatchMode=yes HOST EXECUTABLE mcp --connect --endpoint unix:PATH`
    and relays stdin/stdout.
- **B. Streamable HTTP on TCP**, with a token file under the master
  directory.
- **C. Same host only.** Pin jobs with `sbatch -w ks001`.

**Recommendation: A, with C as the same-host fallback if SSH is not
available.** B is outside this plan; do not fall back to TCP automatically.

- A uses the site's existing SSH access and needs no MCP credentials.
- MCP clients configure stdio commands natively:
  `{"command": "rotari", "args": ["mcp", "--connect"]}`.

Bridge details:

- Connection failures (no record, socket refused, SSH refused) print one
  explicit line to stderr and exit 1 before any MCP traffic. The client then
  shows the reason, not a protocol error.
- The bridge exits when either side closes.
- `--connect --endpoint unix:PATH` and
  `--connect --endpoint ssh:HOST:PATH` override the record.
- Use SSH in batch mode without a tty, retaining the site's host checks.
  Relay only the MCP stream, not the client's environment. Neither a failed
  connection nor a dropped session may start a local listener or replay a write.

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
- **One listener per master directory.** Use `internal/lease` on a common
  `MASTERDIR/mcp/listener.lease` before inspecting or publishing the record.
  Check cross-host exclusion on the target filesystem in step 0. Refuse a
  held lease or a record naming a different host; report the host and how
  to check the listener. Do not infer remote liveness from a local PID.
- **Stale socket.** A free lease alone does not identify the path. Only
  replace an owned socket matching this host's prior endpoint record after
  confirming the listener is gone. Refuse symlinks, regular files, live,
  foreign or unrecognized endpoints. On shutdown remove only this instance's
  socket and record, never a replacement.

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
- Check the site's policy and logout behavior first. A user service normally
  manages the entire cgroup: stopping or restarting it can kill active
  supervisors even though they detached from the terminal. Drain runs before
  a service restart. The required lifetime is independence from **client**
  allocations, not recovery after the host or service cgroup is terminated.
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
  `rotari_cancel` targets a running run by ID after a selection preview;
  `rotari_unlock` requires a preview revision. Keep them distinct from
  the direct `cancel`/`unlock` tools.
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

- **Shared behavior.** Keep validation, defaults, warnings, state changes
  and exit codes in the CLI. MCP maps inputs and presents bounded results
  (D7–D8). This includes:
  - the env-drift warning (`internal/queueops/env_drift.go`);
  - output-collision warnings;
  - the new-project warning;
  - the scheduler warning;
  - RUN-23's "no job selected" exit 1.
- **B requires more extraction.** Some presentation and warning logic still
  lives in the CLI handlers (Finding 6). Do not copy it into MCP.
- **Isolation.** A crash or leak in one call cannot take down the resident
  server.
- **Survival.** `run --async` already detaches its supervisor (Finding 2).
  The listener launches the CLI locally, which starts `__server` in the
  listener's environment and cgroup. The CLI exits at acceptance, so the
  supervisor need not remain a direct child of the listener. The agent's
  Slurm job owns only the client and optional bridge.

Details:

- **Injection.** `cmd/rotari` passes `mcp.Options.RunCLI func(ctx,
  Invocation) (Result, error)`. `internal/mcp` still does not import
  `cmd/rotari`, and tests can fake the function.
- **Binary.** Use the executable path recorded at startup. Keep listener
  and CLI versions aligned; drain runs before upgrading the service (D4).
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
- **Adapter-supplied flags:**
  - `--json` for `add` to obtain added IDs and the revision in both formats;
  - `--async --json` for actual `run`/`retry` starts, even for text clients,
    to get the accepted `run_id` without parsing prose. A `dry_run` uses
    `--dry-run --json` **without** `--async` and does not start a run;
  - `--yes` for `cancel`, because the tool call is the confirmation (marked
    `destructiveHint`);
  - `--no-pager` for `show`.
- **Never offered:** `show --follow`/`--stream`, and `--config` (config
  comes from `cwd`).
- **Deadline.** The default is 120 s for the CLI call, never a limit on the
  accepted run. A timeout stops the CLI subprocess, not the supervisor.
  - Read-only tools are cancelled when their client disconnects.
  - Changing tools (`add`, `run`, `retry`, `cancel`, `unlock`) use a
    listener-owned context, not the connection lifetime. If the reply is
    lost or a write times out, its outcome may be unknown. Inspect `status`
    or `show` before retrying; do not automatically repeat an operation.
- **Process group.** Each subprocess runs in its own process group, so a
  Ctrl-C to a foreground server does not interrupt a write.

### D7. Tool inputs

**Recommendation:** define the public MCP schema explicitly, independently
of CLI flag spelling. All eight tools accept `cwd` (required absolute
directory), `project` (string), `basedir` (string), `format` (`text` by
default or `json`) and `max_lines` (text only). The table repeats `project`
and `format` where useful. `[]` means an array of strings, not part of the
property name. Reject unknown properties and unsupported combinations.

| Tool | Public inputs in addition to the common fields | Behavior |
| --- | --- | --- |
| `add` | `project`, `command` (required nonempty argv array), `env` [], `executor`, `executor_options` [], `job_name`, `tags` [], `require_written` [], `expect_written` [], `depends_on` [], `depends_on_finished` [], `stage`, `working_directory`, `timeout`, `retry`, `array`, `dry_run`, `if_revision` | Append to the queue, not import/replace. Return added IDs, revision and CLI warnings. |
| `run` | `project`, `run_name`, `note`, `slurm_concurrency`, `batch_concurrency`, `local_concurrency`, `actor`, `executor`, `executor_options` [], `slurm_options` [], `stage`, `job_id` [], `job_name`, `dry_run`, `if_revision` | Start asynchronously and return `run_id` at acceptance. |
| `retry` | `project`, `run_id`, `job_id` [], `failed`, `unfinished`, `run_name`, `note`, `actor`, concurrency as `run`, `dry_run`, `if_revision` | Use CLI retry selection; return the **new** `run_id` at acceptance. |
| `status` | `project`, `run_id` | List run states; optionally select one exact run. |
| `show` | `selector` (positional project, run, job or attempt ID), `run_id`, `job_id`, `failed`, `unfinished`, `success`, `stage`, `logs`, `failed_logs`, `tail`, `report` | `--no-pager`; use `selector` for an exact attempt, including an older attempt. |
| `cancel` | `run_id` (required), `job_id` [], `job_name` [], `stage`, `format` (`text` or `json`) | Request cancellation once, without waiting; no job selection means the whole named run. |
| `unlock` | `run_id`, `assume_stopped`, `dry_run` | Keep the CLI's live-owner and execution checks. Never infer `assume_stopped`. |
| `usage` | `project`, `run_id`, `by` [], `since`, `estimate`, `attempts`, `success` | `run_id` requires `project`. |

Keep one per-tool mapping in `internal/mcp`. Never derive the public
schema by mechanically converting the CLI flag inventory:

| MCP property | CLI mapping |
| --- | --- |
| `project` | `--project-name NAME` for every tool |
| `executor_options` | Repeat `--executor-option` once per option, in order, on `add` and `run`. Preserve each string for the CLI's option parser. |
| `tags`, `env` | Arrays of `KEY=VALUE` strings; repeat `--tag` and `--env` respectively, without splitting values at further `=` signs. |
| `require_written`, `expect_written`, `depends_on`, `depends_on_finished` | Repeat the corresponding `--require-written`, `--expect-written`, `--depends-on`, `--depends-on-finished` flags. |
| `command` | Append `--` and the argv elements unchanged. Never join them into a shell command. |
| `run_name`, `note`, `slurm_concurrency`, `batch_concurrency` | `--run-name`, `--note`, `--slurm-concurrency`, `--batch-concurrency`. Pass the two integer limits independently and let the CLI validate them. |
| `status.run_id` | Filter `status --json`'s `runs` by exact ID before bounding either presentation; error on no match. Do not invent a `status --run-id` flag. |
| `cancel.run_id`, `cancel.job_id` | Pass positional `RUN_ID [JOB_ID ...]` after flags, not `--run-id`. Name or stage filters instead use `--job-name` or `--stage` with the positional run ID and no job IDs. Reject empty selections supplied explicitly rather than widening them to the whole run. |
| `cwd`, `format`, `max_lines` | Adapter controls (D6, D8), not literal CLI flags. |

For remaining allow-listed fields use the corresponding hyphenated flag,
repeated for arrays. Check the mapped flags against `cmd/rotari/cli_spec.go`.
For two clients sharing a project, the CLI serializes queue mutations but
`add` followed by `run` is **not** an atomic pair. Use distinct projects for
independent queues, or preview `run` and pass its `if_revision` to reject a
concurrent change.

Example MCP `tools/call` parameters for a short-lived client, after
`initialize` and `tools/list`:

```json
{
  "name": "add",
  "arguments": {
    "cwd": "/work/lab",
    "project": "sweep",
    "command": ["python", "train.py"],
    "executor": "slurm",
    "executor_options": ["--partition=lustre-test", "--time=00:10:00"],
    "job_name": "train",
    "env": ["STEPS=100"],
    "tags": ["experiment=E204"],
    "stage": "fit",
    "require_written": ["out/summary.csv"],
    "expect_written": ["out/log.txt"]
  }
}
```

```json
{
  "name": "run",
  "arguments": {
    "cwd": "/work/lab",
    "project": "sweep",
    "run_name": "trial-204",
    "note": "Check required output",
    "slurm_concurrency": 2,
    "batch_concurrency": 4,
    "format": "json"
  }
}
```

Save the returned `run_id`, then disconnect. A later session uses the same
`cwd` and `project` with `status` or `show` and that ID.

### D8. Output

**Recommendation:** support `format=text` (default) and `format=json` on
**all eight tools**, including `cancel`. Rendering never repeats a command.

- **Text:** one budget of `max_lines` (default 40, range 1–400) including
  diagnostics and the omission notice. Prioritize an accepted `run_id`,
  failures and warnings over detail. When output exceeds the budget, reserve
  space for the count and a concrete next call, e.g. `62 lines omitted (101
  total); narrow show with job_id, failed, stage or tail`. For `status`
  suggest `project` or `run_id`; for `usage` suggest `project`, `since` or
  `run_id`. For a write, suggest inspecting the result, not repeating it.
- **JSON:** return an object in MCP `structuredContent` and its JSON
  serialization in text content. Include `exit_code`, `warnings` (array),
  and the command's result fields. Use native `--json` for the seven
  commands that support it. Preserve `run_id` at the top level on both
  `run` and `retry`, without waiting for a scheduler ID or completion.
  Keep any accepted ID even if the subsequent snapshot read fails.
- **`cancel` JSON:** the CLI has no `--json` switch. Invoke ordinary
  `rotari cancel --yes` with the D7 selectors **once**. Wrap the requested
  run ID, exit status and CLI message in a typed MCP receipt. Do not parse
  prose to infer which jobs stopped. `accepted` means the request succeeded,
  not that the jobs have exited. For example:

  ```json
  {"run_id":"20261215-073331-1234abcd","accepted":true,"exit_code":0,"message":"Cancellation requested","warnings":[]}
  ```

  On CLI failure return `accepted:false`, the actual nonzero `exit_code`
  and diagnostic `message`, with MCP `isError:true`. A timeout after
  dispatch has unknown acceptance, not a confirmed refusal.
- **Warnings and failures:** collect CLI diagnostics from stderr as well
  as native JSON warnings, without duplicating the same warning. Expose
  `add`'s forgotten-environment, collision and other CLI warnings in both
  formats. Nonzero exits are MCP tool errors (`isError:true`); never
  turn a missing or malformed JSON response into success.
- **Large responses:** bound captured output while draining the child
  pipes. Apply a 64 KiB byte limit as well as the text line budget. Never
  cut a JSON document mid-value. Replace oversized detail with a complete
  summary containing `truncated:true`, total size, counts of records or
  lines and omitted warnings, and valid narrowing inputs. Retain the
  operation outcome and identifiers. A successful write with omitted detail
  must not look like a failed write to be retried.

### D9. Security model

- Only the owning user can connect: a private default directory (0700),
  a 0600 socket and a peer uid check. See D1 for explicit paths.
- Anyone who connects can run arbitrary commands as that user (`add` +
  `run`), exactly as with the user's shell. That is why no further
  authentication is added.
- Remote access goes through SSH's authentication (D2). This plan opens no
  TCP port.

## Phases

### Step 0: Cluster probe (no code)

After confirming site policy, test connectivity from short
`sbatch -p lustre-test` jobs pinned with `-w ks000` and `-w ks001`. Start
the test listener and the user service **outside** those allocations.

1. From the ks000 job, run `ssh -o BatchMode=yes ks001 true`. Record success
   and how long it takes.
2. From the ks001 job, connect to a test Unix socket served from a login
   session. This confirms that the job's cgroup does not block same-host
   sockets.
3. Start a test process with `systemd-run --user` on ks001 and verify
   logout survival in an isolated test session.
4. Check that a process started from that unit, standing in for a
   supervisor, is in the `user@.service` cgroup, not a Slurm cgroup
   (`/proc/PID/cgroup`).
5. Check that the two hosts cannot simultaneously acquire the same lease
   on the shared master directory. If exclusion is not supported, require
   a single designated listener host and explicit endpoint configuration.

**Decides D2.** If 1 passes, use the SSH bridge. Otherwise, test the
same-host path only and report cross-host acceptance as blocked.

### Phase 1: Listener and bridge

- `--listen`, `--connect`, and `--tools`, declared in `cli_spec.go` (all
  `CommandLineOnly`).
- The endpoint record, lease, stale socket handling, peer check, session cap,
  shutdown, and call log.
- At this point, the `agent` profile over the socket.
- Conformance:
  - two concurrent initialized sessions and a later reconnect; EOF or
    malformed input on one must not interrupt calls on the other;
  - modes and peer check;
  - stale socket on the same host, and another host's record kept;
    preserve unrelated files, symlinks and a replacement socket on exit;
  - a second listener refused;
  - the bridge relays locally and exits 1 with a message when nothing is
    listening.

### Phase 2: `cli` tools

- `RunCLI` with the subprocess, `cwd` and environment rules, and the
  started-by marker.
- The D7 allow-list with its spec check, and D8's output bounds.
- Conformance:
  - check `tools/list` for the eight public schemas, including `project` on
    `run`, `executor_options` and `tags` on `add`, and `format` on every
    tool. Use the examples and a second job with `depends_on: ["train"]`
    with a test executor; inspect the queue, job environment, tags,
    dependencies, stage and output declarations. Verify option order and
    both concurrency settings with distinct limits;
  - compare `add` warnings in both formats with CLI `add` on equivalent
    fixtures, including an omitted `--env` and an output collision;
  - `run` and `retry` return a nonempty `run_id` before a gated first job
    can finish. End the submitting session, release the gate and prove that
    a dependent job **starts after disconnect**. From another session
    check `status` and `show` at run, job and attempt level. Separately
    kill only the listener, restart it and check the accepted run;
  - two clients editing a queue must not lose updates; a stale
    `if_revision` must refuse the write without changing the queue;
  - `format=json` succeeds for all eight tools. For `cancel`, verify one
    invocation, the exact target, a successful receipt, refusal for a
    settled run and no effect on a sibling run. Cover `unlock` refusal
    while live and `usage` filtered to the named run;
  - job context `ROTARI_*` in the server's environment does not narrow a
    command;
  - test 40 versus 41 lines and 64 KiB versus one byte over. Require counts,
    narrowing hints, preserved acceptance IDs and no partial JSON;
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
| MCP-8 | `rotari mcp --listen` serves concurrent and sequential sessions on an owner-only 0600 Unix socket with peer uid checks and a 0700 default directory. |
| MCP-9 | A listener removes a stale socket only when this host's previous listener is gone. It never removes another host's socket or record, and refuses to start a second listener. |
| MCP-10 | `rotari mcp --connect` relays one session to the recorded listener, locally or through SSH. When none is reachable, it exits 1 with an explicit message before any MCP traffic. |
| MCP-11 | `cli` tools map `project`, `executor_options` and `tags` to their CLI flags. Preserve CLI validation, exit status and warnings in the requested `cwd`, without inheriting job selectors. |
| MCP-12 | `run`/`retry` start asynchronously on the listener host and return `run_id` at acceptance with `started_by` `mcp`. The run continues after client disconnection or loss of just the listener process. |
| MCP-13 | All eight tools support bounded text and `format=json`, including a typed `cancel` receipt. Overflow reports counts and narrowing inputs, never partial JSON or a lost accepted run ID. |

## Validation

- `go test ./internal/mcp ./cmd/rotari` for the listener, bridge, profiles,
  allow-list spec check, environment and `cwd` rules, and output bounds.
- `go test ./conformance/03-interfaces/...` for MCP-8 to MCP-13, then
  `go test ./conformance/...`.
- `scripts/check.sh`, the regenerated CLI reference and schema golden, and
  the flag-pair inventory.
- **Cluster acceptance:**
  1. Start the listener outside Slurm. Record its host and cgroup. A short
     `lustre-test` job runs `tools/list` → `add` → `run` through
     `rotari mcp --connect` and ends. Use an approved test workload with a
     predecessor gated for a few minutes and a dependent job not yet
     submitted. Save `run_id` and the submitting allocation's end time.
  2. Verify the supervisor on the listener host is outside Slurm using
     `/proc/PID/cgroup`. Release the predecessor gate after the submitting
     allocation has ended. Within a short bounded window (for example,
     10 minutes), compare scheduler accounting and rotari attempt records:
     the dependent job must have a **new submission after client allocation
     end** and then reach a recorded result. A job already submitted before
     client exit is not evidence that the coordinator survived.
  3. From a different short job initialize a fresh session and call
     `status`/`show` with the saved `run_id`. Match the dependent job and
     attempt IDs to the scheduler evidence. This verifies recovery after a
     short disconnect without waiting hours or claiming long-term uptime.

  Run this from both ks000 and ks001.

## Risks and open questions

- **SSH from inside a job** is unverified (step 0). Without it the socket
  only supports clients on the same host (D2).
- **Long-lived processes on a compute node.** Confirm site policy for the
  listener and its supervisors. If they are not allowed there, use an
  approved submission host; do not try to escape an allocation.
- **Jobs inherit the server's environment, not the agent's.** This is
  documented, and `add`'s `env` is the remedy. A `run`-level `env`
  (`KEY=VALUE`) would need a CLI change first; it is deferred until an agent
  needs it.
- **Binary upgrades.** Drain the service before replacement (D4 and D6).
  Test bridge/listener compatibility across supported versions.
