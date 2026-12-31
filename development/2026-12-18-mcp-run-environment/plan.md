# Plan: Make an MCP-Started Run Independent of the Listener's Environment

Created: 2026-12-18
Status: done. All five parts implemented and verified on 2026-12-18. See the
[work log](work-log.md) for commits, implementation details and trials.
The original problem descriptions and comparisons below refer to v0.1.38.
Follows [resident MCP server](../2026-12-15-mcp-listen/plan.md) and
[MCP tool arguments](../2026-12-15-mcp-tool-arguments/plan.md). Found while
reviewing v0.1.38 on 2026-12-18.

## Terms

- **stdio server** — `rotari mcp`. An MCP client such as VS Code starts it
  as a child process and talks to it over stdin/stdout. It exits when the
  client disconnects. Its environment is the client's, plus the `env` of
  the client's MCP config entry. It offers the `agent` tools by default.
- **Listener** — `rotari mcp --listen`. A long-running server, typically on
  a login host. Agents in short Slurm jobs reach it with `rotari mcp --call`
  or `--connect`. Its environment is that of the shell, or the `systemd-run`
  unit, that started it, possibly days earlier. It offers the `cli` tools by
  default.
- **Profile** (`--tools agent|cli`) — the tool set a server offers. Either
  kind of server can use either profile.
  - **`agent` profile:** MCP-specific tools such as `rotari_list_projects`,
    `rotari_preview_run` ("preview"), and `rotari_start_run` ("start"). A
    start loads config and launches the run's supervisor inside the
    `rotari mcp` process (`startRunForMCP`).
  - **`cli` profile:** thin tools such as `rotari_run`. Each runs the
    matching `rotari` command (`rotari run …`) as a subprocess of
    `rotari mcp`.
- **Supervisor** (coordinator) — the `rotari __server` process started for
  each run. It submits and watches the run's jobs. Each job's environment is
  built from this process's environment.
- **Masterdir** — the master directory. It holds the run registry, the
  supervisor registry, listener sockets, and the counters of the global
  concurrency limit.
- **Env mode `ALL` / `NONE`** (`rotari run --env`) — `ALL` inherits from
  the process that started the run. `NONE` starts with a standard `PATH`
  (`/usr/local/bin:/usr/bin:/bin`) and inherits only names in `pass`.
  Both apply `set`, the job's own `--env` and rotari metadata.
- **Command-default variable** — a variable that supplies a CLI option's
  default, such as `ROTARI_RUN_SLURM_OPTIONS` for `run --slurm-options`. On
  the command line, exporting it before `rotari run` applies it.
- **Job/Array-marked variable** — a variable rotari sets inside every job,
  such as `ROTARI_RUN_ID` and `ROTARI_PROJECT_NAME`. MCP drops them so that a
  listener started inside a job does not aim calls at that job's run.
  Some variables are both kinds, such as `ROTARI_RUN_LOCAL_CONCURRENCY`
  ("dual-role").

## Problem

[CONCEPTS.md](../../docs/CONCEPTS.md) ("Workflow and execution
environment") says a job's environment and working directory come from the
shell that runs `rotari run`, at that time. MCP made the working directory
per request (`cwd`, MCP-16), but everything else still comes from the
`rotari mcp` process: the environment it was started with, often long ago
and by an MCP client config the user does not look at. This affects three
layers:

1. **Server identity (masterdir).** `rotari mcp --masterdir A` serves A, but
   an agent-profile run's supervisor resolves the masterdir again from its
   inherited environment. With `ROTARI_MASTERDIR` unset or set to B, the run
   registers in, and counts against the global concurrency limits of, the
   default masterdir or B. An explicit `--masterdir` alone is enough to
   trigger this.
2. **Run settings (`ROTARI_RUN_*` and other command defaults).** The two
   profiles treat the listener's variables differently, and neither uses the
   caller's.
3. **Job environment.** MCP always uses `EnvModeAll`, and the supervisor
   inherits the listener's process environment, so jobs get the listener's
   `PATH`, `VIRTUAL_ENV`, and so on, not those of the agent's shell.

### Evidence (isolated trials on 2026-12-18)

The trials used temporary master, state, and config directories and a binary
built from `main`.

- The listener was started with `TRIAL_VAR=from-listener-start`,
  `VIRTUAL_ENV=/opt/venv-at-listener-start`, and
  `ROTARI_RUN_LOCAL_CONCURRENCY=7`.
- Each call was made from a shell with `TRIAL_VAR=from-caller-shell`,
  `VIRTUAL_ENV=/opt/venv-in-caller`, and `ROTARI_RUN_LOCAL_CONCURRENCY=1`.

| Started by | `TRIAL_VAR`, `VIRTUAL_ENV` in the job | `context.json` local limit |
| --- | --- | --- |
| `rotari run` in the caller's shell | the caller's | `1`, source `environment` |
| `cli` profile (`rotari mcp --call rotari_run`) | the listener's; the job also saw `ROTARI_RUN_LOCAL_CONCURRENCY=0` | `0`, source `default` (the listener's 7 was dropped) |
| `agent` profile (`rotari_start_run`) | the listener's | `7`, source `environment` |

The same listener environment produces three different runs. The variable
the user set in the shell they are looking at is never used.

### Where it happens

- `startRunForMCP` in [mcp.go](../../cmd/rotari/mcp.go) loads config from
  `request.CWD`. It then reads `ROTARI_RUN_*_CONCURRENCY` from the process
  environment through `configuredRunLimits`
  ([run_limits.go](../../cmd/rotari/run_limits.go)) and calls
  `startSupervisor(paths)` without the masterdir.
- `startSupervisorProcess` in [server.go](../../cmd/rotari/server.go) starts
  `__server`, which inherits the environment. The supervisor
  (`cmdServerProcess`), and through it `runregistry`, `basedirregistry`, the
  global level in `limits.locate`, and `notificationlog`, call
  `state.ResolveMasterDir("")`. So does `startThenRun` (`smoke --then-run`),
  which starts another supervisor from the supervisor.
- In [write.go](../../internal/mcp/write.go), the agent profile's run request
  hardcodes `EnvMode: model.EnvModeAll`.
- `mcpCLIEnvironment` in [mcp.go](../../cmd/rotari/mcp.go) sets
  `ROTARI_MASTERDIR` and drops only variables marked Job or Array. That
  includes dual-role defaults such as `ROTARI_RUN_LOCAL_CONCURRENCY`,
  `ROTARI_RUN_BATCH_CONCURRENCY`, `ROTARI_BASEDIR`, and
  `ROTARI_EXECUTOR_OPTIONS`. It keeps every other variable, such as
  `ROTARI_RUN_SLURM_OPTIONS` and `ROTARI_WATCH_DIR`.
- `projectrun.PrepareJobEnvironments`
  ([execute.go](../../internal/projectrun/execute.go)) copies `os.Environ()`
  under `ALL`. `run.PrepareJobEnvironments`
  ([environment.go](../../internal/run/environment.go)) applies the
  precedence: rotari metadata > job `--env` > caller.
- `run --env ALL|NONE` is `CommandLineOnly`
  ([cli_spec.go](../../cmd/rotari/cli_spec.go)). Under `NONE`, jobs get
  `PATH=/usr/local/bin:/usr/bin:/bin`
  ([local.go](../../internal/executor/local.go),
  [wrapper.go](../../internal/executor/wrapper.go)) and no `HOME` or `USER`.

## Principles

1. **One MCP server serves one masterdir, fixed when it starts.** Every
   process it starts, and every in-process reader, uses that directory.
   Choosing another masterdir means contacting another listener
   (`rotari mcp --masterdir B --call …`). It is not a per-request input.
2. **A run's settings come from inputs a reader can see:** tool arguments and
   the config files of `cwd`, the basedir, and the project. They do not come
   from the listener's process environment.
3. **Share run defaults, not implicit job selection.** The CLI and both MCP
   profiles resolve execution settings from the same config for `cwd`.
   The agent profile takes selection filters only from tool inputs (A2).
   A change to the resolved run options invalidates its preview (A3).
4. **The job environment is declared or visible.** `[environment]` requires
   `mode` for every launcher. Only when the section is absent do runs
   default to the shell's environment (`ALL`) for CLI or `NONE` for MCP.
5. **Never silent.** Preview, dry run, and start say which environment the
   jobs get, and warn when a setting or variable is not used.

## Scope

- **Part 1:** the masterdir propagation bug.
- **Part 2A:** MCP stops reading command defaults from the listener's
  environment.
- **Part 2B:** the agent profile applies the run settings of `cwd`'s config,
  as `rotari run` there does.
- **Part 3A:** say, and record, where a run's job environment comes from.
- **Part 3B:** a declared run environment, `[environment]`, for every
  launcher. MCP-started runs default to `NONE`.

## Non-goals

- **Forwarding the caller's environment with `--call` (option C, rejected).**
  - It would carry `SLURM_*`, the `ROTARI_*` variables of an enclosing job,
    and a `PATH` that is only valid on the caller's host.
  - A stdio client has no caller shell to forward.
  - It would make every call's run depend on an environment that nothing
    records.
- **Choosing a masterdir per request** inside one listener.
- **Setup or activation scripts** (such as `source venv/bin/activate`) run
  before each job. These may be reconsidered after 3B.
- **Notification commands and the Web terminal**, which inherit their
  process's environment ([ISSUES.md](../ISSUES.md) entries of 2026-12-16 and
  2026-11-09).
- **The other v0.1.38 review findings.** The `resubmit` advice, an explicit
  `0` dropped by MCP CLI-profile concurrency inputs, and the array-task wait
  reason have their own fixes.

## Part 1: One masterdir per MCP server (bug fix)

**D1. How to make the resolved masterdir authoritative.**

- **(a)** `rotari mcp` resolves the masterdir once. It sets `ROTARI_MASTERDIR`
  explicitly in the environment of every child process it starts, and in its
  own environment at that single point so that in-process callers of
  `ResolveMasterDir("")` agree. This covers:
  - the agent profile's supervisor and preview;
  - the `cli` subprocess (already done);
  - `smoke --then-run`, through the supervisor.
- **(b)** Thread the masterdir as a parameter through every caller of
  `ResolveMasterDir("")`, about 15 call sites. This is a larger change and
  still has to reach `__server`.
- **(c)** Add only a `__server --masterdir` flag. This fixes the supervisor
  but not the agent profile's in-process preview, which reads the global
  concurrency level through `limits.locate`.

Recommendation: (a). Also change `serverinternal.Start` /
`startSupervisorProcess` to set the child's `ROTARI_MASTERDIR` from the
resolved value instead of relying on inheritance. Part 3B can then change
the job environment without affecting the supervisor's identity. This is
not a user-visible change for the CLI, because the value is the same one it
already resolves.

Also check the sibling commands that take `--masterdir` (`info`, `gc`,
`basedirs`, `projects`, `runs`, `notifications`, `usage`, `server`, `jobs`)
for in-process readers that ignore the flag. Fix those that disagree, and
record the others in [ISSUES.md](../ISSUES.md) if they are out of scope.

Tests (bug-fix workflow: write the reproducer first and see it fail):

- A conformance case in
  [mcp_concurrency_limits_test.go](../../conformance/03-interfaces/mcp_concurrency_limits_test.go):
  - The listener is started with `--masterdir A`, and `ROTARI_MASTERDIR`
    unset or set to `B`.
  - A global total of 1 is configured, and a CLI run under A holds the
    slot.
  - The agent-profile run must wait.
  - `rotari runs --masterdir A` lists the run, and B has no supervisor
    record.
- A `smoke` with `then_run` case through the same listener.
- Contract: add the masterdir rule to the MCP listener contract (a new
  MCP-NN or an extension of MCP-12; decide when writing). Update RUN-38's
  note.

## Part 2: Run settings come from config and tool arguments

### Part 2A: MCP does not read command defaults from its environment

**D2. Which listener-environment variables MCP honors.**

- **(a)** Today's behavior. The `cli` profile keeps every variable not
  marked Job or Array; the agent profile reads only
  `ROTARI_RUN_*_CONCURRENCY`. The trial above shows the result.
- **(b)** Neither profile reads command-default variables from the listener.
  Both use only the config of `cwd`, the basedir, and the project, plus tool
  arguments. A short list of server-level variables stays: `ROTARI_MASTERDIR`
  (as resolved), `ROTARI_ACTOR`, and `ROTARI_PRIVATE_STATE`; decide each of
  `ROTARI_WEBHOOK_URL` and `ROTARI_UPDATE_CHECK_URL`. Non-rotari variables
  that locate the user's own config (`HOME`, `XDG_CONFIG_HOME`) are
  server-level.
- **(c)** Make the listener's environment fully authoritative. The `cli`
  profile keeps dual-role defaults too (fixing ISSUES "MCP still drops
  `ROTARI_BASEDIR` and `ROTARI_EXECUTOR_OPTIONS`"), and the agent profile
  reads every `ROTARI_RUN_*`. This is consistent, but it contradicts
  principle 2.

Decided (b) by the user on 2026-12-18 (Q1). It reverses D4 of
[MCP tool arguments](../2026-12-15-mcp-tool-arguments/plan.md) ("drop only
job-context variables, keep user defaults").

Mechanism and details:

- Give each entry of `environmentDefinitions`
  ([environment.go](../../cmd/rotari/environment.go)) an explicit server-level
  attribute, instead of deriving MCP behavior from the Job and Array marks.
- `mcpCLIEnvironment` drops every `ROTARI_*` variable that is not
  server-level.
- `startRunForMCP` reads the run limits with an empty environment lookup.
- Do not drop the user's settings silently:
  - When the listener's environment sets a variable that MCP now ignores,
    the listener prints one line at startup.
  - Each run-starting tool result includes a warning that names the
    variable and the config key to use instead, for example
    "`ROTARI_RUN_SLURM_OPTIONS` is set in the MCP server's environment and
    is not used; set `[run] slurm-options` in config".
- [ENVIRONMENT_VARIABLES.md](../../docs/ENVIRONMENT_VARIABLES.md) is
  generated from `rotari schema --json`. If the new attribute is shown there
  (as an "MCP" column), the schema golden and the generated table change
  together.

Affected:

- Contracts: MCP-11 (rewrite the environment sentences); RUN-38's note ("…
  and the MCP server's environment").
- Docs: [MCP.md](../../docs/MCP.md) (the listener environment paragraph and
  the agent-profile concurrency paragraph).
- Tests: `TestMCPCLIEnvironmentKeepsUserDefaults` and
  `TestMCPCLIEnvironmentDropsOnlyJobContextVariables` are replaced by one
  table test of the classification. Update the environment part of
  `TestMCPAgentRunsHonorConcurrencyLimits`.
- [ISSUES.md](../ISSUES.md): resolve the "dual-role" entry. It becomes
  moot, because both are dropped and both are documented as config-only for
  MCP.
- Release note: a breaking change for users who set run defaults in an MCP
  client config.

### Part 2B: The agent profile applies the run settings of `cwd`'s config

The user included this fix in the plan on 2026-12-18 (Q2). The `cli` profile
already runs `rotari run` in `cwd`. The agent profile will use the same
config defaults for execution, but not for job selection (A2). The CLI can
override defaults with environment variables and flags; MCP uses tool
arguments, not the server's command-default variables.

Why the agent profile ignores these settings today (traced for Q2 on
2026-12-18). This is a gap in the implementation, not a design decision:

- `rotari run` resolves each option in its own process. The flag helpers in
  [cli_spec.go](../../cmd/rotari/cli_spec.go) (`cliInt`, `cliBool`,
  `cliString`) take the flag, then the environment, then the config that
  [config.go](../../cmd/rotari/config.go) loaded once from the process's
  working directory. `runJobs` in
  [run_command.go](../../cmd/rotari/run_command.go) copies the results
  (`Retry`, `Executor`, `ExecutorOptions`, `ExecutorSettings`, `WatchDirs`,
  `ExpectWritten`, `PartialArray`, `EnvMode`) into the supervisor's request.
- The agent profile builds the request in
  [write.go](../../internal/mcp/write.go), outside that machinery, because
  one MCP process serves requests with different `cwd`s. It sets only the
  run name, note, `EnvModeAll`, `cwd`, the tool's `watch_dirs`, the
  selection, and smoke; `runPlanRequest` fixes `PartialArray: true`.
- `startRunForMCP` in [mcp.go](../../cmd/rotari/mcp.go) loads the config
  layers of `cwd` into `FileConfig`, but reads only the concurrency keys from
  it (`configuredRunLimits`, added by
  [shared concurrency limits](../2026-12-17-shared-concurrency-limits/plan.md)).
  The supervisor uses `FileConfig` to record the run's config snapshot and to
  load limits; it does not derive other settings from it.
- [MCP agent interface](../2026-10-02-mcp-agent-interface/plan.md) added
  `rotari_start_run` as a constrained start, with no decision about `[run]`
  config.
- Three descriptions should be corrected together with this gap, or sooner:
  - The tool's `cwd` input in [write.go](../../internal/mcp/write.go) says
    "its workspace config applies", but only the concurrency keys do.
  - MCP-16 in [contracts/README.md](../../contracts/README.md) says the run
    is planned and started from `cwd` "(its workspace config and job
    directory)".
  - [MCP.md](../../docs/MCP.md) says "A started run uses `rotari run`'s
    defaults". That holds for built-in defaults, but reads as if configured
    defaults applied too.

A trial on 2026-12-18 (temporary directories, binary from `main`) put
`[run] retry = 2` in a workspace `.rotari.toml` and ran the same failing job
both ways from that directory. `rotari run` made 3 attempts. `rotari_start_run`
with that `cwd` made 1, although its `configs/config.toml` recorded
`retry = 2` and `context.json` listed the same workspace config source.

**D3. Which settings the agent profile takes from config.**

The options of `rotari run` (or `rotari retry` for a retry) that config can
set, read with the CLI's section rules, and tool inputs over config:

| Options | Agent profile after 2B |
| --- | --- |
| `retry` | from config |
| `executor`, `executor-option` | from config |
| `<kind>-options`, `<kind>-submit-interval`, `<kind>-submit-retry-limit` (`ssh`, `slurm`, `pbs`, `lsf`, `sge`) | from config |
| the concurrency keys and `[concurrency.run]` | from config (already, RUN-38) |
| `expect-written` | from config |
| `partial-array` | from config, `true` by default (today always `true`) |
| `watch-dir`, `run-name` | the tool's `watch_dirs` / `run_name` when given, otherwise config |
| the selection: `failed`, `unfinished`, `success`, `job-id`, `job-name`, `stage`, `matrix`, `filter-*`, `run-id` | not from config. The agent profile selects only through tool inputs, which preview shows. When config sets one, preview and start warn that it is not used. |
| `actor` | the MCP server's actor. When config sets one, preview and start warn. |
| `async`, `quiet`, `disconnect-action` | do not apply: an MCP-started run is always detached and has no terminal |

Command-line-only options (`retry-on`, `no-retry-on`, `match-by`, `env`,
`note`, `to-project`, and the smoke options) cannot come from config, so
nothing changes for them. 3B covers the job environment.

**Mechanism.**

- One resolver in `cmd/rotari` generalizes `configuredRunLimits`
  ([run_limits.go](../../cmd/rotari/run_limits.go)). From config layers, a
  command (`run` or `retry`), and an environment lookup, it returns the
  config-backed run options and where each came from. It reads each option
  with `configSettingIn`, as `configuredRunLimits` does.
  - `rotari run` / `retry` take their defaults from it, with the process's
    environment, and then apply explicit flags. One function then defines
    the key names, parsing, and section precedence for both interfaces.
  - `startRunForMCP` and the agent profile's preview call it with the config
    layers of `cwd` and an empty lookup (2A).
- `internal/mcp` gets the resolver as an option function supplied by
  `cmd/rotari`, as it gets `StartRun`. Preview needs it too: `partial-array`
  changes the plan, and the agent should see the options before starting.
- Preview and start report the resolved options and their sources. Include
  the resolved options in the agent preview's `revision` (A3). At start,
  resolve them again and check `if_revision` before launching anything.
  If an option changed, reject the stale preview and require a new one,
  even if the selected jobs are unchanged.
- Correct the three descriptions listed above.

Affected:

- Contracts: extend MCP-16 (an agent-profile run applies `cwd`'s run
  config as `rotari run` there would), or add a new MCP-NN. Conformance: one
  table test through the agent profile, with a CLI row for comparison, for
  `retry` (attempt count), executor options (reaching the fake scheduler),
  `expect-written` (the warning), and `partial-array = false`.
- Conformance (A2): with jobs in two stages and `stage` set in config,
  verify that agent preview and start both warn and neither narrows the
  selection to the configured stage.
- Conformance (A3): change `[run] retry` after preview without changing the
  queue. Starting with the old revision must create no run; a fresh preview
  must allow a start with the new retry count.
- Unit: check parity between the CLI and agent profile for the execution
  settings they share, not the exceptions in the table.
- Docs: [MCP.md](../../docs/MCP.md) (the agent profile and its concurrency
  paragraph), the agent guide if it describes start defaults.
- [ISSUES.md](../ISSUES.md): resolve "Runs started by the MCP `agent`
  profile ignore most `[run]` settings".
- Release note: agent-profile runs now retry, use executor options, and so
  on, as configured. Users whose config was silently ignored will see
  different runs.

## Part 3A: Say where the job environment comes from (compatible)

- **Preview and start in both MCP profiles.** Each returns an `environment`
  object (`mode`, whether it was declared, and the passed and set names once
  3B exists) and one text line. The `cli` profile adds both in the MCP
  layer, after the CLI's output.
  - Until 3B, the mode is `ALL` and the line reads, for example: "Jobs
    receive the environment of the `rotari mcp` process (pid P on host H,
    started T), not your shell's." If 3B is not in the same release, the
    line also says that MCP runs will default to `NONE` and how to keep
    `ALL`.
  - After 3B, with no `[environment]` declared, it reads, for example:
    "Jobs receive only `PATH=/usr/local/bin:/usr/bin:/bin`, their own
    `env`, and rotari's variables. Set `mode` in `[environment]` in the
    workspace config before adding `pass` or `set`." It is a warning, not
    just a line of output.
- **Recording.** For every run, `context.json` records the environment
  `mode` and where it came from: declared (with the config path), the
  `--env` flag, or the launcher's default. `started_by` already
  distinguishes MCP. With 3B it also records the passed and set names. It
  never records values taken from the starting process.
- Fix [MCP.md](../../docs/MCP.md)'s sentence "its jobs run in the working
  directory and with the environment of the `rotari mcp` process". It has
  been wrong about the working directory since MCP-16.

Affected: [MCP.md](../../docs/MCP.md), [CONCEPTS.md](../../docs/CONCEPTS.md)
(where MCP fits the "Workflow and execution environment" principle), the
agent guide ([agent_guide.md](../../cmd/rotari/assets/agent_guide.md)), the
MCP tool output schemas, and a conformance assertion in the existing
MCP-16 test. Add a release note.

## Part 3B: Declare the run environment in config

The goal: a project or workspace says which environment its jobs get, and
that holds whoever starts the run.

It applies to every run start:

- `rotari run` / `retry`, including `--smoke` and the run `--then-run`
  starts;
- the agent profile's `rotari_start_run`, including its `retry` / `run_id`
  and `smoke` forms and the run a smoke's `then_run` starts;
- the `cli` profile's `rotari_run` and `rotari_retry`;
- the Python client, through the CLI.

The Web UI starts no runs.

**D4. Where the declaration lives.**

Decided by the user on 2026-12-18 (Q3): a dedicated `[environment]` section
for every launcher, with the keys `mode`, `pass`, and `set`. An MCP-only
table (`[mcp-job-environment]`) was considered and not adopted.

- Like `[smoke]`, it is not a command's defaults, so it has no `ROTARI_*`
  variable that would again depend on the starting process.
- Not `[run]` keys: every `[run]` option gets a `ROTARI_RUN_*` variable
  unless marked otherwise.
- Not only `[add] env`, which exists today: its values are baked into each
  job at add time, in the fingerprint and export. It cannot name variables
  to pass, and it does not change already-queued jobs.

**D5. Semantics.** Sketch:

```toml
[environment]
mode = "NONE"                   # required: "ALL" or "NONE"
pass = ["HOME", "USER", "LANG"] # under NONE: taken from the process that starts the run
set = { PATH = "/work/.venv/bin:/usr/bin:/bin", HF_HOME = "/data/hf" }
```

- **Read from** the same config layers as the rest of the run's config: the
  CLI's working directory, or the request's `cwd` for MCP.
- **`mode` (required, A1):**
  - If the merged config contains `[environment]`, it must specify `mode`
    as `ALL` or `NONE`. An empty section or one with only `pass` or `set`
    and no inherited `mode` is invalid. Dry run, preview, and start must
    report a configuration error naming `environment.mode`, not fall back
    to a launcher default. Only an absent section uses D6.
  - Validate the declaration before applying an explicit `--env` override
    on `rotari run` or `rotari retry`. MCP has no per-call override (D7).
  - `run --dry-run`, MCP preview, and start show the effective mode and
    whether it was declared, given with `--env`, or a default.
- **`pass`:** under `NONE`, the names taken from the process that starts the
  run: the shell for `rotari run`, the MCP server for MCP. A passed name that
  is not set there gets a warning. Under `ALL`, preview and dry run say that
  `pass` is not needed.
- **`set`:** values are literal; `~` and `$VAR` are not expanded (decided by
  the user on 2026-12-18, Q5). Write absolute paths. Under `ALL`, `set` also
  overrides the shell's values. For example, `set PATH` replaces the `PATH`
  of a virtual environment activated in the shell. Document this in
  [CONFIGURATION.md](../../docs/CONFIGURATION.md).
- **Precedence:** rotari metadata > `--smoke-env` / `[smoke] env` > the job's
  `--env` > `set` > passed values (or, under `ALL`, the starting process's
  environment) > the standard `PATH` under `NONE`.
- **Layers:** the usual order (global → workspace → basedir → project).
  `set` merges key by key, with the nearest layer winning. `pass`, a list, is
  replaced by the nearest layer, as other list keys are. A declaration in the
  global config applies to every run of that user; `rotari config` shows
  where it came from.
- **Mechanism:**
  - The resolver of 2B also reads `[environment]` and returns the effective
    mode, the `pass` names, and `set`. Include these settings in the agent
    preview's revision (A3), without exposing variable values in the output.
    - `rotari run` calls it for its own config.
    - `startRunForMCP` calls it for the config of `cwd`.
    - The `cli` profile's subprocess is `rotari run`. It knows MCP started it
      from `ROTARI_INTERNAL_STARTED_BY=mcp`
      ([run_command.go](../../cmd/rotari/run_command.go)), which selects the
      `NONE` default.
  - The supervisor's request carries the result, and
    `PrepareJobEnvironments` applies it. `pass` values come from the
    supervisor's environment, which it inherits from the process that
    started the run: the shell's `rotari run`, or the MCP server minus what
    2A drops.
  - `pass` and `set` values become explicit job variables. They travel
    through each executor's existing explicit-variable path under `NONE`
    (local, SSH, Slurm, PBS, LSF, SGE); verify each, as RUN-3's note
    requires.
- **Recording:** the run's config snapshot already holds the file config,
  including `set` values. `context.json` lists the passed and set names
  (3A). Neither is part of the job fingerprint, the same as the caller's
  environment today.
- **Retry:** a retry is a new run that reads the declaration at its start.
  Without `[environment]`, a shell `rotari retry` of an MCP-started run
  defaults to `ALL`. Carried jobs are unaffected. Check what `resubmit` reuses.
- **Secrets:** document that, like `ALL`, this is not secret management.
  `set` values are in config files and the run's snapshot. Check whether
  `export`, `show --json`, MCP results, and the Web UI show the snapshot, and
  redact `set` values there if any of them expose them.

**D6. Defaults when `[environment]` is absent.**

Decided by the user on 2026-12-18 (Q4): `NONE` for MCP-started runs. A run
started from a shell keeps `ALL`. Keeping `ALL` for MCP, and refusing to
start an MCP run until `[environment]` is declared, were not adopted.

Consequences:

- For MCP it is a breaking change. Without `[environment]`, MCP-started
  jobs get the same environment as `rotari run --env=NONE`:
  `PATH=/usr/local/bin:/usr/bin:/bin`, their own `env`, and rotari's
  `ROTARI_*` variables. There is no `HOME`, `USER`, virtual environment, or
  module setup, so `python` is the system interpreter, and tools that need
  `HOME` (pip and git configuration, `~` paths) behave differently.
- Preview and start warn when nothing is declared (3A). The warning says how
  to declare an environment and how to keep the previous behavior
  (`[environment] mode = "ALL"`). Declaring `ALL` changes nothing for runs
  started from a shell, whose default is already `ALL`.
- The agent guide tells agents to read the preview's environment before
  starting, and to ask the user to declare one rather than editing config
  themselves.
- The release note marks it as breaking and gives the one-line way back.

**D7. A per-call `env_mode` input on the MCP run tools?**

Recommendation: no. A per-call input would let each call differ again; the
declaration is the interface. The `cli` profile's `rotari_run` has no such
input today ([cli.go](../../internal/mcp/cli.go)), so nothing is removed.

**D8. New `run` flags (`--pass-env`, `--set-env`)?**

Recommendation: not in this plan; config only. `--env` stays the command
line's override of `mode`. If the flags are added later, avoid confusion
with the planned [`change --set-env`](../2026-12-18-change-set-env/plan.md),
which edits a job's own `--env`.

Affected:

- `rotari config` (the section and its listing), `run --dry-run`, MCP preview
  and start, and the `cli` profile's `rotari_run` with `dry_run` (the
  effective mode and the passed and set names).
- Docs: [CONFIGURATION.md](../../docs/CONFIGURATION.md) (the new section),
  [CONCEPTS.md](../../docs/CONCEPTS.md) ("Workflow and execution
  environment": the shell's environment unless declared, and `NONE` for MCP),
  [EXECUTORS.md](../../docs/EXECUTORS.md) (the `ALL`/`NONE` table),
  [RUNNING.md](../../docs/RUNNING.md) (its `--env=NONE` sentence),
  [MCP.md](../../docs/MCP.md), the agent guide, and
  [ARCHITECTURE.md](../../docs/ARCHITECTURE.md) if the environment flow
  moves.
- Contracts: extend RUN-3 or add a new RUN-NN for the declaration, and add
  an MCP-NN for the `NONE` default. One table conformance test across
  launchers (CLI, `cli` profile, agent profile) × (nothing declared, `NONE`
  with `pass` and `set`, `ALL` with `set`, missing `mode` in a present
  section). For the last case, assert a configuration error and no run,
  even with CLI `--env`. Also test that a lower layer can supply `mode`
  while a higher one adds `set`. The Python client goes through the CLI,
  so a unit test is enough there.
- Release note: a new `[environment]` section, and a breaking default for
  MCP.

## Order

1. Part 1. It is a bug fix and needs no decision.
2. Part 2A.
3. Part 2B. It introduces the shared resolver.
4. Part 3A. It is compatible and makes the current behavior visible.
5. Part 3B, extending the resolver. The declaration and the MCP `NONE`
   default land in the same commit, so no release defaults to `NONE`
   without a way to declare.

Each part is its own commit with its own documentation and release note.

## Validation (each part)

- The new and changed tests with `-v`, then the affected packages
  (`cmd/rotari`, `internal/mcp`, `internal/projectrun`, `internal/run`,
  `internal/executor`).
- `go test ./conformance`.
- Contract IDs, the status table in
  [contracts/README.md](../../contracts/README.md), and the notes' test
  links stay in sync.
- `python3 scripts/release_notes.py check`.
- Pre-commit on the changed files, then `scripts/check.sh`.
- If flags or schema change: the CLI reference and schema goldens, and
  `pairInventory` in
  [flag_pairs_test.go](../../conformance/03-interfaces/flag_pairs_test.go).
- For 2B: test shared execution defaults, selection warnings (A2), and
  rejection of stale previews (A3).
- For 3A and 3B: a headless agent trial. The agent starts a run from a shell
  whose environment differs from the listener's and must be able to tell
  which environment the jobs received.

## Decisions

Answered on 2026-12-18:

- **Q1 (D2):** yes. MCP stops reading command defaults from its own
  environment, and warns about the ones it ignores.
- **Q2 (D3):** do it in this plan, as Part 2B. The cause, an implementation
  gap, is under Part 2B.
- **Q3 (D4):** a general `[environment]` section for every launcher, with
  `mode` / `pass` / `set`.
- **Q4 (D6):** without `[environment]`, default to `NONE` for MCP-started
  runs and `ALL` for CLI runs.
- **Q5 (D5):** `set` values are literal.
- **A1 (D5, D6):** `[environment]` is optional, but `mode` is mandatory
  when the section is present in the merged config.
- **A2 (D3):** the agent profile does not take the job selection (`stage`,
  `job-name`, the result filters, and so on) from config, and warns when
  config sets one. Its selection is what the tool inputs and preview show.
- **A3 (D3):** the agent preview's `revision` covers the resolved run
  options. If they change, start fails until the agent previews again.

## Related

- [Resident MCP server](../2026-12-15-mcp-listen/plan.md):
  - Finding 5 and D6, where jobs inherit the server's environment.
  - Risks, where a run-level environment was "deferred until an agent needs
    it". 3B is that deferred item.
- [MCP tool arguments](../2026-12-15-mcp-tool-arguments/plan.md): D4, which
  Part 2A reverses.
- [Shared concurrency limits](../2026-12-17-shared-concurrency-limits/plan.md):
  RUN-38 and the agent profile's limits.
- [`change --set-env`](../2026-12-18-change-set-env/plan.md) and
  [MCP change](../2026-12-18-mcp-change/plan.md): job-level environment
  edits.
- [Environment drift warning](../2026-12-13-environment-drift-warning/plan.md):
  CLI-35, about a job's own `--env`.
- The MCP command-default and `[run]` entries in [ISSUES.md](../ISSUES.md)
  were retired by 2A and 2B. Separate issues outside this plan include:
  - an inherited `ROTARI_WATCHED_DIRS` on ordinary CLI runs;
  - notification commands inherit job-scoped `ROTARI_*` variables;
  - the Web terminal inherits `rotari web`'s environment.
