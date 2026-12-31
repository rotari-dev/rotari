# Plan: Run a Local Command When a Run Ends

Created: 2026-12-13 (before implementation)
Revised: 2026-12-14 — D1–D5 decided as recommended; see "Implemented".
Status: done. Implemented as contract NOT-8; see [work-log.md](work-log.md).

Third of six plans from the 2026-12-13 feedback; the list is in
[scheduler job names](../2026-12-13-scheduler-job-names/plan.md).

## Problem

The user's agent checks the cluster in a session booked every three hours.
A run that ends early leaves its GPUs idle until the next check. The user
asks for one local command to run when a run ends, so the next decision can
start sooner, without external services.

## Findings (verified 2026-12-13 on `main` at `31709dbb`)

- Notifications already have an event model (`internal/notification`):
  `job.finished`, `run.finished`, `run.interrupted`, `run.unresponsive`,
  with per-channel filters (`job_failure`, `job_success`, `run_failure`,
  `run_success`), selectable fields, and `max_jobs`. Settings come from the
  first `notifications.toml` found in the project, the basedir, or the
  global config directory, with no merging between them.
- Channels are `webhook` (HTTP POST, 10 s timeout), `browser`, and
  `terminal`. The webhook would need a listener, which the user rules out.
- The run's coordinator delivers `job.finished` and `run.finished`
  (`runNotificationManager` in `cmd/rotari/webhook_batch.go`, through
  `projectrun.Runner.RunFinished`). It batches the events of a run and
  flushes when the run finishes.
- `run.interrupted` and `run.unresponsive` come from `internal/runwatch`,
  which runs inside `rotari web`. A run whose coordinator died has no
  coordinator left to run a command.
- The Web UI's **Notification config** form edits `notifications.toml`.
- A command can already run when a run ends, with no change:
  `nohup sh -c 'rotari wait RUN_ID; COMMAND' &`, or `rotari wait --any` for
  several runs. It needs a process kept alive on the login node for the
  whole run, and a separate one for each run.

## Options

- **A. A `command` notification channel.** `notifications.toml` gains
  `[command]` with `argv = ["…"]` and the usual event filters. The run's
  coordinator runs it with the event as JSON on stdin. It is set once for
  every run in its scope and reuses the event vocabulary.
- **B. `run --on-end COMMAND`.** Recorded with the run and run by its
  coordinator. Per-run and explicit, but every `run` must repeat it, and
  `retry` must decide whether to inherit it.
- **C. Documentation only.** A recipe using `rotari wait` in
  [docs/NOTIFICATIONS.md](../../docs/NOTIFICATIONS.md) and the guide.

## Decisions (decided 2026-12-13, as recommended)

- **D1. Which option.** Recommended: A, plus C's recipe as the way to react
  to one run without configuration.
- **D2. What the command receives.** Recommended: the webhook's JSON batch
  on stdin, the same document a webhook with `format = "json"` receives. It
  also gets `ROTARI_EVENT`, `ROTARI_PROJECT`, `ROTARI_RUN_ID`,
  `ROTARI_RUN_STATUS`, and `ROTARI_EXIT_CODE` in its environment, so a
  shell one-liner need not parse JSON.
- **D3. How it runs.** Recommended:
  - argv without a shell; `["sh", "-c", "…"]` when a shell is wanted;
  - on the coordinator's host, in the directory `run` was started in;
  - with a time limit (`timeout`, default 5 minutes), after which it is
    killed;
  - stdout and stderr appended to `notify-command.log` in the run's
    directory;
  - a failure, time-out, or missing program is written to that file and
    as a warning where webhook failures go today (the coordinator's stderr,
    `printErrorf` in `webhook_batch.go`; where that ends up is to be checked
    while implementing), and never changes the run's result;
  - the coordinator waits for the command (within its limit) before
    exiting, so the command is not orphaned.
- **D4. Which events.** Recommended: the coordinator's events only, which
  are `run.finished` and, when selected, `job.finished`. The default filter
  is `run_failure` and `run_success`. Interrupted and unresponsive runs are
  out of scope: no coordinator is left to run the command, and running it
  from `rotari web` would make it depend on a Web server being up.
  Documented, with `rotari wait` (which reports an interrupted run) as the
  way to catch those.
- **D5. Who can set the command.** Recommended: only by editing
  `notifications.toml`. The Web UI's **Notification config** shows the
  command but cannot set or change it, and **Generate notification config**
  writes the section commented out. Otherwise anyone who can use a Web
  server with control enabled could make the user's runs execute commands.

## Scope if D1 is A

- `internal/notification`: `CommandSettings` (argv, timeout, channel
  filters), parsing, validation (non-empty argv, positive timeout), and the
  template (commented out).
- `cmd/rotari/webhook_batch.go`: the flush that sends the webhook also runs
  the command for events the command channel includes, independently of the
  webhook, so neither waits on or blocks the other's result.
- Web UI: the notification config page shows the command read-only (D5).
- Docs: [docs/NOTIFICATIONS.md](../../docs/NOTIFICATIONS.md) (the channel,
  its input, its limits, and the `rotari wait` recipe), and a guide line for
  agents.
- Contract: a new row for the command channel (runs once per run end with
  the batch on stdin; failure does not change the run's result; not
  settable from the Web UI).

## Implemented (differences from the decisions above)

- **D3, warnings.** A failure is recorded in `notify-command.log`. The
  warning printed on the coordinator's stderr is seen by no one, because the
  coordinator runs in the background project server, whose stderr is not
  kept; Webhook failures share this, recorded in
  [ISSUES.md](../ISSUES.md).
- **D5, the Web UI** shows neither the command nor its arguments, only
  whether one is set (`command_set`), since the arguments may hold secrets,
  as the Webhook URL may. `Settings.Command` has no JSON form, so a request
  cannot carry one, and a save copies the file's command back in.
- **D5 reversed on 2026-12-15.** At the user's request, the Web UI can now
  set, replace, and remove the command. D5's reason does not hold: a Web
  client with control can already change a queued job's command through
  **Change**, which the next `rotari run` executes, so setting a
  notification command, which likewise runs only for runs started later,
  gives it nothing new. The arguments stay write-only, as the Webhook URL
  is: the Web API carries the section's other settings in `command` and a
  new `argv` only in `command_argv` with `change_command_argv`. See
  [work-log.md](work-log.md).
- **Template.** `rotari config --notifications` and **Generate
  notification config** write the `[command]` section commented out, with
  an example.
- **Fields.** The command channel's default fields are the Webhook's plus
  `finished_at`, `duration`, `total_count`, and `job_id`.

## Validation

- Conformance: a run with a command channel runs the command once when it
  ends, with the JSON batch and variables; a failing and a hanging command
  (short `timeout`) leave the run's result unchanged and are logged; a
  filter excluding success skips a successful run; the Web API refuses to
  save a command.
- Unit tests for parsing and validation.
- `scripts/check.sh` (the TypeScript step needs `tsc`, missing here, if the
  Web UI changes).
