# Plan: Notification Delivery as One Internal Package

Created: 2026-12-15
Status: done. Implemented 2026-12-15 (all phases); see [work-log.md](work-log.md).
D1, D2, D2b, and D4 were decided by the user on 2026-12-15; D3 is merged
into D2b. Deviations and choices made while implementing are under
"Implementation notes" below.

## Problem

Notification delivery lives in `cmd/rotari` (`notify_command.go`,
`webhook_batch.go`, `coordinator_stop.go`), yet the coordinator, every CLI
reader, MCP, and the Web watcher depend on it. Since the run-end command
(NOT-8) this has produced four bugs recorded in [ISSUES.md](../ISSUES.md):

- read-only commands (`show`, `jobs`, …) run an interrupted run's command
  synchronously, up to its timeout;
- the command can run once per masterdir log, not once;
- argv leaks through the run's config snapshot, `/api/config?run_id=`, and a
  0644 log, and the command inherits `ROTARI_WEB_AUTH_TOKEN`;
- delivery warnings reach no one (the older item).

The rule for keeping/replacing/removing argv on a Web save is in
`webui.saveWebNotificationConfig`, not in `internal/notification`.

## Decisions to confirm

- **D1. `internal/notifydelivery`** owns: which settings apply to a run
  (snapshot vs current), the once-only record, Webhook batching, and running
  the command, with a context every caller bounds.
- **D2. A reader that finds an interrupted run still delivers, without
  waiting.** It records the interruption and starts delivery detached (a
  short-lived `rotari __notify` child), never waiting on it.
  **Decided 2026-12-15 by the user:** leaving delivery to the Web watcher or
  the next coordinator ("readers only record") is rejected. The run-end
  command exists so that an AI agent notices a run ended, and agents do not
  start `rotari web`; a CLI or MCP reader is often the only process that
  sees the interruption. **Decided 2026-12-15 by the user: (a)**, detached at
  once, not "wait a few seconds, then detach" (c). The child records its
  failure in the run's journal
  ([supervisor diagnostics](../2026-12-15-supervisor-diagnostics/plan.md)).
- **D2b. Detection through a coordinator list in the masterdir.**
  **Decided 2026-12-15 by the user.** Replaces today's per-project
  inspection by readers (NOT-4) and the earlier ideas recorded under
  "History of D2b" below.
  - **Registration.** A coordinator writes
    `<masterdir>/coordinators/<run-id>.json` (basedir, project, run ID, host,
    PID namespace, PID and start time) when its run is accepted, keeps
    rewriting the run's `heartbeat.json` every 30 s as now, and removes the
    entry when it finishes normally. The masterdir is the starting user's,
    so a colleague's command never sees, or runs a command for, another
    user's run.
  - **Who checks.** Every `rotari` command a person or agent runs reads the
    list at start, and the MCP server (stdio and `--listen` alike) and
    `rotari web` check it on a 30 s timer. No distinction is made by who
    started a run; MCP checks every listed coordinator, not only its own.
  - **Who does not.** Internal commands (`__server`, `__notify`, the log
    helper the local wrapper runs, and other `__*`), any command running
    inside a rotari job (detected by the variables the wrapper sets, such as
    `ROTARI_RUN_DIR`: this covers `rotari` called from array tasks), shell
    completion, `--help`, and `--version`.
  - **Rate limit.** A per-host stamp file in the masterdir records the last
    check; a command skips the check when it ran within the last 30 s (the
    heartbeat interval). Loops of `add`, an agent polling `show` every few
    seconds, and parallel invocations then cost one `stat` each. Measured
    2026-12-15: a `stat` on the NFS masterdir took about 3 µs with the
    attribute cache warm, against about 87 file syscalls and 10 ms for an
    `add` on an almost empty basedir. The stamp is rewritten by write and
    rename without a lock (last writer wins), so parallel commands never wait
    on each other for it.
  - **Judgement.** The heartbeat only triggers a look; the verdict follows
    the existing rules:
    - same host and PID namespace: the PID and start time settle death; the
      run's project is then inspected (SAFE-1 classification) and
      `run.interrupted` delivered;
    - another host: death cannot be settled. After the heartbeat has stayed
      unchanged for NOT-7's 6 minutes, deliver `run.unresponsive`; when it
      moves again, deliver `run.responsive`. Measure "unchanged" by the
      reader's own clock, not the heartbeat's: the entry records, per host,
      when that host first saw the current heartbeat value, so later
      commands on the same host compare against it and no clock is compared
      across hosts.
  - **Delivery** is detached (D2). The message for `run.unresponsive` says
    death is not established and how to check (`squeue -j ALLOCATION`,
    `ssh HOST ps -p PID`), and the agent guide says not to `unlock` or
    resubmit on `unresponsive` alone; a false report (NFS stall, clock skew,
    a suspended allocation) must not lead to running jobs twice.
  - **Once-only, per occurrence.** A run can go unresponsive, recover, go
    unresponsive again, and then be found dead. Each (run, event kind,
    occurrence) is claimed once with an `O_EXCL` file beside the entry; the
    entry is removed only after `run.interrupted` or the run's normal end.
    This replaces the masterdir notification log's `AppendOnce` for these
    events, so double delivery across masterdirs (the ISSUES item) goes
    away.
  - **Errors.** A list or heartbeat that cannot be read (masterdir and
    basedir are often on different filesystems) is warned about on stderr,
    once per cause per rate-limit window, never on `--json` stdout, and never
    silently skipped.
  - **Compatibility.** Coordinators started before this change have no entry
    and are not watched; they keep today's reader detection until they end.
  - The per-project interruption inspection that `jobs`, `runs`, and
    `projects` do today (including `jobs` inspecting every project; see
    ISSUES) is removed; `show` and the other views still display an
    interrupted run from its project state.

  **History of D2b (2026-12-15).** (1) "Only `wait`/`run` deliver;
  `show`/`jobs` only display" was withdrawn: it assumed the observer is the
  recipient, but agents poll with `show`/`jobs` and the recipient is often
  someone else. (2) "The MCP server watches only the runs it started, listed
  in `<masterdir>/mcp-watch/`" was decided and then superseded by the
  coordinator list, which covers CLI- and MCP-started runs at the same cost.

- **D3** (once per basedir via the notification log) is merged into D2b's
  per-occurrence claims beside the coordinator entry.
- **D4. Secrets.** The run snapshot stores `notifications.toml` with argv
  and Webhook URL redacted (or not at all); the command log records the
  program name only; the command gets a cleaned environment without
  `ROTARI_WEB_AUTH_TOKEN`. The Web save rule moves into
  `internal/notification`. Cap `timeout` (for example 10 minutes), reject NUL
  in argv, and bound `notify-command.log`.
- Delivery warnings go to the run's journal as in
  [supervisor diagnostics](../2026-12-15-supervisor-diagnostics/plan.md).

## Phases

1. Move code without behavior change; tests stay green.
2. D2 detached delivery; test that `show` returns while a slow command runs.
3. D2b coordinator list: registration and removal, the checking rule and
   its exclusions and rate limit, same-host verdicts, other-host
   unresponsive/responsive with per-host observation, per-occurrence claims.
   Conformance: kill a coordinator started by CLI `run --async` and by MCP
   (stdio and `--listen`); deliver once with several checkers and after a
   checker restart; a fake other-host entry goes unresponsive and responsive;
   `rotari` inside a job and a loop of commands do not check.
4. D4; extend `TestWebSetsButNeverRevealsTheNotificationCommand` to the run
   snapshot and static export.
5. NOT-4/NOT-8 contract text, `docs/NOTIFICATIONS.md`, `docs/SECURITY.md`.

## Implementation notes (2026-12-15)

- **D1** as decided: `internal/notifydelivery` holds the batching
  `Manager`, `LoadRunSettings`, the Webhook encoders and `SendWebhook`,
  `RunCommand`, `DeliverInterrupted`, detached delivery, and `Warn`. The
  coordinator list and its checker are detection, so they live in
  `internal/runwatch` (`List`, `Checker`, `StopInterrupted`), which hands
  delivery to a callback.
- **Registration hook.** No change to `projectrun/lifecycle.go` was needed:
  the existing `Runner.RegisterRun` callback (cmd/rotari `registerRun`) also
  lists the coordinator, `UnregisterRun` takes it off, and the
  `RunFinished` callback removes the entry once the run is finalized. A new
  `Runner.ListsCoordinator` field makes `WriteContext` record
  `coordinator.listed` in the run context, which is how readers tell a run
  that older coordinators started (not listed, still served by the
  per-project pass) from a listed one.
- **Per-host observation.** The decision put "per host, when that host first
  saw the current heartbeat value" in the entry. It is kept beside the entry
  instead, one file per host in `<run-id>.d/seen-<host hash>.json`, written
  by write and rename: hosts rewriting one shared entry would lose each
  other's records, restarting each other's wait. The meaning is unchanged.
- **Claims** are `<run-id>.d/interrupted`, `unresponsive-N`, and
  `responsive-N`; a claim never makes the directory again, so a run that
  left the list stays unreported.
- **Who delivers what.** Checkers record the event in their master
  directory's notification file and start `rotari __notify` for the
  `[command]`; they never send the Webhook, as readers never did. The
  stopping coordinator's SIGTERM path shares the `interrupted` claim
  (`runwatch.StopInterrupted`) and still sends both within its ten-second
  budget. `run.unresponsive` and `run.responsive` now reach `[command]`
  (selected by `run_failure`), not only the inbox.
- **Compatibility.** Unlisted runs keep the per-project pass in `show`,
  `info`, `check`, `lineage`, `wait`, `run`/`retry`, MCP starts, and the Web
  watcher (with detached delivery); `jobs`, `runs`, and `projects` no longer
  inspect projects. The pass can be removed once no older coordinator can
  still be running.
- **Delivery warnings** go through `notifydelivery.Warn`: the run's
  `notify-command.log`, plus `server.log` in the project server (the
  coordinator sets `runNotifications.Warnf = logger.Writef`) or stderr
  elsewhere. Since the integration merge (2026-12-15), `Warn` also appends
  to the run's journal through `state.AppendRunDirWarning` from
  [supervisor diagnostics](../2026-12-15-supervisor-diagnostics/plan.md);
  a run without a journal keeps the warning in `notify-command.log` only
  (`TestWarnJournalsTheWarningOfARunWithAJournal`).
- **D4.** A `timeout` over 10 minutes is a configuration error, not a
  silent clamp (`RunCommand` also clamps, for safety). The private copy is
  `notifications.private.toml` in the run directory, mode 0600; a redacted
  snapshot without it is an error, never the defaults. A Webhook failure is
  reported without its URL, which may hold a token (unasked hardening).
