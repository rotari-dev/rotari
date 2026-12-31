# Notifications

<iframe src="https://www.youtube-nocookie.com/embed/LCco7Tl-z3g" title="Know the moment a run ends" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

Rotari supports local in-page and browser desktop notifications and outbound Webhook
notifications. Both channels are configured in `notifications.toml` and use
the same event and field vocabulary, while keeping independent settings.

The Web UI is the easiest way to change these settings. In `rotari web`, open
**Settings** on a project or run page and choose **Notification config**. It
edits both channels' events, fields, `max_jobs`, and Webhook destination, and
the program and settings of [command notifications](#command-notifications),
as a form, and saves to the file that is currently in effect. Selected fields
are listed in the order notifications show them: move one with its up and down
buttons, or choose **Use default order**. A newly checked field is added at the
end, and unselected fields follow in their default order. When no file exists
yet, it offers the global, basedir, and (on a project) project locations to
create one from the template; **Generate notification config** creates or
replaces a template at a chosen location. A saved Webhook URL and a saved
command's program and arguments are never sent back to the browser: the form
only says that one is set, and you can replace or remove it. Saving and
generating need a live server with control enabled (the default); a server
started with `--allow-control=false` and static exports cannot write.

From the command line, generate the file with `rotari config --notifications`
and edit it directly. Rotari uses the first file it finds in the project, the
basedir, then the global config directory; scopes are not merged.

This is deliberately different from ordinary command configuration, which
merges global → cwd workspace → basedir → project files (see
[Configuration](CONFIGURATION.md#configuration-files)). Notifications have no
workspace scope. The selected file replaces all lower-scope notification
settings: omitted fields use notification built-in defaults, not values from
lower files. In particular, a project notification file with no `webhook.url`
does not inherit a global webhook destination. `ROTARI_WEBHOOK_URL` remains an
explicit environment override. Notification snapshots are recorded separately
from a run's merged command configuration.

## Notify, or not, for one run

`rotari run --notify always` (or `rotari retry`) notifies how that run ended
whatever `run_success` and `run_failure` say, on each channel you have set up;
job events stay as the settings say. `--notify never` notifies nothing of that
run or its jobs. `rotari continue` keeps the choice. A bell that is off wins
over `--notify always`.

## Turn notifications off for a project or state directory

In the live Web UI's sidebar, every registered basedir and every project has a
bell. All are on at first. A bell that is off stops the inbox, desktop
notifications, Webhooks, and the notification command for that project, or for
every project of that basedir, including runs that are already active. A
project's bell shows when the pointer is on its row, and always while it is
off. With several basedirs, the bell beside the **Registered basedirs** heading
switches all of them at once; it looks mixed while only some are on.

A [scheduled queue](RUNNING.md#run-a-queue-on-a-schedule) runs in a project of
its own, whose bell is also on its row of the **Scheduled** page. The
[scheduled probes](RUNNING.md#scheduled-probes) of a basedir share the
`probe-hosts` project, so one bell covers them all.

The bells are kept in the master directory (`notifications/muted.json`), so
they stay after `rotari web` restarts, are the same in every browser, and work
while no Web UI runs. A run on a host with another master directory, such as
one with a different home directory, does not see them: its Webhook and
command are still sent. A server started with `--allow-control=false` shows
the bells but cannot switch them.

Runs keep recording while a bell is off, so turning it on again shows their
entries of the last 10 days in the inbox, without pop-ups. Webhooks and
commands that were not sent are not sent later. **Clear notifications** clears
the whole basedir, so it also clears what a project recorded while its bell was
off.

## Browser notifications

Each run records its job results, each explicit coordinator handover, and its
completion in the master directory as they happen, whether or not a Web page
is open. The live Web UI shows these records in an in-page inbox, so a run that
finished while no page was open is there when you open one. Records are kept
for 10 days. A record that cannot be
written is a warning and does not change the run's result. This is entirely
local and never sends data to an external service.

### In-page inbox

The live Web UI and Recent jobs page have an **Inbox (N)** button. The number
is the unread count; opening the inbox marks its entries read. It shows the
latest 50 entries of the basedirs and projects whose
[bells](#turn-notifications-off-for-a-project-or-state-directory) are on,
including those recorded before the page was opened. Read and cleared entries stay that way after a reload or
a restart of `rotari web`, and in every other page and browser that uses the
same master directory. Each basedir keeps its own read and cleared state, so
opening or clearing the inbox affects only the basedirs it shows: turning on
another basedir's bell later still shows that basedir's unread entries. Use
**Clear notifications** to remove the shown entries; click outside the inbox or
press Escape to close it. A server started with `--allow-control=false`
shows the inbox but cannot save read or cleared entries; they then last only
until the page is reloaded.

Entries that arrive while a page is open are also announced to screen readers
and, when enabled, shown as desktop notifications. Entries that were already
recorded when the page opened, or that a bell turned on brings back, are
not.

This works without the desktop Notification API or its permission, including
in embedded browsers such as VS Code's internal browser and over HTTP.
Desktop notification permissions, the desktop on/off toggle, and
`--notifications=false` do not disable the inbox.

The inbox reads records from the master directory that `rotari web` resolves
(`ROTARI_MASTERDIR`, `$XDG_STATE_HOME/rotari/master`, or
`~/.local/state/rotari/master`). A run whose process resolves another master
directory, such as one started on a host with a different home directory, is
not shown. Runs started by a rotari version without this feature record
nothing.

A stopped coordinator can leave an **interrupted** run while jobs keep
running. Every run's coordinator lists itself in the master directory
(`coordinators/RUN_ID.json`) while its run is active, and the commands you
and your agents run check that list; see
[Interrupted coordinators](#interrupted-coordinators).

A run whose coordinator is on another host, or in a container, cannot be
checked from here. Instead, every run's coordinator rewrites `heartbeat.json`
in its run directory every 30 seconds. When a command on another host sees
that heartbeat unchanged for 6 minutes, by its own host's clock, rotari
records **rotari: run unresponsive** once and delivers it to your
`[command]`, naming the host that stopped writing and how to check it
(`ssh HOST ps -p PID`, and `squeue -j JOB` or your scheduler's equivalent
when the coordinator ran in an allocation). This does not prove the run
stopped: the host may be unreachable or suspended, or the shared file
system may be stalled. Check on that host before you run `rotari continue` or
`rotari unlock`, and do not resubmit its jobs on this notice alone.
`rotari continue --run-id RUN_ID --dry-run` reports whether takeover can be
verified; an unresponsive heartbeat by itself is not proof that the
coordinator stopped. When the heartbeat moves again, **rotari: run
responsive again** follows; a run can go unresponsive more than once, and
each time is reported once. Runs started by a rotari without heartbeats are
never reported. Whether or not any command checks, `show`, `runs`, and the
Web UI mark such a run as `running (no heartbeat from HOST for 12m)` once
its heartbeat's own time is 6 minutes old; the extra minute allows for
clocks that differ between hosts.

Interrupted, unresponsive, and responsive runs are selected by
`run_failure`. Only a stopping coordinator sends them to the Webhook.
Recovering a run with `rotari unlock` reports nothing: whoever unlocks it
already knows that it stopped.

### Interrupted coordinators

On SIGTERM the coordinator first tries to save why it stopped, then records
`run.interrupted` and delivers the selected `[command]` and Webhook
notifications concurrently. Recording and delivery share a **ten-second**
shutdown budget, even if the command's configured timeout is longer. Its
command process group is killed at the deadline. This does not cancel the
run's jobs or turn unsubmitted work into completed work.

SIGKILL, OOM, and sudden host loss may leave no chance to record or send
anything. Then the coordinator list tells: every `rotari` command you or an
agent runs checks it at its start, at most once per 30 seconds per host (a
stamp file in the master directory records the last check, so a loop of
`add` or an agent polling `show` costs one `stat` per command), and
`rotari web` and `rotari mcp` (stdio or `--listen`) check it every 30
seconds. Internal commands, shell completion, `--help`, `version`, and any
`rotari` run inside a rotari job, such as one an array task calls, do not
check. A checker on the coordinator's host settles its death by its process
ID and start time, then inspects the run's project, and records
`run.interrupted` once only if the project classifies the run interrupted.
Whichever checker claims it first records it for the inbox and starts the
saved `[command]`, if `run_failure` selects it, in a separate
`rotari __notify` process: the command that found it, `show` for example,
returns at once and never waits for your program. The run then leaves the
list. Checkers never send a Webhook. A run of another user's master
directory is never checked: the list is the starting user's.

A list entry or heartbeat that cannot be read, for example because the
master directory and the basedir are on different file systems, is a
warning on stderr, never on `--json` output.

Runs whose coordinator an older rotari started are not listed. Until they
end, `show` (except `--queue`), `info`, `check`, `lineage`, `wait`, the next
`run`/`retry`, MCP starts, and `rotari web` inspect their projects as before
and deliver the same way; `jobs`, `runs`, and `projects` no longer do.

The command uses the notification file captured at the run's start and its
original working directory, with the environment of the command that found
the run, less `ROTARI_WEB_AUTH_TOKEN`, `ROTARI_WEBHOOK_URL`, and the
variables that describe a surrounding rotari job. Adding a
notification command after that run started does not opt the old run in.
This is deliberate execution of the program you configured, even when the
detecting command is `show`. It runs outside project locks, up to its
`timeout`. Its output and failures are in the run's `notify-command.log`.

The once-only claim is a file beside the run's list entry, taken **before**
external delivery. Later checkers, on any host and with any master
directory, do not repeat the command, even if delivery failed or its sender
died. This is at-most-once invocation, not guaranteed delivery: a crash
between the claim and delivery can lose the notice.

Each coordinator generation has its own `run.interrupted` claim, so a run
that is continued and later interrupted can report the later stop too.
Successful handover records one `run.continued` entry per generation in the
Web inbox and `rotari notifications`; it is not sent to Webhooks or the
configured command channel.

Notifications include the stop evidence when available and a safe recovery
hint, regardless of selected display fields. They do not probe job executions:
remaining counts are explicitly unassessed and absent from JSON. Use `info`
or `show` for a fresh assessment.
Generic JSON exposes this as each event's `interruption`; Slack, Teams,
Discord, and the inbox render the explanation. `ROTARI_EVENT` is
`run.interrupted`, `ROTARI_RUN_STATUS` is `interrupted`, and
`ROTARI_EXIT_CODE` is unset. A stale remote heartbeat is not proof of death
and never authorizes recovery. Stop evidence changes neither the lifecycle
rule nor the checks required by `unlock`.

### Reading notifications from the command line

`rotari notifications` lists the same notifications as the inbox, oldest
first, with their time, project, and the inbox text. Run notifications include
their run ID; sticky messages show their page and have no run ID:

```sh
rotari notifications              # every known state directory, last day
rotari notifications demo --since 7d
rotari notifications --unread     # only what the inbox has not marked read
rotari notifications --json
```

Like `rotari runs`, it covers every state directory known to the master
directory unless `--basedir` names one, and `PROJECT` or `--project-name`
narrows it to one project. `--since` (default `1d`) selects how far back to
look; records are kept for 10 days. Listing never marks anything read: the
read state belongs to the Web inbox, and `--unread` and the `(unread)` marks
(the `unread` field in JSON) only report it. Like the inbox, it leaves out projects
and state directories whose [bell](#turn-notifications-off-for-a-project-or-state-directory)
is off, and says on stderr how many notifications that was. A record that cannot be read is
reported as a warning on stderr.

### Sticky messages from the CLI

`rotari stickies add --notify TEXT` adds the sticky note as usual and also
creates a separate inbox message containing its page and text. This is
explicitly opt-in; it does not create a run or send a Webhook. The message
appears in the live Web inbox and `rotari notifications`, is unread according
to the basedir's shared inbox cursor, and is kept for the same 10 days as run
notifications; its rendered body is limited to 1000 characters. It can be
shown by the Web inbox's desktop notifications when
that browser has desktop notifications enabled. `-p NAME` associates it with
a project for filtering; without a project name it is a basedir-level message.

The sticky note is written first. If adding the inbox message then fails,
`rotari stickies add` exits with an error explaining that the sticky note was
already saved.

### Enabling browser notifications

Open `rotari web` and click `Enable notifications` in the top bar.
After browser permission is
granted, the button becomes a `Notification on`/`Notification off` toggle.
The toggle is stored in the browser's `localStorage`, scoped by protocol,
host, and port. It shows `Notification on` only while the browser's
permission is granted. A browser can withdraw that permission while a page is
open: Chrome does so on its own for sites that send many notifications that
are rarely clicked. The toggle then changes to `Notification off` before the
next desktop notification, when the page is shown or focused again, or when
the browser reports the change. Entries still reach the inbox. Click the
toggle to allow notifications again.

Use `--notifications=false` or `ROTARI_WEB_NOTIFICATIONS=false` on `rotari web`
to make the initial toggle state off. Once a browser has changed the toggle,
that explicit choice takes precedence over the server default.

Browsers allow notifications only on HTTPS or a localhost address, so a page
opened as `http://HOST:PORT` from another machine cannot enable them; the
button is then disabled and its tooltip says why. Leave `rotari web` on its
default loopback host, forward its port over SSH, and open the page on
localhost instead:

```bash
ssh -L 8787:localhost:8787 HOST
```

Then open the sign-in URL `rotari web` prints, with `localhost` or
`127.0.0.1` and the port it prints.

### Browser events and details

The `[browser]` section controls local notifications:

```toml
[browser]
job_failure = true
job_success = false
run_failure = true
run_success = true
fields = ["project", "job_name", "job_status", "exit_code", "diagnosis_name", "command", "started_at", "run_name", "run_status", "run_id", "attempt_id", "link"]
max_jobs = 10
```

A run counts as a success only when its exit code is 0; a failed or cancelled
run, and an interrupted run, is reported under
`run_failure`. A job is reported only after its retries
end, and blocked jobs and jobs cancelled before they start are failures. As
with Webhooks, a run's job results within ten seconds of the
first are combined into one notification, and the run's completion joins the
pending one and records it at once. `max_jobs` limits how many jobs one
notification lists, and the body is truncated at 1000 characters. The
`[browser]` settings are applied when the inbox is shown, so a saved change
also applies to entries already recorded.

The defaults include `run_id`, `job_name`, and `attempt_id` so a notification
identifies its run, job, and exact execution without repeating the job ID.
Fields appear in the order listed, so the defaults lead with the project, job
name, outcome, command, and start time and leave the IDs last. Those fields remain selectable. In
browser notifications, the default `link` opens the exact run page, and a
notification about a single job also scrolls to that job's row and highlights
it. One about several jobs, or about the run's completion, opens the run page
alone. Removing `link` disables click navigation.

The inbox is checked every two seconds. Static exports have no server to load
notification settings or records, so they provide neither the editor nor an
inbox. They show a local on/off
toggle on both the main pages and Recent jobs; `--notifications` selects its
initial value. Live-server options
(`--host`, `--port`, `--auth-token`, and `--allow-control`) cannot be combined
with `--static-dir`; use them only when starting the HTTP server.

### Terminal commands

With `rotari web --allow-terminal`, a command run in a Web terminal shell can raise a desktop notification when it
ends while its shell is not shown, or the page is in the background: "make failed (exit 2) after 3 min". It needs a
shell that marks its commands, as bash and zsh started by rotari do, and a page open in the browser; it uses the same
browser permission and on/off toggle as runs' notifications, shows one notification across the browser's pages, and
clicking it shows the shell. It is not recorded in the inbox. The `[terminal]` section says which ends count:

```toml
[terminal]
command_failure = true   # an exit code other than 0, or none
command_success = true   # exit code 0
min_seconds = 30         # only commands that ran at least this long
```

The file is the shell's project's, as for its runs; a shell of a state directory's own pages uses that directory's,
and a shell of no project the global one. The **Terminal commands** group of **Notification config** edits it. A
saved change applies to the next command that ends.

## Command notifications

A run's coordinator can run a local program when the run ends, so whatever
decides the next step can start at once instead of at its next scheduled
check. No server or outside service is involved. Add a `[command]` section to
`notifications.toml`:

```toml
[command]
argv = ["/home/me/bin/on-run-end.sh"]   # run without a shell
timeout = "5m"                           # killed after this; default 5m, at most 10m
job_failure = false                      # which events; these are the defaults
job_success = false
run_failure = true
run_success = true
```

- The program runs on the coordinator's host, in the directory `rotari run`
  was started in, once for each batch of events the section selects: with
  the defaults, once when the run ends.
- Its stdin is the batch as the Webhook's generic JSON (see
  [Generic JSON](#generic-json)), with the section's own `fields` and
  `max_jobs`; its `link` uses the Webhook's `web_url`, and is left out when
  that is empty. Its environment adds `ROTARI_EVENT` (`run.finished`,
  `run.interrupted`, `run.unresponsive`, `run.responsive`, or
  `job.finished` for a batch of jobs only), `ROTARI_PROJECT`,
  `ROTARI_RUN_ID`, and, for a run's event, `ROTARI_RUN_STATUS`, with
  `ROTARI_EXIT_CODE` for a run's end. `ROTARI_BASEDIR` (absolute) and
  `ROTARI_PROJECT_NAME` name the run's basedir and project, replacing any
  the coordinator inherited, so a `rotari` command it runs, such as
  `rotari show --run-id "$ROTARI_RUN_ID"`, reads that run. It never holds
  `ROTARI_WEB_AUTH_TOKEN` or `ROTARI_WEBHOOK_URL`, even when the command
  that started it had them. When the run was started inside a rotari job,
  the variables that describe that job, such as `ROTARI_JOB_ID`,
  `ROTARI_ATTEMPT_ID`, `ROTARI_JOB_DIR`, and `ROTARI_LABEL_FILE`, are left
  out too, so the command does not act on that job. An unresponsive or responsive event has a
  `message` saying what was seen and how to check.
- Write `argv = ["sh", "-c", "…"]` to use a shell. `argv` must name a
  program and hold no NUL character; a `[command]` section without it is an
  error.
- Up to 256 KiB of its output, and whether it exited 0, failed, or was
  killed at its `timeout` (with the processes it started), are appended to
  `notify-command.log` in the run's directory. The log names the program
  but not its arguments, which may hold secrets; past 1 MiB it moves to
  `notify-command.log.1`. The coordinator waits for it within the timeout.
  Nothing it does changes the run's result. The coordinator's other
  delivery problems, such as a Webhook that fails, are recorded in the same
  log and in the project's `server.log`.
- The run uses the settings it started with, as for the Webhook. The run's
  config snapshot, which the Web UI shows and static exports include, has
  the command's `argv` and the Webhook URL replaced by `<redacted>`; the
  whole file is kept as `notifications.private.toml` in the run directory,
  readable only by you.
- The Web UI's **Notification config** can also set it: type the program and
  its arguments as a JSON array, such as `["/home/me/bin/on-run-end.sh"]` or
  `["sh", "-c", "…"]`. Once set, they are never shown again, since they may
  hold secrets; the form says that a command is set, and you can type a new
  array to replace it or choose **Remove the command**. A save that types
  nothing keeps the file's program. The section's events, fields, `max_jobs`,
  and `timeout` are shown and edited like the other channels', and are
  disabled until a program is set. As with the rest of the form, this needs a
  server with control enabled, which can already change what queued jobs
  run; a command set there takes effect for runs started afterwards.
  **Generate notification config** writes the section commented out.
- For `run.interrupted`, `run.unresponsive`, and `run.responsive`, the
  signal handler or the first command that finds the run invokes the saved
  command under the [interruption rules](#interrupted-coordinators), apart
  from that command, which does not wait for it.

## Webhook notifications

Rotari can send JSON `POST` requests for job results and run completions.
Generic JSON, Slack, Microsoft Teams, and Discord formats are supported.
Keep the URL out of the file by setting `ROTARI_WEBHOOK_URL`, which overrides
`webhook.url`.

### Webhook events and details

The `[webhook]` section controls outbound notifications:

```toml
[webhook]
url = "https://example.invalid/hook"
format = "json"
web_url = "https://rotari.example.com"
job_failure = true
job_success = false
run_failure = true
run_success = true
fields = ["project", "job_name", "job_status", "exit_code", "diagnosis_name", "command", "started_at", "run_name", "run_status", "success_count", "failure_count", "run_id", "attempt_id"]
max_jobs = 20
```

Set `web_url` to the root URL of the `rotari web` server. Job notifications
include a direct link that opens the run and focuses the matching job;
run-completion notifications open the run. Each link adds the route of the
run's own basedir (`/_basedir/<id>/`), so a global or basedir
`notifications.toml` links runs from any basedir; the server must know that
basedir to open the link. If the server is behind a reverse-proxy path, include
that prefix in `web_url`. The default `webhook.fields` includes `link`; remove
it to omit links, or leave `web_url` empty to disable link generation.
`web_url` is optional: without it, Webhook messages carry the same fields
without the link (Slack's **open in Rotari** line, Teams' **Open in Rotari**
button, and Discord's title link are left out), and command notifications'
JSON has no `link`. Browser notifications do not use it; they open runs on the
page's own server either way. In the
Web UI notification settings, **Use current Web URL** fills the field with the
root of the currently open Rotari Web server, without the path of the page or
basedir being viewed.

A job is reported once after its retries end. Blocked jobs and jobs cancelled
before they start are failures. Events within ten seconds of the first pending
event are combined, and run completion flushes the pending batch immediately.
`max_jobs` limits the listed jobs; aggregate success and failure counts still
cover the whole run.

Delivery errors are warnings and do not change the run result. Rotari keeps no
delivery record and does not retry. Each warning is written to the run's
`notify-command.log` and its progress journal, so `show`, `wait`, the Web run
page, and `rotari bug-report` list it with the run's other warnings.

### Slack

Create a Slack app, enable **Incoming Webhooks**, and use its URL:

```toml
[webhook]
url = "https://hooks.slack.com/services/T.../B.../..."
format = "slack"
web_url = "https://rotari.example.com"
```

The message uses Slack Block Kit and displays the configured fields. When
`web_url` is set, each event includes an **Open in Rotari** link to its run or
the exact job row.

### Microsoft Teams

Create an Incoming Webhook for the target channel:

```toml
[webhook]
url = "https://example.webhook.office.com/..."
format = "teams"
```

The message uses a MessageCard and displays the configured fields.

### Discord

Create a webhook in the target channel:

```toml
[webhook]
url = "https://discord.com/api/webhooks/..."
format = "discord"
```

The message uses embeds and displays the configured fields.

### Testing a Webhook

Keep `run_failure = true` and run a command expected to fail:

```sh
rotari add --project-name demo false && rotari run --project-name demo
```

### Generic JSON

For Make, Zapier, Pipedream, or an internal HTTP service, use the default
`json` format. Each event contains the configured fields available to it:

```json
{
  "schema_version": 1,
  "created_at": "2026-09-30T17:41:02Z",
  "events": [
    {
      "event": "job.finished",
      "fields": [
        {"name": "project", "value": "demo"},
        {"name": "run_id", "value": "20260930-174102-9c8bb0d5"},
        {"name": "job_name", "value": "train"},
        {"name": "job_status", "value": "failed"},
        {"name": "exit_code", "value": 1},
        {"name": "diagnosis_name", "value": "Permission denied"},
        {"name": "diagnosis_suggestion", "value": "Check file ownership and permissions."}
      ]
    },
    {
      "event": "run.finished",
      "fields": [
        {"name": "project", "value": "demo"},
        {"name": "run_id", "value": "20260930-174102-9c8bb0d5"},
        {"name": "run_status", "value": "failed"},
        {"name": "exit_code", "value": 1},
        {"name": "success_count", "value": 0},
        {"name": "failure_count", "value": 1}
      ]
    }
  ]
}
```

## Events and fields

Both channels independently select job failures, job successes, run failures,
and run successes. `fields` selects values in display order; the default
order leads with the project, job name, outcome, command, and start time and
ends with `run_id`, `job_id`, `attempt_id`, and `link`. Fields that do not
apply to an event are omitted, and multiple diagnoses produce repeated
diagnosis fields. The event type, payload schema version, and creation time are
always present in generic JSON.

Browser and Webhook notifications share the following vocabulary. In browser
notifications, `link` enables click navigation to a run, or to the job a
single-job notification is about. In Webhook
notifications, `link` includes the URL generated from `webhook.web_url` in the
selected output fields.

| Category | Fields |
| --- | --- |
| Identity | `project`, `run_id`, `run_name`, `job_id`, `job_name`, `stage`, `tags`, `array_task_id`, `attempt_id` |
| Result | `run_status`, `job_status`, `exit_code`, `error`, `written_overlaps`, `missing_written`, `success_count`, `failure_count`, `total_count` |
| Time | `started_at`, `finished_at`, `duration` |
| Execution | `executor`, `hosts`, `working_directory`, `command` |
| Diagnosis | `diagnosis_status`, `diagnosis_name`, `diagnosis_evidence`, `diagnosis_suggestion`, `diagnosis_rules`, `diagnosis_outdated` |
| Navigation | `link` |

`written_overlaps` lists, one line each, the other jobs that wrote files the
job wrote in a run started with `--watch-dir`, at most 10 of them and a line
counting the rest (see
[Files two jobs both wrote](RUNNING.md#files-two-jobs-both-wrote)). Such a job
usually succeeded, so it reaches a channel only when the channel includes
successful jobs (`job_success = true`).

`missing_written` lists unmatched patterns from
[`run --expect-written`](RUNNING.md#expected-outputs-in-ordinary-runs).
These warnings leave the job successful, so also require `job_success = true`.
The same field lists missing per-job `expect_written` patterns and
`require_written` patterns. Required misses fail the job, so they follow
`job_failure = true`; ordinary warning-only misses still follow
`job_success = true`.
Both written-warning fields are included in the default field lists and
retained for notifications read later from the inbox. Listing errors appear
with `written_overlaps` as they do for overlap inspection.

`tags` lists the job's tags (`add --tag`) as sorted `KEY=VALUE` entries.

`working_directory` and `diagnosis_evidence` can contain sensitive or lengthy
values, so they are disabled by default. `command` is enabled by default for
both channels; remove it from `webhook.fields` if command lines must not leave
the host. Environment variables and executor options cannot be selected.
