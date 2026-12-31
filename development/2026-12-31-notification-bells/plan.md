# Plan: Notification bells for projects, kept on the server

Created: 2026-12-31 (before implementation)
Status: implemented 2026-12-31; see the [work log](work-log.md).

## Purpose

Let the user silence one project, as the sidebar's bell now does for a basedir, and make
a bell mean the same thing everywhere: off stops the notifications. A schedule's own
`notify` setting is then unnecessary, since a scheduled queue runs in a project of its own.

## Today

| Setting | Kept in | Affects |
| --- | --- | --- |
| Basedir bell | The browser's local storage, under a key of the `rotari web` session, so a restart forgets it | What the inbox and desktop notifications show |
| Inbox records, read and cleared cursors | `<masterdir>/notifications/` | The inbox |
| `notify` of a schedule | `schedules.toml`, `probe-hosts.toml` | Inbox, desktop, Webhook, `[command]` |
| `notifications.toml` | Project, basedir, or global; the first found, not merged | Which events and fields each channel gets, and where they go |

## Decided with the user

- Basedirs and projects both have a bell, and both are kept on the server. They survive a
  restart and are the same in every browser that uses the master directory.
- Every bell starts on. Only those turned off are saved, so new basedirs and projects notify.
- Off stops all four: inbox, desktop notifications, Webhook, and `[command]`. This holds
  while no Web page is open, and also for the basedir the page shows, which today is always
  in the inbox.
- A basedir's bell covers all its projects.
- Runs still record their notifications while a bell is off. Webhooks and commands that
  were not sent are not sent later.
- `notify` is removed from scheduled queues and scheduled probes. It is unreleased, so
  there is no migration.

## Decided in this plan

Each of these can still be changed.

- **`rotari run --notify` stays**, for one run. An off bell wins over `--notify always`,
  because off stops everything.
- **The bell is read when something is delivered or shown**, not when the run starts. Turning
  it off therefore quiets runs already active.
- **An unreadable bell file does not silence anything.** Delivery goes ahead with a warning
  in the run's `notify-command.log`, and the inbox reports the error. Losing a failure
  notice is worse than an unwanted one.
- **Sticky-note messages follow the bells too:** the project's when they name one, else the
  basedir's.
- **Read and cleared cursors stay per basedir.** Clearing the inbox while a project is off
  also clears that project's records up to then, so they do not appear when it is turned
  on again. Keeping them would need cursors per project.
- **Deleting a project removes its saved bell**, so that a new project of that name is not
  silent. Deleting a schedule keeps its project, and so its bell.

## Non-goals

- Changing how `notifications.toml` is found, or merging its scopes.
- A bell for each probe schedule. They share the `probe-hosts` project and are silenced
  together.
- A replacement for a schedule's `always`. With the bell on, `notifications.toml` decides.
- Hiding a basedir in one browser only.
- A CLI command that switches bells. It can follow if it is missed without the Web UI.
- The Web terminal's command notifications (`[terminal]`), which belong to no run.

## Design

### Storage

`<masterdir>/notifications/muted.json`, owned by `internal/notificationlog`:

```json
{
  "schema_version": 1,
  "basedirs": ["/data/exp"],
  "projects": {"/home/me/.rotari": ["nightly"]}
}
```

It is separate from the inbox's cursor file, which an older rotari rewrites without fields
it does not know. Paths are absolute and cleaned, as in the records. Changes are made under
a lock and written atomically. A request carries only the bells it changes, so two pages do
not undo each other.

One function answers whether a basedir and project are muted. Delivery, the inbox, and the
CLI all use it.

As with the inbox, a run whose process uses another master directory, such as on a host
with a different home directory, does not see the bells. Its Webhook and command are still
sent. Document this.

### Delivery

In `internal/notifydelivery`, check the bell on every path that sends:

- `Manager.deliver`: after writing the record, before the Webhook and the command;
- `DeliverInterrupted`: a stopping coordinator;
- `DeliverCommand`: the detached `rotari __notify`.

The last two do not take a master directory today. Pass them the one their caller uses
rather than resolving the default again, so that `--masterdir` is honored.

### Web API

- `GET /api/notifications` leaves out muted records before its limit of 50 is applied, and
  answers which bells are off (`muted`) and whether the server switches them. The `basedirs` parameter goes away: the server knows the
  selection.
- `POST /api/notifications/bells` changes the named bells. It needs job control, and refuses
  an unknown basedir ID or an invalid project name.

### Web UI

- A bell on each project row of the sidebar, shown with the pointer or focus on the row, and
  always while it is off, in the current basedir and in other expanded
  ones, on the main page and on Recent jobs.
- Under a basedir whose bell is off, project bells are disabled and their title says why.
  Their own settings are kept.
- The bell beside **Registered basedirs** switches the basedirs only.
- Without job control the bells show their state but are disabled. A static export has none.
- A failed save puts the bell back and shows the error.
- A bell switched in another browser shows after the next poll. Older records that a bell
  brings back enter the inbox without desktop notifications, whichever browser switched it.
- The local storage key and its use in `web_app_core.js` and `jobs_template.html` are removed.
- The Scheduled page shows the project's bell where it now shows `notify`. For probes it
  says that the bell covers all probe schedules.

### CLI

`rotari notifications` lists what the inbox shows, so it leaves out muted records too, and
says on stderr how many. `--json` output keeps its shape.

### Removing the schedules' `notify`

Remove it from `internal/queueschedule`, `internal/probehosts`, `internal/schedulefile`
(`ValidateNotify`), `internal/rounds` (`Submission.Notify`), `internal/webui/schedules.go`,
both forms, and the file templates. A file that still
has the key is refused as one with an unknown key.

## Phases

1. `muted.json` and its function in `internal/notificationlog`; the checks in delivery; the
   removal on project deletion.
2. The Web API, the basedir bells moved to the server, and `rotari notifications`.
3. Project bells in the sidebar and on Recent jobs.
4. The bell on the Scheduled page, and the removal of `notify`.

Phase 4 comes last, so that a schedule can be silenced at every step.

## Contracts and documentation

- New **NOT-13**: what an off bell stops, when it is read, and its order with NOT-12.
- New **WEB-106**: the bells, their API, and where they are kept. It replaces the local
  storage text under the sidebar's basedir rows.
- Update NOT-2 and NOT-3 (inbox and `rotari notifications`), WEB-21, WEB-96, and WEB-105,
  and the status table in `contracts/README.md`.
- `docs/NOTIFICATIONS.md`, `docs/FAQ.md` (the bell entries), `docs/RUNNING.md` (both kinds
  of schedule), and `docs/ARCHITECTURE.md`.
- A new fragment in `changes/unreleased/`; take the schedules out of `run-notify.md`.

## Tests

- Unit: saving and reading bells, concurrent changes, an unreadable file, and project
  deletion.
- Delivery: with the project's or the basedir's bell off, no Webhook or command on each of
  the three paths, while the record is written; the same with `--notify always`; a bell
  turned off during a run; a master directory other than the default.
- Conformance, with the built binary: a bell survives a restart of `rotari web`; a second
  page sees it; muted records do not use up the inbox's 50; turning a bell on shows the
  older records; the change is refused without job control.
- Browser: project bells, the disabled ones under a muted basedir, a failed save, and no
  desktop notification for records that a bell brings back.
- Update the schedule tests that use `notify`, and
  `TestWebJobsPageTogglesAllBasedirNotifications` and
  `TestWebSidebarLazilyListsProjectsInOtherBasedirs`.
