# Web UI and static export

This document describes the Web UI, static export, and embedded asset
boundaries. Read it for Web/API/static-site changes in addition to
[00-overview.md](00-overview.md).

Representative implementation and tests:

- [internal/webui/assets.go](../internal/webui/assets.go) for embedded asset
  declarations.
- [internal/webui/webui.go](../internal/webui/webui.go) and
  [internal/webui/webui_test.go](../internal/webui/webui_test.go) for Web
  handlers and static export, and
  [cmd/rotari/web.go](../cmd/rotari/web.go) for the `web` command, which
  supplies the CLI metadata, environment definitions, and config template
  through `webui.Options`.
- [internal/webui/assets/web_app_core.js](../internal/webui/assets/web_app_core.js)
  and [internal/webui/assets/web_template.html](../internal/webui/assets/web_template.html)
  for the browser application and page shell.

## Job timeline

**WEB-1** A run timeline counts carried results at its initial point and
includes timestamped submission and completion events for jobs executed in
the run, even when those jobs have origin metadata. The initial point uses
the actual run start; an initial load sample corrects older summaries that
recorded a late start. The run page draws the timeline as one lane per job
(`lanes`, built by `BuildJobLanes` from the same inputs and finish rule):
an executed job spans its submission to its finish, a carried job and a job
not yet started are noted instead, and the axis starts at the initial point,
labelled with its clock time (and date when the run crosses a day), with the
rest marked as offsets from it. Its height stays within 260px whatever the job
count or parallelism: past 16 lanes' worth of jobs the lanes lose their names
and thin down to 2px, then share pixel rows, drawn failed over running over
success, and hovering a row lists its jobs. The shared
carried-result decision is in
[internal/runlineage](../internal/runlineage/runlineage.go); timeline
projection is in [internal/web](../internal/web/timeline.go) and display is in
[web_app_charts.js](../internal/webui/assets/web_app_charts.js) (`TestBuildJobLanes`,
`TestJobTimelineDrawsOneLanePerJob`, `TestJobTimelineCompressesManyJobs`), covered by
[`TestFilteredRerunCarriesCompletedResults`](../conformance/02-lifecycle/lifecycle_test.go) and
[`TestRunTimelineStartsAtActualRunStart`](../conformance/02-lifecycle/lifecycle_test.go).

## Home

**WEB-89** The live server's root `/`, without a basedir mount, is Home
([web_app_home.js](../internal/webui/assets/web_app_home.js)), the page a new
browser opens. It lists every basedir of the startup registry, from the same
`/api/activity` response the Activity page reads (WEB-10) over the last 7
days, and `/api/projects` of each basedir: its label and path, its number of
projects, and its runs of those days that are running, all of them, and those
whose lifecycle is `failed`, with the latest. A missing basedir is listed as
gone, and one whose runs cannot be read says so above the table. A table of the
runs running now, in any basedir, comes first. The page reloads every 30
seconds while it is open. A basedir's All projects page is `/projects/` below
its mount (`/projects/` for the startup basedir, `/_basedir/ID/projects/` for
another); `/_basedir/ID/` still opens it, so links made before Home keep
working. The sidebar's brand and its **Home** link, under Views, open Home from
any page, a masterdir mount (WEB-82) included (the startup registry's Home), and never take a basedir
prefix. A static export has no Home: its root is still its basedir's All
projects, and it shows no Home link. Covered by
`TestWebHomeListsRegisteredBasedirs` in
[conformance/05-web/home_test.go](../conformance/05-web/home_test.go).

**WEB-90** `GET /api/server` ([server_info.go](../internal/webui/server_info.go))
says which rotari answers the URL's mount: `version` (the first line of
`rotari version`), `install_source` (what `rotari version` says it was
installed from, CLI-66; absent for a local build), `executable` (or `executable_error`), `masterdir`, `host` (or
`host_error`), the server's `pid`, and `started_at`; other methods answer 405.
Home shows them, with the release notes link of a release build, in a **This
server** panel above the running runs. Covered by
`TestWebServerInfoSaysWhichServerAnswers` and
`TestWebHomeListsRegisteredBasedirs` in
[conformance/05-web/home_test.go](../conformance/05-web/home_test.go).

## Activity

**WEB-10** `GET /api/activity?from=TIME&to=TIME` (RFC 3339) lists, across every
registered basedir, the runs whose span meets the range: from a run's start to
its finish, or to now while it runs, and only its start when it recorded no
finish (`Run.Span` and `Overlapping` in
[internal/runlist](../internal/runlist/runlist.go)). It lists the same runs,
lifecycles, and recorded times as `rotari runs` (`runlist.Collect`), with each
run's working directory, host, source revisions, and own notes
(`runlist.ReadDetails`). Every registered basedir is listed: one that no
longer exists is marked `missing`, and one whose runs cannot be read carries
its error while the others are still listed. A missing, malformed, reversed,
or longer than 45-day range is rejected with 400 rather than clamped. The
endpoint only reads, and only the runs that may meet the range: it skips,
without opening them, runs whose ID says they started at or after the range
and runs whose directory last changed before it, except a project's running
or interrupted run (`runlist.CollectBetween`). It also gives the latest run
start in any basedir (`latest_started_at`, from run IDs alone), so the page
opens on the latest day with runs in one more request. Implemented by `handleActivity` in
[activity.go](../internal/webui/activity.go); covered by
`TestActivityListsRunsAcrossBasedirs` and `TestActivityRejectsBadRanges` in
[activity_test.go](../internal/webui/activity_test.go), and
`TestActivityListsRunsAcrossRegisteredBasedirs` in
[conformance/05-web/activity_test.go](../conformance/05-web/activity_test.go).

The Activity page (`/activity/`, [web_app_activity.js](../internal/webui/assets/web_app_activity.js))
draws that response as a month calendar and one day's timeline. It sorts runs
into the browser's days by each run's `ends_at` (the server's span end), and
opens on today, or on the latest day with runs when today has none, saying so.
Moving to another month selects its latest day with runs, as opening that
month's address does. A day or month that cannot be loaded says why, and the
page stays on what it last drew; an answer that a newer request overtook is not
drawn (`TestActivityPageMovesBetweenMonths`).
A day's lanes are one per (basedir, project), grouped by basedir and
collapsible, newest first, with lanes past twelve folded behind a "more"
button; bars are coloured by result and link to the run page. Each project is
marked by its project identicon (`idIconHTML`), the one it has on every page:
up to three per calendar day, busiest first, in the month's legend, on its
lane, and in the project table. So any number of projects stay apart, and a
project keeps its mark from month to month and under the actor filter. A
missing or unreadable basedir is listed above the calendar. A static export
embeds every run of its basedir for the page and says the page shows that
basedir only. Covered by `TestActivityPage` in
[activity_page_test.go](../internal/webui/activity_page_test.go) and
`TestStaticExportIncludesActivity`.

## History search

**WEB-2** The live Web UI provides a dedicated history search across projects
in user-selected scopes. Each scope selects a registered basedir and may
narrow to one project and one run; multiple scopes are combined as a union.
A scope may instead select all basedirs (`all_basedirs` in the API), which
expands on the server to every registered basedir and cannot be narrowed to a
project or run. An all-basedirs search still returns the results it could read
and names in `unsearched` each basedir that is missing or could not be read; a
scope naming one basedir fails the search on such an error instead. Results of
a search over several basedirs name each result's basedir.
The dropdown choices load hierarchically from the selected basedir and project.
Search scope is independent of basedir checkboxes used to monitor browser
notifications. The result level (project, run, or job) is selected once for
the whole search. Each condition selects an attribute from that level or one
of its ancestors: project results expose project attributes, run results
expose run and project attributes, and job results expose job, run, and
project attributes. Run attributes include the run's host and working
directory; a job with no job-specific working directory uses its run's
working directory for job searches. Ignore-case matching is on by default and
can be disabled. Job status uses the shared persisted execution-status
projection, so interrupted-run attempts can be searched by recorded states
such as `running (recorded)`, `waiting (recorded)`, `pending`,
`suspended (recorded)`, or
`unknown`, without requiring a live supervisor.
Fuzzy matching is an independent, opt-in setting for free-text attributes; it
allows a small edit distance and ignores terms shorter than four characters.
Status, executor, failure kind, and diagnosis conditions use dropdowns and exact value
matching. Diagnosis choices come from the built-in diagnosis rules plus the
Python exception fallback, not from scanning saved results. Other attributes
including job and run host and working directory accept search text and match
substrings by default, except that a tag condition of the form `KEY=VALUE`
matches one whole tag, as `--filter-tag` does (another word matches part of a
key or a value), and a commit condition matches the start of a commit or
change ID in the sources the run recorded (RUN-15). A job's host also matches
its Slurm node name, as `--filter-host` does. A run is also found by how it was
started (its interface and actor) and by its own notes, and a job by its label,
its matrix's name, and the notes on its attempts; a note is found by the same
text as in a search of notes. A job's log condition matches text anywhere in the
log its page shows (stdout and stderr, and for a carried job the log of the
attempt that produced its result), never fuzzily. A run's sources and notes are
read only for a search with a condition on them, and a job's log only when the
time range and the other conditions leave open whether the job matches; a
search whose client has gone stops reading logs. A run whose context, sources,
notes, or job label or log cannot be read, when that decides whether it or its job matches, is not
a result but is named once in `unread` with the error. Additional
conditions are joined in displayed order with AND or OR, evaluated left-to-right.
Results always remain at the selected level. Results are
ordered by activity time with a
stable tie-break and paged in batches of 50. Time ranges apply to the selected
result level: run start/finish for runs, job finish/submission (falling back to
the run time) for jobs, and activity in a run or job for projects. The static
export includes the search route but explains that history search requires the
live Web UI. Search and dropdown-option APIs validate basedir IDs against the
server's registered-basedir allowlist and only read persisted state. Selecting
a job result opens its run detail, selects the table page containing that job,
and scrolls the matching row into view.

Search projection and condition evaluation live in
[`internal/web/search.go`](../internal/web/search.go); the API scanner is in
[`internal/webui/history_search.go`](../internal/webui/history_search.go),
and the page is in
[`web_app_search.js`](../internal/webui/assets/web_app_search.js). Package and
API coverage is in
[`internal/web/search_test.go`](../internal/web/search_test.go) and
[`internal/webui/webui_test.go`](../internal/webui/webui_test.go); the
cross-project and cross-basedir API behavior and recorded unfinished job status
are covered by
[`TestHistorySearchAcrossProjects`](../conformance/05-web/history_search_test.go)
[`TestHistorySearchFindsRecordedUnfinishedJobStatus`](../conformance/05-web/history_search_test.go),
[`TestHistorySearchFindsRecordedFacts`](../conformance/05-web/history_search_test.go),
and [`TestHistorySearchAllBasedirs`](../conformance/05-web/history_search_test.go).

## Usage

**WEB-76** `GET /api/usage` answers exactly what `rotari usage --json` (CLI-38,
CLI-39, CLI-42) prints for the same options, apart from `computed_at`: `by`
(repeated), `since` (default `30d`, or the whole run when `run` is set and
`since` is absent), `success`, `estimate`, and `attempts` are the CLI's
`--by`, `--since`, `--success`, `--estimate`, and `--attempts`; `project` is
`--project-name`; `basedir` names one registered basedir by its ID instead of
`--basedir PATH`; `run` is `--run-id` and requires `project`. Without `basedir`
it reads every registered basedir that exists, as the CLI does. Both build the
report with `usage.ScanAttempts` and `Scan.Report`. The server keeps each scan
of a window, basedir set, and run filter, and each successful history, for one
minute, so regrouping does not read the
attempts again; `refresh=true` reads them again at once, and a failed read is
not kept. `computed_at` is when the attempts were read, and a running
attempt's wall time is measured up to it. Implemented by `handleUsage` and
`usageCache` in [usage.go](../internal/webui/usage.go); covered by
`TestUsageCacheReusesRefreshesAndExpires` and `TestUsageAPI` in
[usage_test.go](../internal/webui/usage_test.go), and
`TestUsageAPIMatchesTheCLI` in
[conformance/05-web/usage_test.go](../conformance/05-web/usage_test.go).

**WEB-95** `GET /api/hosts` answers exactly what `rotari host-report --json`
(CLI-62) prints for the same options, apart from `since` and `until`, the
window's ends: `since` (default `7d`) is `--since`, `project` is
`--project-name`, and `basedir` names one registered basedir by its ID
instead of `--basedir PATH`. Without `basedir` it reads every registered
basedir that exists, as the CLI does. Both build it with
`hostreport.Gather`. An unknown or repeated parameter, an invalid window or
project name, a project that no selected basedir has, and an unknown or gone
basedir are refused with 400; when no basedir could be read, the answer is
500, not an empty report. A report gathered for the same options within a
minute is answered again, its `until` telling when it was gathered, and a
request while one is gathered waits for it; `refresh=true` reads the runs
again, and a `refresh` other than true or false is refused with 400. The
application's `/hosts/` page, titled Host report, lays the answer out in
its order with each host's and each cause's newest failure time, a
timeline, Jobs over time, of each listed host's failure marks over the
window, red where the failure's run flagged the host and amber otherwise,
with its success marks low and green beneath them, lists a
host's newest failures, each linked to its job and with its `node_at_finish`
under the cause, when the host is expanded,
keeps the rows of the hosts its `host` parameter names, asks with
`refresh=true` on Refresh, shows "Reading runs…" while it waits, with the
turning rotari mark in place of the timeline and table when it has no report
to show and otherwise with the last report dimmed, and links each run page's
node lines and each job's hosts to it; it and its sidebar link are on live pages and in the
published demo export, which records the report for each window, state
directory choice, and project, but not in a plain static export.
Implemented by `handleHosts` in [hosts.go](../internal/webui/hosts.go) and
[web_app_hosts.js](../internal/webui/assets/web_app_hosts.js); covered by
`TestHostsPage` in [hosts_page_test.go](../internal/webui/hosts_page_test.go),
`TestReportPagesShowLoading` in
[report_loading_test.go](../internal/webui/report_loading_test.go),
`TestStaticDemoRecordsLivePages` and `TestStaticDemoPagesInBrowser` in
[static_demo_test.go](../internal/webui/static_demo_test.go), and
`TestHostsAPIMatchesTheCLI` in
[conformance/05-web/hosts_test.go](../conformance/05-web/hosts_test.go).

**WEB-96** `rotari web` with `--allow-exec` (on by default, WEB-85; read
only from the command line, the environment, the global config, or
`--config`, though any config may turn it off) submits scheduled host
probes. Each state
directory the server lists, its startup one included, may hold
`probe-hosts.toml` (CLI-64), a list of `[[schedule]]`s, each a round of
`rotari probe-hosts` (CLI-63) with a `name`, an `executor` (`slurm`,
the default for a schedule without one, `pbs`, `lsf`, `sge`, `condor`, `ssh`, or
`local`), `partition` for Slurm or `queue` for PBS, LSF, and Grid Engine
(one or several, comma-separated) or `hosts`, `exclude_hosts`,
`executor_options`, its checks, `at` or `interval` (WEB-105; default 6h; at least 10m and
at least the pending limit plus the probes' 5-minute time limit),
`pending_limit` (default 10m on a scheduler; refused for ssh and local,
which have none), `concurrency` (default 2), and `enabled` (default true),
each refused where `probe-hosts` refuses it for that executor. rotari reads the file only when it is a regular file,
not a link, owned by the server's user and writable by no one else; an
unknown key, an invalid value, or a repeated name makes the whole file
unread, which the API reports. When the server starts and every minute,
under the `probe-hosts` project's submit lock, so that one server or a
`probe-hosts` round started by hand submits at a time, it submits each
enabled schedule whose interval has passed since its last round, as a run
tagged `schedule=NAME` whose note names the schedule, and records it in the
project's `schedules.json`. A round falling due while the schedule's
previous round is still running or was interrupted is skipped, recorded
with the reason, and counts as its last round; a round that could not be
submitted is recorded with its error and tried again 10 minutes later. On
a host without the scheduler's commands the round is not recorded as
failed but stays due, for a server on a host that has them, and the API
and the page say so as this server's problem.
`GET /api/probe-hosts` answers whether the server submits them
(`enabled`), when it last finished looking for due rounds (`looked_at`,
absent before it has), whether the page may save them (`can_edit`), and for every
registered state directory that exists its file's path, whether it exists,
its content `revision`, whether it holds comments of its own, why it could
not be read, why the scheduler's last pass over it failed, and each
schedule with every value given and its last round, run, skip, error, next
round, and whether its round is still running. `POST /api/probe-hosts`
(with job control) replaces one state directory's whole schedule list,
named by its `basedir` ID, saving the file in the template's layout with
defaults left out and mode 0600, creating the state directory if needed;
it is refused with 409 when the file changed since `revision` (`""` for a
file not made yet), with 409 and `X-Rotari-Probe-Hosts: own-comments`
when the file holds comments of its own and `drop_comments` is not set,
with 400 for an invalid schedule, an unknown field, a missing `schedules`,
or an unknown basedir, and with 403 without job control. A save is passed
over at once when the server submits schedules. Without
`--allow-exec` the schedules are listed and saved but none is
submitted, and the page says so. The live application's `/scheduled/` page, titled
Scheduled, lists every state directory's schedules in one table with the other
kinds of task (WEB-100, WEB-105), on or off,
with what each probes, when it runs, last round, next round, and why one was
skipped or failed, below them, with what each kind is for, why a state directory's file could not be read
or run, and when the server last looked. It turns a schedule on or off,
edits, adds, and deletes schedules, asking before it drops the file's own
comments, and reads them again each minute unless a form is open. Its sidebar
link, on every live application and Recent jobs page, is marked on
application pages while a schedule that is on failed or was skipped, or a
state directory has such a problem; a plain static export has neither page
nor link, and the published demo has both, with the tasks recorded as they
were when it was built and nothing to change them
(`TestStaticDemoPagesInBrowser`). The Host report page links to it. One Add node probe button opens a
form whose state directory is picked, each with its icon, from those whose
file could be read; an edited schedule stays in its state directory.
The form picks the executor (Slurm, PBS, LSF, Grid Engine, HTCondor,
ssh, or local) and shows only the fields it takes, a partition for Slurm, a queue
for the other schedulers but HTCondor, hosts and options for all but local, and a
pending limit for the schedulers, saving none it hides, and describes each
field; saving or cancelling it scrolls back to the table's top. An open
form keeps what is typed while another schedule is
saved, the page is refreshed, or a save fails, which the page says; a save
refused because the file changed reads it again, and a schedule changed or
removed since its form opened is saved over only once confirmed. A server
that stops says on stderr how many schedules that are on it no longer runs,
and Stop server (WEB-41) says so before it asks. The loop, when a round is
due, and what is recorded of it are shared by any kind of periodic work and
need no Web server: `rotari __scheduler`, an internal command, runs the same
schedules of the default and registered state directories until SIGINT or
SIGTERM, and beside a server submits no round twice. Implemented in
[`internal/periodic`](../internal/periodic/),
[`internal/probehosts`](../internal/probehosts/) (`schedule.go`,
`scheduler.go`), `handleProbeHosts` in
[probe_hosts.go](../internal/webui/probe_hosts.go),
[web_app_scheduled.js](../internal/webui/assets/web_app_scheduled.js),
[web_app_probe_hosts.js](../internal/webui/assets/web_app_probe_hosts.js),
and [cmd/rotari/scheduler.go](../cmd/rotari/scheduler.go); covered by
`TestProbeHostsAPI` in [probe_hosts_test.go](../internal/webui/probe_hosts_test.go),
`TestScheduledProbesSection` and `TestScheduledProbesFormKeepsWhatIsTyped` in
[probe_hosts_page_test.go](../internal/webui/probe_hosts_page_test.go), and
`TestWebSubmitsScheduledProbes`, `TestSchedulerRunsWithoutTheWebUI`,
`TestSchedulerAloneSubmitsADueRound`, and
`TestWebSaysWhichSchedulesStopWithIt` in
[conformance/05-web/probe_hosts_test.go](../conformance/05-web/probe_hosts_test.go).

**WEB-100** `rotari web` with `--allow-exec` (as WEB-96 says) continues the
interrupted runs of clusters. `clusters.toml` in the global config directory,
read only when no other OS user can write or replace it, lists `[[cluster]]`s:
a `name`, a `host` as given to ssh, the `rotari` command there (default
`rotari`), `masterdir` (`ROTARI_MASTERDIR` there), `at` (WEB-105) or `interval`
(default 5m, at least 1m), and `enabled` (default true). A `host` that ssh could read as an
option, an unknown key, or another invalid value makes the whole file unread,
which the API reports. Each enabled cluster whose interval has passed is
logged in to with the user's own `ssh` in batch mode, runs `rotari continue
--all --json` (ADOPT-7), and logs out; nothing else is started or needed
there. No answer within 2 minutes, a failed login, or an unreadable report is
recorded as the cluster's error, never as having no interrupted runs, and is
tried again 10 minutes later. Records are in `clusters.json` in the master
directory, under a lock, so that one server checks at a time; a cluster whose
host, command, or master directory changed starts anew. `GET /api/clusters`
answers the clusters with their last report, the runs continued, and the next
check; `POST`, which needs job control, saves the whole list as
`POST /api/probe-hosts` does, by revision and asking before it drops comments.
The Scheduled page shows and edits them, and the sidebar's mark (WEB-96)
counts a cluster that failed or left a run. Implemented in
[clusters.go](../internal/webui/clusters.go) and
[internal/autocontinue](../internal/autocontinue/); covered by
`TestWebContinuesInterruptedRunsOfClusters` in
[clusters_test.go](../conformance/05-web/clusters_test.go) over a real ssh
session, `TestScheduledClustersSection`, `TestPassChecksDueClusters`, and
`TestCheckOverSSH`.

**WEB-105** `rotari web` with `--allow-exec` (as WEB-96 says) runs queues on a
schedule. A project NAME's `workflow.yaml` is its workflow definition:
`version: 2`, `directory` (the absolute path the jobs run in), `triggers`, and
`jobs` as in a version 1 manifest, or an empty list, with which no round starts. `triggers` holds exactly one trigger, a
`schedule` with `at` (`HH:MM`, one round a day at that time of the server's
host) or `interval` (at least 10m); `once: true` with `at` turns the schedule off when a round has started, unless `create` has replaced it meanwhile, and `create` over such a one turns it on; another kind, a second trigger, the
reserved `workflows`, or an unknown key makes the definition unread, naming it.
`workflow-state.json` beside it holds `enabled` (default true, also without
the file), `from`, the project whose queue it was, and `made_at`, when `create`
last wrote it, which tells its rounds from those of an earlier schedule of the name. Both are read under the
rule for `probe-hosts.toml`. A definition or state that cannot be read starts
nothing, is that schedule's `problem`, and keeps no other from running.
`rotari import` and the MCP import tools refuse a definition, leaving the
queue as it is. Deleting the project deletes both files. A due round
imports the jobs into the project NAME and runs them there as `rotari run`
would in `directory`, with the server's environment where a job has none of
its own, and is recorded in that project's `schedules.json` under a lock, so
that servers sharing the state directory start it once. A round due while the
one before it is active is skipped, one that cannot start is tried again 10
minutes later and leaves no jobs queued, one whose executor this host lacks
stays due, and one is refused while the project's queue holds other jobs. A
time of day missed while no server ran is made up for by one round; one that
had passed when the schedule was made, also again under the name of one
deleted, turned on, or moved is not. The same
`at` is taken by the schedules of WEB-96 and WEB-100. Notifications of the rounds
follow the bell of the schedule's project (WEB-106).
`GET /api/schedules` answers every registered state directory's schedules with
their jobs and records, `can_schedule`, and `tasks_on`, the count of tasks of
every kind that the server runs, and with `from` and `basedir` the directory
that project's newest run ran in, which the button suggests. With `queues` each state directory also lists the queues that could be scheduled, those of its projects but for a schedule's own and the host probes': the count of jobs, which may be 0, and the one directory those that ran before ran in, or the `problem` of a queue that cannot be read. `POST` changes one schedule: `create` copies
the queue of `from`, which keeps its jobs unless `once` is set, when they leave it once saved in the definition, and may be empty, though not over a schedule that has jobs, and answers 409 with
`X-Rotari-Schedules: exists` unless `replace` is set or the schedule of that name has no jobs yet and is of the same `from`, and with `X-Rotari-Schedules: pending` while the schedule of that name has jobs still to run once, which a round before `made_at` did not run, and refuses a name whose
project exists for something else; `change` sets `enabled`, which leaves the definition's file as it is, or the time, which keeps the file's comments; `delete` removes the definition and its state and keeps the project and its runs; `edit` puts the jobs back in
the empty queue of `from`. All need job control, and `create` and `edit` the
terminal too, since a queue holds any command. `create` with `replace` drops
comments of the definition's own only with `drop_comments`, as in WEB-96. A project's queue has a **Schedule…**
button for `create`, and the Scheduled page lists the queues with the other
kinds in one table and has **Schedule a queue**, which also picks the state
directory and the project, for `create`. The page of a schedule's project shows it above the queue
with the same actions, and says when jobs in that queue keep rounds from
starting; that of the project it was made from links to it. Implemented in
[internal/queueschedule](../internal/queueschedule/),
[definition.go](../internal/workflow/definition.go),
[internal/rounds](../internal/rounds/),
[schedules.go](../internal/webui/schedules.go), and
[web_app_scheduled_queues.js](../internal/webui/assets/web_app_scheduled_queues.js);
covered by `TestWebRunsAScheduledQueue`,
`TestWebScheduleMadeAgainWaitsForItsTime`,
`TestWebSchedulesAQueueOnlyWithTheTerminal`,
`TestWebListsTheQueuesToSchedule`, `TestWebSchedulesAnEmptyQueue`,
`TestWebRunsAScheduleOnce`, and
`TestWebRunsAWorkflowDefinitionWrittenByHand` in
[schedules_test.go](../conformance/05-web/schedules_test.go),
`TestJobsToRunOncePendUnderANameUsedBefore`, `TestARoundTurnsOffOnlyTheScheduleItIsOf`, `TestSchedulingAQueue`, `TestSchedulingAQueueFromTheScheduledPage`, `TestProjectPageShowsItsSchedule`, `TestTimeOfDayFallsDue`, and
`TestSubmitKeepsToItsOwnJobs`.

**WEB-101** With the terminal on, a program of this user that listens on a
port of the server's host opens through the Web UI's own port, at
`http://pPORT.localhost` with the port the browser reached the Web UI at. Every
socket that could answer a loopback connection to the port must be this
user's, looked up on the host before and after each connection, whatever a
shell printed; a port of another user, one nothing listens on, and the
server's own are refused with the reason. That name is not the Web UI's: its
requests reach no route of rotari, and it takes neither the Web UI's session
nor an API token, only a session for that one port that a ticket, usable once
within a minute, gives. A page there without a session goes to the Web UI and
comes back once signed in, through a page rather than a redirect since the
sign-in form allows no other site, when the port is in the list. The session ends
after 12 hours, on signing out, and when the port is removed, with its open
connections. Requests other than `GET` and `HEAD`, and WebSocket handshakes,
from another origin are refused. The program receives `localhost:PORT` as
`Host` and in its own pages' `Origin` and `Referer`, the browser's address in
`X-Forwarded-Host`, and none of rotari's cookies; a redirect to itself and its
cookies stay on the relayed name. `GET /_terminal/ports` answers the opened
ports, each `running`, `stopped`, or `unavailable` as looked up then, with its
program's name without arguments; they are kept per host in the master
directory until `POST /_terminal/ports/remove`. `POST /_terminal/ports/open`
takes a `port`, or an `address` of this host as printed, and answers the `url`
to open; `POST /_terminal/ports/find` answers which of the `addresses` given
run now. All are the terminal's, behind its checks, and open nothing for a
page at another address than a loopback one. The panel offers **Open** for an
address in new output, once for each start of a program.
Implemented in [port_relay.go](../internal/webui/port_relay.go),
[terminal_ports.go](../internal/webui/terminal_ports.go),
[internal/portlistener](../internal/portlistener/), and
[internal/openedports](../internal/openedports/); covered by
`TestTerminalRelaysAPort` and `TestTerminalPortsAreListedAcrossRestarts` in
[terminal_ports_test.go](../conformance/05-web/terminal_ports_test.go),
`TestTerminalPortOpensInBrowser` in
[terminal_ports_browser_test.go](../conformance/05-web/terminal_ports_browser_test.go),
and `TestTerminalPanel`.

**WEB-102** The list of ports (WEB-101) can be edited apart from the terminal
panel. `POST /_terminal/ports/add` puts a `port` in it, whether anything
listens there or not, with an optional `name` and `path`;
`POST /_terminal/ports/edit` replaces both for a listed port. A `name` has at
most 100 characters and no control characters, and a `path` is one on the port
itself. A port already listed, the server's own, and an edit of an unlisted one
are refused, and a refusal changes nothing. Opening a `port` goes to its
`path`; opening a printed `address` goes to that address's own and changes
neither. The list holds 50 ports: one more drops the first with neither name
nor path, and is refused when every one has either. The top bar's
**Ports (N)**, there only with the terminal on, counts the running ones and
opens the list; the terminal's own window, which has no top bar, has the button
in the terminal's bar. Implemented in
[terminal_ports.go](../internal/webui/terminal_ports.go),
[internal/openedports](../internal/openedports/), and
[web_shell.js](../internal/webui/assets/web_shell.js); covered by
`TestTerminalPortsAreAddedAndEdited`, `TestTerminalPortOpensInBrowser`,
`TestTerminalPanel`, and `TestStoreKeepsWhatTheUserSet`.

**WEB-103** A port (WEB-101) opens as a tab of `/_views/` (WEB-98) wherever a
view would: on a page with the Settings choice, unless it says browser tabs or
the click has Ctrl, Cmd, or Shift held. The tab's address is the Web UI's
`/_auth/port?port=N&next=PATH`, the `tab` that `POST /_terminal/ports/open`
answers beside `url`, so a reload gets a new session. One port has one tab,
named as the list names it; opening another path goes there in that tab. A
session that begins in a frame (`Sec-Fetch-Dest: iframe`) has a
`SameSite=None; Secure; Partitioned` cookie, and the browser is asked once
whether it kept it: if not, the tab links to a browser tab instead of coming
back for tickets without end. For such a session only, the program's
`X-Frame-Options` and `frame-ancestors` give way to one that allows the page
itself and the Web UI at `localhost` and `127.0.0.1`, the rest of its policy
stays, and its cookies get the same attributes. In every session, a request
that a page of another site makes, other than a navigation, is refused.
`/_views/` may frame `*.localhost` at its own port only with the terminal on
and over a direct loopback connection. Implemented in
[port_relay.go](../internal/webui/port_relay.go),
[view_tabs.js](../internal/webui/assets/view_tabs.js), and
[web_shell.js](../internal/webui/assets/web_shell.js); covered by
`TestTerminalPortInATab`, `TestTerminalPortOpensInBrowser`, and
`TestTerminalPanel`.

**WEB-97** `POST /api/probe-hosts/round` with `basedir` (a registered
basedir's ID), `executor`, `host`, and optionally `require_gpus`,
`require_cuda`, `require_cuda_init`, `require_free`, `require_writable`, and
`require_readable`, the fields of a `probe_target` (CLI-48, CLI-62), submits
one probe of that host as `rotari probe-hosts` (CLI-63) does with its
defaults, recorded in that basedir, and answers the round with its `run_id`.
It refuses `not_checked` and `host_unconfirmed`, which are no checks. Any
executor of `probe-hosts` is taken; `local` probes the host the server runs
on, so another `host` is refused.
With `dry_run` it answers only the plan. It needs job control, a read-only
server answering 403, but not `--allow-exec`, which is for rounds
nobody confirms. An unknown field, a missing or invalid one, an unknown
basedir, and a host the scheduler reports unusable, named with its state, are
refused with 400 and submit nothing. The Host report page shows Probe now for
each host with a `probe_target`, flagged or not, and a run page beside each
suggested host with one, and under it the causes the probe does not check,
which the confirmation repeats. The executor chosen beside the button starts
as the target's, or as none when no job recorded one, and a choice stays
through a refresh. A click reads the plan, shows the host, checks,
scheduler options, and the state directory that records it, and submits only
once confirmed, exactly what was shown though the page refreshed meanwhile, a
click meanwhile doing nothing; it then links the run, or
shows why the server refused. A static export has no button. Implemented by
`handleProbeRound` in [probe_round.go](../internal/webui/probe_round.go) and
[web_app_probe_hosts.js](../internal/webui/assets/web_app_probe_hosts.js);
covered by `TestWebProbesOneHost` and
`TestWebProbesOneHostWithAnotherExecutor` in
[conformance/05-web/probe_round_test.go](../conformance/05-web/probe_round_test.go)
and `TestProbeNowButton` in
[probe_round_page_test.go](../internal/webui/probe_round_page_test.go).

**WEB-77** `/api/usage` refuses, with 400 and the reason, what `rotari usage`
refuses (no `by`, an invalid or repeated key, an invalid `since`, `estimate`
without exactly `by=script`, a project in none of the basedirs), and also an
unknown or repeated parameter, a `success`, `estimate`, `attempts`, or
`refresh` value that is not a boolean (`true`, `false`, `1`, `0`), an empty
`project`, and a `basedir` ID that is not registered or no longer
exists; `run` must not be empty, requires `project`, and an unknown run is
refused; any method but GET is 405. It only reads, so it is served with and
without `--allow-control`. `/usage/` is the Usage page, linked from the
sidebar's Views, Recent jobs' included, and from each project's page, which
opens it on that project (`basedir` and `project`); a static export has no
Usage page and hides those links. Covered by `TestParseUsageRequestRejectsInvalidQueries` in
[usage_test.go](../internal/webui/usage_test.go) and
`TestUsageAPIRejectsInvalidRequestsAndServesThePage` in
[conformance/05-web/usage_test.go](../conformance/05-web/usage_test.go).

The Usage page ([web_app_usage.js](../internal/webui/assets/web_app_usage.js))
lays out that response and computes no figure of its own. Its choices are its
URL's query parameters, the API's: two grouping keys (the window's tag keys,
then `project`, `script`, `stage`, `job name`, `run-id`, and `job-id`), a
window of 7, 30, or 90 days or a custom `--since` duration, one registered
basedir or all, a project, a run, and successful attempts only. Without a
grouping in the URL it groups by the first tag key in
the window, or by project when there is none, and writes that choice to the
URL. Each group's bar splits its selected measure by outcome (succeeded,
failed, other). Unknown CPU/GPU counts and their wall time are shown beside
the chart but are not plotted as resource-hours. A table repeats the CLI's
columns and total, and a group expands to its attempts (`attempts=true`), each
linked to its run page with the job selected. The page says when the report
was computed. While it waits it shows "Computing usage…": with the turning
rotari mark in place of the chart and table when it has no report to show, and
otherwise beside Refresh with the last report dimmed. It offers Refresh
(`refresh=true`), names a registered basedir that no longer exists, and shows
the `rotari usage` command for the same table. Covered by `TestUsagePage` in
[usage_page_test.go](../internal/webui/usage_page_test.go) and
`TestReportPagesShowLoading` in
[report_loading_test.go](../internal/webui/report_loading_test.go).

**WEB-79** The Usage page's `metric` URL parameter selects wall time (the
default), CPU core-hours, or GPU hours; it is not sent to `/api/usage`.
Unknown CPU/GPU counts and their wall time are shown beside the chart but are
never plotted as resource-hours. Covered by `TestUsagePage` in
[usage_page_test.go](../internal/webui/usage_page_test.go) and by the
page-serving check in `TestUsageAPIRejectsInvalidRequestsAndServesThePage`
in [conformance/05-web/usage_test.go](../conformance/05-web/usage_test.go).

**WEB-80** Each live and static run page's job row shows the selected
attempt's CPU and GPU resource-hours when those columns are enabled, plus the
job's total across attempts in this run when retried. CPU count is an
auto-visible column; resource-hour columns start hidden. Run summary totals
include only attempts executed in the run and report unknown resource counts
and attempts that cannot be measured (CLI-45);
carried rows can show the origin attempt's usage but do not add it again. The
live run summary links to Usage
scoped to the run; static export shows totals without the link. The figures
use `jobstatus.RunUsage`, so they match `/api/usage` and `rotari usage`.
Covered by `TestWebRunJobsTable` in
[`internal/webui/run_jobs_test.go`](../internal/webui/run_jobs_test.go) and
[`TestRunPageUsageMatchesUsageReport`](../conformance/05-web/usage_test.go).

**WEB-81** The Usage page's Project selector lists projects across its chosen
state directories (with duplicate names identifying how many directories
contain them); the Run selector lists that project's runs newest first and
is disabled when the project does not identify one state directory. A project
absent from a newly selected state directory resets to All projects with an
explanation; project-list failures name the problem and retain a text-entry
fallback. Run and job groups are labelled and link to their run page. Covered
by `TestUsagePage` in
[`internal/webui/usage_page_test.go`](../internal/webui/usage_page_test.go)
and the project/run picker endpoint checks in
[`TestUsageAPIRejectsInvalidRequestsAndServesThePage`](../conformance/05-web/usage_test.go).

**WEB-78** `GET /api/queue-estimates?project_name=P` (optional `refresh`)
estimates, for the mount's basedir, each job in P's queue as `rotari run
--dry-run --json` does when it would execute every queued job (RUN-31):
`{"computed_at", "jobs": [{"job_id", "array_group", "estimate"}],
"total_estimate"}`, one entry per job and array task in queue order, an array
task naming its array in `array_group`, from the successful attempts of every
project in the basedir, with the total as if every job ran at once (no
concurrency limit, reported as `concurrency` 0).
A job without successful history has a null `estimate`, and the total is then
null. It shares WEB-76's one-minute cache of the history. A project that does
not exist, a missing `project_name`, or an unknown or repeated parameter is
400. A project page's queue shows each job's estimated median (with range,
sample count, and match level, or the range of an array's task medians), and
below it the total, saying that a run skips jobs whose result it can carry;
it asks again when the queue changes, when one of the project's runs starts
or finishes (then with `refresh=true`), or after a minute, and writes the
answer into the table without redrawing it. A static export shows no estimates. Implemented by
`handleQueueEstimates` in [usage.go](../internal/webui/usage.go); covered by
`TestQueueEstimatesAPIListsQueuedJobsAndArrayTasks` in
[usage_test.go](../internal/webui/usage_test.go), `TestQueueEstimates` in
[usage_page_test.go](../internal/webui/usage_page_test.go), and
`TestQueueEstimatesMatchTheRunPreview` in
[conformance/05-web/usage_test.go](../conformance/05-web/usage_test.go).

## Asset layout

Web assets live under `internal/webui/assets/`:

```text
internal/webui/assets/
├── web_template.html
├── web_tokens.css
├── web_views.js
├── view_tabs.html
├── view_tabs.css
├── view_tabs.js
├── web_shell.js
├── web_styles.css
├── web_shell.css
├── web_app_core.js
├── web_app_actions.js
├── web_app_logs.js
├── vendor/
│   ├── codemirror.min.js
│   ├── codemirror-license.txt
│   ├── highlight.min.js
│   └── highlightjs-license.txt
├── web_app_highlight.js
├── web_app_previews.js
├── web_app_markdown.js
├── web_app_artifacts.js
├── web_app_tables.js
├── web_app_charts.js
├── web_app_matrix.js
├── web_app_graph.js
├── web_app_run_links.js
├── web_app_notifications.js
├── web_app_search.js
├── web_app_bootstrap.js
├── web_static_bootstrap.js
├── jobs_template.html
├── web_info_styles.css
├── favicon-dark.svg
├── favicon-light.svg
└── fonts/
```

`assets.go` embeds these files. The JavaScript files are concatenated in this
order and delivered as one script; they intentionally share the global scope:

1. `web_app_core.js`
2. `web_app_actions.js`
3. `web_app_logs.js`
4. `vendor/highlight.min.js`
5. `web_app_highlight.js`
6. `web_app_previews.js`
7. `web_app_markdown.js`
8. `web_app_artifacts.js`
9. `web_app_launches.js`
10. `web_app_tables.js`
11. `web_app_charts.js`
12. `web_app_matrix.js`
13. `web_app_graph.js`
14. `web_app_run_links.js`
15. `web_app_notifications.js`
16. `web_app_search.js`
17. `web_app_activity.js`
18. `web_app_bootstrap.js`

The local Highlight.js browser bundle is generated from the pinned
`@highlightjs/cdn-assets` package (`package.json` and `package-lock.json`) by
[`scripts/build_highlight.js`](../scripts/build_highlight.js). Run
`npm run build:highlight` after changing its version. The bundle is embedded
in the Web UI, served to Tableviewer pages, and copied to Tableviewer static
snapshots; no CDN is required. Its BSD-3-Clause notice is available at
`/highlightjs-license.txt` and is copied into static exports.

The Table viewer's editor (WEB-117) uses CodeMirror, bundled from the packages pinned
there by [`scripts/build_editor.js`](../scripts/build_editor.js) with the names listed in
[`scripts/editor_bundle.js`](../scripts/editor_bundle.js). Run `npm run build:editor`
after changing either. Only live Table viewer pages load it, when a file is first
edited; the licenses of its packages are at `/tableview/codemirror-license.txt`.

This sequence is dependency order, not JavaScript module isolation: the
highlighter and PDF helper precede the Markdown renderer and artifact view.
`web_app_notifications.js` must load before `web_app_bootstrap.js`:
it wraps the global `refresh()` function, and bootstrap both calls `refresh()`
immediately and passes it to `setInterval`, so the wrap must already be in
place by then.

Colours and typefaces come from `web_tokens.css`: light values on `:root`,
dark values when the OS prefers dark and the viewer has not chosen light, or
when the viewer chose dark. Stylesheets and scripts set no colour literal and
name fonts only through `--font-sans` and `--font-mono`
(`TestStylesAndScriptsTakeColoursFromTokens`,
`TestStylesheetsTakeFontsFromTokens`). `web_shell.js` is inlined in `<head>`
of both page templates. It applies the viewer's System / Light / Dark choice,
kept per browser, before the page is drawn (`TestWebThemeChoice`), and runs the
page frame: the Settings menu, the navigation drawer, and the sidebar's width
(`TestWebShellMenuAndDrawer`). The fonts
are IBM Plex Sans and Mono, IBM's Latin-1 WOFF2 files under the SIL OFL
([fonts/README.md](../internal/webui/assets/fonts/README.md));
[fonts.go](../internal/webui/fonts.go) serves them and their licence under
`/fonts/` with `/web_fonts.css` and writes them once at a static export's
root (`TestLiveServerServesEmbeddedFonts`, `TestStaticExportWritesFontsOnce`).

A status is shown as a pill whose tone (ok, bad, run, warn, off) names its
colour and icon. `statusTones` in
[internal/webui/status.go](../internal/webui/status.go) is the only
status-to-tone rule: Go renders the Recent jobs page with it and injects it
into the application script, which normalises labels the same way
(`TestStatusToneMatchesInGoAndJS`).

A table renderer emits its table whole: columns, labels, and an `Actions`
cell built with `actionsCell` in `web_app_core.js`, whose buttons carry their
arguments in `data-` attributes. The cell is last in a row, except on the
project's queue table, where it comes first beside the row's editors. No later render step renames,
moves, or restyles a table's columns, and the run page's sections are drawn
whole by `renderRunGraphics` in `web_app_charts.js`. Of those sections the
failure causes section, the links (WEB-110), and the job timeline start open and the others closed;
one the viewer opens or closes stays so in that browser (`runSectionOpen`).
The failure causes section is drawn only for a run with failed or blocked
jobs and shows the run's `lineage_summary.failures` groups (CLI-4) as they
come: it does not regroup jobs. A cause's Select button checks exactly that
cause's jobs, and only the project's latest run, once finished, shows each
cause's retry preview, selected as the CLI's `retry:` hint selects it
(`TestWebRunPageShowsFailureCauses`). Below the causes it shows each host's
suggestion from `lineage_summary.nodes` (CLI-48), with Probe now (WEB-97)
where it has a `probe_target`. The load average section's
heading names the host its samples come from, the run's supervisor host
(`context.hostname`), as `Load average (HOST)`, and is `Load average` for a
run that recorded no host (`TestWebRunJobsTable`). Layout lives in the
stylesheets; only data-driven sizes and colours are set inline.

The static export bootstrap is kept separately in `web_static_bootstrap.js`
because it provides the static fetch and routing adapters used only by
generated pages. It is formatted as ordinary JavaScript, then receives the
generated state, logs, and reports during export.

`/jobs/` is server-rendered from the same `joblist.Collect` path
([internal/joblist](../internal/joblist/joblist.go)) as `rotari jobs`:
it includes running jobs and jobs completed within the preceding 24 hours by
default, or up to the latest run when that ended earlier, and the live page
selects other windows and ranges as WEB-23 describes. Its static equivalent is
`jobs/index.html`, which lists that default with no range bar; preserve that page whenever changing the Web export layout.

The All projects and Recent jobs pages load the same page-frame stylesheet,
`web_shell.css` (sidebar, top bar, and status pills); static Web exports
include it beside each generated application page. Keep shared frame changes
in that asset rather than duplicating them in the page-specific stylesheets. `TestWebSidebarStylesAreSharedWithJobsPage`
and `TestGenerateStaticWebWritesProjectPages` in
[internal/webui/webui_test.go](../internal/webui/webui_test.go) cover the shared
asset and static copies.
The shared page frame uses the full viewport width without a maximum-width
cap, including in static exports; content padding and the mobile navigation
drawer remain in place (`TestWebShellUsesFullWidth` in
[internal/webui/shell_test.go](../internal/webui/shell_test.go)).

The live Web UI sidebar is hierarchical: registered basedirs (plus the
startup `--basedir`) contain projects, and projects contain runs. Other than
History search, users choose a project from the selected basedir's tree.
`/api/state` is a lightweight index: it lists project names,
run counts, the latest and immediately preceding run summaries, and running-lock
metadata without loading project queues or completed run details. The
preceding summary updates a project expanded in the sidebar when a new run
starts as the previous one ends, since the poll reloads only the selected
project. It also has the full details of currently running runs across the
selected basedir, which update an open run page. Opening
a project loads its queue and run summaries through `/api/project`; opening a
completed run loads its jobs, attempts, context, and timeline through `/api/run`.
A path under `/api/` that names no route answers 404, not the page. Completed run details are cached in the browser for that
session and are not polled again. These API routes are bound to the basedir in
the URL mount. The cross-basedir `/api/history-search` route is the exception:
it accepts only basedir IDs from the registered allowlist. The mount identifier resolves
only to the startup basedir or a basedir in the read-only registry list;
unlisted IDs are not accepted. The static export remains a complete
single-basedir snapshot and has no basedir switching. Covered by
[`TestWebStateLoadsProjectAndRunDetailsOnDemand`](../internal/webui/webui_test.go),
[`TestWebSwitchesBetweenRegisteredBasedirs`](../internal/webui/webui_test.go),
and [`TestWebSidebarLazilyListsProjectsInOtherBasedirs`](../internal/webui/webui_test.go).

Both page kinds share one frame. A top bar holds breadcrumbs (the basedir,
then the project and run), the notification toggle, Refresh, and a Settings
menu with the theme choice and, on application pages, the config and
notification config actions, and at its foot which rotari serves the page
(WEB-37); the page title and its facts follow. The top bar's buttons lead with
an icon when the bar has room for them, drawn by `web_shell.css` alone, so a
button's text and accessible name have no part of it. Until the first `/api/state`
answer is drawn, the title, its facts, and the breadcrumbs are empty and the
content shows a loading indicator, so no page is titled as another (such as
`All projects`) while loading; a first answer that is an error titles the page
`Could not load rotari state` above the server's message
(`TestWebPageShowsLoadingUntilFirstState` in
[page_loading_test.go](../internal/webui/page_loading_test.go)). Home keeps
the same indicator, as `Loading Home…`, until this server's facts and its
basedirs first load, and shows its panels only then
(`TestHomeShowsLoadingMarkUntilFirstLoad` in
[home_loading_test.go](../internal/webui/home_loading_test.go)). The sidebar
starts with Views (Home on a live server, then History search), then Recently viewed (WEB-99), then the basedir list. Below 760px wide the
sidebar is a drawer opened from the top bar, and no page scrolls sideways.

The basedir list is introduced by a `Registered basedirs` heading so the tree
is self-describing. Each basedir entry is collapsible and only the basedir
currently mounted starts expanded; collapsing or expanding another entry is a
user choice the sidebar keeps. An entry, the breadcrumb naming a page's
basedir, and the history search's basedir choice label the basedir by its parent directory in bold and its own name,
with the full path in its tooltip, because basedirs usually share a name such
as `.rotari-state`; `newWebBaseDir` in [assets.go](../internal/webui/assets.go)
computes the label once for both page kinds
(`TestNewWebBaseDirLabelsByParentAndName`). The entry's own link opens the
basedir's All projects page, and an expanded entry lists its projects directly
beneath it, with no All projects row of its own: the link already stands for
that page, and carries its sticky-note dot and its terminal-shell mark.
`Recent jobs`, which lists every basedir
(WEB-93), is one of the Views. The sidebar scrolls independently of the page body, preserves its
manually selected position during background refreshes, and remembers the
position per basedir. A separator at the sidebar/content boundary is shown on
hover and can be dragged to resize the sidebar; a label too long for the
width ends with an ellipsis. These rules apply to both the application page
and the server-rendered Recent jobs page.

**WEB-104** The application pages, live and exported, have one tooltip, for
the element the pointer rests on or the keyboard focuses. It shows an
explanation from the list in
[web_app_tooltips.js](../internal/webui/assets/web_app_tooltips.js) (sidebar
views, top bar, a run's and job's buttons, queue rows, column headings), what
a status pill's status means, or else the element's `title`. An explanation
takes a title's place, except on a disabled element, whose title gives the
reason and follows it. While an element has the tooltip its `title` is empty,
so that the browser shows none, and it is back, with any change the page made
meanwhile, once the pointer or focus leaves. The tooltip stays when a poll
draws the page again under a resting pointer, and closes on a key or a press.
It is not shown for touch or in a terminal's screen. **Explain what the
pointer is on** in Settings, kept per browser, turns it off, and the browser
then shows the titles. Recent jobs and the other pages with a frame of their
own do not have it. Covered by `TestTooltipsShowTitlesAndExplanations` and
`TestTooltipHelpNamesElementsThePagesHave` in
[tooltips_test.go](../internal/webui/tooltips_test.go), and
`TestTooltipsExplainInBrowser` in
[tooltips_browser_test.go](../conformance/05-web/tooltips_browser_test.go).

**WEB-99** Between Views and the basedir list, the sidebar of the live
application pages and of Recent jobs has **Recently viewed**: the project and
run pages last opened in this browser, newest first, so the first is the one
opened before the page shown, which is left out. Opening a listed page again
moves it to the front rather than listing it twice; a refresh of the page does
not. Pages of every basedir are listed together, one of a basedir other than
the page's own labelled with it and each with its project's and run's
identicon, but only basedirs in the page's own list, so
servers that share an address do not link into each other's. The list
shows five until **Show all** and keeps 30, in the browser's local storage
only: the server neither receives nor stores it. A run or project page that
answers Not found is dropped. The section is absent until it has an entry, and
a static export records and shows nothing. Implemented by
[web_app_recent_views.js](../internal/webui/assets/web_app_recent_views.js);
covered by `TestWebSidebarListsRecentlyViewedPages` in
[conformance/05-web/recent_views_test.go](../conformance/05-web/recent_views_test.go).

**WEB-106** Each basedir row and each project row of the sidebar, on the main
pages and Recent jobs, has a notification bell, a checkbox, and so has each
queue and probe row of the Scheduled page, for the project its rounds run in
(all probes of a basedir share one). The server keeps the bells (NOT-13), so
they survive a restart and are the same in every browser. `GET
/api/notifications` answers those that are off as `muted` (`basedirs`, a list
of IDs, and `projects`, names by basedir ID) and whether the server switches
them as `can_switch`; `POST /api/notifications/bells` with `{"bells":
[{"basedir": ID, "project": NAME, "off": BOOL}]}`, `project` left out for the
basedir's own, switches only those named. It answers 403 without control, and
400 for an unknown basedir, an invalid project name, or a missing `off`. A page
draws no bell until it has read them, so a static export has none, and draws
them again on every poll. A project's bell is disabled, its own setting kept,
while its basedir's is off, and a read-only server's bells are all disabled. A switch
that cannot be saved goes back with the error. When more than one basedir is
listed, a bell beside the `Registered basedirs` heading turns every basedir's
on, or off when all are on, and shows a mixed state while only some are; it
leaves the projects' own. Implemented in
[notifications.go](../internal/webui/notifications.go) and
[web_shell.js](../internal/webui/assets/web_shell.js)
(`paintNotificationBells`); covered by `TestNotificationBellsStopEveryChannel`,
`TestNotificationBellsApplyBeforeTheInboxLimit`,
`TestNotificationsFollowBellsAndProjectSettings`,
`TestNotificationInboxAnnouncesOnlyNewEntries`,
`TestWebSidebarLazilyListsProjectsInOtherBasedirs`, and
`TestWebJobsPageTogglesAllBasedirNotifications`.

**WEB-12** `rotari web` reads the registered basedir list at startup and
rereads the basedir registry on every page load and on `GET /api/basedirs`,
which the Refresh button calls. A basedir registered or unregistered after the
server started therefore appears or disappears without a restart. A mount
whose basedir ID is not listed rereads the registry once before answering 404,
so a page opened directly at a newly registered basedir is served. When the
reread fails, `/api/basedirs` answers 500 and the previous list stays. The
ways to update the application page are ordered; each reads everything the
one before it reads:

1. The 2-second poll reads `/api/state`, the selected project when its
   revision changed, and the run details it needs. It does not reread the
   basedir list.
2. Refresh also reloads the selected project whatever its revision, rereads
   the basedir list, and drops the other basedirs' cached project lists, so an
   expanded basedir lists its projects again.
3. Reloading the page also discards every browser-side cache and the
   sidebar's expansion state.
4. Restarting `rotari web` also rereads its options and configuration.

The Recent jobs page's Refresh reloads the page. Covered by
[`TestWebRereadsRegisteredBasedirsWithoutRestart`](../internal/webui/basedir_reload_test.go),
[`TestWebRefreshButtonRereadsBasedirs`](../internal/webui/basedir_reload_test.go),
and [`TestWebListsBasedirsRegisteredAfterStart`](../conformance/05-web/basedir_reload_test.go).

## Web server and control-plane security

- `web` binds `--host`/`--port`, defaulting to `127.0.0.1:8787`.
- A busy default port scans upward for a free port. An explicit port,
  including `--port 0`, never falls back and fails immediately if unavailable.
- The actually bound address is reported after listener creation. A
  non-loopback host produces a warning when the server has no Web UI token,
  which only a read-only server (`--allow-control=false`) can lack (WEB-84).
- `--auth-token` or `ROTARI_WEB_AUTH_TOKEN`, or with job control the token
  generated without them (WEB-84), protects every live Web route with
  a login form and a revocable 12-hour session cookie; API clients authenticate
  with `Authorization: Bearer TOKEN` or `X-Rotari-Token: TOKEN`. Basic
  authentication is not supported. Browser login and session use require
  HTTPS (TLS, or `X-Forwarded-Proto: https` from a TLS-terminating proxy) or
  a direct loopback connection: a loopback client addressing a loopback
  `Host` (`localhost`, `127.0.0.1`, `[::1]`) with no `Forwarded`,
  `X-Forwarded-*`, or `X-Real-Ip` header, whose plain HTTP never leaves the
  host. The session cookie has the `Secure` attribute, except on that direct loopback
  connection, where Safari would discard it; see
  [why](../docs/SECURITY.md#why-the-session-cookie-has-no-secure-on-direct-localhost). API token authentication
  does not encrypt HTTP traffic and must only be used over a trusted network
  or HTTPS. The notification
  settings form masks a saved webhook URL in its input and never returns that
  URL in the read API response, but masking is only a visual safeguard: a URL
  entered in the form is sent to the Web server over the current HTTP
  connection when saved. Use HTTPS through a trusted reverse proxy for browser
  sessions; do not treat the password-style field or auth token as transport
  encryption.
- A non-loopback listener also exposes registered basedir paths; the warning
  without an auth token includes that path information.
- `loadWebState` ([internal/webui/webui.go](../internal/webui/webui.go))
  exposes `active_runs` and `interrupted_runs` owner collections and
  `servers` with supervisor instance IDs. Compatibility singular owner and
  server fields are populated only for one corresponding owner/instance.
  All open runs remain in the lightweight index beside the newest two;
  selected-run polling follows active-set membership, not `last_run_id`.
  The overview counts running/interrupted runs, and the runtime banner lists
  owners, supervisors and unresolved interruptions. These projections use
  shared inspection; they do not infer that `state.lock` is held from its
  existence. Whole-project deletion stays disabled while any run is open.
  Covered by
  [concurrent lifecycle conformance](../conformance/02-lifecycle/concurrent_runs_test.go)
  and [API/DOM tests](../internal/webui/run_status_test.go).
- A supervisor has no control surface of its own: only the `run` command that
  started it can send it requests, over inherited pipes, so reaching it does
  not depend on `ROTARI_PRIVATE_STATE` or on socket permissions.
- Web mutating routes are gated by `allowControl`, enabled by default and
  configurable with `--allow-control` or `ROTARI_WEB_ALLOW_CONTROL`. Every
  request that is not `GET` or `HEAD` first passes the cross-site checks of
  WEB-83, whatever the flags.
  `--allow-control=false` rejects them with `403` before reading request bodies
(after WEB-83's checks).
  Read-only `GET` routes and the read-only `POST /api/history-search` remain
  available.
- Web state exposes only whether an environment variable is set. Raw values
  never cross the HTTP boundary; `Value` is populated only by the local
  `rotari env` CLI command.

**WEB-83** A live `rotari web` wraps its handler in `WithControlGuard`
([launch_guard.go](../internal/webui/launch_guard.go)) whatever its flags.
Every request other than `GET` or `HEAD` gets 421 unless its `Host` is
`localhost`, `127.0.0.1`, `[::1]` (any port), a specific `--host`, or an
`--allowed-host` name; 403 unless its `Origin` equals its own scheme and host,
or it has no `Origin` and sends `X-Rotari-Token` or `Authorization: Bearer`,
which a browser never adds by itself (Basic authentication, which a browser
resends, does not count, and a missing `Origin` is never taken as
same-origin); and, for the control API, `/api/` and `/_server/`, directly or
under `/_basedir/ID/`, 415 unless its `Content-Type` is `application/json`,
which a form or simple cross-site request cannot send without a CORS
preflight that the server never grants. The checks come before the token, so
they hold for a signed-in browser, and before any handler reads the body.
`--allowed-host` therefore applies without `--allow-exec` or
`--allow-terminal` too. With either of those, `WithExecGuard` still applies
WEB-14's wider checks. The Web UI's own requests send JSON from their own
origin. Covered by `TestWebRefusesCrossSiteStateChanges` in
[conformance/05-web/control_guard_test.go](../conformance/05-web/control_guard_test.go),
with each check in `TestControlGuardRefusesCrossSiteRequests` in
[internal/webui/control_guard_test.go](../internal/webui/control_guard_test.go).

**WEB-84** Job control can change what runs, including the command rotari
runs at a run's end, and every user of a host can reach its loopback ports. So
with job control, on by default, a live `rotari web` requires the Web token on
every route, as WEB-13 and WEB-34 do for launching and the terminal. Without
`--auth-token` or `ROTARI_WEB_AUTH_TOKEN`, it generates one and prints on
stderr, once when it starts, a URL `http://HOST:PORT/_auth/login?token=TOKEN`
(an unspecified listen address as `127.0.0.1`) and the token, with the
sign-in user name. `GET /_auth/login?token=TOKEN` over HTTPS or a direct
loopback connection signs the browser in as the login form does and
redirects to `next` (default `/`), so the token leaves the address bar, with
`Referrer-Policy: no-referrer`; a wrong token gets the login form with 401 and
no session, and the token is never echoed or recorded (WEB-35). A configured
token is never printed: the notice names `TOKEN` in its place. `rotari web
--detach` prints the URL with the address the server listens at, and the
detached server's log never holds it. Only `--allow-control=false` serves
without a token, and then only when none is set. Covered by
`TestWebControlRequiresATokenAndPrintsASignInURL` in
[conformance/05-web/control_guard_test.go](../conformance/05-web/control_guard_test.go)
and `TestSignInURLStartsASession` in
[internal/webui/control_guard_test.go](../internal/webui/control_guard_test.go);
implemented in [auth.go](../internal/webui/auth.go) and
[cmd/rotari/web.go](../cmd/rotari/web.go).

**WEB-35** Each live `rotari web` and `rotari tableview` listener appends a
`server_start` record to the private, bounded
`<masterdir>/web-events.jsonl`, naming its command, PID, version, executable
SHA-256 and modification time, bound host and port, authentication source,
and its applicable control, notification, terminal, launch, artifact-root,
and registered-basedir counts or flags. Servers protected by a token also
record allow-listed decisions for sign-in, refused sign-in transport,
missing browser sessions, rejected API credentials, and sign-out, including
only the outcome, transport class, bounded user agent, and whether an accepted
cookie was `Secure`. They never record a credential or cookie value, submitted
user name, URL, path, query, `next`, forwarding header value, client address,
or artifact-root path. Records are single-write JSON Lines, rotate at 1 MiB,
rate-limit each authentication event kind with the suppressed count on its
next record, and never make a request fail or wait for filesystem I/O; the
first write failure is warned once. Static exports record nothing. Implemented
by [`internal/weblog`](../internal/weblog/) and
[`internal/webui/auth.go`](../internal/webui/auth.go); the binary and secret
boundary are covered by `TestBugReportNeverIncludesSecrets` in
[`conformance/03-interfaces/bug_report_test.go`](../conformance/03-interfaces/bug_report_test.go),
with event, limit, concurrency, and failure cases in
[`internal/weblog/log_test.go`](../internal/weblog/log_test.go) and
[`internal/webui/auth_events_test.go`](../internal/webui/auth_events_test.go).

## Config viewing and generation

The Web config view, generation, and save contracts are described with the
rest of config handling in
[01-resolution-and-config.md](01-resolution-and-config.md#configuration-files).

## Desktop notifications

**WEB-21** The live main and Recent jobs pages keep an in-page inbox,
implemented once in [web_shell.js](../internal/webui/assets/web_shell.js), of
the notifications runs recorded under the master directory (NOT-2). Every two
seconds, and at once when a bell is switched, the page reads
`GET /api/notifications`
([notifications.go](../internal/webui/notifications.go)). The
server answers the latest 50 entries of the registered basedirs and projects
whose bells are on (WEB-106), newest first, each after its basedir's
cleared cursor, naming its basedir ID and rendered with its project's current
`[browser]` settings by `notificationlog.Entries`, plus the read and cleared
cursors of each basedir and a description of each record it could
not read, which the inbox shows. With the `link` field, an entry's `url` is its
run's page under its basedir, with `?job_id=` when the entry shows exactly one
job and no run event, so the page focuses that job's row (an array task's own
row); desktop notifications open the same URL. A cursor is a record's creation time and ID;
each basedir has its own pair in `inbox-state.json`, and an entry after its
basedir's read cursor is unread. Opening the inbox moves the read cursor of
each basedir it shows to that basedir's newest shown entry, and **Clear
notifications** moves both cursors there, through
`POST /api/notifications/state` with `{"basedirs": {ID: cursors}}`; other
basedirs' cursors do not move, so a basedir whose bell is turned on later
still shows its unread entries. A project has no cursors of its own: reading or
clearing its basedir's entries while its bell is off covers its records up to
then. The server only moves cursors forward, so
pages using the same master directory share them across reloads and
restarts. Without control (`--allow-control=false`) that POST answers 403 and
the page keeps its own cursors until it is reloaded. Entries are announced to
screen readers and shown as desktop notifications only when they first appear
in a later read with the same bells, so history present when
the page loads, or when a bell is turned on, never pops up. The inbox works
without the desktop API, permission, secure context, or desktop on/off
setting. Static exports have no inbox. Covered by
`TestNotificationInboxWithoutDesktopAPI` and
`TestNotificationInboxAnnouncesOnlyNewEntries` in
[run_notifications_test.go](../internal/webui/run_notifications_test.go), and
`TestNotificationsListSelectedBasedirsWithProjectSettings` and
`TestNotificationStateIsPerBasedirSharedAndNeedsControl` in
[notifications_test.go](../internal/webui/notifications_test.go). The built
binary is checked by `TestWebNotificationInboxWithoutDesktopPermission`,
`TestWebInboxShowsNotificationsRecordedWhileClosed`, and
`TestWebInboxLinksASingleJobToItsRow` in
[notifications_test.go](../conformance/05-web/notifications_test.go).

`rotari web` and the run processes never talk to each other directly: runs
append records and the server reads them per request. The pages detect no
events themselves; besides the runs' own records, the inbox gets the
interrupted, unresponsive, and responsive runs that a coordinator-list
checker, the server included, finds (NOT-4, NOT-6, NOT-9). A run reports a job once its retries end, as a failure
when its exit code is not 0 (including blocked jobs and jobs cancelled before
they start), and its own completion as a success only when its exit code is
0; events within one batch window share one entry (NOT-1).

Which events are shown comes from `notifications.toml`, whose `[browser]`
section uses the same keys and field vocabulary as `[webhook]` but holds its
own values. The server reads each record's project settings when it renders
the inbox, so a saved or reloaded file applies to open pages, and to entries
already recorded, on their next read without restarting the process.
`browser.job_failure`, `browser.job_success`, `browser.run_failure`, and
`browser.run_success` select the events, `browser.max_jobs` bounds the failed
and the succeeded jobs listed per entry, and the body is truncated at 1000
characters. `rotari web` still validates its basedir's file at startup. The
static export has no server to read, save, or reload those files, so it
offers neither the notification editor nor live notifications.

The permission itself (`Notification.permission`) cannot be revoked from
JavaScript once granted, so the global on/off toggle is a separate
`localStorage` flag (`rotari-notifications-enabled`) checked before showing
each notification; it does not touch the browser's actual permission grant.
The toggle shows on only while that permission is granted and the flag is on.
Because a browser can withdraw a granted permission while a page is open
(Chrome does for sites with many rarely clicked notifications), both pages
redraw the toggle through `watchNotificationPermission` in
[web_shell.js](../internal/webui/assets/web_shell.js) when the page becomes
visible or focused and when `navigator.permissions` reports a change, and
before each desktop notification, so it never keeps saying on while popups are
withheld. Covered by `TestNotificationToggleFollowsRevokedPermission` in
[run_notifications_test.go](../internal/webui/run_notifications_test.go).
`--notifications`/`ROTARI_WEB_NOTIFICATIONS` (`webui.Options.Notifications`,
injected into the app bundle and the Recent jobs page) only seeds the
toggle's starting value for an origin that has never set the `localStorage`
flag; an explicit prior toggle click always wins. The static Recent jobs page
shows this local toggle too, but does not poll for live job events.

When the page cannot use notifications, because it is not a secure context
(plain HTTP from a non-loopback host) or the site's permission is denied, the
toggle on both the application and Recent jobs pages stays visible but
disabled, and its title gives the reason from `notificationUnavailableReason`
in `web_shell.js`. Covered by
`TestNotificationToggleExplainsWhyItIsUnavailable`.

## Recovering interrupted runs

**WEB-25** The live server previews and applies `rotari unlock` (SAFE-4)
for one project of the basedir in its URL mount through `project.Unlock`, as
the MCP preview and apply tools do
([unlock.go](../internal/webui/unlock.go)).
`GET /api/unlock?project_name=NAME[&run_id=ID][&assume_stopped=true]` is a
dry run: it answers the `UnlockResult` (`run_id`, `action`, `coordinator`,
`repair` with each execution's evidence, `allowed`, `refusal_code`,
`revision`, and the rest), plus `refusal` (the CLI's explanation) when
refused and `rerun_command` (`project.RerunCommand`) for a release. A
project with no interrupted run answers `allowed: true` and no `run_id`.
`POST /api/unlock` with `project_name`, optional `run_id`, the preview's
`if_revision` (required), and `assume_stopped` applies it; a refusal or a
changed project answers 409 with the result and `error`, a read-only server
answers 403, and an invalid name (`/` or `\`) or missing project answers
400. Neither route stops jobs.

The run page's toolbar and each interrupted run's row on the project page
have **Recover…**, which opens a dialog with the preview: Finalize or
Release, the coordinator's state and reason, each managed execution's state,
reason, source, and observation time, and the refusal. `coordinator_live`
and `execution_active` keep the apply button disabled. For
`coordinator_unknown` and `execution_unknown` it offers a tick ("I confirmed
that the coordinator and all of the run's jobs have stopped"); ticking it
previews again with `assume_stopped=true`, and only then can the user apply.
The apply sends the preview's revision and the tick; a 409 asks for a new
preview. After a release the dialog names the rerun command and starts
nothing. Covered by `TestWebUnlockPreviewsAndAppliesThroughProjectUnlock`
and `TestRecoverDialogFollowsThePreview` in
[unlock_test.go](../internal/webui/unlock_test.go), and through the binary
by the Web variants of `TestUnlockFinalizationRepair` and by
`TestUnlockRefusesLiveExecutions`.

## Web UI model and reports

The Web UI is a projection of the same persisted model, not a separate
database. `show --report`, the Web UI's `/api/report`, and static Web
generation all use the same Go formatter, `internal/report`, for run and job
reports. A run report is the run's record for people and agents: its sources,
its run notes, a table of its jobs, and each job's notes and evidence. The
report modal renders the Markdown, escaping all text and keeping only http(s)
links, and shows the source on request; Copy gives the Markdown. rotari does
not transmit or submit the report. Covered by
`TestRunReportRecordsSourcesNotesAndJobTable`,
`TestRenderMarkdownRendersReportsAndEscapesText`, and
`TestStaticWebReportRedactionToggle`.

The run page's jobs table (`runJobsHTML` in `web_app_core.js`) shows each
job's command under its name, as the Recent jobs page does. Both show an
attempt ID by its end (`.id-tail` in `web_shell.css`, written by
`idTailHTML` in `web_app_core.js` and `assets.go`), while its text, title,
and copy button keep the whole ID. Hosts, Executor options, and Working
directory have a copy button when not empty. Every column stays in the table; a column whose
values are the same for every job, and Job ID and Finished, start hidden, and the Columns
menu above the table turns any column but Job, Status, and Exit on or off,
remembered per browser. A row ends with all its actions as buttons, without a menu, in lines of
four: Log, Artifacts (on a job that has started, for the attempt Log shows;
disabled before; its rows, the working directory first, have the launch
buttons, so there is no separate Launch), Diagnosis on a failed job,
Notes (disabled when the job has none), Report, and Path. Covered by
`TestWebRunJobsTable` in
[run_jobs_test.go](../internal/webui/run_jobs_test.go) and
`TestWebLaunchWorkingDirectoryWithoutCandidatesInBrowser` in
[launch_browser_test.go](../internal/webui/launch_browser_test.go). The project's queue
table follows the same column rule, implemented once in `columnTable`: Job
name / ID and Command always shown, the source times hidden, and the rest
shown when they differ; a hidden column's editors stay in the row, so Save
still sends their values. Covered by `TestWebQueueTable` in
[queue_table_test.go](../internal/webui/queue_table_test.go).

**WEB-11** Each row of the All projects page ends with Path and Delete.
Delete asks for confirmation and then deletes the whole project through
`POST /api/delete-project` with `{"project_name": NAME}`, which calls the
same `Editor.DeleteProject` as `delete --project` (SAFE-12) and returns its
message and any warnings. The button is disabled for a project the page
shows as running; the server rejects a running or interrupted project and
an invalid name, and a read-only server or static export answers `403`.
`deleteProjectButton` in
[web_app_core.js](../internal/webui/assets/web_app_core.js) and
`deleteProject` in
[web_app_actions.js](../internal/webui/assets/web_app_actions.js); covered by
`TestWebAllProjectsDeleteProject` in
[delete_project_test.go](../internal/webui/delete_project_test.go),
`TestWebDeleteProjectEndpoint` in
[webui_test.go](../internal/webui/webui_test.go), and
`TestDeleteProjectRemovesOnlyThatProject` in
[conformance/04-coordination/private_state_test.go](../conformance/04-coordination/private_state_test.go).

Run job projections include each persisted attempt. The jobs table defaults to
the latest attempt, but stores a browser-local selection per job so rows can
independently display a prior attempt's result, timestamps, and log. The log
endpoint validates that an optional attempt ID belongs to its requested run and
job before reading that attempt directory.

The run page keeps Cancel and Suspend/Resume out of individual job rows.
The selection buttons and a count of checked jobs sit beside the Jobs heading,
and the toolbar under it (`runSelectionHTML` and `runActionsHTML` in
`web_app_core.js`) is rendered with the table.
The toolbar actions after Report and before the run's own actions (a button
per command for the directory holding the basedir where launching is
available, Cancel run while the run is running, and Delete run) operate on
the checked jobs:
Cancel includes selected pending, waiting (submitted and queued in their
executor), running, and suspended jobs, as `rotari cancel` does, and is
enabled when a checked job is one of these; Suspend targets selected running
jobs and stays disabled unless one is checked; Resume targets selected
suspended jobs and is enabled when a checked job is suspended. Recorded
statuses such as `waiting (recorded)` count as their plain status. The Web API accepts one `job_id`
for existing callers or a `job_ids` list for these bulk actions. The browser
selection and action state are implemented in
[`web_app_actions.js`](../internal/webui/assets/web_app_actions.js) and
[`web_app_logs.js`](../internal/webui/assets/web_app_logs.js); the API validates
IDs in [`webui.go`](../internal/webui/webui.go). Covered by
[`TestRunBulkControlsOperateOnSelectedJobs`](../internal/webui/webui_test.go)
and [`TestWebJobControlRejectsStaleRunID`](../internal/webui/webui_test.go).

A run page adds one collapsible section per matrix group, collapsed by default,
between the run graphics and the job table controls
([web_app_matrix.js](../internal/webui/assets/web_app_matrix.js)).
`addMatrixPanels` runs at the end of each render, like the other run
sections, and its header shows the group's success and failure counts.
`LoadJobs` attaches each member's group ID, base name, dimensions, and values
from the run's command snapshot; it leaves out the base environment, which may
hold secrets. Rows and columns default to the first two dimensions and can be
switched with the section's selectors (choosing the other axis's dimension
swaps them); remaining dimensions split the group into one grid per
combination. Cells are keyed by values in dimension order, so any axis choice
finds the same jobs. Expansion and axis choices are kept per group while the
page is open. A cell takes the worst state of its jobs (array tasks share a
cell and show `succeeded/total`), classified from the same resolved `result`
as the jobs table; a job without a result is `running` only when its displayed
status is, and otherwise `pending`. Clicking a cell opens a box, attached to `document.body` so
the periodic re-render does not remove it, that lists each of the cell's jobs
with a job-name copy button and a copy of its table row's action buttons plus
`Show in table`. A copy presses the button at the same position in the current
row, so every action, including ones added by later render steps, behaves
exactly as in the table. `restoreMatrixActions` moves the box to the
re-rendered cell, rebuilds it when the cell's jobs changed, or closes it when
the cell is gone or collapsed. Jobs whose matrix provenance was cleared by a
partial copy or change appear only in the table. Covered by `TestWebRunViewDrawsMatrixGrid` in
[cmd/rotari/web_test.go](../cmd/rotari/web_test.go).

**WEB-107** `/api/run` gives a run whose jobs depend on each other a `graph`
(`BuildGraph` in [graph.go](../internal/web/graph.go)), folded from the
prerequisites the run itself uses (`model.QueueToJobs`). A node is a plain job,
a whole array, or a whole matrix (`kind` `job`, `array`, `matrix`; a matrix of
arrays is a matrix), with its `job_ids`. An edge goes from the node waited for
(`from`) to the one that waits (`to`), both indexes of `nodes`, with
`finished` when only the finish counts, whatever the result. Its `links` are
the pairs of `job_ids` indexes that depend on each other, absent when every job
of one waits for every job of the other. `unconnected` counts the jobs of nodes
without any dependency, which are left out. A run without dependencies has no
`graph`. Covered by `TestRunDetailGivesTheDependencyGraph` in
[dependency_graph_test.go](../conformance/05-web/dependency_graph_test.go) and
`TestBuildGraph` in [graph_test.go](../internal/web/graph_test.go).

The run page draws it as its Dependencies section, open by default, between
the failure causes and the job timeline
([web_app_graph.js](../internal/webui/assets/web_app_graph.js)). Nodes stand in
columns by dependency depth; folding can close a cycle the jobs do not have,
and the edge that closes it does not count for the depth. A matrix has a cell
per combination, laid out by its first two dimensions, and an array a cell per
task; above 200 cells the node has a bar with a segment per status instead. A
cell takes its jobs' most notable displayed status, by the shared status tones.
Pointing at a cell or a plain job lights the jobs it waits for and those that
wait for it, one step each way and further through blocked jobs. Clicking a
cell opens the matrix grid's action box, or, for more than 20 jobs, shows the
most notable one's row. The highlight and the scroll position survive the
periodic re-render. Covered by `TestWebRunViewDrawsDependencyGraph` in
[web_graph_test.go](../cmd/rotari/web_graph_test.go).

Long values in the Command, Working directory, Dependencies, and Executor
options columns of the job and queue tables start clamped to three lines, and
the command under a run page's job name to two
(`clampLongTableCells` in
[web_app_tables.js](../internal/webui/assets/web_app_tables.js)). Clicking the
text, which highlights on hover, or pressing Enter or Space on it expands or
collapses it; a click that ends a text selection does not, so values can still
be selected. A cell is
considered once its text exceeds 60 characters, and it is left unclamped when
the browser measures that the text already fits. Buttons such as copy icons
stay outside the clamped text, cells with editors are left alone, and expanded
cells stay open across re-renders. Covered by `TestWebRunViewClampsLongCells`.

Report generation redacts known hostnames and paths, then applies heuristic
redaction to common absolute paths and FQDNs in log text. This is best-effort
privacy protection, not complete secret detection; users must review reports
before sharing them externally. Both `rotari web` and the static export expose
a `Redact: On` / `Redact: Off` button in the report modal. Turning it off
requests the unredacted report; the static export includes both report variants
in its generated files, so treat the export as containing sensitive data even
when the UI initially displays redacted reports. Redaction is on by default.

## Runtime and static mode

The ordinary Web UI and GitHub Pages static demo use the same JavaScript.
`pageParts()` abstracts route parsing:

`staticPath()` prefixes links with the repository base path, dropping a
`/_basedir/ID` mount, since an export holds one state directory at its root,
and `rewriteStaticLinks()` repairs dynamically created absolute links, a
notification's in a demo included. Each exported page is written with its
relative way to the root (`staticPageScripts`), which `staticRootPath()`
returns, so projects and parent directories may have any name
(`TestStaticDemoLinksStayInTheExport`). Keep links in
the HTML template relative where possible.

Static export injects a bootstrap before the app script. The bootstrap provides
persisted state, logs, reports, configuration files, config-generation targets,
and defines `routeParts()`. For a selected-job report, it returns only the
selected jobs' pre-generated reports, rather than the whole run report. The
static app uses the same UI functions and request flow as the ordinary Web UI
whenever possible, including configuration viewing and editing. Requests that
would mutate state or files return the same read-only `403` message as a server
started with `--allow-control=false`. The bootstrap must run before the app
script: otherwise the first state request can hit GitHub Pages' 404 document
and briefly render that HTML as application text.

Static pages receive `web_fonts.css`, `web_tokens.css`, `web_styles.css`, and
`web_shell.css` beside every generated `index.html`; the fonts
themselves are written once, under `fonts/` at the export root. If a new asset
or static API endpoint is added, update both the normal Web handler and
`webui.GenerateStatic`/its bootstrap.

**WEB-9** A page of the static export shows what the live server's page
shows: the same tables, columns, row actions, and panels, with controls
answered by the read-only `403`. A page opened from disk has a path ending in
`index.html`; `routeParts()` drops that file name, so the page is routed like
its live path. Implemented by `routeParts` in
[web_static_bootstrap.js](../internal/webui/assets/web_static_bootstrap.js)
and the table renderers in
[web_app_core.js](../internal/webui/assets/web_app_core.js); covered for the
projects overview and a project page by
`TestStaticExportPagesShowWhatLivePagesShow` in
[conformance/05-web/static_pages_test.go](../conformance/05-web/static_pages_test.go).

## Web CLI modes

**WEB-3** `rotari web --static-dir DIR` writes a static export and exits; it
does not start the live HTTP server. Options that configure that server
(`--host`, `--port`, `--auth-token`, `--artifact-root`, `--add-masterdir`), its control endpoints
(`--allow-control`), launching (`--allow-exec`, `--allowed-host`), or the
terminal (`--allow-terminal` and the `--terminal-*` options) are
rejected when explicitly supplied by flag, environment, or config, rather than
accepted and silently ignored. A value a workspace, basedir, or project config
may not supply (WEB-36) is not supplied: it is ignored with its warning, and
the export goes on. An `auth-token` from the environment or any config is
likewise ignored with a warning naming where it is, never the token: it
protects a live server, and an export has none. `--auth-token` on the
command line is still refused. The shared web command
boundary is in [cmd/rotari/web.go](../cmd/rotari/web.go); static-mode pair and
standalone checks are in
[conformance/03-interfaces/pairweb/web_static_pairs_test.go](../conformance/03-interfaces/pairweb/web_static_pairs_test.go).

**WEB-4** The static export's initial browser notification toggle, on both the
application and Recent jobs pages, follows `--notifications`. The Recent
jobs page does not poll for live events. Static export does not load saved
notification settings or provide live event polling: it has no server. The
markers are rendered by [internal/webui/assets.go](../internal/webui/assets.go)
and checked by `TestCLIFlagPairWebNotificationsEffect` in
[conformance/03-interfaces/pairweb/web_static_pairs_test.go](../conformance/03-interfaces/pairweb/web_static_pairs_test.go).

**WEB-5** A job row's Artifacts action shows the artifact candidates of the
attempt its Log button shows, laid out as `show -j JOB --artifacts`
prints them (CLI-16). `GET /api/artifacts?project_name=P&run_id=R&job_id=J`
(with an optional `attempt_id` of that job) returns the same
`jobstatus.ListArtifacts` JSON that `show -j J --json` carries, and rejects
an unknown job or another job's attempt. The static export embeds the listing
of every job's latest attempt and of each of its attempts, so the button
works there too; what each path holds is observed when the export is made.
The handler is in [internal/webui/artifacts.go](../internal/webui/artifacts.go)
and the view in `showArtifacts` in
[web_app_artifacts.js](../internal/webui/assets/web_app_artifacts.js); covered by
`TestWebShowsArtifactCandidates` in
[conformance/05-web/artifacts_test.go](../conformance/05-web/artifacts_test.go).

**WEB-6** The live server previews and downloads an artifact candidate's
content only when (a) the request names an entry of the attempt's recorded
listing by index, or its recorded absolute working directory as entry `wd`,
or, with a project and an existing run but no job or attempt, the directory
holding the basedir as entry `basedir_parent` (the run page's Files view),
optionally with a clean relative child path inside a listed
directory, never a free path; (b) the path is under an
`rotari web --artifact-root DIR`, or, when no other user could have chosen
the listing's paths, under the job's recorded working directory or the
directory holding its basedir (never `/`); and (c) opening it through
`os.Root` does not leave that root, including through a symlink. With
`--allow-terminal`, on a connection the terminal accepts (HTTPS or a direct
loopback connection), (c) does not apply: the path, still under a root by
(a) and (b), is opened with symlinks followed, as whoever makes that request
could read the target from a shell; the previews, the Table viewer (WEB-19),
its shell and Explorer sources, launches, and editor targets all follow them.
A static export, `rotari tableview` (WEB-20), and any other server or
connection never follow a symlink out of a root. No other
user could have chosen the paths when the basedir, its `projects`
directory, the project's directory, `queue.json`, `meta.json`, `runs`, and the
run's directory are each owned by the Web server's user or root and not
writable by group or others (permission bits only; an ACL is not seen):
whoever can write those can make a job record any working directory and
path. Otherwise `/api/artifacts` adds `roots_note`, which says why only
`--artifact-root` is served, and the Web UI shows it.
`/api/artifacts` adds `previewable` per entry (an empty list for a listing
without candidates; left out only by a static export without copied
contents), and `working_directory_previewable` for the working directory,
which the view lists first as `.`, also when there are no candidates (type
from `working_directory_type`, which the CLI's
listing JSON carries too) and which is not a candidate: it is served under
the same roots, so not for an untrusted record without `--artifact-root`;
a refused request is 403, a
missing file 404. Images (png, jpg, jpeg, gif, svg), audio (wav, mp3, flac,
ogg, oga, opus, m4a), video (mp4, webm, mov), and PDF files are served inline, with
range requests so media can seek, and every other file, or any file with
`download=1`, as an attachment, all with `Cache-Control: no-store`,
`X-Content-Type-Options: nosniff`, and a `sandbox` Content-Security-Policy,
so an SVG's scripts never run. `/api/artifact-array` describes a `.npy`
file, or each of up to 200 arrays in a `.npz` file, from their headers:
dtype, shape, order, and the first 50 values in memory order for boolean,
integer, and floating dtypes; object arrays are pickles and their values are
never read. Files are
streamed without a size limit; text is served 64 KiB at a time on line
boundaries, from the start or, for `.log` and `.txt` in the UI, from the end,
and a file with a NUL byte is not text. The live UI offers **Open as text**
for a file of no previewed type, such as one without an extension, reading
it from the start; a static export offers no such button. A directory lists its immediate
children, directories first and then by name, 200 per page, reading at most
100,000 names. `--artifact-root` must name a directory and is rejected with
`--static-dir`; static exports contain listings but no file contents unless
WEB-7 applies. The
handlers are in [internal/webui/artifact_files.go](../internal/webui/artifact_files.go)
and the view in [web_app_artifacts.js](../internal/webui/assets/web_app_artifacts.js).
The artifact modal and Table viewer share the local Markdown renderer,
Highlight.js highlighter, and PDF iframe helper from
[`web_app_markdown.js`](../internal/webui/assets/web_app_markdown.js),
[`web_app_highlight.js`](../internal/webui/assets/web_app_highlight.js), and
[`web_app_previews.js`](../internal/webui/assets/web_app_previews.js). Markdown
rendering and syntax highlighting are each limited to 2 MiB; larger previews
show source. Highlight.js uses an explicit language selected from a filename
extension or fence label; it does not auto-detect. PDFs use the
browser's inline viewer. The same scripts are included in static Web exports
when artifact contents are copied; covered by
`TestWebPreviewsArtifactsUnderAllowedRoots` and
`TestWebServesArtifactsOnlyFromTrustedRecords` in
[conformance/05-web/artifacts_test.go](../conformance/05-web/artifacts_test.go).
The Table viewer (WEB-19) also serves, inline with the same headers, the
image, audio, video, and PDF files a served table's cells name, and any such
file as text pages, only under the same roots; the ownership rule is `artifactRecordsTrust` in
[internal/webui/artifact_trust.go](../internal/webui/artifact_trust.go).
Whether a request follows symlinks is `followsLinks` in
[internal/webui/artifact_files.go](../internal/webui/artifact_files.go), passed
to `servedArtifact` and to `tableview.Target.FollowLinks`; the terminal case is
covered by the same conformance test.
Opening an entry, including a directory child, scrolls to the rendered preview
below the listing; loading additional pages does not scroll it. This browser
behavior is checked by `TestWebArtifactPreviewInBrowser` in
[internal/webui/artifact_preview_test.go](../internal/webui/artifact_preview_test.go).

**WEB-7** `rotari web --static-dir DIR --static-artifact-contents` copies the
contents of the candidates WEB-6 would serve without `--artifact-root`
(which static export rejects), into `DIR/artifact-files/`: each file of at most
10 MiB, up to 100 MiB in all, one copy per file however many attempts list it.
It embeds the first answer of the other previews (a text file of at most
1 MiB as one page, an `.npy`/`.npz` description, a directory's first page),
marks those entries previewable, and prints how many files and bytes it
copied when it copied any. Opening a directory's children or later pages in
the export says they are not included. The flag requires `--static-dir`.
Without it, a static export has no file contents. Implemented in
[internal/webui/static_artifacts.go](../internal/webui/static_artifacts.go)
and `staticArtifactFileURL` in
[web_static_bootstrap.js](../internal/webui/assets/web_static_bootstrap.js);
covered by `TestStaticExportCopiesArtifactContents` in
[conformance/05-web/artifacts_test.go](../conformance/05-web/artifacts_test.go).

**WEB-8** A run report, from `show RUN_ID --report`, `/api/report`, or the
static export, reads each job's log, for its job table's last log line and
its log excerpt, from the attempt that produced the job's result: a job
carried into a retry is read from the run it was carried from, through
`jobstatus.ResultAttemptDir`, the lookup `FilterJob` uses. Implemented by
`readReportLog` in [internal/report/report.go](../internal/report/report.go);
covered by `TestRunReportReadsCarriedJobLogs` in
[conformance/05-web/report_test.go](../conformance/05-web/report_test.go) and
`TestRunReportReadsCarriedJobLogsFromTheirOrigin` in
[internal/report/record_test.go](../internal/report/record_test.go).

## Launching commands on artifacts

`rotari web --allow-exec` runs the commands a user registered in
`launchers.toml` against job artifacts. The user guide is
[Launching commands](../docs/WEB.md#launching-commands),
the file format [Launcher commands](../docs/CONFIGURATION.md#launcher-commands),
and the design [the artifact launcher plan](../development/2026-10-20-artifact-launcher/plan.md).
The manager is [internal/launcher](../internal/launcher/), the Web side
[internal/webui/launches.go](../internal/webui/launches.go),
[launch_guard.go](../internal/webui/launch_guard.go), and
[launch_proxy.go](../internal/webui/launch_proxy.go), and the CLI side
[cmd/rotari/web_launch.go](../cmd/rotari/web_launch.go).

**WEB-13** Launching is on by default, as WEB-85 says, and off with
`--allow-exec=false` or where WEB-36 lets a config or the environment turn it
off. Given, it is rejected with `--allow-control=false` and with
`--static-dir` (WEB-3), as `--allowed-host` is. With it, every route
requires the Web token, on loopback listeners too, as job control already does (WEB-84): without
`--auth-token` or `ROTARI_WEB_AUTH_TOKEN`, the server generates one and
prints it on stderr; it always prints the sign-in user name and never prints a
configured token. Browser users sign in through the login form over HTTPS, or
over plain HTTP on a direct loopback connection (see the authentication
bullet above), and receive a revocable 12-hour session cookie, `Secure` except on direct loopback; other
plain-HTTP login and session use are refused. API callers continue to use bearer or `X-Rotari-Token` credentials.
Session-cookie mutations require a same-origin request, and signing out
revokes the session and expires both Web and launch cookies, with `Secure` set as
it was when they were issued. Without it,
`GET /api/launchers` reports launching unavailable with the server's reason
and enabling hint, and the launch API answers 403 with the same text. Covered
by `TestWebLaunchRequiresOptInAndToken` in
[conformance/05-web/launch_test.go](../conformance/05-web/launch_test.go),
and the login-cookie requirements by
`TestWebLoginFormCreatesAndRevokesSession`,
`TestWebSessionCookieIsSecureExceptOnDirectLoopback`, `TestWebLogoutCookiesMatchTheTransport`,
`TestWebLoginOverHTTPOnlyOnDirectLoopback`, and
`TestWebLoopbackSessionRejectedFromRemoteClient` in
[webui_test.go](../internal/webui/webui_test.go), implemented in
[auth.go](../internal/webui/auth.go).
Logout cookie attributes across HTTP, TLS, and TLS proxies are checked by
`TestWebLogoutCookiesMatchTheTransport` in
[launch_auth_test.go](../internal/webui/launch_auth_test.go).

**WEB-14** While launching is enabled, a request whose `Host` is not
`localhost`, `127.0.0.1`, `[::1]` (any port), a specific `--host`, or an
`--allowed-host` name gets 421, and a request other than `GET` or `HEAD`, or a
WebSocket handshake, gets 403 unless its `Origin` equals its own scheme and host, or it has no `Origin`
and authenticates with `X-Rotari-Token` or `Authorization: Bearer`. Basic
authentication alone, which a browser resends by itself, does not exempt a
request without `Origin`. Covered by `TestWebLaunchGuardsRequests` in
[conformance/05-web/launch_test.go](../conformance/05-web/launch_test.go).

**WEB-15** Only the built-in commands (TensorBoard, Jupyter Lab, MLflow, MLflow
(SQLite), Aim, Streamlit, Datasette, marimo, Panel, Gradio, VS Code for the Web, and Spark History Server) and the commands in the global config
directory's `launchers.toml` (`$XDG_CONFIG_HOME/rotari/launchers.toml`) can
run; an entry there with a built-in's name replaces it, and a copy of the file in a basedir, project,
or workspace is never read. `GET /api/launchers` marks a command
`unavailable`, with the reason, when the first program it runs is not on the
Web server's `PATH` (or an absolute path to it is not executable), and such a
command neither previews nor starts. `GET /api/launchers?kind=K&name=N` lists
only the commands that accept a target of kind K named N, including a
command's file name `patterns` and its `file_patterns`, which limit only files,
and a start refuses a target its patterns do not match. Each repeated `target=K:N` (at most 1000) gets, in order, an
entry of `targets` naming the commands and viewers that accept it, the
commands only while launching is available; the Web UI puts a button per
command in each artifact row, in lines of three (two on a narrow screen), and
preview title line, disabled with the
reason when its program is missing, and says once above them why nothing
can be launched when launching is unavailable
(`fillArtifactLaunchButtons` in
[web_app_launches.js](../internal/webui/assets/web_app_launches.js)). `rotari web --allow-exec` refuses to
start when that file, a directory above it, or a symlink on the way is owned
by another user or writable by group or others, or when the file is invalid,
and likewise, with sticky directories like `/tmp` allowed, when `$TMPDIR` or a
directory above it could let another user replace the private runtime
directory, whose generated Jupyter config runs as the launching user;
`rotari config --launchers` writes a template there with mode `0600` and
`config --list` lists it. `POST /api/launch` accepts only a registered
command's name, an artifact named as WEB-6 names one (entry index, `wd`,
or `basedir_parent`, and optional child under an allowed root; the run
page's toolbar has one Files button, which browses `basedir_parent`,
`runFilesButton` in
[web_app_launches.js](../internal/webui/assets/web_app_launches.js)), and
whether to start another
instance; any other field is rejected and nothing starts, as are an unknown
name, a command that does not accept the artifact's kind, and an artifact
that does not exist on the Web host. The command runs with `/bin/sh -c`,
empty stdin, `ROTARI_LAUNCHER_ARTIFACT` and `ROTARI_LAUNCHER_CWD` set, and
without `ROTARI_WEB_AUTH_TOKEN`. Covered by
`TestWebLaunchRunsOnlyRegisteredCommands` in
[conformance/05-web/launch_test.go](../conformance/05-web/launch_test.go),
`targets` by `TestLaunchAvailabilityForATarget` and `basedir_parent` by
`TestLaunchOnBasedirParent` in
[launches_test.go](../internal/webui/launches_test.go), the row buttons by
`TestWebLaunchInBrowser` and `TestArtifactRowLaunchButtonsTakeColumns` and the Files view by `TestWebRunFilesInBrowser` in
[launch_browser_test.go](../internal/webui/launch_browser_test.go), and its
toolbar button by `TestWebRunJobsTable` in
[run_jobs_test.go](../internal/webui/run_jobs_test.go).

**WEB-16** A start while the same command runs on the same target and
working directory returns that launch, marked reused, unless another instance
is requested. `GET /api/launches` lists launches with their state and exit
status, `GET /api/launch-log` pages their output, and `POST /api/launch-stop`
ends a launch's whole process group. Stopping or killing `rotari web`, even
with SIGKILL, ends every launch's process group. Covered by
`TestWebLaunchLifecycle` in
[conformance/05-web/launch_test.go](../conformance/05-web/launch_test.go).

**WEB-27** On live application pages where launching is available, the top-bar
**Launches** button shows the current number of launches in `starting`,
`running`, or `stopping` state, refreshed every two seconds. Completed launches
are not counted. Covered by the browser check in `TestWebLaunchLifecycle` in
[conformance/05-web/launch_test.go](../conformance/05-web/launch_test.go).

**WEB-17** A service launch (`mode = "service"`) is `starting` until the
process listening on `127.0.0.1:$ROTARI_LAUNCHER_PORT` belongs to the launch
and its readiness path under `$ROTARI_LAUNCHER_BASE_PATH` answers 2xx or 3xx;
a process outside the launch on that port fails it. Each service launch gets
its own `$ROTARI_LAUNCHER_TOKEN`, which never appears in an API response,
`$ROTARI_LAUNCHER_TOKEN_FILE`, a file only the server's user can read that holds
the token and is removed when the launch ends, and
`$ROTARI_LAUNCHER_JUPYTER_CONFIG`, a Jupyter config file only the server's user
can read, holding no secret, that sets that token as the login token after
reading the user's own config, so the built-in Jupyter Lab's token is in no
process's arguments and a `token = ''` of the user's cannot turn it off.
Only after readiness does `/_launch/ID/...` forward requests to it, with path
and query unchanged, except that a command with `strip_prefix` gets them, and
its readiness probe, without `$ROTARI_LAUNCHER_BASE_PATH`. Open links in both Artifacts and Launches keep this
server-wide path, including after refresh on a `/_basedir/ID/` page.
Requests are forwarded without the browser's `Authorization` and
`X-Rotari-Token` headers or Rotari launch-session cookie, and with the
command's `proxy_headers` (the readiness probe sends them too), in which
`$ROTARI_LAUNCHER_TOKEN` is the
launch's token and `$ROTARI_LAUNCHER_BASIC_AUTH` the Base64 of `rotari:` and
that token, so a service can refuse anyone who reaches its port
without the proxy. A `Cookie` in `proxy_headers` precedes the browser's other
cookies rather than replacing them, so it wins over one of the same name for a
service that reads the first. Before then and
after it ends the route answers 503, and 404 for an unknown ID.
Forwarded requests carry `X-Forwarded-Host` (the request's checked `Host`, never
a browser-sent `X-Forwarded-Host`) and `X-Forwarded-Proto` (`https` over TLS or
from a TLS-terminating proxy, otherwise `http`), so a service that builds
absolute URLs names the address the browser used, not its loopback port.
An authenticated request under `/_launch/` establishes an HttpOnly,
SameSite=Strict cookie scoped to that prefix (Secure over TLS), valid for 12
hours and invalidated by a Web server restart. It authenticates only launch
routes, including requests carrying the application's own Authorization
header; all Host and Origin checks still apply. Other application cookies
are forwarded unchanged. Implemented by
[launch_auth.go](../internal/webui/launch_auth.go) and
[launch_proxy.go](../internal/webui/launch_proxy.go), with session lifetime
and guard checks in
[launch_auth_test.go](../internal/webui/launch_auth_test.go).
Covered by
`TestWebLaunchServesServices` in
[conformance/05-web/launch_test.go](../conformance/05-web/launch_test.go).

**WEB-18** The live server shows the global launcher file whether or not
launching is enabled: `GET /api/launcher-config` returns its path, whether it
exists, its text, whether it is editable on this server, why
`rotari web --allow-exec` would refuse it, and the commands a restarted server
would load (built-ins included, each with `builtin` and `unavailable`).
`POST /api/generate-launcher-config` writes the
same template as `rotari config --launchers` there, mode `0600`, answers 409
without changing an existing file. `POST /api/save-launcher-config` validates
and atomically saves edits only to an existing trusted file when its contents
still match the editor's original version; stale edits answer 409, invalid
TOML answers 400, and a read-only server answers 403. The Settings menu's
Launcher config editor and Generate launcher config use these routes
([internal/webui/launcher_config.go](../internal/webui/launcher_config.go)).
Covered by `TestWebShowsAndGeneratesLauncherConfig` in
[conformance/05-web/launch_test.go](../conformance/05-web/launch_test.go).

**WEB-19** The live server's Table viewer reads an artifact named as WEB-6
names one, under the same roots and with the same refusals (403 outside
them or through an escaping symlink, except where WEB-6 follows symlinks
with the terminal, 404 when missing), at
`/tableview/?<the content request's query>`. Its tab title starts with
`rotari Table viewer` followed by the source name, and its favicon matches
the browser's light or dark color scheme. Each artifact row and preview
title line offers it, as a link that opens in a new tab, for every directory and for files whose names
match `*.csv`, `*.tsv`, `*.tab`, `*.psv`, `*.txt`, `*.scp`, `*.lst`,
`*.list`, `*.dat`, or `*.jsonl` (with the corresponding uppercase variants),
and Markdown, PDF, and source/config files for Python, shell, JavaScript/TypeScript,
Go, Rust, Java, C/C++, C#, Ruby, PHP, Swift, Kotlin, Lua, Perl, R, SQL,
JSON/YAML/XML/HTML/CSS/INI/TOML, diff, Dockerfile, and Makefile, and the
image, audio, and video files WEB-6 serves inline, each of which opens as one
row with the file open in a pane, as WEB-20 describes. Their exact
case-sensitive file patterns are `documentPatterns` in
[internal/tableview/delimited.go](../internal/tableview/delimited.go) and
`mediaPatterns` in
[internal/tableview/media_file.go](../internal/tableview/media_file.go). The viewer
runs no command, so it needs no
`--allow-exec` and is listed in `/api/launchers` as `viewers` whether or not
launching is available. `/tableview/api/rows` splits the file into records
on line breaks and cells on `sep`, which must be exactly one character other
than a double quote or a line break, honoring double quotes as CSV does and
skipping blank lines; `header=0` keeps the first record as a row (default
`1`, its column names). It returns `limit` rows (default 100, at most 1000)
from `offset`, numbered from 1, with the total, cells cut to 4 KiB, and an
error for a record over 16 MiB; the file is indexed once per version and
separator, so a page does not reread it from the start. `filters`, a JSON
list of `{column, op, value}` with columns counted from 0, keeps the rows
every condition matches: `=` and `!=` compare numbers when the cell and the
value both read as finite numbers and text otherwise, `<`, `<=`, `>`, `>=`
need a number and match only cells that read as one, `contains` and
`not_contains` compare text case-sensitively, `regex` and `not_regex` search a
cell's stored text (not its formatted display) with Go's `regexp` syntax,
case-sensitively unless the pattern says `(?i)`, and `empty` and `not_empty`
test for a blank cell (a short row's missing cells are blank); a column out
of range, an unknown operator, an ordering against a non-number, or an invalid
pattern is refused. In the page, a refused new condition comes off again with the
rows as they were, the error shown, and the condition back in the form; a refused
condition from the URL stays as a chip that can be removed. `sort` (a column) and `desc=1` order the selected rows, numbers by
value before other cells by text, keeping the file's order among equal
cells, for up to 1,000,000 rows. Rows keep their numbers in the file.
`/tableview/api/describe` summarizes each column over the rows the filters
select, as pandas' `describe` does: non-blank cells, distinct values (up to
100,000, then `unique_over`), and over the cells that read as numbers their
count, mean, sample standard deviation, minimum, maximum, and sum. It also gives the
quartiles of those numbers by linear interpolation (`q25`, `q50`, `q75`) and a
`histogram` of 200 equal-width bins from minimum to maximum (one bin when all are
equal, none when the range overflows), unless the selected rows hold more than
10,000,000 numbers, which sets `distribution_over` and leaves them out of every
column. `top` lists up to 5 most frequent non-blank values with their counts, the
most frequent and then first seen first, each cut to 256 bytes (`cut`); it is absent
when every value appears once, and past 10,000 distinct values `top_over` says so
instead. The figures are exact or absent, from one read of the file. The page's
Describe rows show a **Histogram** button for a column that has one, which opens the
bars in a tab of the active pane, one tab per column and selection of rows, with 10,
20, 50, 100, or 200 bars merged from those bins; a row move does not replace it.
A `.jsonl` file instead has one JSON value per nonblank line. Object keys
across all records become columns in sorted name order; arrays and scalar
values use a `value` column. Strings and numbers become text, nested arrays
and objects become compact JSON, and null or missing values are blank.
Malformed records and records over 16 MiB are errors. It uses the same
filtering, sorting, paging, and Describe behavior as delimited tables.
A cell whose trimmed text ends in an image, audio, video, or PDF extension (as
WEB-6 lists them) names a file: absolute as it is, or relative to the base
`base` names, `basedir` (the default), `wd` (the job's recorded working
directory), or `file` (the table's own directory). Each such cell of a page
comes with the file's properties read from its headers without decoding it
(format; duration, sample rate, channels, and bit depth for WAV, FLAC,
MP3, Ogg Vorbis and Opus, M4A, MP4, MOV, and WebM; width and height for
images and video; size; and a bitrate, the format's own for PCM WAV and
constant-bitrate MP3 and otherwise size over duration), or with why it is
not shown: outside the roots, through an escaping symlink, or missing.
`/tableview/api/media?ref=&base=` serves that file under the same roots and
refusals, and nothing that is not named as an image, audio, video, or PDF file
unless `format` says what to serve a file of an unregistered format as (below).
A file whose name has no registered format, one none of the table, document, and
media patterns matches in any letter case, is not read until its reader chooses
a format. `/tableview/api/info` gives its `format` as `unregistered`, and the
page says so and offers **Open as**, grouped: delimited text, JSON Lines, plain
text, Markdown, PDF, each image, audio, and video format the viewer shows, and
each source or config language it highlights. The first 64 KiB of the contents
only suggest a choice and never make one: `info` names the media format whose
signature they have as `detected`, with its `properties`, and sets `binary` for
one that is not text or for a NUL byte, and the page offers the detected format
beside the list. A format the browser cannot read the file in says so. The choice can be changed while the file is shown, each change closing
what the last one opened and starting the filters, sort, and columns over, and
the URL fragment keeps it. `/tableview/api/rows`, `api/describe`, and
`api/export` take it as `format`, `delimited` (the default, with the `sep` and
`header` above) or `jsonl`; any other value is refused, and so is `format` for a
directory or a file of a registered format, and a binary file has no rows.
`/tableview/api/media` takes `format` for such a file as one of `png`, `jpeg`,
`gif`, `svg`, `wav`, `mp3`, `flac`, `ogg`, `m4a`, `mp4`, `webm`, `mov`, and `pdf`,
serving it with that format's content type under the same roots and headers; the
contents never choose the type.
A directory is read as a table instead, through the same roots without
following directory symlinks and reading at most 100,000 entries. Initially
only its immediate children are read. Repeated `expanded` parameters name
relative slash-separated directory paths whose immediate children are also
read; ancestors must also be expanded. Absolute paths, `.` and `..`
components, backslashes, empty paths, non-directories, and unavailable
directories are refused. Collapsed directories are not read, even when
`pattern` contains `**`. A directory read error is surfaced, not hidden.
The files `pattern` matches by their slash-separated path inside it (`*` within
a name, `**` any number of directories, `{a,b}` alternatives; default
`**/*`) are included, and directory rows remain available regardless of the
pattern. Listings are keyed by the expanded scope and listed again after
10 seconds. `view=files`
(the default) has one row per file or directory, in depth-first sibling
name order unless explicitly sorted, with its path, format, duration,
sample rate, channels, bitrate, width, height, size, and modification time
in typed columns: a filter on a duration takes seconds or `m:ss`, on a size
a binary suffix such as `10M`, and on a time compares RFC 3339 text.
Directory rows carry `directory` (the full relative path), a path cell ending
in `/`, and modification time, but no media properties or file size.
`/tableview/api/text?ref=&base=` reads any file a path names, resolved and
refused as for media but of any type, as text pages the way
`/api/artifact-text` does (`from`, `offset`, 64 KiB on line boundaries, a
NUL byte refusing it); a directory's page opens a path cell that names no
media or directory that way, in a pane.
`/tableview/api/download?ref=&base=` saves any regular file a path names, resolved
and refused the same way, as an attachment under its own name. Each pane offers it
for the file showing, or the copy in a static snapshot.
In either view a row's `tables` lists its path cells naming a delimited or
JSON Lines table file (by the table-file base-name patterns), which the
page links to a viewer of its own in a new tab: the same query with
`child` naming the file inside the directory, as for any artifact.
Filters, sorting, and Describe cover only this opened scope.
`view=stems` uses only files in this same scope, with one row per stem and one column per group, `group` naming
how a path splits: `top` (the first directory; the stem is the rest
without its extension), `parent` (the file's directory and its name without
the extension), `extension`, or `suffix` (the name's end after the last
`suffix_sep`); without `group`, `extension` when no matched file is in a
subdirectory and `top` otherwise. A group without the stem's file has a
blank cell; `incomplete=1` keeps the stems with one; only the first file of
a stem in a group is listed, and the page's `notes` say how many were left
out, or that the listing was cut short. A directory's media paths are
relative to it. A file's parameters are refused for a directory and a
directory's for a file, rather than ignored.
`/tableview/api/info` names the file or directory, a file's size, download,
and the separator its extension suggests, and the bases; a JSON Lines file
names its format, and text documents name their preview. The page renders
Markdown with a source toggle, shows a `.csv` or `.tsv` file as a table of
text cells, its first row the header, with a source toggle, and safely highlights supported source/config
languages from the local Highlight.js bundle in text panes; Markdown rendering and
highlighting are limited to the first 2 MiB, after which
the source is shown. Text panes, highlighted or not, and Markdown source number their
lines from 1 across the pages loaded, in an element apart from the text that a
selection leaves out. PDFs use the browser's inline PDF viewer and also link to a new
tab. Opening a Markdown, script, or PDF file directly shows its content, and
table row APIs refuse to treat it as a delimited table. The
page opens a cell's media in tabs of the active pane of panes
above the table, which keeps the height of the page below its header, so
open panes scroll the page rather than shrink the table; panes
split right or down, one pane always active, and Equal sizes gives every
pane the same share, a split nested the same way counting its panes; tabs move between panes by
drag and drop, a drop near an edge splitting that pane; audio shows a
waveform and a spectrogram the browser computes from the decoded samples, each
with a grid at round times that the time axis labels, and a vertical scale of
amplitude or frequency; a bar between them sets the waveform's height for the pane,
and the waveform alone fills it;
of the channels' mix or, for a file of more than one channel, any one
channel chosen per file, which the player then plays alone from every
speaker (Mix plays the file as it is); a plot whose size changes is drawn
stretched from its last drawing until the size holds, then computed again,
and linked panes share one time range and playback time. The page keeps the separator, header, media
base, directory listing and expanded paths, filters, sort, Describe, page, and page size in its
URL fragment, and drops
the filters and sort when the separator or the listing changes. Clicking
a directory in Files expands it, loading only its immediate children;
clicking again collapses it and removes its descendants from the expanded
scope. Expansion preserves the filters, sort, and current page (clamping
the page if collapse reduces the page count); a failed expansion is shown
as an error and the previous scope is restored. Group by stem shares this scope and never expands directories
implicitly. A directory row's arrow shows that directory in the same window
as the source's `child`, a new history entry, so Back returns; the page's
name is the path from the source, each directory above linking to its own
page, after an up link (also Alt+↑) to the parent, which is disabled at the
source itself: the viewer never moves above the directory it was opened on.
These links open in a new tab with a modifier, as links do. Moving keeps
Files or Group by stem and starts the rest of the view afresh; open panes
stay, each file still read from where it was opened and titled by its path
from the source. A directory that cannot be shown leaves its error and no
rows of the page before. Implemented by
[internal/tableview](../internal/tableview/), including
[jsonl.go](../internal/tableview/jsonl.go), and
[internal/webui/table_view.go](../internal/webui/table_view.go), with the page in
[table_view.js](../internal/webui/assets/table_view.js) and
[table_view_panes.js](../internal/webui/assets/table_view_panes.js),
[web_app_highlight.js](../internal/webui/assets/web_app_highlight.js),
[web_app_previews.js](../internal/webui/assets/web_app_previews.js), and
[web_app_markdown.js](../internal/webui/assets/web_app_markdown.js); covered by
`TestWebTableViewerReadsArtifacts` in
[conformance/05-web/table_view_test.go](../conformance/05-web/table_view_test.go), with
the rules in [internal/tableview/filter_test.go](../internal/tableview/filter_test.go),
[internal/tableview/directory_test.go](../internal/tableview/directory_test.go),
and [internal/tableview/media_test.go](../internal/tableview/media_test.go) (whose
sample files ffmpeg made, with ffprobe's values),
the page checked by `TestTableViewPagesInBrowser` and
`TestTableViewFiltersInBrowser`, `TestTableViewShowsMediaInBrowser`,
`TestTableViewExpandsDirectoriesInBrowser`, `TestTableViewGroupsStemsInBrowser`, `TestTableViewOpensFilesInPanesInBrowser`,
`TestTableViewMovesTabsAndLinksPanesInBrowser`,
`TestTableViewOpensTableFilesInBrowser`, `TestTableViewMovesBetweenDirectoriesInBrowser`,
`TestTableViewShowsTextFilesInBrowser`, `TestTableViewAsksForAnUnregisteredFormatInBrowser`, `TestTableViewOpensUnregisteredMediaInBrowser`,
`TestTableViewChoosesAChannelInBrowser`, `TestChannelSamplesMixesChannels`,
`TestTableViewPlotsComputeOnceInBrowser`, and `TestSpectrogramFindsATone`, and the row's link by
`TestLaunchWithOpensTheTableViewerInBrowser` in
[internal/webui/table_view_test.go](../internal/webui/table_view_test.go).

**WEB-20** `rotari tableview PATH` serves the Table viewer (WEB-19) for one
delimited or JSON Lines table, Markdown or supported source/config text, PDF
document, image, audio, or video file, or directory outside
any project: the directory, or the
file's, is the only root anything is read under and the only base its
relative media paths resolve from, through `os.Root`, with the same
refusals. Its tab title starts with `rotari Table viewer` followed by the
source name, and its favicon matches the browser's light or dark color
scheme. For a directory, `child` names a file or directory inside it to
view instead, under the same root, so a table or document file it lists opens as
WEB-19 describes, and a file of an unregistered format asks for one as there. An image, audio, or video file (the inline types WEB-6 lists
but PDF) is one row in a directory's Files columns, its `path` the file's name
relative to its own directory (`base=file`, the only base its rows take;
`sep` and `header` are refused), and the page shows that row with the file
open in a pane; `child` is refused for a file, and when it is not a
clean relative path, leaves the root through a symlink, or is missing. It listens on `--host` (default `127.0.0.1`) and `--port`
(default 8788, or the next free port when `--port` is not given), prints
`rotari tableview listening at http://ADDR`, serves the page's fonts and
design tokens itself, and, with `--auth-token` or `ROTARI_WEB_AUTH_TOKEN`,
requires the token as `rotari web` does. A missing path or no path fails
before listening. Implemented by
[cmd/rotari/tableview.go](../cmd/rotari/tableview.go) and `TableViewHandler`
in [internal/webui/table_view.go](../internal/webui/table_view.go); covered by
`TestTableViewCommandServesOnePath` and `TestTableViewCommandReadsAnUnregisteredFormat` in
[conformance/05-web/tableview_command_test.go](../conformance/05-web/tableview_command_test.go).

**WEB-30** The Table viewer has a current row, marked with `aria-current`.
`↓` and `↑` make the next or previous row current in the displayed order, under
the current filters and sort and across pages, stopping at either end; from a row
not on the page, they take the page's first row. A click on a row's own text
moves the same way. A click on a cell's file, or **Open row**, makes its row
current and opens the file. Focus does not stay
on the clicked control, so the keys below keep working.

One cell of the current row is framed: the one clicked, or at first the row's
first shown file (or first shown column, WEB-66). The frame keeps its column as the row moves. `←` and
`→` move it along the row, stopping at either end, and open nothing. `Enter` opens
the framed file, and `Shift+Enter`, like a row's **Open row**, the row's files side by side. On a
directory row, `Enter` shows that directory in the same window, as its **→** does,
whichever cell is framed; a held `Enter` goes no further, and a tab that has not yet
followed to the row keeps its file. `Space`
plays or pauses the framed file, in its tab or, when it is not open, in a new tab
of the active pane; playing one pauses the others. On a cell without an audio or
video file, it plays or pauses the active pane's file. A row change never starts
playback.

Opening Describe scrolls the page to the table and the table to its head. Opening
a file with a click, **Open row**, `Enter`, or `Shift+Enter`, or a histogram, scrolls
the page to the panes; a file following a row move or opened by `Space` does not.

**Open row** is offered on each row of a table whose page names files in more than
one column, and of a stems view, for a row with a file in a column it opens. A
checkbox in each such column's header chooses whether the column opens with the
row; at first those naming an image, audio, video, or PDF file on the page do.
The choice is kept in the URL fragment as `open_cols`, the chosen columns'
positions joined by commas, and is dropped when the separator or the listing
changes. Opening a row replaces the panes with one per chosen column, in column
order: up to three side by side, more in rows of about as many panes as there
are rows. A chosen column without a file in that row gets a pane saying so.

About 150 ms after moves stop, the active pane's current tab, and every pane's
current tab that opened with its row, if it was opened from
a row of this table, shows its column of the new row, keeping the layout and
resetting the file's time range, playback position, and channel. Other panes and
hidden tabs stay as they are. While a pane shows a tab opened with its row, the
panes' toolbar names that row. Moves scroll only the table to keep the row in view,
and the page only as far as the table cannot: when the part of the table in view has no
room for a row, or for a row near the table's end, which the page cuts off however far
the table scrolls. What then changes in a pane, such as a file's status line going once it is
read, does not scroll the page. Only the last row is loaded after a held key. If the new row has no file there (a blank cell, a directory row, or a
file with an error), the tab says so and can go on following; it never keeps the
previous row's file.

The row number is kept in the URL fragment as `row`, and reloading marks it
without opening files. A value that is not a positive integer or not on the page
marks nothing. Filters, the sort, and paging keep it. A different separator, header
row, base, listing, expansion, or directory clears it, and tabs opened before that
no longer follow, because row numbers then mean something else.

Keys are left alone with a modifier held and when focus is in an input, select,
textarea, editable element, or audio or video element; `Enter` and `Space` also on
a button or link. `Space` scrolls the page as usual when there is nothing to play. The rules are the same in a live viewer and a static snapshot, and
there are no row keys for a document preview. Implemented in
[internal/webui/assets/table_view.js](../internal/webui/assets/table_view.js) and
[table_view_panes.js](../internal/webui/assets/table_view_panes.js); covered by
`TestTableViewerMovesBetweenRows` and, in Chrome, `TestTableViewerRowKeysInBrowser`
in [conformance/05-web/table_view_rows_test.go](../conformance/05-web/table_view_rows_test.go).

**WEB-32** A Table viewer tab dragged past the edge of its window, or a pane's **Open
in a new window** button, moves the file to a window of its own showing only panes,
at the current playback position; a blocked window leaves the tab and says so. There,
a pane's **Back to the table** button returns the file to the window with the table,
and says so if that window does not answer. A tab dragged between windows moves to the
pane it lands on, by the same zones as within a window, or to the active pane when
dropped elsewhere. Row moves change the file in the window last clicked in or moved
to, under WEB-30's rule for the active pane, and arrow keys in a window of its own move
the table. `Space` there plays its file, and the table's `Space` plays the file in that
window while it has the row moves. Playing with `Space` pauses other windows. Closing
the window closes its files, and row moves return to the table's window. These need a
`BroadcastChannel`; without one a window still opens, but does not follow or return a
file. Implemented in
[internal/webui/assets/table_view_windows.js](../internal/webui/assets/table_view_windows.js);
covered by `TestTableViewerMovesTabsToWindows` in
[conformance/05-web/table_view_rows_test.go](../conformance/05-web/table_view_rows_test.go),
which cannot use real windows or drags.

**WEB-117** The Table viewer of `rotari web` edits text files where the terminal is offered
(`--allow-terminal`), on a connection the terminal accepts, and nowhere else: not with job
control alone, not in `rotari tableview`, and not in a static snapshot. Elsewhere no page
offers it, and both requests answer 403. A text pane has **Edit**, and a table's own file
**Edit as text**. `GET /tableview/api/edit`, with the source, `ref`, and `base` of `api/text`,
answers the file's `text` with lines ending in `\n`, a `hash` of its contents, its `newline`
(`lf` or `crlf`), and whether it has a byte order mark (`bom`). `PUT` with a JSON body
(415 otherwise) of `text` and `hash` and no other field writes the text only over contents
with that hash, answers the new `hash`, and otherwise answers 409 and writes nothing. Line
endings, a byte order mark, a missing last newline, the permissions, and the group stay as
the file has them; extended attributes and access control lists do not. A symbolic link is
followed, and its target changes. The text is written to a temporary file in the same
directory, renamed into place when whole, so a failure leaves the file as it was and a
program that has it open, such as a shell running the script, goes on reading what it
opened. Another program's write between the last check and the rename is not noticed.
Refused with the reason (422): a file that is not UTF-8 text, mixes line endings, is over
2 MiB, has other hard links or another owner, or is not writable, or whose directory is not;
and any file in a project's directory of a basedir, which rotari writes under its locks. A
run's saved environment is refused as everywhere (403). The page never drops unsaved text
without asking: closing its tab, its pane, or the page, returning to reading, opening a row's
files, and moving the file to another window ask first, and a row move leaves its tab and
opens the next file in another. After a 409 it offers to show the differences, take the
file as it is, or write over it, which names the contents then read. Vim keys and line
wrapping are kept in the browser. The editor's script loads when first used. Implemented in
[internal/webui/table_view_edit.go](../internal/webui/table_view_edit.go),
[internal/fileops/edit.go](../internal/fileops/edit.go),
[table_view_editor.js](../internal/webui/assets/table_view_editor.js), and
[table_view_panes.js](../internal/webui/assets/table_view_panes.js); covered by
`TestTableViewerEditsAFile`, `TestTableViewerEditsOnlyWithTheTerminal`, and, in Chrome,
`TestTableViewerEditorInBrowser` in
[conformance/05-web/table_view_edit_test.go](../conformance/05-web/table_view_edit_test.go), and
the rules for files by [internal/fileops/edit_test.go](../internal/fileops/edit_test.go).

**WEB-118** Where it edits files (WEB-117), and nowhere else, the Table viewer makes, renames,
moves, and deletes the entries of a directory it shows; elsewhere the request answers 403 and no page
offers it. `POST /tableview/api/files`, with the source, takes a JSON body (415 otherwise) of
`op` (`create`, `mkdir`, `move`, or `delete`), `path`, and, with `move` alone, `to`, both paths
inside the source's directory. One that leads outside it, the directory itself, and a
name that is not one path element answer 400, an entry that is gone 404, and one whose name is in
use 409: nothing is ever replaced. Symbolic links on the way to an entry are followed, but a
link that is the entry is itself what moves or goes, and its target stays. Refused with the
reason (422): an entry in a project's directory of a basedir, and moving or deleting a
project, a basedir, or a directory that is found to hold one, which is any basedir the server
lists, and otherwise one whose projects are in the directory itself. A run's saved environment
is refused (403). The next listing shows the change. On the page, **New file** opens the file to
edit; **Delete…** asks, saying how many entries a folder holds directly and which unsaved text
goes too; a rename or move is not made while a tab of this window holds unsaved text of the file
or of one below the folder; those tabs then follow to the new path, and a deleted file's close. A
file's own page goes to the file's new path, or up once it is deleted. Tabs in other windows are not
told. Implemented in [internal/webui/table_view_files.go](../internal/webui/table_view_files.go),
[internal/fileops/fileops.go](../internal/fileops/fileops.go),
[internal/state/state_files.go](../internal/state/state_files.go), and
[table_view_files.js](../internal/webui/assets/table_view_files.js); covered by
`TestTableViewerChangesFiles`, `TestTableViewerChangesFilesOnlyWithTheTerminal`, and, in
Chrome, `TestTableViewerFilesInBrowser` in
[conformance/05-web/table_view_files_test.go](../conformance/05-web/table_view_files_test.go).

**WEB-66** The Table viewer's columns can be hidden and reordered for display.
A header's `×` hides its column. The **Columns** menu lists the shown columns in
the order shown, each with buttons to move it earlier or later, then the hidden
ones, each with a box to show or hide it, and offers **Show all** and **Reset**,
which shows every column in the source's order. Dragging a header moves its
column, with a mark where it will land; a press that moves less than 4 px is a
click, so the header still sorts, and a drop does not. The last shown column
cannot be hidden. A column shown again goes before the first shown column that
follows it in the source, or last. The fragment keeps the layout as `cols`, the
shown columns' positions, counted from 0, in the order shown, and leaves it out
for every column in the source's order; positions that are not whole numbers,
repeat, or are past the last column are left out, and a layout naming none that
exists shows every column. A new separator or directory listing forgets it.
`←` and `→` move through the shown columns in the order shown, and a frame in a
column that is hidden starts again on the row's first shown file (WEB-30).
Describe's rows follow the layout. **Open row** opens the files of shown columns
only, in the order shown, and is offered when more than one shown column names
files; a hidden column keeps its choice for when it is shown again. Filters, the
sort, and **Export rows** (WEB-31) see every column in the source's order. A
static snapshot (WEB-22) changes the layout as a live page does. Implemented in
[internal/webui/assets/table_view.js](../internal/webui/assets/table_view.js);
covered by `TestTableViewerArrangesColumns` in
[conformance/05-web/table_view_columns_test.go](../conformance/05-web/table_view_columns_test.go),
which cannot lay out headers, so its drag points at boxes it sets.

**WEB-31** `/tableview/api/export`, with the parameters of `/tableview/api/rows`
except `offset`, `limit`, and `base`, which are refused, downloads every row the
filters select, in the sort's order, under the same roots and refusals and limits
as `rows`, with whole cells. A delimited file gives records in its separator, with
its own first record as the header when `header=1`; quoting and line endings may
differ, but reading the output with the same settings gives the same cells. A JSON
Lines file gives each selected record's original line. A directory listing gives
CSV of the listing's columns and rows, covering expanded directories only. No rows
give the header alone. The file is named `<stem>.export<ext>`, or
`<directory>.export.csv`. Anything refused is refused before the first byte; a read
failing later aborts the connection, so a short file cannot pass for a whole one.
The page offers it as **Export rows** once the selected rows have loaded and at
least one matched. A static snapshot has no export. Implemented in
[internal/tableview/export.go](../internal/tableview/export.go) and
[internal/webui/table_view.go](../internal/webui/table_view.go); covered by
`TestTableViewerExportsRows` in
[conformance/05-web/table_view_export_test.go](../conformance/05-web/table_view_export_test.go).

**WEB-22** `rotari tableview --static-dir DIR FILE` writes a static snapshot
of the Table viewer for one delimited or JSON Lines table instead of serving,
reading under the file's directory as WEB-20 does. A delimited file is read
with the separator its extension suggests and a header row; a JSON Lines file
uses its record keys as columns. The snapshot embeds every row (at most
10,000, more fail), each column's ascending and descending order, and
Describe over the whole file, and copies each image, audio, video, or PDF file its cells name
that the live viewer would show (at most 10 MiB each and 100 MiB in all, or
the export fails) into `media/`, and prints how many rows and media files,
and how many bytes of them, it wrote. Its tab title starts with
`rotari Table viewer` followed by the file's base name, and its favicon is
the rotari mark. The page is named by the file's base name,
not its path. `table_view_static.js` answers the page's `api/info`,
`api/rows` (paging and sorting), and `api/describe` from the snapshot and
links media cells to their copies; the page disables the separator and header
controls for delimited files, and shows the reason in place of the filter
form. Filters, and delimited separator/header settings, cannot be changed;
a request with filters, another delimited separator or header, or another base
answers 400 with the reason. `--host`, `--port`, and `--auth-token` are
refused with `--static-dir`; an `auth-token` from `ROTARI_WEB_AUTH_TOKEN` or
config is ignored with a warning, as for `rotari web` (WEB-3). Also refused are a
Markdown/script/PDF document, an image, audio, or video file, a file of an unregistered format (WEB-19), a directory, and an output directory that contains the file, since the export
replaces it. Implemented by `GenerateStaticTableView` in
[internal/webui/table_view_static.go](../internal/webui/table_view_static.go)
and `table_view_static.js`; covered by
`TestTableViewCommandWritesAStaticSnapshot` in
[conformance/05-web/tableview_command_test.go](../conformance/05-web/tableview_command_test.go),
with the page checked by `TestStaticTableViewInBrowser` and the refusals by
`TestStaticTableViewRefuses` in
[internal/webui/table_view_static_test.go](../internal/webui/table_view_static_test.go).

**WEB-23** The live Recent jobs page (`/jobs/`) offers window presets
(`1h`, `6h`, and the default `24h`) and a range bar showing 1, 7 (the
default), or 30 days, with the listed state directories' runs from
`/api/activity` behind it (WEB-93); `‹` and `›` page it by its width, `›` disabled when it ends now.
Dragging on the bar selects one range, snapped to 15 minutes, an hour, or 6
hours by width; a click selects the local day (the hour on the 1-day bar)
under it; dragging the selection's ends resizes it and its middle moves it.
The page reloads with `from` and `to` (RFC 3339) or `window`, and the bar's
`view` and `end` when they are not the defaults; a range opened without them
is shown. The page then lists unfinished jobs and jobs that finished from
`from` up to `to`, or inside the window before now, and names which under
its title. With neither, it lists the 24 hours before now unless the
listed state directories' latest run, by the end of every run meeting the time since the
latest start, ended before them; then it opens on the 24 hours up to that end,
rounded up to the minute, so quiet state directories show their last work. The static
`jobs/index.html` lists the same default without the bar. `since`, which the page took before, answers 400 rather than
being ignored, as do another window or view, a window with a range, `from`
without `to` or the reverse, a malformed time, `to` not after `from`, `from`
not before now, a range over 30 days, a future `end`, and a repeated
parameter. A finished run that started after the range ended is not read for
the jobs it ran itself, which finished later; jobs carried from an earlier
run keep that run's times and are still listed by them. Implemented by
`parseJobsSelection` in
[internal/webui/jobs_range.go](../internal/webui/jobs_range.go) and
`joblist.CollectFinishedIn` in
[internal/joblist/joblist.go](../internal/joblist/joblist.go), with the bar
drawn by `renderJobsRange` in `jobs_template.html`; covered by
`TestRecentJobsSelectsFinishedJobsByRange` in
[conformance/05-web/recent_jobs_test.go](../conformance/05-web/recent_jobs_test.go),
which cannot age a run and so leaves the latest-run default to
`TestResolveJobsDefaultFollowsLatestRun` and
`TestWebJobsPageDefaultsToLatestRun`, with the bar checked by `TestJobsRangeBarInBrowser` in
[internal/webui/jobs_page_test.go](../internal/webui/jobs_page_test.go) and
carried jobs by `TestCollectFinishedInKeepsCarriedJobsOfLaterRuns` in
[internal/joblist/joblist_test.go](../internal/joblist/joblist_test.go).

**WEB-24** A job that has started shows its latest attempt's ID from
dispatch on, while it runs and before the run has a summary: in `/api/run`
and the run page as on the Recent jobs page, in `rotari jobs`, and in the run
view of `show --wide`. A job without an attempt in the run, as a carried job,
shows the attempt its recorded result names; a job not started yet shows none,
even when a retry will execute it again and it has an earlier attempt. All of
them take the ID from `jobstatus.AttemptID` in
[internal/jobstatus/job.go](../internal/jobstatus/job.go); covered by
`TestRunPageShowsRunningAttemptID` and
`TestRetriedJobsShowTheSameAttemptEverywhere` in
[conformance/05-web/running_attempt_test.go](../conformance/05-web/running_attempt_test.go)
and `TestLoadJobsShowsRunningAttemptID` in
[internal/web/loader_test.go](../internal/web/loader_test.go).

## Editing rules

- Edit HTML, CSS, and JavaScript in `internal/webui/assets/`, not in `webui.go`.
- Keep JavaScript additions in the responsibility file that owns the behavior.
- Prefer stable semantic classes and data attributes for UI behavior and tests;
  do not identify controls by their visible labels when a class or attribute can
  express the meaning.
- Tests should inspect final generated HTML for required hooks and obsolete
  vocabulary. Avoid assertions that depend on formatter whitespace or quote
  style.
- Scripts marked `// @ts-check` are checked against their JSDoc types by
  `npm run typecheck` ([internal/webui/tsconfig.json](../internal/webui/tsconfig.json),
  shared types in `assets/web_globals.d.ts`); CI and `scripts/check.sh` run it.
  Mark a script when rewriting it, and keep it passing.
- Run pre-commit on changed files, `go test ./...`, and `go build ./...` after
  Web asset changes.

## Generated Web pages

**WEB-34** With the terminal off (`--allow-terminal=false`, or as WEB-85 says) the terminal's routes answer 404
and pages do not offer it, and the flag, given, is rejected with `--allow-control=false` or `--static-dir`. With it, as with
`--allow-exec`, every route requires the Web token, generated and printed when none is set, and
`Host` and `Origin` are checked (WEB-14). The WebSocket at `/_terminal/ws` also requires HTTPS
or a direct loopback connection, even with a token, and so do `/_terminal/shells`, which lists the
shells on `GET` and starts one on `POST` with `rows` and `cols` (409 at the limit), and, for the Explorer
(WEB-42), `dir`, an absolute directory to start in instead of where the page's place would, refused with the
reason (400) when it is not an existing directory or comes with `run`, never started elsewhere, and
`/_terminal/shells/ID`, which ends one on `DELETE` (404 if it is not running) and names it on `PATCH` with
`{"name": ...}`, up to 64 characters on one line, or empty for none. `GET /_terminal/shells/ID/preview`
says where a shell is now and what it runs without connecting to it, so it takes the shell from no page and
leaves its output unseen: `"cwd"`, the working directory of its current shell (WEB-52), or `"cwd_error"` saying why it could not be
found, and `"command"`, the command line of the program the current shell runs in the foreground, absent while it
is at its prompt, or `"command_error"` saying why it could not be found, and `"processes"`, the processes below the shell with their
`pid`, `ppid`, `depth` (1 for its children), and `command`, each child followed by its own, or `null` with
`"processes_error"` saying why they could not be listed (404 if the shell is not running, 405 for other methods).
`GET /_terminal/projects` lists each project with shells once, with `basedir` and `project`: `runs`, how many runs it
has, and `last_run`, the run `rotari show` reads when given none (the last one started), with `run_id`, `run_name`, `lifecycle` as the run page labels
it, `tone`, its status colour, `started_at` and `finished_at` when its files say, and `jobs`, its jobs counted by the
run page's Jobs card groups (`run` in progress, `pending`, `bad` failed, `ok`, `warn` blocked, `off` other); or
`status_error` saying why its runs could not be read (405 for other methods). Shells of no project, or of a basedir's own, are not listed.
`GET /_terminal/window`, followed by
the path of a page such as `/project/p`, is the panel's page of its own (405 for other methods). `PUT /_terminal/order` with `{"ids":
[...]}` arranges the project of the first running shell named, with others of it following and shells that have
ended or are of another project ignored; the list then gives each project's shells in that order, with a new one
last. `POST` and
`/_terminal/here`, which says where a new shell would go, take a page's place: `project`, with
`basedir` for a mounted one (404 if unknown), and `run`, read on the server and never a path from the
page; `basedir` with no project, empty for the server's own, is the place of that basedir's own pages, and
`run` with no project is refused (400). A shell runs as `$SHELL -l` or `/bin/sh` with the server's environment less the Web token, bash and zsh by default as WEB-49 says. With
a project, it starts where `run`, or the project's latest run, started. If that cannot be found or
does not exist on this host it starts in the home directory and says why in its first line, escaped,
which replays with its output. A basedir's own shell, with `basedir` and no project, starts in the basedir's
parent when the basedir is named `.rotari-state` or the parent's `.rotari.toml` names it as `basedir`, a relative
value read from the parent, and otherwise in the home directory, saying nothing; when that parent does not exist
on this host or its `.rotari.toml` cannot be read, it starts in the home directory and says why, as above. With
neither it starts in the home directory, and belongs to no project. A project's shell has `ROTARI_BASEDIR` and
`ROTARI_PROJECT_NAME` set to its basedir and project, and a basedir's own shell `ROTARI_BASEDIR` set and
`ROTARI_PROJECT_NAME` removed, and a shell of no project has both removed, whatever the server's environment
says, so `rotari` typed there acts on no project the server was started with. Every other variable of the server's
environment, other `ROTARI_*` defaults included, passes on unchanged. Up to eight shells run per project of a
basedir, as many for each basedir's own, and thirty-two in all, or what
`--terminal-max-shells-per-project` and `--terminal-max-shells` say. `--terminal-shell` replaces `$SHELL`, and
`--terminal-replay-size` the 256 KiB of output kept per shell. These flags and `--terminal-idle-timeout` are
rejected on the command line without `--allow-terminal`, and with a bad value from anywhere when the terminal is on,
before the server starts. `--allow-terminal`, `--allowed-host`, and these options may also come from the environment or
a config, as WEB-36 says. A shell's `unseen_output` says it has printed something since a connection last showed it, and starts false
until one has; its `command_finished` says a command it ran in its foreground ended, back at its current shell's prompt
(WEB-52), or its marks said a command ended (WEB-55), while no connection showed it, and a connection showing it clears
it; its `last_command` is WEB-55's; its `running` says a command holds
its foreground, rather than its current shell at its prompt, as the list is made, and its `program`, present only then, is
the name of the program that does: the last path element of its first argument without a leading `-`, a pipeline's first
program, at most 64 bytes, with U+FFFD for what is not UTF-8, a control, or a bidirectional formatting character, and
absent when it cannot be read; its `started_at` is when it started and its `active_at` when it last printed or was typed into,
which the list's `now` dates by the server's clock. A shell's `id` is never reused while the server runs, its `number` is the lowest not in
use in its project when it started, and its `link` is the page that shows it: its project's page, its basedir's
All projects (`/projects/`, WEB-89) for a basedir's own shell, and `/activity` for one of no project. A connection names its shell with
`shell`, and never starts one: a shell not running closes it with 4005. A shell outlives its
connections and replays recent output to the next, except what came before a `clear` message. A new connection to it takes it over, closing
the last with code 4001; one with `takeover=0`, which a page reconnecting by itself sends, gets 4001
itself when another connection has that shell. An attached reader receives output in order without loss while it
keeps reading; a slow reader makes the program wait, and a reader taking nothing for 30 seconds is detached. The
panel's page keeps reading, and lets go when it cannot show what it read soon enough (WEB-33).
Without an attached reader, the program continues and only recent output is kept for replay. A connection
whose replay begins with output an earlier connection received is first sent a text message,
`{"type":"replay","answered":N}`, saying how many bytes that is. The panel answers none of the questions in those bytes
(such as `ESC [ 6 n`, the cursor's position), nor any when a fold writes the screen again, since the answer would be input
to whatever runs by then; what is typed meanwhile is sent. It answers a question no connection has received, such as one
asked before the page first connects or with no page open. A page being left closes its connections itself, since a
browser may keep it frozen, with its connections open and unable to answer, for Back; shown again from there, it connects
to the shells it had as an opened page does, but not to one that another connection had taken (`TestTerminalSaysWhatWasAnsweredBefore`, `TestTerminalPanel`, and in headless Chrome
[`TestTerminalAnswersOnceInBrowser`](../conformance/05-web/terminal_answers_browser_test.go)). Covered by
[`TestTerminalStreamsOutputBurst`](../conformance/05-web/terminal_stream_test.go), `TestSlowReaderMakesTheProgramWait`,
and `TestProgramsDoNotStallWithNothingAttached`. Connections to different shells do not disturb each
other. A shell ends with its own exit or `DELETE` (4002 with how it ended). All of them end on
signing out and the server stopping (4004) or being killed; with no idle limit, the default, nothing else ends
them, however long no page is open (`TestTerminalShellsHaveNoIdleLimitByDefault`, `TestNoIdleLimitKeepsTheShells`).
`--terminal-idle-timeout` sets a limit, `0` meaning none and any other value at least two minutes: they then also end
after that long with no connection to any shell and no `POST` to `/_terminal/alive`, which every open page offering
the terminal sends each minute, whatever its panel shows and whether or not it is in view (`TestTerminalPanel`). The
limit is checked at the package level by `TestIdleLimitAppliesToTheShellsTogether` and
`TestKeepAliveHoldsTheIdleLimitOff`. A process that left its session or ignores the hangup,
including a run started in a shell, goes on. Covered by the tests in
[conformance/05-web/terminal_test.go](../conformance/05-web/terminal_test.go).

**WEB-55** With `rotari web --allow-terminal`, the server reads the OSC 133 marks in each shell's output as it passes,
outside the alternate screen (private modes 1049, 1047, and 47) and across the chunks it comes in, an escape sequence
longer than 64 KiB being dropped: `C` starts a command, its line from `cmdline_url=` percent-decoded (none when absent
or undecodable), and `D;STATUS`, or an `A` before any `D`, ends it, with the status when it is an integer; a `D` or `A`
with no command started is nothing. It keeps each shell's last ended command, in memory with the shell, and the shell
list gives it as `last_command`: `command`, `exit` (null for none), `started_at`, `ended_at`, `sequence` counting the
shell's ended commands, and `notify`, whether its group's notification config asks for it (its `[terminal]`:
`command_failure` for an exit other than 0 or none, `command_success` for 0, and `min_seconds` for how long it must have
run; the file read as the list is made, project then basedir then global, the global one alone for a shell of no
project), or `notify_error` saying why that file could not be read; absent before a command has ended. The panel rings
a tab's bell red, saying the command, its exit, and how long it took, when the command that ended out of sight exited
other than 0, and each All shells card has a line on its shell's last command, red for such a failure. A page offering
the terminal, after its first list, raises a desktop notification for a newly ended command marked `notify` in a shell
it does not show or while it is hidden, only when the browser permits notifications and the page's toggle for runs'
notifications is on, with the shell's ID and end as its tag and once across the browser's pages; a click brings the
page forward and shows the shell. A hidden page asks for the list every 30 seconds, and only when it can notify.
Nothing is written to the runs' notification records. Implemented in `internal/terminal/commandmarks.go`,
`internal/notification`, `internal/webui/terminal.go`, and the panel in `web_shell.js`; covered by
[`TestTerminalShellListSaysTheLastCommand`](../conformance/05-web/terminal_command_results_test.go), `TestCommandMarks`,
`TestKeeperKeepsTheLastCommand`, `TestTerminalSettings`, and `TestTerminalPanel`.

**WEB-54** The terminal's **Link terminal and project** button is on by default. Turned off, a page moving to
another project, basedir, or global page leaves the selected terminal group and its panes alone; choosing another
group in its list or a shell in **All shells** switches the terminal without moving the page. The setting, selected
group, and each group's pane layout are kept for the browser tab through page loads, and handed to its own window
and back, even when the page is reloading and misses the window's messages. The same choice applies in that window.
An independently opened terminal window does not change its opener's saved terminal state.
Turning the link on has the panel follow the current page; its
window follows the page except on Activity and History search, which leave it as WEB-33 says.
Choosing a project in the relinked window moves the opening page even if it misses the outgoing window
document's messages. When unlinked, **+**
and splits start in the terminal's group, and the Explorer starts a shell there in the named directory; **Open a
terminal here** explicitly switches to the page's project and starts in its run. A send button still types into
the displayed shell without Enter, naming its project when it differs from the page's. Differently escaped paths
to the same project name its group once, and starting a shell keeps characters such as `+` and `&` in that name.
A later group choice wins over an earlier pending lookup or shell start. With the link on, a page of another
project of the same basedir keeps the panes that showed the basedir's own shells (WEB-56). Implemented in
[web_shell.js](../internal/webui/assets/web_shell.js); covered by `TestTerminalPanel` and
[`TestTerminalProjectLinkInBrowser`](../conformance/05-web/terminal_project_link_browser_test.go).

**WEB-56** With `rotari web --allow-terminal`, a project's page shows the project's tabs and its **+**, then a
divider saying **All projects**, whose tooltip names the basedir, the tabs of its basedir's own shells (those of All
projects and Recent jobs), and a second **+** that starts another of those where All projects would and shows it in
the pane with the keys, off at that group's limit; the divider and second **+** are there with no shared shell
yet. A basedir's own pages and the pages of no project show
their own group alone, and no page shows another project's, another basedir's, or no project's shells beside its
own. A shared tab is shown, split to, and chosen in All shells as the project's are, without moving the page, and
the bell and unseen mark work on it alike; its menu and dragging arrange it among the shared tabs only, and the
order goes to the server for that group. The first **+**, its group limit, and the project list keep to the
project's own shells. Opening the panel on a project with no shell of its own but shared ones shows them and starts none. The
browser tab remembers the panes it last showed with their group; a page of another group, as following a link
with the project link on loads, shows the remembered panes that held the basedir's own shells it shows, in their
places, the focus staying on one that had it, while of the panes that held other shells the one with the focus,
or the first, shows the page's group's last shown shell, or its first, and the rest close. Choosing another
group's shell in All shells shows it in that group's own layout instead. With the link off, a page leaves the
terminal as WEB-54 says. Implemented in [web_shell.js](../internal/webui/assets/web_shell.js); covered by
`TestTerminalPanel` and
[`TestTerminalSharedShellsInBrowser`](../conformance/05-web/terminal_shared_shells_browser_test.go).

**WEB-57** With `rotari web --allow-terminal`, `POST /_terminal/shells/ID/place` moves a running shell to the place
its query names as `POST /_terminal/shells` names a new shell's (`basedir` ID, `project`): a project that exists in
that basedir, or with no project the basedir's own shells. A run or directory, or no place, is 400; an unknown
basedir, project, or shell 404; a shell of no project, a shell not started with rotari's integration (WEB-49: other
shells, or the integration off), and a group at its limit 409; a closed server 503. The shell keeps its ID and name,
goes after its new group's shells with the lowest number free there, and its later directories count for that group's
history (WEB-45); the answer is the shell as the list gives it, which also says `movable` for a shell of a basedir
that follows moves. The shell takes `ROTARI_BASEDIR` and `ROTARI_PROJECT_NAME` of its new place (the latter unset for a
basedir's own) as WEB-49 says, before the next command typed at its prompt or, while a command runs, when it returns
to its prompt; what already runs keeps its own, and a bash or zsh started inside takes it too. In **All shells**, a
movable shell's card can be dragged onto another group with a basedir and room, and its **Move** icon lists those groups
and the projects and basedirs' own with no shell (a full group shown and disabled); either moves it, redraws the list
with the keys on its card, and says where it went and that its next command uses it; a refusal is said at the
dialog's top. Shells of no project, and shells that do not follow moves, have the icon disabled saying why and cannot
be dragged; nothing takes a drop as no project. A pane showing a shell that moved out of its page's view, by this page
or another, shows the next free shell of the view, closes when other panes remain, or else says where it went with
**New shell**. Implemented in `internal/terminal/keeper.go`, `internal/webui/terminal.go`, and
[web_shell.js](../internal/webui/assets/web_shell.js); covered by
[`TestTerminalMovesAShell`](../conformance/05-web/terminal_move_test.go),
[`TestTerminalMoveInBrowser`](../conformance/05-web/terminal_move_browser_test.go), `TestMoveTakesAShellToAnotherGroup`,
`TestMovedShellTakesItsPlaceVariables`, the `internal/webui` `TestTerminalMovesAShell`, and `TestTerminalPanel`.

**WEB-53** With `rotari web --allow-terminal` and `--terminal-shell-integration`, a bash or zsh started inside a panel's
shell marks its prompts and commands as WEB-49 says, with nothing in the user's files. The marks are in `marks.bash` and
`marks.zsh` beside rotari's startup files, which source them, and each loads once per shell. rotari's bash exports
`ZDOTDIR` as rotari's zsh directory for its whole session (the user's own, if any, in `ROTARI_USER_ZDOTDIR`), and
rotari's zsh exports it only for a command line whose first word, after assignments, `exec`, `command`, `builtin`,
`nocorrect`, `noglob`, or `-`, is `zsh` or ends in `/zsh`, putting the user's back before the next prompt; a zsh started
with it reads rotari's files, the user's through them, and has `ZDOTDIR` as the user had it once started, or, not
interactive, once `.zshenv` is read. Both export `PROMPT_COMMAND` holding a loader that keeps the last status and, in a
bash that has not loaded `marks.bash`, loads it; loaded, it makes `PROMPT_COMMAND` again from what the user's files
left, rotari's pieces taken out, the loader first and the marks' hooks around the user's, so that a `.bashrc` adding to
the inherited one runs none twice; a `.bashrc` replacing it leaves that bash without marks. When a `.bashrc` appends
hooks after the inherited loader, the first prompt can still be unmarked; the remaining gap is recorded in
[`development/ISSUES.md`](../development/ISSUES.md). A shell started with
another environment, through `ssh`, or inside `tmux` or `screen` (whose marks they keep), shows none. Implemented in
`internal/terminal/integration/`; covered by [`TestTerminalInnerShellsMark`](../conformance/05-web/terminal_inner_marks_test.go),
`TestInnerShellsMark`, `TestLastingIntegration`, and `TestKeeperKeepsTheIntegrationInTheCache`.

**WEB-52** With `rotari web --allow-terminal`, each shell has a current shell, the one its user is in: the shell the
server started it with, or an interactive shell started by hand inside it. It is the leader of the terminal's
foreground process group when that is the server's shell or an interactive shell, and otherwise, while a command
runs, the nearest interactive shell above that leader among its parent processes, or else the server's shell. A
process is an interactive shell when its program (a leading `-` aside) is `bash`, `zsh`, `fish`, `sh`, `dash`, `ksh`,
`mksh`, `tcsh`, or `csh` and its command line has options only, the value of an option that takes one (such as
`--init-file`, `--rcfile`, `-o`, `-O`, `--init-command`) skipped, with no `-c` (alone or among other letters) or
`--command` and no operand, or has `-i` or `--interactive`; so `zsh`, `-zsh`, `bash -l`, and `zsh -i` are, and
`bash x.sh` and `sh -c 'make'` are not. The shell is at its prompt when the foreground group's leader is its current
shell; otherwise a command runs. Where the shell is (the preview's `cwd`, the Explorer's Follow, Recent directories)
and whether it is at its prompt (the preview's `command`, `running`, `command_finished`, typing at the prompt) are its
current shell's. A shell inside `tmux`, `screen`, or `ssh` is on another terminal, which these do not follow.
Implemented in `internal/terminal/shells.go` and `Session` in `internal/terminal/session.go`; covered by
[`TestTerminalFollowsAShellStartedInside`](../conformance/05-web/terminal_nested_test.go),
`TestTerminalFollowsShellWithSpacedOption`, `TestProcessArgsPreserveBoundaries`, `TestInteractiveShell`, and
`TestAShellStartedInsideIsTheCurrentShell`.

**WEB-51** With `rotari web --allow-terminal`, a right click in a pane opens the panel's menu by the pointer and keeps
the browser's from opening, unless Shift is held (the browser's opens) or the program asked for mouse tracking (it
gets the click). The menu offers **Cut**, on only for a selection wholly within the command line typed at the prompt
(from its start, found as WEB-50 finds it, to the line's end, counted as WEB-50 counts, a selection run past the text ending with it), which copies
the selection and, only if that succeeds, moves the cursor to its end as WEB-50 does and sends one `DEL` per character,
then clears the selection; **Copy**, of the terminal's selection, off without one; **Paste**, which reads the
clipboard and gives it to the terminal as Ctrl+V does (bracketed when the program asked, with no Enter of its own),
or, when the browser does not let the page read it, says to use Ctrl+V (Cmd+V on a Mac), and says when it holds no
text; **Select all**; while a command line is being typed at the prompt (found as WEB-50 finds it), **Move the
cursor to text...**, which asks for text and moves the cursor to its next place in the line after the cursor, then
from the line's start, or says it is not there, **Move the cursor to the start**, and **Move the cursor to the end**
(past its text, or the cursor if further), each moving it as WEB-50's click does; and, on a command's
prompt or output (WEB-48), that command's **Copy command** and **Copy output**; where it is offered, **Open in EDITOR** (WEB-64);
**Open transcript** (WEB-60), off before the pane has any output; and last, **Keep the command at the top**, checked while the sticky line (WEB-59) is
on. Implemented in the panel in `web_shell.js`; covered by `TestTerminalPanel` and a step of
[`TestTerminalPanelInBrowser`](../conformance/05-web/terminal_panel_browser_test.go).

**WEB-50** With `rotari web --allow-terminal`, a click in the command line being typed at a shell's prompt moves the
cursor there. It applies to a press and release of the left button without Alt, Ctrl, Meta, or Shift, within 2 pixels
of each other, that leave no selection, with no link under the pointer and no mouse tracking asked for by the
program, in a pane whose last block (WEB-48) has `B` and neither `C` nor an end, outside the alternate screen, with
the view at the bottom, on a row from the line's start to the cursor's or one wrapped on from it, and not before the
start. The line starts where a shell that says where its cursor is in the line (`rotari_cursor=N`, WEB-49) puts it, N
characters back from the cursor; otherwise at the block's last `B` before its `C`, since a `B` that comes again, as
bash's in its prompt when it draws the prompt again after Ctrl+L or a list of completions, moves the start there; when
the rows from that `B` to the cursor are not one wrapped line, as after a redraw that says neither, no click moves the
cursor.
Its target is counted in characters from the start: the second cell of a wide character is the character's, a row ending without
wrapping is one character, and a click past a row's text goes to its end, or the cursor's place if further. The panel
then sends, as keystrokes, the line's character index after `ESC [ 9998 ~` and before `;` to a shell whose `A` said
`rotari_goto=1` (WEB-49), and otherwise the left or right arrow keys for the difference, as `ESC [` or, in
application cursor mode, `ESC O`; nothing when the cursor is already there, and nothing else in any case. Alt+click
stays xterm.js's. Implemented in the panel in `web_shell.js`; covered by `TestTerminalPanel`,
`TestBashSaysBAgainWhereItDrawsThePromptAgain`, and a step of
[`TestTerminalPanelInBrowser`](../conformance/05-web/terminal_panel_browser_test.go).

**WEB-49** With `rotari web --allow-terminal` and `--terminal-shell-integration`, on by default, a shell whose program
is named `bash` or `zsh` starts with rotari's own startup files; the user's files are not changed. The server writes
them when it starts to `rotari/shell-integration/HASH` under the user's cache directory (`$XDG_CACHE_HOME` or
`~/.cache`, `~/Library/Caches` on macOS), HASH from their content, each directory of it the user's, no symbolic link,
and not writable by others, and each file put back when it differs, and keeps them when it stops, for what started in
its shells outlives it; when that cannot be, it writes them to a new private temporary directory, removed when it
stops, and says why in its log. Every shell has `ROTARI_SHELL_INTEGRATION` naming the directory. bash runs with `--init-file`
naming rotari's script, which reads `/etc/profile` and the first readable of `~/.bash_profile`, `~/.bash_login`, and
`~/.profile`, as a login shell would. zsh runs with `-l` and `ZDOTDIR` naming rotari's directory, whose `.zshenv`,
`.zprofile`, and `.zshrc` each read the user's file of that name, at top level, from where zsh would have:
the `ZDOTDIR` the shell was to have, else `$HOME`, or a `ZDOTDIR` the user's `.zshenv` sets; afterwards `ZDOTDIR` is
as it was (unset if it was and nothing set it). Then each marks its prompts and commands with OSC 133 for the panel's
blocks (WEB-48): before every prompt, OSC 7 with the directory, `file://` and the host (bash's `$HOSTNAME`, zsh's
`$HOST`) then `$PWD` percent-encoded byte by byte with `/` kept, for the panel's links (WEB-46), then `D;STATUS` with the last command's exit status and `A`, after the user's own
prompt hooks, which see the command's status unchanged; `B` where the command line starts: in bash at the prompt's
end, put back when a hook rebuilt the prompt without it, and in zsh when the line editor starts (its `line-init`
hook), so that a theme rebuilding the prompt at any time keeps it, or at the prompt's end in a zsh before 5.3; and `C` before the first command run from a prompt (bash 4.4 or later by `PS0`, earlier bash by a
`DEBUG` trap unless the user's files set one, when there is no `C`; zsh by `preexec`). `C` says the command line as
kitty sends it, `C;cmdline_url=` and the line percent-encoded byte by byte: always in zsh, and in bash only when
history has just taken the line (its last entry changed since the prompt), so that a line history leaves out by
`HISTCONTROL` or `HISTIGNORE`, or with history off, gets a `C` that says none rather than the line before it. zsh also
binds `ESC [ 9998 ~` in its `emacs`, `viins`, and `vicmd` keymaps to a widget that reads up to ten digits and, on a
closing `;`, puts the cursor at that character index, capped at the buffer's end (so a suggestion shown past it is
not taken), and says so on every `A` as `A;rotari_goto=1` (WEB-50); and before each redraw of the line it says where
its cursor is in it, as `133;rotari_cursor=N`, so that the panel finds the line's start after a redraw elsewhere. Any other shell,
and every shell with `--terminal-shell-integration=false` (or `terminal-shell-integration = false` in a config, or
`ROTARI_WEB_TERMINAL_SHELL_INTEGRATION=false`, as WEB-36 reads them), starts as `-l` with nothing added. The option
is refused without `--allow-terminal` and with `--static-dir`, and a detached server reports it as a difference
when asked for otherwise (WEB-40). Implemented in `internal/terminal/integration.go` and the scripts beside it;
covered by [`TestTerminalShellIntegration`](../conformance/05-web/terminal_integration_test.go) and the unit tests
`TestBashIntegrationReadsTheLoginFilesAndMarks`, `TestOldBashIntegrationMarksCommandsByTheDebugTrap`,
`TestZshIntegrationReadsTheUsersFilesAndMarks`, `TestIntegrationSaysTheDirectory`,
`TestShellCommandWithIntegration`, and `TestKeeperWritesAndRemovesTheIntegration`. With the integration, each bash
and zsh also has `ROTARI_TERMINAL_PLACE` naming a file of its own in a private directory the server makes and
removes when it stops (one inherited from a shell the server runs in is dropped), from which a move (WEB-57) is
taken: at each prompt, and before the first command after one (zsh's `preexec`; in bash a `DEBUG` trap, set also on
bash 4.4 and later in such a shell unless the user's files set one, when a move waits for the next prompt), the hook
reads the file, a line `rotari-place N` then `set ROTARI_NAME=VALUE` and `unset ROTARI_NAME` lines, and for an N above
`ROTARI_TERMINAL_PLACE_APPLIED`, which it then exports, sets or unsets those variables, only `ROTARI_` names, assigning
values without evaluating them; a value set by hand afterwards stays. Covered by `TestMovedShellTakesItsPlaceVariables`
and `TestShellsDoNotInheritAPlaceFile`.

**WEB-60** With `rotari web --allow-terminal`, **Open transcript** in a pane's right-click menu (WEB-51) and **Open
transcript from here** in a block's mark menu (WEB-48) open `/_terminal/transcript` in a new tab: a page served only
with the terminal, behind its checks (GET or HEAD, else 405), under the page's nonce, which asks the tab that opened
it for the transcript by `postMessage` (`rotari-transcript-ask`, same origin) and hears only that window, of this
origin. The opening tab answers only transcript pages it opened, with the pane's shell as it is then, or a reason when
the pane has closed or shows another shell; nothing of the transcript passes through the server. The transcript is the
shell's name and project, when it was taken, whether older output is no longer kept, and one card per command whose
output is all in the bytes the pane keeps (WEB-58), oldest first (from the block chosen, for the mark menu's item),
with any output before the first prompt as a card of its own: the command line, its state (ok, failed with its exit
code, running, no exit code), the directory its shell said by OSC 7, its time for a command seen running, and its
output as text with SGR colours (16, 256, true colour), bold, dim, italic, underline, and inverse kept and other escape
sequences left out, a line written over after a carriage return read as written last. The page shows a card per
command with its state's dot, a checkbox, Copy command and Copy output, and its output in the theme's terminal colours,
drawn as it comes into view and folded past 30 lines until **Show all**; a filter by command line and **Failed only**
narrow them; **Refresh** asks again; with no opener, or no answer within 4 seconds, it says why. A format, Markdown,
HTML, or Shell script, is chosen once and remembered by the browser; **Download** downloads, made in the page, the
cards shown and checked as `<shell name>-<UTC time>.md`, `.html`, or `.sh`, and **Save on the server…** offers that
name in the shell's directory now (from `GET /_terminal/shells/ID/preview`, or where it started, saying why), as an
editable absolute path, and writes it there with WEB-44's upload, asking with `confirm()` before replacing a file of
that name (`replace=1`) and keeping it when told not to; saved, it says where, with **Show in the Explorer**, which
asks the opening tab, by `postMessage`, to show the file's folder in its Explorer (the tab takes it only from a
transcript page it opened). The files are: Markdown with each command in a code span (and a `sh` fence for one of
several lines), its directory, state, and time, and its output in a `text` fence longer than any backquotes in it;
one HTML file with inline styles and colours, output escaped, and no script; a bash script of the commands alone, with
`cd` and the quoted directory where it changes and a comment above a failed or still running command. Output is put
into the page and the HTML file as text, never as markup. Implemented in `internal/webui/terminal_transcript.go`,
[web_transcript.js](../internal/webui/assets/web_transcript.js), and the panel in `web_shell.js`; covered by
`TestTerminalTranscriptPage`, `TestTerminalTranscript`, `TestTerminalPanel`, and
[`TestTerminalTranscriptInBrowser`](../conformance/05-web/terminal_transcript_browser_test.go).

**WEB-59** With `rotari web --allow-terminal`, while the top line in a pane's view is a command's output (WEB-48: at
or after the line where its `C` was, before the next prompt) and that command's prompt is above the view, a line over
the pane's first row, in the terminal's font, says the command: its mark's dot and colour, then `$ ` and the first line
of its command line, `…` after a command of several lines, cut at the pane's width; its title is the mark's, the whole
command and how it ended. It shows for a running command too and follows its end; it is not shown with the prompt in
view, at a prompt with no output, in the alternate screen, or for a shell that marks nothing. Clicking it goes to the
command's prompt as choosing it in **Commands** does, and passes nothing to the shell. **Keep the command at the top**,
the last item of the pane's right-click menu (WEB-51), turns it off and on for every pane, remembered by the browser.
Implemented in [web_shell.js](../internal/webui/assets/web_shell.js); covered by `TestTerminalPanel` and
[`TestTerminalStickyCommandInBrowser`](../conformance/05-web/terminal_sticky_browser_test.go).

**WEB-74** With `rotari web --allow-terminal`, a mouse wheel without Ctrl over a pane scrolls only its terminal,
never the page behind the panel: past either end of the pane's output it scrolls nothing, and over the pane's own
lines and buttons, the sticky line (WEB-59) and a command's buttons shown at the pane's top right (WEB-48), it
scrolls the terminal under them. The Explorer's tree (WEB-42), scrolled to an end, does not go on to scroll the page
either. Implemented in [web_shell.js](../internal/webui/assets/web_shell.js) and
[web_shell.css](../internal/webui/assets/web_shell.css); covered by
[`TestTerminalWheelStaysInThePanelInBrowser`](../conformance/05-web/terminal_wheel_browser_test.go).

**WEB-58** With `rotari web --allow-terminal`, a finished command's output (WEB-48: a block whose `D` has come) of
more than 10 lines, counted by line feeds, can be folded, unless the terminal is in the alternate screen or the output
is no longer all in the bytes the pane keeps: the raw bytes it has written since the connection's replay began (or a
group change), up to 8 MiB, the oldest going first, Clear keeping those from the last prompt on. Folding writes the
screen again from those bytes, the folded output's middle given way to one dim line, `⋯ N lines folded — click to
unfold` (N with thousands separators), after its first 3 lines and before its last 3; output arriving meanwhile is
written after, once; the blocks come back with their exit codes and times, and the view goes to the folded command's
prompt. **Fold output** on the block's mark menu, a **Fold** button with the prompt line's copy buttons, and a **Fold**
button on its **Commands** row fold it, offered only when it can fold; once folded they say **Unfold**, the row says
"folded", and clicking the folded line unfolds it too. Copying a folded output gives all of it as text, read from the
kept bytes with escape sequences left out; Select output unfolds first. A pane remembers, for the page's life, each
shell's folded blocks by their command line and output, and folds them again after a replay (a reconnect, a tab
switch, a link followed); other pages, tabs, and the server keep nothing of it. Implemented in
[web_shell.js](../internal/webui/assets/web_shell.js); covered by `TestTerminalPanel` and
[`TestTerminalFoldInBrowser`](../conformance/05-web/terminal_fold_browser_test.go).

**WEB-48** With `rotari web --allow-terminal`, the panel reads the OSC 133 marks a shell or its prompt prints (bash
and zsh print them by default, WEB-49):
`A` (a prompt starts), `B` (its command line starts), `C` (the command's output starts), and `D` with an optional
exit code (the command ended). Each `A` starts a block; its command line is what `C` says after `cmdline_url=`, percent-decoded as
UTF-8 (as kitty sends it), or, without one or with one that does not decode, the screen's text from `B` to `C`,
wrapped lines joined, and its output the text from `C` to `D`, or to the next prompt, or to the cursor while it runs. A
prompt before `D` ends the last block without an exit code, as does `D` with none or with one that is not an
integer. Marks while the alternate screen is shown, and marks with no block to belong to, are ignored. A block is
dropped with its prompt's line, when it leaves the scrollback or **Clear** empties it, and every block when the pane
shows its shell again. Only the page keeps blocks: the server parses nothing, and the replay (WEB-33), keeping the raw
bytes, brings back the blocks in it, which have no times. A shell that has printed any `A` gets a gutter left of the
text, kept across its own replay and removed after a replay with none; there, each prompt whose command has started
(`C`) has a mark: green for exit 0, red for any other code, grey while it runs, and a ring without a code. Pointing at
a mark shows the command line, `Running`, `Exit N`, or why there is no code, and for a command whose `C` and `D` came
after the replay, how long it took. A separator is drawn above a prompt that follows a command's output, and a failed
command is marked on the scroll bar in the theme's red. The bar's **Commands** button, off with no shell in the
focused pane, lists that pane's blocks whose command has started, newest first, each with its state, command line,
and how it ended, narrowed by a filter on the command line, or says where commands come from when there are none;
choosing one by click or by the arrow keys and Enter scrolls the pane to its prompt and lights the prompt up for 1.5
seconds, and a row's **Copy command** and **Copy output**, in that order as on the prompt's line, copy those without scrolling (output read when asked, so
far for one running; none printed says so). While the pointer is over a command's prompt or output, outside the
alternate screen, **Copy command** (when the block has a command line) and **Copy output** buttons show at the right
end of its prompt's line, Copy output last, when that line is in view, and copy the same way; a press on either starts
no selection. When the prompt's line is above the view, the same buttons, with WEB-58's **Fold** first, show at the
pane's top right instead, over the sticky line (WEB-59) when it shows. The panel takes no key from the shell for blocks. Clicking a mark focuses its pane and offers **Copy command**, **Copy output**, **Select
output** (the terminal's selection), and **Type command again**, which types a one-line command line without Enter
under WEB-45's rule (only after the shell's preview shows nothing running at its prompt, saying why otherwise) and is
off for a command of more than one line. Implemented in the panel in `web_shell.js`; covered by `TestTerminalPanel`
and a step of [`TestTerminalPanelInBrowser`](../conformance/05-web/terminal_panel_browser_test.go).

**WEB-47** `rotari web` run at a terminal, or with `--disconnect-action detach`, unless a server with its options is
already detached on the host, which it attaches to (WEB-61), starts its server as `--detach` does (WEB-40), in a session of its own, and stays attached as its client: it shows the server's output, including
`rotari web listening at URL`, and then says on stderr `Press Ctrl-D to detach and keep the server running; Ctrl-C to
stop it.` (only when stdin is a terminal) and, with the terminal on, `Shells end D after the last page closes
(--terminal-idle-timeout), and when the server stops.` with the limit in effect written without zero units (`3h`,
`1h30m`), or, with no limit, `Shells end when the server stops or you sign out.` `rotari web --detach` prints the same idle-limit line, for a new server and for one it reports. Ctrl-C stops
the server and the client exits with its status. Ctrl-D detaches it: the server takes the host's lease, records
itself, and moves its output to the host's log, and the client prints `rotari web keeps running in the background at
URL (PID N)`, the log, and `rotari web --shutdown`, and exits 0. While another server is detached on the host, Ctrl-D
is refused, naming that server, and the client stays attached. SIGHUP or SIGTERM to the client, a terminal that went
away, or a client gone without a word (even by SIGKILL, which the server sees as the end of a pipe) follow
`--disconnect-action`: `stop` (the default) stops the server, and `detach` detaches it as Ctrl-D does, or, when it
cannot, stops it and says why in the log. `--disconnect-action detach` fails at start while a server with other
options is already detached, naming them. The action comes from the flag, then `disconnect-action` under `[web]` in a config, then
`ROTARI_WEB_DISCONNECT_ACTION`. A top-level `disconnect-action` and `ROTARI_DISCONNECT_ACTION`, which are a run's, do
not apply. A bad value is an error naming its source. `--disconnect-action` with `--detach` or `--static-dir` is an
error. Started without a terminal and with `stop`, `rotari web` serves in its own process and starts none. Implemented
in `cmd/rotari/web_client.go` and the attached mode of `cmd/rotari/web_detach.go`; covered by the tests in
[conformance/05-web/web_client_test.go](../conformance/05-web/web_client_test.go) and the unit tests
`TestShortDuration` and `TestWatchWebClientInput`.

**WEB-61** While a detached server (WEB-40) runs on the host with the options a `rotari web` run at a terminal, or with
`--disconnect-action detach`, is given, as `--detach` compares them, that command attaches to it and starts none. It
prints `rotari web listening at URL in the background (PID N, running since T); showing its log`, the note on another
binary (CLI-31), and, when the server needs a token the command was not given, how to sign in, and then the lines of
WEB-47: how to detach (only at a terminal) and how long shells last. It then shows what the server writes to its log
from then on, starting again when the log is rotated, but not what it wrote before. Ctrl-D, SIGHUP, SIGTERM, or a
terminal that went away leave the server running; but for the last, the client prints `rotari web keeps running in the
background at URL (PID N)`, the log, and `rotari web --shutdown`, and exits 0. Ctrl-C sends the server SIGTERM, once its
record shows it is still the server attached to. Once the server stops, however it was stopped, Ctrl-C, `rotari web
--shutdown`, or the Web UI's Stop, the client prints `Stopped rotari web at URL (PID N).` and exits 0; when the server
went without removing its record, as when killed, the client says so, naming the log, and exits 1, and it fails too when
the server does not stop within 30 seconds of Ctrl-C. With other options, at a terminal, it starts a server of its own
as WEB-47 says; with `--disconnect-action detach`, it fails, naming them and the server's PID. A detached server that is
starting, or a lease that cannot be probed, makes it fail rather than start another. Implemented in
`cmd/rotari/web_reattach.go`, with `TailLog` and `Ended` in `internal/webdetach`; covered by
[conformance/05-web/web_reattach_test.go](../conformance/05-web/web_reattach_test.go) and the unit tests
`TestLogTailFollowsTruncationAndReplacement` and `TestEnded`.

**WEB-62** A sticky note is `{id, text, color, x, y, width, height, created_at, updated_at}` on a page, kept in `<basedir>/stickies.json` as a map from the page
key to its notes, apart from notes (`rotari notes`, WEB-114) and with no effect on a job, run, status, or selection. The page
key is the Web UI route without the `/_basedir/ID` prefix, `/` for the basedir's All projects page (served at `/projects/`,
WEB-89), and `home` for Home, kept in the startup basedir; it is an arbitrary string and never a
path. `GET /api/stickies?page=KEY` returns `{"page", "notes"}`, with no notes for a page that has none. `POST
/api/stickies` with `{"page", "notes"}` replaces that page's notes, and none removes the page; the last save of a page
wins (a save with `seen` merges instead, WEB-68, WEB-71, and WEB-72), and it answers with `{"page", "notes"}` as saved. `created_at` is RFC 3339, set by the browser that made the note; when omitted, the server keeps the stored value for an existing note and fills it in for a new one, and a
value that is not RFC 3339 is refused. `updated_at` is RFC 3339 and the server's, whatever a save sends: a save that
changes a note's text or colour sets it to the time of that save, with milliseconds and never the same as the time it
replaces, moving or resizing a note keeps it, a note new to the page gets its `created_at`, and a note stored without one reads as its `created_at`. `GET /api/stickies` without `page` returns `{"pages": [{"page", "notes"}]}` for
every page that has notes. Either form takes `q=TEXT`, which keeps the notes whose text holds every whitespace-separated
word of `TEXT`, ignoring case, and drops the pages left with none (a single page then answers with its matching notes,
possibly none); a `q` without words is refused with 400. A page holds at most 100 notes of at most 4000 characters, each with a unique ID of at most 64 bytes, a color
among `yellow`, `pink`, `green`, `blue`, and `orange`, a position of 0 to 1000000, and a size of 0 (the default, 220 by 160) or 120 to 2000 pixels wide and 80 to 2000 high; at most 1000 pages hold notes. A
request that breaks a limit is refused with 400, and so is one without a page. Without `--allow-control`, the server
serves notes but refuses `POST` with 403. The file is written atomically under `stickies.lock`. The Web UI shows a
page's notes in draggable cards, each with its `updated_at` as the server last answered it, saved shortly after an edit. Its top bar has one **Stickies** menu: **+ New sticky**,
**Hide on this page** / **Show on this page** (which hides the notes in this browser and deletes none), and the list of
every note of every basedir (WEB-70), the most recently updated first, as its `updated_at`, its first 24 characters, and its page, which choosing one opens, with an `×` that
deletes it, above a search box that narrows that list to the notes matching what is typed (a search leaves the
sidebar's marks as they are); a static export has none. The live Recent jobs page, which has no application script, has the same menu (its page
key is `jobs`), the top bar's **Sign out** when a sign-in is required, and **Launches** when launching is available;
that button opens the application page with `?launches=1`, which shows the Launches view and drops the parameter. Its
static export has none of them. In the sidebar of both pages, the link of a page that has notes carries a dot in the colour
of its first note, with that note's first characters (and how many more there are) as its title, and the link of each
parent page of such a page, as a project of a run, carries a faint dot; the marks follow every drawing of the sidebar,
and a link into a basedir gets the marks of that basedir's notes (WEB-70).
`rotari stickies list` prints each page with its notes, each with its `updated_at` time and its ID, the page with the most recently updated note first and each page's notes the most recently updated first (or `No sticky notes found.`), `--page` limits it to one page, `--search TEXT` keeps only the notes matching `TEXT` as the API's `q` does (combined with
`--page` it searches that page; an empty `TEXT` is an error), and `--json` prints `{"basedir", "pages": [{"page", "notes"}]}` in the same order; it only reads; `rotari stickies add` (WEB-68) puts a note, and `rotari stickies append` (WEB-71) adds a line to one. `rotari stickies` without `list`, `add`, or `append` prints its usage and exits 1. Implemented in `internal/stickies`, the
handler in `internal/webui/webui.go`, `web_app_stickies.js`, and `cmd/rotari/stickies.go`; covered by
[conformance/05-web/stickies_test.go](../conformance/05-web/stickies_test.go) (`TestWebStickiesAreSearchable` for search, `TestStickyNotesKeepTheirLastUpdateTime` for `updated_at` and the order) and the unit tests in
[internal/stickies/stickies_test.go](../internal/stickies/stickies_test.go) and
[internal/webui/stickies_test.go](../internal/webui/stickies_test.go).

**WEB-68** `rotari stickies add [-p NAME] [--page PAGE] TEXT` puts a note on a Web UI page from the command line, so an agent or a
script can leave a word for whoever opens that page next; `rotari stickies list` (WEB-62) reads them. `PAGE` is a page key as
in WEB-62. Without `--page` it is `project/NAME` when a project name is given by `-p`, `ROTARI_PROJECT_NAME`, or a
config (an invalid name is an error; the basedir's only project is not guessed), and `/` otherwise; for example `project/NAME` or `project/NAME/run/RUN_ID`. More than one word after the options
are joined with spaces. The note goes after the page's notes under `stickies.lock`, so no note on the page is lost, with
an ID of its own, the colour after the previous note's, a position offset from the previous note, and the current time
as `created_at` and `updated_at`; it prints `Put sticky note ID on page PAGE.`, or with `--json`
`{"basedir", "page", "note", "notified"}`: the note as saved, with its `id`, and whether `--notify` added the inbox
entry (WEB-69; when that fails after the note is saved, the error is reported and nothing is printed on stdout). An empty or blank `TEXT`, a missing `TEXT`, an empty
`PAGE`, a `list`-only option (`--search`), `-p` with `list`, and a page already holding 100 notes are errors (exit 1), and nothing is saved. Because a note can be put on a
page a browser already shows, `POST /api/stickies` takes `seen`, the IDs of the notes the browser has seen on the page:
it saves `notes`, then keeps after them every stored note whose ID is neither in `seen` nor in `notes`, and answers with
`{"page", "notes"}` as saved, so a note left out but seen is removed and a note not yet seen is kept. A save without
`seen` replaces the page's notes as before. The Web UI sends `seen` with every save (the notes it loaded, made, or was
answered with), and shows the notes it is answered with that it had not seen. A note put while the page is open appears
there at the next save, at the next reload of every basedir's notes (WEB-70) when the browser has nothing of its own to
save (WEB-71), or when the page is opened again. Implemented in `stickies.Add` and `stickies.SaveSeen`
(`internal/stickies`), the handler in `internal/webui/webui.go`, `web_app_stickies.js`, and `cmdSticky` in
`cmd/rotari/stickies.go`; covered by [conformance/05-web/stickies_test.go](../conformance/05-web/stickies_test.go)
(`TestCLIStickyIsKeptByWebSaves`) and the unit tests in [internal/stickies/stickies_test.go](../internal/stickies/stickies_test.go)
and [internal/webui/stickies_test.go](../internal/webui/stickies_test.go).

**WEB-69** `rotari stickies add --notify` adds the sticky note first, then records a separate inbox message with its page and text, rendered to at most 1000 characters. It appears in the live Web inbox and `rotari notifications`, unread according to the same per-basedir cursor and retained for 10 days; the Web inbox still shows at most its latest 50 entries. The entry is not a run, does not invent a run ID, and is never sent to the Webhook; desktop display follows the browser's existing notification toggle and permission. `-p NAME` associates it with that project for CLI filtering; without a project name it is basedir-level. If recording the message fails after the sticky was saved, the command exits 1 and says the note remains saved. Implemented in `notificationlog.Log.AppendStickyMessage`, `notificationlog.Entries`, and `cmdStickiesAdd`; covered by `TestCLIStickyNotifyAddsUnreadInboxEntry` and `TestCLIStickyNotifyReportsPartialSuccess` in [conformance/05-web/stickies_test.go](../conformance/05-web/stickies_test.go).

**WEB-70** Sticky notes are counted, listed, and marked across basedirs, whichever basedir a page belongs to. `GET
/api/stickies?all_basedirs=1` answers `{"basedirs": [...]}` with every basedir the sidebar lists (the server's own and
WEB-34's registered ones, a missing one included with `missing` and no pages), the same from any `/_basedir/ID` mount:
each has the sidebar's `id`, `path`, `current`, `parent`, and `name`, and `pages` as `GET /api/stickies` gives them, or
`error` and no pages when its notes cannot be read, which leaves the answer 200. `all_basedirs` takes the values Go's
`strconv.ParseBool` accepts; a false one is the single-basedir form of WEB-62, and any other value is refused with 400.
`q` narrows every basedir's notes as in WEB-62 (a `q` without words is 400), and `page` with `all_basedirs` is 400. The
top bar's **Stickies** button shows the number of notes in all of them, as `Stickies (N)`, `Stickies (N+?)` when some
basedir's notes could not be read, or `Stickies (?)` when the list could not be loaded; the page reloads the list when
the window gets focus and every 10 seconds. The menu's list holds every basedir's notes, with the basedir's label (its
parent directory and name) before the page when more than one basedir is listed, and a row naming each basedir whose
notes could not be read; choosing a note opens that basedir's page, and its `×` deletes it from that basedir. In the
sidebar, a link into a basedir, with or without the `/_basedir/ID` prefix, gets the marks (WEB-62) of that basedir's
notes. A basedir's own row links to its All projects page, page key `/`, so it carries the dot of the notes on that page; `/` is no
page's parent, so a collapsed basedir's row has no mark for the notes on its projects and runs. **Hide on this page**
hides that page's notes of the page's own basedir only; the browser keeps hidden pages by basedir and page, and forgets
those it kept by page alone. `rotari stickies list --all-basedirs` lists the notes of the registered basedirs and the
cwd-local/XDG/home default basedir, as `rotari jobs` reads them (`ROTARI_BASEDIR` and a config's `basedir`, RES-1 steps 2
and 3, are not consulted), under a
`### PATH` header for each basedir with notes, narrowed by `--page` and `--search` as for one basedir, or prints `No
sticky notes found.`; with `--json` it prints `{"basedirs": [{"basedir", "pages", "error"}]}` for every basedir read,
`error` only for a basedir whose notes cannot be read. A registered basedir that is gone is warned about and left out; a
basedir whose notes cannot be read is reported on stderr with its path, the others are still listed, and the command
exits 1. `--all-basedirs` with `--basedir` on the command line is an error (exit 1). Implemented in
`serveAllBasedirStickies` (`internal/webui/stickies.go`), the handler in `internal/webui/webui.go`,
`web_app_stickies.js`, and `listStickiesOfAllBaseDirs` in `cmd/rotari/stickies.go`; covered by
`TestStickiesOfEveryBasedirAreListedTogether` in [conformance/05-web/stickies_test.go](../conformance/05-web/stickies_test.go)
and the unit tests `TestStickiesAPIListsEveryBasedir` and `TestStickiesBrowserCoversEveryBasedir` in
[internal/webui/stickies_test.go](../internal/webui/stickies_test.go).

**WEB-71** `rotari stickies append [--page PAGE] ID TEXT` adds `TEXT` on a new line at the end of the note with `ID`, so
an agent or a script can add to a note rather than put another beside it. More than one word after `ID` are joined with
spaces. `ID` is a note's `id`, which `rotari stickies list` prints after its time and `--json` gives; it is unique on a
page, not across pages. Without `--page` the note is looked for on every page of the basedir: an ID on none is an error
that points at `rotari stickies list`, and one on more than one page is an error that names those pages and asks for
`--page`; with `--page` it is looked for on that page only. The note's text becomes `TEXT` when it is empty, itself and
`TEXT` when it ends with a newline, and itself, a newline, and `TEXT` otherwise. The change is made under
`stickies.lock`, keeps the note's colour, position, size, and place among the page's notes, and sets its `updated_at`
(WEB-62); the command prints `Appended to sticky note ID on page PAGE.`, or with `--json` `{"basedir", "page",
"note"}` with the note as saved. A missing `ID` or `TEXT`, an empty or blank
`TEXT`, an empty `PAGE`, text that would be longer than 4000 characters, and the options `append` does not take (`-p`,
`--notify`, and the `list`-only `--search` and `--all-basedirs`) are errors (exit 1), and nothing is saved.

`rotari stickies show`, `update`, and `remove` find a note the same way. `update` replaces its text and keeps its colour,
position, and size; `remove` records the ID as deleted, as a deletion in the browser does, so a page still showing the
note does not save it again. Each prints the note, with `--json` as `append` does.

**WEB-114** Notes are Markdown on any page of the Web UI, where a sticky (WEB-62) is a word at a glance. Both take the
same page keys and the same CLI subcommands: `rotari notes list`, `show`, `add`, `update`, `append`, and `remove`.
`--page` takes a page key, a run ID, or an attempt ID, whose note is on its run's page and names the job and attempt; the
last two find the run in any registered basedir. Without `--page`, `add` uses the page of the project given with `-p`, or
`/`; the others look for the ID on every page of the basedir, and refuse one that is on none or on several. A note has an
`id`, an optional one-line `title` of at most 200 characters, `text` of 1 to 4000, `created_at`, `updated_at`, and a
`revision` from 1. A run's notes are in its directory (RUN-16) and go with it; every other page's are in
`<basedir>/notes.jsonl`, written the same way: only by appending, with changes made one at a time under
`<basedir>/notes.lock`. Changing a note to what it already says adds no revision. A run that is not there has no page to
put a note on. No job, run, status, or selection depends on notes.

`GET /api/notes?page=KEY` answers `{"page", "notes"}`; with `id` too, `{"page", "note", "revisions"}`, every content the
note has had, oldest first; and without `page`, `{"pages": [...]}`, every page with notes, the last updated first. `q`
keeps the notes whose title and text contain every word. `POST` adds a note, `PUT` replaces the title or text it gives of
the note with `id`, and `DELETE` removes it; each needs `page` and answers `{"page", "note"}`. A read-only server answers
them 403. The **Notes** button of every live page counts that page's notes and opens them, rendered as WEB-28 says, with
forms to add, edit, and remove them, their earlier revisions, and the notes on other pages. Those are read only when the
user opens that list, since reading them opens a file of each run. A form being filled in is not redrawn by a refresh. A
static export has no Notes button; its run pages show their run's notes. Implemented in
[internal/notes](../internal/notes/notes.go), [cmd/rotari/notes.go](../cmd/rotari/notes.go),
[internal/webui/notes.go](../internal/webui/notes.go), and
[web_app_notes.js](../internal/webui/assets/web_app_notes.js); covered by
[conformance/05-web/notes_test.go](../conformance/05-web/notes_test.go) and the tests of those packages.

**WEB-115** A note (WEB-114) may hold a document or a link instead of text, or beside it. `rotari notes add` and `update`
take `--from PATH` or `--url URL`, not both, and each takes the place of the other; `TEXT` may then be left out. A link is
an absolute `http` or `https` address without a user name or password.

`--from` copies a regular file, or a directory entered at `index.html`, `index.htm`, or `index.md`, the first it has. Files
and directories whose names start with `.` are left out. A symbolic link or special file in the directory, a directory
without an entry, more than 2000 files, and more than 50 MiB are errors, and no note is saved. The copy is in
`note-documents/DIGEST/` beside the notes file that records it, where the digest comes from the paths and bytes of its
files, so it never changes: each revision keeps its own document, the same document is kept once, and updating a note to
the document it has adds no revision. Nothing removes a copy but deleting its run or basedir. The note's `document` has
`digest`, `entry`, `files`, and `bytes`. `notes show` prints the copy's directory (`directory` in JSON). `add` and `update`
warn, on stderr and as `warnings` in JSON, of files that a page names and the document lacks, of addresses from the top of
the site, of what a page loads from the network, and of hidden files left out; the search is textual and may miss some.
A run's recovery evidence (SAFE-16) does not count documents.

`GET /api/note-document?page=KEY&id=ID`, with `revision` for an earlier one, answers `{"entry", "bytes", "files", "base"}`.
`base` is `/_note_files/TICKET/`, under which each file has the address of its path. The ticket opens that document only,
for `GET` and `HEAD`, without a sign-in, for at most 12 hours, until the server stops or a user signs out; it is needed
because a browser sends the sign-in cookie with none of the requests of a sandboxed page. Every file is answered with
`Referrer-Policy: no-referrer`, `nosniff`, and a policy that runs its scripts in a sandbox with an origin of their own, so
they reach neither rotari's pages nor its API, and that loads nothing from another origin. A PDF has a policy without the
sandbox, in which browsers show none, that allows no script. A path that leaves the document, also through a symbolic link
put in place of its directory, is not served.

`/note/?page=KEY&id=ID` shows a note with its document: HTML in the sandboxed frame, Markdown rendered as WEB-28 says with
its relative links and images, and PDF, images, audio, video, tables, and text. The file on screen is in the address after
`#`. A link in the frame that leaves the document's pages is opened by the page around it, in a new tab and only on a
user's click. Every HTML page gets `note_frame.js` before its own scripts, which does that and gives pages a
`localStorage` and `sessionStorage` that last as long as the page, since a sandboxed page has none. The Notes dialog, its
revisions, and a run page link a document to that page, which opens as a tab (WEB-98) named after the note's title and
the page it is on (`TITLE · PROJECT / RUN_ID`, as the page's own title); there its
link back to the note's page shows that page in the first tab, and loads it only when that tab is elsewhere. When a page that
shows the present revision gets the focus, it asks for the note again and says when it has changed, with a button that
shows it; it does not reload by itself. A static export names a document and says that it is not there. The Web UI adds no
document. Implemented in [internal/notes/document.go](../internal/notes/document.go),
[internal/notes/references.go](../internal/notes/references.go),
[internal/webui/note_documents.go](../internal/webui/note_documents.go),
[note_page.js](../internal/webui/assets/note_page.js), and [note_frame.js](../internal/webui/assets/note_frame.js); covered
by [conformance/05-web/note_documents_test.go](../conformance/05-web/note_documents_test.go) and the tests of those
packages.

**WEB-116** A note (WEB-114) may hold an app: a command that serves pages over HTTP, and the directory it runs in.
`rotari notes add` and `update` take `--app DIR [TEXT] -- COMMAND [ARG...]`, not with `--from` or `--url`, and each of the
three takes the place of the others. With `--app`, what follows the first `--` is the command and is not read for options;
without a command it is an error. The note's `app` has `directory`, made absolute, and `command`, a list. `DIR` must be a
directory; the two together have at most 4000 bytes, and control characters other than newline and tab, and format
characters such as those that reorder text, are refused, so that what a person reads is what runs. Nothing is copied:
revisions record the directory and the command only. `add` and `update` warn when the Web UI would not start the app, and
of a `$` in a word that no shell expands.

`/api/notes` refuses `app`, `document`, `url`, and any other field it does not know with 400, so the Web API neither makes
nor changes an app; an edit of the title or text there keeps it. `GET /api/note-app?page=KEY&id=ID` answers the note's
`revision`, the `command` as the line that `shell` runs, `directory`, `user`, and `host`, with `launch` while it is starting
or running, or `reason` and `hint` when it cannot start. `POST /api/note-app` takes `page`, `id`, and `revision` and no other
field. It starts the app only when launching is on (WEB-13; otherwise 403), the revision is the note's present one (409),
and no other OS user can write the notes file, the app's directory, any directory above those, or a file of the app's
directory that a word of the command names (`internal/trustedfile`; 422). Other files the app reads, and programs elsewhere,
are not checked.

The app is a service launch (WEB-16, WEB-17) with the note's title as its name, listed among the launches and ended with
the server. It serves at `/` on `127.0.0.1` at `ROTARI_LAUNCHER_PORT`; the proxy removes `/_launch/ID` from requests, so its
pages must link by relative addresses or by `ROTARI_LAUNCHER_BASE_PATH`, and adds `X-Rotari-Launcher-Token` with the value
of `ROTARI_LAUNCHER_TOKEN`. A launch is reused only for the same command text, for apps and registered commands alike. An app
runs with the Web UI's origin, unlike a document.

`/note/` shows the whole command, the directory, the user, and the host, and starts nothing until **Start app** is pressed;
it then shows the app in the page, with **Stop app**, and after a failure what it printed. An earlier revision's app is
shown and cannot be started. The Notes dialog and a run page link to that page, in a tab as for a document (WEB-115); a
static export names the command.
The `agent` MCP profile, which takes no path of the host, registers no app. Implemented in
[internal/notes/app.go](../internal/notes/app.go), [internal/webui/note_apps.go](../internal/webui/note_apps.go), and
[note_page.js](../internal/webui/assets/note_page.js); covered by
[conformance/05-web/note_apps_test.go](../conformance/05-web/note_apps_test.go) and the tests of those packages.

**WEB-72** A save with `seen` marks every stored ID in `seen` omitted from `notes` as deleted on that page. A later save with
`seen` cannot restore a deleted ID, even if an older browser still sends the note; the server's answer omits it, and
the open page removes it after that successful answer. A save without `seen` still replaces the page, and records
omitted stored IDs as deleted so an older browser cannot restore them; a later full replacement that includes an ID
can explicitly restore it. The deletion records are kept in `<basedir>/stickies.json` alongside the page notes.
Implemented in `stickies.Save` and `stickies.SaveSeen`; covered by
[conformance/05-web/stickies_test.go](../conformance/05-web/stickies_test.go) and
[internal/webui/stickies_test.go](../internal/webui/stickies_test.go).

**WEB-73** While the **Stickies** menu is open, its top bar is drawn above floating sticky notes so notes cannot cover
the menu's rows; closing the menu restores the usual stacking order. Implemented in
`web_app_stickies.js` and `web_shell.css`; covered by
[conformance/05-web/stickies_test.go](../conformance/05-web/stickies_test.go) and
[internal/webui/stickies_test.go](../internal/webui/stickies_test.go).

Because a browser may show a note while it changes, a `POST /api/stickies` with `seen` (WEB-68) reads the `updated_at`
sent with each note as when the client read it: a note sent with an `updated_at` other than the stored note's keeps its
stored text and colour and takes the rest of what was sent, such as its position and size, while a note sent with the
stored `updated_at`, or with none, is saved as sent. The answer has the notes as saved. A save without `seen` replaces
the page's notes as WEB-62 says. The Web UI sends its saves one at a time, each after the one before it has been
answered and with the `updated_at` times that answer gave. Where an answer kept a note's stored text or colour, the
note on screen and the saves still waiting take them, so the stored text replaces an edit made in a browser that read
the note before it changed, and the browser shows it. When the page is left while a save is on its way, the saves
waiting are sent at once, each note changed since the save on its way without `updated_at`, so the last edit is kept.
When a save confirms that a note this page had seen is deleted, it removes that note from the page.
When every basedir's notes are reloaded (WEB-70) while the
browser has no change waiting to be saved and no note being dragged or resized, the page's notes whose `updated_at`
differs from the one shown take the stored text, colour, and `updated_at`, unless the note's last save failed, and the
notes on the page that the browser had not seen are shown. Implemented in `stickies.Append`, `stickies.PagesWith`, and
`stickies.SaveSeen` (`internal/stickies`), `cmdStickiesAppend` in `cmd/rotari/stickies.go`, and
`web_app_stickies.js`; covered by `TestCLIStickyAppendIsKeptByWebSaves` in
[conformance/05-web/stickies_test.go](../conformance/05-web/stickies_test.go), the unit tests
`TestSaveSeenKeepsTextChangedSinceTheClientReadIt` and `TestAppendAddsALineToTheNote` in
[internal/stickies/stickies_test.go](../internal/stickies/stickies_test.go), and
`TestStickiesBrowserTakesChangesMadeElsewhere` in [internal/webui/stickies_test.go](../internal/webui/stickies_test.go).

**WEB-75** `POST /api/create-basedir` with `{"path": PATH}` creates an empty basedir on the server and registers it, by
RES-34's rule, from any mount. PATH is absolute, or `~` or `~/...` for the home of the user running the server; a
relative path, `~user`, an empty path, a body that is not JSON, and every path RES-34 refuses answer 400 with the reason
and change nothing. It answers `{"basedir", "made", "registered", "message", "warnings"}`: `basedir` is the sidebar's
entry (`id`, `path`, `current`, `parent`, `name`), `made` and `registered` say what was done, `message` is RES-34's line,
and `warnings` says when the basedir was created but the registry could not be reread. The new basedir is listed by
`/api/basedirs` and its `/_basedir/ID/` mount is served at once (WEB-12). Without job control the request answers 403
and the main page has no **+**; with it, the main page's sidebar has a **+** by the **Registered basedirs** heading that
opens a dialog for the path, posts it trimmed, shows a refusal in the open dialog, and otherwise opens the new
basedir's page. A static export offers none. An empty basedir's All projects page says that the first `rotari add -b
BASEDIR -p NAME -- COMMAND` creates a project. Implemented in `handleCreateBaseDir` and `webBaseDirPath`
([internal/webui/create_basedir.go](../internal/webui/create_basedir.go)) and `openCreateBasedirDialog` in
`web_app_actions.js`; covered by `TestWebCreatesABasedir` in
[conformance/05-web/create_basedir_test.go](../conformance/05-web/create_basedir_test.go) and the unit tests
`TestWebCreateBaseDirEndpoint`, `TestWebBaseDirPath`, and `TestWebSidebarCreatesABasedir` in
[internal/webui/create_basedir_test.go](../internal/webui/create_basedir_test.go).

**WEB-63** With `rotari web --allow-terminal`, the **Recent directories** and **Commands** dropdowns of a project's
or a basedir's own shell have two pulldowns under the filter: one of the state directories (basedirs) the server knows
(WEB-34's registered ones, shown when there is more than one), and one of the projects of the chosen basedir, with
`(this basedir)`, its own shells, first. The dropdown opens at the shell's own basedir and project each time; a choice
is not kept, and choosing a basedir other than the shell's own starts at its own shells. `GET
/_terminal/shells/ID/dirs` and `GET /_terminal/shells/ID/commands` answer `basedir` (its ID), `basedirs` (the known
ones, as the sidebar lists them), `project` (empty for a basedir's own shells), and `projects` (the basedir's, sorted);
all are empty for a shell of no project. With `?basedir=ID` they answer for that basedir (an unknown ID is 404), and
with `?project=NAME` for that project of it, empty for the basedir's own shells; a project that the chosen basedir does
not have, or whose name is not a valid path element (one with `/` or `\`, `.` or `..`), is 404, and either parameter on
a shell of no project is 400, never an empty answer. For another group, `dirs` gives its `history` and `runs` (or
`workspace`) as for its own shells (WEB-45). `commands` is the commands that the group's shells ran and that ended, as
the server read their OSC 133 marks (WEB-55), newest first, at most 200 (`command`, `exit` when the shell gave one,
`started_at`, `ended_at`); a command the shell did not say is not listed, and a shell with no marks adds none. They are
kept only in memory and forgotten whenever every shell ends, as WEB-45's directories are. For the shell's own group the
dropdown lists the focused pane's own blocks, as before, and for any other the server's commands: a row types the
command at the prompt without Enter, through the same preview check as a directory, or copies it, and a command with a
control character can only be copied. A refused request is shown in the list. Implemented in `Keeper.Commands` in
`internal/terminal`, `internal/webui/terminal_dirs.go` and `terminal_commands.go`, and the panel in `web_shell.js`;
covered by `TestTerminalReadsAnotherProjectsHistory` (projects) and `TestTerminalDirsAndCommandsOfAnotherProject`
(projects and basedirs).

**WEB-64** The live application page, Recent jobs page, and terminal window offer **Open in EDITOR**, with job control or
without it, and a static export does not. EDITOR is VS Code until the browser chooses another, in Settings or the dialog
below: VSCodium, Cursor, or Zed, and no other; the browser keeps it, its other tabs follow, and what is
drawn already is named again. A kept editor that is none of these opens nothing: the dialog asks, with the reason. The
action opens an absolute path of the server by following a URL of the editor's scheme in the browser; the server runs
nothing. Where it is: on each file or directory of Artifacts and **Files** and in the title of their previews, and, with
the terminal on, on the Explorer's rows and in the menu of a row or a printed path (WEB-42, WEB-46), whose clicks do not
change, and in the terminal's bar, on All shells cards, and in a pane's right-click menu (WEB-51) for the directory the
shell is in now, or a note saying why that is not known. `GET /api/editor-target` takes a content request's fields (WEB-6)
and answers the artifact's `path` and `kind` (`file` or `directory`), refusing what the content request refuses. The page
asks once where the editor runs, starting from what the server suggests: over SSH when it was started with
`SSH_CONNECTION` set, with its host name up to the first dot, and the same machine otherwise. The browser keeps the
answer under the server's host name, so one server's is not used for another at the same address; without storage or
a known host name, or with a kept answer that cannot be read or used, it asks again and says why. Settings and the note
shown after opening change it. **None** for the editor, in Settings only, hides the action in that browser, its
other tabs and the terminal's window included, for every server at that address, until an editor is chosen again: its
buttons, menu items, and the links of logs. The URL is `SCHEME://file/PATH` for the same machine and `SCHEME://vscode-remote/ssh-remote+NAME/PATH` over SSH, with
SCHEME `vscode`, `vscodium`, or `cursor`, and for Zed `zed://file/PATH` and `zed://ssh/NAME/PATH`; each
path segment is percent-encoded, with `:LINE` or `:LINE:COL` for a file that was printed with one. But for Zed, a file
over SSH without one has `:1`, which VS Code would otherwise open in place of a window's folder, and a directory has
`?windowId=_blank`. NAME is checked at every use: letters, digits, `.`, `_`, and `-`, with an optional `USER@`, neither part
starting with `-`. A path that is not absolute, holds NUL, or has a number or nothing after a colon is refused with
the reason. The note says what was asked and never that it opened, which a page cannot know. Implemented in
`internal/webui/editor.go` and `web_editor.js`; covered by
[`TestWebOpensArtifactsInEditor`](../conformance/05-web/editor_test.go) (what is offered, and the targets) and the unit
tests in [internal/webui/editor_test.go](../internal/webui/editor_test.go) (the dialog, what is kept, and the URLs).

**WEB-65** On live pages, read-only or not, paths in a job's log dialog that name a regular file on the server's host open
it in the editor (WEB-64), at the line and column printed with them, on a click that ends no selection or on Enter.
Candidates are found as WEB-46 finds paths, with their lines and Python tracebacks, and no runs or jobs, on lines of at
most 4096 characters. `POST /api/log-links` takes a JSON body of `project_name`, `run_id`, `job_id`, `attempt_id` (empty
for the latest, or a carried job's, as `/api/log`), and `candidates`, limited as WEB-46's, and answers `links`, one for
each distinct candidate that is a file: its `text`, absolute `path`, and `line` and `column` as WEB-46's. Relative paths
are read against the working directory recorded for the attempt that wrote the log, or not at all without one, which
`dir_error` says. With the terminal on, and over a connection the terminal accepts, any path may be asked about; otherwise
only one under the roots the attempt's artifacts are served from (WEB-6), through `os.Root`, so that nothing outside them
is said to exist. A body that is not JSON is 415, and an unknown run, job, or attempt, a name that is no path element, an
unknown field, or a limit passed is 400. The page asks about lines as they come into view, keeps answers while the dialog
shows that log, a missing path's for ten seconds, and leaves the log's text as it is; a refusal is said once. A static
export asks nothing. A path is the server's, whichever host the job ran on. Implemented in `internal/webui/log_links.go`
and `web_app_logs.js`; covered by [`TestWebJobLogLinks`](../conformance/05-web/log_links_test.go) and the unit tests in
[internal/webui/log_links_test.go](../internal/webui/log_links_test.go).

**WEB-108** `http://` and `https://` addresses in a job's log dialog, on lines of at most 4096 characters, are links, with
or without an editor. What ends the sentence (`.,:;!?*`) or closes a bracket opened before the address is not of it. One
without a port and with a host of its own opens in a browser tab with no hold on this page. The others may be on the
host the job ran on, and the page asks `POST /api/log-addresses` as they come into view: a JSON body of `project_name`,
`run_id`, `job_id`, and `attempt_id`, as `/api/log`, and `addresses`, at most 64, each an `address` of at most 4096 bytes
and an optional `host`. It answers for each, in order, a `kind`, `at`, the host it is on, and a `reason` for what does not
open:

- `web`: the browser opens it itself.
- `port`: it is on the server's host, and opens as WEB-101 has it, whose checks decide.
- `host`: the browser does not reach it. `command` forwards the port to the user's own computer, through the server's
  host with `-J` when it is on another; it is never one to run on the server, where `ssh -L` would open the port to every
  user. `connect` says that WEB-109 opens it.
- `closed`: nothing opens. The job on another host has ended, nothing listens, the port is another user's, or no host is
  recorded.

A loopback or wildcard address, and a name of one of the attempt's recorded hosts, is on that host: the destination of an
SSH job, always taken as another host, since its options may lead anywhere; or Slurm's name for the node; or the recorded
host. A line `rotari: NAME's page: ADDRESS on HOST`, where NAME is Spark, Dask, or Ray, names the host itself; the workers
of the Python client's clusters each print it once, for the page of the script that made them. The log's text stays as it
is and never becomes markup. A body that is not JSON is 415, and an unknown run, job, or attempt, an unknown field, an
address that is none, or a limit passed is 400. A static export links only addresses with a host of their own, and asks
nothing. Implemented in [log_addresses.go](../internal/webui/log_addresses.go), `web_app_logs.js`, and
[_cluster_page.py](../python/rotari/_cluster_page.py); covered by
[`TestWebJobLogAddresses`](../conformance/05-web/log_addresses_test.go),
[`TestLogAddressOpensInBrowser`](../conformance/05-web/log_addresses_browser_test.go), `TestLogAddressesInPage`,
`TestAddressesBelongToAHost`, `TestForwardCommandRunsOnTheUsersComputer`, and the cluster tests of the Python client.

**WEB-109** With the terminal on, a port of a running job on another host opens from its log (WEB-108) as one of the
server's host does (WEB-101, WEB-103), through the user's own `ssh`, found on `PATH`, with `BatchMode`. Nothing connects
before `POST /api/log-addresses/open` asks for it, with an `address` and `host` beside the job as in WEB-108, and nothing
listens on the server's host: each connection is the input and output of an `ssh -W` of its own. First, and again for a
connection more than five seconds after the last answer, `ssh` asks the node for the user's number there and its
listening sockets (`/proc/net/tcp`, `tcp6`); as in WEB-101, every socket that could answer must be this user's. If one is
not, nothing listens, or the answer is not whole, rotari does not connect, and says why; if `ssh` is refused, what it said
is shown, and no other way is tried. Between that answer and the connection the port could change hands, which is
accepted. Only a host recorded for the job is connected to, with the options of an SSH job's record, not one that only a
log names; and not when another user could change the records (WEB-6). The page is at `http://pPORT-ID.localhost`, with
an ID of its own for each attempt and host, and so a site of its own; its tab's address has `job=ID` too. The attempt is
looked at every two seconds, and once it has ended, the port's connections, WebSocket included, and sessions end, and it
does not open again. Signing out and stopping the server end them too. `GET /_terminal/ports` answers these ports as
`job_ports`, `connected` or `ended`, with their job and host and without the query of the address, which may hold a
secret; they are kept in memory only, at most 50. `POST /_terminal/ports/open` and `/remove` take one with its `port` and
`id`, and **Ports** lists them, with **Open** and **Disconnect**. `--terminal-job-ports=false` turns all this off; as
`--allow-terminal`, only the command line, the environment, and trusted configs can turn it on again (WEB-36).
Implemented in [job_ports.go](../internal/webui/job_ports.go), [port_relay.go](../internal/webui/port_relay.go), and
[internal/nodeport](../internal/nodeport/); covered by `TestWebOpensAPortOfAJobOnAnotherHost` and
`TestWebJobPortsAreNotTurnedOnByAProject` in [log_addresses_test.go](../conformance/05-web/log_addresses_test.go),
`TestLogAddressOpensInBrowser`, `TestStatusFromProc`, and the tests of `internal/nodeport`, among them
`TestSSHIntegrationReachesAPort` with a real `sshd`.

**WEB-110** A run page lists the web addresses in its jobs' logs, those WEB-108 finds, under **Links**, a table of job
with its status, line, link, what the line says around it, and where it leads or why it does not open, drawn only when there is one or the logs could not be searched. `GET /api/run-links` with `project_name`
and `run_id` answers `links`, each with its `job_id`, `attempt_id`, `stream`, `line` (counted from 1), and `jobs`, how
many jobs print it, and `context`, the line around the address with `…` in its place, without terminal colours and what a
carriage return wrote over, at most 100 characters before it and 60 after, and left out when the line says nothing else,
beside the fields of WEB-108's answer. A log has an address once, at its first line. An address that
any browser opens (one with a host of its own and no port) is listed once for the run, with the first job in the run's
order; one of a job's host once for each job. They come as `port`, `host`, `web`, then `closed`. Array tasks are jobs of
their own, both streams of a job that separates them are searched, and a carried job's log is the one of the attempt that
ran. At most 50 addresses of a log and 200 of a run are listed, and `more` counts the rest. The unfinished last line of a
running job waits until it is whole. The server keeps in memory how far it has read each log and reads only what was
added. A request reads for about 1.5 seconds; when logs remain, `complete` is false and the next request goes on.
`unread` counts the logs that could not be read, with the first `problem`. An unknown run is 400. The page asks again
every ten seconds while the run runs. A static export's page searches the logs it holds, for addresses that any browser
opens, and asks nothing.

A link opens as in the log, and its line opens the log there, marked: `GET /api/log` with `line` in place of `before`
answers the `tail` lines around it, with `X-Rotari-Log-Line`, the line's index among them, and `X-Rotari-Log-Before`, how
many lines follow them, which is the `before` of the same part. A line the log does not have, or `line` with `before`, is
400. A log opened this way does not follow new output; its button opens the log's end, which does. Implemented in
[run_links.go](../internal/webui/run_links.go), [internal/logaddress](../internal/logaddress/), and
`web_app_run_links.js`; covered by `TestWebRunLinks`, `TestWebRunLinksFollowARunningJob`, `TestWebLogAtALine`, and
`TestRunLinksInBrowser` in [run_links_test.go](../conformance/05-web/run_links_test.go), `TestRunLinksInPage`, and the
tests of `internal/logaddress`.

**WEB-111** A project page's Runs table has a **Source** column: the jj change ID with the commit ID under it, or the git
commit ID, with uncommitted changes, untracked paths, and further repositories noted, and the full labels (RUN-15) in the
tooltip. `/api/project`, `/api/run`, and the run summaries of `/api/state` give each run `sources`, `source_labels`, and
`source_key`, which two runs share only when they recorded the same repositories and the comparison of RUN-15 calls each
`unchanged`; it is absent when the records cannot tell, as with uncommitted git changes, so such runs are never shown as
the same code. Pointing at or focusing a Source lights the runs with its key, and sorting by the column puts the runs of
one change or commit together. A `sources.json` that cannot be read gives `source_error`, shown as `unreadable` in the
table and as the error on the run page, and is not taken for a run that recorded none (`-`). The sources are those of the
jobs the run executed, not of carried ones. No repository is read, and a static export has the column too. Implemented in
[`RunSources.CodeKey`](../internal/model/source.go), `Run.SetSources` in [loader.go](../internal/web/loader.go), and
`runSourceCell` in `web_app_core.js`; covered by `TestWebProjectNamesEachRunsSource` in
[project_sources_test.go](../conformance/05-web/project_sources_test.go), `TestWebRunsTableShowsSources`, and
`TestCodeKeyAgreesWithTheComparison`.

**WEB-112** A project page has a **Source history** section above its runs, which come last on the page, when one of them recorded a source, or its
record cannot be read. It starts closed, and nothing is read until it is opened; the browser keeps the choice.
`GET /api/source-graph` with `project_name` answers `repositories`, one for each repository the runs recorded (RUN-15),
with `rows`, children above parents, and `edges` between rows, each in a `lane`. The request names no path or commit:
both come from the records, and a record whose commit is not a full ID is refused before it reaches a command. A row is a
git commit, or a jj change, with the runs on it as `versions`, one per recorded commit: a jj change edited between runs
has several, those it no longer has marked `earlier`, and stands where its visible commit is now, or is `hidden` when it
was abandoned. The rows are the recorded commits and those that connect them, down to where their histories meet; two or
more in a line without runs, forks, or merges are one row with `folded`, their number, and `continues` marks a row whose
history goes on below. Runs with uncommitted git changes are marked `dirty`. Every run is accounted for: a commit that
the repository does not have is in `unplaced`, a revision the run could not read in `failed`, a record that cannot be
read in `unreadable`, and runs without one are counted in `unrecorded`. A repository that is not at its path, that the
version-control system refuses, or that takes more than 30 seconds for all of them has `error` and its runs in
`unplaced`; no line is drawn that the repository did not give. The commits of the latest 500 recorded are placed, with
the other runs counted in `older`, and `cut` says that more than 2000 commits lie between them.

Reading changes nothing in a repository and starts no program its configuration names: jj is read without a snapshot,
and git without optional locks, file system monitor, signature check, or fetching. An answer is reused for ten seconds
while the records stay the same. The page asks again when the runs change and when the section is opened again. A static
export has the graph as it was at the export, without the commits' titles, which are in no file of the state directory
(`titles_omitted`); the static demo keeps them. Implemented in [`sourcerev.ReadHistory`](../internal/sourcerev/history.go),
[`web.BuildSourceRepository`](../internal/web/source_graph.go), [source_graph.go](../internal/webui/source_graph.go), and
`web_app_source_graph.js`; covered by `TestWebSourceGraphPlacesRuns` in
[project_sources_test.go](../conformance/05-web/project_sources_test.go), `TestWebSourceGraphInPage`,
`TestBuildSourceRepository`, and the `ReadHistory` tests of `internal/sourcerev`, with real git and jj repositories.

**WEB-113** Beside a commit ID in a project page's Source history and in a run page's Source, `↗` links to the
commit's page on the website of its repository's remote; the commit opened by its ID (WEB-119) has the link in words, and
so has one of the narrow Runs table, which shows no `↗`.
`GET /api/source-links` with `project_name` answers for the commits that the project's runs recorded (RUN-15), and
`/api/source-graph` (WEB-112) for those it lists, `pages` by commit ID: `host`, `repository`, the repository's address
there, and `commit_id` when another commit is to be shown; or null for a commit that no remote has. A remote has the
commits that its remote-tracking branches contain, as of the last fetch or push; nothing is asked over the network, and
reading follows WEB-112's rules. `origin` comes before the other remotes, which go by name. For a jj commit that no
branch of the remote contains, `commit_id` is the visible commit of its change that one does, and the page says that it
is not the commit that ran. The address is made of the remote's host and path: an `http` or `https` remote keeps its
scheme and port, any other gets `https`, and a remote's user, password, and query are never answered. A repository
without a remote that names a host and a path of two or more parts has no entries, and one whose remotes could not be read is in
`page_errors` with its `root` and `error`.

The page adds `/commit/ID` for GitHub and `/-/commit/ID` for GitLab. It knows `github.com` and `gitlab.com`; for
another host it links nothing until the viewer chooses GitHub, GitLab, or no links, which Source history asks beside the
repository. A host's name does not decide it. The choice is kept in the browser for the host, and the Settings menu
changes it or has it asked again. A commit without a link says why when pointed at, unless the viewer chose none. Links open in a new tab without a
referrer. The page asks when the runs change, and when it is drawn a minute or more after the last answer. A static
export has neither links nor the websites' names. Implemented in
[`sourcerev.ReadPublished`](../internal/sourcerev/published.go), [source_links.go](../internal/webui/source_links.go), and
`web_app_commit_links.js`; covered by `TestWebSourceLinksNameTheRemotesPage` in
[project_sources_test.go](../conformance/05-web/project_sources_test.go), `TestWebCommitLinksInPage`, and, with real git
and jj repositories, `TestReadPublishedGit` and `TestReadPublishedJJ`.

**WEB-119** On a live page, a commit ID in a project page's Source column and Source history, and in a run page's Source
and an attempt's source warning, opens a dialog with what the commit says and changed, pushed or not.
`GET /api/source-commit` with `project_name` and a full `commit` ID answers its `message`, `author`, `time`, the number of
its `parents`, and `files`, each with its `path`, `from` after a rename, `added` and `removed` counts, and the `lines` of its diff. The
request names no repository. It is the one where a run of the project recorded the commit, or the attempt that
`attempt_id` names, or whose Source history (WEB-112) lists it; any other commit is 404, also when the
repository has it, as is one that the repository no longer has. For a jj change, the version that was recorded is
shown, and `hidden` says that it was rewritten or abandoned since. A merge is compared with its first parent in git and with
its parents merged in jj, and the page says which. The page also says when the run had uncommitted git changes, which
no record holds.

What is left out is counted: files beyond 1000 in `other_files`, and lines beyond 2000 of a file or 10000 in all in its
`cut_lines`; a line ends after 2000 bytes with `…`. Reading follows WEB-112's rules, starts no diff or text conversion
program that the repository names, and takes at most 20 seconds. A static export has no such dialog and no diff. Implemented in
[`sourcerev.ReadCommit`](../internal/sourcerev/show.go), [source_commit.go](../internal/webui/source_commit.go), and
`web_app_commit_view.js`; covered by `TestWebSourceCommitShowsWhatItChanged` in
[project_sources_test.go](../conformance/05-web/project_sources_test.go), `TestWebCommitViewInPage`, `TestDiffReaderLimits`, and,
with real git and jj repositories, `TestReadGitCommit` and `TestReadJJCommit`.

**WEB-46** With `rotari web --allow-terminal`, words a shell prints are links when they name something that exists.
`POST /_terminal/shells/ID/links` takes a JSON body `{"candidates": [...]}`, at most 64 candidates of at most 4096
bytes each (400 beyond, 415 for a body that is not JSON, unknown fields 400), with an optional `dir`, the directory
the command that printed them ran in (absolute and at most 4096 bytes, else 400), and `host`, the host it is on (at
most 4096 bytes), and answers `links`, one for each
distinct candidate that names something, in the order asked, with its `text` and `kind`:
- `run`: a run ID (`YYYYMMDD-HHMMSS-` and eight lowercase hex digits) of a run of the shell's project, else of another
  project of its basedir, else, for a shell of no project, of a project of any registered basedir; the first project
  holding it gives `project` and `link`, its run page, under `/_basedir/ID` for a basedir other than the server's own.
- `job`: a job ID (nine lowercase hex digits, or an array task's `ID-N`) of the shell's project only, in its newest 20
  runs, newest first, linking to that run's page with `?job_id=`, or else in its queue, linking to the project's page.
  A shell of a basedir's own pages or of no project links no job, and a word of that form that is no such job is no
  link.
- `dir` or `file`: a candidate holding `/`, or ending in `:LINE` or `:LINE:COL`, absolute or relative to `dir` when
  given, else to the shell's working directory when asked, with that ending left out, that is a directory (only for a
  candidate holding `/`) or a regular file on this host now; `path` is its absolute, cleaned path, and a file has
  `line` and `column` from the ending when they are positive and fit 32 bits, `column` only with `line`. With a `host` that is not this one (this one being its name
  ignoring case, or the same up to the first dot, empty, or `localhost`), no candidate is a path; a host name the
  server cannot read makes every named host another's, said in `problems`.

`dir_error` says why relative paths could not be resolved, and `problems` what could not be read while looking (a
run's snapshot, the queue, a basedir's projects); neither turns the answer into an error. A shell not running is
404, a method but POST 405, and the route is served only where the terminal is (404 without it), behind its checks.
The panel finds candidates on the line under the pointer, its wrapped parts joined, leaving out trailing
punctuation and words holding `://`, which stay web links; a word up to its `:LINE` or `:LINE:COL` is one, with what
follows another colon, as `grep -n` prints, left out, and so is a Python traceback's `File "PATH", line N`, asked as
`PATH:N` and with spaces allowed in PATH. It finds none on the rows of the command line being typed at
the prompt (as WEB-50 finds it), which are for moving in and copying. A line in a block (WEB-48) is asked with the directory the
shell said by OSC 7 (`file://HOST/PATH`, the path percent-decoded as UTF-8) before that block's prompt, as `dir` and
`host`; when what it said does not decode to an absolute path, relative paths on its lines are not asked about, and
a line in no block, or after no OSC 7, is asked with neither. A command line that changes directory itself prints
relative to where it went, which no mark says, and is read against its prompt's. It asks once per line and
directory, keeps answers for IDs for the
page's life and for paths a few seconds, and underlines only what is answered, a link inside a longer one giving
way to it. Pointing at a link says what it opens. Clicking a run or job takes the page there with the panel's
shells kept (with the panel in a window of its own, the page it belongs to); Ctrl- or Cmd-click opens it in a new
tab. A directory opens a new terminal tab of the terminal's group there (WEB-34's `dir`), which leaves the
Explorer following, and a file opens in the Table viewer (WEB-42). A right click on a path's link, unless Shift is
held or a program tracks the mouse (WEB-51), opens the menu its row in the Explorer has (WEB-42 to WEB-44: Open in
the Table viewer, Open in a new terminal tab, in a file's folder, Send the path to the terminal, Download,
Upload..., New File..., New Folder..., Cut, Copy, Paste, Rename..., Delete..., Copy the path, Copy the path from
here, and where it is offered **Open in EDITOR**, WEB-64, **at line N** for a file with a line, at its column too), with **Show in the Explorer** after the second, showing the directory, or a file's folder, with Follow off;
off a link, the terminal's own menu (WEB-51). A link a program prints with OSC 8 (`ESC ] 8 ; params ; URI ST`, as
`ls --hyperlink` and compilers do) is underlined by xterm.js whatever the line, and opens by its address's scheme: a
`file://HOST/PATH` (the path percent-decoded as UTF-8) is asked about as the absolute candidate PATH with `host`, and
opens, points, and right-clicks as that path's link does; `http:` and `https:` open as a web address; any other
scheme, and a path that does not decode or is not answered, opens nothing, with a note saying why. Pointing at one
says its address, then what it opens; a right click on one that is not a path offers **Open link** (for a web address
only) and **Copy link address**. A web address, a word holding `://` or an OSC 8 link, opens in a new tab with no
hold on the page only after `confirm()` shows the address and is accepted; any program may print one, and an OSC 8
link's text may hide where it goes. When the
server cannot be asked, nothing is a link and a note says so once. Implemented in
`internal/webui/terminal_links.go` and the panel in `web_shell.js`; covered by
[`TestTerminalOutputLinks`](../conformance/05-web/terminal_links_test.go),
[`TestTerminalCommandDirsInBrowser`](../conformance/05-web/terminal_command_dirs_browser_test.go),
`TestTerminalLinksAreWhatExists`, `TestTerminalPanel`, and a step of `TestTerminalPanelInBrowser`.

**WEB-45** With `rotari web --allow-terminal`, the shells of one group (a project's, a basedir's own, or those of no
project, as WEB-34 groups them) share a history of where they have been. The server reads a shell's own working
directory, its current shell's (WEB-52), once its output has paused at that shell's prompt after input with a
carriage return or line feed, or, when more such input comes before that, at once, before passing it on. It reads again
after each later pause until something else is typed, since a `cd` may come only after the first (a busy machine, a slow
file system); a directory
other than the one it last read for that shell goes to the front of the group's history; where a shell starts enters when it starts, named without symbolic links. Each directory appears
once, newest first, at most 20. A directory changed by a program in front of the shell, such as a nested shell or
`ssh`, is not seen, nor one left before the prompt returns. The history is kept only in memory: a shell ending leaves
it, and it is forgotten whenever every shell ends (signing out, the idle limit, the server stopping). `GET
/_terminal/shells/ID/dirs` answers `history` (`dir`, `entered_at`); for a project's shell, `runs`, where its newest
runs started in `rotari show`'s order, read from at most the latest 20 runs and each directory once, at most five, with
`run` and `started_at` from the run ID, a run whose context cannot be read or names no directory listed with `error`
in place of `dir`, and `runs_error` beside the history when the runs cannot be listed; for a basedir's own shell, the
`workspace` it belongs to, if any, or its `error`. Every directory carries `not_utf8` (U+FFFD in place of bad bytes),
`missing` (not a directory on this host now), and `stat_error`. A shell not running is 404, a method but GET 405, and
the route is served only where the terminal is (404 without it), behind its checks. The panel's **Recent
directories** button, and the Explorer's path, open a dropdown of these, with a filter, under **Recent**, **Runs**,
and **Workspace**; arrow keys move over the rows that can be chosen, Enter or a click chooses, and Escape closes it
and gives the keys back to the shell. Choosing asks the shell's preview first and types `cd` and the path, quoted as
the send buttons quote one word, without Enter, through the send buttons' rules; when a command holds the
foreground, or that cannot be told, it types nothing and a note says why. A row also shows its directory in the
Explorer with Follow off, opens a new tab of the page's shells there (WEB-34's `dir`), or copies the path. A missing
directory can only be copied, and a name marked `not_utf8` or a run with an `error` offers nothing; a refused request
is shown in the list. Implemented in `Keeper.History` in `internal/terminal`, `internal/webui/terminal_dirs.go`, and
the panel in `web_shell.js`; covered by [`TestTerminalRecentDirectories`](../conformance/05-web/terminal_dirs_test.go),
`TestHistoryIsWhereAGroupsShellsHaveBeen`, `TestHistoryKeepsTwentyDirectories`,
`TestHistoryKeepsTheStartOfAShellMovedAtOnce`, `TestHistoryKeepsADirectoryLeftAtOnce`,
`TestHistoryKeepsADirectoryReachedAfterAPause`, `TestTypingAfterAReadEndsTheReads`, `TestTerminalDirsOfAShellsGroup`,
`TestTerminalDirsReadTheNewestTwentyRuns`, `TestTerminalPanel`, and a step of `TestTerminalPanelInBrowser`.

**WEB-44** With `rotari web --allow-terminal`, the terminal's Explorer downloads and uploads. A row's menu has
**Download**, a file as it is and a folder as `name.zip`, and **Upload...**, into a folder or a file's folder, as
does the tree's empty part (into its top); the browser's file chooser takes one or more files. Files dragged in from
outside the page onto a folder, a file's row, or the tree's empty part upload there, a closed folder held over opening
after 700 ms; a folder dropped with them is not uploaded, saying so, and files dropped elsewhere in the panel are not
left to the browser to open, the Explorer saying where to drop them. A row dragged out of the browser carries
`DownloadURL` (followed by Chrome and Edge) unless its name holds `:`. `GET /_terminal/files/download?path=/ABS`
answers a regular file as `application/octet-stream` with ranges, and a folder as `application/zip` written while it
is read, its entries under the folder's name, folders included, symbolic links and special files left out; both as
attachments with the name. A failure partway through a zip, such as a file it cannot read, aborts the connection
rather than ending a short archive. Anything but a file or folder is 400, a path that cannot be read 422. `POST
/_terminal/files/upload?dir=/ABS&name=NAME` writes the body, which must be `application/octet-stream` (415), as the
new file, under a temporary name in that folder first and then renamed into place without replacing, so a broken
upload leaves nothing; a name taken is 409, a bad name (as WEB-43) 400, and other failures 422, each with the reason,
and success answers `{"path"}`. With `replace=1` (`0` or none is the default; another value is 400) it replaces a
regular file of that name, keeping its permissions, renamed over it once written whole, and refuses anything else
under the name, a folder or a symbolic link among them, with 422; the transcript page (WEB-60) uses it after asking. Uploads go one at a time through `XMLHttpRequest`, the footer naming the file and how far it has come, as a
percentage, the bytes sent of the total, and a bar, and a note says how many
uploaded and why any did not. Both routes are served only where the terminal is, behind its checks. Implemented in
`internal/fileops` (`WriteNew`, `WriteZip`), `serveTerminalDownload` and `serveTerminalUpload` in
`internal/webui/terminal_files.go`, and the Explorer in `web_shell.js`; covered by
[`TestTerminalExplorerDownloadsAndUploads`](../conformance/05-web/terminal_explorer_test.go), the tests of
`internal/fileops`, `TestTerminalFilesDownloadAndUpload`, and `TestTerminalPanel`.

**WEB-43** With `rotari web --allow-terminal`, the terminal's Explorer (WEB-42) changes files: **New File** and
**New Folder** in its head and menu, and **Rename** (F2), **Delete** (the Delete key), **Cut**, **Copy**, and
**Paste** (Ctrl+X, C, V) in a row's menu, with New File, New Folder, and Paste on the tree's empty part. A new or
pasted item goes into the folder chosen, a file's folder, or the tree's top. Names are asked with the browser's
prompt, and deletions and moves by dragging are confirmed first: a folder's deletion names how many entries it holds
directly, from one listing, and says everything below goes. A row dragged onto a folder, a file's row (its folder),
or the tree's empty part (its top) moves there after confirming; one held over a closed folder for 700 ms opens it;
a drop on a pane still types the path. Copy is for files: a folder's Copy is disabled, and Ctrl+C on one says to use
`cp -r`. The routes are `POST /_terminal/files/mkdir` and `create` with `path`, `move` with `from` and `to`, `copy`
with `from`, `to`, and `unique`, and `delete` with `path`, each a JSON body (415 otherwise; unknown fields 400),
served only where the terminal is (404 without it) behind its token, `Host` and `Origin` checks, and HTTPS or a
direct loopback connection, each answering `{"path"}`, the path made or changed. Paths are absolute, valid UTF-8,
and NUL-free (400), and a new name is refused when empty, `.`, `..`, or holding `/`, `\`, or a control character
(400). Nothing that exists is replaced (409, with `renameat2` and `RENAME_NOREPLACE` on Linux, or a check before
renaming where that is not supported); a move into itself (400) or to where it is (409) is refused, and a move
between file systems is refused, saying to use `mv`, rather than copied. Copying a folder or anything but a regular
file or a link is refused (400); a link is copied as the link, a file with its permission bits, and a failed copy
leaves nothing. With `unique`, a taken name gives `name copy.ext`, then `name copy 2.ext`; without it, 409. Delete
removes a folder with everything in it and a link without its target, refuses `/` (400), and a path not there is an
error (422), as is any other failure, with the reason. Implemented in `internal/fileops`,
`serveTerminalFileChange` in `internal/webui/terminal_files.go`, and the Explorer in `web_shell.js`; covered by
[`TestTerminalExplorerChangesFiles`](../conformance/05-web/terminal_explorer_test.go), the tests of
`internal/fileops`, `TestTerminalFilesChange`, and `TestTerminalPanel`.

**WEB-42** With `rotari web --allow-terminal`, the terminal panel has an Explorer: a tree of the files where the
focused pane's shell is: a column at the left of the panel's body wherever the panel is, beside the panes, which keep
at least 200 pixels however far its edge is dragged. It is open unless closed with the first button of the bar, and
the browser remembers that and its width.
While **Follow** is on, its root is the directory of the shell's current shell (WEB-52), looked up on the server and listed again with the panel's
shells, shortly after Enter is typed in that pane, when another shell is shown there, and on **Refresh**. In a pane
showing no shell, its root while following is where a new shell would start for the page (`GET /_terminal/here`,
WEB-34), listed with `?path=` and moving with the page; **Up**
shows the parent and turns Follow off, and nothing limits how far up or down it goes. `GET
/_terminal/files?shell=ID` lists the directory a running shell is in now (404 for a shell not running), and
`?path=/ABS` any directory; one of the two, and the path absolute and valid UTF-8 without NUL (400 otherwise). It is
served only where the terminal is (404 without it), behind its token, `Host` check, and HTTPS or a direct loopback
connection (WEB-34). The answer is the directory, its immediate entries, folders (and links to folders) first and
then by name, each with its kind (`dir`, `file`, `symlink`, `other`) and, for a link, its target and the kind of what
it reaches (`missing` if nothing), at most 2,000 of them, and `total`; a name or target that is not valid UTF-8 comes
with U+FFFD in place of its bad bytes and is marked `not_utf8` or `target_not_utf8`. A directory that cannot be
listed, and a shell whose directory is unknown or not valid UTF-8, are a 422 saying why, never an empty listing. The
tree shows such a refusal in place, says how many entries it leaves out with a link to the folder in the Table viewer,
shows control characters in names as escapes, and offers nothing for a name marked `not_utf8`. A row's buttons and
menu send its path to the terminal, relative to the shell's directory when under it and otherwise absolute, through
the send buttons' rules (one word, quoted as `shellQuote` does, refused with a note for control characters); open it
in the Table viewer, or in the editor (WEB-64); open a new tab of the page's shells in that folder, or a file's folder; or copy it whole or
from the shell's directory. A new tab asks `POST /_terminal/shells` with `dir` (WEB-34). A row dropped on a pane sends its path to that
pane. Opening asks `POST /api/tableview-sources` with `{"path": "/ABS"}`, which needs the terminal (403 without)
and HTTPS or a direct loopback connection (403 otherwise), takes either `path` or `shell` (400 for both), follows
symbolic links (400 for a path that does not resolve), and pins the folder, or a file's folder with the file's name
answered as `child`, as WEB-39 pins a shell's directory but reading under `/`; the page opens it in a tab opened at
once and closes that tab if refused. Implemented in `internal/webui/terminal_files.go`, `serveExplorerTableView` in
`internal/webui/table_view_shell.go`, and the Explorer in `web_shell.js`; covered by
[`TestTerminalExplorerListsAndOpensFiles`](../conformance/05-web/terminal_explorer_test.go), the unit tests
`TestTerminalFilesListADirectory`, `TestTerminalFilesSayHowManyTheyLeaveOut`, `TestTerminalFilesRefuseWithTheReason`,
and `TestTableViewOnAnExplorerDirectory`, and `TestTerminalPanel`.

The send buttons (WEB-33's panel, the copy buttons' send buttons) and the commands copy buttons show quote a value
with `shellQuote` in `web_shell.js`: in single quotes, with each `'` and `\` outside them as `\'` and `\\`, which
POSIX shells, tcsh, and fish read alike; a value of only letters, digits, and `_/.:=@%+,-` goes in as it is.

**WEB-41** A live server's `POST /_server/shutdown` stops it as SIGTERM does, whether it was detached or not: it
answers 202 first, then closes launches, shells, and the listener in the same order, and a detached server removes its
record. It needs job control (403 without), a JSON content type (415 otherwise, so a cross-site form cannot send it),
and `POST` (405 otherwise); with a token, it needs the token as every route does. A server built without it, such as a
static export, has no route (404). Live application and Recent jobs pages with job control show **Stop server** in
the Settings menu, above the version. It asks first, as signing out does: it names what runs in each shell when the
terminal is on, says when that could not be checked, and otherwise asks whether to stop the server at all; when
scheduled tasks (WEB-96) are on, it says how many run only while the server does. It then
sends the request and says beside the button that the server stopped, or why it did not, leaving the button usable
again. Implemented in `internal/webui/shutdown.go`, the shutdown wiring of `serveWeb` in `cmd/rotari/web.go`, and
`stopServer` in `web_shell.js`; covered by [`TestServerShutdownRoute`](../conformance/05-web/web_shutdown_test.go),
the unit test `TestShutdownRoute`, and `TestTerminalPanel`.

**WEB-40** `rotari web --detach` (command line only; rejected with `--static-dir`) starts the
live server in a session of its own, with no terminal and its output in `<masterdir>/web/<host>.log`, and returns only
once it listens, printing `rotari web listening at URL in the background (PID N)`, the log, and `rotari web --shutdown`
as the way to stop it; a server that exits or does not listen within 30 seconds makes it fail with the reason, the end of the log,
and the log's path, and is stopped. A token it needs (with job control, the default; WEB-84) and was not given is generated,
printed once with its sign-in URL by the command that returns, never in the log, and reaches the
server in its environment, never in its arguments; the server's record, `<masterdir>/web/<host>.json` (mode 0600),
holds a digest of the token, never the token, and the binary the server runs (CLI-31). There is at most one detached server per user and host: while one
holds the host's lease, `--detach` reports it (`already running since ...`, without the token) and starts none, or,
when the options given differ from its own, fails naming them and the PID. Liveness is the server's `flock` lease, so
a server killed without cleaning up does not count and its record is removed when found; only the current host's
files count, and a lease that cannot be probed is an error, never "not running". SIGTERM shuts it down as WEB-34 says
and removes its record, even when sent as soon as `--detach` returns, since the server handles it before it reports
that it listens. Its shells see neither the token nor the mark of the detached process. A `rotari web` without
`--detach` is not counted, and says on stderr which detached server runs on the host; run at a terminal with the same
options, it attaches to that server instead (WEB-61). The log keeps
about 1 MiB and one rotated `.log.1`, rotated when a server starts and, while it runs, copied and truncated in place,
never relying on `rotari gc`. `rotari web --shutdown` (command line only, taking no other option but `--yes` and
`--config`; `--yes` alone is an error) stops this host's detached server: with none it says so and exits 0. Before
stopping, it lists the server's shells that run something in their foreground or in the background, read from the
process table, since it cannot ask the server, or says that this could not be checked. When there is anything to list
it asks at a terminal, and without one it fails unless `--yes` is given. It then sends SIGTERM and returns only once
the server's lease is released, saying it stopped, or fails naming the PID after 30 seconds. Implemented in
`cmd/rotari/web_detach.go`, `cmd/rotari/web_shutdown.go`, `internal/webdetach`, `internal/lease`, and
`ServerShells` in `internal/terminal`; covered by the tests in
[conformance/05-web/web_detach_test.go](../conformance/05-web/web_detach_test.go) and
[`TestWebShutdownStopsTheDetachedServer`](../conformance/05-web/web_shutdown_test.go), and the unit tests of those
packages.

**WEB-39** With `rotari web --allow-terminal`, with or without `--allow-exec`, the
Table viewer may show the directory a running shell is in. `POST
/api/tableview-sources` with `{"shell": ID}`, and nothing else (400 for another
field; a `path` instead is the Explorer's, WEB-42), looks the shell's directory up on the server as WEB-38
does and answers a random `source` id and that `dir`; it is refused, saying why,
for a shell not running (400) and a server without the terminal (403).
`/tableview/?source=ID` then shows that directory, pinned when the id was issued:
the shell changing directory or ending does not move the view. It reads only
under that directory (`child` as for `rotari tableview`), takes no project, run,
job, attempt, or entry beside `source` (400), and an id this server does not hold,
because it was never issued, was dropped as the least recently used beyond the
64 held, or was issued before a restart, is a 404 saying to open the viewer again.
The terminal's bar and each All shells card have a **Table viewer** button of their own,
beside **Launch here** (WEB-38), which opens the shell's directory in a new tab and
works without `--allow-exec`; the launch dialog lists commands only. Implemented in
`internal/webui/table_view_shell.go` and the launch dialog in `web_shell.js`;
covered by [`TestTableViewerOnAShellsDirectory`](../conformance/05-web/launch_test.go),
`TestTableViewOnAShellsDirectory`, `TestShellTableViewsDropTheLeastRecentlyUsed`,
and `TestTerminalPanel`.

**WEB-38** With `rotari web --allow-terminal --allow-exec`, a launch (`POST
/api/launch`, `GET /api/launch-preview`) may name a running shell with `shell`
instead of an artifact: the target is the directory that shell is in now, looked
up on the server, launched as a directory with the command's own checks and
labelled with the shell's number and project. Such a request names nothing else
(400 with a project, run, job, attempt, entry, or child), and is refused, saying
why, for a shell not running, one whose directory cannot be found, and a server
without the terminal. **Launch here** in the terminal's bar, for the shell of the
pane with the keys, and on each All shells card open a dialog of the commands that
accept that directory, what one would run, and, once launched, a service's Open
link. Implemented by `shellLaunchStart` in `internal/webui/launches.go` and the
launch dialog in `web_shell.js`; covered by
[`TestLaunchOnAShellsDirectory`](../conformance/05-web/launch_test.go), the unit
test of that name, and `TestTerminalPanel`.

A launch may instead name a file or directory the terminal's Explorer shows, with
an absolute `path` (not together with `shell` or an artifact): the target is that
path with symbolic links followed, launched as a file or directory under the
command's own checks. It needs the terminal and the connection the terminal needs
(HTTPS or direct localhost, else 403). **Launch...** in the Explorer's context menu,
beside **Open in the Table viewer**, opens the dialog for it. Implemented by
`explorerLaunchStart` in `internal/webui/launches.go`; covered by the unit test
`TestLaunchOnAnExplorerPath`.

**WEB-82** The Settings menu on live application and Recent jobs pages
identifies the current masterdir and links to the others. `rotari web` adds
only directories explicitly named by `--add-masterdir DIR` (repeatable,
command line only). The startup registry keeps the original URLs and
`--basedir`. `GET /_masterdir/ID/` opens the first non-missing registered
basedir in path order, or answers 404 if none is available. Additional
registries use `/_basedir/ID.BASEDIR/` mounts: the registry and basedir must
both be known to the server. Their pages and API use that registry for
discovery, registration, run removal and the inbox, without switching any
other tab. All choices share the server's authentication, permissions,
shells and launches. A new shell on an additional registry's mount receives
its `ROTARI_MASTERDIR`; existing shells keep their environment. A static
export has no switcher.
Implemented by [web.go](../cmd/rotari/web.go) and
[masterdirs.go](../internal/webui/masterdirs.go); covered by
[`TestWebSwitchesMasterDirs` and `TestTerminalStartsInSelectedMasterDir`](../conformance/05-web/basedir_reload_test.go).

**WEB-37** The Settings menu of a live application or Recent jobs page ends with
which rotari serves it: the version on the first line `rotari version` prints;
for a release build (version `vX.Y.Z`), a **Release notes** link to that
release's GitHub page, opened in a new tab, which `rotari version` prints as its
second line; what it was **Installed from**, as `rotari version` says (CLI-66;
nothing for a local build); and the path of the running binary with buttons to copy it and,
with the terminal, to send it to the terminal as one word, or why that path is
not known. A dev build has no link and no second line; the link is built from
the version, without asking the network. A static export says none of these.
Implemented by `webAbout` in `cmd/rotari/web.go`, `aboutSection` in
`internal/webui/assets.go`, and `updatecheck.ReleaseNotesURL`; covered by
[`TestSettingsSayWhichRotariServes`](../conformance/05-web/about_test.go) (a dev
build) and [`TestWebHomeListsRegisteredBasedirs`](../conformance/05-web/home_test.go)
(a build with an install source), by `TestVersionNamesTheInstallSource` (a release build's `rotari version`),
and by the unit tests `TestReleaseNotesURLIsTheReleasePageOfAReleaseTag`, and `TestTerminalPanel`.

**WEB-67** The About section of a live page's Settings menu offers **Check for
updates**. Only a click makes the server ask for the latest release: opening or
refreshing a page does not, and nothing does on a timer. `GET
/_server/update-check` answers `update_available` when the latest release is
newer than the version the binary was built as, `up_to_date` when it is not,
and `unknown_current` for a build without a release version (`dev`), each with
the latest release's tag and page; the page shows these as text, with a link to
a newer release's page. The latest release comes from GitHub's
`releases/latest` endpoint for `rotari-dev/rotari`, or from
`ROTARI_UPDATE_CHECK_URL`, which must be an http or https address or
`rotari web` does not start. A failure to reach it, a redirect to another host
(named by scheme, host, and path, without its query, as a network's sign-in
page answers), an HTML answer, a non-200 status, or a reply without a
`vMAJOR.MINOR.PATCH` tag and an http or https page answers 502 with the cause,
never an outcome; redirects within the endpoint's host are followed. Successful answers are kept for ten minutes and
concurrent checks share one request; failures are not kept. Read-only servers
answer as well, other methods get 405, and a static export offers no check.
Implemented by `internal/updatecheck` and `serveUpdateCheck` in
`internal/webui/update_check.go`; covered by
[`TestWebUpdateCheck`](../conformance/05-web/update_check_test.go), and by the
unit tests `TestUpdateCheckRoute`, `TestTerminalPanel`, and those of
`internal/updatecheck`.

**WEB-85** Since rotari v0.1.37, a live `rotari web` with job control has `--allow-terminal` and `--allow-exec` on
by default, as it has job control; each stays on until the command line, the environment, or a config WEB-36 trusts
sets it, or a local config turns it off. `--allow-control=false` and `--static-dir` turn off whichever of them nothing set, and are rejected only with
one set on (WEB-13, WEB-34); a `false` from the environment or a config does not conflict with `--static-dir`. As
job control is on, the local config values WEB-36 ignores for a server with it stay ignored. When it serves, and when `--detach` starts it, a server with either on only by default says on stderr that it has
been on by default since v0.1.37 and how to turn it off (`--allow-terminal=false`, `--allow-exec=false`, the
environment, or the global config). With a generated token it also says how to serve without authentication:
`--allow-control=false`, with `--allow-terminal=false` and `--allow-exec=false` for those that something set on. The
sign-in message names `--allow-terminal` or `--allow-exec` only when something set it. Implemented by
`applyWebDefaultOn`, `printWebDefaultOnNote`, and `webNoAuthHint` in
[cmd/rotari/web_config.go](../cmd/rotari/web_config.go); tested by `TestWebTrustedOptionsComeOnlyFromTrustedConfigs`,
`TestWebStartupSaysWhatIsOnByDefault`, and `TestWebStaticExportAcceptsTheTerminalTurnedOff` in
[cmd/rotari/web_config_test.go](../cmd/rotari/web_config_test.go), and through the binary by
`TestWebTerminalAndLaunchingOnByDefault` in [conformance/05-web/terminal_config_test.go](../conformance/05-web/terminal_config_test.go).

**WEB-86** `POST /api/resubmit` with `executor_options` answers a job whose next attempt has not been submitted yet with
the action `updated` (RUN-40), which counts as done, so the request succeeds when nothing else was resubmitted. The run
page's Resubmit dialog previews such a job (status `pending`) as updated once options are typed, with or without
"Stop running jobs first", and lists the answer's `updated` jobs as given the options without a stop.
**Preview** sends the same selection to `POST /api/resubmit-preview` under
the same job-control permission. It shows the active run's decisions and
effective options without applying them (CAN-15). Saving a queued
job in the Web UI shows the warnings `/api/change` returns, such as RUN-41's resubmit command. Implemented by
`jobcontrol.Controller.Resubmit` and `resubmitPreview`/`resubmitTargetRows` in
[internal/webui/assets/web_app_actions.js](../internal/webui/assets/web_app_actions.js); covered by
`TestResubmitGivesOptionsToJobsNotSubmittedYet` in
[conformance/02-lifecycle/resubmit_test.go](../conformance/02-lifecycle/resubmit_test.go) and the unit tests
`TestRunResubmitDialogSendsTheSelectedJobs` and `TestWebQueueTable`.

**WEB-87** `POST /api/change` takes `require_readable`, a list of paths that
replaces the queued job's list as `change --require-readable` does, and
`clear_require_readable`, which clears it as `change --clear-require-readable`
does (RUN-42). A path that `add` would refuse (empty, or with a NUL or
newline) and both fields together are refused with an error status, leaving
the job unchanged. Implemented by the change handler in
[internal/webui/webui.go](../internal/webui/webui.go) through `queueops`;
tested by `TestWebChangeSetsAndClearsRequiredReadablePaths` in
[conformance/05-web/require_readable_test.go](../conformance/05-web/require_readable_test.go).

**WEB-94** `POST /api/change` takes `require_gpus` and `require_free`,
which replace the queued job's GPU count and DIR=SIZE entries as `change
--require-gpus` and `--require-free` do, and `clear_require_gpus` and
`clear_require_free`, which clear them (RUN-54). A value `add` would refuse
and a value together with its clear are refused with an error status,
leaving the job unchanged. Implemented by the change handler in
[internal/webui/webui.go](../internal/webui/webui.go) through `queueops`;
tested by `TestWebChangeSetsAndClearsProbeRequirements` in
[conformance/05-web/require_probe_test.go](../conformance/05-web/require_probe_test.go).

**WEB-88** `POST /api/change` takes `set_environment`, a list of `KEY=VALUE`
assignments that adds or replaces only those keys on the queued job, keeping
other variables. It uses the shared environment validation and merge rule;
it cannot be combined with environment replacement or clearing, and a
matrix dimension cannot be overridden. Invalid input is refused without
changing the job. Implemented by the change handler in
[internal/webui/webui.go](../internal/webui/webui.go) through `queueops`;
tested by `TestWebChangeSetsEnvironmentWithoutReplacingIt` in
[conformance/05-web/require_readable_test.go](../conformance/05-web/require_readable_test.go).

**WEB-91** `POST /api/change` takes `set_executor_options`, a list of
`--NAME=VALUE` options each set in the queued job's own executor options
as `change --set-executor-option` does (CLI-49), keeping the others; it
needs no `command`. It is refused without changing the job under the same
conditions as CLI-49, including together with `executor_options` or
`clear_executor_options`. Implemented by the change handler in
[internal/webui/webui.go](../internal/webui/webui.go) through `queueops`;
tested by `TestWebChangeSetsOneExecutorOption` in
[conformance/05-web/require_readable_test.go](../conformance/05-web/require_readable_test.go).

**WEB-92** `POST /api/change` refuses `expect_written` together with
`clear_expect_written`, and `require_written` together with
`clear_require_written`, with an error status, leaving the job unchanged, as
`change` refuses the same flag pairs. Implemented in `queueops`, which every
interface's change goes through; tested by
`TestWebChangeRefusesSettingAndClearingWrittenPatterns` in
[conformance/05-web/require_readable_test.go](../conformance/05-web/require_readable_test.go).

**WEB-93** Recent jobs is one page across the registered state
directories, linked from the sidebar's Views; no state directory links one
of its own. `/jobs/` lists every registered state directory by default,
and `basedir` chooses one by ID (`all` for every one); a state directory's
own `/_basedir/ID/jobs/` redirects to `/jobs/?basedir=ID` with its other
parameters, so its old links keep their meaning. `show` lists only the
named state groups, comma-separated, as `rotari jobs --show` (CLI-56) does,
and `group=cause` puts the failed jobs under their causes, most still
failing first, each with its counts by follow-up and the hosts its jobs
ran on. A failed row's Cause and Since come from `joblist.AnnotateFailures`,
as in `rotari jobs --json`; Since links the newest run that has the job.
Elapsed sorts by time, unknown ones last (`TestJobsTableSortsElapsedByTimeInBrowser`).
A state directory column appears when more than one is listed. The live
page answers at once, without its rows: a loading mark stands where they
go, and the page asks for them at `/jobs/rows` with the same query, which
answers with the rows alone and refuses what the page refuses, since
listing every state directory's jobs can take seconds; one that cannot be
loaded says why in their place. A static export has its rows in the page.
A registered state directory that is gone, one whose jobs
cannot be read, a run whose job list cannot be, and a run a follow-up
cannot read are named above the table, and the rest is listed. An unregistered or empty `basedir`, an
unknown, repeated, or empty group, a `group` other than `cause`, and a
repeated parameter answer 400. The range bar (WEB-23) draws the chosen
state directory's runs, or every one's, and keeps these choices when it
changes the range, as the choices keep the range. A master directory's
mounts, which have no root of their own, answer in place. Implemented by
`serveRecentJobs` and `parseJobsFilter` in
[internal/webui/jobs_page.go](../internal/webui/jobs_page.go); covered by
`TestRecentJobsListsEveryBasedirByState` in
[conformance/05-web/recent_jobs_test.go](../conformance/05-web/recent_jobs_test.go),
with `TestParseJobsFilter`, `TestJobsPageAcrossBasedirsShowsCauseAndFollowup`,
`TestJobsFiltersInBrowser`, and `TestJobsRangeBarInBrowser` in
[internal/webui/jobs_page_test.go](../internal/webui/jobs_page_test.go).

**WEB-36** `--allow-terminal`, `--allow-exec`, `--allowed-host`, and the `--terminal-*` options of `rotari web` have
environment variables (`ROTARI_WEB_ALLOW_TERMINAL` and so on) and config keys, at the top level or in `[web]`, as other
options do; the command line's `--allowed-host` names replace those of the environment and config (CLI-3). Because they let other people reach this host, `--allow-terminal`, `--allow-exec`, and `--allowed-host`
are read only from the command line, the environment, the global config, and a file named with `--config`; and so are
`--host` and `--auth-token` on a live server with job control (the default, and required by the terminal and
launchers), since whoever chooses the token controls jobs (WEB-84). The global config and a `--config` file are trusted
only when no other user can change them: the file and every directory leading to it owned by the user or root and not
writable by group or others, sticky directories excepted, the check `launchers.toml` passes (WEB-15). One that fails is
read like a project config for these options, its warning naming the file and the reason with its `chmod go-w` fix; its
other options apply as usual. Workspace, basedir, and project configs stay untrusted whatever their permissions. A workspace, basedir, or project config's value
for them is ignored, except a `false` for `--allow-terminal`, `--allow-exec`, or `--terminal-job-ports`, which only narrows the server and
applies, over a trusted config's value too; the next place in the order (a trusted config, then the built-in default) supplying the value, and
unless the command line or the environment replaces it anyway, `rotari web` says on stderr, before serving, which key,
value, and file it ignored. It never shows a token. The `--terminal-*` limits, `--terminal-shell`, and `--terminal-shell-integration` are read from every
config. A value for these options from the environment or a config that does not parse is an error, and one out of
range is when the terminal is on; either names the variable or file it came from, and the server does not start. An
empty variable counts as unset. `rotari config` templates for a workspace, basedir, or project leave out the options
those configs cannot set. The Web UI can save the global config, so a save from it that would add, change, or remove
`auth-token`, at the top level or in `[web]`, in any config file, is refused, naming the file to edit directly, and the
file is left as it was; the terminal and launchers always require a token, which a page that can save config therefore
cannot choose. Implemented in [cmd/rotari/web_config.go](../cmd/rotari/web_config.go) and `keepsWebAuthToken` in
[internal/webui/webui.go](../internal/webui/webui.go); tested by `TestWebTrustedOptionsComeOnlyFromTrustedConfigs` and
`TestWebConfiguredBadValuesAreErrors` in [cmd/rotari/web_config_test.go](../cmd/rotari/web_config_test.go),
`TestWebSaveConfigCannotChangeAuthToken` in [internal/webui/webui_test.go](../internal/webui/webui_test.go), and through
the binary in [conformance/05-web/terminal_config_test.go](../conformance/05-web/terminal_config_test.go), including
`TestWebTrustsOnlyConfigsNoOtherUserCanChange`; whether a config file is private is recorded by `config.LoadScope`
([internal/config/layers.go](../internal/config/layers.go)) and checked by
[internal/trustedfile](../internal/trustedfile/trustedfile.go).

**WEB-33** `rotari web --allow-terminal` adds a Terminal button to the top bar of the
application and Recent jobs pages, which shows how many shells there are in all projects, as `Terminal (3)`,
with the panel open or not and without connecting to any, on a page in view; with no answer from the server it
shows no number. Each project row in the sidebar whose project has shells is marked with how many, and so is a
basedir's All projects row when the basedir has shells of its own. It opens a panel along the bottom, or down the left or right of the window as the browser
keeps from a menu in the panel's bar, by default with a tab for each
shell of the page's project, followed by its basedir's own (WEB-56); on a basedir's other pages, such as All
projects and Recent jobs, and on Home of the startup basedir, of that basedir's own; and on Activity and History search, of no project. A list names the projects with
shells, and choosing one goes to its page while the link is on (WEB-54). A tab whose shell is `running` (WEB-34), shown or
not, has a mark saying a command runs, apart from its bell or unseen-output mark, and its `program`, when there is one, after
its number or name, in its tooltip, and in its accessible label. A bar too narrow for its parts wraps,
and no part of it is drawn over another or past its edge. A tab not shown whose `command_finished` is set shows a bell in place of
its unseen-output mark, as its All shells card does. A tab's tooltip and an All shells card say when the shell
started and how long it has been idle, by the server's clock. A card's line of what runs also says how many
processes the shell has started, background ones when nothing runs in its foreground, and opens into their tree. Signing out from a page with the terminal first asks, naming
each shell with a command `running` or processes below it and what runs there, since signing out ends every shell;
a shell whose processes cannot be listed is named as such, it asks too, saying why, when the shells cannot be
listed, and signs out at once when nothing runs. **All shells** in the bar opens a dialog over the page, as a log's is,
with the panel's room left to it: every running shell, grouped by project with the terminal's first, each group headed by its basedir's path over
its project's name, **All projects** for a basedir's own shells, or **No project**, each shell with its tab
name, its shell's working directory now, or where it started, said as such, when that cannot be found, and the
command running in its foreground, if any, or that it is not known (WEB-34); it connects to none. Under each
project's name a line says what its last run is doing (WEB-34): its lifecycle, when it ended or, while it goes on, when it started, and its
jobs in progress, pending, and failed, as its run page's Jobs card counts them, or that it has no runs, or why it
could not be read; choosing the line closes the dialog and opens that run's page, a window taking its page along.
The projects are read each time the dialog is drawn, not with the list of shells. Choosing one
closes the dialog and shows the shell in the pane with the keys, as its tab would, or for another project has that
project's page show it in the pane with the keys and goes there while linked, as the list does, a window taking its page along.
Each card also renames its tab and ends its shell, after asking and naming another project's shell by its project,
as a tab's menu and close button do, and **End all** beside a project's name and **End all shells** at its top end
that project's shells and every shell, after one question, leaving the dialog open and drawn again; a refusal is
told in the dialog. A
project's **+** starts another shell there, off at the limit and saying which, and **New shell in**, a list of every
basedir with no shell of its own, each of its projects with no shell, and no project, starts one where the page
of the choice would start it (WEB-34), shown in no pane but as a card with the keys; a basedir whose projects cannot be
listed is named.
It is a view of when it opened, or of **Refresh**, and Escape, **Close**, **All shells** again, a click beside it,
or hiding the panel closes it. So does every icon of the bar for what it opened, clicked again: **Panel position**'s
menu, **Launch here**'s dialog, and the **Recent directories** and **Commands** lists, as a block's mark does for its
menu; a press on the icon does not close it first, and a right-clicked menu opens again where the next right click is. When a list request is overtaken by a newer one, it waits for the newer answer rather than treating an
old empty list or refusal as the overview; a newer local shell change takes precedence over a stale successful
list, but does not hide a list refusal. Periodic refresh does not overtake a still-pending current list.
Opening the panel with no shell there starts one, **+**
starts another, and a run page's **Open a terminal here** button starts another, where the page or unlinked terminal
says (WEB-34 and WEB-54); closing a tab asks, then ends that shell. A tab's menu also closes the tabs to its right, all
of the project's tabs, and every shell of every project, each after one question saying how many shells and whose.
Every question to end shells, from a tab, its menu, or All shells, says how many processes run in them, naming up to
three commands, or that nothing does, or why that is not known. A page loaded with the panel left open starts
nothing, and offers to, so browsing leaves no shells behind. Shells live on the server: each page load
lists them and attaches to the one this browser tab last showed for the project, or the first,
replaying recent output into a pane that keeps 10,000 lines, so following a link ends none of them. Up to four panes show the project's shells, as columns each holding rows. **Split right** adds a column of
the whole height beside the pane with the keys, and **Split down** a row under it, showing a shell in no pane,
or a new one if there is none, in the new pane, which takes the keys. Neither starts a shell past the limit, and a
split that would leave a pane under 200 by 100 pixels is refused, saying so. **Close pane** closes the pane with the
keys and leaves its shell running, its room and the keys going to its neighbor. There is one row of tabs, and a tab
shows in the pane with the keys; a shell is never in two panes, so choosing another pane's tab exchanges the
panes' places without connecting again. Each pane says what its own connection is doing, and one taken
over or reconnecting does not disturb the others. The panes and their shares belong to the browser tab and
project, and come back with the next page, without any shell that has gone. Only shells shown in a pane are connected. A
shell ending moves its pane to a tab of the project in no pane, without taking it from another browser tab;
with none, the pane closes, and when the project's last one ends, the panel says how and a new shell is a choice. **Maximize** gives the
panel the whole window until **Restore**, and **A-** and **A+** set the text size between 8 and 32; the
browser keeps both from page to page. An `http` or `https` address in the output opens in a new tab on a
click, with no access to the page. Each one-line copy
button has a send button beside it that types into the shell of the pane with the keys with no Enter, opening the panel if
needed: a suggested command as its commands on one line, a job's command as it is, and any other value as
one word, quoted if needed. A dialog's text and a log go in as pasted text with no control characters but
line breaks and tabs, up to 256 KiB; with several lines, only where the program has turned on bracketed
paste, since elsewhere each line would run. It starts no shell, takes none from another browser tab, and refuses text with
control characters, saying why in each case; a page with no terminal has no such button. The panel's requests
go to the server's root on a page under a basedir's mount too.
At a side the panel has the window's height and a width of its own, from 320 pixels up to what leaves 400 beside the sidebar, and the page, its
top bar, which wraps rather than running under the panel, and its dialogs take the rest; under 1000 pixels wide it is at the bottom, and the choice stays for a wider window. Moving it changes no
connection, and panes stack when the panel is under 720 pixels wide, keeping their columns for when it has room.
**Window** in the same menu opens the panel in a browser window of its own, from the click, on the terminal's project
with the panes this browser tab had for each project; the window fills itself, has no resizer, Maximize, or Hide,
and its project list, as the panel's does, takes the page that opened it to that project's page while linked, the window
switching with it. While linked, when the page moves to another project's page, or to a page of another basedir's own, such as
its All projects or Recent jobs, the window switches to that project or basedir; a page of no project, such as
Activity, or of the project or basedir it last followed, leaves it. The page lets go of its shells without
saying another tab took them, gives up the panel's room, and keeps whether the panel is open for other pages.
While the window is open, the Terminal button brings it to the front, a send button types into the window's pane
with the keys and names its project when it is not the page's, and **Open a terminal here** starts the shell
in the window, on the page's project. A link followed in that browser tab finds the window again rather than taking its
shells, and the panel comes back if the window does not answer within three seconds. Closing the window, or its
**Back to page**, puts the panel back where it was with the window's panes for the page's project while linked,
or for the window's project when unlinked. Closing the
browser tab that opened the window closes the window within a few seconds, leaving its shells running; following
links and reloading in that tab keep it. A window opened by its address has no such tab, and its **Back to page**
says it has nowhere to go. A blocked window leaves the panel where it was, saying why.
xterm.js loads when the panel first opens, under the page's nonce. A browser tab that is not visible
neither connects nor retries, and a page whose sign-in has gone stops retrying and says so
(`TestTerminalPanel`). A pane gives xterm.js its output in order, in pieces of at most 256 KiB, only while less than
2 MiB given is unparsed and no fold is being written, the rest waiting in the page, so that none is lost to xterm.js's own
limit. With more than 8 MiB waiting, the replay aside, the pane drops its connection and what waits, and the program
goes on; it reconnects when the page is visible, taking the shell from no other connection, and says that only the most
recent output shows (`TestTerminalPanel`, and in headless Chrome `TestTerminalFastOutputInBrowser`).
**Font...** in the menu of the bar's **Options** button, which opens also while a program takes the mouse, chooses one font
of the browser's machine for every pane, before `--font-mono`, kept in the browser's local storage, from those found by
measuring known names, from all of them where the browser can list them and is asked to, or by name. A name of more than
100 characters or with control or format characters is refused, also when read from storage, and a name is always
quoted as a CSS string (`TestTerminalPanel`). **Use Option as Meta** in the same menu, only on a Mac, has Option send Meta
in every pane; it is off unless local storage has `"1"` (`TestTerminalPanel`).
**Let programs copy** there has the page take OSC 52; it is off unless local storage has `"1"`. Only output that is live
copies, never a replay, a fold's rewrite, or what another shell left to parse; at most 1 MiB of UTF-8 in base64, with no
control characters but tab, line feed, and carriage return, for the selection `c` or none. It is written to the clipboard
only for the focused pane of a page in view with the focus, and is otherwise, or when the browser refuses, offered with a
button; each is said. Off, the first such copy is told once per page. A query of the clipboard is never answered
(`TestTerminalPanel`).
`TestTerminalPanelInBrowser` checks the panel in
headless Chrome.

**WEB-29** Live application, Recent jobs, and Table viewer pages send a
`Content-Security-Policy` (`pagePolicy` in `internal/webui/page_policy.go`). Only
scripts with that response's nonce run, requests stay on the same origin, and
styles may be inline, since data-driven sizes and colours are. The nonce goes in
with the page's other values in one pass, so a value holding the placeholder's text
cannot obtain it. A launched service's responses under `/_launch/` and served
artifact files keep their own headers. A static export has no response headers, so
it has no policy or nonce. Pages have no inline handlers: a control names an action
in `data-action`, `data-change-action`, or `data-toggle-action`, with arguments as
JSON in `data-args`, and `web_shell.js` runs only the actions it registers
(`TestPageActionsAreRegistered`, `TestAssetsHaveNoInlineHandlers`).
`TestPagePolicyBlocksPlantedScript` checks in headless Chrome that a planted handler
and script do not run and are reported.

**WEB-98** `/_views/` holds a rotari page and the views opened from it, each in an
iframe behind a tab, since every rotari link loads a new page and would reload a view
inside it. Links to views carry `data-view`; `web_views.js` opens them there on a page
that has the Settings choice (`#views-choice`), which only live pages and
the published demo have. The Table
viewer's **Open table** does so when it is already in a tab. The fragment names the
rotari page, and a view to open on arrival, or several, each `open` with the `name` in the
same place, behind the page with `show=page`; the tabs are
in session storage and load when first shown. The same address,
or the same launch, has one tab. Closing a tab navigates its iframe away first, so a page
with unsaved work can ask. A running
app stays in the `+` menu, where it can be stopped, and not among the closed tabs. A tab's
context menu acts on that tab, shown or not; closing several asks each page as closing one
does. Dragging a tab, or its menu, moves it among the others without loading anything again
or showing another tab; the rotari page stays first, and the order is kept with the tabs.
A click anywhere on a tab but its `×` shows it, as does a drag released where the tab
already was; one ended with Escape does not.
An address dropped on the bar, or given in the `+` menu, opens as a view: a new tab goes
where it was dropped, or last from the menu. It is whole, as the browser's address bar has
it: a relayed port's own name (WEB-101) becomes that port's tab (WEB-103), and an address
of `/_views/` the rotari page it names. Any other address is refused with the reason, and
never takes this page elsewhere.
An app's tab shows the icon its page names when that is on this
server or a `data:` image, and otherwise, as for the Table viewer, a drawn one. Resting
the pointer on a tab, or moving to it with the keyboard, shows a card with when it was
opened and from which tab (for the rotari page, when it moved there and from which page),
when it was last shown, and an app's state and target. These are in session storage with
the tabs. The card's picture is the tab's own iframe, scaled down: pointing at a tab never
loads or reloads anything, so a tab not loaded yet has none. A page that
refuses to be framed is reported. The terminal's own
window is opened by the outer page, whose reload would otherwise look like its page
closing; it finds the rotari page with `openerPage`. Local storage `rotari-open-views` is
`"browser"` for browser tabs. Implemented in `internal/webui/view_tabs.go`,
[view_tabs.js](../internal/webui/assets/view_tabs.js), and
[web_views.js](../internal/webui/assets/web_views.js); covered by
[`TestViewTabsPage` and `TestViewTabsInBrowser`](../conformance/05-web/view_tabs_test.go),
the second in headless Chrome.

**WEB-28** Values recorded in state, logs, notes, and artifact files stay safe.
They do not become executable markup when a live page, a static export page,
or the Table viewer renders them, or when a control is clicked. Supported
Markdown in run and job notes renders as formatting; raw HTML remains escaped,
and links keep only HTTP(S) targets. Controls carry values as data for
`web_shell.js` to pass on, not as JavaScript. [`showNotes`](../internal/webui/assets/web_app_logs.js)
uses [`renderMarkdown`](../internal/webui/assets/web_app_markdown.js), as the
run report does. [`TestWebRunPageShowsJobNotesButton`](../internal/webui/webui_test.go)
checks rendered formatting, HTTP(S) links, and escaped HTML.
[`TestStoredValuesStayText`](../conformance/05-web/hostile_values_test.go)
covers basedir paths; project, job, stage, matrix, and array names; commands,
working directories, and executor options; logs, diagnoses, notes and config
files; artifact names and contents; and launcher names, targets, and output,
in jsdom. It also opens the recovery dialog, whose reasons the CLI cannot make
hostile. `TestStoredValuesStayTextInBrowser` repeats this in headless Chrome,
for the values that attack markup and a quoted argument, and fails on any
Content-Security-Policy violation. It skips without Chrome, except where
`ROTARI_REQUIRE_BROWSER_TESTS` is set, as in CI.

**WEB-26** Values go into a page's template in one pass that never searches
what it inserted, so a project name, job command, or other value containing the
text of a template placeholder stays as written, on the live pages and in a
static export. A value inserted earlier and searched later could otherwise take
another placeholder's value, and that value's quotes could end the string
around it. Covered by `TestPagesKeepPlaceholderTextInValues`.

`cliDocsHTML` and `environmentHTML` are still generated by Go because they
iterate over Go metadata and escape dynamic values. The metadata comes from
the CLI through `webui.Options` (`Commands`, `Environments`). They are separate from the
main interactive Web assets and should not be folded into the JavaScript app.
